package app

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"yingce/backend/internal/viraldirector"
)

// repairReferenceViralCreativeBrief guarantees that reference-video observation
// profiles satisfy validateViralReferenceBrief after the model's retry pass,
// clamping slightly drifted timestamps and synthesizing grounded defaults.
func repairReferenceViralCreativeBrief(brief *ViralCreativeBrief, videos []VideoReplicationVideoAnalysis) *ViralCreativeBrief {
	var out ViralCreativeBrief
	if brief != nil {
		out = *brief
	}
	sanitizeReferenceViralCreativeBrief(&out, videos)
	out.Version = 1
	if !isValidViralCreativeMedium(out.Medium) || out.Medium == "unknown" {
		inferred := inferRecognizedViralMedium(out.Medium, nil, nil, true)
		if inferred == "unknown" || !isValidViralCreativeMedium(inferred) {
			inferred = "live-action"
		}
		out.Medium = inferred
	}
	if strings.TrimSpace(out.Genre) == "" {
		out.Genre = "短视频实拍与商品展示"
	}
	if strings.TrimSpace(out.VisualStyle) == "" {
		out.VisualStyle = "清晰自然光线，镜头切换紧凑，主体轮廓鲜明"
	}
	var validEv []ViralCreativeEvidence
	for _, ev := range out.Evidence {
		vid := ev.Video
		if vid < 1 || vid > len(videos) {
			if len(videos) >= 1 {
				vid = 1
			} else {
				continue
			}
		}
		durSec := float64(videos[vid-1].DurationMs) / 1000.0
		if durSec <= 0 {
			durSec = 5.0
		}
		start := ev.Start
		end := ev.End
		if math.IsNaN(start) || math.IsInf(start, 0) || start < 0 {
			start = 0
		}
		if math.IsNaN(end) || math.IsInf(end, 0) || end > durSec {
			end = durSec
		}
		if start >= durSec {
			start = math.Max(0, durSec-1.0)
		}
		if end <= start {
			end = math.Min(durSec, start+1.0)
		}
		obs := videoReplicationClipRunes(strings.TrimSpace(ev.Observation), 600)
		if obs == "" || end <= start {
			continue
		}
		validEv = append(validEv, ViralCreativeEvidence{
			Video:       vid,
			Start:       math.Round(start*100) / 100,
			End:         math.Round(end*100) / 100,
			Observation: obs,
			Confidence:  normalizeViralEvidenceConfidence(ev.Confidence),
		})
		if len(validEv) == 24 {
			break
		}
	}
	if len(validEv) == 0 && len(videos) > 0 {
		v0 := videos[0]
		durSec := math.Max(1.0, float64(v0.DurationMs)/1000.0)
		endSec := math.Min(durSec, 3.0)
		obs := "参考片开场镜头画面与节奏展示"
		if len(v0.Shots) > 0 {
			s0 := v0.Shots[0]
			if s0.EndMs > s0.StartMs {
				endSec = math.Min(durSec, math.Max(0.5, float64(s0.EndMs)/1000.0))
			}
			cand := strings.TrimSpace(strings.Join([]string{s0.Scene, s0.Action, s0.ProductDisplay, s0.Lighting}, "，"))
			if cand != "" {
				obs = videoReplicationClipRunes(cand, 300)
			}
		}
		validEv = []ViralCreativeEvidence{{
			Video:       1,
			Start:       0,
			End:         math.Round(endSec*100) / 100,
			Observation: obs,
			Confidence:  "medium",
		}}
	}
	out.Evidence = validEv
	return &out
}

