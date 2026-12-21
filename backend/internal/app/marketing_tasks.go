package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"yingce/backend/internal/assets"
	"yingce/backend/internal/kernel"
	"yingce/backend/internal/model"

	"gorm.io/gorm"
)

const marketingClaimLeaseTTL = 3 * time.Minute

// ---------- 草稿管理 (Drafts / Campaigns) ----------

type MarketingContentInput struct {
	AssetID         string         `json:"assetId"`
	Platform        string         `json:"platform"`
	Title           string         `json:"title"`
	Description     string         `json:"description"`
	Hashtags        []string       `json:"hashtags"`
	CoverAssetID    string         `json:"coverAssetId,omitempty"`
	CoverURL        string         `json:"coverUrl,omitempty"`
	PlatformOptions map[string]any `json:"platformOptions,omitempty"`
	LockedFields    []string       `json:"lockedFields,omitempty"`
}

type MarketingDraftSaveRequest struct {
	CampaignID        string                  `json:"campaignId,omitempty"`
	Name              string                  `json:"name"`
	AssetIDs          []string                `json:"assetIds"`
	SelectedPlatforms []string                `json:"selectedPlatforms"`
	AccountMap        map[string]string       `json:"accountMap"` // platform -> accountId
	UnifiedCopy       map[string]any          `json:"unifiedCopy,omitempty"`
	PublishMode       string                  `json:"publishMode,omitempty"`
	ScheduledAt       *time.Time              `json:"scheduledAt,omitempty"`
	Timezone          string                  `json:"timezone,omitempty"`
	Contents          []MarketingContentInput `json:"contents"`
}

type MarketingContentView struct {
	ID              string         `json:"id"`
	CampaignID      string         `json:"campaignId"`
	AssetID         string         `json:"assetId"`
	Platform        string         `json:"platform"`
	Title           string         `json:"title"`
	Description     string         `json:"description"`
	Hashtags        []string       `json:"hashtags"`
	CoverAssetID    string         `json:"coverAssetId,omitempty"`
	CoverURL        string         `json:"coverUrl,omitempty"`
	PlatformOptions map[string]any `json:"platformOptions"`
	LockedFields    []string       `json:"lockedFields"`
	ContentVersion  int            `json:"contentVersion"`
	UpdatedAt       time.Time      `json:"updatedAt"`
}

type MarketingDraftView struct {
	ID                string                 `json:"id"`
	Name              string                 `json:"name"`
	Status            string                 `json:"status"`
	AssetIDs          []string               `json:"assetIds"`
	SelectedPlatforms []string               `json:"selectedPlatforms"`
	AccountMap        map[string]string      `json:"accountMap"`
	UnifiedCopy       map[string]any         `json:"unifiedCopy"`
	PublishMode       string                 `json:"publishMode"`
	ScheduledAt       *time.Time             `json:"scheduledAt,omitempty"`
	Timezone          string                 `json:"timezone"`
	Contents          []MarketingContentView `json:"contents"`
	CreatedAt         time.Time              `json:"createdAt"`
	UpdatedAt         time.Time              `json:"updatedAt"`
}

func (s *Service) SaveMarketingDraft(actorUserID, teamID string, req MarketingDraftSaveRequest) (*MarketingDraftView, error) {
	_, workspaceID, err := s.marketingScope(actorUserID, teamID)
	if err != nil {
		return nil, err
	}
	for _, aid := range req.AssetIDs {
		if _, err := s.ResolveMarketingAsset(actorUserID, teamID, aid); err != nil {
			return nil, err
		}
	}
	now := time.Now().UTC()
	campaignID := strings.TrimSpace(req.CampaignID)
	if campaignID == "" {
		campaignID = kernel.NewID()
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "多平台发布草稿 " + now.In(time.FixedZone("CST", 8*3600)).Format("01-02 15:04")
	}
	tz := firstNonEmptyMarketing(req.Timezone, "Asia/Shanghai")
	pubMode := firstNonEmptyMarketing(req.PublishMode, "immediate")
	if req.ScheduledAt != nil {
		pubMode = "scheduled"
	}

	assetIDsJSON, _ := json.Marshal(req.AssetIDs)
	platJSON, _ := json.Marshal(req.SelectedPlatforms)
	accMapJSON, _ := json.Marshal(req.AccountMap)
	unifiedJSON, _ := json.Marshal(req.UnifiedCopy)

	campaign := &model.MarketingCampaign{
		ID:                    campaignID,
		UserID:                actorUserID,
		WorkspaceID:           workspaceID,
		Name:                  clampRunes(name, 220),
		Status:                "draft",
		AssetIDsJSON:          string(assetIDsJSON),
		SelectedPlatformsJSON: string(platJSON),
		AccountMapJSON:        string(accMapJSON),
		UnifiedCopyJSON:       string(unifiedJSON),
		PublishMode:           pubMode,
		ScheduledAt:           req.ScheduledAt,
		Timezone:              tz,
		CreatedAt:             now,
		UpdatedAt:             now,
	}

	contentRows := make([]model.MarketingContent, 0, len(req.Contents))
	for _, c := range req.Contents {
		plat := normalizeMarketingPlatformID(c.Platform)
		if plat == "" || strings.TrimSpace(c.AssetID) == "" {
			continue
		}
		tagsJSON, _ := json.Marshal(c.Hashtags)
		optsJSON, _ := json.Marshal(c.PlatformOptions)
		locksJSON, _ := json.Marshal(c.LockedFields)
		contentRows = append(contentRows, model.MarketingContent{
			ID:                  kernel.NewID(),
			CampaignID:          campaignID,
			AssetID:             strings.TrimSpace(c.AssetID),
			Platform:            plat,
			Title:               clampRunes(c.Title, 280),
			Description:         c.Description,
			HashtagsJSON:        string(tagsJSON),
			CoverAssetID:        strings.TrimSpace(c.CoverAssetID),
			CoverURL:            strings.TrimSpace(c.CoverURL),
			PlatformOptionsJSON: string(optsJSON),
			LockedFieldsJSON:    string(locksJSON),
			ContentVersion:      1,
			CreatedAt:           now,
			UpdatedAt:           now,
		})
	}

	if err := s.repo.SaveMarketingCampaignWithContents(campaign, contentRows); err != nil {
		return nil, err
	}
	return toMarketingDraftView(*campaign, contentRows), nil
}

func (s *Service) ListMarketingDrafts(actorUserID, teamID string) ([]MarketingDraftView, error) {
	_, workspaceID, err := s.marketingScope(actorUserID, teamID)
	if err != nil {
		return nil, err
	}
	campaigns, contentsMap, err := s.repo.ListMarketingCampaigns(actorUserID, workspaceID, "", 40)
	if err != nil {
		return nil, err
	}
	out := make([]MarketingDraftView, 0, len(campaigns))
	for _, c := range campaigns {
		out = append(out, *toMarketingDraftView(c, contentsMap[c.ID]))
	}
	return out, nil
}

