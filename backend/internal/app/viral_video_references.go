package app

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"yingce/backend/internal/model"
	"yingce/backend/internal/workbench"
)

func resolveViralExecutionMode(profile *VideoCapabilityConfig) (refMode string, opName string, err error) {
	if profile == nil || (slices.Contains(profile.Operations, "reference_to_video") && profile.References.MaxImages >= 1) {
		return "reference", "reference_to_video", nil
	}
	if slices.Contains(profile.Operations, "image_to_video") {
		return "first_frame", "image_to_video", nil
	}
	if slices.Contains(profile.Operations, "text_to_video") {
		return "text_only", "text_to_video", nil
	}
	return "", "", BadAuthRequest("所选视频模型不支持参考图、首帧图或文生视频，请切换模型")
}

func viralTaskReferences(images, voices, videos []model.VideoReplicationAsset) []workbench.TaskReference {
	return viralTaskReferencesForMode("reference", images, voices, videos)
}

func viralTaskReferencesForMode(mode string, images, voices, videos []model.VideoReplicationAsset) []workbench.TaskReference {
	refs := make([]workbench.TaskReference, 0, len(images)+len(voices)+len(videos))
	switch mode {
	case "first_frame":
		if len(images) > 0 {
			refs = append(refs, workbench.TaskReference{ResourceID: images[0].ResourceID, Kind: "image", Role: "first_frame"})
		}
		for _, asset := range voices {
			refs = append(refs, workbench.TaskReference{ResourceID: asset.ResourceID, Kind: "audio", Role: "reference"})
		}
	case "text_only":
		for _, asset := range voices {
			refs = append(refs, workbench.TaskReference{ResourceID: asset.ResourceID, Kind: "audio", Role: "reference"})
		}
	default:
		for _, group := range []struct {
			kind   string
			assets []model.VideoReplicationAsset
		}{{"image", images}, {"audio", voices}, {"video", videos}} {
			for _, asset := range group.assets {
				refs = append(refs, workbench.TaskReference{ResourceID: asset.ResourceID, Kind: group.kind, Role: "reference"})
			}
		}
	}
	return refs
}

var viralImageSheetMention = regexp.MustCompile(`@图片(\d+)(?:的第\d+格)?`)

func viralImageDescription(index int, images []model.VideoReplicationAsset, analysis *ViralPlanAnalysis) string {
	clean := strings.NewReplacer("@", "", "＠", "", "\n", " ", "\r", " ")
	if index < 1 || index > len(images) {
		return fmt.Sprintf("参考素材%d", index)
	}
	img := images[index-1]
	desc := ""
	if analysis != nil {
		for _, m := range analysis.Materials {
			if m.ResourceID == img.ResourceID && strings.TrimSpace(m.Description) != "" {
				desc = clean.Replace(strings.TrimSpace(m.Description))
				break
			}
		}
	}
	label := clean.Replace(strings.TrimSpace(img.Name))
	if label == "" {
		if index == 1 {
			label = "商品主体"
		} else {
			label = fmt.Sprintf("参考素材%d", index)
		}
	}
	if desc == "" {
		return label
	}
	desc = videoReplicationClipRunes(desc, 120)
	return fmt.Sprintf("%s（%s）", label, desc)
}

func viralExpandImageMentions(prompt string, images []model.VideoReplicationAsset, analysis *ViralPlanAnalysis, firstFrameMode bool, hasTailFirstFrame bool) string {
	return viralImageSheetMention.ReplaceAllStringFunc(prompt, func(token string) string {
		match := viralImageSheetMention.FindStringSubmatch(token)
		if len(match) < 2 {
			return token
		}
		index, err := strconv.Atoi(match[1])
		if err != nil || index < 1 {
			return token
		}
		desc := viralImageDescription(index, images, analysis)
		if firstFrameMode && !hasTailFirstFrame && index == 1 {
			return "首帧中的" + desc
		}
		return desc
	})
}

func viralStripAudioMentionsOver(prompt string, maxAudios int) string {
	return viralAudioMention.ReplaceAllStringFunc(prompt, func(token string) string {
		match := viralAudioMention.FindStringSubmatch(token)
		if len(match) < 2 {
			return token
		}
		index, err := strconv.Atoi(match[1])
		if err != nil {
			return token
		}
		if maxAudios <= 0 || index > maxAudios {
			return ""
		}
		return token
	})
}

