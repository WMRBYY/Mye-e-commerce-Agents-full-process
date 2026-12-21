package app

import (
	"context"
	"encoding/base64"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"yingce/backend/internal/model"
)

var (
	replicationTimeRangePattern = regexp.MustCompile(`([0-9]+(?:\.[0-9]+)?)\s*([秒sS]?)\s*(至|到|[-~～—–])\s*([0-9]+(?:\.[0-9]+)?)\s*([秒sS])`)
	replicationLeadingEditVerbs = []string{"修改为", "改为", "替换为", "替换成", "换成", "变成", "变为"}
	replicationLeadingClearVerb = []string{"清除移除", "移除清除", "清除", "移除", "去掉", "删除", "抹去"}
	replicationSubtitleClause   = regexp.MustCompile(`(?:静态|烧录|顶部|底部|中央|上方|下方|三行|两行|多行|画面)?(?:字幕|贴纸文字|贴纸文案|花字|文案贴纸)`)
	replicationNonSubtitleProp  = regexp.MustCompile(`商品|玩具|玩偶|公仔|产品|包装|盒|袋|瓶|罐|衣|裤|裙|鞋|帽|包|桌|椅|背景|墙|地|灯|人物|模特|狗|猫|宠物`)
)

func formatShiftedSeconds(v float64, decimals int) string {
	if v < 0 {
		v = 0
	}
	if decimals <= 0 || math.Abs(v-math.Round(v)) < 0.05 {
		return strconv.Itoa(int(math.Round(v)))
	}
	s := strconv.FormatFloat(v, 'f', min(3, decimals), 64)
	s = strings.TrimRight(s, "0")
	return strings.TrimRight(s, ".")
}

func decimalPlaces(num string) int {
	if _, frac, ok := strings.Cut(num, "."); ok {
		return len(frac)
	}
	return 0
}

// normalizeReplicationSegmentTimes shifts source-global time ranges (such as
// "15至17秒…26至28秒" written for segment 2 covering 15–28s) into clip-local
// 0..duration seconds so @视频1 (which starts at 0s) receives matching cues.
func normalizeReplicationSegmentTimes(text string, startMs, endMs int64) string {
	if startMs <= 0 || endMs <= startMs || strings.TrimSpace(text) == "" {
		return text
	}
	matches := replicationTimeRangePattern.FindAllStringSubmatchIndex(text, -1)
	if len(matches) == 0 {
		return text
	}
	startSec := float64(startMs) / 1000.0
	endSec := float64(endMs) / 1000.0
	durSec := endSec - startSec
	exceedsLocal := false
	for _, m := range matches {
		a, errA := strconv.ParseFloat(text[m[2]:m[3]], 64)
		b, errB := strconv.ParseFloat(text[m[8]:m[9]], 64)
		if errA != nil || errB != nil || b < a {
			return text
		}
		if a < startSec-0.6 || b > endSec+1.0 {
			return text
		}
		if b > durSec+0.5 || a >= startSec-0.1 && startSec >= durSec-0.5 {
			exceedsLocal = true
		}
	}
	if !exceedsLocal {
		return text
	}
	var out strings.Builder
	cursor := 0
	for _, m := range matches {
		out.WriteString(text[cursor:m[0]])
		rawA, unitA, sep, rawB, unitB := text[m[2]:m[3]], text[m[4]:m[5]], text[m[6]:m[7]], text[m[8]:m[9]], text[m[10]:m[11]]
		a, _ := strconv.ParseFloat(rawA, 64)
		b, _ := strconv.ParseFloat(rawB, 64)
		na := math.Max(0, math.Min(durSec, a-startSec))
		nb := math.Max(na, math.Min(durSec, b-startSec))
		dec := max(decimalPlaces(rawA), decimalPlaces(rawB))
		out.WriteString(formatShiftedSeconds(na, dec) + unitA + sep + formatShiftedSeconds(nb, dec) + unitB)
		cursor = m[1]
	}
	out.WriteString(text[cursor:])
	return out.String()
}

func cleanSceneEditTarget(to string) string {
	to = strings.TrimSpace(to)
	for _, prefix := range replicationLeadingEditVerbs {
		if strings.HasPrefix(to, prefix) {
			if rest := strings.TrimSpace(strings.TrimPrefix(to, prefix)); rest != "" {
				return rest
			}
		}
	}
	return to
}

func cleanPlacementClearVerb(clear string) string {
	clear = strings.TrimSpace(clear)
	for _, prefix := range replicationLeadingClearVerb {
		if strings.HasPrefix(clear, prefix) {
			clear = strings.TrimSpace(strings.TrimPrefix(clear, prefix))
			break
		}
	}
	return clear
}

