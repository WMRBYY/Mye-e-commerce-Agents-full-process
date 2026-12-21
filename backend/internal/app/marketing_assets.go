package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image/jpeg"
	"os/exec"
	"sort"
	"strings"
	"time"

	"yingce/backend/internal/assets"
	"yingce/backend/internal/model"
	"yingce/backend/internal/storage"

	"gorm.io/gorm"
)

// MarketingProductInfo 聚合自真实视频项目（商品识别、视频复刻、剧本策划、用户补充）的商品上下文。
type MarketingProductInfo struct {
	Name             string   `json:"name"`
	Category         string   `json:"category,omitempty"`
	SellingPoints    []string `json:"sellingPoints,omitempty"`
	Material         string   `json:"material,omitempty"`
	TargetAudience   string   `json:"targetAudience,omitempty"`
	ImageResourceIDs []string `json:"imageResourceIds,omitempty"`
}

// MarketingScriptInfo 聚合自真实视频分镜与剧本的数据。
type MarketingScriptInfo struct {
	Summary  string   `json:"summary,omitempty"`
	Hook     string   `json:"hook,omitempty"`
	Dialogue string   `json:"dialogue,omitempty"`
	Shots    []string `json:"shots,omitempty"`
}

// MarketingVideoAsset 统一的营销可发布视频资产视图（零文件复制，通过底层 ResourceID 引用）。
type MarketingVideoAsset struct {
	AssetID         string               `json:"assetId"`
	ResourceID      string               `json:"resourceId"`
	CoverResourceID string               `json:"coverResourceId,omitempty"`
	SourceType      string               `json:"sourceType"`
	SourceLabel     string               `json:"sourceLabel"`
	SourceID        string               `json:"sourceId"`
	OwnerID         string               `json:"ownerId"`
	WorkspaceID     string               `json:"workspaceId"`
	VideoURL        string               `json:"videoUrl"`
	CoverURL        string               `json:"coverUrl"`
	Duration        float64              `json:"duration"`
	DurationMs      int64                `json:"durationMs"`
	Width           int                  `json:"width"`
	Height          int                  `json:"height"`
	FileSize        int64                `json:"fileSize"`
	MimeType        string               `json:"mimeType"`
	CreatedAt       time.Time            `json:"createdAt"`
	Title           string               `json:"title"`
	Prompt          string               `json:"prompt,omitempty"`
	ProductInfo     MarketingProductInfo `json:"productInfo"`
	Script          MarketingScriptInfo  `json:"script"`
	Status          string               `json:"status"`
}

type MarketingAssetQuery struct {
	SourceType string
	Keyword    string
	AssetIDs   []string
	Limit      int
}

func (s *Service) marketingScope(actorUserID, teamID string) (ownerKey string, workspaceID string, err error) {
	actorUserID = strings.TrimSpace(actorUserID)
	if actorUserID == "" {
		return "", "", Unauthorized("请先登录")
	}
	teamID = strings.TrimSpace(teamID)
	ownerKey, err = s.WorkspaceContentKey(actorUserID, teamID)
	if err != nil {
		return "", "", err
	}
	if teamID != "" {
		return ownerKey, "team:" + teamID, nil
	}
	return ownerKey, "personal:" + actorUserID, nil
}

func marketingCoverURL(videoRes model.Resource, coverResID string) string {
	if strings.TrimSpace(coverResID) != "" {
		return assets.FileURL(strings.TrimSpace(coverResID))
	}
	if videoRes.ThumbnailStatus == model.ThumbnailStatusReady {
		return assets.FileURL(videoRes.ID) + "?variant=thumbnail"
	}
	return ""
}

func classifyReplicationProjectSource(proj model.VideoReplicationProject) (sourceType, sourceLabel string) {
	rawParams := strings.ToLower(proj.ParametersJSON)
	rawAnalysis := strings.ToLower(proj.AnalysisJSON)
	switch {
	case strings.Contains(rawParams, `"lingxi"`) || strings.Contains(rawAnalysis, `"lingxi"`):
		return "lingxi_hub", "灵犀中枢"
	case strings.Contains(rawParams, `"viral"`) || strings.Contains(rawAnalysis, `"viral"`):
		if strings.Contains(rawParams, `"studio"`) || strings.Contains(rawParams, `"script"`) {
			return "video_creation", "视频创作"
		}
		return "viral_video", "爆款视频生成"
	case proj.VideoType != "" || strings.Contains(rawAnalysis, `"reference"`):
		return "video_replication", "视频复刻"
	default:
		return "video_creation", "视频创作"
	}
}

