package database

import (
	"fmt"

	"yingce/backend/internal/model"

	"gorm.io/gorm"
)

func marketingModels() []any {
	return []any{
		&model.MarketingAccount{},
		&model.MarketingDevice{},
		&model.MarketingDevicePairing{},
		&model.MarketingCampaign{},
		&model.MarketingContent{},
		&model.PublishTask{},
		&model.PublishTaskItem{},
		&model.PublishLog{},
		&model.PublishMetric{},
		&model.MarketingFollowerSnapshot{},
	}
}

// MigrateMarketingSchema 创建营销工作台独立业务表与索引，不改动主迁移版本号账本，
// 确保蓝绿滚动发布期间新旧 API 与 Worker 进程兼容共存。
func MigrateMarketingSchema(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if tx.Dialector.Name() == "postgres" {
			if err := tx.Exec("SET LOCAL lock_timeout = '3s'").Error; err != nil {
				return err
			}
			if err := tx.Exec("SET LOCAL statement_timeout = '20s'").Error; err != nil {
				return err
			}
			if err := tx.Exec("SELECT pg_advisory_xact_lock(?)", postgresSchemaMigrationLockID).Error; err != nil {
				return fmt.Errorf("获取营销工作台迁移锁：%w", err)
			}
		}
		return ensureMarketingSchema(tx)
	})
}

// RollbackMarketingSchema 供回滚脚本或独立迁移工具在确认无活跃发布任务后安全清理新增营销表。
func RollbackMarketingSchema(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		models := marketingModels()
		for i := len(models) - 1; i >= 0; i-- {
			if tx.Migrator().HasTable(models[i]) {
				if err := tx.Migrator().DropTable(models[i]); err != nil {
					return fmt.Errorf("回滚营销表失败：%w", err)
				}
			}
		}
		return nil
	})
}

func ensureMarketingSchema(tx *gorm.DB) error {
	for _, item := range marketingModels() {
		if err := tx.AutoMigrate(item); err != nil {
			return fmt.Errorf("迁移营销工作台表结构失败：%w", err)
		}
	}
	// 移除旧版未排除空字符串的 idx_pub_metrics_item_day 唯一索引，改为仅针对非空 task_item_id 的部分唯一索引，
	// 支持无 taskItemId 的手工登记与运营报表 CSV 多条同日导入（使用标准 DROP INDEX IF EXISTS 兼容 PostgreSQL 与 SQLite）。
	if err := tx.Exec("DROP INDEX IF EXISTS idx_pub_metrics_item_day").Error; err != nil {
		return fmt.Errorf("移除旧版指标索引失败：%w", err)
	}
	if err := tx.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_pub_metrics_item_day_nonempty ON publish_metrics(task_item_id, metric_date) WHERE task_item_id <> ''").Error; err != nil {
		return fmt.Errorf("创建指标部分唯一索引失败：%w", err)
	}
	return nil
}