// sanitizeClientViralPlanOptions clips slightly overlong user/LLM fields and
// normalizes CreativeBrief mediums so PATCH/POST requests do not fail on minor
// text-length or enum-label drift.
func sanitizeClientViralPlanOptions(p *VideoReplicationParameters) {
	if p == nil || p.Viral == nil {
		return
	}
	v := p.Viral
	v.ConflictResolution = videoReplicationClipRunes(strings.TrimSpace(v.ConflictResolution), 1000)
	v.Supplement = videoReplicationClipRunes(strings.TrimSpace(v.Supplement), 2000)
	if v.CreativeSettings != nil {
		norm := normalizeViralCreativeSettings(v.CreativeSettings, v.ProductEntryPace)
		v.CreativeSettings = &norm
	}
	if len(v.ReferenceFrameIDs) > 6 {
		v.ReferenceFrameIDs = v.ReferenceFrameIDs[:6]
	}
	if len(v.Answers) > 0 {
		cleaned := make(map[string]string, min(viralMaxAnswers, len(v.Answers)))
		keys := make([]string, 0, len(v.Answers))
		for k := range v.Answers {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			ck := videoReplicationClipRunes(strings.TrimSpace(k), 200)
			cv := videoReplicationClipRunes(strings.TrimSpace(v.Answers[k]), 200)
			if ck == "" || cv == "" {
				continue
			}
			cleaned[ck] = cv
			if len(cleaned) >= viralMaxAnswers {
				break
			}
		}
		v.Answers = cleaned
	}
	for k, desc := range v.Descriptions {
		if len(k) <= 80 {
			v.Descriptions[k] = videoReplicationClipRunes(strings.TrimSpace(desc), 1000)
		}
	}
	if ins := v.Insight; ins != nil {
		ins.Name = videoReplicationClipRunes(strings.TrimSpace(ins.Name), 60)
		ins.Category = videoReplicationClipRunes(strings.TrimSpace(ins.Category), 60)
		ins.Identity = videoReplicationClipRunes(strings.TrimSpace(ins.Identity), 200)
		ins.Problem = videoReplicationClipRunes(strings.TrimSpace(ins.Problem), 200)
		clipSlice := func(items []string) []string {
			if len(items) == 0 {
				return items
			}
			out := make([]string, 0, min(30, len(items)))
			for _, item := range items {
				c := videoReplicationClipRunes(strings.TrimSpace(item), 200)
				if c != "" {
					out = append(out, c)
				}
				if len(out) >= 30 {
					break
				}
			}
			return out
		}
		ins.SellingPoints = clipSlice(ins.SellingPoints)
		ins.Features = clipSlice(ins.Features)
		ins.UsageSteps = clipSlice(ins.UsageSteps)
		ins.ProofPlan = clipSlice(ins.ProofPlan)
		ins.Audience = clipSlice(ins.Audience)
		ins.Scenarios = clipSlice(ins.Scenarios)
		ins.Unknowns = clipSlice(ins.Unknowns)
	}
	if cb := v.CreativeBrief; cb != nil {
		cb.Version = 1
		cb.Medium = inferRecognizedViralMedium(cb.Medium, p, nil, false)
		cb.Genre = videoReplicationClipRunes(strings.TrimSpace(cb.Genre), 600)
		cb.Era = videoReplicationClipRunes(strings.TrimSpace(cb.Era), 600)
		cb.World = videoReplicationClipRunes(strings.TrimSpace(cb.World), 600)
		cb.VisualStyle = videoReplicationClipRunes(strings.TrimSpace(cb.VisualStyle), 600)
		cb.ArtDirection = videoReplicationClipRunes(strings.TrimSpace(cb.ArtDirection), 600)
		cb.Characters = videoReplicationClipRunes(strings.TrimSpace(cb.Characters), 600)
		cb.Performance = videoReplicationClipRunes(strings.TrimSpace(cb.Performance), 600)
		cb.Sound = videoReplicationClipRunes(strings.TrimSpace(cb.Sound), 600)
		cb.Preserve = sanitizeViralBriefList(cb.Preserve)
		cb.Adapt = sanitizeViralBriefList(cb.Adapt)
		cb.Uncertainty = sanitizeViralBriefList(cb.Uncertainty)
		cb.Conflicts = sanitizeViralBriefList(cb.Conflicts)
		if len(cb.Evidence) > 24 {
			cb.Evidence = cb.Evidence[:24]
		}
		validEv := make([]ViralCreativeEvidence, 0, len(cb.Evidence))
		for _, ev := range cb.Evidence {
			obs := videoReplicationClipRunes(strings.TrimSpace(ev.Observation), 600)
			if ev.Video >= 1 && !math.IsNaN(ev.Start) && !math.IsNaN(ev.End) && !math.IsInf(ev.Start, 0) && !math.IsInf(ev.End, 0) && ev.Start >= 0 && ev.End > ev.Start && obs != "" {
				ev.Observation = obs
				ev.Confidence = normalizeViralEvidenceConfidence(ev.Confidence)
				validEv = append(validEv, ev)
			}
		}
		cb.Evidence = validEv
	}
}

func ensureViralConflictResolution(brief *ViralCreativeBrief, resolution string, suggested string, insight ViralInsight, p VideoReplicationParameters) string {
	res := strings.TrimSpace(resolution)
	if res != "" || brief == nil || len(brief.Conflicts) == 0 {
		return res
	}
	if s := strings.TrimSpace(suggested); s != "" {
		return videoReplicationClipRunes(s, 500)
	}
	return defaultStudioConflictResolution(brief, insight, p)
}