func extractReplicationProductAndScript(proj model.VideoReplicationProject, projAssets []model.VideoReplicationAsset) (MarketingProductInfo, MarketingScriptInfo) {
	var prod MarketingProductInfo
	var scr MarketingScriptInfo

	for _, a := range projAssets {
		if a.Category == model.VideoReplicationAssetProductImage || a.Category == model.VideoReplicationAssetApparelImage || a.Category == model.VideoReplicationAssetPackagingImage {
			if prod.Name == "" && strings.TrimSpace(a.Name) != "" {
				name := strings.TrimSpace(a.Name)
				for _, ext := range []string{".png", ".jpg", ".jpeg", ".webp"} {
					name = strings.TrimSuffix(strings.TrimSuffix(name, ext), strings.ToUpper(ext))
				}
				prod.Name = name
			}
			if a.ResourceID != "" {
				prod.ImageResourceIDs = append(prod.ImageResourceIDs, a.ResourceID)
			}
		}
	}

	if strings.TrimSpace(proj.AnalysisJSON) != "" {
		var analysis map[string]any
		if json.Unmarshal([]byte(proj.AnalysisJSON), &analysis) == nil {
			if p, ok := analysis["product"].(map[string]any); ok {
				if v, _ := p["name"].(string); strings.TrimSpace(v) != "" {
					prod.Name = strings.TrimSpace(v)
				}
				if v, _ := p["category"].(string); strings.TrimSpace(v) != "" {
					prod.Category = strings.TrimSpace(v)
				}
				if v, _ := p["material"].(string); strings.TrimSpace(v) != "" {
					prod.Material = strings.TrimSpace(v)
				}
				if v, _ := p["targetAudience"].(string); strings.TrimSpace(v) != "" {
					prod.TargetAudience = strings.TrimSpace(v)
				}
				prod.SellingPoints = appendUniqueStrings(prod.SellingPoints, extractJSONStringSlice(p["sellingPoints"])...)
				prod.SellingPoints = appendUniqueStrings(prod.SellingPoints, extractJSONStringSlice(p["highlights"])...)
			}
			if viral, ok := analysis["viral"].(map[string]any); ok {
				if brief, ok := viral["brief"].(map[string]any); ok {
					if v, _ := brief["productName"].(string); strings.TrimSpace(v) != "" && prod.Name == "" {
						prod.Name = strings.TrimSpace(v)
					}
					if v, _ := brief["targetAudience"].(string); strings.TrimSpace(v) != "" && prod.TargetAudience == "" {
						prod.TargetAudience = strings.TrimSpace(v)
					}
					if v, _ := brief["material"].(string); strings.TrimSpace(v) != "" && prod.Material == "" {
						prod.Material = strings.TrimSpace(v)
					}
					prod.SellingPoints = appendUniqueStrings(prod.SellingPoints, extractJSONStringSlice(brief["sellingPoints"])...)
				}
				if batches, ok := viral["batches"].([]any); ok && len(batches) > 0 {
					if lastBatch, ok := batches[len(batches)-1].(map[string]any); ok {
						if scripts, ok := lastBatch["scripts"].([]any); ok && len(scripts) > 0 {
							if s0, ok := scripts[len(scripts)-1].(map[string]any); ok {
								if h, _ := s0["hook"].(string); strings.TrimSpace(h) != "" {
									scr.Hook = strings.TrimSpace(h)
								}
								if sum, _ := s0["summary"].(string); strings.TrimSpace(sum) != "" {
									scr.Summary = strings.TrimSpace(sum)
								}
							}
						}
					}
				}
			}
		}
	}

	if strings.TrimSpace(proj.StoryboardJSON) != "" {
		var sb struct {
			Summary string `json:"summary"`
			Shots   []struct {
				Title       string `json:"title"`
				Description string `json:"description"`
				Visual      string `json:"visual"`
				Dialogue    string `json:"dialogue"`
				Voiceover   string `json:"voiceover"`
			} `json:"shots"`
		}
		if json.Unmarshal([]byte(proj.StoryboardJSON), &sb) == nil {
			if scr.Summary == "" && strings.TrimSpace(sb.Summary) != "" {
				scr.Summary = strings.TrimSpace(sb.Summary)
			}
			var dialogues []string
			for idx, shot := range sb.Shots {
				desc := firstNonEmptyMarketing(shot.Description, shot.Visual, shot.Title)
				if desc != "" && len(scr.Shots) < 12 {
					scr.Shots = append(scr.Shots, fmt.Sprintf("分镜%d：%s", idx+1, desc))
				}
				line := firstNonEmptyMarketing(shot.Dialogue, shot.Voiceover)
				if line != "" {
					dialogues = append(dialogues, line)
				}
			}
			if len(dialogues) > 0 {
				scr.Dialogue = strings.Join(dialogues, " ")
			}
		}
	}
	if prod.Name == "" && strings.TrimSpace(proj.Title) != "" {
		prod.Name = strings.TrimSpace(proj.Title)
	}
	return prod, scr
}

func extractJSONStringSlice(v any) []string {
	arr, ok := v.([]any)
	if !ok {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			return []string{strings.TrimSpace(s)}
		}
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out
}

func appendUniqueStrings(dst []string, more ...string) []string {
	seen := make(map[string]struct{}, len(dst))
	for _, s := range dst {
		seen[s] = struct{}{}
	}
	for _, m := range more {
		m = strings.TrimSpace(m)
		if m == "" {
			continue
		}
		if _, ok := seen[m]; !ok {
			seen[m] = struct{}{}
			dst = append(dst, m)
		}
	}
	return dst
}

