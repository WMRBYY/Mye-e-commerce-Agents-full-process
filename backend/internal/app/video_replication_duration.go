package app

import (
	"fmt"
	"math"
	"slices"

	"yingce/backend/internal/model"
)

// 自动复刻只按原片整秒和模型输出上限确定视频任务数。音色、切镜和口播不能增加任务。
func fixedReplicationDuration(p VideoReplicationParameters) bool {
	return p.Auto && p.ReplaceMode != "" && p.ViralSource == "" && p.Viral == nil
}

// The probe can include a fractional last frame. Match the exact whole-second
// interval actually sent to analysis without mutating the requested trim, the
// quote's approval scope, or masking a stale target after an edit.
func replicationAnalyzedInterval(p VideoReplicationParameters, assets []model.VideoReplicationAsset) VideoReplicationParameters {
	if fixedReplicationDuration(p) && p.TargetSeconds > 0 && p.TargetSeconds == replicationSourceSeconds(p, assets) {
		p.TrimEndMs = p.TrimStartMs + int64(p.TargetSeconds)*1000
	}
	return p
}

func replicationSourceSeconds(p VideoReplicationParameters, assets []model.VideoReplicationAsset) int {
	for _, a := range assets {
		if a.Category == model.VideoReplicationAssetReferenceVideo && a.IsPrimary {
			return int(videoReplicationEffectiveDurationMs(p, a.DurationMs) / 1000)
		}
	}
	return 0
}

func replicationDurationError(total int) error {
	return BadAuthRequest(fmt.Sprintf("当前模型无法按 %d 秒生成并同时传入参考视频，请更换模型。未提交视频生成", total))
}

// 与前端 wholeReplicationPlan 保持一致。只在固定次数内找能精确拼成目标时长的合法档位。
// 不把剩余 1 到 3 秒独立提交，也不向上跳档多计费。存在合计上限时优先均分，留足参考画面。
func wholeReplicationPlan(p VideoReplicationParameters, total int) []int {
	longest := videoReplicationModelMaxSeconds(p.ShotSeconds, p.SegmentSeconds)
	if !videoReplicationEditMode(p) || total < 4 || total > int(videoReplicationMaxSourceMs/1000) || longest < 4 {
		return nil
	}
	count := (total-1)/longest + 1
	if count > videoReplicationMaxShotsOut {
		return nil
	}
	options := slices.Clone(p.ShotSeconds)
	if len(options) == 0 {
		for i := 4; i <= min(longest, total); i++ {
			options = append(options, i)
		}
	}
	slices.Sort(options)
	slices.Reverse(options)
	memo := map[[2]int][]int{}
	var solve func(int, int) []int
	solve = func(left, n int) []int {
		key := [2]int{left, n}
		if found, ok := memo[key]; ok {
			return found
		}
		var best []int
		for _, sec := range options {
			if sec < 4 || sec > left || left-sec < 4*(n-1) || left-sec > longest*(n-1) {
				continue
			}
			if p.MaxReferenceOutputSeconds > 0 && sec+4 > p.MaxReferenceOutputSeconds {
				continue
			}
			if n == 1 {
				best = []int{sec}
				break
			}
			rest := solve(left-sec, n-1)
			if rest == nil {
				continue
			}
			if best == nil || absInt(sec*n-left) < absInt(best[0]*n-left) {
				best = append([]int{sec}, rest...)
			}
			if p.MaxReferenceOutputSeconds == 0 || sec*n <= left {
				break
			}
		}
		memo[key] = best
		return best
	}
	return solve(total, count)
}

