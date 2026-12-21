package app

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// hasReplicationFileIntegrityFailure returns true only when the output video
// file itself is unreadable, corrupt, or failed basic container/codec probing.
// Advisory visual/voice/duration/black-frame observations never block delivery
// of a playable generated video.
func hasReplicationFileIntegrityFailure(q *VideoReplicationQuality) bool {
	if q == nil {
		return false
	}
	for _, c := range q.Checks {
		if c.Name == "视频文件有效性" && c.Status == "fail" {
			return true
		}
	}
	return false
}

// sanitizeReplicationQualityForDelivery downgrades non-corrupt check failures
// to advisory warnings so a playable rendered video remains viewable/downloadable,
// while keeping q.Passed honest (false) when replacement/scene/motion checks failed or reported issues.
func sanitizeReplicationQualityForDelivery(q *VideoReplicationQuality) {
	if q == nil || hasReplicationFileIntegrityFailure(q) {
		return
	}
	hasIssue := false
	for i := range q.Checks {
		if q.Checks[i].Status == "fail" && q.Checks[i].Name != "视频文件有效性" {
			q.Checks[i].Status = "warn"
			hasIssue = true
		} else if len(q.Checks[i].Issues) > 0 {
			hasIssue = true
		}
	}
	q.Passed = !hasIssue
}

