package app

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"yingce/backend/internal/model"
)

type viralRecognizedMaterial struct {
	Index       int    `json:"index"`
	Description string `json:"description"`
}

type viralRecognitionProfileResult struct {
	Materials                   []viralRecognizedMaterial `json:"materials"`
	Insight                     ViralInsight              `json:"insight"`
	CreativeBrief               *ViralCreativeBrief       `json:"creativeBrief"`
	SuggestedConflictResolution string                    `json:"suggestedConflictResolution"`
	Demo                        []viralDemoStep           `json:"demo"`
	ProductFacts                *ProductFactProfile       `json:"productFacts,omitempty"`
}

func isValidViralCreativeMedium(medium string) bool {
	switch medium {
	case "live-action", "animation-2d", "animation-3d", "stop-motion", "mixed", "unknown":
		return true
	default:
		return false
	}
}

func containsAnyTerm(text string, terms ...string) bool {
	for _, term := range terms {
		if term != "" && strings.Contains(text, term) {
			return true
		}
	}
	return false
}

// inferRecognizedViralMedium converts free-form or composite medium labels produced by
// multimodal LLMs (e.g. "生活实拍结合全息", "真人实拍+CG特效", "3D渲染", or a copied schema string)
// into one of the 6 canonical ViralCreativeBrief.Medium tokens.
func inferRecognizedViralMedium(raw string, p *VideoReplicationParameters, reference *ViralCreativeBrief, fallbackLive bool) string {
	probe := &ViralCreativeBrief{Version: 1, Medium: raw}
	normalizeViralCreativeBrief(probe)
	if strings.TrimSpace(raw) != "" && isValidViralCreativeMedium(probe.Medium) {
		return probe.Medium
	}
	lower := strings.ToLower(strings.TrimSpace(raw))
	// LLMs occasionally echo the enum list verbatim from the JSON schema.
	if strings.Contains(lower, "live-action|animation-2d") || strings.Contains(lower, "live-action/animation-2d") {
		lower = ""
	}
	hasLive := containsAnyTerm(lower, "实拍", "真人", "写实", "生活", "日常", "手持", "摄影", "纪录", "live", "photo", "real")
	hasStylized := containsAnyTerm(lower, "全息", "cg", "特效", "动画", "3d", "2d", "科幻", "扫描", "粒子", "线框", "混合", "结合", "叠加", "hologra", "vfx", "anim", "mixed", "render", "三维", "二维", "手绘", "卡通", "动漫", "插画", "水彩", "水墨", "mg")
	switch {
	case hasLive && hasStylized:
		return "mixed"
	case containsAnyTerm(lower, "定格", "黏土", "粘土", "木偶", "折纸", "stop-motion", "stop motion", "stopmotion"):
		return "stop-motion"
	case containsAnyTerm(lower, "全息", "vfx", "特效", "hologra", "混合", "mixed"):
		return "mixed"
	case containsAnyTerm(lower, "3d", "三维", "cg", "cgi", "渲染", "建模"):
		return "animation-3d"
	case containsAnyTerm(lower, "2d", "二维", "手绘", "卡通", "动漫", "插画", "水彩", "水墨", "mg", "anim"):
		return "animation-2d"
	case hasLive:
		return "live-action"
	}
	if reference != nil && isValidViralCreativeMedium(reference.Medium) && reference.Medium != "unknown" {
		return reference.Medium
	}
	if p != nil && p.Viral != nil {
		if p.Viral.CreativeBrief != nil {
			userBrief := *p.Viral.CreativeBrief
			normalizeViralCreativeBrief(&userBrief)
			if isValidViralCreativeMedium(userBrief.Medium) && userBrief.Medium != "unknown" {
				return userBrief.Medium
			}
		}
		if isScienceCommerceChoice(p.Viral.StudioChoices) {
			return "mixed"
		}
		hint := strings.ToLower(p.Viral.VideoStyle + " " + p.Viral.Supplement)
		switch {
		case containsAnyTerm(hint, "全息") && containsAnyTerm(hint, "实拍", "真人", "带货"):
			return "mixed"
		case containsAnyTerm(hint, "定格动画", "黏土动画", "粘土动画"):
			return "stop-motion"
		case containsAnyTerm(hint, "三维动画", "3d动画"):
			return "animation-3d"
		case containsAnyTerm(hint, "二维动画", "2d动画", "手绘动画", "动漫"):
			return "animation-2d"
		}
	}
	if fallbackLive {
		return "live-action"
	}
	return "unknown"
}