func (s *Service) DeleteMarketingDraft(actorUserID, teamID, campaignID string) error {
	_, workspaceID, err := s.marketingScope(actorUserID, teamID)
	if err != nil {
		return err
	}
	cleanID := strings.TrimSpace(campaignID)
	if cleanID == "" {
		return BadAuthRequest("缺少草稿 ID")
	}
	deleted, err := s.repo.DeleteMarketingCampaign(actorUserID, workspaceID, cleanID)
	if err != nil {
		return err
	}
	if !deleted {
		return NotFound("草稿不存在或已被删除")
	}
	return nil
}

func toMarketingDraftView(c model.MarketingCampaign, contents []model.MarketingContent) *MarketingDraftView {
	var assetIDs []string
	var plats []string
	accMap := map[string]string{}
	unified := map[string]any{}
	_ = json.Unmarshal([]byte(c.AssetIDsJSON), &assetIDs)
	_ = json.Unmarshal([]byte(c.SelectedPlatformsJSON), &plats)
	_ = json.Unmarshal([]byte(c.AccountMapJSON), &accMap)
	_ = json.Unmarshal([]byte(c.UnifiedCopyJSON), &unified)

	cViews := make([]MarketingContentView, 0, len(contents))
	for _, row := range contents {
		var tags []string
		opts := map[string]any{}
		var locks []string
		_ = json.Unmarshal([]byte(row.HashtagsJSON), &tags)
		_ = json.Unmarshal([]byte(row.PlatformOptionsJSON), &opts)
		_ = json.Unmarshal([]byte(row.LockedFieldsJSON), &locks)
		cViews = append(cViews, MarketingContentView{
			ID:              row.ID,
			CampaignID:      row.CampaignID,
			AssetID:         row.AssetID,
			Platform:        row.Platform,
			Title:           row.Title,
			Description:     row.Description,
			Hashtags:        tags,
			CoverAssetID:    row.CoverAssetID,
			CoverURL:        row.CoverURL,
			PlatformOptions: opts,
			LockedFields:    locks,
			ContentVersion:  row.ContentVersion,
			UpdatedAt:       row.UpdatedAt,
		})
	}
	return &MarketingDraftView{
		ID:                c.ID,
		Name:              c.Name,
		Status:            c.Status,
		AssetIDs:          assetIDs,
		SelectedPlatforms: plats,
		AccountMap:        accMap,
		UnifiedCopy:       unified,
		PublishMode:       c.PublishMode,
		ScheduledAt:       c.ScheduledAt,
		Timezone:          c.Timezone,
		Contents:          cViews,
		CreatedAt:         c.CreatedAt,
		UpdatedAt:         c.UpdatedAt,
	}
}

// ---------- 第十三部分：发布任务状态机、创建防重、独立子任务与幂等回传 ----------

type PublishContentSnapshot struct {
	AssetID         string         `json:"assetId"`
	AssetTitle      string         `json:"assetTitle"`
	VideoResourceID string         `json:"videoResourceId"`
	CoverResourceID string         `json:"coverResourceId,omitempty"`
	CoverURL        string         `json:"coverUrl,omitempty"`
	Platform        string         `json:"platform"`
	PlatformName    string         `json:"platformName"`
	AccountID       string         `json:"accountId,omitempty"`
	AccountNickname string         `json:"accountNickname,omitempty"`
	AccountIDValue  string         `json:"accountIdentifier,omitempty"`
	Title           string         `json:"title"`
	Description     string         `json:"description"`
	Hashtags        []string       `json:"hashtags"`
	PlatformOptions map[string]any `json:"platformOptions,omitempty"`
	ScheduledAt     *time.Time     `json:"scheduledAt,omitempty"`
	Timezone        string         `json:"timezone"`
}

type CreateMarketingTaskItemInput struct {
	AssetID         string         `json:"assetId"`
	Platform        string         `json:"platform"`
	AccountID       string         `json:"accountId,omitempty"`
	DeviceID        string         `json:"deviceId,omitempty"`
	Title           string         `json:"title"`
	Description     string         `json:"description"`
	Hashtags        []string       `json:"hashtags"`
	CoverResourceID string         `json:"coverResourceId,omitempty"`
	CoverURL        string         `json:"coverUrl,omitempty"`
	PlatformOptions map[string]any `json:"platformOptions,omitempty"`
	ScheduledAt     *time.Time     `json:"scheduledAt,omitempty"`
}

type CreateMarketingPublishTaskRequest struct {
	CampaignID     string                         `json:"campaignId,omitempty"`
	Title          string                         `json:"title,omitempty"`
	IdempotencyKey string                         `json:"idempotencyKey"`
	PublishMode    string                         `json:"publishMode"` // immediate | scheduled
	ScheduledAt    *time.Time                     `json:"scheduledAt,omitempty"`
	Timezone       string                         `json:"timezone,omitempty"`
	UserConfirmed  bool                           `json:"userConfirmed"`
	Items          []CreateMarketingTaskItemInput `json:"items"`
}

type PublishTaskItemView struct {
	model.PublishTaskItem
	PlatformName     string                 `json:"platformName"`
	AccountNickname  string                 `json:"accountNickname,omitempty"`
	AccountAvatar    string                 `json:"accountAvatar,omitempty"`
	VideoURL         string                 `json:"videoUrl"`
	CoverURL         string                 `json:"coverUrl"`
	CreatorUploadURL string                 `json:"creatorUploadUrl"`
	CreatorManageURL string                 `json:"creatorManageUrl"`
	Snapshot         PublishContentSnapshot `json:"snapshot"`
}

type PublishTaskView struct {
	model.PublishTask
	CoverURL             string                `json:"coverUrl"`
	AssetTitles          []string              `json:"assetTitles"`
	TotalItems           int                   `json:"totalItems"`
	PublishedCount       int                   `json:"publishedCount"`
	WaitingConfirmCount  int                   `json:"waitingConfirmCount"`
	FailedCount          int                   `json:"failedCount"`
	InProgressCount      int                   `json:"inProgressCount"`
	AggregateLabel       string                `json:"aggregateLabel"`
	EstimatedCreditCost  int                   `json:"estimatedCreditCost"`
	Items                []PublishTaskItemView `json:"items"`
	Logs                 []model.PublishLog    `json:"logs,omitempty"`
}

// AggregatePublishTaskStatus 根据全部子任务状态聚合主任务状态（严禁把上传完/填完当成发布成功）。
func AggregatePublishTaskStatus(items []model.PublishTaskItem) (string, *time.Time) {
	if len(items) == 0 {
		return model.PublishAggregateDraft, nil
	}
	var (
		published, failed, cancelled, waitingConfirm, scheduled, pending, active, unknown int
		latestFinish                                                                      time.Time
	)
	for _, it := range items {
		if it.FinishedAt != nil && it.FinishedAt.After(latestFinish) {
			latestFinish = *it.FinishedAt
		}
		switch it.Status {
		case model.PublishStatusPublished:
			published++
		case model.PublishStatusFailed:
			failed++
		case model.PublishStatusCancelled:
			cancelled++
		case model.PublishStatusWaitingConfirm:
			waitingConfirm++
		case model.PublishStatusUnknown:
			unknown++
		case model.PublishStatusScheduled:
			scheduled++
		case model.PublishStatusPending, model.PublishStatusWaitingDevice:
			pending++
		default:
			active++
		}
	}
	total := len(items)
	donePtr := func() *time.Time {
		if latestFinish.IsZero() {
			t := time.Now().UTC()
			return &t
		}
		return &latestFinish
	}

	switch {
	case cancelled == total:
		return model.PublishAggregateCancelled, donePtr()
	case published == total || (published > 0 && published+cancelled == total):
		return model.PublishAggregateAllPublished, donePtr()
	case failed == total || (failed > 0 && failed+cancelled == total):
		return model.PublishAggregateAllFailed, donePtr()
	case waitingConfirm > 0 || unknown > 0:
		return model.PublishAggregateWaitingConfirm, nil
	case active > 0:
		return model.PublishAggregateInProgress, nil
	case published > 0 && (failed > 0) && pending == 0 && scheduled == 0:
		return model.PublishAggregatePartialSuccess, donePtr()
	case scheduled > 0 && published == 0 && failed == 0:
		return model.PublishAggregateScheduled, nil
	default:
		return model.PublishAggregatePending, nil
	}
}