func firstNonEmptyMarketing(values ...string) string {
	for _, v := range values {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return ""
}

// ListMarketingAssets 聚合当前用户或团队工作空间下全部可发布的已完成视频资产。
func (s *Service) ListMarketingAssets(actorUserID, teamID string, query MarketingAssetQuery) ([]MarketingVideoAsset, error) {
	ownerKey, workspaceID, err := s.marketingScope(actorUserID, teamID)
	if err != nil {
		return nil, err
	}
	limit := query.Limit
	if limit <= 0 || limit > 200 {
		limit = 100
	}

	// 1. 收集所有就绪底层视频 Resource
	readyVideos, err := s.repo.ReadyVideoResourcesForOwner(ownerKey, 240)
	if err != nil {
		return nil, err
	}
	resMap := make(map[string]model.Resource, len(readyVideos))
	for _, r := range readyVideos {
		resMap[r.ID] = r
	}

	// 按底层 resourceId 聚合，富业务上下文（视频复刻/视频创作/灵犀/爆款/短剧/时间线/画布/任务）优先于裸资源记录。
	byResource := make(map[string]MarketingVideoAsset, len(readyVideos))
	aliasIndex := make(map[string]string) // alias assetId / sourceId -> canonical resourceId

	register := func(item MarketingVideoAsset, aliases ...string) {
		if item.ResourceID == "" {
			return
		}
		existing, exists := byResource[item.ResourceID]
		if !exists || marketingSourceRichness(item) > marketingSourceRichness(existing) {
			byResource[item.ResourceID] = item
		}
		aliasIndex[item.AssetID] = item.ResourceID
		aliasIndex[item.ResourceID] = item.ResourceID
		aliasIndex["res:"+item.ResourceID] = item.ResourceID
		for _, al := range aliases {
			if strings.TrimSpace(al) != "" {
				aliasIndex[strings.TrimSpace(al)] = item.ResourceID
			}
		}
	}

	ensureRes := func(resID string) (model.Resource, bool) {
		if resID == "" {
			return model.Resource{}, false
		}
		if r, ok := resMap[resID]; ok {
			return r, true
		}
		fetched, fetchErr := s.repo.ResourcesByIDsForOwner(ownerKey, []string{resID})
		if fetchErr != nil {
			return model.Resource{}, false
		}
		r, ok := fetched[resID]
		if !ok || r.Status != model.ResourceStatusReady {
			return model.Resource{}, false
		}
		resMap[resID] = r
		return r, true
	}

	// A. 视频复刻 / 视频创作 / 灵犀中枢 / 爆款视频生成
	repOutputs, repProjects, repAssets, err := s.repo.VideoReplicationOutputsForOwner(ownerKey, 120)
	if err == nil {
		for _, out := range repOutputs {
			res, ok := ensureRes(out.ResourceID)
			if !ok {
				continue
			}
			proj := repProjects[out.ProjectID]
			srcType, srcLabel := classifyReplicationProjectSource(proj)
			prod, scr := extractReplicationProductAndScript(proj, repAssets[out.ProjectID])
			durMs := out.DurationMs
			if durMs <= 0 {
				durMs = res.DurationMs
			}
			coverResID := ""
			if len(prod.ImageResourceIDs) > 0 && res.ThumbnailStatus != model.ThumbnailStatusReady {
				coverResID = prod.ImageResourceIDs[0]
			}
			title := firstNonEmptyMarketing(proj.Title, prod.Name, srcLabel+"成片")
			asset := MarketingVideoAsset{
				AssetID:         "vr:" + out.ID,
				ResourceID:      res.ID,
				CoverResourceID: coverResID,
				SourceType:      srcType,
				SourceLabel:     srcLabel,
				SourceID:        firstNonEmptyMarketing(proj.ID, out.ID),
				OwnerID:         actorUserID,
				WorkspaceID:     workspaceID,
				VideoURL:        assets.FileURL(res.ID),
				CoverURL:        marketingCoverURL(res, coverResID),
				Duration:        float64(durMs) / 1000.0,
				DurationMs:      durMs,
				Width:           res.Width,
				Height:          res.Height,
				FileSize:        res.Size,
				MimeType:        firstNonEmptyMarketing(res.MimeType, "video/mp4"),
				CreatedAt:       out.CreatedAt,
				Title:           title,
				Prompt:          strings.TrimSpace(proj.Prompt),
				ProductInfo:     prod,
				Script:          scr,
				Status:          "ready",
			}
			register(asset, "project:"+proj.ID, proj.ID, out.ID)
		}
	}

	// B. 时间线渲染视频 (ShopClipProject)
	clips, err := s.repo.ShopClipOutputsForOwner(ownerKey, 60)
	if err == nil {
		for _, clip := range clips {
			res, ok := ensureRes(clip.OutputResourceID)
			if !ok {
				continue
			}
			asset := MarketingVideoAsset{
				AssetID:     "clip:" + clip.ID,
				ResourceID:  res.ID,
				SourceType:  "timeline_render",
				SourceLabel: "时间线渲染视频",
				SourceID:    clip.ID,
				OwnerID:     actorUserID,
				WorkspaceID: workspaceID,
				VideoURL:    assets.FileURL(res.ID),
				CoverURL:    marketingCoverURL(res, ""),
				Duration:    float64(res.DurationMs) / 1000.0,
				DurationMs:  res.DurationMs,
				Width:       res.Width,
				Height:      res.Height,
				FileSize:    res.Size,
				MimeType:    firstNonEmptyMarketing(res.MimeType, "video/mp4"),
				CreatedAt:   clip.UpdatedAt,
				Title:       firstNonEmptyMarketing(clip.Title, "时间线渲染成片"),
				Status:      "ready",
			}
			register(asset, clip.ID)
		}
	}

	// C. AI 短剧导出成片 (DramaEpisode)
	dramas, err := s.repo.DramaFinalEpisodesForOwner(ownerKey, 60)
	if err == nil {
		for _, ep := range dramas {
			res, ok := ensureRes(ep.FinalResourceID)
			if !ok {
				continue
			}
			durMs := ep.DurationMs
			if durMs <= 0 {
				durMs = res.DurationMs
			}
			title := strings.TrimSpace(ep.ProjectName)
			epTitle := firstNonEmptyMarketing(ep.EpisodeTitle, model.DramaEpisodeDefaultTitle(ep.EpisodeNumber))
			if title != "" {
				title = title + " · " + epTitle
			} else {
				title = epTitle
			}
			asset := MarketingVideoAsset{
				AssetID:         "drama:" + ep.EpisodeID,
				ResourceID:      res.ID,
				CoverResourceID: ep.CoverResourceID,
				SourceType:      "drama_final",
				SourceLabel:     "AI短剧成片",
				SourceID:        ep.EpisodeID,
				OwnerID:         actorUserID,
				WorkspaceID:     workspaceID,
				VideoURL:        assets.FileURL(res.ID),
				CoverURL:        marketingCoverURL(res, ep.CoverResourceID),
				Duration:        float64(durMs) / 1000.0,
				DurationMs:      durMs,
				Width:           res.Width,
				Height:          res.Height,
				FileSize:        res.Size,
				MimeType:        firstNonEmptyMarketing(res.MimeType, "video/mp4"),
				CreatedAt:       ep.UpdatedAt,
				Title:           title,
				Script: MarketingScriptInfo{
					Summary: ep.Synopsis,
					Hook:    ep.Hook,
				},
				Status: "ready",
			}
			register(asset, ep.EpisodeID)
		}
	}

	// D. 无限画布已生成视频节点 (CanvasProject)
	canvases, err := s.repo.CanvasProjectsForOwner(ownerKey, 40)
	if err == nil {
		for _, cp := range canvases {
			for _, node := range parseCanvasVideoNodes(cp.PayloadJSON) {
				res, ok := ensureRes(node.ResourceID)
				if !ok {
					continue
				}
				title := firstNonEmptyMarketing(node.Title, cp.Title+" · 视频节点", "画布生成视频")
				asset := MarketingVideoAsset{
					AssetID:         "canvas:" + cp.ID + ":" + res.ID,
					ResourceID:      res.ID,
					CoverResourceID: node.CoverResourceID,
					SourceType:      "canvas_video",
					SourceLabel:     "无限画布视频",
					SourceID:        cp.ID,
					OwnerID:         actorUserID,
					WorkspaceID:     workspaceID,
					VideoURL:        assets.FileURL(res.ID),
					CoverURL:        marketingCoverURL(res, node.CoverResourceID),
					Duration:        float64(res.DurationMs) / 1000.0,
					DurationMs:      res.DurationMs,
					Width:           res.Width,
					Height:          res.Height,
					FileSize:        res.Size,
					MimeType:        firstNonEmptyMarketing(res.MimeType, "video/mp4"),
					CreatedAt:       cp.UpdatedAt,
					Title:           title,
					Prompt:          node.Prompt,
					Status:          "ready",
				}
				register(asset, "node:"+node.NodeID)
			}
		}
	}

	// E. 普通视频生成任务 (Task)
	videoTasks, err := s.repo.SucceededVideoTasksForOwner(ownerKey, 80)
	if err == nil {
		for _, t := range videoTasks {
			resID := extractResourceIDFromJSON(t.ResultJSON)
			res, ok := ensureRes(resID)
			if !ok {
				continue
			}
			title := summarizePromptAsTitle(t.Prompt, "视频生成作品")
			asset := MarketingVideoAsset{
				AssetID:     "task:" + t.ID,
				ResourceID:  res.ID,
				SourceType:  "video_generation",
				SourceLabel: "普通视频生成",
				SourceID:    t.ID,
				OwnerID:     actorUserID,
				WorkspaceID: workspaceID,
				VideoURL:    assets.FileURL(res.ID),
				CoverURL:    marketingCoverURL(res, ""),
				Duration:    float64(res.DurationMs) / 1000.0,
				DurationMs:  res.DurationMs,
				Width:       res.Width,
				Height:      res.Height,
				FileSize:    res.Size,
				MimeType:    firstNonEmptyMarketing(res.MimeType, "video/mp4"),
				CreatedAt:   t.CreatedAt,
				Title:       title,
				Prompt:      strings.TrimSpace(t.Prompt),
				Status:      "ready",
			}
			register(asset, t.ID)
		}
	}

	// F. 作品中心 / 资产库记录 (Asset kind=video)
	libAssets, err := s.repo.VideoAssetsLibraryForOwner(ownerKey, 120)
	if err == nil {
		for _, la := range libAssets {
			resID, prompt := extractAssetResourceAndPrompt(la.PayloadJSON)
			res, ok := ensureRes(resID)
			if !ok {
				continue
			}
			asset := MarketingVideoAsset{
				AssetID:     "asset:" + la.ID,
				ResourceID:  res.ID,
				SourceType:  "works_library",
				SourceLabel: "历史作品",
				SourceID:    la.ID,
				OwnerID:     actorUserID,
				WorkspaceID: workspaceID,
				VideoURL:    assets.FileURL(res.ID),
				CoverURL:    marketingCoverURL(res, ""),
				Duration:    float64(res.DurationMs) / 1000.0,
				DurationMs:  res.DurationMs,
				Width:       res.Width,
				Height:      res.Height,
				FileSize:    res.Size,
				MimeType:    firstNonEmptyMarketing(res.MimeType, "video/mp4"),
				CreatedAt:   la.CreatedAt,
				Title:       firstNonEmptyMarketing(la.Title, summarizePromptAsTitle(prompt, "我的视频作品")),
				Prompt:      prompt,
				Status:      "ready",
			}
			register(asset, la.ID)
		}
	}

	// G. 本地上传视频或其他底层就绪视频 Resource
	for _, res := range readyVideos {
		if _, exists := byResource[res.ID]; exists {
			continue
		}
		asset := MarketingVideoAsset{
			AssetID:     "res:" + res.ID,
			ResourceID:  res.ID,
			SourceType:  "local_upload",
			SourceLabel: "本地上传视频",
			SourceID:    res.ID,
			OwnerID:     actorUserID,
			WorkspaceID: workspaceID,
			VideoURL:    assets.FileURL(res.ID),
			CoverURL:    marketingCoverURL(res, ""),
			Duration:    float64(res.DurationMs) / 1000.0,
			DurationMs:  res.DurationMs,
			Width:       res.Width,
			Height:      res.Height,
			FileSize:    res.Size,
			MimeType:    firstNonEmptyMarketing(res.MimeType, "video/mp4"),
			CreatedAt:   res.CreatedAt,
			Title:       "上传视频 " + res.CreatedAt.Format("01-02 15:04"),
			Status:      "ready",
		}
		register(asset, res.ID)
	}

	// 2. 精确按 AssetIDs 过滤（支持快捷入口携带任意 assetId / resourceId / projectId / taskId）
	if len(query.AssetIDs) > 0 {
		picked := make([]MarketingVideoAsset, 0, len(query.AssetIDs))
		seenRes := make(map[string]struct{})
		for _, rawID := range query.AssetIDs {
			clean := strings.TrimSpace(rawID)
			if clean == "" {
				continue
			}
			resID := aliasIndex[clean]
			if resID == "" {
				// 尝试剥离前缀直接按 resourceId 读取（例如新刚上传完的视频资源）
				candidate := strings.TrimPrefix(strings.TrimPrefix(clean, "res:"), "resource:")
				if r, ok := ensureRes(candidate); ok {
					item := MarketingVideoAsset{
						AssetID:     "res:" + r.ID,
						ResourceID:  r.ID,
						SourceType:  "local_upload",
						SourceLabel: "本地上传视频",
						SourceID:    r.ID,
						OwnerID:     actorUserID,
						WorkspaceID: workspaceID,
						VideoURL:    assets.FileURL(r.ID),
						CoverURL:    marketingCoverURL(r, ""),
						Duration:    float64(r.DurationMs) / 1000.0,
						DurationMs:  r.DurationMs,
						Width:       r.Width,
						Height:      r.Height,
						FileSize:    r.Size,
						MimeType:    firstNonEmptyMarketing(r.MimeType, "video/mp4"),
						CreatedAt:   r.CreatedAt,
						Title:       "视频素材 " + r.CreatedAt.Format("01-02 15:04"),
						Status:      "ready",
					}
					byResource[r.ID] = item
					resID = r.ID
				}
			}
			if resID == "" {
				continue
			}
			if _, dup := seenRes[resID]; dup {
				continue
			}
			seenRes[resID] = struct{}{}
			picked = append(picked, byResource[resID])
		}
		return picked, nil
	}

	// 3. 常规列表筛选与按时间倒序排序
	out := make([]MarketingVideoAsset, 0, len(byResource))
	kw := strings.ToLower(strings.TrimSpace(query.Keyword))
	srcFilter := strings.TrimSpace(query.SourceType)
	for _, item := range byResource {
		if srcFilter != "" && srcFilter != "all" && item.SourceType != srcFilter {
			continue
		}
		if kw != "" {
			hay := strings.ToLower(item.Title + " " + item.Prompt + " " + item.ProductInfo.Name + " " + item.SourceLabel)
			if !strings.Contains(hay, kw) {
				continue
			}
		}
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// ResolveMarketingAsset 严格校验当前用户/工作空间对指定视频资产的归属权限并返回统一结构。
func (s *Service) ResolveMarketingAsset(actorUserID, teamID, assetRef string) (*MarketingVideoAsset, error) {
	assetRef = strings.TrimSpace(assetRef)
	if assetRef == "" {
		return nil, BadAuthRequest("请选择要发布的视频素材")
	}
	items, err := s.ListMarketingAssets(actorUserID, teamID, MarketingAssetQuery{AssetIDs: []string{assetRef}, Limit: 1})
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, Forbidden("该视频不存在、尚未生成完成，或不属于当前工作空间")
	}
	return &items[0], nil
}

func marketingSourceRichness(item MarketingVideoAsset) int {
	score := 1
	switch item.SourceType {
	case "lingxi_hub", "viral_video", "video_replication", "video_creation":
		score = 10
	case "drama_final":
		score = 9
	case "timeline_render":
		score = 8
	case "canvas_video":
		score = 7
	case "video_generation":
		score = 6
	case "works_library":
		score = 4
	}
	if item.ProductInfo.Name != "" {
		score += 2
	}
	if item.Script.Summary != "" || len(item.Script.Shots) > 0 {
		score += 2
	}
	return score
}

type canvasVideoNodeInfo struct {
	NodeID          string
	ResourceID      string
	CoverResourceID string
	Title           string
	Prompt          string
}

func parseCanvasVideoNodes(payloadJSON string) []canvasVideoNodeInfo {
	if strings.TrimSpace(payloadJSON) == "" {
		return nil
	}
	var doc struct {
		Nodes []map[string]any `json:"nodes"`
	}
	if json.Unmarshal([]byte(payloadJSON), &doc) != nil {
		return nil
	}
	var out []canvasVideoNodeInfo
	for _, n := range doc.Nodes {
		nodeID, _ := n["id"].(string)
		data, _ := n["data"].(map[string]any)
		if data == nil {
			data = n
		}
		kind, _ := data["kind"].(string)
		nodeType, _ := n["type"].(string)
		mime, _ := data["mimeType"].(string)
		if !strings.Contains(strings.ToLower(kind+" "+nodeType+" "+mime), "video") {
			continue
		}
		rawRes := firstStringFromMap(data, "resourceId", "videoResourceId", "storageKey", "url", "src")
		resID := extractCanonicalResourceID(rawRes)
		if resID == "" {
			continue
		}
		coverID := extractCanonicalResourceID(firstStringFromMap(data, "coverResourceId", "posterResourceId", "coverUrl"))
		out = append(out, canvasVideoNodeInfo{
			NodeID:          nodeID,
			ResourceID:      resID,
			CoverResourceID: coverID,
			Title:           firstStringFromMap(data, "title", "label", "name"),
			Prompt:          firstStringFromMap(data, "prompt", "description"),
		})
	}
	return out
}

func firstStringFromMap(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func extractCanonicalResourceID(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "resource:") {
		return strings.TrimSpace(strings.TrimPrefix(raw, "resource:"))
	}
	if id := assets.IDFromFileURL(raw); id != "" {
		return id
	}
	if id := assets.ValidID(raw); id != "" {
		return id
	}
	return ""
}

func extractResourceIDFromJSON(rawJSON string) string {
	if strings.TrimSpace(rawJSON) == "" {
		return ""
	}
	var m map[string]any
	if json.Unmarshal([]byte(rawJSON), &m) != nil {
		return ""
	}
	for _, k := range []string{"resourceId", "videoResourceId", "url", "videoUrl", "storageKey"} {
		if id := extractCanonicalResourceID(firstStringFromMap(m, k)); id != "" {
			return id
		}
	}
	if items, ok := m["videos"].([]any); ok && len(items) > 0 {
		if first, ok := items[0].(map[string]any); ok {
			return extractCanonicalResourceID(firstStringFromMap(first, "resourceId", "url", "storageKey"))
		}
		if s, ok := items[0].(string); ok {
			return extractCanonicalResourceID(s)
		}
	}
	return ""
}

func extractAssetResourceAndPrompt(payloadJSON string) (string, string) {
	if strings.TrimSpace(payloadJSON) == "" {
		return "", ""
	}
	var m map[string]any
	if json.Unmarshal([]byte(payloadJSON), &m) != nil {
		return "", ""
	}
	prompt := firstStringFromMap(m, "prompt")
	if data, ok := m["data"].(map[string]any); ok {
		if prompt == "" {
			prompt = firstStringFromMap(data, "prompt")
		}
		if id := extractCanonicalResourceID(firstStringFromMap(data, "resourceId", "storageKey", "url")); id != "" {
			return id, prompt
		}
	}
	return extractCanonicalResourceID(firstStringFromMap(m, "resourceId", "storageKey", "url")), prompt
}

func summarizePromptAsTitle(prompt, fallback string) string {
	p := strings.TrimSpace(strings.ReplaceAll(prompt, "\n", " "))
	if p == "" {
		return fallback
	}
	runes := []rune(p)
	if len(runes) > 26 {
		return string(runes[:26]) + "…"
	}
	return p
}

// ---------- 视频封面处理：原有封面 / 视频截帧 / 自定义上传 / AI 封面建议 ----------

type MarketingCoverRequest struct {
	AssetID         string   `json:"assetId"`
	Mode            string   `json:"mode"` // existing | upload | frame | ai_suggest | ai_generate
	CoverResourceID string   `json:"coverResourceId,omitempty"`
	FrameDataURL    string   `json:"frameDataUrl,omitempty"`
	TimestampSec    float64  `json:"timestampSec,omitempty"`
	Platform        string   `json:"platform,omitempty"`
	Ratio           string   `json:"ratio,omitempty"`
	TitleHint       string   `json:"titleHint,omitempty"`
	StylePrompt     string   `json:"stylePrompt,omitempty"`
	ProductName     string   `json:"productName,omitempty"`
	SellingPoints   []string `json:"sellingPoints,omitempty"`
	Material        string   `json:"material,omitempty"`
	TargetAudience  string   `json:"targetAudience,omitempty"`
	Tone            string   `json:"tone,omitempty"`
	CoverStyle      string   `json:"coverStyle,omitempty"`
}

type MarketingCoverResponse struct {
	Mode                string `json:"mode"`
	CoverResourceID     string `json:"coverResourceId,omitempty"`
	CoverURL            string `json:"coverUrl"`
	CoverTitle          string `json:"coverTitle,omitempty"`
	CoverSubTag         string `json:"coverSubTag,omitempty"`
	CoverPrompt         string `json:"coverPrompt,omitempty"`
	SubjectMatchSummary string `json:"subjectMatchSummary,omitempty"`
	VisualSummary       string `json:"visualSummary,omitempty"`
	Ratio               string `json:"ratio,omitempty"`
	ModelUsed           string `json:"modelUsed,omitempty"`
}

func resolveMarketingRequestedCoverRatio(explicitRatio string, s *Service, platform string) string {
	switch strings.TrimSpace(explicitRatio) {
	case "3:4", "16:9", "9:16", "4:3", "1:1":
		return strings.TrimSpace(explicitRatio)
	}
	if cap, ok := s.MarketingPlatformByID(platform); ok && len(cap.CoverRatios) > 0 {
		return cap.CoverRatios[0]
	}
	return "3:4"
}

func resolveCleanMarketingCoverSubject(titleHint string, asset *MarketingVideoAsset) string {
	cleanHint := strings.TrimSpace(titleHint)
	if isAutoPlaceholderVideoTitle(cleanHint) {
		cleanHint = ""
	}
	assetTitle := ""
	if asset != nil && !isAutoPlaceholderVideoTitle(asset.Title) {
		assetTitle = asset.Title
	}
	var prodInfoName string
	if asset != nil && !isAutoPlaceholderVideoTitle(asset.ProductInfo.Name) {
		prodInfoName = asset.ProductInfo.Name
	}
	return firstNonEmptyMarketing(cleanHint, prodInfoName, assetTitle)
}

func (s *Service) resolveMarketingVideoResourceFast(actorUserID, teamID, ownerKey, assetRef string) (*MarketingVideoAsset, error) {
	trimmed := strings.TrimSpace(assetRef)
	if trimmed == "" {
		return nil, BadAuthRequest("请选择要发布的视频素材")
	}
	resCandidate := ""
	switch {
	case strings.HasPrefix(trimmed, "res:"):
		resCandidate = strings.TrimSpace(strings.TrimPrefix(trimmed, "res:"))
	case strings.HasPrefix(trimmed, "resource:"):
		resCandidate = strings.TrimSpace(strings.TrimPrefix(trimmed, "resource:"))
	default:
		if id := assets.ValidID(trimmed); id != "" {
			resCandidate = id
		}
	}
	if resCandidate != "" {
		if r, lookupErr := s.repo.ResourceForUser(ownerKey, resCandidate); lookupErr == nil && r != nil && r.Status == model.ResourceStatusReady && r.Kind == "video" {
			_, workspaceID, _ := s.marketingScope(actorUserID, teamID)
			return &MarketingVideoAsset{
				AssetID:     "res:" + r.ID,
				ResourceID:  r.ID,
				SourceType:  "local_upload",
				SourceLabel: "本地上传视频",
				SourceID:    r.ID,
				OwnerID:     actorUserID,
				WorkspaceID: workspaceID,
				VideoURL:    assets.FileURL(r.ID),
				CoverURL:    marketingCoverURL(*r, ""),
				Duration:    float64(r.DurationMs) / 1000.0,
				DurationMs:  r.DurationMs,
				Width:       r.Width,
				Height:      r.Height,
				FileSize:    r.Size,
				MimeType:    firstNonEmptyMarketing(r.MimeType, "video/mp4"),
				CreatedAt:   r.CreatedAt,
				Title:       "上传视频 " + r.CreatedAt.Format("01-02 15:04"),
				Status:      "ready",
			}, nil
		}
	}
	return s.ResolveMarketingAsset(actorUserID, teamID, assetRef)
}

func (s *Service) PrepareMarketingCover(ctx context.Context, actorUserID, teamID string, req MarketingCoverRequest) (*MarketingCoverResponse, error) {
	ownerKey, _, err := s.marketingScope(actorUserID, teamID)
	if err != nil {
		return nil, err
	}
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	var asset *MarketingVideoAsset
	if mode == "frame" || mode == "upload" {
		asset, err = s.resolveMarketingVideoResourceFast(actorUserID, teamID, ownerKey, req.AssetID)
	} else {
		asset, err = s.ResolveMarketingAsset(actorUserID, teamID, req.AssetID)
	}
	if err != nil {
		return nil, err
	}
	switch mode {
	case "", "existing":
		if asset.CoverURL == "" {
			return nil, BadAuthRequest("当前视频暂无现成封面，请使用「从视频截取封面」或「上传自定义封面」")
		}
		return &MarketingCoverResponse{
			Mode:            "existing",
			CoverResourceID: asset.CoverResourceID,
			CoverURL:        asset.CoverURL,
		}, nil

	case "upload":
		resID := extractCanonicalResourceID(req.CoverResourceID)
		if resID == "" {
			return nil, BadAuthRequest("请先上传封面图片")
		}
		res, lookupErr := s.repo.ResourceForUser(ownerKey, resID)
		if errors.Is(lookupErr, gorm.ErrRecordNotFound) {
			return nil, Forbidden("封面图片不存在或无权访问")
		}
		if lookupErr != nil {
			return nil, lookupErr
		}
		if res.Kind != "image" && !strings.HasPrefix(res.MimeType, "image/") {
			return nil, BadAuthRequest("封面文件必须是 PNG/JPG/WebP 图片格式")
		}
		return &MarketingCoverResponse{
			Mode:            "upload",
			CoverResourceID: res.ID,
			CoverURL:        assets.FileURL(res.ID),
		}, nil

	case "frame":
		dataURL := strings.TrimSpace(req.FrameDataURL)
		if dataURL == "" {
			// 服务端通过 ffmpeg 从视频流按秒截取真实帧
			extracted, extractErr := s.extractVideoFrameAsDataURL(ctx, ownerKey, asset.ResourceID, req.TimestampSec)
			if extractErr != nil {
				return nil, extractErr
			}
			dataURL = extracted
		}
		if !strings.HasPrefix(dataURL, "data:image/") {
			return nil, BadAuthRequest("截取的视频帧格式无效")
		}
		coverID, storedURL, storeErr := s.persistMarketingCoverDataURL(ownerKey, dataURL)
		if storeErr != nil {
			return nil, storeErr
		}
		// 同步更新原视频缩略图（若原视频尚无缩略图）
		if mimeType, rawB64, ok := splitDataURL(dataURL); ok && strings.HasPrefix(mimeType, "image/") {
			if decoded, decErr := base64.StdEncoding.DecodeString(rawB64); decErr == nil && len(decoded) <= 2<<20 {
				_ = s.SaveVideoPoster(ownerKey, asset.ResourceID, bytes.NewReader(decoded))
			}
		}
		return &MarketingCoverResponse{
			Mode:            "frame",
			CoverResourceID: coverID,
			CoverURL:        firstNonEmptyMarketing(storedURL, assets.FileURL(coverID)),
		}, nil

	case "ai_generate":
		ratio := resolveMarketingRequestedCoverRatio(req.Ratio, s, req.Platform)
		prodName := resolveCleanMarketingCoverSubject(firstNonEmptyMarketing(req.ProductName, req.TitleHint), asset)
		return s.generateMarketingCoverWithImageModel(ctx, actorUserID, ownerKey, asset, req, ratio, prodName)

	case "ai_suggest":
		setting, _, sErr := s.loadStoredMarketingWorkbenchSetting()
		if sErr != nil {
			return nil, sErr
		}
		ratio := resolveMarketingRequestedCoverRatio(req.Ratio, s, req.Platform)
		prodName := resolveCleanMarketingCoverSubject(firstNonEmptyMarketing(req.ProductName, req.TitleHint), asset)
		plan, genErr := s.generateAICoverSuggestion(ctx, actorUserID, ownerKey, asset, setting, req, ratio, prodName)
		if genErr != nil {
			return nil, genErr
		}
		return &MarketingCoverResponse{
			Mode:                "ai_suggest",
			CoverResourceID:     asset.CoverResourceID,
			CoverURL:            asset.CoverURL,
			CoverTitle:          plan.CoverTitle,
			CoverSubTag:         plan.CoverSubTag,
			CoverPrompt:         plan.CoverPrompt,
			SubjectMatchSummary: plan.SubjectMatchSummary,
			VisualSummary:       plan.VisualSummary,
			Ratio:               ratio,
		}, nil

	default:
		return nil, BadAuthRequest("不支持的封面模式：" + req.Mode)
	}
}

func runFFmpegExtractFrame(ctx context.Context, ffmpegPath, inputArg string, seekSec float64) ([]byte, error) {
	if seekSec < 0 {
		seekSec = 0
	}
	execOnce := func(at float64) ([]byte, error) {
		var outBuf bytes.Buffer
		var errBuf bytes.Buffer
		callCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(
			callCtx,
			ffmpegPath,
			"-hide_banner", "-loglevel", "error", "-nostdin",
			"-ss", fmt.Sprintf("%.2f", at),
			"-i", inputArg,
			"-frames:v", "1",
			"-vf", "scale='min(1280,iw)':-2",
			"-f", "image2pipe",
			"-vcodec", "mjpeg",
			"-q:v", "3",
			"pipe:1",
		)
		cmd.Stdout = &outBuf
		cmd.Stderr = &errBuf
		if runErr := cmd.Run(); runErr != nil || outBuf.Len() == 0 {
			if runErr != nil {
				return nil, fmt.Errorf("ffmpeg 截帧失败：%w %s", runErr, strings.TrimSpace(errBuf.String()))
			}
			return nil, fmt.Errorf("ffmpeg 截帧输出为空：%s", strings.TrimSpace(errBuf.String()))
		}
		raw := outBuf.Bytes()
		if _, decErr := jpeg.DecodeConfig(bytes.NewReader(raw)); decErr != nil {
			return nil, fmt.Errorf("截取画面解码失败：%w", decErr)
		}
		return raw, nil
	}
	raw, err := execOnce(seekSec)
	if err != nil && seekSec > 0 {
		return execOnce(0)
	}
	return raw, err
}

func isJPEGFrameMostlyBlack(raw []byte) bool {
	img, err := jpeg.Decode(bytes.NewReader(raw))
	if err != nil {
		return false
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return false
	}
	const samples = 16
	lumas := make([]float64, 0, samples*samples)
	var sum float64
	for sy := 0; sy < samples; sy++ {
		y := b.Min.Y + (sy*h)/samples
		if y >= b.Max.Y {
			y = b.Max.Y - 1
		}
		for sx := 0; sx < samples; sx++ {
			x := b.Min.X + (sx*w)/samples
			if x >= b.Max.X {
				x = b.Max.X - 1
			}
			r, g, bl, _ := img.At(x, y).RGBA()
			// RGBA() returns 16-bit premultiplied values [0, 65535].
			luma := (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(bl)) / 257.0
			lumas = append(lumas, luma)
			sum += luma
		}
	}
	if len(lumas) == 0 {
		return false
	}
	sort.Float64s(lumas)
	mean := sum / float64(len(lumas))
	p95Idx := int(float64(len(lumas)-1) * 0.95)
	return mean < 12 && lumas[p95Idx] < 24
}

func extractNonBlackFrameFromInput(ctx context.Context, ffmpegPath, inputArg string, timestampSec, durationSec float64) ([]byte, error) {
	if timestampSec > 0.15 {
		return runFFmpegExtractFrame(ctx, ffmpegPath, inputArg, timestampSec)
	}
	candidates := []float64{0.1, 0.6, 1.5, 3.0}
	if durationSec > 0.3 {
		maxSec := durationSec - 0.1
		filtered := make([]float64, 0, len(candidates))
		seen := make(map[int]bool)
		for _, c := range candidates {
			if c > maxSec {
				c = maxSec
			}
			if c < 0 {
				c = 0
			}
			key := int(c * 100)
			if !seen[key] {
				seen[key] = true
				filtered = append(filtered, c)
			}
		}
		if len(filtered) > 0 {
			candidates = filtered
		}
	}
	var lastValid []byte
	var lastErr error
	for _, sec := range candidates {
		raw, err := runFFmpegExtractFrame(ctx, ffmpegPath, inputArg, sec)
		if err != nil {
			lastErr = err
			continue
		}
		lastValid = raw
		if !isJPEGFrameMostlyBlack(raw) {
			return raw, nil
		}
	}
	if len(lastValid) > 0 {
		return lastValid, nil
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, errors.New("无法从视频中抽取有效画面")
}

func (s *Service) extractVideoFrameAsDataURL(ctx context.Context, ownerKey, videoResourceID string, timestampSec float64) (string, error) {
	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		return "", BadAuthRequest("服务端未检测到 ffmpeg，请在页面播放器中直接点击截取当前画面")
	}
	resource, err := s.repo.ResourceForUser(ownerKey, videoResourceID)
	if err != nil {
		return "", err
	}
	if resource.Status != model.ResourceStatusReady {
		return "", BadAuthRequest("视频资源尚未上传完成")
	}
	if timestampSec < 0 {
		timestampSec = 0
	}
	durationSec := float64(resource.DurationMs) / 1000.0

	var frameBytes []byte
	var extractErr error
	if resource.Provider == "local" {
		localPath := s.resourceObjectPath(resource.ObjectKey)
		frameBytes, extractErr = extractNonBlackFrameFromInput(ctx, ffmpegPath, localPath, timestampSec, durationSec)
	} else {
		// Remote object storage (TOS/OSS/S3): seek via HTTP Range on a short-lived presigned origin URL.
		if setting, setErr := s.ossSettingForResource(ownerKey, resource); setErr == nil && setting.AccessKeyID != "" && setting.AccessKeySecret != "" {
			setting.Provider = firstNonEmpty(resource.Provider, setting.Provider)
			setting.Endpoint = firstNonEmpty(resource.Endpoint, setting.Endpoint)
			setting.Bucket = firstNonEmpty(resource.Bucket, setting.Bucket)
			setting = s.storageSettingWithRuntimePolicy(setting)
			if signedURL, signErr := storage.SignedOriginObjectURL(setting, resource.ObjectKey, time.Now().Add(2*time.Minute)); signErr == nil && signedURL != "" {
				frameBytes, extractErr = extractNonBlackFrameFromInput(ctx, ffmpegPath, signedURL, timestampSec, durationSec)
			} else {
				extractErr = signErr
			}
		}
		// Fallback: stage a seekable local temp file when direct HTTP Range seek fails.
		if len(frameBytes) == 0 {
			if tmpPath, cleanup, stageErr := s.stageMarketingVideoTempFile(ownerKey, videoResourceID, 256<<20); stageErr == nil {
				frameBytes, extractErr = extractNonBlackFrameFromInput(ctx, ffmpegPath, tmpPath, timestampSec, durationSec)
				cleanup()
			} else if extractErr == nil {
				extractErr = stageErr
			}
		}
	}
	if len(frameBytes) == 0 {
		if extractErr != nil {
			return "", BadAuthRequest("服务端截取视频帧失败，请在视频播放器预览时直接截取当前画面")
		}
		return "", BadAuthRequest("服务端截取视频帧失败，请在视频播放器预览时直接截取当前画面")
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(frameBytes), nil
}