func viralFallbackPackImages(
	images []model.VideoReplicationAsset,
	script ViralScript,
	analysis *ViralPlanAnalysis,
	limit int,
) ([]model.VideoReplicationAsset, map[int]string, []string) {
	if limit < 1 || len(images) <= limit {
		return images, nil, nil
	}
	// Count mentions per 1-based image index from the script JSON.
	counts := make(map[int]int, len(images))
	raw := script.Hook + "\n"
	for _, s := range script.Shots {
		raw += s.Visual + "\n" + s.Performance + "\n" + s.Camera + "\n"
	}
	for _, m := range viralImageMention.FindAllStringSubmatch(raw, -1) {
		if idx, err := strconv.Atoi(m[1]); err == nil && idx >= 1 && idx <= len(images) {
			counts[idx]++
		}
	}
	// Always keep primary image (index 1); pick remaining most-cited images.
	chosen := []int{1}
	remaining := make([]int, 0, len(images)-1)
	for i := 2; i <= len(images); i++ {
		remaining = append(remaining, i)
	}
	slices.SortStableFunc(remaining, func(a, b int) int {
		if counts[a] != counts[b] {
			return counts[b] - counts[a]
		}
		return a - b
	})
	for _, idx := range remaining {
		if len(chosen) >= limit {
			break
		}
		chosen = append(chosen, idx)
	}
	slices.Sort(chosen)
	kept := make([]model.VideoReplicationAsset, 0, len(chosen))
	mapping := make(map[int]string, len(images))
	for newIdx, oldIdx := range chosen {
		kept = append(kept, images[oldIdx-1])
		mapping[oldIdx] = fmt.Sprintf("@图片%d", newIdx+1)
	}
	dropped := []string{}
	for oldIdx := 1; oldIdx <= len(images); oldIdx++ {
		if mapping[oldIdx] != "" {
			continue
		}
		desc := viralImageDescription(oldIdx, images, analysis)
		mapping[oldIdx] = desc
		dropped = append(dropped, desc)
	}
	return kept, mapping, dropped
}

func viralUsageBinding(p VideoReplicationParameters, analysis VideoReplicationAnalysis) string {
	if p.Viral == nil || analysis.Viral == nil {
		return ""
	}
	in := analysis.Viral.Insight
	if p.Viral.Insight != nil {
		in = *p.Viral.Insight
	}
	rules := newViralProductRules(p.Viral, in)
	steps := rules.steps
	details := rules.details
	explicit := rules.instruction()
	if len(steps) == 0 && len(details) == 0 && explicit == "" && in.Name == "" && in.Identity == "" && in.Category == "" && len(analysis.Viral.Materials) == 0 {
		return ""
	}
	rule := "\n商品仅按本段分镜入画，不提前出场。与上传实物保持一致，拍清本段对应的真实优势，保留材质、比例、接触、支撑和前后状态，不增编功效或操作。特写镜头只拍商品原图中清晰可见的外部结构与操作位（如配色、轮廓、护栏、车把、瓶身、按压部位），严禁脑补未展示的微观内部细节（如钥匙孔通电、仪表亮灯数字屏等），防止外观被替换。"
	clean := strings.NewReplacer("@", "", "＠", "", "\n", " ", "\r", " ")
	if len(details) > 0 {
		rule += "实物依据：" + clean.Replace(strings.Join(details[:min(2, len(details))], "；")) + "。"
	}
	if strings.ContainsAny(in.Name+in.Identity+in.Category+strings.Join(steps, ""), "挂钩吊") {
		rule += "仅在确有开口挂钩时，从实物豁口挂入，支撑物在钩内承重，放手后软绳自然下垂摆动，换镜保持挂点；未挂时由手托住或平放。"
	}
	if len(steps) > 0 || explicit != "" {
		rule += "以下资料只核对本段已有动作，不追加镜头或字幕。按同款实拍保持对象、方向与顺序，勿镜像；用量、次数、时长和反馈逐一对应，动作过程须清晰。原片时间只定位证据。" + clean.Replace(explicit)
		if len(steps) > 0 {
			rule += " 操作依据：" + clean.Replace(strings.Join(steps, "；"))
		}
	}
	return rule
}

