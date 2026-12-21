package service

import "yingce/backend/internal/app"

const (
	MarketingExtensionCurrentVersion = app.MarketingExtensionCurrentVersion
	MarketingExtensionMinVersion     = app.MarketingExtensionMinVersion
)

var (
	MarketingExtensionReleaseHighlights = app.MarketingExtensionReleaseHighlights
	IsMarketingExtensionUpdateAvailable = app.IsMarketingExtensionUpdateAvailable
)

type (
	MarketingAssetQuery               = app.MarketingAssetQuery
	MarketingVideoAsset               = app.MarketingVideoAsset
	MarketingPlatformCapabilities     = app.MarketingPlatformCapabilities
	MarketingCoverRequest             = app.MarketingCoverRequest
	MarketingCoverResponse            = app.MarketingCoverResponse
	MarketingCopywritingRequest       = app.MarketingCopywritingRequest
	MarketingCopywritingResponse      = app.MarketingCopywritingResponse
	MarketingDevicePairingTicket      = app.MarketingDevicePairingTicket
	MarketingDeviceConfirmRequest     = app.MarketingDeviceConfirmRequest
	MarketingDeviceConfirmResponse    = app.MarketingDeviceConfirmResponse
	MarketingDeviceView               = app.MarketingDeviceView
	MarketingConnectAccountRequest    = app.MarketingConnectAccountRequest
	MarketingAccountCheckReport       = app.MarketingAccountCheckReport
	MarketingAccountView              = app.MarketingAccountView
	MarketingDraftSaveRequest         = app.MarketingDraftSaveRequest
	MarketingDraftView                = app.MarketingDraftView
	CreateMarketingPublishTaskRequest = app.CreateMarketingPublishTaskRequest
	PublishTaskQueryInput             = app.PublishTaskQueryInput
	PublishTaskView                   = app.PublishTaskView
	PublishTaskItemView               = app.PublishTaskItemView
	RetryMarketingTaskItemRequest     = app.RetryMarketingTaskItemRequest
	VerifyTaskItemManualRequest       = app.VerifyTaskItemManualRequest
	DeviceClaimedTaskPayload          = app.DeviceClaimedTaskPayload
	DeviceTaskStatusCallbackRequest   = app.DeviceTaskStatusCallbackRequest
	MarketingCalendarResponse         = app.MarketingCalendarResponse
	RecordMarketingMetricInput        = app.RecordMarketingMetricInput
	MarketingAnalyticsQuery           = app.MarketingAnalyticsQuery
	MarketingAnalyticsOverview        = app.MarketingAnalyticsOverview
	ParseMarketingWorkLinkRequest     = app.ParseMarketingWorkLinkRequest
	ParseMarketingWorkLinkResponse    = app.ParseMarketingWorkLinkResponse
	MarketingAIReviewRequest          = app.MarketingAIReviewRequest
	MarketingAIReviewResponse         = app.MarketingAIReviewResponse
	FollowerHistoryDayInput           = app.FollowerHistoryDayInput
	RecordMarketingFollowerInput      = app.RecordMarketingFollowerInput
	MarketingDashboardOverview        = app.MarketingDashboardOverview
	MarketingWorkRefreshItem          = app.MarketingWorkRefreshItem
	MarketingWorkRefreshResult        = app.MarketingWorkRefreshResult
	MarketingCustomAPIConfig          = app.MarketingCustomAPIConfig
	MarketingTextStageSetting         = app.MarketingTextStageSetting
	MarketingCoverStageSetting        = app.MarketingCoverStageSetting
	MarketingWorkbenchSetting         = app.MarketingWorkbenchSetting
	MarketingWorkbenchReadiness       = app.MarketingWorkbenchReadiness
	MarketingWorkbenchAdminStatus     = app.MarketingWorkbenchAdminStatus
	MarketingWorkbenchTestRequest     = app.MarketingWorkbenchTestRequest
	MarketingWorkbenchTestResult      = app.MarketingWorkbenchTestResult
	MarketingWorkbenchPublicConfig    = app.MarketingWorkbenchPublicConfig
)