// stripAdaptedSubtitleSceneEdits removes burned-in caption preservation/redraw
// clauses when FFmpeg already renders clean adapted subtitles and @视频1 uses
// videoReplicationSubtitleRule to erase old burned-in stickers.
func stripAdaptedSubtitleSceneEdits(text string, adapted bool) string {
	text = strings.TrimSpace(text)
	if !adapted || text == "" {
		return text
	}
	parts := strings.FieldsFunc(text, func(r rune) bool {
		return r == '；' || r == ';' || r == '。' || r == '\n'
	})
	var kept []string
	for _, part := range parts {
		clause := strings.TrimSpace(part)
		if clause == "" {
			continue
		}
		if replicationSubtitleClause.MatchString(clause) {
			// Check only the left-hand target before "→" if formatted as A→B.
			lhs, _, hasArrow := strings.Cut(clause, "→")
			probe := clause
			if hasArrow {
				probe = lhs
			}
			if !replicationNonSubtitleProp.MatchString(probe) || strings.Contains(probe, "字幕") || strings.Contains(probe, "贴纸文字") {
				continue
			}
		}
		kept = append(kept, clause)
	}
	return strings.Join(kept, "；")
}

func replicationConfirmedNoPeople(a *VideoReplicationAnalysis) bool {
	if a == nil {
		return false
	}
	people := strings.TrimSpace(a.Counts.People)
	if !strings.HasPrefix(people, "0") && !strings.HasPrefix(people, "零") && !strings.Contains(people, "无人") && !strings.Contains(people, "无出镜人物") {
		return false
	}
	for _, v := range a.Videos {
		for _, sh := range v.Shots {
			pa := strings.TrimSpace(sh.PersonAction)
			if pa != "" && pa != "无" && !strings.HasPrefix(pa, "无（") && !strings.HasPrefix(pa, "无(") && !strings.Contains(pa, "无人物") && !strings.Contains(pa, "无人出镜") {
				return false
			}
		}
	}
	return true
}

func videoReplicationVisualContractFor(a *VideoReplicationAnalysis, videoType string, params VideoReplicationParameters, references []map[string]string) string {
	base := videoReplicationVisualContract(videoType, params, references)
	if !replicationConfirmedNoPeople(a) ||
		videoReplicationHasTarget(videoType, VideoReplicationTypeModel) ||
		videoReplicationHasTarget(videoType, VideoReplicationTypeFace) ||
		videoReplicationHasTarget(videoType, VideoReplicationTypeApparel) {
		return base
	}
	const humanRule = "原片有人时：人物身份按替换清单处理，保留真实皮肤纹理，保持自然呼吸、眨眼和目光落点，眉眼、脸颊、下颌随情绪和说话协调联动；动作有重心、支撑和惯性，手指接触真实，不僵硬、不假笑、不机器人念稿、不蜡像脸；原片无人时不新增人物。"
	const noHumanRule = "原片无人出镜，全程不新增人物；保持原片动物与物体的真实材质、重力惯性和自然接触互动。"
	return strings.Replace(base, humanRule, noHumanRule, 1)
}

const videoReplicationWholeProductLock = "整件替换锁：原商品的所有颜色分块、头脸口鼻、耳朵四肢与外壳配件同属一件旧物；翻转倒置、受压形变、本段第 0 秒首帧及被手或动物遮挡仅露出局部边缘（如鼻尖、耳角、边角）时，露出的全部或局部均须同步重绘为新品对应部位与颜色，严禁只给旧外壳/头盔改色而保留旧头脸、口鼻、耳朵或肢体。可动部件满幅度还原与 @视频1 动作权威：新品及其全部可动、翻折、开合、遮挡、伸缩或旋转部件在每一帧的运动方向、轨迹、幅度、速度、起止极限姿态和自遮挡关系（包括合拢盖住自身五官/部位再展开）均以 @视频1 真实画面为唯一权威；若下文文字描述与 @视频1 实际动作存在偏差，无条件服从 @视频1，严禁擅自改成上下拍打、晃动机身、半开卡住或为了持续露出花纹/五官而缩减遮挡幅度。正反与内外表面隔离：严格按原片当前机位呈现真实可见面；未提供背面图时，背面、外侧及背向镜头的表面仅按新品主体外层底色与纯色材质自然延展，严禁把仅属于正面或内侧的花纹、印花、Logo、标签、五官、屏幕或内衬图案错误贴到背面或外表面。"