func publishAggregateLabel(agg string) string {
	switch agg {
	case model.PublishAggregateAllPublished:
		return "全部已发布"
	case model.PublishAggregatePartialSuccess:
		return "部分成功"
	case model.PublishAggregateWaitingConfirm:
		return "等待用户确认"
	case model.PublishAggregateInProgress:
		return "发布执行中"
	case model.PublishAggregateAllFailed:
		return "全部失败"
	case model.PublishAggregateCancelled:
		return "已取消"
	case model.PublishAggregateScheduled:
		return "已排期等待执行"
	default:
		return "等待执行"
	}
}

func isValidTaskItemTransition(from, to string) bool {
	if from == to {
		return true
	}
	// 终态保护：PUBLISHED / CANCELLED 不可回退，FAILED 仅能由显式 Retry 接口重置
	if from == model.PublishStatusPublished || from == model.PublishStatusCancelled {
		return false
	}
	allowed := map[string][]string{
		model.PublishStatusDraft:          {model.PublishStatusPending, model.PublishStatusScheduled, model.PublishStatusWaitingDevice, model.PublishStatusCancelled},
		model.PublishStatusScheduled:      {model.PublishStatusPending, model.PublishStatusWaitingDevice, model.PublishStatusPreparing, model.PublishStatusCancelled, model.PublishStatusFailed},
		model.PublishStatusPending:        {model.PublishStatusWaitingDevice, model.PublishStatusWaitingLogin, model.PublishStatusPreparing, model.PublishStatusCancelled, model.PublishStatusFailed},
		model.PublishStatusWaitingDevice:  {model.PublishStatusPending, model.PublishStatusWaitingLogin, model.PublishStatusPreparing, model.PublishStatusCancelled, model.PublishStatusFailed},
		model.PublishStatusWaitingLogin:   {model.PublishStatusPreparing, model.PublishStatusUploading, model.PublishStatusFilling, model.PublishStatusFailed, model.PublishStatusCancelled},
		model.PublishStatusPreparing:      {model.PublishStatusWaitingLogin, model.PublishStatusUploading, model.PublishStatusFilling, model.PublishStatusWaitingConfirm, model.PublishStatusFailed, model.PublishStatusCancelled},
		model.PublishStatusUploading:      {model.PublishStatusFilling, model.PublishStatusWaitingConfirm, model.PublishStatusSubmitted, model.PublishStatusFailed, model.PublishStatusUnknown},
		model.PublishStatusFilling:        {model.PublishStatusUploading, model.PublishStatusWaitingConfirm, model.PublishStatusSubmitted, model.PublishStatusFailed, model.PublishStatusUnknown},
		model.PublishStatusWaitingConfirm: {model.PublishStatusSubmitted, model.PublishStatusProcessing, model.PublishStatusPublished, model.PublishStatusFailed, model.PublishStatusCancelled, model.PublishStatusUnknown},
		model.PublishStatusSubmitted:      {model.PublishStatusProcessing, model.PublishStatusPublished, model.PublishStatusFailed, model.PublishStatusUnknown},
		model.PublishStatusProcessing:     {model.PublishStatusPublished, model.PublishStatusFailed, model.PublishStatusUnknown},
		model.PublishStatusUnknown:        {model.PublishStatusPublished, model.PublishStatusProcessing, model.PublishStatusFailed},
		model.PublishStatusFailed:         {model.PublishStatusPending, model.PublishStatusWaitingDevice},
	}
	for _, okNext := range allowed[from] {
		if okNext == to {
			return true
		}
	}
	return false
}