// repairStudioBeatsTimeline fixes slightly off beat timestamps (e.g. first beat
// ending at 2s/4s instead of 3s, last beat ending at 28s/33s instead of 30s, or
// embedded time ranges inside beat text) after the LLM timing-repair pass.
func repairStudioBeatsTimeline(beats []studioBeat, seconds int, opening string) []studioBeat {
	if seconds <= 0 {
		seconds = 15
	}
	var cleaned []string
	for _, b := range beats {
		txt := strings.TrimSpace(studioTimeInText.ReplaceAllString(b.Text, ""))
		if txt != "" {
			cleaned = append(cleaned, txt)
		}
	}
	if len(cleaned) == 0 {
		op := strings.TrimSpace(studioTimeInText.ReplaceAllString(opening, ""))
		if op == "" {
			op = "开场引发悬念冲突"
		}
		cleaned = []string{op, "商品自然介入化解问题并完成结尾回扣"}
	}
	firstEnd := min(3, seconds)
	if seconds <= 3 || len(cleaned) == 1 {
		joined := strings.Join(cleaned, "；")
		if seconds <= 3 {
			return []studioBeat{{End: seconds, Text: joined}}
		}
		return []studioBeat{
			{End: firstEnd, Text: videoReplicationClipRunes(cleaned[0], 300)},
			{End: seconds, Text: joined},
		}
	}
	maxBeats := min(len(cleaned), max(2, seconds-firstEnd+1))
	if len(cleaned) > maxBeats {
		mergedTail := strings.Join(cleaned[maxBeats-1:], "；")
		cleaned = append(cleaned[:maxBeats-1], mergedTail)
	}
	out := make([]studioBeat, len(cleaned))
	out[0] = studioBeat{End: firstEnd, Text: cleaned[0]}
	remCount := len(cleaned) - 1
	remSec := seconds - firstEnd
	prev := firstEnd
	for j := 1; j <= remCount; j++ {
		end := firstEnd + remSec*j/remCount
		if end <= prev {
			end = prev + 1
		}
		maxAllowed := seconds - (remCount - j)
		if end > maxAllowed {
			end = maxAllowed
		}
		if j == remCount {
			end = seconds
		}
		out[j] = studioBeat{End: end, Text: cleaned[j]}
		prev = end
	}
	return out
}

// repairStudioStoryAssetsAndMeta ensures TimingPlan is populated and caps/cleans
// bracketed role/scene tags so matchStudioAssets succeeds even if the LLM listed
// >8 minor roles or mismatched a scene/character tag.
func repairStudioStoryAssetsAndMeta(out *viralStudioStory, seconds int, pace string) {
	if out == nil {
		return
	}
	if strings.TrimSpace(out.Title) == "" {
		out.Title = "爆款剧情短片"
	}
	if strings.TrimSpace(out.Opening) == "" {
		lines := strings.Split(strings.TrimSpace(out.Plot), "\n")
		if len(lines) > 0 {
			out.Opening = strings.TrimSpace(studioTimeInText.ReplaceAllString(lines[0], ""))
		}
		if out.Opening == "" {
			out.Opening = "开场前三秒冲突画面迅速抓住注意力"
		}
	}
	if out.TimingPlan == nil {
		out.TimingPlan = &viralStudioTimingPlan{}
	}
	if strings.TrimSpace(out.TimingPlan.Golden3sStrategy) == "" {
		out.TimingPlan.Golden3sStrategy = videoReplicationClipRunes("前三秒通过高反差视觉动作与情境冲突建立悬念钩子", 200)
	}
	if strings.TrimSpace(out.TimingPlan.ProductEntryWindow) == "" {
		switch normalizeViralProductEntryPace(pace) {
		case "immediate":
			out.TimingPlan.ProductEntryWindow = fmt.Sprintf("0–%d秒（开场直接切入商品核心看点）", min(3, seconds))
		case "delayed":
			out.TimingPlan.ProductEntryWindow = fmt.Sprintf("%d–%d秒（冲突升级破局点自然带出商品）", min(seconds/2, max(3, seconds-3)), max(min(seconds, seconds*2/3), min(3, seconds)))
		default:
			out.TimingPlan.ProductEntryWindow = fmt.Sprintf("%d–%d秒（剧情转折节点自然亮相）", min(3, seconds), min(seconds, max(6, seconds/2)))
		}
	}
	// Resolve tag collisions and cap distinct tagged entities to 8.
	text := out.Opening + "\n" + out.Plot
	seenKind := map[string]string{}
	var order []string
	addEntity := func(name, kind string) {
		name = strings.TrimSpace(name)
		if name == "" || utf8.RuneCountInString(name) > 80 {
			return
		}
		if seenKind[name] == "" {
			seenKind[name] = kind
			order = append(order, name)
		}
	}
	for _, m := range studioMention.FindAllStringSubmatch(text, -1) {
		k := "character"
		if m[1] == "场景" {
			k = "scene"
		}
		addEntity(m[2], k)
	}
	for _, m := range append(studioDialogue.FindAllStringSubmatch(text, -1), studioSpokenLine.FindAllStringSubmatch(text, -1)...) {
		name := strings.TrimSpace(m[1])
		if seenKind[name] == "scene" {
			// A scene name cannot speak dialogue; promote to character or untag dialogue speaker.
			seenKind[name] = "character"
		}
		addEntity(name, "character")
	}
	if len(order) == 0 && len(out.Assets) > 0 {
		// No bracketed tags in prose; clear unreferenced Assets so matchStudioAssets returns true.
		out.Assets = nil
		return
	}
	allowed := map[string]bool{}
	for i, name := range order {
		if i < 8 {
			allowed[name] = true
		}
	}
	fixTags := func(s string) string {
		s = studioMention.ReplaceAllStringFunc(s, func(tok string) string {
			m := studioMention.FindStringSubmatch(tok)
			if len(m) < 3 {
				return tok
			}
			name := strings.TrimSpace(m[2])
			if !allowed[name] {
				return name
			}
			if seenKind[name] == "character" && m[1] == "场景" {
				return "【角色：" + name + "】"
			}
			return "【" + m[1] + "：" + name + "】"
		})
		s = studioDialogue.ReplaceAllStringFunc(s, func(tok string) string {
			m := studioDialogue.FindStringSubmatch(tok)
			if len(m) < 3 {
				return tok
			}
			name := strings.TrimSpace(m[1])
			if !allowed[name] || seenKind[name] == "scene" {
				return name + "：“" + m[2] + "”"
			}
			return tok
		})
		return s
	}
	out.Opening = fixTags(out.Opening)
	out.Plot = fixTags(out.Plot)
	for i := range out.Assets {
		if k := seenKind[strings.TrimSpace(out.Assets[i].Name)]; k != "" {
			out.Assets[i].Kind = k
		}
	}
}