// videoReplicationEditLeadCommand builds the front-loaded Seedance video-edit
// directive ("编辑视频：把 @视频1 中的…替换成 @图片1 中的…") so the video model
// immediately locks onto in-place video editing from token 0.
func videoReplicationEditLeadCommand(videoType string, params VideoReplicationParameters, shot VideoReplicationShot, storyboard VideoReplicationStoryboard, refs []map[string]string) string {
	resolved := resolvedProductTarget(params, storyboard)
	swaps := videoReplicationEditSwaps(videoType, resolved, refs)
	presence := normalizeVideoReplicationPresence(shot.ProductPresence)
	var clauses []string
	swapProduct := false
	for _, swap := range swaps {
		if swap.target == VideoReplicationTypeProduct {
			swapProduct = true
			if look := strings.TrimSpace(storyboard.SourceLook); look != "" && !strings.Contains(swap.from, look) {
				swap.from += "（" + look + "）"
			}
			if subject := strings.TrimSpace(storyboard.NewSubject); subject != "" && !strings.Contains(swap.to, subject) {
				swap.to += "（" + subject + "）"
			}
			if presence == videoReplicationPresenceNone {
				clauses = append(clauses, "@视频1 中如果出现"+swap.from+"，替换成 "+swap.tokens+" 中的"+swap.to)
				continue
			}
		}
		clauses = append(clauses, "把 @视频1 中的"+swap.from+"替换成 "+swap.tokens+" 中的"+swap.to)
	}
	clauses = append(clauses, videoReplicationElementClauses(storyboard.Elements, shot, storyboard, refs, "@图片%d", "@视频1")...)
	clauses = append(clauses, videoReplicationSceneEditClauses(shot.SceneEdits, "@视频1")...)
	if len(clauses) == 0 {
		return ""
	}
	lead := "编辑视频：" + strings.Join(clauses, "；") + "。"
	if swapProduct && presence != videoReplicationPresenceNone {
		lead += "\n" + videoReplicationWholeProductLock
	}
	if anchor := videoReplicationAnchorDirective(refs); anchor != "" {
		lead += "\n" + anchor
	}
	return lead
}

func replicationMultiViewSingleImage(profile map[string]any) bool {
	if len(profile) == 0 {
		return false
	}
	var parts []string
	for _, k := range []string{"evidence", "orientation", "appearance"} {
		if s, _ := profile[k].(string); strings.TrimSpace(s) != "" {
			parts = append(parts, s)
		}
	}
	joined := strings.Join(parts, " ")
	for _, marker := range []string{"三视图", "多视图", "四视图", "三个角度", "多角度同图", "正视、侧视", "正面、侧面及背面", "正面、侧面和背面"} {
		if strings.Contains(joined, marker) {
			return true
		}
	}
	views := 0
	for _, v := range []string{"正面", "侧面", "背面"} {
		if strings.Contains(joined, v) {
			views++
		}
	}
	if views < 3 {
		views = 0
		for _, v := range []string{"正视", "左视", "右视", "侧视", "后视"} {
			if strings.Contains(joined, v) {
				views++
			}
		}
	}
	return views >= 3
}

// replicationInSegmentFrames filters shot keyframes whose actual midpoint lies
// within [seg.StartMs, seg.EndMs), preventing an out-of-segment frame (e.g.
// 14.0s from a single 0–28s shot) from pretending to represent segment 2 (15–28s).
func replicationInSegmentFrames(shots []VideoReplicationSourceShot, seg videoReplicationAutoSegment) []VideoReplicationSourceShot {
	var inRange []VideoReplicationSourceShot
	for _, shot := range shots {
		if shot.KeyframeResourceID == "" || shot.EndMs <= shot.StartMs {
			continue
		}
		mid := (shot.StartMs + shot.EndMs) / 2
		if mid >= seg.StartMs && mid < seg.EndMs {
			inRange = append(inRange, shot)
		}
	}
	return inRange
}