func wholeReplicationCutSegments(v VideoReplicationVideoAnalysis, p VideoReplicationParameters, total int) []videoReplicationAutoSegment {
	if !videoReplicationEditMode(p) || len(v.Shots) < 2 || total < 8 || p.MaxReferenceOutputSeconds > 0 || p.AudioMode == "replace" {
		return nil
	}
	longest := videoReplicationModelMaxSeconds(p.ShotSeconds, p.SegmentSeconds)
	minSec := videoReplicationMinSegmentSeconds
	if len(p.ShotSeconds) > 0 {
		minSec = max(videoReplicationMinSegmentSeconds, videoReplicationModelMinSeconds(p.ShotSeconds))
	}
	if longest < minSec || total <= longest || total < minSec*2 {
		return nil
	}
	totalMs := int64(total) * 1000
	minMs := int64(minSec) * 1000
	maxMs := int64(longest) * 1000
	cuts := make([]int64, 0, len(v.Shots))
	for i, shot := range v.Shots {
		if i < len(v.Shots)-1 && shot.EndMs >= minMs && shot.EndMs <= totalMs-minMs {
			if len(cuts) == 0 || shot.EndMs > cuts[len(cuts)-1] {
				cuts = append(cuts, shot.EndMs)
			}
		}
	}
	if len(cuts) == 0 {
		return nil
	}
	// Partition [0, totalMs] at every real hard cut inside [minMs, totalMs-minMs], sub-splitting any shot > maxMs.
	type spanRange struct{ start, end int64 }
	var spans []spanRange
	cursor := int64(0)
	for _, c := range cuts {
		if c-cursor < minMs || totalMs-c < minMs {
			continue
		}
		for c-cursor > maxMs {
			end := min(cursor+maxMs, c-minMs)
			spans = append(spans, spanRange{cursor, end})
			cursor = end
		}
		spans = append(spans, spanRange{cursor, c})
		cursor = c
	}
	for totalMs-cursor > maxMs {
		end := min(cursor+maxMs, totalMs-minMs)
		spans = append(spans, spanRange{cursor, end})
		cursor = end
	}
	spans = append(spans, spanRange{cursor, totalMs})
	minTasks := (total-1)/longest + 1
	maxTasks := min(minTasks, min(videoReplicationMaxShotsOut, 6))
	if len(spans) < 2 || len(spans) > maxTasks {
		return nil
	}
	allowedSet := map[int]bool{}
	for _, s := range p.ShotSeconds {
		allowedSet[s] = true
	}
	isAllowed := func(sec int) bool {
		if sec < minSec || sec > longest {
			return false
		}
		return len(allowedSet) == 0 || allowedSet[sec]
	}
	secs := make([]int, len(spans))
	sum := 0
	for i, sp := range spans {
		d := int(math.Round(float64(sp.end-sp.start) / 1000.0))
		if d < minSec {
			d = minSec
		}
		if d > longest {
			d = longest
		}
		secs[i] = d
		sum += d
	}
	// Adjust sum(secs) to equal total exactly (zero extra credits) using largest rounding residuals.
	for sum != total {
		step := 1
		if sum > total {
			step = -1
		}
		bestIdx := -1
		bestCost := int64(math.MaxInt64)
		for i, sp := range spans {
			cand := secs[i] + step
			if !isAllowed(cand) {
				continue
			}
			spanMs := sp.end - sp.start
			diff := int64(cand)*1000 - spanMs
			if diff < 0 {
				diff = -diff
			}
			if diff > 850 {
				continue
			}
			if diff < bestCost {
				bestCost = diff
				bestIdx = i
			}
		}
		if bestIdx < 0 {
			return nil
		}
		secs[bestIdx] += step
		sum += step
	}
	out := make([]videoReplicationAutoSegment, 0, len(spans))
	for i, sp := range spans {
		spanMs := sp.end - sp.start
		diff := int64(secs[i])*1000 - spanMs
		if diff < 0 {
			diff = -diff
		}
		if !isAllowed(secs[i]) || diff > 850 {
			return nil
		}
		clip := videoReplicationClipSeconds(p, secs[i], 0)
		if clip < 4 || !replicationSpanFits(p, spanMs, clip) {
			return nil
		}
		seg := videoReplicationAutoSegment{
			Index:   i + 1,
			Seconds: secs[i],
			StartMs: sp.start,
			EndMs:   sp.end,
			Start:   math.Round(float64(sp.start)/100) / 10,
			End:     math.Round(float64(sp.end)/100) / 10,
		}
		for j, shot := range v.Shots {
			if shot.StartMs < sp.end && shot.EndMs > sp.start {
				seg.Refs = append(seg.Refs, fmt.Sprintf("V1-S%d", j+1))
			}
		}
		out = append(out, seg)
	}
	return out
}