// CreateMarketingPublishTask 在用户明确确认后创建真实多平台发布主任务与独立子任务快照。
func (s *Service) CreateMarketingPublishTask(actorUserID, teamID string, req CreateMarketingPublishTaskRequest) (*PublishTaskView, error) {
	ownerKey, workspaceID, err := s.marketingScope(actorUserID, teamID)
	if err != nil {
		return nil, err
	}
	if !req.UserConfirmed {
		return nil, BadAuthRequest("必须经过用户最终确认弹窗确认后才可创建发布任务，禁止页面自动提交")
	}
	if len(req.Items) == 0 {
		return nil, BadAuthRequest("请至少选择一个发布平台与视频素材")
	}

	idemKey := strings.TrimSpace(req.IdempotencyKey)
	if idemKey == "" {
		return nil, BadAuthRequest("缺少任务幂等键（idempotencyKey）")
	}
	// 防重复提交：同一幂等键直接返回已有任务
	if existingTask, existingItems, findErr := s.repo.PublishTaskByIdempotency(actorUserID, workspaceID, idemKey); findErr == nil && existingTask != nil {
		return s.buildPublishTaskView(actorUserID, workspaceID, *existingTask, existingItems, nil)
	}

	now := time.Now().UTC()
	tz := firstNonEmptyMarketing(req.Timezone, "Asia/Shanghai")
	pubMode := strings.TrimSpace(req.PublishMode)
	if pubMode != "scheduled" {
		pubMode = "immediate"
	}

	// 检查当前是否有在线关联设备
	devices, _ := s.ListMarketingDevices(actorUserID, teamID)
	hasOnlineDevice := false
	for _, dv := range devices {
		if dv.Status == "connected" {
			hasOnlineDevice = true
			break
		}
	}

	taskID := kernel.NewID()
	items := make([]model.PublishTaskItem, 0, len(req.Items))
	logs := make([]model.PublishLog, 0, len(req.Items)+1)
	seenItemPair := make(map[string]struct{})
	var firstTitle string

	for idx, in := range req.Items {
		asset, assetErr := s.ResolveMarketingAsset(actorUserID, teamID, in.AssetID)
		if assetErr != nil {
			return nil, assetErr
		}
		if firstTitle == "" {
			firstTitle = asset.Title
		}
		cap, ok := s.MarketingPlatformByID(in.Platform)
		if !ok {
			return nil, BadAuthRequest("不支持的目标发布平台：" + in.Platform)
		}

		itemSched := in.ScheduledAt
		if itemSched == nil && pubMode == "scheduled" {
			itemSched = req.ScheduledAt
		}

		// 服务端强校验各平台字数、话题、禁外链、视频体积/时长与定时范围
		val := ValidateMarketingPlatformContent(cap, in.Title, in.Description, in.Hashtags, asset.FileSize, int(asset.Duration), itemSched, now)
		if len(val.Errors) > 0 {
			return nil, BadAuthRequest(strings.Join(val.Errors, "；"))
		}

		var acc *model.MarketingAccount
		accountID := strings.TrimSpace(in.AccountID)
		if accountID != "" {
			foundAcc, accErr := s.repo.MarketingAccountForScope(actorUserID, workspaceID, accountID)
			if accErr != nil {
				return nil, BadAuthRequest(fmt.Sprintf("%s 所选关联账号不存在或不属于当前工作空间", cap.Name))
			}
			if foundAcc.Platform != cap.ID {
				return nil, BadAuthRequest(fmt.Sprintf("账号「%s」所属平台与目标平台 %s 不匹配", foundAcc.Nickname, cap.Name))
			}
			acc = foundAcc
		}

		dedupPair := asset.ResourceID + "|" + cap.ID + "|" + accountID
		if _, dup := seenItemPair[dedupPair]; dup {
			return nil, BadAuthRequest(fmt.Sprintf("同一任务中存在重复的视频与平台账号组合（%s - %s）", asset.Title, cap.Name))
		}
		seenItemPair[dedupPair] = struct{}{}

		coverResID := extractCanonicalResourceID(firstNonEmptyMarketing(in.CoverResourceID, in.CoverURL, asset.CoverResourceID))
		if coverResID != "" {
			if _, cErr := s.repo.ResourceForUser(ownerKey, coverResID); cErr != nil {
				coverResID = ""
			}
		}
		coverURL := in.CoverURL
		if coverURL == "" && coverResID != "" {
			coverURL = assets.FileURL(coverResID)
		}
		if coverURL == "" {
			coverURL = asset.CoverURL
		}

		execMode := "browser_assisted"
		if acc != nil && acc.ConnectionType == model.MarketingConnectionOfficialOAuth && cap.OfficialAPIConfigured {
			execMode = "official_api"
		}

		deviceID := strings.TrimSpace(in.DeviceID)
		if deviceID == "" && acc != nil && acc.DeviceID != "" {
			deviceID = acc.DeviceID
		}

		initialStatus := model.PublishStatusPending
		stageDetail := "等待分发调度"
		if itemSched != nil && itemSched.After(now.Add(15*time.Minute)) && !cap.SupportsScheduledPublish {
			// 不支持平台原生定时的平台：停在 SCHEDULED，到点准备提醒，不伪装自动定时发布
			initialStatus = model.PublishStatusScheduled
			stageDetail = "该平台不支持后台托管定时，已排入日历，到点将提醒并由浏览器助手辅助准备"
		} else if execMode == "browser_assisted" && !hasOnlineDevice {
			initialStatus = model.PublishStatusWaitingDevice
			stageDetail = "等待 MeiyeAI 营销助手浏览器插件连接后自动领取"
		} else if itemSched != nil && cap.SupportsScheduledPublish {
			stageDetail = "等待浏览器助手预填内容与平台原生定时时间（需本人最终确认提交）"
		}

		snap := PublishContentSnapshot{
			AssetID:         asset.AssetID,
			AssetTitle:      asset.Title,
			VideoResourceID: asset.ResourceID,
			CoverResourceID: coverResID,
			CoverURL:        coverURL,
			Platform:        cap.ID,
			PlatformName:    cap.Name,
			Title:           strings.TrimSpace(in.Title),
			Description:     strings.TrimSpace(in.Description),
			Hashtags:        sanitizeGeneratedHashtags(in.Hashtags, cap.Limits.MaxHashtags, cap.Limits.MaxSingleTagRunes),
			PlatformOptions: in.PlatformOptions,
			ScheduledAt:     itemSched,
			Timezone:        tz,
		}
		if acc != nil {
			snap.AccountID = acc.ID
			snap.AccountNickname = acc.Nickname
			snap.AccountIDValue = acc.AccountIdentifier
		}
		snapBytes, _ := json.Marshal(snap)

		itemID := kernel.NewID()
		item := model.PublishTaskItem{
			ID:                   itemID,
			TaskID:               taskID,
			UserID:               actorUserID,
			WorkspaceID:          workspaceID,
			AssetID:              asset.AssetID,
			AssetTitle:           clampRunes(asset.Title, 220),
			SourceType:           asset.SourceType,
			SourceID:             asset.SourceID,
			VideoResourceID:      asset.ResourceID,
			CoverResourceID:      coverResID,
			Platform:             cap.ID,
			AccountID:            accountID,
			DeviceID:             deviceID,
			ExecutionMode:        execMode,
			RequiresConfirmation: cap.RequiresManualConfirm || execMode == "browser_assisted",
			ContentSnapshotJSON:  string(snapBytes),
			ContentVersion:       1,
			Status:               initialStatus,
			StageDetail:          stageDetail,
			Progress:             0,
			IdempotencyKey:       fmt.Sprintf("%s:%d:%s:%s", idemKey, idx, cap.ID, asset.ResourceID),
			ScheduledAt:          itemSched,
			CreatedAt:            now,
			UpdatedAt:            now,
		}
		items = append(items, item)
		logs = append(logs, model.PublishLog{
			ID:          kernel.NewID(),
			TaskID:      taskID,
			TaskItemID:  itemID,
			UserID:      actorUserID,
			WorkspaceID: workspaceID,
			Platform:    cap.Name,
			ActorType:   "user",
			Action:      "create",
			ToStatus:    initialStatus,
			Message:     fmt.Sprintf("已创建 %s 发布子任务（执行方式：%s，%s）", cap.Name, execMode, stageDetail),
			CreatedAt:   now,
		})
	}

	aggStatus, _ := AggregatePublishTaskStatus(items)
	taskTitle := strings.TrimSpace(req.Title)
	if taskTitle == "" {
		if len(req.Items) > 1 {
			taskTitle = fmt.Sprintf("%s 等 %d 项多平台分发", firstNonEmptyMarketing(firstTitle, "视频作品"), len(req.Items))
		} else {
			taskTitle = firstNonEmptyMarketing(firstTitle, "多平台视频发布")
		}
	}

	task := &model.PublishTask{
		ID:             taskID,
		CampaignID:     strings.TrimSpace(req.CampaignID),
		UserID:         actorUserID,
		WorkspaceID:    workspaceID,
		Title:          clampRunes(taskTitle, 220),
		Status:         aggStatus,
		PublishMode:    pubMode,
		IdempotencyKey: idemKey,
		ScheduledAt:    req.ScheduledAt,
		Timezone:       tz,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	if err := s.repo.CreatePublishTaskWithItems(task, items, logs); err != nil {
		// 并发幂等兜底
		if existingTask, existingItems, findErr := s.repo.PublishTaskByIdempotency(actorUserID, workspaceID, idemKey); findErr == nil && existingTask != nil {
			return s.buildPublishTaskView(actorUserID, workspaceID, *existingTask, existingItems, nil)
		}
		return nil, err
	}
	return s.buildPublishTaskView(actorUserID, workspaceID, *task, items, logs)
}

func (s *Service) ListMarketingPublishTasks(actorUserID, teamID string, filter PublishTaskQueryInput) ([]PublishTaskView, error) {
	_, workspaceID, err := s.marketingScope(actorUserID, teamID)
	if err != nil {
		return nil, err
	}
	repoFilter := toRepoPublishTaskFilter(filter)
	tasks, itemsMap, err := s.repo.ListPublishTasks(actorUserID, workspaceID, repoFilter)
	if err != nil {
		return nil, err
	}
	out := make([]PublishTaskView, 0, len(tasks))
	for _, t := range tasks {
		view, vErr := s.buildPublishTaskView(actorUserID, workspaceID, t, itemsMap[t.ID], nil)
		if vErr == nil && view != nil {
			out = append(out, *view)
		}
	}
	return out, nil
}

type PublishTaskQueryInput struct {
	Status    string
	Platform  string
	AccountID string
	Keyword   string
	StartDate string
	EndDate   string
	Limit     int
}

func toRepoPublishTaskFilter(in PublishTaskQueryInput) (out repositoryFilterAlias) {
	out.Status = strings.ToUpper(strings.TrimSpace(in.Status))
	out.Platform = normalizeMarketingPlatformID(in.Platform)
	out.AccountID = strings.TrimSpace(in.AccountID)
	out.Keyword = strings.TrimSpace(in.Keyword)
	out.Limit = in.Limit
	if t, err := time.Parse(time.RFC3339, strings.TrimSpace(in.StartDate)); err == nil {
		out.StartTime = &t
	} else if t, err := time.Parse("2006-01-02", strings.TrimSpace(in.StartDate)); err == nil {
		out.StartTime = &t
	}
	if t, err := time.Parse(time.RFC3339, strings.TrimSpace(in.EndDate)); err == nil {
		out.EndTime = &t
	} else if t, err := time.Parse("2006-01-02", strings.TrimSpace(in.EndDate)); err == nil {
		end := t.Add(24*time.Hour - time.Second)
		out.EndTime = &end
	}
	return out
}

func (s *Service) GetMarketingPublishTaskDetail(actorUserID, teamID, taskID string) (*PublishTaskView, error) {
	_, workspaceID, err := s.marketingScope(actorUserID, teamID)
	if err != nil {
		return nil, err
	}
	task, items, logs, err := s.repo.PublishTaskDetail(actorUserID, workspaceID, strings.TrimSpace(taskID))
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, NotFound("发布任务不存在或不属于当前工作空间")
	}
	if err != nil {
		return nil, err
	}
	return s.buildPublishTaskView(actorUserID, workspaceID, *task, items, logs)
}