// Frames must be explicitly selected from this analysis; arbitrary resource IDs
// cannot be smuggled in as style references. Video clips use the analyzed trim.
func (s *Service) viralGenerationReferenceMedia(ctx context.Context, draft *model.VideoReplicationProject, analysis VideoReplicationAnalysis, assets []model.VideoReplicationAsset, profile *VideoCapabilityConfig, imageCount int, readOnly ...bool) (frames, videos []model.VideoReplicationAsset, binding string, err error) {
	p := videoReplicationParameters(draft)
	usage := viralUsageBinding(p, analysis)
	for _, asset := range assets {
		if asset.Category == model.VideoReplicationAssetReferenceVideo {
			videos = append(videos, asset)
		}
	}
	if len(videos) == 0 {
		return nil, nil, usage, nil
	}
	// Older analyses may have been persisted before model medium aliases were
	// normalized. Normalize at this boundary before enforcing the enum contract.
	normalizeViralCreativeBrief(analysis.Summary.CreativeBrief)
	if err = validateViralReferenceBrief(analysis.Summary.CreativeBrief, analysis.Videos); err != nil {
		return
	}
	if p.Viral.ReferenceDelivery == "frames" {
		selected := p.Viral.ReferenceFrameIDs
		if len(selected) == 0 {
			return nil, nil, "", BadAuthRequest("请在参考视频分析中选择用于生成的风格帧")
		}
		available := map[string]VideoReplicationSourceShot{}
		for _, video := range analysis.Videos {
			for _, shot := range video.Shots {
				if shot.KeyframeResourceID != "" {
					available[shot.KeyframeResourceID] = shot
				}
			}
		}
		seen := map[string]bool{}
		for _, id := range selected {
			shot, ok := available[id]
			if !ok || seen[id] {
				return nil, nil, "", BadAuthRequest("风格帧不属于当前分析或重复，请重新选择")
			}
			seen[id] = true
			frames = append(frames, model.VideoReplicationAsset{ResourceID: id, Category: model.VideoReplicationAssetProductImage})
			binding += fmt.Sprintf("\n@图片%d 是原片 %.1f–%.1f 秒的风格帧，只继承媒介、布景、色彩和服化道；不复制原人物身份、品牌、字幕或旧商品。", imageCount+len(frames), float64(shot.StartMs)/1000, float64(shot.EndMs)/1000)
		}
		return frames, nil, binding + usage, nil
	}
	if profile == nil || profile.References.MaxVideos < len(videos) || !slices.Contains(profile.Operations, "reference_to_video") {
		return nil, nil, "", BadAuthRequest("当前模型不支持参考视频输入，请在参考分析中选择风格帧，或切换支持视频参考的模型")
	}
	for i := range videos {
		asset := &videos[i]
		limitMs := int64(profile.References.MaxVideoDuration) * 1000
		if limitMs > 0 {
			duration := asset.DurationMs
			if i == 0 && videoReplicationTrimmed(p) {
				duration = p.TrimEndMs - p.TrimStartMs
			}
			if duration > limitMs {
				// The picker tolerates 50 ms of container/frame rounding. Send a real bounded clip.
				if i != 0 || duration-limitMs > 50 {
					return nil, nil, "", BadAuthRequest(fmt.Sprintf("参考视频输入上限为 %d 秒，请裁短后重新分析，或改选风格帧", limitMs/1000))
				}
				p.TrimEndMs = p.TrimStartMs + limitMs
			}
		}
		if i == 0 && videoReplicationTrimmed(p) {
			if len(readOnly) > 0 && readOnly[0] {
				end := p.TrimEndMs
				if end == 0 {
					end = asset.DurationMs
				}
				if end <= p.TrimStartMs || end > asset.DurationMs {
					return nil, nil, "", BadAuthRequest("参考视频裁剪范围已失效，请重新分析")
				}
				asset.DurationMs = end - p.TrimStartMs
			} else {
				err = s.withVideoReplicationResourceFile(draft.UserID, asset.ResourceID, videoReplicationMaxVideoBytes, func(_ *model.Resource, path string) error {
					probe, e := probeVideoReplicationFile(ctx, path)
					if e != nil {
						return e
					}
					end := p.TrimEndMs
					if end == 0 {
						end = probe.DurationMs
					}
					if end <= p.TrimStartMs || end > probe.DurationMs {
						return BadAuthRequest("参考视频裁剪范围已失效，请重新分析")
					}
					bin, e := renderFfmpegBinary()
					if e != nil {
						return e
					}
					clip, e := trimVideoReplicationFile(ctx, bin, path, p.TrimStartMs, end)
					if e != nil {
						return e
					}
					measured, e := probeVideoReplicationFile(ctx, clip)
					if e != nil {
						return e
					}
					if limitMs > 0 && measured.DurationMs > limitMs {
						end -= measured.DurationMs - limitMs + 50
						if end <= p.TrimStartMs {
							return BadAuthRequest("参考视频裁剪范围无效")
						}
						clip, e = trimVideoReplicationFile(ctx, bin, path, p.TrimStartMs, end)
						if e != nil {
							return e
						}
						measured, e = probeVideoReplicationFile(ctx, clip)
						if e != nil {
							return e
						}
					}
					if measured.DurationMs <= 0 || (limitMs > 0 && measured.DurationMs > limitMs) {
						return BadAuthRequest("参考片段实测时长不符合当前模型限制，请缩短片段")
					}
					saved, e := s.saveVideoReplicationFile(draft.UserID, clip, "参考视频片段.mp4", "video", measured.Width, measured.Height, measured.DurationMs, fmt.Sprintf("viral-reference:%s:%d:%d", asset.ResourceID, p.TrimStartMs, end))
					if e == nil {
						asset.ResourceID, asset.DurationMs = saved.ID, measured.DurationMs
					}
					return e
				})
				if err != nil {
					return nil, nil, "", err
				}
			}
		}
		if profile.References.MaxVideoDuration > 0 && asset.DurationMs > int64(profile.References.MaxVideoDuration)*1000 {
			return nil, nil, "", BadAuthRequest("参考视频超过模型输入时长，请裁短后重新分析，或改选风格帧")
		}
		binding += fmt.Sprintf("\n@视频%d 中与商品图同款且结构吻合的演示按操作依据复现接合方向、动作次序和受力变化，其他仅作镜头语言参考；以已确认方向为准，商品来自商品图，不复制原片身份、台词、品牌或剧情。", i+1)
	}
	return nil, videos, binding + usage, nil
}