// snapViralShotsToTimelineAndCuts normalizes shots to half-second ticks summing
// to seconds and splits shots at any missing segment cut boundary so both
// viralTimelineMatches and viralTimelineMatchesSegmentCuts hold.
func snapViralShotsToTimelineAndCuts(shots []ViralScriptShot, seconds int, cuts []int) ([]ViralScriptShot, error) {
	normalized, err := normalizeViralShots(shots, seconds)
	if err != nil {
		return nil, err
	}
	if len(cuts) <= 1 || viralTimelineMatchesSegmentCuts(normalized, cuts) {
		return normalized, nil
	}
	for _, cut := range cuts {
		if cut <= 0 || cut >= seconds {
			continue
		}
		target := float64(cut)
		hasCut := false
		for _, s := range normalized {
			if math.Abs(s.End-target) < 1e-6 {
				hasCut = true
				break
			}
		}
		if hasCut {
			continue
		}
		var next []ViralScriptShot
		for _, s := range normalized {
			if s.Start < target && s.End > target && target-s.Start >= 0.5 && s.End-target >= 0.5 && len(normalized)+1 <= viralMaxShots {
				left := s
				left.End = target
				left.Transition = firstNonEmpty(strings.TrimSpace(left.Transition), "动作与视线连续切入下一分段画面")
				right := s
				right.Start = target
				// Keep complete dialogue in whichever half is longer so dialogue never straddles a cut.
				if right.End-right.Start > left.End-left.Start {
					left.Voiceover, left.Delivery = "", ""
				} else {
					right.Voiceover, right.Delivery = "", ""
				}
				right.Overlay, right.OverlayPosition = "", ""
				next = append(next, left, right)
			} else {
				next = append(next, s)
			}
		}
		normalized = next
	}
	return normalized, nil
}

// sanitizeViralScriptReferences strips unbound @音频N tags and remaps out-of-range
// @图片N tags to valid available image indices so reference checks never fail.
func sanitizeViralScriptReferences(script *ViralScript, images, voices []string) {
	if script == nil {
		return
	}
	imgSet := map[string]bool{}
	fallbackImg := "1"
	if len(images) > 0 {
		fallbackImg = images[0]
		for _, id := range images {
			imgSet[id] = true
		}
	}
	voiceSet := map[string]bool{}
	for _, id := range voices {
		voiceSet[id] = true
	}
	fixText := func(s string) string {
		if s == "" {
			return s
		}
		if len(images) > 0 {
			s = viralImageMention.ReplaceAllStringFunc(s, func(tok string) string {
				m := viralImageMention.FindStringSubmatch(tok)
				if len(m) >= 2 && imgSet[m[1]] {
					return tok
				}
				return "@图片" + fallbackImg
			})
		}
		s = viralVoiceLabel.ReplaceAllStringFunc(s, func(tok string) string {
			m := viralAudioMention.FindStringSubmatch(tok)
			if len(m) >= 2 && voiceSet[m[1]] {
				return tok
			}
			return ""
		})
		return strings.TrimSpace(s)
	}
	script.Title = fixText(script.Title)
	script.Hook = fixText(script.Hook)
	for i := range script.Overview {
		script.Overview[i] = fixText(script.Overview[i])
	}
	for i := range script.SceneLighting {
		script.SceneLighting[i] = fixText(script.SceneLighting[i])
	}
	for i := range script.Forbidden {
		script.Forbidden[i] = fixText(script.Forbidden[i])
	}
	if d := script.Director; d != nil {
		d.Tone = fixText(d.Tone)
		d.Pacing = fixText(d.Pacing)
		d.HookFirstFrame = fixText(d.HookFirstFrame)
		d.HookBy3s = fixText(d.HookBy3s)
		d.HookProductLink = fixText(d.HookProductLink)
		d.HookPayoff = fixText(d.HookPayoff)
		d.PropPolicy = fixText(d.PropPolicy)
		d.OpeningStyle = fixText(d.OpeningStyle)
		d.EditStyle = fixText(d.EditStyle)
	}
	for i := range script.Narrative {
		script.Narrative[i].Action = fixText(script.Narrative[i].Action)
	}
	for i := range script.Shots {
		sh := &script.Shots[i]
		sh.Visual = fixText(sh.Visual)
		sh.Camera = fixText(sh.Camera)
		sh.Performance = fixText(sh.Performance)
		sh.Evidence = fixText(sh.Evidence)
		sh.Transition = fixText(sh.Transition)
		sh.Voiceover = fixText(sh.Voiceover)
		sh.Delivery = fixText(sh.Delivery)
		sh.Sound = fixText(sh.Sound)
		sh.Framing = fixText(sh.Framing)
	}
}

