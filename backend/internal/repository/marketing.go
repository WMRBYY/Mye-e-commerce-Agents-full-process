package repository

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"yingce/backend/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrMarketingPairingInvalid = errors.New("配对码无效、已过期或已被使用")
var ErrMarketingTaskStateConflict = errors.New("发布任务状态已变更，请刷新后重试")

// ---------- 视频资产跨源只读聚合查询（不复制底层文件，严格按 ownerKey 隔离） ----------

func (r *Repository) ReadyVideoResourcesForOwner(ownerKey string, limit int) ([]model.Resource, error) {
	if limit <= 0 || limit > 300 {
		limit = 120
	}
	var rows []model.Resource
	err := r.db.Where("user_id = ? AND status = ? AND (kind = ? OR mime_type LIKE ?)",
		ownerKey, model.ResourceStatusReady, "video", "video/%").
		Order("created_at DESC").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}

func (r *Repository) ResourcesByIDsForOwner(ownerKey string, ids []string) (map[string]model.Resource, error) {
	out := make(map[string]model.Resource, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []model.Resource
	if err := r.db.Where("user_id = ? AND id IN ?", ownerKey, ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.ID] = row
	}
	return out, nil
}

func (r *Repository) VideoReplicationOutputsForOwner(ownerKey string, limit int) ([]model.VideoReplicationOutput, map[string]model.VideoReplicationProject, map[string][]model.VideoReplicationAsset, error) {
	if limit <= 0 || limit > 200 {
		limit = 80
	}
	var outputs []model.VideoReplicationOutput
	err := r.db.Where("user_id = ? AND resource_id <> '' AND status IN ?", ownerKey, []string{"succeeded", "completed"}).
		Order("created_at DESC").
		Limit(limit).
		Find(&outputs).Error
	if err != nil {
		return nil, nil, nil, err
	}
	projIDs := make([]string, 0, len(outputs))
	seen := make(map[string]struct{}, len(outputs))
	for _, o := range outputs {
		if o.ProjectID != "" {
			if _, ok := seen[o.ProjectID]; !ok {
				seen[o.ProjectID] = struct{}{}
				projIDs = append(projIDs, o.ProjectID)
			}
		}
	}
	projects := make(map[string]model.VideoReplicationProject, len(projIDs))
	assetsByProj := make(map[string][]model.VideoReplicationAsset, len(projIDs))
	if len(projIDs) > 0 {
		var projRows []model.VideoReplicationProject
		if err := r.db.Where("user_id = ? AND id IN ?", ownerKey, projIDs).Find(&projRows).Error; err != nil {
			return nil, nil, nil, err
		}
		for _, p := range projRows {
			projects[p.ID] = p
		}
		var assetRows []model.VideoReplicationAsset
		if err := r.db.Where("user_id = ? AND project_id IN ?", ownerKey, projIDs).Order("sort_order ASC").Find(&assetRows).Error; err != nil {
			return nil, nil, nil, err
		}
		for _, a := range assetRows {
			assetsByProj[a.ProjectID] = append(assetsByProj[a.ProjectID], a)
		}
	}
	return outputs, projects, assetsByProj, nil
}

func (r *Repository) ShopClipOutputsForOwner(ownerKey string, limit int) ([]model.ShopClipProject, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	var rows []model.ShopClipProject
	err := r.db.Where("user_id = ? AND output_resource_id <> ''", ownerKey).
		Order("updated_at DESC").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}

type DramaEpisodeAssetRow struct {
	EpisodeID       string
	EpisodeNumber   int
	EpisodeTitle    string
	Synopsis        string
	Hook            string
	DurationMs      int64
	FinalResourceID string
	ProjectID       string
	ProjectName     string
	CoverResourceID string
	UpdatedAt       time.Time
}

func (r *Repository) DramaFinalEpisodesForOwner(ownerKey string, limit int) ([]DramaEpisodeAssetRow, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	var rows []DramaEpisodeAssetRow
	err := r.db.Table("drama_episodes AS e").
		Select("e.id AS episode_id, e.number AS episode_number, e.title AS episode_title, e.synopsis, e.hook, e.duration_ms, e.final_resource_id, p.id AS project_id, p.name AS project_name, p.cover_resource_id, e.updated_at").
		Joins("JOIN projects AS p ON p.id = e.project_id").
		Where("p.user_id = ? AND e.final_resource_id <> ''", ownerKey).
		Order("e.updated_at DESC").
		Limit(limit).
		Scan(&rows).Error
	return rows, err
}

func (r *Repository) CanvasProjectsForOwner(ownerKey string, limit int) ([]model.CanvasProject, error) {
	if limit <= 0 || limit > 80 {
		limit = 40
	}
	var rows []model.CanvasProject
	err := r.db.Where("user_id = ?", ownerKey).
		Order("updated_at DESC").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}

func (r *Repository) SucceededVideoTasksForOwner(ownerKey string, limit int) ([]model.Task, error) {
	if limit <= 0 || limit > 120 {
		limit = 80
	}
	var rows []model.Task
	err := r.db.Where("user_id = ? AND status = ? AND (type LIKE ? OR workbench_kind = ?)",
		ownerKey, model.TaskStatusSucceeded, "%video%", "video").
		Order("created_at DESC").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}

