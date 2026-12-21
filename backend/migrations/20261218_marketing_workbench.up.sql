-- MeiyeAI 营销工作台数据库增量迁移（PostgreSQL & SQLite 兼容）
-- 执行前遵循 AGENTS.md 资源纪律：设置短锁超时，绝不影响已有业务表与连接池预算。

CREATE TABLE IF NOT EXISTS marketing_accounts (
    id VARCHAR(36) PRIMARY KEY,
    user_id VARCHAR(36) NOT NULL,
    workspace_id VARCHAR(64) NOT NULL,
    platform VARCHAR(32) NOT NULL,
    account_identifier VARCHAR(160) NOT NULL,
    nickname VARCHAR(160) NOT NULL,
    avatar VARCHAR(500) DEFAULT '',
    connection_type VARCHAR(32) NOT NULL,
    status VARCHAR(32) NOT NULL,
    status_reason VARCHAR(500) DEFAULT '',
    device_id VARCHAR(36) DEFAULT '',
    encrypted_oauth_json TEXT,
    scopes_json TEXT,
    token_expires_at TIMESTAMP NULL,
    last_checked_at TIMESTAMP NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_mkt_accounts_scope ON marketing_accounts(user_id, workspace_id, platform);
CREATE INDEX IF NOT EXISTS idx_marketing_accounts_status ON marketing_accounts(status);
CREATE INDEX IF NOT EXISTS idx_marketing_accounts_device_id ON marketing_accounts(device_id);

CREATE TABLE IF NOT EXISTS marketing_devices (
    id VARCHAR(36) PRIMARY KEY,
    user_id VARCHAR(36) NOT NULL,
    workspace_id VARCHAR(64) NOT NULL,
    device_name VARCHAR(160) NOT NULL,
    browser_type VARCHAR(48) NOT NULL,
    extension_version VARCHAR(32) NOT NULL,
    extension_origin VARCHAR(120) DEFAULT '',
    token_hash VARCHAR(64) NOT NULL UNIQUE,
    token_prefix VARCHAR(24) NOT NULL,
    status VARCHAR(24) NOT NULL,
    last_seen_at TIMESTAMP NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    revoked_at TIMESTAMP NULL
);
CREATE INDEX IF NOT EXISTS idx_mkt_devices_scope ON marketing_devices(user_id, workspace_id);
CREATE INDEX IF NOT EXISTS idx_marketing_devices_status ON marketing_devices(status);

CREATE TABLE IF NOT EXISTS marketing_device_pairings (
    id VARCHAR(36) PRIMARY KEY,
    user_id VARCHAR(36) NOT NULL,
    workspace_id VARCHAR(64) NOT NULL,
    pairing_code_hash VARCHAR(64) NOT NULL UNIQUE,
    pairing_hint VARCHAR(16) NOT NULL,
    expires_at TIMESTAMP NOT NULL,
    consumed_at TIMESTAMP NULL,
    device_id VARCHAR(36) DEFAULT '',
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_marketing_device_pairings_user_id ON marketing_device_pairings(user_id);
CREATE INDEX IF NOT EXISTS idx_marketing_device_pairings_expires_at ON marketing_device_pairings(expires_at);

CREATE TABLE IF NOT EXISTS marketing_campaigns (
    id VARCHAR(36) PRIMARY KEY,
    user_id VARCHAR(36) NOT NULL,
    workspace_id VARCHAR(64) NOT NULL,
    name VARCHAR(240) NOT NULL,
    status VARCHAR(32) NOT NULL,
    asset_ids_json TEXT,
    selected_platforms_json TEXT,
    account_map_json TEXT,
    unified_copy_json TEXT,
    publish_mode VARCHAR(24) NOT NULL DEFAULT 'immediate',
    scheduled_at TIMESTAMP NULL,
    timezone VARCHAR(64) NOT NULL DEFAULT 'Asia/Shanghai',
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_mkt_campaigns_scope ON marketing_campaigns(user_id, workspace_id, updated_at);

CREATE TABLE IF NOT EXISTS marketing_contents (
    id VARCHAR(36) PRIMARY KEY,
    campaign_id VARCHAR(36) NOT NULL,
    asset_id VARCHAR(120) NOT NULL,
    platform VARCHAR(32) NOT NULL,
    title VARCHAR(300) DEFAULT '',
    description TEXT,
    hashtags_json TEXT,
    cover_asset_id VARCHAR(80) DEFAULT '',
    cover_url VARCHAR(500) DEFAULT '',
    platform_options_json TEXT,
    locked_fields_json TEXT,
    content_version INTEGER NOT NULL DEFAULT 1,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_mkt_content_unique ON marketing_contents(campaign_id, asset_id, platform);

CREATE TABLE IF NOT EXISTS publish_tasks (
    id VARCHAR(36) PRIMARY KEY,
    campaign_id VARCHAR(36) DEFAULT '',
    user_id VARCHAR(36) NOT NULL,
    workspace_id VARCHAR(64) NOT NULL,
    title VARCHAR(240) NOT NULL,
    status VARCHAR(32) NOT NULL,
    publish_mode VARCHAR(24) NOT NULL,
    idempotency_key VARCHAR(160) NOT NULL,
    scheduled_at TIMESTAMP NULL,
    timezone VARCHAR(64) NOT NULL DEFAULT 'Asia/Shanghai',
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    finished_at TIMESTAMP NULL
);
CREATE INDEX IF NOT EXISTS idx_pub_tasks_scope ON publish_tasks(user_id, workspace_id, created_at);
CREATE UNIQUE INDEX IF NOT EXISTS idx_pub_tasks_idem ON publish_tasks(user_id, workspace_id, idempotency_key);

CREATE TABLE IF NOT EXISTS publish_task_items (
    id VARCHAR(36) PRIMARY KEY,
    task_id VARCHAR(36) NOT NULL,
    user_id VARCHAR(36) NOT NULL,
    workspace_id VARCHAR(64) NOT NULL,
    asset_id VARCHAR(120) NOT NULL,
    asset_title VARCHAR(240) DEFAULT '',
    source_type VARCHAR(40) DEFAULT '',
    source_id VARCHAR(80) DEFAULT '',
    video_resource_id VARCHAR(36) NOT NULL,
    cover_resource_id VARCHAR(36) DEFAULT '',
    platform VARCHAR(32) NOT NULL,
    account_id VARCHAR(36) DEFAULT '',
    device_id VARCHAR(36) DEFAULT '',
    execution_mode VARCHAR(32) NOT NULL,
    requires_confirmation BOOLEAN NOT NULL DEFAULT TRUE,
    content_snapshot_json TEXT NOT NULL,
    content_version INTEGER NOT NULL DEFAULT 1,
    status VARCHAR(32) NOT NULL,
    stage_detail VARCHAR(500) DEFAULT '',
    progress INTEGER NOT NULL DEFAULT 0,
    external_post_id VARCHAR(160) DEFAULT '',
    published_url VARCHAR(500) DEFAULT '',
    error_code VARCHAR(64) DEFAULT '',
    error_message TEXT,
    attempt_count INTEGER NOT NULL DEFAULT 0,
    idempotency_key VARCHAR(160) NOT NULL UNIQUE,
    last_callback_seq BIGINT NOT NULL DEFAULT 0,
    claim_owner VARCHAR(64) DEFAULT '',
    claim_lease_until TIMESTAMP NULL,
    scheduled_at TIMESTAMP NULL,
    started_at TIMESTAMP NULL,
    submitted_at TIMESTAMP NULL,
    finished_at TIMESTAMP NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_publish_task_items_task_id ON publish_task_items(task_id);
CREATE INDEX IF NOT EXISTS idx_pub_items_scope ON publish_task_items(user_id, workspace_id, updated_at);
CREATE INDEX IF NOT EXISTS idx_pub_items_claim ON publish_task_items(status, claim_lease_until);

CREATE TABLE IF NOT EXISTS publish_logs (
    id VARCHAR(36) PRIMARY KEY,
    task_id VARCHAR(36) NOT NULL,
    task_item_id VARCHAR(36) DEFAULT '',
    user_id VARCHAR(36) NOT NULL,
    workspace_id VARCHAR(64) NOT NULL,
    platform VARCHAR(32) DEFAULT '',
    actor_type VARCHAR(24) NOT NULL,
    action VARCHAR(64) NOT NULL,
    from_status VARCHAR(32) DEFAULT '',
    to_status VARCHAR(32) DEFAULT '',
    message VARCHAR(1000) DEFAULT '',
    metadata_json TEXT,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_pub_logs_task ON publish_logs(task_id, created_at);

CREATE TABLE IF NOT EXISTS publish_metrics (
    id VARCHAR(36) PRIMARY KEY,
    user_id VARCHAR(36) NOT NULL,
    workspace_id VARCHAR(64) NOT NULL,
    task_id VARCHAR(36) DEFAULT '',
    task_item_id VARCHAR(36) DEFAULT '',
    asset_id VARCHAR(120) DEFAULT '',
    asset_title VARCHAR(240) DEFAULT '',
    source_type VARCHAR(32) NOT NULL,
    video_source VARCHAR(40) DEFAULT '',
    product_name VARCHAR(200) DEFAULT '',
    platform VARCHAR(32) NOT NULL,
    account_id VARCHAR(36) DEFAULT '',
    external_post_id VARCHAR(160) DEFAULT '',
    published_url VARCHAR(500) DEFAULT '',
    published_at TIMESTAMP NULL,
    metric_date VARCHAR(16) NOT NULL,
    views BIGINT NULL,
    likes BIGINT NULL,
    comments BIGINT NULL,
    favorites BIGINT NULL,
    shares BIGINT NULL,
    follower_delta BIGINT NULL,
    extra_json TEXT,
    collected_at TIMESTAMP NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_pub_metrics_scope ON publish_metrics(user_id, workspace_id, metric_date);
DROP INDEX IF EXISTS idx_pub_metrics_item_day;
CREATE UNIQUE INDEX IF NOT EXISTS idx_pub_metrics_item_day_nonempty ON publish_metrics(task_item_id, metric_date) WHERE task_item_id <> '';

CREATE TABLE IF NOT EXISTS marketing_follower_snapshots (
    id VARCHAR(36) PRIMARY KEY,
    user_id VARCHAR(36) NOT NULL,
    workspace_id VARCHAR(64) NOT NULL,
    platform VARCHAR(32) NOT NULL,
    account_id VARCHAR(36) NOT NULL DEFAULT '',
    snapshot_day VARCHAR(16) NOT NULL,
    total_followers BIGINT NULL,
    daily_net BIGINT NULL,
    daily_gain BIGINT NULL,
    daily_loss BIGINT NULL,
    source VARCHAR(32) NOT NULL,
    collected_at TIMESTAMP NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_mkt_followers_scope ON marketing_follower_snapshots(user_id, workspace_id, snapshot_day);
CREATE UNIQUE INDEX IF NOT EXISTS idx_mkt_followers_day ON marketing_follower_snapshots(user_id, workspace_id, platform, account_id, snapshot_day);