// CancelMarketingPublishTask 仅取消尚未提交平台的子任务，已成功或已提交的子任务绝不受影响。
func (s *Service) CancelMarketingPublishTask(actorUserID, teamID, taskID string) (*PublishTaskView, error) {
	_, workspaceID, err := s.marketingScope(actorUserID, teamID)
	if err != nil {
		return nil, err
	}
	cancellable := []string{
		model.PublishStatusDraft,
		model.PublishStatusPending,
		model.PublishStatusScheduled,
		model.PublishStatusWaitingDevice,
		model.PublishStatusWaitingLogin,
		model.PublishStatusPreparing,
		model.PublishStatusWaitingConfirm,
	}
	now := time.Now().UTC()
	task, items, count, err := s.repo.CancelPublishTaskItemsInTx(actorUserID, workspaceID, strings.TrimSpace(taskID), kernel.NewID()[:12], now, cancellable, AggregatePublishTaskStatus)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, NotFound("发布任务不存在或无权操作")
	}
	if err != nil {
		return nil, err
	}
	if count == 0 {
		return nil, BadAuthRequest("当前任务中没有可取消的未提交子任务（已提交或已发布的平台不可撤回）")
	}
	_, _, logs, _ := s.repo.PublishTaskDetail(actorUserID, workspaceID, task.ID)
	return s.buildPublishTaskView(actorUserID, workspaceID, *task, items, logs)
}

type RetryMarketingTaskItemRequest struct {
	ConfirmedNotPublishedOnPlatform bool `json:"confirmedNotPublishedOnPlatform"`
}

// RetryMarketingPublishTaskItem 仅重试单个失败或经人工核实未发出的子任务，绝不重复提交同一主任务下已成功的其他平台！
func (s *Service) RetryMarketingPublishTaskItem(actorUserID, teamID, itemID string, req RetryMarketingTaskItemRequest) (*PublishTaskItemView, error) {
	_, workspaceID, err := s.marketingScope(actorUserID, teamID)
	if err != nil {
		return nil, err
	}
	item, err := s.repo.PublishTaskItemForScope(actorUserID, workspaceID, strings.TrimSpace(itemID))
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, NotFound("发布子任务不存在或不属于当前工作空间")
	}
	if err != nil {
		return nil, err
	}
	if item.Status == model.PublishStatusPublished {
		return nil, BadAuthRequest("该平台子任务已确认发布成功，禁止重复发布")
	}
	if item.Status == model.PublishStatusSubmitted || item.Status == model.PublishStatusProcessing {
		return nil, BadAuthRequest("该平台子任务已提交创作者后台处理中，禁止直接重新上传以免重复发帖")
	}
	if item.Status == model.PublishStatusUnknown && !req.ConfirmedNotPublishedOnPlatform {
		return nil, BadAuthRequest("该子任务处于「结果待核实（UNKNOWN）」状态：请先打开对应平台创作者后台确认未产生作品或草稿，勾选确认后再执行重试")
	}
	if item.Status != model.PublishStatusFailed && item.Status != model.PublishStatusCancelled && item.Status != model.PublishStatusWaitingLogin && item.Status != model.PublishStatusUnknown {
		return nil, BadAuthRequest("当前子任务状态为 " + item.Status + "，暂不允许重试")
	}

	devices, _ := s.ListMarketingDevices(actorUserID, teamID)
	nextStatus := model.PublishStatusWaitingDevice
	for _, dv := range devices {
		if dv.Status == "connected" {
			nextStatus = model.PublishStatusPending
			break
		}
	}

	now := time.Now().UTC()
	updated, err := s.repo.MutatePublishTaskItemInTx(item.ID, func(_ *gorm.DB, cur *model.PublishTaskItem) (*model.PublishLog, map[string]any, error) {
		if cur.Status == model.PublishStatusPublished {
			return nil, nil, BadAuthRequest("该平台已发布，禁止重复提交")
		}
		logRow := &model.PublishLog{
			ID:          kernel.NewID(),
			TaskID:      cur.TaskID,
			TaskItemID:  cur.ID,
			UserID:      actorUserID,
			WorkspaceID: workspaceID,
			Platform:    cur.Platform,
			ActorType:   "user",
			Action:      "retry",
			FromStatus:  cur.Status,
			ToStatus:    nextStatus,
			Message:     "用户核实后发起单平台子任务重试（不影响其他平台）",
			CreatedAt:   now,
		}
		return logRow, map[string]any{
			"status":            nextStatus,
			"stage_detail":      "已重新排队，等待浏览器助手领取",
			"progress":          0,
			"error_code":        "",
			"error_message":     "",
			"claim_owner":       "",
			"claim_lease_until": nil,
			"finished_at":       nil,
		}, nil
	}, now, AggregatePublishTaskStatus)
	if err != nil {
		return nil, err
	}

	accounts, _ := s.repo.ListMarketingAccounts(actorUserID, workspaceID)
	accMap := make(map[string]model.MarketingAccount, len(accounts))
	for _, a := range accounts {
		accMap[a.ID] = a
	}
	v := s.toPublishTaskItemView(*updated, accMap)
	return &v, nil
}

