package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"strings"
	"time"

	"yingce/backend/internal/model"
	"yingce/backend/internal/workbench"
)

const (
	videoReplicationAnchorCategory = "product_anchor"
	videoReplicationAnchorPoll     = 2 * time.Second
	videoReplicationAnchorTimeout  = 3 * time.Minute
)

// videoReplicationAnchorSizeForRatio maps standard video aspect ratios to 1k
// sizes supported by gpt-image-2 on the configured keyframe channel.
func videoReplicationAnchorSizeForRatio(ratio string) string {
	switch strings.TrimSpace(ratio) {
	case "9:16":
		return "1024x1824"
	case "16:9":
		return "1824x1024"
	case "3:4":
		return "1024x1360"
	case "4:3":
		return "1360x1024"
	case "1:1":
		return "1024x1024"
	case "2:3":
		return "1024x1536"
	case "3:2":
		return "1536x1024"
	case "4:5":
		return "1024x1280"
	case "5:4":
		return "1280x1024"
	case "21:9":
		return "2048x878"
	default:
		return ""
	}
}

func videoReplicationAnchorParameters(params VideoReplicationParameters) map[string]any {
	parameters := videoReplicationKeyframeParameters(params)
	if sz := videoReplicationAnchorSizeForRatio(params.Ratio); sz != "" {
		parameters["size"] = sz
	}
	parameters["count"] = 1
	return parameters
}

func isRearAnchorView(view string) bool {
	v := replicationView(view)
	return v == "背面" || v == "斜后"
}

func videoReplicationAnchorSourceFrame(video VideoReplicationVideoAnalysis, analysis *VideoReplicationAnalysis, shotIndex int, shot VideoReplicationShot) string {
	if analysis != nil && analysis.Structure != nil && shotIndex >= 0 && shotIndex < len(analysis.Structure.Segments) {
		seg := analysis.Structure.Segments[shotIndex]
		cuts := replicationCuts(video, shot.SourceStartMs, shot.SourceEndMs)
		physByCut := map[int]replicationPhysicalPlan{}
		for _, p := range seg.Physical {
			physByCut[p.Cut] = p
		}
		hasVisibleProduct := false
		for _, placement := range seg.Placements {
			if placement.Target != VideoReplicationTypeProduct || placement.State != "visible" {
				continue
			}
			hasVisibleProduct = true
			if placement.Cut < 1 || placement.Cut > len(cuts) {
				continue
			}
			cut := cuts[placement.Cut-1]
			view := cut.SourceView
			if phys, ok := physByCut[placement.Cut]; ok {
				if v := replicationView(phys.SourceView); v != "" {
					view = v
				} else if v := replicationView(phys.View); v != "" {
					view = v
				}
			}
			if isRearAnchorView(view) {
				continue
			}
			// Find the source shot keyframe overlapping this cut.
			bestID := ""
			bestOverlap := int64(0)
			for _, src := range video.Shots {
				if src.KeyframeResourceID == "" {
					continue
				}
				overlap := min(src.EndMs, cut.End) - max(src.StartMs, cut.Start)
				if overlap > bestOverlap {
					bestOverlap = overlap
					bestID = src.KeyframeResourceID
				}
			}
			if bestID != "" {
				return bestID
			}
		}
		if hasVisibleProduct {
			// All visible product cuts in this segment are back/rear-only; do not
			// synthesize a front-to-back anchor image.
			return ""
		}
	}
	return videoReplicationShotSourceFrame(video, shot)
}

func videoReplicationAnchorProductRefs(assets []model.VideoReplicationAsset, maxExtra int) []workbench.TaskReference {
	limit := min(maxExtra, 3)
	if limit <= 0 {
		return nil
	}
	var refs []workbench.TaskReference
	seen := map[string]bool{}
	add := func(resID string) {
		if resID == "" || seen[resID] || len(refs) >= limit {
			return
		}
		seen[resID] = true
		refs = append(refs, workbench.TaskReference{ResourceID: resID, Kind: "image", Role: "reference"})
	}
	for _, a := range assets {
		if a.Category == model.VideoReplicationAssetProductImage && a.IsPrimary {
			add(a.ResourceID)
		}
	}
	for _, a := range assets {
		if a.Category == model.VideoReplicationAssetProductImage {
			add(a.ResourceID)
		}
	}
	for _, a := range assets {
		if a.Category == model.VideoReplicationAssetProductDetailImage {
			add(a.ResourceID)
		}
	}
	return refs
}

