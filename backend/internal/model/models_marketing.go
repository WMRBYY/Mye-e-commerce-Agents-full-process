package model

import "time"

// 发布子任务状态机（严格区分上传完成、填写完成、等待人工确认、已提交审核与已确认发布）。
const (
	PublishStatusDraft          = "DRAFT"
	PublishStatusPending        = "PENDING"
	PublishStatusScheduled      = "SCHEDULED"
	PublishStatusWaitingDevice  = "WAITING_DEVICE"
	PublishStatusWaitingLogin   = "WAITING_LOGIN"
	PublishStatusPreparing      = "PREPARING"
	PublishStatusUploading      = "UPLOADING"
	PublishStatusFilling        = "FILLING"
	PublishStatusWaitingConfirm = "WAITING_CONFIRM"
	PublishStatusSubmitted      = "SUBMITTED"
	PublishStatusProcessing     = "PROCESSING"
	PublishStatusPublished      = "PUBLISHED"
	PublishStatusFailed         = "FAILED"
	PublishStatusCancelled      = "CANCELLED"
	PublishStatusUnknown        = "UNKNOWN"
)

// 主任务聚合状态。
const (
	PublishAggregateDraft          = "DRAFT"
	PublishAggregateScheduled      = "SCHEDULED"
	PublishAggregatePending        = "PENDING"
	PublishAggregateInProgress     = "IN_PROGRESS"
	PublishAggregateWaitingConfirm = "WAITING_CONFIRM"
	PublishAggregateAllPublished   = "ALL_PUBLISHED"
	PublishAggregatePartialSuccess = "PARTIAL_SUCCESS"
	PublishAggregateAllFailed      = "ALL_FAILED"
	PublishAggregateCancelled      = "CANCELLED"
)

// 账号关联方式与状态。
const (
	MarketingConnectionOfficialOAuth   = "official_oauth"
	MarketingConnectionBrowserAssisted = "browser_assisted"

	MarketingAccountAuthorized     = "authorized"
	MarketingAccountLinked         = "linked"
	MarketingAccountNotLoggedIn    = "not_logged_in"
	MarketingAccountTokenExpired   = "token_expired"
	MarketingAccountDeviceOffline  = "device_offline"
	MarketingAccountNeedsReconfirm = "needs_reconfirm"
	MarketingAccountUnsupported    = "unsupported"
)

// 设备状态。
const (
	MarketingDeviceActive  = "active"
	MarketingDeviceOffline = "offline"
	MarketingDeviceRevoked = "revoked"
)

// MarketingAccount 平台发布账号关联记录。
// 官方 OAuth 凭据经服务端加密后存入 EncryptedOAuthJSON，永不回传前端；
// 浏览器本地账号仅保存平台账号标识、昵称、头像及关联设备 ID，不保存任何平台 Cookie 或密码。
type MarketingAccount struct {
	ID                 string     `json:"id" gorm:"primaryKey;size:36"`
	UserID             string     `json:"userId" gorm:"size:36;not null;index:idx_mkt_accounts_scope,priority:1"`
	WorkspaceID        string     `json:"workspaceId" gorm:"size:64;not null;index:idx_mkt_accounts_scope,priority:2"`
	Platform           string     `json:"platform" gorm:"size:32;not null;index:idx_mkt_accounts_scope,priority:3"`
	AccountIdentifier  string     `json:"accountIdentifier" gorm:"size:160;not null"`
	Nickname           string     `json:"nickname" gorm:"size:160;not null"`
	Avatar             string     `json:"avatar" gorm:"size:500"`
	ConnectionType     string     `json:"connectionType" gorm:"size:32;not null"`
	Status             string     `json:"status" gorm:"size:32;not null;index"`
	StatusReason       string     `json:"statusReason,omitempty" gorm:"size:500"`
	DeviceID           string     `json:"deviceId,omitempty" gorm:"size:36;index"`
	EncryptedOAuthJSON string     `json:"-" gorm:"type:text"`
	ScopesJSON         string     `json:"-" gorm:"type:text"`
	TokenExpiresAt     *time.Time `json:"tokenExpiresAt,omitempty"`
	LastCheckedAt      *time.Time `json:"lastCheckedAt,omitempty"`
	CreatedAt          time.Time  `json:"createdAt"`
	UpdatedAt          time.Time  `json:"updatedAt"`
}

