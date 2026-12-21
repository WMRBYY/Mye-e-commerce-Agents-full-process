-- MeiyeAI 营销工作台数据库回滚脚本（仅删除新增营销模块独立表，不影响任何原有业务数据）
DROP TABLE IF EXISTS marketing_follower_snapshots;
DROP TABLE IF EXISTS publish_metrics;
DROP TABLE IF EXISTS publish_logs;
DROP TABLE IF EXISTS publish_task_items;
DROP TABLE IF EXISTS publish_tasks;
DROP TABLE IF EXISTS marketing_contents;
DROP TABLE IF EXISTS marketing_campaigns;
DROP TABLE IF EXISTS marketing_device_pairings;
DROP TABLE IF EXISTS marketing_devices;
DROP TABLE IF EXISTS marketing_accounts;