type VerifyTaskItemManualRequest struct {
	Outcome        string `json:"outcome"` // published | failed | cancelled
	PublishedURL   string `json:"publishedUrl,omitempty"`
	ExternalPostID string `json:"externalPostId,omitempty"`
	Note           string `json:"note,omitempty"`
}

// VerifyMarketingTaskItemManual 允许用户在完成人工点击发布或核实 UNKNOWN 状态后登记真实结果与作品链接。
func (s *Service) VerifyMarketingTaskItemManual(actorUserID, teamID, itemID string, req VerifyTaskItemManualRequest) (*PublishTaskItemView, error) {
	_, workspaceID, err := s.marketingScope(actorUserID, teamID)
	if err != nil {
		return nil, err
	}
	item, err := s.repo.PublishTaskItemForScope(actorUserID, workspaceID, strings.TrimSpace(itemID))
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, NotFound("发布子任务不存在")
	}
	if err != nil {
		return nil, err
	}

	outcome := strings.ToLower(strings.TrimSpace(req.Outcome))
	var nextStatus, detail string
	now := time.Now().UTC()

	switch outcome {
	case "published":
		nextStatus = model.PublishStatusPublished
		detail = firstNonEmptyMarketing(req.Note, "用户已在平台创作者后台确认作品发布完成")
	case "submitted":
		nextStatus = model.PublishStatusSubmitted
		detail = firstNonEmptyMarketing(req.Note, "用户已在平台点击提交，等待平台转码/审核或定时生效")
	case "failed":
		nextStatus = model.PublishStatusFailed
		detail = firstNonEmptyMarketing(req.Note, "用户核实该平台未发布成功，标记为失败以便重试")
	default:
		return nil, BadAuthRequest("无效的核实结果状态")
	}

	updated, err := s.repo.MutatePublishTaskItemInTx(item.ID, func(_ *gorm.DB, cur *model.PublishTaskItem) (*model.PublishLog, map[string]any, error) {
		updates := map[string]any{
			"status":            nextStatus,
			"stage_detail":      detail,
			"claim_lease_until": nil,
		}
		if nextStatus == model.PublishStatusPublished {
			updates["progress"] = 100
			updates["finished_at"] = now
		} else if nextStatus == model.PublishStatusSubmitted {
			updates["progress"] = 95
			updates["submitted_at"] = now
		} else if nextStatus == model.PublishStatusFailed {
			updates["error_code"] = "USER_VERIFIED_FAILED"
			updates["error_message"] = detail
			updates["finished_at"] = now
		}
		if strings.TrimSpace(req.PublishedURL) != "" {
			updates["published_url"] = strings.TrimSpace(req.PublishedURL)
		}
		if strings.TrimSpace(req.ExternalPostID) != "" {
			updates["external_post_id"] = strings.TrimSpace(req.ExternalPostID)
		}
		logRow := &model.PublishLog{
			ID:          kernel.NewID(),
			TaskID:      cur.TaskID,
			TaskItemID:  cur.ID,
			UserID:      actorUserID,
			WorkspaceID: workspaceID,
			Platform:    cur.Platform,
			ActorType:   "user",
			Action:      "manual_verify",
			FromStatus:  cur.Status,
			ToStatus:    nextStatus,
			Message:     detail,
			CreatedAt:   now,
		}
		return logRow, updates, nil
	}, now, AggregatePublishTaskStatus)
	if err != nil {
		return nil, err
	}
	accounts, _ := s.repo.ListMarketingAccounts(actorUserID, workspaceID)
	accMap := make(map[string]model.MarketingAccount, len(accounts))
	for _, a := range accounts {
		accMap[a.ID] = a
	}
	v := s.toPublishTaskItemView(*updated, accMap)
	return &v, nil
}

// ---------- 10.3 浏览器插件任务认领与幂等状态回传 ----------

type DeviceClaimedTaskPayload struct {
	TaskID               string                 `json:"taskId"`
	TaskItemID           string                 `json:"taskItemId"`
	UserID               string                 `json:"userId"`
	WorkspaceID          string                 `json:"workspaceId"`
	DeviceID             string                 `json:"deviceId"`
	Platform             string                 `json:"platform"`
	PlatformName         string                 `json:"platformName"`
	AccountID            string                 `json:"accountId,omitempty"`
	ExpectedAccountNick  string                 `json:"expectedAccountNickname,omitempty"`
	ExpectedAccountID    string                 `json:"expectedAccountIdentifier,omitempty"`
	AssetID              string                 `json:"assetId"`
	AssetTitle           string                 `json:"assetTitle"`
	VideoReference       DeviceMediaReference   `json:"videoReference"`
	CoverReference       *DeviceMediaReference  `json:"coverReference,omitempty"`
	Title                string                 `json:"title"`
	Description          string                 `json:"description"`
	Hashtags             []string               `json:"hashtags"`
	PlatformOptions      map[string]any         `json:"platformOptions,omitempty"`
	PublishMode          string                 `json:"publishMode"`
	RequiresConfirmation bool                   `json:"requiresConfirmation"`
	CreatorUploadURL     string                 `json:"creatorUploadUrl"`
	CreatorManageURL     string                 `json:"creatorManageUrl"`
	Status               string                 `json:"status"`
	ScheduledAt          *time.Time             `json:"scheduledAt,omitempty"`
	CreatedAt            time.Time              `json:"createdAt"`
}

type DeviceMediaReference struct {
	ResourceID string `json:"resourceId"`
	SignedURL  string `json:"signedUrl"`
	MimeType   string `json:"mimeType"`
	FileSize   int64  `json:"fileSize"`
	FileName   string `json:"fileName"`
	ExpiresAt  int64  `json:"expiresAtUnix"`
}

func workspaceOwnerKeyFromWorkspaceID(userID, workspaceID string) string {
	if teamID, ok := strings.CutPrefix(workspaceID, "team:"); ok && teamID != "" {
		return model.TeamContentKey(teamID)
	}
	return userID
}