func (MarketingAccount) TableName() string { return "marketing_accounts" }

// MarketingDevice 浏览器插件已配对设备。
// 设备仅持有单设备限权凭证的 SHA-256 哈希，不持有用户网站主会话 Cookie。
type MarketingDevice struct {
	ID               string     `json:"id" gorm:"primaryKey;size:36"`
	UserID           string     `json:"userId" gorm:"size:36;not null;index:idx_mkt_devices_scope,priority:1"`
	WorkspaceID      string     `json:"workspaceId" gorm:"size:64;not null;index:idx_mkt_devices_scope,priority:2"`
	DeviceName       string     `json:"deviceName" gorm:"size:160;not null"`
	BrowserType      string     `json:"browserType" gorm:"size:48;not null"`
	ExtensionVersion string     `json:"extensionVersion" gorm:"size:32;not null"`
	ExtensionOrigin  string     `json:"extensionOrigin,omitempty" gorm:"size:120"`
	TokenHash        string     `json:"-" gorm:"size:64;not null;uniqueIndex"`
	TokenPrefix      string     `json:"tokenPrefix" gorm:"size:24;not null"`
	Status           string     `json:"status" gorm:"size:24;not null;index"`
	LastSeenAt       *time.Time `json:"lastSeenAt,omitempty"`
	CreatedAt        time.Time  `json:"createdAt"`
	UpdatedAt        time.Time  `json:"updatedAt"`
	RevokedAt        *time.Time `json:"revokedAt,omitempty"`
}

func (MarketingDevice) TableName() string { return "marketing_devices" }

// MarketingDevicePairing 短时一次性设备配对挑战凭证（单次消费即失效）。
type MarketingDevicePairing struct {
	ID              string     `json:"id" gorm:"primaryKey;size:36"`
	UserID          string     `json:"userId" gorm:"size:36;not null;index"`
	WorkspaceID     string     `json:"workspaceId" gorm:"size:64;not null;index"`
	PairingCodeHash string     `json:"-" gorm:"size:64;not null;uniqueIndex"`
	PairingHint     string     `json:"pairingHint" gorm:"size:16;not null"`
	ExpiresAt       time.Time  `json:"expiresAt" gorm:"not null;index"`
	ConsumedAt      *time.Time `json:"consumedAt,omitempty"`
	DeviceID        string     `json:"deviceId,omitempty" gorm:"size:36"`
	CreatedAt       time.Time  `json:"createdAt"`
}

func (MarketingDevicePairing) TableName() string { return "marketing_device_pairings" }

// MarketingCampaign 营销发布计划 / 草稿容器。
type MarketingCampaign struct {
	ID                    string     `json:"id" gorm:"primaryKey;size:36"`
	UserID                string     `json:"userId" gorm:"size:36;not null;index:idx_mkt_campaigns_scope,priority:1"`
	WorkspaceID           string     `json:"workspaceId" gorm:"size:64;not null;index:idx_mkt_campaigns_scope,priority:2"`
	Name                  string     `json:"name" gorm:"size:240;not null"`
	Status                string     `json:"status" gorm:"size:32;not null;index"`
	AssetIDsJSON          string     `json:"-" gorm:"type:text"`
	SelectedPlatformsJSON string     `json:"-" gorm:"type:text"`
	AccountMapJSON        string     `json:"-" gorm:"type:text"`
	UnifiedCopyJSON       string     `json:"-" gorm:"type:text"`
	PublishMode           string     `json:"publishMode" gorm:"size:24;not null;default:'immediate'"`
	ScheduledAt           *time.Time `json:"scheduledAt,omitempty"`
	Timezone              string     `json:"timezone" gorm:"size:64;not null;default:'Asia/Shanghai'"`
	CreatedAt             time.Time  `json:"createdAt"`
	UpdatedAt             time.Time  `json:"updatedAt" gorm:"index:idx_mkt_campaigns_scope,priority:3"`
}