func (r *Repository) VideoAssetsLibraryForOwner(ownerKey string, limit int) ([]model.Asset, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	var rows []model.Asset
	err := r.db.Where("user_id = ? AND kind = ? AND status <> ?", ownerKey, "video", model.AssetVersionStatusArchived).
		Order("updated_at DESC").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}

// ---------- 设备配对与设备管理 ----------

func (r *Repository) CreateMarketingDevicePairing(row *model.MarketingDevicePairing) error {
	return r.db.Create(row).Error
}

func (r *Repository) ConsumeMarketingDevicePairingAndCreateDevice(codeHash string, now time.Time, device *model.MarketingDevice) (*model.MarketingDevicePairing, error) {
	var pairing model.MarketingDevicePairing
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("pairing_code_hash = ?", codeHash).
			Take(&pairing).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrMarketingPairingInvalid
			}
			return err
		}
		if pairing.ConsumedAt != nil || !pairing.ExpiresAt.After(now) {
			return ErrMarketingPairingInvalid
		}
		device.UserID = pairing.UserID
		device.WorkspaceID = pairing.WorkspaceID
		if err := tx.Create(device).Error; err != nil {
			return err
		}
		res := tx.Model(&model.MarketingDevicePairing{}).
			Where("id = ? AND consumed_at IS NULL", pairing.ID).
			Updates(map[string]any{
				"consumed_at": now,
				"device_id":   device.ID,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return ErrMarketingPairingInvalid
		}
		pairing.ConsumedAt = &now
		pairing.DeviceID = device.ID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &pairing, nil
}