func normalizeViralEvidenceConfidence(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "high", "高", "较高", "确定", "较确定":
		return "high"
	case "low", "低", "较低", "不确定", "弱":
		return "low"
	default:
		return "medium"
	}
}

func sanitizeViralBriefList(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := make([]string, 0, min(12, len(values)))
	seen := make(map[string]bool, len(values))
	for _, value := range values {
		trimmed := videoReplicationClipRunes(strings.TrimSpace(value), 600)
		if trimmed == "" || seen[trimmed] {
			continue
		}
		seen[trimmed] = true
		out = append(out, trimmed)
		if len(out) == 12 {
			break
		}
	}
	return out
}

// sanitizeReferenceViralCreativeBrief normalizes LLM formatting drift on reference-video
// observation profiles without masking fabricated timestamps (End > video duration).
func sanitizeReferenceViralCreativeBrief(brief *ViralCreativeBrief, videos []VideoReplicationVideoAnalysis) {
	if brief == nil {
		return
	}
	brief.Version = 1
	normalizeViralCreativeBrief(brief)
	if !isValidViralCreativeMedium(brief.Medium) {
		brief.Medium = inferRecognizedViralMedium(brief.Medium, nil, nil, false)
	}
	brief.Genre = videoReplicationClipRunes(strings.TrimSpace(brief.Genre), 600)
	brief.Era = videoReplicationClipRunes(strings.TrimSpace(brief.Era), 600)
	brief.World = videoReplicationClipRunes(strings.TrimSpace(brief.World), 600)
	brief.VisualStyle = videoReplicationClipRunes(strings.TrimSpace(brief.VisualStyle), 600)
	brief.ArtDirection = videoReplicationClipRunes(strings.TrimSpace(brief.ArtDirection), 600)
	brief.Characters = videoReplicationClipRunes(strings.TrimSpace(brief.Characters), 600)
	brief.Performance = videoReplicationClipRunes(strings.TrimSpace(brief.Performance), 600)
	brief.Sound = videoReplicationClipRunes(strings.TrimSpace(brief.Sound), 600)
	brief.Preserve = sanitizeViralBriefList(brief.Preserve)
	brief.Adapt = sanitizeViralBriefList(brief.Adapt)
	brief.Uncertainty = sanitizeViralBriefList(brief.Uncertainty)
	brief.Conflicts = sanitizeViralBriefList(brief.Conflicts)
	if len(brief.Evidence) > 24 {
		brief.Evidence = brief.Evidence[:24]
	}
	for i := range brief.Evidence {
		if brief.Evidence[i].Video == 0 && len(videos) == 1 {
			brief.Evidence[i].Video = 1
		}
		brief.Evidence[i].Observation = videoReplicationClipRunes(strings.TrimSpace(brief.Evidence[i].Observation), 600)
		brief.Evidence[i].Confidence = normalizeViralEvidenceConfidence(brief.Evidence[i].Confidence)
	}
}