func (MarketingCampaign) TableName() string { return "marketing_campaigns" }

// MarketingContent 计划内每条视频、每个平台的独立文案与配置。
type MarketingContent struct {
	ID                  string    `json:"id" gorm:"primaryKey;size:36"`
	CampaignID          string    `json:"campaignId" gorm:"size:36;not null;uniqueIndex:idx_mkt_content_unique,priority:1;index"`
	AssetID             string    `json:"assetId" gorm:"size:120;not null;uniqueIndex:idx_mkt_content_unique,priority:2;index"`
	Platform            string    `json:"platform" gorm:"size:32;not null;uniqueIndex:idx_mkt_content_unique,priority:3"`
	Title               string    `json:"title" gorm:"size:300"`
	Description         string    `json:"description" gorm:"type:text"`
	HashtagsJSON        string    `json:"-" gorm:"type:text"`
	CoverAssetID        string    `json:"coverAssetId,omitempty" gorm:"size:80"`
	CoverURL            string    `json:"coverUrl,omitempty" gorm:"size:500"`
	PlatformOptionsJSON string    `json:"-" gorm:"type:text"`
	LockedFieldsJSON    string    `json:"-" gorm:"type:text"`
	ContentVersion      int       `json:"contentVersion" gorm:"not null;default:1"`
	CreatedAt           time.Time `json:"createdAt"`
	UpdatedAt           time.Time `json:"updatedAt"`
}

func (MarketingContent) TableName() string { return "marketing_contents" }

// PublishTask 一次已确认提交的多平台发布主任务。
type PublishTask struct {
	ID             string     `json:"id" gorm:"primaryKey;size:36"`
	CampaignID     string     `json:"campaignId,omitempty" gorm:"size:36;index"`
	UserID         string     `json:"userId" gorm:"size:36;not null;index:idx_pub_tasks_scope,priority:1;uniqueIndex:idx_pub_tasks_idem,priority:1"`
	WorkspaceID    string     `json:"workspaceId" gorm:"size:64;not null;index:idx_pub_tasks_scope,priority:2;uniqueIndex:idx_pub_tasks_idem,priority:2"`
	Title          string     `json:"title" gorm:"size:240;not null"`
	Status         string     `json:"status" gorm:"size:32;not null;index"`
	PublishMode    string     `json:"publishMode" gorm:"size:24;not null"`
	IdempotencyKey string     `json:"-" gorm:"size:160;not null;uniqueIndex:idx_pub_tasks_idem,priority:3"`
	ScheduledAt    *time.Time `json:"scheduledAt,omitempty" gorm:"index"`
	Timezone       string     `json:"timezone" gorm:"size:64;not null;default:'Asia/Shanghai'"`
	CreatedAt      time.Time  `json:"createdAt" gorm:"index:idx_pub_tasks_scope,priority:3"`
	UpdatedAt      time.Time  `json:"updatedAt"`
	FinishedAt     *time.Time `json:"finishedAt,omitempty"`
}

func (PublishTask) TableName() string { return "publish_tasks" }