func isValidCutAlignedWholeBoard(p VideoReplicationParameters, total, voices int, board *VideoReplicationStoryboard) bool {
	if board == nil || p.MaxReferenceOutputSeconds > 0 || p.AudioMode == "replace" || total < 8 {
		return false
	}
	longest := videoReplicationModelMaxSeconds(p.ShotSeconds, p.SegmentSeconds)
	if longest < 4 || total <= longest {
		return false
	}
	minTasks := (total-1)/longest + 1
	maxTasks := min(minTasks, min(videoReplicationMaxShotsOut, 6))
	if len(board.Shots) < 2 || len(board.Shots) > maxTasks {
		return false
	}
	allowedSet := map[int]bool{}
	for _, s := range p.ShotSeconds {
		allowedSet[s] = true
	}
	var cursor int64
	sum := 0
	for _, shot := range board.Shots {
		if shot.DialogueExtended || shot.SourceStartMs != cursor || shot.SourceEndMs <= shot.SourceStartMs {
			return false
		}
		span := shot.SourceEndMs - shot.SourceStartMs
		if span < 4000 || shot.DurationSec < 4 || shot.DurationSec > longest {
			return false
		}
		if len(allowedSet) > 0 && !allowedSet[shot.DurationSec] {
			return false
		}
		diff := int64(shot.DurationSec)*1000 - span
		if diff < 0 {
			diff = -diff
		}
		if diff > 850 {
			return false
		}
		if videoReplicationClipSeconds(p, shot.DurationSec, voices) < 4 {
			return false
		}
		sum += shot.DurationSec
		cursor = shot.SourceEndMs
	}
	return sum == total && cursor == int64(total)*1000
}

func effectiveReplicationParamsForSegments(params VideoReplicationParameters, segments []videoReplicationAutoSegment) VideoReplicationParameters {
	if !fixedReplicationDuration(params) || len(segments) < 2 || len(segments) > min(videoReplicationMaxShotsOut, 6) {
		return params
	}
	sum := 0
	for _, seg := range segments {
		sum += seg.Seconds
	}
	if sum == params.TargetSeconds && params.TargetSeconds > 0 {
		params.MaxVideoTasks = max(params.MaxVideoTasks, len(segments))
	}
	return params
}

func effectiveReplicationParamsForBoard(params VideoReplicationParameters, board *VideoReplicationStoryboard) VideoReplicationParameters {
	if fixedReplicationDuration(params) && isValidCutAlignedWholeBoard(params, params.TargetSeconds, 0, board) {
		params.MaxVideoTasks = max(params.MaxVideoTasks, len(board.Shots))
	}
	return params
}

func wholeReplicationSegments(v VideoReplicationVideoAnalysis, p VideoReplicationParameters) []videoReplicationAutoSegment {
	total := int(v.DurationMs / 1000)
	if p.TargetSeconds > 0 {
		total = p.TargetSeconds
	}
	if segs := wholeReplicationCutSegments(v, p, total); len(segs) > 0 {
		return segs
	}
	seconds := wholeReplicationPlan(p, total)
	out := make([]videoReplicationAutoSegment, 0, len(seconds))
	var start int64
	for i, d := range seconds {
		end := start + int64(d)*1000
		s := videoReplicationAutoSegment{Index: i + 1, Seconds: d, StartMs: start, EndMs: end, Start: float64(start / 1000), End: float64(end / 1000)}
		for j, shot := range v.Shots {
			if shot.StartMs < end && shot.EndMs > start {
				s.Refs = append(s.Refs, fmt.Sprintf("V1-S%d", j+1))
			}
		}
		out = append(out, s)
		start = end
	}
	return out
}

func checkWholeReplication(p VideoReplicationParameters, assets []model.VideoReplicationAsset, board *VideoReplicationStoryboard) error {
	if !fixedReplicationDuration(p) {
		return nil
	}
	total := replicationSourceSeconds(p, assets)
	voices := 0
	if p.AudioMode == "replace" {
		voices = len(videoReplicationVoiceAudios(assets, videoReplicationMaxVoiceAudios))
		if voices < 1 || voices > p.MaxReferenceAudios {
			return BadAuthRequest("请检查上传的参考音色或更换模型，未提交视频生成")
		}
	}
	if p.TargetSeconds == total && board != nil && isValidCutAlignedWholeBoard(p, total, voices, board) {
		return validateVideoReplicationTaskCount(effectiveReplicationParamsForBoard(p, board), len(board.Shots))
	}
	plan := wholeReplicationPlan(p, total)
	if len(plan) == 0 || p.TargetSeconds != total || (board != nil && len(board.Shots) != len(plan)) {
		return replicationDurationError(total)
	}
	var start int64
	for i, d := range plan {
		if videoReplicationClipSeconds(p, d, voices) < 4 {
			return replicationDurationError(total)
		}
		end := start + int64(d)*1000
		if board != nil {
			shot := board.Shots[i]
			if shot.DurationSec != d || shot.SourceStartMs != start || shot.SourceEndMs != end || shot.DialogueExtended {
				return BadAuthRequest("原片时长或模型档位已变化，请重新分析。未提交视频生成")
			}
		}
		start = end
	}
	return validateVideoReplicationTaskCount(p, len(plan))
}