// sanitizeRecognizedViralCreativeBrief guarantees that AI-generated CreativeBrief output
// during Step 1 product recognition satisfies validateViralCreativeBrief across all
// templates, styles, and image-only or video-backed projects.
func sanitizeRecognizedViralCreativeBrief(brief *ViralCreativeBrief, p VideoReplicationParameters, reference *ViralCreativeBrief, videos []VideoReplicationVideoAnalysis, insight ViralInsight) *ViralCreativeBrief {
	var out ViralCreativeBrief
	switch {
	case brief != nil:
		out = *brief
	case p.Viral != nil && p.Viral.CreativeBrief != nil:
		out = *p.Viral.CreativeBrief
	case reference != nil:
		out = *reference
	}
	out.Version = 1
	out.Medium = inferRecognizedViralMedium(out.Medium, &p, reference, len(videos) == 0)
	scene := ""
	if p.Viral != nil {
		scene = strings.TrimSpace(p.Viral.Scene)
	}
	if strings.TrimSpace(out.Genre) == "" {
		if reference != nil && strings.TrimSpace(reference.Genre) != "" {
			out.Genre = reference.Genre
		} else if p.Viral != nil && isScienceCommerceChoice(p.Viral.StudioChoices) {
			out.Genre = "科普带货短片"
		} else {
			out.Genre = firstNonEmpty(scene, insight.Category, "商品实拍种草")
		}
	}
	if strings.TrimSpace(out.VisualStyle) == "" {
		if reference != nil && strings.TrimSpace(reference.VisualStyle) != "" {
			out.VisualStyle = reference.VisualStyle
		} else if p.Viral != nil && strings.TrimSpace(p.Viral.VideoStyle) != "" && p.Viral.VideoStyle != "不限定" {
			out.VisualStyle = p.Viral.VideoStyle
		} else {
			out.VisualStyle = "清晰自然布光，突出商品真实色彩、材质与细节轮廓"
		}
	}
	out.Genre = videoReplicationClipRunes(strings.TrimSpace(out.Genre), 600)
	out.Era = videoReplicationClipRunes(strings.TrimSpace(out.Era), 600)
	out.World = videoReplicationClipRunes(strings.TrimSpace(out.World), 600)
	out.VisualStyle = videoReplicationClipRunes(strings.TrimSpace(out.VisualStyle), 600)
	out.ArtDirection = videoReplicationClipRunes(strings.TrimSpace(out.ArtDirection), 600)
	out.Characters = videoReplicationClipRunes(strings.TrimSpace(out.Characters), 600)
	out.Performance = videoReplicationClipRunes(strings.TrimSpace(out.Performance), 600)
	out.Sound = videoReplicationClipRunes(strings.TrimSpace(out.Sound), 600)
	out.Preserve = sanitizeViralBriefList(out.Preserve)
	out.Adapt = sanitizeViralBriefList(out.Adapt)
	out.Uncertainty = sanitizeViralBriefList(out.Uncertainty)
	out.Conflicts = sanitizeViralBriefList(out.Conflicts)

	if len(videos) == 0 {
		out.Evidence = nil
		return &out
	}
	cleaned := make([]ViralCreativeEvidence, 0, min(24, len(out.Evidence)))
	for _, ev := range out.Evidence {
		if ev.Video == 0 && len(videos) == 1 {
			ev.Video = 1
		}
		obs := videoReplicationClipRunes(strings.TrimSpace(ev.Observation), 600)
		if ev.Video < 1 || ev.Video > len(videos) || math.IsNaN(ev.Start) || math.IsNaN(ev.End) || math.IsInf(ev.Start, 0) || math.IsInf(ev.End, 0) || ev.Start < 0 || ev.End <= ev.Start || obs == "" {
			continue
		}
		maxSec := float64(videos[ev.Video-1].DurationMs)/1000 + 0.1
		if videos[ev.Video-1].DurationMs > 0 && ev.End > maxSec {
			continue
		}
		cleaned = append(cleaned, ViralCreativeEvidence{
			Video:       ev.Video,
			Start:       ev.Start,
			End:         ev.End,
			Observation: obs,
			Confidence:  normalizeViralEvidenceConfidence(ev.Confidence),
		})
		if len(cleaned) == 24 {
			break
		}
	}
	if len(cleaned) == 0 && reference != nil && len(reference.Evidence) > 0 {
		for _, ev := range reference.Evidence {
			obs := videoReplicationClipRunes(strings.TrimSpace(ev.Observation), 600)
			if ev.Video >= 1 && ev.Video <= len(videos) && !math.IsNaN(ev.Start) && !math.IsNaN(ev.End) && !math.IsInf(ev.Start, 0) && !math.IsInf(ev.End, 0) && ev.Start >= 0 && ev.End > ev.Start && obs != "" {
				cleaned = append(cleaned, ViralCreativeEvidence{
					Video:       ev.Video,
					Start:       ev.Start,
					End:         ev.End,
					Observation: obs,
					Confidence:  normalizeViralEvidenceConfidence(ev.Confidence),
				})
				if len(cleaned) == 24 {
					break
				}
			}
		}
	}
	out.Evidence = cleaned
	hasUserScene := false
	userSupp := ""
	if p.Viral != nil {
		userSupp = p.Viral.Supplement
	}
	sanitizeRawEnvFromCreativeBrief(&out, nil, hasUserScene, userSupp)
	return &out
}