var viralUndecidedCleanup = regexp.MustCompile(`[（(][^）)]*(?:或改为|修正策略|假设已完成|假设已在)[^）)]*[）)]|(?:或改为|修正策略|假设已完成|假设已在)[^，。；\n]*`)

// repairViralScriptForDelivery fills any missing structural/director/narrative/
// reference fields on a generated script so validateViralDirection,
// validateViralNarrative, validateViralExecution, and asset-reference checks
// succeed cleanly without throwing errors.
func repairViralScriptForDelivery(
	script *ViralScript,
	inputs *ViralScriptInputs,
	options *ViralPlanOptions,
	insight ViralInsight,
	seconds int,
	cuts []int,
	referenceNumbers []string,
	availableImages []string,
	availableVoices []string,
	productRef string,
) {
	if script == nil || len(script.Shots) == 0 {
		return
	}
	if snapped, err := snapViralShotsToTimelineAndCuts(script.Shots, seconds, cuts); err == nil && len(snapped) > 0 {
		script.Shots = snapped
	}
	prodMention := strings.TrimSpace(productRef)
	if !viralImageMention.MatchString(prodMention) {
		if len(availableImages) > 0 {
			prodMention = "@图片" + availableImages[0]
		} else {
			prodMention = "@图片1"
		}
	}
	productTitle := firstNonEmpty(strings.TrimSpace(insight.Name), strings.TrimSpace(insight.Category), "核心商品")
	if strings.TrimSpace(script.Title) == "" {
		script.Title = videoReplicationClipRunes(productTitle+"创意短片", 60)
	}
	if len(script.Overview) == 0 {
		script.Overview = []string{fmt.Sprintf("围绕%s的核心看点与真实使用情境展开叙事与视觉呈现。", productTitle)}
	}
	if len(script.SceneLighting) == 0 {
		script.SceneLighting = []string{"主光源方向与色温前后连续一致，突出人物表情与商品真实材质细节。"}
	}
	if len(script.Forbidden) == 0 {
		script.Forbidden = []string{"禁止画面内生成乱码文字或水印，禁止商品变形与悬空穿模。"}
	}

	displayOnly := (inputs != nil && (inputs.DisplayOnly || !inputs.GenerateAudio)) || (options != nil && options.DisplayOnly)
	controls := newViralProductRules(options, insight)

	for i := range script.Shots {
		sh := &script.Shots[i]
		sh.Visual = strings.TrimSpace(viralUndecidedCleanup.ReplaceAllString(sh.Visual, ""))
		sh.Visual = strings.ReplaceAll(sh.Visual, "空杯（或", "空杯（")
		sh.Visual = strings.ReplaceAll(sh.Visual, "空杯(或", "空杯(")
		if sh.Visual == "" {
			sh.Visual = fmt.Sprintf("画面清晰呈现本镜主体动作与%s细节", prodMention)
		}
		if q, _ := controls.conflict(sh.Visual); q != "" {
			if instr := controls.instruction(); instr != "" {
				sh.Visual = strings.ReplaceAll(sh.Visual, q, instr)
			}
		}
		if strings.TrimSpace(sh.Camera) == "" {
			sh.Camera = "中近景平视稳拍，焦点紧跟主体动作"
		}
		if strings.TrimSpace(sh.Framing) == "" {
			sh.Framing = "主体居中偏黄金分割构图，景深层次分明"
		}
		if strings.TrimSpace(sh.Performance) == "" {
			sh.Performance = "主体按情境触发自然反应并流畅完成当前动作"
		}
		if i == 0 && strings.TrimSpace(sh.Evidence) == "" {
			sh.Evidence = videoReplicationClipRunes("首镜视觉锚点与已确认素材设定（"+prodMention+"）一致", 180)
		}
		if i < len(script.Shots)-1 && strings.TrimSpace(sh.Transition) == "" {
			sh.Transition = "顺承本镜末尾动作姿态与视线方向自然切入下一镜首帧"
		}
		if displayOnly {
			sh.Voiceover = ""
			sh.Delivery = ""
		} else if strings.TrimSpace(sh.Voiceover) != "" && strings.TrimSpace(sh.Delivery) == "" {
			sh.Delivery = "自然口语语气，核心词略加重音，句间短促换气，句尾平稳收音"
		}
	}

	wantOverlays := (inputs != nil && inputs.TextOverlays) || (options != nil && options.TextOverlays)
	if wantOverlays && len(script.Shots) > 0 {
		normalizeViralOverlay(&script.Shots[0], true)
		if script.Shots[0].Overlay == "" {
			hookOverlay := videoReplicationClipRunes(firstNonEmpty(strings.TrimSpace(script.Title), productTitle), viralOverlayMaxRunes)
			script.Shots[0].Overlay = hookOverlay
			normalizeViralOverlay(&script.Shots[0], true)
			if script.Shots[0].Overlay == "" {
				script.Shots[0].Overlay = "精彩看点"
				script.Shots[0].OverlayPosition = "top"
			}
		}
	}

	// Ensure all planning reference images (@图片N) appear in at least one shot's Visual.
	for _, num := range viralMissingPlanningReferences(script.Shots, referenceNumbers) {
		targetIdx := min(len(script.Shots)-1, max(0, len(script.Shots)/2))
		if num == "1" {
			targetIdx = len(script.Shots) - 1
		}
		script.Shots[targetIdx].Visual = strings.TrimSpace(script.Shots[targetIdx].Visual) + fmt.Sprintf("（素材引用：@图片%s）", num)
	}

	sanitizeViralScriptReferences(script, availableImages, availableVoices)

	// Ensure Director and TextDesign satisfy validateViralDirection.
	if inputs != nil && inputs.DirectorVersion != "" {
		if script.Director == nil {
			script.Director = &ViralDirectorPlan{}
		}
		d := script.Director
		if strings.TrimSpace(d.Tone) == "" {
			d.Tone = videoReplicationClipRunes(fmt.Sprintf("紧贴%s真实质感与目标受众语境，兼顾叙事吸引力与可信度", productTitle), 200)
		}
		if strings.TrimSpace(d.Pacing) == "" {
			d.Pacing = fmt.Sprintf("按 %d 秒总时长紧凑推进：前3秒建立悬念钩子，中段展开核心动作，结尾清晰回扣。", seconds)
		}
		if strings.TrimSpace(d.HookFirstFrame) == "" {
			d.HookFirstFrame = videoReplicationClipRunes(script.Shots[0].Visual, 200)
		}
		if strings.TrimSpace(d.HookBy3s) == "" {
			d.HookBy3s = "前三秒通过直观画面动作变化迅速建立观看期待"
		}
		if strings.TrimSpace(d.HookProductLink) == "" {
			d.HookProductLink = fmt.Sprintf("开场冲突直接指向%s（%s）在关键节点入场破局并展示真实细节", productTitle, prodMention)
		} else if !viralImageMention.MatchString(d.HookProductLink) {
			d.HookProductLink = videoReplicationClipRunes(strings.TrimSpace(d.HookProductLink)+"（关联素材："+prodMention+"）", 380)
		}
		if strings.TrimSpace(d.HookPayoff) == "" {
			d.HookPayoff = videoReplicationClipRunes(script.Shots[len(script.Shots)-1].Visual, 200)
		}
		if strings.TrimSpace(d.PropPolicy) == "" {
			d.PropPolicy = fmt.Sprintf("商品外观与结构严格依据%s实物素材，不虚构未证实功能", prodMention)
		}
		if inputs.DirectorVersion >= viralDirectorDesignVersion {
			if strings.TrimSpace(d.OpeningStyle) == "" {
				d.OpeningStyle = "首帧强视觉焦点切入，通过动作反差自然带入主体"
			}
			if strings.TrimSpace(d.EditStyle) == "" {
				d.EditStyle = "动作顺接快切结合特写停留，节奏干脆利落"
			}
			if script.TextDesign == nil {
				script.TextDesign = &ViralTextDesign{
					Font:    "sans-bold",
					Primary: "#FFFFFF",
					Accent:  "#FFD166",
					Layout:  "底部居中简洁字幕，重点短句清晰醒目不遮挡商品主体",
					Reason:  "高对比无衬线粗体适配移动端竖屏观看，确保信息清晰易读",
				}
			} else {
				script.TextDesign = normalizeViralTextDesign(script.TextDesign)
			}
		}
		script.Director = normalizeViralDirector(d)
	}

	// Ensure Narrative beats satisfy validateViralNarrative when format defines a 3-act structure.
	format := ""
	if inputs != nil {
		format = inputs.Format
	} else if options != nil {
		format = options.Format
	}
	if roles := viraldirector.Structure(format); len(roles) > 0 {
		if validateViralNarrative(*script, inputs) != nil {
			nShots := len(script.Shots)
			beats := make([]ViralNarrativeBeat, len(roles))
			usedActions := map[string]bool{}
			prevShot := 1
			for idx, role := range roles {
				shotNum := 1
				if idx == len(roles)-1 {
					shotNum = nShots
				} else if idx > 0 && nShots > 1 {
					shotNum = max(prevShot, min(nShots, 1+(nShots-1)*idx/(len(roles)-1)))
				}
				if shotNum < prevShot {
					shotNum = prevShot
				}
				baseAction := videoReplicationClipRunes(strings.Join(strings.Fields(script.Shots[shotNum-1].Visual), " "), 160)
				action := fmt.Sprintf("【%s】第%d镜：%s", role, shotNum, baseAction)
				key := strings.Join(strings.Fields(action), "")
				if usedActions[key] || utf8.RuneCountInString(key) < 6 {
					action = fmt.Sprintf("推进%s阶段核心行动（镜头%d）：%s", role, shotNum, firstNonEmpty(baseAction, productTitle+"关键动作推进"))
					key = strings.Join(strings.Fields(action), "")
				}
				usedActions[key] = true
				beats[idx] = ViralNarrativeBeat{Role: role, Shot: shotNum, Action: videoReplicationClipRunes(action, 360)}
				prevShot = shotNum
			}
			script.Narrative = beats
		}
	}
}