// PublishTaskItem 每个视频 × 每个平台 × 每个目标账号的独立发布子任务。
// ContentSnapshotJSON 冻结提交瞬间的内容版本，后续编辑草稿绝不影响已提交任务。
type PublishTaskItem struct {
	ID                   string     `json:"id" gorm:"primaryKey;size:36"`
	TaskID               string     `json:"taskId" gorm:"size:36;not null;index"`
	UserID               string     `json:"userId" gorm:"size:36;not null;index:idx_pub_items_scope,priority:1"`
	WorkspaceID          string     `json:"workspaceId" gorm:"size:64;not null;index:idx_pub_items_scope,priority:2"`
	AssetID              string     `json:"assetId" gorm:"size:120;not null;index"`
	AssetTitle           string     `json:"assetTitle" gorm:"size:240"`
	SourceType           string     `json:"sourceType" gorm:"size:40"`
	SourceID             string     `json:"sourceId" gorm:"size:80"`
	VideoResourceID      string     `json:"videoResourceId" gorm:"size:36;not null"`
	CoverResourceID      string     `json:"coverResourceId,omitempty" gorm:"size:36"`
	Platform             string     `json:"platform" gorm:"size:32;not null;index"`
	AccountID            string     `json:"accountId,omitempty" gorm:"size:36;index"`
	DeviceID             string     `json:"deviceId,omitempty" gorm:"size:36;index"`
	ExecutionMode        string     `json:"executionMode" gorm:"size:32;not null"`
	RequiresConfirmation bool       `json:"requiresConfirmation" gorm:"not null;default:true"`
	ContentSnapshotJSON  string     `json:"-" gorm:"type:text;not null"`
	ContentVersion       int        `json:"contentVersion" gorm:"not null;default:1"`
	Status               string     `json:"status" gorm:"size:32;not null;index:idx_pub_items_claim,priority:1"`
	StageDetail          string     `json:"stageDetail,omitempty" gorm:"size:500"`
	Progress             int        `json:"progress" gorm:"not null;default:0"`
	ExternalPostID       string     `json:"externalPostId,omitempty" gorm:"size:160"`
	PublishedURL         string     `json:"publishedUrl,omitempty" gorm:"size:500"`
	ErrorCode            string     `json:"errorCode,omitempty" gorm:"size:64"`
	ErrorMessage         string     `json:"errorMessage,omitempty" gorm:"type:text"`
	AttemptCount         int        `json:"attemptCount" gorm:"not null;default:0"`
	IdempotencyKey       string     `json:"idempotencyKey" gorm:"size:160;not null;uniqueIndex"`
	LastCallbackSeq      int64      `json:"-" gorm:"not null;default:0"`
	ClaimOwner           string     `json:"-" gorm:"size:64;index"`
	ClaimLeaseUntil      *time.Time `json:"-" gorm:"index:idx_pub_items_claim,priority:2"`
	ScheduledAt          *time.Time `json:"scheduledAt,omitempty" gorm:"index"`
	StartedAt            *time.Time `json:"startedAt,omitempty"`
	SubmittedAt          *time.Time `json:"submittedAt,omitempty"`
	FinishedAt           *time.Time `json:"finishedAt,omitempty"`
	CreatedAt            time.Time  `json:"createdAt"`
	UpdatedAt            time.Time  `json:"updatedAt" gorm:"index:idx_pub_items_scope,priority:3"`
}

func (PublishTaskItem) TableName() string { return "publish_task_items" }

// PublishLog 发布执行过程审计日志（绝不写入 OAuth 密钥、配对口令或用户会话凭据）。
type PublishLog struct {
	ID           string    `json:"id" gorm:"primaryKey;size:36"`
	TaskID       string    `json:"taskId" gorm:"size:36;not null;index:idx_pub_logs_task,priority:1"`
	TaskItemID   string    `json:"taskItemId,omitempty" gorm:"size:36;index"`
	UserID       string    `json:"userId" gorm:"size:36;not null;index"`
	WorkspaceID  string    `json:"workspaceId" gorm:"size:64;not null;index"`
	Platform     string    `json:"platform,omitempty" gorm:"size:32"`
	ActorType    string    `json:"actorType" gorm:"size:24;not null"`
	Action       string    `json:"action" gorm:"size:64;not null"`
	FromStatus   string    `json:"fromStatus,omitempty" gorm:"size:32"`
	ToStatus     string    `json:"toStatus,omitempty" gorm:"size:32"`
	Message      string    `json:"message" gorm:"size:1000"`
	MetadataJSON string    `json:"-" gorm:"type:text"`
	CreatedAt    time.Time `json:"createdAt" gorm:"index:idx_pub_logs_task,priority:2"`
}

func (PublishLog) TableName() string { return "publish_logs" }