// ClaimMarketingDeviceTasks 供已配对浏览器扩展拉取并锁定待执行子任务（支持 MV3 Service Worker 休眠唤醒恢复）。
func (s *Service) ClaimMarketingDeviceTasks(device *model.MarketingDevice, limit int, publicBaseURL string) ([]DeviceClaimedTaskPayload, error) {
	now := time.Now().UTC()
	claimed, err := s.repo.ClaimPublishTaskItemsForDevice(device, limit, marketingClaimLeaseTTL, now, AggregatePublishTaskStatus)
	if err != nil {
		return nil, err
	}
	if len(claimed) == 0 {
		return []DeviceClaimedTaskPayload{}, nil
	}

	ownerKey := workspaceOwnerKeyFromWorkspaceID(device.UserID, device.WorkspaceID)
	resIDs := make([]string, 0, len(claimed)*2)
	for _, it := range claimed {
		if it.VideoResourceID != "" {
			resIDs = append(resIDs, it.VideoResourceID)
		}
		if it.CoverResourceID != "" {
			resIDs = append(resIDs, it.CoverResourceID)
		}
	}
	resMap, _ := s.repo.ResourcesByIDsForOwner(ownerKey, resIDs)

	base := strings.TrimRight(strings.TrimSpace(publicBaseURL), "/")
	out := make([]DeviceClaimedTaskPayload, 0, len(claimed))

	for _, it := range claimed {
		var snap PublishContentSnapshot
		_ = json.Unmarshal([]byte(it.ContentSnapshotJSON), &snap)
		cap, _ := s.MarketingPlatformByID(it.Platform)

		videoTicket, err := s.MintMarketingMediaTicket(device.ID, it.ID, ownerKey, it.VideoResourceID, now)
		if err != nil {
			continue
		}
		vRes := resMap[it.VideoResourceID]
		videoRef := DeviceMediaReference{
			ResourceID: it.VideoResourceID,
			SignedURL:  base + "/api/marketing/device/media/" + videoTicket,
			MimeType:   firstNonEmptyMarketing(vRes.MimeType, "video/mp4"),
			FileSize:   vRes.Size,
			FileName:   sanitizeDownloadFileName(firstNonEmptyMarketing(snap.AssetTitle, it.AssetTitle, "video"), vRes.MimeType, ".mp4"),
			ExpiresAt:  now.Add(marketingMediaTicketTTL).Unix(),
		}

		var coverRef *DeviceMediaReference
		if it.CoverResourceID != "" {
			if coverTicket, cErr := s.MintMarketingMediaTicket(device.ID, it.ID, ownerKey, it.CoverResourceID, now); cErr == nil && coverTicket != "" {
				cRes := resMap[it.CoverResourceID]
				coverRef = &DeviceMediaReference{
					ResourceID: it.CoverResourceID,
					SignedURL:  base + "/api/marketing/device/media/" + coverTicket,
					MimeType:   firstNonEmptyMarketing(cRes.MimeType, "image/jpeg"),
					FileSize:   cRes.Size,
					FileName:   sanitizeDownloadFileName("cover-"+it.Platform, cRes.MimeType, ".jpg"),
					ExpiresAt:  now.Add(marketingMediaTicketTTL).Unix(),
				}
			}
		}

		pubMode := "immediate"
		if it.ScheduledAt != nil {
			pubMode = "scheduled"
		}
		out = append(out, DeviceClaimedTaskPayload{
			TaskID:               it.TaskID,
			TaskItemID:           it.ID,
			UserID:               it.UserID,
			WorkspaceID:          it.WorkspaceID,
			DeviceID:             device.ID,
			Platform:             it.Platform,
			PlatformName:         firstNonEmptyMarketing(cap.Name, snap.PlatformName, it.Platform),
			AccountID:            it.AccountID,
			ExpectedAccountNick:  snap.AccountNickname,
			ExpectedAccountID:    snap.AccountIDValue,
			AssetID:              it.AssetID,
			AssetTitle:           firstNonEmptyMarketing(snap.AssetTitle, it.AssetTitle),
			VideoReference:       videoRef,
			CoverReference:       coverRef,
			Title:                snap.Title,
			Description:          snap.Description,
			Hashtags:             snap.Hashtags,
			PlatformOptions:      snap.PlatformOptions,
			PublishMode:          pubMode,
			RequiresConfirmation: it.RequiresConfirmation,
			CreatorUploadURL:     cap.CreatorUploadURL,
			CreatorManageURL:     cap.CreatorManageURL,
			Status:               it.Status,
			ScheduledAt:          it.ScheduledAt,
			CreatedAt:            it.CreatedAt,
		})
	}
	return out, nil
}

type DeviceTaskStatusCallbackRequest struct {
	Status         string `json:"status"`
	Progress       int    `json:"progress"`
	StageDetail    string `json:"stageDetail,omitempty"`
	ExternalPostID string `json:"externalPostId,omitempty"`
	PublishedURL   string `json:"publishedUrl,omitempty"`
	ErrorCode      string `json:"errorCode,omitempty"`
	ErrorMessage   string `json:"errorMessage,omitempty"`
	CallbackSeq    int64  `json:"callbackSeq,omitempty"`
}