func defaultStudioConflictResolution(brief *ViralCreativeBrief, insight ViralInsight, p VideoReplicationParameters) string {
	product := firstNonEmpty(strings.TrimSpace(p.ProductName), strings.TrimSpace(insight.Name), "当前商品")
	genre := "选定题材与视觉风格"
	if brief != nil && strings.TrimSpace(brief.Genre) != "" {
		genre = strings.TrimSpace(brief.Genre)
	}
	return videoReplicationClipRunes(fmt.Sprintf("优先保留%s的叙事设定与画面风格，将%s作为推动情节转折与解决具体问题的关键实物自然融入，保持商品真实外观与可验证用法，不硬加穿越或虚构功效。", genre, product), 450)
}

func resolveViralMaterialDescriptions(raw []viralRecognizedMaterial, products []model.VideoReplicationAsset, start, end int) ([]string, bool) {
	_ = products
	count := end - start
	if count <= 0 {
		return nil, true
	}
	tryMatch := func(matchIndex func(slot int, index int) bool) ([]string, bool) {
		out := make([]string, count)
		used := make([]bool, len(raw))
		for slot := 0; slot < count; slot++ {
			for j, item := range raw {
				desc := strings.TrimSpace(item.Description)
				if !used[j] && desc != "" && matchIndex(slot, item.Index) {
					out[slot] = desc
					used[j] = true
					break
				}
			}
			if out[slot] == "" {
				return out, false
			}
		}
		return out, true
	}
	// 1. Complete 1-based global index (start+1 .. end).
	if out, ok := tryMatch(func(slot, idx int) bool { return idx == start+slot+1 }); ok {
		return out, true
	}
	// 2. Complete 1-based batch-relative index (1 .. count) when start > 0.
	if start > 0 {
		if out, ok := tryMatch(func(slot, idx int) bool { return idx == slot+1 }); ok {
			return out, true
		}
	}
	// 3. Complete 0-based global or batch-relative index (start .. end-1 or 0 .. count-1).
	if out, ok := tryMatch(func(slot, idx int) bool { return idx == start+slot }); ok {
		return out, true
	}
	if start > 0 {
		if out, ok := tryMatch(func(slot, idx int) bool { return idx == slot }); ok {
			return out, true
		}
	}
	// 4. Complete positional match when the model returned one entry per image in order.
	if len(raw) == count {
		out := make([]string, count)
		allNonEmpty := true
		for slot := 0; slot < count; slot++ {
			desc := strings.TrimSpace(raw[slot].Description)
			if desc == "" {
				allNonEmpty = false
				break
			}
			out[slot] = desc
		}
		if allNonEmpty {
			return out, true
		}
	}
	// 5. Partial best-effort match (for retry/fallback paths).
	out := make([]string, count)
	used := make([]bool, len(raw))
	for slot := 0; slot < count; slot++ {
		want := start + slot + 1
		for j, item := range raw {
			desc := strings.TrimSpace(item.Description)
			if !used[j] && item.Index == want && desc != "" {
				out[slot] = desc
				used[j] = true
				break
			}
		}
	}
	if len(raw) == count {
		for slot := 0; slot < count; slot++ {
			if out[slot] == "" && !used[slot] {
				out[slot] = strings.TrimSpace(raw[slot].Description)
			}
		}
	}
	return out, false
}