// replicationSegmentExtraFrameTimes computes clip-interior timestamps (ms,
// relative to the trimmed analysis timeline) to sample directly from the primary
// reference video when long continuous segments lack dense per-cut keyframes.
func replicationSegmentExtraFrameTimes(video VideoReplicationVideoAnalysis, segments []videoReplicationAutoSegment, picked [][]VideoReplicationSourceShot, remainingBudget int) [][]int64 {
	out := make([][]int64, len(segments))
	if remainingBudget <= 0 || len(segments) == 0 {
		return out
	}
	// Allocate desired total frames per segment (at least 1, up to ~4 for 13–15s segments).
	desired := make([]int, len(segments))
	needTotal := 0
	for i, seg := range segments {
		spanMs := seg.EndMs - seg.StartMs
		want := 1
		switch {
		case spanMs >= 12000:
			want = 4
		case spanMs >= 8000:
			want = 3
		case spanMs >= 4500:
			want = 2
		}
		have := len(picked[i])
		if want > have {
			desired[i] = want - have
			needTotal += desired[i]
		}
	}
	if needTotal == 0 {
		return out
	}
	allocated := make([]int, len(segments))
	used := 0
	// Round-robin allocate extra frame slots across segments, prioritizing segments with 0 frames first.
	for i := range segments {
		if len(picked[i]) == 0 && desired[i] > 0 && used < remainingBudget {
			allocated[i]++
			used++
		}
	}
	for round := 0; used < remainingBudget; round++ {
		progressed := false
		for i := range segments {
			if allocated[i] < desired[i] && used < remainingBudget {
				allocated[i]++
				used++
				progressed = true
			}
		}
		if !progressed {
			break
		}
	}
	for i, count := range allocated {
		if count <= 0 {
			continue
		}
		seg := segments[i]
		spanMs := seg.EndMs - seg.StartMs
		if spanMs <= 0 {
			continue
		}
		var existing []int64
		for _, sh := range picked[i] {
			existing = append(existing, (sh.StartMs+sh.EndMs)/2)
		}
		var candidates []int64
		startPad := min(int64(250), spanMs/6)
		endPad := min(int64(350), spanMs/6)
		lo := seg.StartMs + startPad
		hi := max(lo, seg.EndMs-endPad)
		totalPoints := count + len(existing)
		if totalPoints <= 1 {
			candidates = append(candidates, lo)
		} else {
			for k := 0; k < totalPoints+2 && len(out[i]) < count; k++ {
				var t int64
				if k == 0 {
					// Always anchor near frame 0 of the segment to catch opening occlusions.
					t = lo
				} else if totalPoints > 1 && k <= totalPoints-1 {
					t = lo + (hi-lo)*int64(k)/int64(totalPoints-1)
				} else {
					t = lo + (hi-lo)*int64(2*k-1)/int64(2*totalPoints)
				}
				if video.DurationMs > 0 && t >= video.DurationMs {
					t = max(0, video.DurationMs-100)
				}
				tooClose := false
				for _, e := range existing {
					if abs(e-t) < 900 {
						tooClose = true
						break
					}
				}
				for _, prev := range out[i] {
					if abs(prev-t) < 900 {
						tooClose = true
						break
					}
				}
				if !tooClose {
					candidates = append(candidates, t)
					out[i] = append(out[i], t)
				}
			}
			_ = candidates
		}
		if len(out[i]) == 0 && len(existing) == 0 {
			t := lo
			if video.DurationMs > 0 && t >= video.DurationMs {
				t = max(0, video.DurationMs-100)
			}
			out[i] = append(out[i], t)
		}
	}
	return out
}

func (s *Service) extractStructureSegmentDataURLs(ctx context.Context, userID string, params VideoReplicationParameters, assets []model.VideoReplicationAsset, times [][]int64) ([][]string, error) {
	out := make([][]string, len(times))
	need := false
	for _, list := range times {
		if len(list) > 0 {
			need = true
			break
		}
	}
	if !need {
		return out, nil
	}
	var primaryVideoID string
	for _, a := range assets {
		if a.Category == model.VideoReplicationAssetReferenceVideo {
			if primaryVideoID == "" || a.IsPrimary {
				primaryVideoID = a.ResourceID
			}
		}
	}
	if primaryVideoID == "" {
		return out, nil
	}
	ffmpegBin, err := renderFfmpegBinary()
	if err != nil {
		return out, nil
	}
	trimOffset := max(int64(0), params.TrimStartMs)
	_ = s.withVideoReplicationResourceFileContext(ctx, userID, primaryVideoID, videoReplicationMaxVideoBytes, func(_ *model.Resource, path string) error {
		for segIdx, list := range times {
			for frameIdx, relMs := range list {
				jpg := filepath.Join(filepath.Dir(path), fmt.Sprintf("seg-%02d-%02d.jpg", segIdx+1, frameIdx+1))
				if err := extractVideoReplicationFrame(ctx, ffmpegBin, path, trimOffset+max(0, relMs), jpg); err != nil {
					continue
				}
				data, err := os.ReadFile(jpg)
				if err != nil || len(data) == 0 {
					continue
				}
				out[segIdx] = append(out[segIdx], "data:image/jpeg;base64,"+base64.StdEncoding.EncodeToString(data))
			}
		}
		return nil
	})
	return out, nil
}
