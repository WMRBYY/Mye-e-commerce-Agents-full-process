package service

import "yingce/backend/internal/app"

type (
	VideoReplicationIdentificationInput = app.VideoReplicationIdentificationInput
	VideoTargetTrackingInput            = app.VideoTargetTrackingInput
	VideoTargetPrompt                   = app.VideoTargetPrompt
	ViralReferenceScript                = app.ViralReferenceScript
	ViralStoryEdit                      = app.ViralStoryEdit
	ViralStoryCreativeSettings          = app.ViralStoryCreativeSettings
	ViralOpeningCandidate               = app.ViralOpeningCandidate
	ViralOpeningGenerateInput           = app.ViralOpeningGenerateInput
	ViralOpeningRewriteInput            = app.ViralOpeningRewriteInput
	ViralOpeningCustomInput             = app.ViralOpeningCustomInput
	ViralOpeningEditInput               = app.ViralOpeningEditInput
	ViralOpeningSelectInput             = app.ViralOpeningSelectInput
	ViralOpeningHistoryView             = app.ViralOpeningHistoryView
	ViralStoryGenerateInput             = app.ViralStoryGenerateInput
	ViralStoryOptimizeInput             = app.ViralStoryOptimizeInput
	ViralStoryRepairInput               = app.ViralStoryRepairInput
	ViralScript                         = app.ViralScript
	ViralGenerateInput                  = app.ViralGenerateInput
	ViralReferenceContextInput          = app.ViralReferenceContextInput
	VideoReplicationProjectInput        = app.VideoReplicationProjectInput
	VideoReplicationAssetInput          = app.VideoReplicationAssetInput
	VideoReplicationReorderInput        = app.VideoReplicationReorderInput
	VideoReplicationStoryboard          = app.VideoReplicationStoryboard
	VideoReplicationGenerateInput       = app.VideoReplicationGenerateInput
	VideoReplicationComposeInput        = app.VideoReplicationComposeInput
	VideoStitchClipInput                = app.VideoStitchClipInput
	VideoStitchInput                    = app.VideoStitchInput
	VideoReplicationPlanInput           = app.VideoReplicationPlanInput
	VideoReplicationStartInput          = app.VideoReplicationStartInput
	VideoReplicationSetting             = app.VideoReplicationSetting
	VideoReplicationVoiceCast           = app.VideoReplicationVoiceCast
	VideoReplicationVoicePreviewInput   = app.VideoReplicationVoicePreviewInput
	VideoReplicationLinkInput           = app.VideoReplicationLinkInput
	ReferenceClipInput                  = app.ReferenceClipInput
	VideoLinkSource                     = app.VideoLinkSource
	VideoLinkEvent                      = app.VideoLinkEvent
	VideoLinkImportResult               = app.VideoLinkImportResult
	VideoLinkImportError                = app.VideoLinkImportError
)

// VideoLinkErrorView 把链接导入错误转成 SSE 错误事件，内部错误不透出原文。
var VideoLinkErrorView = app.VideoLinkErrorView