func fallbackViralMaterialDescription(asset model.VideoReplicationAsset, insight ViralInsight, p VideoReplicationParameters) string {
	var parts []string
	name := firstNonEmpty(strings.TrimSpace(p.ProductName), strings.TrimSpace(insight.Name), strings.TrimSpace(p.SubjectHint), strings.TrimSpace(asset.Name))
	if name != "" {
		parts = append(parts, name)
	}
	if strings.TrimSpace(insight.Category) != "" {
		parts = append(parts, "类目："+strings.TrimSpace(insight.Category))
	}
	if strings.TrimSpace(insight.Identity) != "" {
		parts = append(parts, strings.TrimSpace(insight.Identity))
	}
	for _, feat := range insight.Features {
		cleaned := strings.TrimSpace(feat)
		if cleaned != "" {
			parts = append(parts, cleaned)
		}
		if len(parts) >= 5 {
			break
		}
	}
	if len(parts) == 0 {
		return ""
	}
	desc := strings.Join(parts, "，") + "，保持原图商品外观、配色与结构比例一致。"
	if asset.Category == model.VideoReplicationAssetProductImage && !strings.HasPrefix(desc, "【") {
		return "【商品】" + desc
	}
	return desc
}

func enrichRecognizedViralInsight(insight *ViralInsight, materials []ViralMaterialAnalysis, p VideoReplicationParameters) {
	if insight == nil {
		return
	}
	if strings.TrimSpace(insight.Name) == "" {
		insight.Name = videoReplicationClipRunes(firstNonEmpty(strings.TrimSpace(p.ProductName), strings.TrimSpace(p.SubjectHint)), 60)
	}
	if strings.TrimSpace(insight.Identity) == "" {
		for _, m := range materials {
			if strings.HasPrefix(m.Description, "【商品】") {
				summary := strings.TrimSpace(strings.TrimPrefix(m.Description, "【商品】"))
				if summary != "" {
					insight.Identity = videoReplicationClipRunes(summary, 120)
					break
				}
			}
		}
	}
}

func (s *Service) callViralRecognitionProfile(
	baseCtx context.Context,
	streamCtx context.Context,
	cfg ecommerceProviderConfig,
	projectID string,
	system string,
	prompt string,
	images []string,
	products []model.VideoReplicationAsset,
	start, end int,
	p VideoReplicationParameters,
	result *viralRecognitionProfileResult,
) ([]string, error) {
	err := s.videoReplicationChatJSON(streamCtx, cfg, "profile", projectID, system, prompt, images, nil, result)
	if err == nil {
		descriptions, complete := resolveViralMaterialDescriptions(result.Materials, products, start, end)
		if complete {
			return descriptions, nil
		}
	}
	if baseCtx.Err() != nil {
		if err != nil {
			return nil, err
		}
		return nil, baseCtx.Err()
	}
	// Retry once without streaming delta interception if the first attempt hit a transient
	// upstream failure, invalid/truncated SSE JSON, or omitted one of the image descriptions.
	if err == nil || videoReplicationRetryable(err) || errors.Is(err, errEcommerceInvalidJSON) || strings.Contains(err.Error(), "文本模型未返回内容") {
		retryPrompt := prompt + fmt.Sprintf("\n请严格输出完整合法 JSON：materials 数组必须包含全部 %d 张图片的非空 description（index 依次为 %d 至 %d），creativeBrief.medium 只能取 live-action、animation-2d、animation-3d、stop-motion、mixed、unknown 之一。", end-start, start+1, end)
		var retryResult viralRecognitionProfileResult
		if retryErr := s.videoReplicationChatJSON(baseCtx, cfg, "profile", projectID, system, retryPrompt, images, nil, &retryResult); retryErr == nil {
			*result = retryResult
			descriptions, _ := resolveViralMaterialDescriptions(result.Materials, products, start, end)
			return descriptions, nil
		} else if err != nil {
			return nil, retryErr
		}
	}
	if err != nil {
		return nil, err
	}
	descriptions, _ := resolveViralMaterialDescriptions(result.Materials, products, start, end)
	return descriptions, nil
}