func (r *Repository) MarketingDeviceByTokenHash(tokenHash string) (*model.MarketingDevice, error) {
	var row model.MarketingDevice
	if err := r.db.Where("token_hash = ? AND revoked_at IS NULL AND status <> ?", tokenHash, model.MarketingDeviceRevoked).Take(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

func (r *Repository) MarketingDeviceCheckActive(deviceID string, out *model.MarketingDevice) error {
	return r.db.Where("id = ? AND revoked_at IS NULL AND status <> ?", deviceID, model.MarketingDeviceRevoked).Take(out).Error
}

func (r *Repository) MarketingUserDisplayLabel(userID string) string {
	var row model.User
	if err := r.db.Where("id = ?", userID).Take(&row).Error; err == nil {
		for _, v := range []string{row.DisplayName, row.Username, row.Email, row.Phone} {
			if strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
	}
	return userID
}

func (r *Repository) MarketingDeviceForScope(userID, workspaceID, deviceID string) (*model.MarketingDevice, error) {
	var row model.MarketingDevice
	if err := r.db.Where("id = ? AND user_id = ? AND workspace_id = ?", deviceID, userID, workspaceID).Take(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

func (r *Repository) ListMarketingDevices(userID, workspaceID string) ([]model.MarketingDevice, error) {
	var rows []model.MarketingDevice
	err := r.db.Where("user_id = ? AND workspace_id = ?", userID, workspaceID).
		Order("created_at DESC").
		Find(&rows).Error
	return rows, err
}

func (r *Repository) TouchMarketingDevice(deviceID, extVersion string, now time.Time) error {
	updates := map[string]any{
		"last_seen_at": now,
		"updated_at":   now,
		"status":       model.MarketingDeviceActive,
	}
	if strings.TrimSpace(extVersion) != "" {
		updates["extension_version"] = strings.TrimSpace(extVersion)
	}
	return r.db.Model(&model.MarketingDevice{}).
		Where("id = ? AND revoked_at IS NULL", deviceID).
		Updates(updates).Error
}

func (r *Repository) RevokeMarketingDevice(userID, workspaceID, deviceID string, now time.Time) (bool, error) {
	var revoked bool
	err := r.db.Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&model.MarketingDevice{}).
			Where("id = ? AND user_id = ? AND workspace_id = ? AND revoked_at IS NULL", deviceID, userID, workspaceID).
			Updates(map[string]any{
				"status":     model.MarketingDeviceRevoked,
				"revoked_at": now,
				"updated_at": now,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return nil
		}
		revoked = true
		// 同步标记关联此设备的浏览器辅助账号为设备离线状态。
		return tx.Model(&model.MarketingAccount{}).
			Where("user_id = ? AND workspace_id = ? AND device_id = ? AND connection_type = ?",
				userID, workspaceID, deviceID, model.MarketingConnectionBrowserAssisted).
			Updates(map[string]any{
				"status":        model.MarketingAccountDeviceOffline,
				"status_reason": "关联的浏览器设备已被撤销，请重新关联设备并核实登录态",
				"updated_at":    now,
			}).Error
	})
	return revoked, err
}

// ---------- 平台账号关联 ----------

func (r *Repository) ListMarketingAccounts(userID, workspaceID string) ([]model.MarketingAccount, error) {
	var rows []model.MarketingAccount
	err := r.db.Where("user_id = ? AND workspace_id = ?", userID, workspaceID).
		Order("created_at DESC").
		Find(&rows).Error
	return rows, err
}

func (r *Repository) MarketingAccountForScope(userID, workspaceID, accountID string) (*model.MarketingAccount, error) {
	var row model.MarketingAccount
	if err := r.db.Where("id = ? AND user_id = ? AND workspace_id = ?", accountID, userID, workspaceID).Take(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

func (r *Repository) UpsertMarketingAccount(row *model.MarketingAccount) error {
	var existing model.MarketingAccount
	err := r.db.Where("user_id = ? AND workspace_id = ? AND platform = ? AND account_identifier = ?",
		row.UserID, row.WorkspaceID, row.Platform, row.AccountIdentifier).Take(&existing).Error
	if err == nil {
		row.ID = existing.ID
		row.CreatedAt = existing.CreatedAt
		return r.db.Save(row).Error
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	return r.db.Create(row).Error
}

func (r *Repository) UpdateMarketingAccountStatus(userID, workspaceID, accountID, status, reason, nickname, avatar string, checkedAt time.Time) (*model.MarketingAccount, error) {
	updates := map[string]any{
		"status":          status,
		"status_reason":   reason,
		"last_checked_at": checkedAt,
		"updated_at":      checkedAt,
	}
	if strings.TrimSpace(nickname) != "" {
		updates["nickname"] = strings.TrimSpace(nickname)
	}
	if strings.TrimSpace(avatar) != "" {
		updates["avatar"] = strings.TrimSpace(avatar)
	}
	res := r.db.Model(&model.MarketingAccount{}).
		Where("id = ? AND user_id = ? AND workspace_id = ?", accountID, userID, workspaceID).
		Updates(updates)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return r.MarketingAccountForScope(userID, workspaceID, accountID)
}

func (r *Repository) DeleteMarketingAccount(userID, workspaceID, accountID string) (bool, error) {
	res := r.db.Where("id = ? AND user_id = ? AND workspace_id = ?", accountID, userID, workspaceID).
		Delete(&model.MarketingAccount{})
	return res.RowsAffected > 0, res.Error
}

// ---------- 草稿与发布计划 (Campaigns & Contents) ----------

func (r *Repository) SaveMarketingCampaignWithContents(campaign *model.MarketingCampaign, contents []model.MarketingContent) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var existing model.MarketingCampaign
		err := tx.Where("id = ? AND user_id = ? AND workspace_id = ?", campaign.ID, campaign.UserID, campaign.WorkspaceID).Take(&existing).Error
		if err == nil {
			campaign.CreatedAt = existing.CreatedAt
			if err := tx.Save(campaign).Error; err != nil {
				return err
			}
		} else if errors.Is(err, gorm.ErrRecordNotFound) {
			if err := tx.Create(campaign).Error; err != nil {
				return err
			}
		} else {
			return err
		}
		if err := tx.Where("campaign_id = ?", campaign.ID).Delete(&model.MarketingContent{}).Error; err != nil {
			return err
		}
		if len(contents) > 0 {
			if err := tx.Create(&contents).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *Repository) ListMarketingCampaigns(userID, workspaceID, status string, limit int) ([]model.MarketingCampaign, map[string][]model.MarketingContent, error) {
	if limit <= 0 || limit > 100 {
		limit = 40
	}
	q := r.db.Where("user_id = ? AND workspace_id = ?", userID, workspaceID)
	if strings.TrimSpace(status) != "" {
		q = q.Where("status = ?", strings.TrimSpace(status))
	}
	var campaigns []model.MarketingCampaign
	if err := q.Order("updated_at DESC").Limit(limit).Find(&campaigns).Error; err != nil {
		return nil, nil, err
	}
	contentsMap := make(map[string][]model.MarketingContent, len(campaigns))
	if len(campaigns) > 0 {
		ids := make([]string, 0, len(campaigns))
		for _, c := range campaigns {
			ids = append(ids, c.ID)
		}
		var rows []model.MarketingContent
		if err := r.db.Where("campaign_id IN ?", ids).Order("created_at ASC").Find(&rows).Error; err != nil {
			return nil, nil, err
		}
		for _, row := range rows {
			contentsMap[row.CampaignID] = append(contentsMap[row.CampaignID], row)
		}
	}
	return campaigns, contentsMap, nil
}

func (r *Repository) MarketingCampaignForScope(userID, workspaceID, campaignID string) (*model.MarketingCampaign, []model.MarketingContent, error) {
	var campaign model.MarketingCampaign
	if err := r.db.Where("id = ? AND user_id = ? AND workspace_id = ?", campaignID, userID, workspaceID).Take(&campaign).Error; err != nil {
		return nil, nil, err
	}
	var contents []model.MarketingContent
	if err := r.db.Where("campaign_id = ?", campaign.ID).Order("created_at ASC").Find(&contents).Error; err != nil {
		return nil, nil, err
	}
	return &campaign, contents, nil
}

func (r *Repository) DeleteMarketingCampaign(userID, workspaceID, campaignID string) (bool, error) {
	var deleted bool
	err := r.db.Transaction(func(tx *gorm.DB) error {
		res := tx.Where("id = ? AND user_id = ? AND workspace_id = ?", campaignID, userID, workspaceID).
			Delete(&model.MarketingCampaign{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return nil
		}
		deleted = true
		return tx.Where("campaign_id = ?", campaignID).Delete(&model.MarketingContent{}).Error
	})
	return deleted, err
}

// ---------- 发布主任务、子任务与状态机事务 ----------

func (r *Repository) PublishTaskByIdempotency(userID, workspaceID, idemKey string) (*model.PublishTask, []model.PublishTaskItem, error) {
	var task model.PublishTask
	if err := r.db.Where("user_id = ? AND workspace_id = ? AND idempotency_key = ?", userID, workspaceID, idemKey).Take(&task).Error; err != nil {
		return nil, nil, err
	}
	var items []model.PublishTaskItem
	if err := r.db.Where("task_id = ?", task.ID).Order("created_at ASC, id ASC").Find(&items).Error; err != nil {
		return nil, nil, err
	}
	return &task, items, nil
}

func (r *Repository) CreatePublishTaskWithItems(task *model.PublishTask, items []model.PublishTaskItem, logs []model.PublishLog) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(task).Error; err != nil {
			return err
		}
		if len(items) > 0 {
			if err := tx.Create(&items).Error; err != nil {
				return err
			}
		}
		if len(logs) > 0 {
			if err := tx.Create(&logs).Error; err != nil {
				return err
			}
		}
		if task.CampaignID != "" {
			_ = tx.Model(&model.MarketingCampaign{}).
				Where("id = ? AND user_id = ? AND workspace_id = ?", task.CampaignID, task.UserID, task.WorkspaceID).
				Update("status", "active").Error
		}
		return nil
	})
}

type PublishTaskFilter struct {
	Status    string
	Platform  string
	AccountID string
	Keyword   string
	StartTime *time.Time
	EndTime   *time.Time
	Limit     int
}

func (r *Repository) ListPublishTasks(userID, workspaceID string, filter PublishTaskFilter) ([]model.PublishTask, map[string][]model.PublishTaskItem, error) {
	limit := filter.Limit
	if limit <= 0 || limit > 200 {
		limit = 60
	}
	q := r.db.Model(&model.PublishTask{}).Where("user_id = ? AND workspace_id = ?", userID, workspaceID)
	if filter.Status != "" && filter.Status != "ALL" {
		q = q.Where("status = ?", filter.Status)
	}
	if filter.StartTime != nil {
		q = q.Where("COALESCE(scheduled_at, created_at) >= ?", *filter.StartTime)
	}
	if filter.EndTime != nil {
		q = q.Where("COALESCE(scheduled_at, created_at) <= ?", *filter.EndTime)
	}
	if kw := strings.TrimSpace(filter.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("LOWER(title) LIKE LOWER(?) OR id IN (SELECT task_id FROM publish_task_items WHERE user_id = ? AND workspace_id = ? AND LOWER(asset_title) LIKE LOWER(?))",
			like, userID, workspaceID, like)
	}
	if filter.Platform != "" {
		q = q.Where("id IN (SELECT task_id FROM publish_task_items WHERE user_id = ? AND workspace_id = ? AND platform = ?)",
			userID, workspaceID, filter.Platform)
	}
	if filter.AccountID != "" {
		q = q.Where("id IN (SELECT task_id FROM publish_task_items WHERE user_id = ? AND workspace_id = ? AND account_id = ?)",
			userID, workspaceID, filter.AccountID)
	}

	var tasks []model.PublishTask
	if err := q.Order("created_at DESC").Limit(limit).Find(&tasks).Error; err != nil {
		return nil, nil, err
	}
	itemsMap := make(map[string][]model.PublishTaskItem, len(tasks))
	if len(tasks) > 0 {
		taskIDs := make([]string, 0, len(tasks))
		for _, t := range tasks {
			taskIDs = append(taskIDs, t.ID)
		}
		var items []model.PublishTaskItem
		if err := r.db.Where("task_id IN ?", taskIDs).Order("created_at ASC, id ASC").Find(&items).Error; err != nil {
			return nil, nil, err
		}
		for _, item := range items {
			itemsMap[item.TaskID] = append(itemsMap[item.TaskID], item)
		}
	}
	return tasks, itemsMap, nil
}

func (r *Repository) PublishTaskDetail(userID, workspaceID, taskID string) (*model.PublishTask, []model.PublishTaskItem, []model.PublishLog, error) {
	var task model.PublishTask
	if err := r.db.Where("id = ? AND user_id = ? AND workspace_id = ?", taskID, userID, workspaceID).Take(&task).Error; err != nil {
		return nil, nil, nil, err
	}
	var items []model.PublishTaskItem
	if err := r.db.Where("task_id = ?", task.ID).Order("created_at ASC, id ASC").Find(&items).Error; err != nil {
		return nil, nil, nil, err
	}
	var logs []model.PublishLog
	if err := r.db.Where("task_id = ?", task.ID).Order("created_at ASC, id ASC").Limit(300).Find(&logs).Error; err != nil {
		return nil, nil, nil, err
	}
	return &task, items, logs, nil
}

func (r *Repository) PublishTaskItemForScope(userID, workspaceID, itemID string) (*model.PublishTaskItem, error) {
	var item model.PublishTaskItem
	if err := r.db.Where("id = ? AND user_id = ? AND workspace_id = ?", itemID, userID, workspaceID).Take(&item).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

// ClaimPublishTaskItemsForDevice 原子认领属于当前设备（或当前用户工作空间未指定特定设备）的可执行浏览器发布子任务。
// 通过事务与 ClaimLeaseUntil 租约防止多设备或插件重启重复并发领取同一子任务。
func (r *Repository) ClaimPublishTaskItemsForDevice(device *model.MarketingDevice, limit int, leaseTTL time.Duration, now time.Time, aggregateFn func([]model.PublishTaskItem) (string, *time.Time)) ([]model.PublishTaskItem, error) {
	if limit <= 0 || limit > 10 {
		limit = 3
	}
	claimed := make([]model.PublishTaskItem, 0, limit)
	// 到期或即将 20 分钟内触发定时设置（平台支持浏览器定时，或需到点准备并提醒人工确认）。
	scheduleHorizon := now.Add(24 * 14 * time.Hour)

	err := r.db.Transaction(func(tx *gorm.DB) error {
		var candidates []model.PublishTaskItem
		err := tx.Where(
			"user_id = ? AND workspace_id = ? AND execution_mode = ? AND (device_id = '' OR device_id = ?) AND ("+
				"(status IN ? AND (claim_lease_until IS NULL OR claim_lease_until < ?)) OR "+
				"(status IN ? AND claim_owner = ? AND (claim_lease_until IS NULL OR claim_lease_until < ?))"+
				") AND (scheduled_at IS NULL OR scheduled_at <= ?)",
			device.UserID,
			device.WorkspaceID,
			"browser_assisted",
			device.ID,
			[]string{model.PublishStatusPending, model.PublishStatusWaitingDevice, model.PublishStatusScheduled},
			now,
			[]string{model.PublishStatusPreparing, model.PublishStatusUploading, model.PublishStatusFilling, model.PublishStatusWaitingLogin, model.PublishStatusWaitingConfirm},
			device.ID,
			now,
			scheduleHorizon,
		).Order("created_at ASC, id ASC").Limit(limit).Find(&candidates).Error
		if err != nil {
			return err
		}
		leaseUntil := now.Add(leaseTTL)
		touchedTasks := make(map[string]struct{})
		for _, cand := range candidates {
			nextStatus := cand.Status
			startedAt := cand.StartedAt
			attempt := cand.AttemptCount
			if cand.Status == model.PublishStatusPending || cand.Status == model.PublishStatusWaitingDevice || cand.Status == model.PublishStatusScheduled {
				nextStatus = model.PublishStatusPreparing
				if startedAt == nil {
					t := now
					startedAt = &t
				}
				attempt++
			}
			updates := map[string]any{
				"device_id":         device.ID,
				"claim_owner":       device.ID,
				"claim_lease_until": leaseUntil,
				"status":            nextStatus,
				"started_at":        startedAt,
				"attempt_count":     attempt,
				"updated_at":        now,
			}
			q := tx.Model(&model.PublishTaskItem{}).Where("id = ? AND status = ?", cand.ID, cand.Status)
			if cand.ClaimLeaseUntil != nil {
				q = q.Where("claim_lease_until < ?", now)
			} else {
				q = q.Where("claim_lease_until IS NULL")
			}
			res := q.Updates(updates)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != 1 {
				continue
			}
			if nextStatus != cand.Status {
				_ = tx.Create(&model.PublishLog{
					ID:          cand.ID[:8] + "-" + now.Format("150405.000") + "-clm",
					TaskID:      cand.TaskID,
					TaskItemID:  cand.ID,
					UserID:      cand.UserID,
					WorkspaceID: cand.WorkspaceID,
					Platform:    cand.Platform,
					ActorType:   "device",
					Action:      "claim",
					FromStatus:  cand.Status,
					ToStatus:    nextStatus,
					Message:     "浏览器助手（" + device.DeviceName + "）已领取任务并开始准备素材",
					CreatedAt:   now,
				}).Error
			}
			cand.DeviceID = device.ID
			cand.ClaimOwner = device.ID
			cand.ClaimLeaseUntil = &leaseUntil
			cand.Status = nextStatus
			cand.StartedAt = startedAt
			cand.AttemptCount = attempt
			cand.UpdatedAt = now
			claimed = append(claimed, cand)
			touchedTasks[cand.TaskID] = struct{}{}
		}
		for taskID := range touchedTasks {
			if err := recomputePublishTaskAggregateTx(tx, taskID, now, aggregateFn); err != nil {
				return err
			}
		}
		return nil
	})
	return claimed, err
}

func recomputePublishTaskAggregateTx(tx *gorm.DB, taskID string, now time.Time, aggregateFn func([]model.PublishTaskItem) (string, *time.Time)) error {
	var items []model.PublishTaskItem
	if err := tx.Where("task_id = ?", taskID).Find(&items).Error; err != nil {
		return err
	}
	if len(items) == 0 {
		return nil
	}
	aggStatus, finishedAt := aggregateFn(items)
	return tx.Model(&model.PublishTask{}).Where("id = ?", taskID).Updates(map[string]any{
		"status":      aggStatus,
		"finished_at": finishedAt,
		"updated_at":  now,
	}).Error
}

func (r *Repository) MutatePublishTaskItemInTx(
	itemID string,
	mutate func(tx *gorm.DB, item *model.PublishTaskItem) (*model.PublishLog, map[string]any, error),
	now time.Time,
	aggregateFn func([]model.PublishTaskItem) (string, *time.Time),
) (*model.PublishTaskItem, error) {
	var updated model.PublishTaskItem
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var current model.PublishTaskItem
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", itemID).Take(&current).Error; err != nil {
			return err
		}
		logEntry, updates, err := mutate(tx, &current)
		if err != nil {
			return err
		}
		if len(updates) > 0 {
			updates["updated_at"] = now
			if err := tx.Model(&model.PublishTaskItem{}).Where("id = ?", current.ID).Updates(updates).Error; err != nil {
				return err
			}
		}
		if logEntry != nil {
			if err := tx.Create(logEntry).Error; err != nil {
				return err
			}
		}
		if err := recomputePublishTaskAggregateTx(tx, current.TaskID, now, aggregateFn); err != nil {
			return err
		}
		return tx.Where("id = ?", current.ID).Take(&updated).Error
	})
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

func (r *Repository) CancelPublishTaskItemsInTx(userID, workspaceID, taskID, logPrefix string, now time.Time, cancellableStatuses []string, aggregateFn func([]model.PublishTaskItem) (string, *time.Time)) (*model.PublishTask, []model.PublishTaskItem, int, error) {
	var cancelledCount int
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var task model.PublishTask
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND user_id = ? AND workspace_id = ?", taskID, userID, workspaceID).
			Take(&task).Error; err != nil {
			return err
		}
		var items []model.PublishTaskItem
		if err := tx.Where("task_id = ?", task.ID).Find(&items).Error; err != nil {
			return err
		}
		allowed := make(map[string]struct{}, len(cancellableStatuses))
		for _, s := range cancellableStatuses {
			allowed[s] = struct{}{}
		}
		for idx, item := range items {
			if _, ok := allowed[item.Status]; !ok {
				continue
			}
			res := tx.Model(&model.PublishTaskItem{}).
				Where("id = ? AND status = ?", item.ID, item.Status).
				Updates(map[string]any{
					"status":            model.PublishStatusCancelled,
					"stage_detail":      "用户主动取消了尚未提交平台的子任务",
					"claim_lease_until": nil,
					"finished_at":       now,
					"updated_at":        now,
				})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 1 {
				cancelledCount++
				_ = tx.Create(&model.PublishLog{
					ID:          logPrefix + "-" + string(rune('a'+(idx%26))) + item.ID[:8],
					TaskID:      task.ID,
					TaskItemID:  item.ID,
					UserID:      userID,
					WorkspaceID: workspaceID,
					Platform:    item.Platform,
					ActorType:   "user",
					Action:      "cancel",
					FromStatus:  item.Status,
					ToStatus:    model.PublishStatusCancelled,
					Message:     "已取消尚未执行的子任务",
					CreatedAt:   now,
				}).Error
			}
		}
		return recomputePublishTaskAggregateTx(tx, task.ID, now, aggregateFn)
	})
	if err != nil {
		return nil, nil, 0, err
	}
	task, items, _, err := r.PublishTaskDetail(userID, workspaceID, taskID)
	return task, items, cancelledCount, err
}

// ---------- 发布日历与真实运营数据 (Calendar & Metrics) ----------

func (r *Repository) ListCalendarTaskItems(userID, workspaceID string, start, end time.Time) ([]model.PublishTaskItem, map[string]model.PublishTask, error) {
	var items []model.PublishTaskItem
	err := r.db.Where(
		"user_id = ? AND workspace_id = ? AND COALESCE(scheduled_at, created_at) >= ? AND COALESCE(scheduled_at, created_at) <= ?",
		userID, workspaceID, start, end,
	).Order("COALESCE(scheduled_at, created_at) ASC").Limit(500).Find(&items).Error
	if err != nil {
		return nil, nil, err
	}
	tasksMap := make(map[string]model.PublishTask)
	if len(items) > 0 {
		ids := make([]string, 0, len(items))
		seen := make(map[string]struct{})
		for _, it := range items {
			if _, ok := seen[it.TaskID]; !ok {
				seen[it.TaskID] = struct{}{}
				ids = append(ids, it.TaskID)
			}
		}
		var tasks []model.PublishTask
		if err := r.db.Where("id IN ?", ids).Find(&tasks).Error; err != nil {
			return nil, nil, err
		}
		for _, t := range tasks {
			tasksMap[t.ID] = t
		}
	}
	return items, tasksMap, nil
}

func (r *Repository) UpsertPublishMetric(metric *model.PublishMetric) error {
	var existing model.PublishMetric
	err := gorm.ErrRecordNotFound
	if metric.TaskItemID != "" {
		err = r.db.Where("user_id = ? AND workspace_id = ? AND task_item_id = ? AND metric_date = ?",
			metric.UserID, metric.WorkspaceID, metric.TaskItemID, metric.MetricDate).Take(&existing).Error
	}
	if errors.Is(err, gorm.ErrRecordNotFound) && metric.TaskItemID == "" && strings.TrimSpace(metric.ExternalPostID) != "" {
		err = r.db.Where(
			"user_id = ? AND workspace_id = ? AND task_item_id = '' AND platform = ? AND external_post_id = ? AND metric_date = ?",
			metric.UserID, metric.WorkspaceID, metric.Platform, strings.TrimSpace(metric.ExternalPostID), metric.MetricDate,
		).Take(&existing).Error
	}
	if errors.Is(err, gorm.ErrRecordNotFound) && metric.TaskItemID == "" && strings.TrimSpace(metric.PublishedURL) != "" {
		err = r.db.Where(
			"user_id = ? AND workspace_id = ? AND task_item_id = '' AND platform = ? AND published_url = ? AND metric_date = ?",
			metric.UserID, metric.WorkspaceID, metric.Platform, strings.TrimSpace(metric.PublishedURL), metric.MetricDate,
		).Take(&existing).Error
	}
	if errors.Is(err, gorm.ErrRecordNotFound) && metric.TaskItemID == "" {
		err = r.db.Where(
			"user_id = ? AND workspace_id = ? AND task_item_id = '' AND platform = ? AND asset_title = ? AND published_url = ? AND metric_date = ?",
			metric.UserID, metric.WorkspaceID, metric.Platform, metric.AssetTitle, metric.PublishedURL, metric.MetricDate,
		).Take(&existing).Error
	}
	if err == nil {
		metric.ID = existing.ID
		metric.CreatedAt = existing.CreatedAt
		if metric.ProductName == "" {
			metric.ProductName = existing.ProductName
		}
		if metric.PublishedURL == "" {
			metric.PublishedURL = existing.PublishedURL
		}
		if metric.ExternalPostID == "" {
			metric.ExternalPostID = existing.ExternalPostID
		}
		if metric.VideoSource == "" {
			metric.VideoSource = existing.VideoSource
		}
		if metric.PublishedAt == nil {
			metric.PublishedAt = existing.PublishedAt
		}
		// 公开页刷新可能不返回播放量（如抖音），保留已有非空指标避免误覆盖为 NULL。
		if metric.Views == nil && existing.Views != nil {
			metric.Views = existing.Views
		}
		if metric.Likes == nil && existing.Likes != nil {
			metric.Likes = existing.Likes
		}
		if metric.Comments == nil && existing.Comments != nil {
			metric.Comments = existing.Comments
		}
		if metric.Favorites == nil && existing.Favorites != nil {
			metric.Favorites = existing.Favorites
		}
		if metric.Shares == nil && existing.Shares != nil {
			metric.Shares = existing.Shares
		}
		if metric.FollowerDelta == nil && existing.FollowerDelta != nil {
			metric.FollowerDelta = existing.FollowerDelta
		}
		if strings.TrimSpace(metric.ExtraJSON) == "" {
			metric.ExtraJSON = existing.ExtraJSON
		} else if strings.TrimSpace(existing.ExtraJSON) != "" {
			metric.ExtraJSON = mergeMetricExtraJSON(existing.ExtraJSON, metric.ExtraJSON)
		}
		return r.db.Save(metric).Error
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	return r.db.Create(metric).Error
}

func mergeMetricExtraJSON(existingRaw, incomingRaw string) string {
	var base, next map[string]any
	if json.Unmarshal([]byte(existingRaw), &base) != nil || base == nil {
		return incomingRaw
	}
	if json.Unmarshal([]byte(incomingRaw), &next) != nil || next == nil {
		return existingRaw
	}
	for k, v := range next {
		if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
			continue
		}
		if v == nil {
			continue
		}
		base[k] = v
	}
	raw, err := json.Marshal(base)
	if err != nil {
		return incomingRaw
	}
	return string(raw)
}

func (r *Repository) MatchPublishTaskItemForMetric(userID, workspaceID, taskID, assetID, assetTitle, platform, publishedURL, externalPostID string) (*model.PublishTaskItem, error) {
	if extID := strings.TrimSpace(externalPostID); extID != "" {
		var it model.PublishTaskItem
		q := r.db.Where("user_id = ? AND workspace_id = ?", userID, workspaceID)
		if platform != "" {
			q = q.Where("platform = ?", platform)
		}
		if err := q.Where("external_post_id = ? OR published_url LIKE ?", extID, "%"+extID+"%").
			Order("created_at DESC").Take(&it).Error; err == nil {
			return &it, nil
		}
	}
	if cleanURL := strings.TrimSpace(publishedURL); cleanURL != "" {
		var it model.PublishTaskItem
		q := r.db.Where("user_id = ? AND workspace_id = ?", userID, workspaceID)
		if platform != "" {
			q = q.Where("platform = ?", platform)
		}
		if err := q.Where("published_url = ?", cleanURL).Order("created_at DESC").Take(&it).Error; err == nil {
			return &it, nil
		}
	}
	if taskID != "" {
		var it model.PublishTaskItem
		if err := r.db.Where("user_id = ? AND workspace_id = ? AND task_id = ? AND platform = ?",
			userID, workspaceID, taskID, platform).Order("created_at DESC").Take(&it).Error; err == nil {
			return &it, nil
		}
	}
	if assetID != "" {
		var it model.PublishTaskItem
		if err := r.db.Where("user_id = ? AND workspace_id = ? AND asset_id = ? AND platform = ?",
			userID, workspaceID, assetID, platform).Order("created_at DESC").Take(&it).Error; err == nil {
			return &it, nil
		}
	}
	if trimmed := strings.TrimSpace(assetTitle); trimmed != "" {
		var it model.PublishTaskItem
		if err := r.db.Where(
			"user_id = ? AND workspace_id = ? AND platform = ? AND (asset_title = ? OR task_id IN (SELECT id FROM publish_tasks WHERE user_id = ? AND workspace_id = ? AND title = ?))",
			userID, workspaceID, platform, trimmed, userID, workspaceID, trimmed,
		).Order("created_at DESC").Take(&it).Error; err == nil {
			return &it, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (r *Repository) FindLatestPublishMetricByURLOrPostID(userID, workspaceID, platform, publishedURL, externalPostID string) (*model.PublishMetric, error) {
	extID := strings.TrimSpace(externalPostID)
	cleanURL := strings.TrimSpace(publishedURL)
	if extID == "" && cleanURL == "" {
		return nil, gorm.ErrRecordNotFound
	}
	q := r.db.Where("user_id = ? AND workspace_id = ?", userID, workspaceID)
	if platform != "" {
		q = q.Where("platform = ?", platform)
	}
	if extID != "" && cleanURL != "" {
		q = q.Where("external_post_id = ? OR published_url = ?", extID, cleanURL)
	} else if extID != "" {
		q = q.Where("external_post_id = ?", extID)
	} else {
		q = q.Where("published_url = ?", cleanURL)
	}
	var row model.PublishMetric
	if err := q.Order("metric_date DESC, collected_at DESC").Take(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

func (r *Repository) DeletePublishMetric(userID, workspaceID, metricID string) (bool, error) {
	res := r.db.Where("id = ? AND user_id = ? AND workspace_id = ?", metricID, userID, workspaceID).
		Delete(&model.PublishMetric{})
	return res.RowsAffected > 0, res.Error
}

func (r *Repository) ListPublishMetrics(userID, workspaceID, platform, startDate, endDate string, limit int) ([]model.PublishMetric, error) {
	if limit <= 0 || limit > 1000 {
		limit = 300
	}
	q := r.db.Where("user_id = ? AND workspace_id = ?", userID, workspaceID)
	if strings.TrimSpace(platform) != "" {
		q = q.Where("platform = ?", strings.TrimSpace(platform))
	}
	if strings.TrimSpace(startDate) != "" {
		q = q.Where("metric_date >= ?", strings.TrimSpace(startDate))
	}
	if strings.TrimSpace(endDate) != "" {
		q = q.Where("metric_date <= ?", strings.TrimSpace(endDate))
	}
	var rows []model.PublishMetric
	err := q.Order("metric_date DESC, collected_at DESC").Limit(limit).Find(&rows).Error
	return rows, err
}

func (r *Repository) EnabledChannelModelsByCapability(capability string) ([]model.ChannelModel, error) {
	var rows []model.ChannelModel
	err := r.db.Where("capability = ? AND enabled = ? AND deleted_at IS NULL", capability, true).
		Order("sort_order ASC, created_at ASC").
		Limit(20).
		Find(&rows).Error
	return rows, err
}

// ---------- 数据大屏粉丝快照与动态流 (Dashboard Followers & Feed) ----------

func (r *Repository) UpsertMarketingFollowerSnapshot(snap *model.MarketingFollowerSnapshot) error {
	var existing model.MarketingFollowerSnapshot
	err := r.db.Where(
		"user_id = ? AND workspace_id = ? AND platform = ? AND account_id = ? AND snapshot_day = ?",
		snap.UserID, snap.WorkspaceID, snap.Platform, snap.AccountID, snap.SnapshotDay,
	).Take(&existing).Error
	if err == nil {
		// 若当天已有实时采集或用户实填记录，平台历史趋势回填 (extension_backfill) 不覆盖当天实测值。
		if snap.Source == "extension_backfill" && existing.Source != "extension_backfill" && existing.TotalFollowers != nil {
			return nil
		}
		snap.ID = existing.ID
		snap.CreatedAt = existing.CreatedAt
		if snap.TotalFollowers == nil {
			snap.TotalFollowers = existing.TotalFollowers
		}
		if snap.DailyNet == nil {
			snap.DailyNet = existing.DailyNet
		}
		if snap.DailyGain == nil {
			snap.DailyGain = existing.DailyGain
		}
		if snap.DailyLoss == nil {
			snap.DailyLoss = existing.DailyLoss
		}
		return r.db.Save(snap).Error
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	return r.db.Create(snap).Error
}

func (r *Repository) ListMarketingFollowerSnapshots(userID, workspaceID, platform, startDay, endDay string) ([]model.MarketingFollowerSnapshot, error) {
	q := r.db.Where("user_id = ? AND workspace_id = ?", userID, workspaceID)
	if strings.TrimSpace(platform) != "" {
		q = q.Where("platform = ?", strings.TrimSpace(platform))
	}
	if strings.TrimSpace(startDay) != "" {
		q = q.Where("snapshot_day >= ?", strings.TrimSpace(startDay))
	}
	if strings.TrimSpace(endDay) != "" {
		q = q.Where("snapshot_day <= ?", strings.TrimSpace(endDay))
	}
	var rows []model.MarketingFollowerSnapshot
	err := q.Order("snapshot_day ASC, updated_at DESC").Limit(2000).Find(&rows).Error
	return rows, err
}

func (r *Repository) ListMetricsByTaskIDs(userID, workspaceID string, taskIDs []string) ([]model.PublishMetric, error) {
	if len(taskIDs) == 0 {
		return nil, nil
	}
	var rows []model.PublishMetric
	err := r.db.Where("user_id = ? AND workspace_id = ? AND task_id IN ?", userID, workspaceID, taskIDs).
		Order("metric_date ASC, collected_at ASC").
		Find(&rows).Error
	return rows, err
}

func (r *Repository) ListRecentPublishLogsForScope(userID, workspaceID string, limit int) ([]model.PublishLog, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	var rows []model.PublishLog
	err := r.db.Where("user_id = ? AND workspace_id = ?", userID, workspaceID).
		Order("created_at DESC, id DESC").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}