// repairViralChunkShots fixes missing fields or slight drift in expanded chunk
// shots after chunk retry attempts are exhausted.
func repairViralChunkShots(shots []viralScriptChunkShot, outline []viralScriptChunkShot, total int, inputs *ViralScriptInputs, images, voices []string) []viralScriptChunkShot {
	byShot := map[int]viralScriptChunkShot{}
	for idx, s := range shots {
		num := s.Shot
		if num <= 0 && idx < len(outline) {
			num = outline[idx].Shot
		}
		if _, exists := byShot[num]; !exists && num > 0 {
			byShot[num] = s
		}
	}
	imgSet := map[string]bool{}
	fallbackImg := "1"
	if len(images) > 0 {
		fallbackImg = images[0]
		for _, id := range images {
			imgSet[id] = true
		}
	}
	voiceSet := map[string]bool{}
	for _, id := range voices {
		voiceSet[id] = true
	}
	fixRef := func(s string) string {
		if len(images) > 0 {
			s = viralImageMention.ReplaceAllStringFunc(s, func(tok string) string {
				m := viralImageMention.FindStringSubmatch(tok)
				if len(m) >= 2 && imgSet[m[1]] {
					return tok
				}
				return "@图片" + fallbackImg
			})
		}
		s = viralVoiceLabel.ReplaceAllStringFunc(s, func(tok string) string {
			m := viralAudioMention.FindStringSubmatch(tok)
			if len(m) >= 2 && voiceSet[m[1]] {
				return tok
			}
			return ""
		})
		return strings.TrimSpace(s)
	}
	displayOnly := inputs != nil && (inputs.DisplayOnly || !inputs.GenerateAudio)
	repaired := make([]viralScriptChunkShot, len(outline))
	for i, locked := range outline {
		cur, ok := byShot[locked.Shot]
		if !ok && i < len(shots) {
			cur = shots[i]
		}
		cur.Shot = locked.Shot
		cur.Start, cur.End = locked.Start, locked.End
		cur.Event = locked.Event
		cur.Visual = strings.TrimSpace(viralUndecidedCleanup.ReplaceAllString(cur.Visual, ""))
		cur.Visual = strings.ReplaceAll(cur.Visual, "空杯（或", "空杯（")
		cur.Visual = strings.ReplaceAll(cur.Visual, "空杯(或", "空杯(")
		if cur.Visual == "" {
			cur.Visual = firstNonEmpty(strings.TrimSpace(locked.Visual), strings.TrimSpace(locked.Event), "按全片骨架呈现本镜主体画面与动作")
		}
		cur.Visual = viralVisualWithLockedImages(cur.Visual, locked.Visual)
		if strings.TrimSpace(cur.Camera) == "" {
			cur.Camera = firstNonEmpty(strings.TrimSpace(locked.Camera), "中近景平视稳拍")
		}
		if strings.TrimSpace(cur.Performance) == "" {
			cur.Performance = firstNonEmpty(strings.TrimSpace(locked.Performance), "主体按情节触发自然反应并完成动作")
		}
		if cur.Shot == 1 && strings.TrimSpace(cur.Evidence) == "" {
			cur.Evidence = firstNonEmpty(strings.TrimSpace(locked.Evidence), "依据已确认商品与场景参考素材执行首镜画面")
		}
		if cur.Shot < total && strings.TrimSpace(cur.Transition) == "" {
			cur.Transition = firstNonEmpty(strings.TrimSpace(locked.Transition), "承接本镜末态动作与视线切入下一镜首帧")
		}
		if inputs != nil && inputs.TextOverlays && cur.Shot == 1 {
			tmp := cur.ViralScriptShot
			normalizeViralOverlay(&tmp, true)
			if tmp.Overlay == "" {
				tmp.Overlay = "精彩看点"
				tmp.OverlayPosition = "top"
			}
			cur.Overlay, cur.OverlayPosition = tmp.Overlay, tmp.OverlayPosition
		}
		if displayOnly {
			cur.Voiceover, cur.Delivery = "", ""
		} else {
			if strings.TrimSpace(locked.Voiceover) != "" {
				cur.Voiceover = locked.Voiceover
			}
			if strings.TrimSpace(cur.Voiceover) != "" && strings.TrimSpace(cur.Delivery) == "" {
				cur.Delivery = "用自然语气，动作词略加重音，逗号处短暂停顿，句末自然收音。"
			}
		}
		cur.Visual = fixRef(cur.Visual)
		cur.Camera = fixRef(cur.Camera)
		cur.Performance = fixRef(cur.Performance)
		cur.Evidence = fixRef(cur.Evidence)
		cur.Transition = fixRef(cur.Transition)
		cur.Voiceover = fixRef(cur.Voiceover)
		cur.Delivery = fixRef(cur.Delivery)
		cur.Sound = fixRef(cur.Sound)
		cur.Framing = fixRef(cur.Framing)
		repaired[i] = cur
	}
	return repaired
}