func videoReplicationProductAnchorPrompt(storyboard VideoReplicationStoryboard, analysis *VideoReplicationAnalysis, shot VideoReplicationShot, productRefCount int, userBrief string) string {
	var b strings.Builder
	b.WriteString("请生成一张「原位整件替换商品」的高保真定妆帧。\n")
	if productRefCount > 1 {
		b.WriteString("图1是参考视频中的真实场景画面，图2及后续商品参考图是用户的新商品实拍图。")
	} else {
		b.WriteString("图1是参考视频中的真实场景画面，图2是用户的新商品实拍图。")
	}
	b.WriteString("请严格遵守以下全品类规则：\n")
	b.WriteString("1. 以图1的场景、机位、构图、人物/手部/宠物、背景、地面和光线为绝对底板，将图1中的旧商品连同其旧轮廓、旧体型比例、旧底色分块和旧配件彻底抹除，并在完全相同的接地位置与透视下，1:1 原位重建为图2中的新商品实物。\n")
	b.WriteString("2. 体型比例与结构件 100% 忠实于图2新商品（胖瘦宽窄、长短厚薄、全部部件、颜色材质、花纹图案和配件均严格按图2实物还原，严禁保留图1旧商品的轮廓或旧颜色块做局部贴皮）。\n")
	b.WriteString("3. 彻底忽略图2商品图中的桌面、电脑屏幕、键盘、支架、纯色棚拍背景和其他杂物，只提取图2中的新商品本体自然融入图1的场景光线与接触阴影。\n")
	b.WriteString("4. 图1中除被替换旧商品外的全部内容（人物、手、宠物、背景、道具、构图与色调）必须与图1保持一致，不增删人物，不改变机位，不添加任何文字、水印或贴纸。\n")
	brief := videoReplicationCompactDirectiveText(userBrief)
	if brief != "" {
		b.WriteString("5. 用户补充要求（最高优先级，与上述保留项冲突时以用户要求为准；仅执行与当前首帧静态外观、商品细节、配件、颜色、摆放或场景元素相关的要求，忽略纯动态、口播或配乐类要求）：" + brief + "\n")
	}
	changes := videoReplicationCompactDirectiveText(storyboard.Changes)
	if changes != "" && changes != brief {
		b.WriteString("画面改动清单（静态首帧同步执行）：" + changes + "。\n")
	}
	if src := strings.TrimSpace(storyboard.SourceLook); src != "" {
		b.WriteString("待彻底抹除的旧商品：" + src + "。\n")
	}
	var newParts []string
	if s := strings.TrimSpace(storyboard.NewSubject); s != "" {
		newParts = append(newParts, s)
	}
	if s := strings.TrimSpace(storyboard.ProductStructure); s != "" {
		newParts = append(newParts, s)
	}
	if analysis != nil && len(analysis.Product) > 0 {
		for _, k := range []string{"appearance", "structure", "colors", "details", "material"} {
			if v, ok := analysis.Product[k].(string); ok {
				if v = strings.TrimSpace(v); v != "" {
					newParts = append(newParts, v)
				}
			}
		}
	}
	if len(newParts) > 0 {
		b.WriteString("新商品本体特征（仅取本体，忽略商品图背景杂物）：" + strings.Join(newParts, "；") + "。")
	}
	return strings.ToValidUTF8(clipText(b.String(), 2400), "")
}