// PublishMetric 授权采集或用户录入的真实作品运营数据。
// 未采集或平台不提供的字段必须保持 NULL（指针 nil），严禁使用 0 伪装采集成功。
type PublishMetric struct {
	ID             string    `json:"id" gorm:"primaryKey;size:36"`
	UserID         string    `json:"userId" gorm:"size:36;not null;index:idx_pub_metrics_scope,priority:1"`
	WorkspaceID    string    `json:"workspaceId" gorm:"size:64;not null;index:idx_pub_metrics_scope,priority:2"`
	TaskID         string    `json:"taskId,omitempty" gorm:"size:36;index"`
	TaskItemID     string    `json:"taskItemId,omitempty" gorm:"size:36;index"`
	AssetID        string    `json:"assetId,omitempty" gorm:"size:120;index"`
	AssetTitle     string    `json:"assetTitle,omitempty" gorm:"size:240"`
	SourceType     string    `json:"sourceType" gorm:"size:32;not null"`
	VideoSource    string    `json:"videoSource,omitempty" gorm:"size:40"`
	ProductName    string    `json:"productName,omitempty" gorm:"size:200"`
	Platform       string    `json:"platform" gorm:"size:32;not null;index"`
	AccountID      string    `json:"accountId,omitempty" gorm:"size:36;index"`
	ExternalPostID string    `json:"externalPostId,omitempty" gorm:"size:160"`
	PublishedURL   string    `json:"publishedUrl,omitempty" gorm:"size:500"`
	PublishedAt    *time.Time `json:"publishedAt,omitempty"`
	MetricDate     string    `json:"metricDate" gorm:"size:16;not null;index:idx_pub_metrics_scope,priority:3"`
	Views          *int64    `json:"views"`
	Likes          *int64    `json:"likes"`
	Comments       *int64    `json:"comments"`
	Favorites      *int64    `json:"favorites"`
	Shares         *int64    `json:"shares"`
	FollowerDelta  *int64    `json:"followerDelta"`
	ExtraJSON      string    `json:"-" gorm:"type:text"`
	CollectedAt    time.Time `json:"collectedAt" gorm:"not null"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

func (PublishMetric) TableName() string { return "publish_metrics" }

// MarketingFollowerSnapshot 各平台账号每日真实粉丝/关注者/订阅数快照。
// 支持浏览器助手读取创作者后台、平台趋势回填（backfill）、官方 API、CSV 导入或用户手工登记；
// 未采集字段保持 NULL（指针 nil），严禁无依据虚构涨粉数据。
type MarketingFollowerSnapshot struct {
	ID             string    `json:"id" gorm:"primaryKey;size:36"`
	UserID         string    `json:"userId" gorm:"size:36;not null;uniqueIndex:idx_mkt_followers_day,priority:1;index:idx_mkt_followers_scope,priority:1"`
	WorkspaceID    string    `json:"workspaceId" gorm:"size:64;not null;uniqueIndex:idx_mkt_followers_day,priority:2;index:idx_mkt_followers_scope,priority:2"`
	Platform       string    `json:"platform" gorm:"size:32;not null;uniqueIndex:idx_mkt_followers_day,priority:3;index"`
	AccountID      string    `json:"accountId" gorm:"size:36;not null;default:'';uniqueIndex:idx_mkt_followers_day,priority:4"`
	SnapshotDay    string    `json:"snapshotDay" gorm:"size:16;not null;uniqueIndex:idx_mkt_followers_day,priority:5;index:idx_mkt_followers_scope,priority:3"`
	TotalFollowers *int64    `json:"totalFollowers"`
	DailyNet       *int64    `json:"dailyNet"`
	DailyGain      *int64    `json:"dailyGain"`
	DailyLoss      *int64    `json:"dailyLoss"`
	Source         string    `json:"source" gorm:"size:32;not null"` // extension_live | extension_backfill | oauth_api | csv_import | manual_entry
	CollectedAt    time.Time `json:"collectedAt" gorm:"not null"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

func (MarketingFollowerSnapshot) TableName() string { return "marketing_follower_snapshots" }