// compactViralPromptToModelBudget trims non-essential trailing style prose when
// a segment prompt slightly exceeds the target video model's character or byte
// ceiling, avoiding hard submission errors while keeping core shot & image bindings.
func compactViralPromptToModelBudget(
	script ViralScript,
	batchInputs *ViralScriptInputs,
	segment ViralGenerateSegment,
	params VideoReplicationParameters,
	bindings []viralVideoReference,
	styleBinding string,
	chained bool,
	tailIndex int,
	profile *VideoCapabilityConfig,
	interfaceType string,
) string {
	prompt := viralExecutionPrompt(script, batchInputs, segment, params, bindings, styleBinding)
	if viralPromptFits(prompt, chained, tailIndex, params, profile, interfaceType) {
		return prompt
	}
	// First try without verbose styleBinding while retaining explicit image sheet rules.
	sheetOnly := ""
	for _, line := range strings.Split(styleBinding, "\n") {
		if strings.Contains(line, "REFERENCE VIEW") || strings.Contains(line, "@图片") {
			sheetOnly += "\n" + line
		}
	}
	prompt = viralExecutionPrompt(script, batchInputs, segment, params, nil, sheetOnly)
	if viralPromptFits(prompt, chained, tailIndex, params, profile, interfaceType) {
		return prompt
	}
	// Compute exact maximum runes/bytes allowed for `prompt` given `viralFinalPrompt` wrapper overhead.
	emptyFinal := viralFinalPrompt("", chained, tailIndex, params)
	maxRunes := viralSegmentPromptRunes
	if profile != nil && profile.References.PromptMaxChars > 0 {
		overheadRunes := utf8.RuneCountInString(emptyFinal) + 8
		if avail := profile.References.PromptMaxChars - overheadRunes; avail > 80 && avail < maxRunes {
			maxRunes = avail
		}
	}
	clipped := videoReplicationClipRunes(prompt, maxRunes)
	if interfaceType == "nezhagate-seedance-25-30s" {
		overheadBytes := len(emptyFinal) + 16
		maxBytes := max(240, 5000-overheadBytes)
		for len(clipped) > maxBytes && utf8.RuneCountInString(clipped) > 40 {
			r := []rune(clipped)
			clipped = string(r[:len(r)-20])
		}
	}
	// Ensure we did not slice half of an `@图片12` token at the very end.
	if idx := strings.LastIndex(clipped, "@图片"); idx >= 0 && idx+len("@图片") == len(clipped) {
		clipped = strings.TrimSpace(clipped[:idx])
	}
	_ = strconv.Itoa(0)
	_ = slices.Contains([]string(nil), "")
	return clipped
}