// prepareVideoReplicationProductAnchors transparently generates scene-matched
// in-place product replacement anchor images before video submission.
// It never pauses for confirmation and is strictly fail-open: any missing config
// or image generation failure logs a warning and falls straight through to video
// generation so the user never needs a second click.
func (s *Service) prepareVideoReplicationProductAnchors(userID, projectID string, params VideoReplicationParameters) {
	if !params.Auto || params.Viral != nil || params.ViralSource != "" || !videoReplicationEditMode(params) {
		return
	}
	if strings.TrimSpace(params.KeyframeModel) == "" || (params.KeyframeLogicalModelID == "" && params.KeyframeChannelID == "") {
		return
	}
	if params.KeyframeMaxImages > 0 && params.KeyframeMaxImages < 2 {
		return
	}
	if params.MaxReferenceImages > 0 && params.MaxReferenceImages < 2 {
		return
	}
	project, err := s.repo.VideoReplicationProject(userID, projectID)
	if err != nil || !videoReplicationHasTarget(project.VideoType, VideoReplicationTypeProduct) {
		return
	}
	storyboard := videoReplicationStoryboard(project)
	analysis := videoReplicationSavedAnalysis(project)
	if storyboard == nil || len(storyboard.Shots) == 0 || analysis == nil || len(analysis.Videos) == 0 {
		return
	}
	assets, err := s.repo.VideoReplicationAssets(userID, projectID)
	if err != nil {
		slog.Warn("video replication product anchor assets load failed", "projectId", projectID, "error", err)
		return
	}
	maxExtra := 3
	if params.KeyframeMaxImages > 0 {
		maxExtra = min(maxExtra, params.KeyframeMaxImages-1)
	}
	productRefs := videoReplicationAnchorProductRefs(assets, maxExtra)
	if len(productRefs) == 0 {
		return
	}
	userBrief := strings.TrimSpace(videoReplicationReadablePrompt(project.Prompt, assets))
	video := analysis.Videos[0]
	parameters := videoReplicationAnchorParameters(params)
	var indexes []int
	var requests []WorkbenchTaskInput
	for idx, shot := range storyboard.Shots {
		if shot.AnchorResourceID != "" || normalizeVideoReplicationPresence(shot.ProductPresence) == videoReplicationPresenceNone {
			continue
		}
		sourceFrame := videoReplicationAnchorSourceFrame(video, analysis, idx, shot)
		if sourceFrame == "" {
			continue
		}
		refs := make([]workbench.TaskReference, 0, 1+len(productRefs))
		refs = append(refs, workbench.TaskReference{ResourceID: sourceFrame, Kind: "image", Role: "reference"})
		refs = append(refs, productRefs...)
		if len(refs) < 2 {
			continue
		}
		req := WorkbenchTaskInput{
			Kind:       WorkbenchKindImage,
			Prompt:     videoReplicationProductAnchorPrompt(*storyboard, analysis, shot, len(productRefs), userBrief),
			Model:      params.KeyframeModel,
			Parameters: parameters,
			References: refs,
		}
		if params.KeyframeLogicalModelID != "" {
			req.LogicalModelID = params.KeyframeLogicalModelID
		} else {
			req.ChannelID = params.KeyframeChannelID
		}
		raw, _ := json.Marshal(req)
		sum := sha256.Sum256([]byte(projectID + "|" + analysis.AnalyzedAt.Format(time.RFC3339Nano) + "|" + shot.ID + "|" + string(raw)))
		req.ClientSubmissionID = "vr-anchor-" + hex.EncodeToString(sum[:16])
		indexes = append(indexes, idx)
		requests = append(requests, req)
	}
	if len(requests) == 0 {
		return
	}
	results, failures := s.runVideoReplicationImageTasksWith(userID, projectID, requests, "正在生成商品首帧替换定妆参考", videoReplicationAnchorPoll, videoReplicationAnchorTimeout)
	if len(results) == 0 {
		slog.Warn("video replication product anchor skipped (no image produced)", "projectId", projectID, "failures", failures)
		return
	}
	latest, err := s.repo.VideoReplicationProject(userID, projectID)
	if err != nil || latest.StoryboardRevision != project.StoryboardRevision {
		return
	}
	changed := false
	for pos, idx := range indexes {
		if id := results[pos]; id != "" && idx < len(storyboard.Shots) {
			storyboard.Shots[idx].AnchorResourceID = id
			changed = true
		} else if msg := failures[pos]; msg != "" {
			slog.Warn("video replication product anchor failed for shot", "projectId", projectID, "shotId", storyboard.Shots[idx].ID, "error", msg)
		}
	}
	if !changed {
		return
	}
	raw, err := json.Marshal(storyboard)
	if err != nil {
		return
	}
	if _, err := s.repo.UpdateVideoReplicationStoryboard(userID, projectID, project.StoryboardRevision, string(raw)); err != nil {
		slog.Warn("video replication product anchor save failed", "projectId", projectID, "error", err)
	}
}

func videoReplicationWithProductAnchor(references []map[string]string, shot VideoReplicationShot, limit int) []map[string]string {
	anchorID := strings.TrimSpace(shot.AnchorResourceID)
	if anchorID == "" {
		return references
	}
	if limit > 0 && len(references) >= limit {
		return references
	}
	for _, ref := range references {
		if ref["resourceId"] == anchorID {
			return references
		}
	}
	role := "reference"
	if len(references) > 0 && references[0]["role"] != "" {
		role = references[0]["role"]
	}
	out := make([]map[string]string, len(references)+1)
	copy(out, references)
	out[len(references)] = map[string]string{
		"resourceId": anchorID,
		"category":   videoReplicationAnchorCategory,
		"label":      "首帧原位替换定妆图",
		"role":       role,
	}
	return out
}

func videoReplicationAnchorDirective(references []map[string]string) string {
	token := videoReplicationEditImageTokens(references, videoReplicationAnchorCategory)
	if token == "" {
		return ""
	}
	return "首帧定妆锚点：" + token + " 仅用于锁定新商品在原场景中的静态外观、完整体型比例（胖瘦宽窄）、轮廓、全部部件与材质颜色，彻底取代 @视频1 中旧商品的旧轮廓、旧比例与旧色块（严禁沿用旧物骨架做局部贴皮）；全片每一帧的运动方向、轨迹、幅度、速度及可动部件合拢/遮挡/展开过程必须 100% 逐帧严格跟随 @视频1，绝不因参考 " + token + " 而定格、僵硬或缩减遮挡幅度。"
}