// ReportMarketingDeviceTaskStatus 接收浏览器插件回传的真实执行状态（幂等保护 + 严禁未获真实结果前伪造 PUBLISHED）。
func (s *Service) ReportMarketingDeviceTaskStatus(device *model.MarketingDevice, itemID string, req DeviceTaskStatusCallbackRequest) (*PublishTaskItemView, error) {
	targetStatus := strings.ToUpper(strings.TrimSpace(req.Status))
	if targetStatus == "" {
		return nil, BadAuthRequest("缺少任务状态（status）")
	}

	now := time.Now().UTC()
	updated, err := s.repo.MutatePublishTaskItemInTx(strings.TrimSpace(itemID), func(_ *gorm.DB, cur *model.PublishTaskItem) (*model.PublishLog, map[string]any, error) {
		if cur.UserID != device.UserID || cur.WorkspaceID != device.WorkspaceID {
			return nil, nil, Forbidden("禁止跨用户或跨工作空间回传任务状态")
		}
		if cur.ClaimOwner != "" && cur.ClaimOwner != device.ID && cur.ClaimLeaseUntil != nil && cur.ClaimLeaseUntil.After(now) {
			return nil, nil, Forbidden("该子任务当前由另一台关联设备持有执行租约")
		}
		// 幂等序列号去重：网络抖动重传旧回调时直接幂等成功返回，不回退状态
		if req.CallbackSeq > 0 && req.CallbackSeq <= cur.LastCallbackSeq {
			return nil, nil, nil
		}
		if cur.Status == model.PublishStatusCancelled || cur.Status == model.PublishStatusPublished {
			return nil, nil, nil
		}
		if !isValidTaskItemTransition(cur.Status, targetStatus) {
			return nil, nil, BadAuthRequest(fmt.Sprintf("不允许从状态 %s 转换到 %s", cur.Status, targetStatus))
		}

		// 安全门禁：只有拿到作品链接/外部作品ID，或者微信视频号明确检测到已发表记录时，才允许标记 PUBLISHED！
		actualNext := targetStatus
		detail := strings.TrimSpace(req.StageDetail)
		if actualNext == model.PublishStatusPublished && strings.TrimSpace(req.PublishedURL) == "" && strings.TrimSpace(req.ExternalPostID) == "" && cur.Platform != "wechat_channels" {
			actualNext = model.PublishStatusUnknown
			if detail == "" {
				detail = "插件检测到提交流程结束，但尚未读取到可靠作品链接，标记为「结果待核实」以免误判或重复发布"
			}
		}

		progress := req.Progress
		if progress < 0 {
			progress = 0
		}
		if progress > 100 {
			progress = 100
		}
		if actualNext == model.PublishStatusWaitingConfirm && progress > 90 {
			progress = 90 // 填写完成不等于发布完成，进度最高显示 90%
		}

		lease := now.Add(marketingClaimLeaseTTL)
		updates := map[string]any{
			"status":            actualNext,
			"progress":          progress,
			"stage_detail":      clampRunes(detail, 480),
			"claim_owner":       device.ID,
			"claim_lease_until": &lease,
		}
		if req.CallbackSeq > 0 {
			updates["last_callback_seq"] = req.CallbackSeq
		}
		if strings.TrimSpace(req.ExternalPostID) != "" {
			updates["external_post_id"] = strings.TrimSpace(req.ExternalPostID)
		}
		if strings.TrimSpace(req.PublishedURL) != "" {
			updates["published_url"] = strings.TrimSpace(req.PublishedURL)
		}
		if actualNext == model.PublishStatusFailed {
			updates["error_code"] = firstNonEmptyMarketing(req.ErrorCode, "EXECUTION_FAILED")
			updates["error_message"] = firstNonEmptyMarketing(req.ErrorMessage, detail, "浏览器辅助执行失败")
			updates["claim_lease_until"] = nil
			updates["finished_at"] = now
		} else if actualNext == model.PublishStatusWaitingLogin {
			updates["error_code"] = firstNonEmptyMarketing(req.ErrorCode, "NOT_LOGGED_IN")
			updates["error_message"] = firstNonEmptyMarketing(req.ErrorMessage, detail, "目标平台创作者后台未登录或登录已过期，请扫码登录后继续")
		} else if actualNext == model.PublishStatusPublished {
			updates["progress"] = 100
			updates["error_code"] = ""
			updates["error_message"] = ""
			updates["claim_lease_until"] = nil
			updates["finished_at"] = now
		} else if actualNext == model.PublishStatusSubmitted {
			updates["submitted_at"] = now
		}

		var logRow *model.PublishLog
		if actualNext != cur.Status || req.ErrorMessage != "" || req.PublishedURL != "" {
			msg := firstNonEmptyMarketing(req.ErrorMessage, detail, "状态更新为 "+actualNext)
			if req.PublishedURL != "" {
				msg += "（作品链接：" + req.PublishedURL + "）"
			}
			logRow = &model.PublishLog{
				ID:          kernel.NewID(),
				TaskID:      cur.TaskID,
				TaskItemID:  cur.ID,
				UserID:      cur.UserID,
				WorkspaceID: cur.WorkspaceID,
				Platform:    cur.Platform,
				ActorType:   "device",
				Action:      "status_report",
				FromStatus:  cur.Status,
				ToStatus:    actualNext,
				Message:     clampRunes(msg, 950),
				CreatedAt:   now,
			}
		}
		return logRow, updates, nil
	}, now, AggregatePublishTaskStatus)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, NotFound("发布子任务不存在")
	}
	if err != nil {
		return nil, err
	}

	accounts, _ := s.repo.ListMarketingAccounts(device.UserID, device.WorkspaceID)
	accMap := make(map[string]model.MarketingAccount, len(accounts))
	for _, a := range accounts {
		accMap[a.ID] = a
	}
	v := s.toPublishTaskItemView(*updated, accMap)
	return &v, nil
}

func sanitizeDownloadFileName(base, mimeType, defaultExt string) string {
	clean := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`\/:*?"<>|`, r) || r < 32 {
			return '-'
		}
		return r
	}, strings.TrimSpace(base))
	if clean == "" {
		clean = "meiye-media"
	}
	ext := defaultExt
	switch {
	case strings.Contains(mimeType, "png"):
		ext = ".png"
	case strings.Contains(mimeType, "jpeg"), strings.Contains(mimeType, "jpg"):
		ext = ".jpg"
	case strings.Contains(mimeType, "webp"):
		ext = ".webp"
	case strings.Contains(mimeType, "quicktime"):
		ext = ".mov"
	case strings.Contains(mimeType, "mp4"):
		ext = ".mp4"
	}
	if !strings.HasSuffix(strings.ToLower(clean), ext) {
		clean += ext
	}
	return clean
}

func (s *Service) buildPublishTaskView(userID, workspaceID string, task model.PublishTask, items []model.PublishTaskItem, logs []model.PublishLog) (*PublishTaskView, error) {
	accounts, _ := s.repo.ListMarketingAccounts(userID, workspaceID)
	accMap := make(map[string]model.MarketingAccount, len(accounts))
	for _, a := range accounts {
		accMap[a.ID] = a
	}

	itemViews := make([]PublishTaskItemView, 0, len(items))
	var pubCnt, waitCnt, failCnt, runCnt int
	var firstCover string
	titles := []string{}

	for _, it := range items {
		iv := s.toPublishTaskItemView(it, accMap)
		if firstCover == "" && iv.CoverURL != "" {
			firstCover = iv.CoverURL
		}
		if it.AssetTitle != "" {
			titles = appendUniqueStrings(titles, it.AssetTitle)
		}
		switch it.Status {
		case model.PublishStatusPublished:
			pubCnt++
		case model.PublishStatusWaitingConfirm, model.PublishStatusUnknown:
			waitCnt++
		case model.PublishStatusFailed:
			failCnt++
		case model.PublishStatusPreparing, model.PublishStatusUploading, model.PublishStatusFilling, model.PublishStatusSubmitted, model.PublishStatusProcessing, model.PublishStatusWaitingLogin:
			runCnt++
		}
		itemViews = append(itemViews, iv)
	}

	return &PublishTaskView{
		PublishTask:         task,
		CoverURL:            firstCover,
		AssetTitles:         titles,
		TotalItems:          len(items),
		PublishedCount:      pubCnt,
		WaitingConfirmCount: waitCnt,
		FailedCount:         failCnt,
		InProgressCount:     runCnt,
		AggregateLabel:      publishAggregateLabel(task.Status),
		EstimatedCreditCost: 0, // 发布分发流程本身不附加额外积分扣费
		Items:               itemViews,
		Logs:                logs,
	}, nil
}

func (s *Service) toPublishTaskItemView(it model.PublishTaskItem, accMap map[string]model.MarketingAccount) PublishTaskItemView {
	var snap PublishContentSnapshot
	_ = json.Unmarshal([]byte(it.ContentSnapshotJSON), &snap)
	cap, _ := s.MarketingPlatformByID(it.Platform)
	acc := accMap[it.AccountID]

	coverURL := snap.CoverURL
	if coverURL == "" && it.CoverResourceID != "" {
		coverURL = assets.FileURL(it.CoverResourceID)
	}
	if coverURL == "" && it.VideoResourceID != "" {
		coverURL = assets.FileURL(it.VideoResourceID) + "?variant=thumbnail"
	}

	return PublishTaskItemView{
		PublishTaskItem:  it,
		PlatformName:     firstNonEmptyMarketing(cap.Name, snap.PlatformName, it.Platform),
		AccountNickname:  firstNonEmptyMarketing(acc.Nickname, snap.AccountNickname),
		AccountAvatar:    acc.Avatar,
		VideoURL:         assets.FileURL(it.VideoResourceID),
		CoverURL:         coverURL,
		CreatorUploadURL: cap.CreatorUploadURL,
		CreatorManageURL: cap.CreatorManageURL,
		Snapshot:         snap,
	}
}