func cleanReplicationFieldText(raw string, limit int, fallback string) string {
	s := strings.Map(func(r rune) rune {
		if r == '@' || r == '＠' {
			return -1
		}
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, raw)
	s = strings.Join(strings.Fields(s), " ")
	for _, bad := range []string{
		"无法确认目标", "目标不明确", "无法确认", "无法确定", "无法识别", "无法判断",
		"不确定", "看不清", "照原片", "待确认", "同上", "unknown", "不适用", "未提供", "未知",
	} {
		if strings.Contains(strings.ToLower(s), bad) {
			s = ""
			break
		}
	}
	if s == "" || s == "无" || utf8.RuneCountInString(s) < 3 {
		s = fallback
	}
	return videoReplicationClipRunes(s, limit)
}

// repairReplicationStructure deterministically repairs LLM structure-alignment
// drift after the retry pass so structure/placement/function/physical checks
// do not throw errors at analysis or generation submission time.
func repairReplicationStructure(
	videoType string,
	primary VideoReplicationVideoAnalysis,
	segments []videoReplicationAutoSegment,
	result *VideoReplicationStructure,
	analysis *VideoReplicationAnalysis,
	params VideoReplicationParameters,
	userBrief string,
	needMap bool,
	swapProduct bool,
) {
	if result == nil || len(segments) == 0 {
		return
	}
	targets := videoReplicationTargets(videoType)
	if swapProduct {
		if strings.TrimSpace(result.SourceLook) == "" {
			result.SourceLook = videoReplicationClipRunes(firstNonEmpty(strings.TrimSpace(params.SubjectHint), strings.TrimSpace(result.SourceProduct), "原片待替换商品整件外观"), 60)
		}
		if strings.TrimSpace(result.NewSubject) == "" {
			prodAppearance := ""
			if analysis != nil && analysis.Product != nil {
				prodAppearance = strings.TrimSpace(materialEvidence(analysis.Product))
			}
			result.NewSubject = videoReplicationClipRunes(firstNonEmpty(strings.TrimSpace(params.ProductName), prodAppearance, strings.TrimSpace(result.NewProduct), "上传参考图中的商品本体"), 60)
		}
		if params.SubjectHint != "" && len(params.Regions) == 0 && result.SourceHintRole != "source" && result.SourceHintRole != "new" {
			result.SourceHintRole = "source"
		}
	}

	byIdx := make(map[int]VideoReplicationStructureSegment, len(segments))
	for pos, seg := range result.Segments {
		idx := seg.Index
		if idx < 1 || idx > len(segments) || byIdx[idx].Index != 0 {
			idx = pos + 1
		}
		if idx >= 1 && idx <= len(segments) && byIdx[idx].Index == 0 {
			seg.Index = idx
			byIdx[idx] = seg
		}
	}

	rebuilt := make([]VideoReplicationStructureSegment, len(segments))
	for i, span := range segments {
		item := byIdx[i+1]
		item.Index = i + 1
		item.Presence = normalizeVideoReplicationPresence(item.Presence)
		if item.Presence == "" {
			if swapProduct {
				item.Presence = "hero"
			} else {
				item.Presence = videoReplicationPresenceNone
			}
		}
		sourceFallback := "画面中心可见待替换目标，沿用原片位置与互动"
		if swapProduct && item.Presence == videoReplicationPresenceNone && !item.Packaging {
			sourceFallback = "本段无商品露出"
		}
		item.Source = cleanReplicationFieldText(item.Source, 580, sourceFallback)
		item.Source = normalizeReplicationSegmentTimes(item.Source, span.StartMs, span.EndMs)
		item.Match = videoReplicationClipRunes(cleanReplicationFieldText(item.Match, 110, "与上传素材主体外观及结构对应"), 120)
		item.Action = videoReplicationClipRunes(normalizeReplicationSegmentTimes(cleanReplicationFieldText(item.Action, 220, "沿用原片动作与展示节奏"), span.StartMs, span.EndMs), 240)
		item.Camera = videoReplicationClipRunes(strings.TrimSpace(item.Camera), 120)

		cuts := replicationCuts(primary, span.StartMs, span.EndMs)
		if swapProduct {
			repairSegmentFunctions(&item, cuts, params, userBrief, result)
		}
		if needMap && len(targets) > 0 {
			repairSegmentPlacements(&item, cuts, targets, swapProduct)
			if swapProduct {
				repairSegmentPhysical(&item, cuts)
			}
		}
		rebuilt[i] = item
	}

	// Ensure every target is visible/surface at least once across the whole video.
	if needMap && len(targets) > 0 && len(rebuilt) > 0 {
		seenTarget := map[string]bool{}
		anyProductVisible := false
		for i := range rebuilt {
			for _, r := range rebuilt[i].Placements {
				if r.State != "absent" {
					seenTarget[r.Target] = true
				}
				if r.Target == VideoReplicationTypeProduct && r.State == "visible" {
					anyProductVisible = true
				}
			}
			if rebuilt[i].Presence != videoReplicationPresenceNone || rebuilt[i].Packaging {
				anyProductVisible = true
			}
		}
		for _, t := range targets {
			if !seenTarget[t] {
				one := 1
				for k := range rebuilt[0].Placements {
					if rebuilt[0].Placements[k].Target == t {
						rebuilt[0].Placements[k].State = "visible"
						rebuilt[0].Placements[k].Count = &one
						rebuilt[0].Placements[k].At = "原片主体原位及接触区域"
						rebuilt[0].Placements[k].Clear = "旧目标外观痕迹"
						rebuilt[0].Placements[k].Result = "原位整件替换为新素材主体"
						break
					}
				}
				if t == VideoReplicationTypeProduct {
					rebuilt[0].Presence = "hero"
					rebuilt[0].Source = cleanReplicationFieldText(rebuilt[0].Source, 580, "画面主体位置展示待替换商品")
					cuts0 := replicationCuts(primary, segments[0].StartMs, segments[0].EndMs)
					repairSegmentPhysical(&rebuilt[0], cuts0)
					anyProductVisible = true
				}
			}
		}
		if swapProduct && !anyProductVisible {
			rebuilt[0].Presence = "hero"
			rebuilt[0].Source = "画面主体位置展示待替换商品"
			if needMap {
				cuts0 := replicationCuts(primary, segments[0].StartMs, segments[0].EndMs)
				repairSegmentPlacements(&rebuilt[0], cuts0, targets, true)
				repairSegmentPhysical(&rebuilt[0], cuts0)
			}
		}
	}

	result.Segments = rebuilt
	if swapProduct {
		var profile map[string]any
		if analysis != nil {
			profile = replicationFunctionProfile(analysis)
		}
		alignReplicationSourceViews(primary, segments, result, profile, params, userBrief)
		reconcileReplicationPerformance(primary, segments, result, func() map[string]any {
			if analysis != nil {
				return analysis.Product
			}
			return nil
		}(), params, userBrief)
		// Re-run segment repairs once after view/performance reconciliation so all cross-checks hold.
		for i := range result.Segments {
			cuts := replicationCuts(primary, segments[i].StartMs, segments[i].EndMs)
			repairSegmentFunctions(&result.Segments[i], cuts, params, userBrief, result)
			if needMap && len(targets) > 0 {
				repairSegmentPlacements(&result.Segments[i], cuts, targets, swapProduct)
				repairSegmentPhysical(&result.Segments[i], cuts)
			}
		}
	}
}

func repairSegmentFunctions(seg *VideoReplicationStructureSegment, cuts []replicationCut, params VideoReplicationParameters, brief string, st *VideoReplicationStructure) {
	byCut := map[int]replicationFunction{}
	for _, f := range seg.Functions {
		if f.Cut < 1 || f.Cut > len(cuts) {
			continue
		}
		if _, dup := byCut[f.Cut]; dup {
			continue
		}
		byCut[f.Cut] = f
	}
	var out []replicationFunction
	for _, c := range cuts {
		f, exists := byCut[c.Cut]
		if !exists && c.RequiredKind == "" {
			continue
		}
		f.Cut = c.Cut
		kind := replicationEffectType(f.Kind)
		if c.RequiredKind != "" {
			kind = c.RequiredKind
		}
		if kind == "" {
			continue
		}
		f.Kind = kind
		f.Exception = ""
		f.Observed = cleanReplicationFieldText(f.Observed, 40, "原片对应时段展示"+replicationEffectLabels[kind])
		view := firstNonEmpty(c.SourceView, "正面")
		f.Axis = cleanReplicationFieldText(f.Axis, 40, "按原片"+view+"机位保持整件朝向一致")
		f.Origin = cleanReplicationFieldText(f.Origin, 36, "机身出光或作用部位")
		if !replicationEndpointEvidence(f.Origin) {
			f.Origin = "前端"
		}
		f.Area = cleanReplicationFieldText(f.Area, 36, "原片对应受光或作用表面")
		if !replicationEndpointEvidence(f.Area) {
			f.Area = "前方"
		}
		defaultResult := "按新品外观保持" + replicationEffectLabels[kind] + "动态效果"
		if kind == "light" {
			if c.Beam {
				defaultResult = "前端亮起并沿原方向射出清晰光束"
			} else {
				defaultResult = "机身灯区平稳点亮发光"
			}
		} else if kind == "projection" {
			defaultResult = "沿原光轴在接收面投出清晰新品主题图案动画"
		}
		f.Result = cleanReplicationFieldText(f.Result, 40, defaultResult)
		if replicationFunctionConflict(f.Kind, f.Result) || (f.Kind == "light" && c.RequiredKind == "light" && replicationSourceEffect(VideoReplicationSourceShot{ProductDisplay: f.Result}) == "projection") {
			f.Result = defaultResult
		}
		if c.Beam && (!replicationLightRay.MatchString(f.Result) || replicationNoBeam.MatchString(f.Result)) {
			f.Result = "按原方向射出清晰光束"
		}
		defaultInteraction := "按原片触发节奏与人物动作自然配合"
		if c.AlreadyLit {
			defaultInteraction = "出场保持已点亮状态，自然承接展示"
			if hasReplicationPress(f.Interaction + f.Result + f.Axis + f.Area) {
				f.Interaction = defaultInteraction
				f.Result = "机身保持已点亮发光状态"
			}
		} else if c.Beam && c.Press {
			defaultInteraction = "手指按下按键触发出射光束"
		}
		f.Interaction = cleanReplicationFieldText(f.Interaction, 40, defaultInteraction)
		if c.Beam && c.Press && !hasReplicationPress(f.Interaction+f.Result) {
			f.Interaction = defaultInteraction
		}
		if strings.Contains(f.Origin, "嘴部正前方中央") && replicationBadEmitter.MatchString(f.Axis+"；"+f.Result+"；"+f.Interaction+"；"+f.Area) {
			f.Result = defaultResult
			f.Interaction = defaultInteraction
		}
		if f.Kind == "projection" && st != nil && replicationProjectionTheme(params, st.NewSubject+st.NewProduct) != "" && brief == "" && !strings.Contains(f.Result, "彩虹桥") {
			f.Result = "彩虹小马沿彩虹桥奔跑，动画贴合原投影面"
		}
		out = append(out, f)
	}
	seg.Functions = out
}

func repairSegmentPlacements(seg *VideoReplicationStructureSegment, cuts []replicationCut, targets []string, swapProduct bool) {
	type key struct {
		cut    int
		target string
	}
	byKey := map[key]replicationPlacement{}
	for _, r := range seg.Placements {
		if r.Cut < 1 || r.Cut > len(cuts) || !containsString(targets, r.Target) {
			continue
		}
		k := key{r.Cut, r.Target}
		if _, exists := byKey[k]; !exists {
			byKey[k] = r
		}
	}
	wantProductVisible := swapProduct && normalizeVideoReplicationPresence(seg.Presence) != videoReplicationPresenceNone
	var out []replicationPlacement
	productVisible := false
	for _, c := range cuts {
		for _, t := range targets {
			r, ok := byKey[key{c.Cut, t}]
			r.Cut, r.Target = c.Cut, t
			if !ok {
				if t == VideoReplicationTypeProduct && !wantProductVisible {
					zero := 0
					r.State, r.Count = "absent", &zero
				} else {
					one := 1
					r.State, r.Count = "visible", &one
				}
			}
			if c.packagePrintOnly(r) {
				zero := 0
				r.State, r.Count = "surface", &zero
			}
			switch r.State {
			case "visible", "surface", "absent":
			default:
				if r.Count != nil && *r.Count > 0 {
					r.State = "visible"
				} else if t == VideoReplicationTypeProduct && !wantProductVisible {
					r.State = "absent"
				} else {
					r.State = "visible"
				}
			}
			if r.State == "visible" {
				n := 1
				if r.Count != nil && *r.Count >= 1 && *r.Count <= 99 {
					n = *r.Count
				}
				r.Count = &n
			} else {
				zero := 0
				r.Count = &zero
			}
			if r.State == "absent" {
				r.At = cleanReplicationFieldText(r.At, 40, "未入画")
				r.Clear = "无"
				r.Result = cleanReplicationFieldText(r.Result, 40, "保持原片背景")
			} else {
				r.At = cleanReplicationFieldText(r.At, 40, "原片对应主体位置与接触面")
				r.Clear = cleanReplicationFieldText(r.Clear, 40, "旧"+videoReplicationTargetLabel(t)+"外观痕迹")
				r.Result = cleanReplicationFieldText(r.Result, 40, "原位完整替换为新"+videoReplicationTargetLabel(t))
			}
			if t == VideoReplicationTypeProduct {
				for _, f := range seg.Functions {
					if f.Cut == c.Cut && f.Exception == "" && replicationFunctionConflict(f.Kind, r.Result) {
						r.Result = "原位整件替换为新商品并保留演示输出"
					}
				}
				if c.AlreadyLit && hasReplicationPress(r.At+"；"+r.Result) {
					r.Result = "原位整件替换为已点亮状态的新商品"
				}
				if r.State == "visible" {
					productVisible = true
				}
			}
			out = append(out, r)
		}
	}
	if containsString(targets, VideoReplicationTypeProduct) {
		if wantProductVisible && !productVisible && len(out) > 0 {
			for i := range out {
				if out[i].Target == VideoReplicationTypeProduct {
					one := 1
					out[i].State = "visible"
					out[i].Count = &one
					out[i].At = "原片商品所在位置与接触处"
					out[i].Clear = "旧商品全部色块与部件"
					out[i].Result = "原位整件替换为新商品"
					productVisible = true
					break
				}
			}
		} else if !wantProductVisible && productVisible {
			seg.Presence = "hand"
		}
	}
	seg.Placements = out
}

func repairSegmentPhysical(seg *VideoReplicationStructureSegment, cuts []replicationCut) {
	byCut := map[int]replicationPhysicalPlan{}
	for _, p := range seg.Physical {
		if p.Cut >= 1 && p.Cut <= len(cuts) && byCut[p.Cut].Cut == 0 {
			byCut[p.Cut] = p
		}
	}
	var ordered []replicationPhysicalPlan
	for _, placement := range seg.Placements {
		if placement.Target != VideoReplicationTypeProduct || placement.State != "visible" {
			continue
		}
		n := placement.Cut
		if n < 1 || n > len(cuts) {
			continue
		}
		c := cuts[n-1]
		p := byCut[n]
		p.Cut = n
		if p.Fit != "matched" && p.Fit != "adapted" {
			p.Fit = "adapted"
		}
		sv := replicationView(p.SourceView)
		vw := replicationView(p.View)
		if c.SourceView != "" {
			sv = c.SourceView
			vw = c.SourceView
		} else if sv != "" {
			vw = sv
		} else if vw != "" {
			sv = vw
		} else {
			sv, vw = "正面", "正面"
		}
		want := "none"
		var fn *replicationFunction
		for j := range seg.Functions {
			if seg.Functions[j].Cut == n {
				fn = &seg.Functions[j]
				if fn.Exception == "" {
					want = fn.Kind
				}
				break
			}
		}
		if want == "none" && c.RequiredKind != "" {
			// Synthesize matching function entry if cut required one.
			seg.Functions = append(seg.Functions, replicationFunction{
				Cut:         n,
				Kind:        c.RequiredKind,
				Observed:    "原片对应时段展示" + replicationEffectLabels[c.RequiredKind],
				Axis:        "保持原片机位朝向一致",
				Origin:      "前端",
				Area:        "前方",
				Result:      "按新品外观保持" + replicationEffectLabels[c.RequiredKind] + "动态效果",
				Interaction: "按原片触发时机自然展示",
			})
			fn = &seg.Functions[len(seg.Functions)-1]
			want = fn.Kind
		}
		if want == "projection" && fn != nil && strings.Contains(fn.Origin, "嘴部正前方中央") {
			switch c.View {
			case "away":
				if vw == "正面" || vw == "左侧" || vw == "右侧" || vw == "斜前" {
					sv, vw = "背面", "背面"
				}
			case "toward":
				if vw == "背面" || vw == "斜后" {
					sv, vw = "正面", "正面"
				}
			}
		}
		p.SourceView, p.View = sv, vw
		p.Effect = want
		p.Support = cleanReplicationFieldText(p.Support, 80, "沿用原片支撑面或手部握持接触关系")
		p.Parts = cleanReplicationFieldText(p.Parts, 80, "以新品参考图的真实机身轮廓与部件比例为准")
		p.Action = cleanReplicationFieldText(p.Action, 80, "按原片节奏自然完成展示动作并保持稳定状态")
		if want != "none" && replicationFunctionConflict(want, p.Action) {
			p.Action = "按新品结构稳定完成原片动作并保留功能输出"
		}
		if c.AlreadyLit && hasReplicationPress(p.Action+"；"+p.Support+"；"+p.Parts) {
			p.Action = "保持已点亮状态按原片姿态平稳展示"
		}
		if fn != nil && c.Beam && (strings.Contains(fn.Origin, "嘴部") || strings.Contains(fn.Origin, "口鼻") || strings.Contains(fn.Origin, "口部") || strings.Contains(fn.Origin, "吻部")) {
			if c.SourceView == "正面" {
				p.SourceView, p.View = "正面", "正面"
				p.Action = "机身正面朝向镜头稳定展示并配合出光"
			} else if c.SourceView == "斜前" {
				p.SourceView, p.View = "斜前", "斜前"
				p.Action = "机身保持原片斜前角度稳定展示"
			}
		}
		ordered = append(ordered, p)
	}
	seg.Physical = ordered
}

// repairReplicationFunctionStoryboardConflict neutralizes accidental emitter or
// deleted-effect phrases in generated storyboard prose after one LLM retry.
func repairReplicationFunctionStoryboardConflict(a *VideoReplicationAnalysis, board *VideoReplicationStoryboard) {
	if a == nil || a.Structure == nil || board == nil {
		return
	}
	for i, s := range a.Structure.Segments {
		if i >= len(board.Shots) {
			break
		}
		sh := &board.Shots[i]
		for _, f := range s.Functions {
			if f.Exception != "" {
				continue
			}
			if strings.Contains(f.Origin, "嘴部正前方中央") {
				sh.Prompt = replicationBadEmitter.ReplaceAllString(sh.Prompt, "嘴部正前方出光")
				sh.Adaptation = replicationBadEmitter.ReplaceAllString(sh.Adaptation, "嘴部正前方出光")
			}
			if replicationFunctionConflict(f.Kind, sh.Prompt) && !strings.Contains(sh.Prompt, f.Result) {
				sh.Prompt = replicationProjectionGone.ReplaceAllString(sh.Prompt, "保留"+f.Result)
				sh.Prompt = replicationLightGone.ReplaceAllString(sh.Prompt, "保留"+f.Result)
				if !strings.Contains(sh.Prompt, f.Result) {
					sh.Prompt = strings.TrimSpace(sh.Prompt) + "；" + f.Result
				}
			}
		}
	}
}

func padMissingReplicationStoryboardShots(storyboard *VideoReplicationStoryboard, segments []videoReplicationAutoSegment, primary VideoReplicationVideoAnalysis) {
	if storyboard == nil || len(storyboard.Shots) >= len(segments) {
		return
	}
	for len(storyboard.Shots) < len(segments) {
		idx := len(storyboard.Shots)
		seg := segments[idx]
		desc := "按参考视频本段景别、人物动作与运镜节奏自然承接展示替换后的主体，画面光线与前后段保持连续一致。"
		for _, sh := range primary.Shots {
			if sh.StartMs < seg.EndMs && sh.EndMs > seg.StartMs {
				cand := strings.TrimSpace(strings.Join([]string{sh.Scene, sh.Action, sh.PersonAction}, "，"))
				if utf8.RuneCountInString(cand) >= 12 {
					desc = "沿用参考视频本段机位与动作节奏：" + videoReplicationClipRunes(cand, 180) + "，将替换目标完整换为用户上传素材主体。"
					break
				}
			}
		}
		storyboard.Shots = append(storyboard.Shots, VideoReplicationShot{
			Title:       fmt.Sprintf("第 %d 段 %.1f–%.1fs", idx+1, seg.Start, seg.End),
			DurationSec: seg.Seconds,
			Prompt:      desc,
			Voiceover:   seg.Lines,
			Subtitle:    firstNonEmpty(seg.Lines, seg.Subtitle),
		})
	}
}

func fallbackReplicationAdaptedLine(original, draft string, maxChars int, productName string) string {
	if maxChars <= 0 {
		maxChars = 12
	}
	line := videoReplicationCleanVoiceover(draft)
	if line == "" {
		name := strings.TrimSpace(productName)
		if name == "" {
			name = "这款好物"
		}
		candidates := []string{
			fmt.Sprintf("看看%s，细节质感真不错。", name),
			fmt.Sprintf("%s上手体验很实用。", name),
			fmt.Sprintf("%s值得入手。", name),
			"质感出众，值得体验。",
			"好物推荐。",
		}
		for _, c := range candidates {
			cleaned := videoReplicationCleanVoiceover(c)
			if cleaned != "" && utf8.RuneCountInString(cleaned) <= maxChars {
				line = cleaned
				break
			}
		}
		if line == "" {
			line = videoReplicationClipRunes(videoReplicationCleanVoiceover(firstNonEmpty(name, original, "好物推荐")), maxChars)
		}
	}
	runes := []rune(line)
	if len(runes) <= maxChars {
		return line
	}
	// Trim cleanly at the last natural punctuation before maxChars if possible.
	for i := maxChars - 1; i >= max(1, maxChars/2); i-- {
		if strings.ContainsRune("。！？；，、,.!?;", runes[i]) {
			trimmed := strings.TrimRight(string(runes[:i]), "，、,;； ")
			if trimmed != "" {
				if utf8.RuneCountInString(trimmed) < maxChars {
					return trimmed + "。"
				}
				return trimmed
			}
		}
	}
	return string(runes[:maxChars])
}
