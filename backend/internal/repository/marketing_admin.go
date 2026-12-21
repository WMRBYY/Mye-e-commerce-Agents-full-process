package repository

import "yingce/backend/internal/model"

type MarketingAdminStats struct {
	TotalTasks        int64 `json:"totalTasks"`
	TotalTaskItems    int64 `json:"totalTaskItems"`
	PublishedItems    int64 `json:"publishedItems"`
	FailedItems       int64 `json:"failedItems"`
	ConnectedAccounts int64 `json:"connectedAccounts"`
	ActiveDevices     int64 `json:"activeDevices"`
}

func (r *Repository) GetMarketingAdminStats() (MarketingAdminStats, error) {
	var stats MarketingAdminStats
	if r == nil || r.db == nil {
		return stats, nil
	}
	_ = r.db.Model(&model.PublishTask{}).Count(&stats.TotalTasks).Error
	_ = r.db.Model(&model.PublishTaskItem{}).Count(&stats.TotalTaskItems).Error
	_ = r.db.Model(&model.PublishTaskItem{}).Where("status = ?", model.PublishStatusPublished).Count(&stats.PublishedItems).Error
	_ = r.db.Model(&model.PublishTaskItem{}).Where("status = ?", model.PublishStatusFailed).Count(&stats.FailedItems).Error
	_ = r.db.Model(&model.MarketingAccount{}).Count(&stats.ConnectedAccounts).Error
	_ = r.db.Model(&model.MarketingDevice{}).Where("status = ?", model.MarketingDeviceActive).Count(&stats.ActiveDevices).Error
	return stats, nil
}
