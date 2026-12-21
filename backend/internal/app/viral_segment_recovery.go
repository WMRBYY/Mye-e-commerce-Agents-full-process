package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"yingce/backend/internal/model"
)

type ViralSegmentRetry struct {
	ShotID         string `json:"shotId"`
	AttemptID      string `json:"attemptId"`
	Prompt         string `json:"prompt"`
	AllowCompleted bool   `json:"allowCompleted,omitempty"`
	Model          string `json:"model,omitempty"`
	LogicalModelID string `json:"logicalModelId,omitempty"`
	ChannelID      string `json:"channelId,omitempty"`
	ModelLabel     string `json:"modelLabel,omitempty"`
	Ratio          string `json:"ratio,omitempty"`
	Resolution     string `json:"resolution,omitempty"`
}

func (s *Service) resolveViralSegmentOverrideParams(userID string, base VideoReplicationParameters, input ViralSegmentRetry, shot VideoReplicationShot) (VideoReplicationParameters, int, error) {
	if strings.TrimSpace(input.Model) == "" && strings.TrimSpace(input.LogicalModelID) == "" {
		return base, shot.DurationSec, nil
	}
	override := base
	override.Model = strings.TrimSpace(input.Model)
	override.LogicalModelID = strings.TrimSpace(input.LogicalModelID)
	override.ChannelID = strings.TrimSpace(input.ChannelID)
	override.ModelLabel = strings.TrimSpace(input.ModelLabel)
	if r := strings.TrimSpace(input.Ratio); r != "" {
		override.Ratio = r
	}
	if res := strings.TrimSpace(input.Resolution); res != "" {
		override.Resolution = res
	}
	provider, err := s.resolveVideoReplicationProvider(userID, EcommerceAgentModelRef{
		LogicalModelID: override.LogicalModelID,
		ChannelID:      override.ChannelID,
		ModelKey:       override.Model,
	}, "video")
	if err != nil {
		return base, 0, err
	}
	item, err := s.repo.ChannelModelByKey(provider.ChannelID, providerChannelModelKey(provider))
	if err != nil {
		return base, 0, wrapViralModelUnavailable(err)
	}
	if !item.Enabled {
		return base, 0, BadAuthRequest("所选视频模型已停用，请切换其他可用视频模型")
	}
	profile := s.viralVideoProfile(provider)
	refMode, _, err := resolveViralExecutionMode(profile)
	if err != nil {
		return base, 0, err
	}
	override.Model = item.ModelKey
	override.ModelLabel = item.DisplayName
	override.ReferenceMode = refMode
	override.MaxReferenceTotal = videoModelReferenceTotalLimit(provider.InterfaceType, providerChannelModelKey(provider))
	seconds := shot.DurationSec
	if profile != nil {
		override.MaxReferenceImages = profile.References.MaxImages
		override.MaxReferenceAudios = profile.References.MaxAudios
		if len(profile.Ratios) > 0 && override.Ratio != "" && !videoRatioAllowed(profile.Ratios, override.Ratio) {
			override.Ratio = profile.DefaultRatio
			if !videoRatioAllowed(profile.Ratios, override.Ratio) {
				override.Ratio = profile.Ratios[0]
			}
		}
		if len(profile.Resolutions) > 0 && !isAutomaticVideoResolution(override.Resolution) && videoResolutionNameRequest(profile, override.Resolution) == "" {
			override.Resolution = profile.DefaultResolution
			if override.Resolution == "" {
				override.Resolution = profile.Resolutions[0]
			}
		}
		if !profile.GenerateAudio.Supported {
			override.GenerateAudio = profile.GenerateAudio.Default
		}
		allowed := viralAllowedSegmentSeconds(viralVideoSeconds(profile))
		override.ShotSeconds = allowed
		if len(allowed) > 0 && !containsInt(allowed, seconds) {
			picked := 0
			for _, v := range allowed {
				if v >= seconds {
					picked = v
					break
				}
			}
			if picked == 0 {
				picked = allowed[len(allowed)-1]
			}
			seconds = picked
		}
	}
	if err := s.videoReplicationModelAllowed(override); err != nil {
		return base, 0, err
	}
	return override, seconds, nil
}

type ViralCompletedSegment struct {
	Number     int    `json:"number"`
	ResourceID string `json:"resourceId"`
}

type ViralSegmentFailure struct {
	Number        int     `json:"number"`
	ShotID        string  `json:"shotId"`
	AttemptID     string  `json:"attemptId"`
	Prompt        string  `json:"prompt"`
	Reason        string  `json:"reason"`
	BillingStatus string  `json:"billingStatus"`
	RefundCredits float64 `json:"refundCredits,omitempty"`
	taskID        string
}

type ViralSegmentRecovery struct {
	Completed []ViralCompletedSegment `json:"completed"`
	Total     int                     `json:"total"`
	Failure   *ViralSegmentFailure    `json:"failure,omitempty"`
}

func (failure *ViralSegmentFailure) setBilling(order model.BillingOrder) {
	if order.Status == "" {
		failure.BillingStatus = "not_charged"
		return
	}
	failure.BillingStatus = string(order.Status)
	failure.RefundCredits = float64(order.RefundedAmountMicrocredits) / float64(CreditScale)
}

func viralSegmentFailureReason(raw string) string {
	message := strings.ToLower(raw)
	review := strings.Contains(message, "sensitive") || strings.Contains(message, "moderation") || strings.Contains(message, "safety")
	switch {
	case strings.Contains(message, "privacyinformation"), strings.Contains(message, "敏感真人"), strings.Contains(message, "真人形象"):
		return "portrait"
	case review && strings.Contains(message, "inputtext"), strings.Contains(message, "提示词未通过"):
		return "text_review"
	case review && strings.Contains(message, "inputimage"):
		return "image_review"
	case review && strings.Contains(message, "inputvideo"):
		return "video_review"
	case review && strings.Contains(message, "inputaudio"):
		return "audio_review"
	case review && strings.Contains(message, "outputvideo"):
		return "output_review"
	case strings.Contains(message, "安全审核"), strings.Contains(message, "安全检查"), strings.Contains(message, "content policy"), strings.Contains(message, "content_policy"), strings.Contains(message, "moderation"), strings.Contains(message, "sensitivecontent"):
		return "review"
	case strings.Contains(raw, "声明式协议已完成但没有返回"), strings.Contains(raw, "结果清单没有返回媒体地址"), strings.Contains(raw, "任务已完成但没有返回视频文件"):
		return "upstream_result_missing"
	case strings.Contains(message, "尾帧抽取失败"):
		return "tail_frame"
	case strings.Contains(message, "积分不足"):
		return "credits"
	case videoReplicationTransientSubmitError(message):
		return "temporary"
	default:
		return "unknown"
	}
}

func viralSegmentRecovery(project *model.VideoReplicationProject, plan *VideoReplicationPlan, storyboard *VideoReplicationStoryboard, runs []model.VideoReplicationShotRun) *ViralSegmentRecovery {
	if videoReplicationParameters(project).ViralSource == "" || plan == nil || plan.Strategy != VideoReplicationStrategySegmented || (plan.Continuity != viralContinuityTail && plan.Continuity != viralContinuityIndependent) || storyboard == nil || len(storyboard.Shots) == 0 {
		return nil
	}
	step := viralChainNext(*storyboard, runs)
	completed := step.index
	if step.complete {
		completed = len(storyboard.Shots)
	}
	chosen, _ := videoReplicationChosenRuns(runs)
	recovery := &ViralSegmentRecovery{Total: len(storyboard.Shots), Completed: make([]ViralCompletedSegment, 0, completed)}
	for index, shot := range storyboard.Shots[:completed] {
		recovery.Completed = append(recovery.Completed, ViralCompletedSegment{Number: index + 1, ResourceID: chosen[shot.ID].OutputResourceID})
	}
	if project.Status == model.VideoReplicationStatusFailed && !project.Paused && !step.complete {
		shot := storyboard.Shots[step.index]
		failure := &ViralSegmentFailure{Number: step.index + 1, ShotID: shot.ID, Prompt: shot.Prompt, Reason: viralSegmentFailureReason(firstNonEmpty(step.failure, project.Error, project.Stage))}
		if step.attempt != nil {
			failure.AttemptID, failure.taskID = step.attempt.ID, step.attempt.TaskID
			var params videoReplicationRunParameters
			_ = json.Unmarshal([]byte(step.attempt.ParametersJSON), &params)
			failure.Prompt = firstNonEmpty(params.RetryPrompt, failure.Prompt)
		}
		recovery.Failure = failure
	}
	return recovery
}

func (s *Service) retryViralSegment(project *model.VideoReplicationProject, input ViralSegmentRetry) (*VideoReplicationProjectView, error) {
	assets, err := s.repo.VideoReplicationAssets(project.UserID, project.ID)
	if err != nil {
		return nil, err
	}
	plan, err := requireConfirmedVideoReplicationPlan(project, assets...)
	if err != nil {
		return nil, err
	}
	material, err := s.viralSubmitMaterial(project)
	if err != nil {
		return nil, err
	}
	runs, err := s.repo.VideoReplicationRuns(project.UserID, project.ID)
	if err != nil {
		return nil, err
	}
	for _, run := range runs {
		if videoReplicationRunActive(run.Status) {
			return s.VideoReplicationProject(project.UserID, project.ID)
		}
	}
	if input.AllowCompleted && project.Status == model.VideoReplicationStatusCompleted {
		return s.retryCompletedDeviatedSegment(project, plan, material, runs, input)
	}
	recovery := viralSegmentRecovery(project, plan, material.storyboard, runs)
	if recovery == nil || recovery.Failure == nil || recovery.Failure.ShotID != input.ShotID || recovery.Failure.AttemptID != input.AttemptID {
		return nil, &AppError{Status: 409, Code: 409, Reason: "viral_segment_changed", Message: "当前片段已变化，请重新查看作品"}
	}
	step := viralChainNext(*material.storyboard, runs)
	shot := material.storyboard.Shots[step.index]
	prompt := strings.TrimSpace(input.Prompt)
	if prompt == "" || !viralPromptFits(prompt, step.prev != nil, len(material.references)+1, material.params, nil, "") {
		return nil, BadAuthRequest("请填写有效的片段提示词")
	}
	if recovery.Failure.Reason == "review" || strings.HasSuffix(recovery.Failure.Reason, "_review") || recovery.Failure.Reason == "portrait" {
		if prompt == strings.TrimSpace(recovery.Failure.Prompt) {
			return nil, BadAuthRequest("请先调整本段提示词再重试")
		}
	}
	// 当上游已完成生成、仅因网关结果字段差异（如 object 存放 MP4 URL）导致本地标记未完成时，
	// 用户未修改提示词点击找回/重试优先直接回查原上游任务并入库，无需浪费时间重新排队生成。
	if recovery.Failure.taskID != "" && prompt == strings.TrimSpace(recovery.Failure.Prompt) {
		if failedTask, tErr := s.repo.TaskForUser(project.UserID, recovery.Failure.taskID); tErr == nil && failedTask != nil &&
			failedTask.Status == model.TaskStatusFailed && strings.TrimSpace(failedTask.ProviderRequestID) != "" &&
			(recovery.Failure.Reason == "upstream_result_missing" || strings.Contains(failedTask.Error, "声明式协议已完成但没有返回") || strings.Contains(failedTask.Error, "结果清单没有返回媒体地址")) {
			if qRes, qErr := s.QueryFailedVideoTask(context.Background(), project.UserID, failedTask.ID); qErr == nil && qRes != nil && qRes.Recovered {
				_ = s.repo.UpdateVideoReplicationProject(project.UserID, project.ID, map[string]any{
					"status":   model.VideoReplicationStatusGenerating,
					"stage":    "已找回本段视频，正在继续后续片段",
					"error":    "",
					"progress": max(1, (step.index+1)*100/max(1, recovery.Total)),
				})
				return s.VideoReplicationProject(project.UserID, project.ID)
			}
		}
	}
	attemptID := input.AttemptID
	if attemptID == "" && step.prev != nil {
		attemptID = step.prev.ID
	}
	// Two tabs retrying the same failed attempt reserve the same run, even with different edits.
	key := "viral-resume-" + firstNonEmpty(attemptID, "root")
	if used, err := s.repo.VideoReplicationKeyUsed(project.ID, key); err != nil {
		return nil, err
	} else if used {
		return s.VideoReplicationProject(project.UserID, project.ID)
	}
	wantChain := shot.ChainFromPrev || (plan.Continuity == viralContinuityTail && shot.SceneName == "" && shot.ProductionMode == "")
	var prevRun *model.VideoReplicationShotRun
	if step.index == 0 || wantChain {
		prevRun = step.prev
	}
	overrideParams, overrideSec, err := s.resolveViralSegmentOverrideParams(project.UserID, material.params, input, shot)
	if err != nil {
		return nil, err
	}
	var overridePtr *VideoReplicationParameters
	if strings.TrimSpace(input.Model) != "" || strings.TrimSpace(input.LogicalModelID) != "" {
		overridePtr = &overrideParams
	}
	target := viralTarget{shotID: shot.ID, prompt: prompt, seconds: overrideSec, index: step.index, tail: prevRun, retryPrompt: prompt, allowRefVideo: shot.AllowRefVideo, chainFromPrev: wantChain, storyboardShot: shot, overrideParams: overridePtr}
	submitted, failure, err := s.submitViralTarget(project, plan, material, target, key, "")
	if err != nil || failure != "" {
		if err != nil {
			if used, _ := s.repo.VideoReplicationKeyUsed(project.ID, key); used {
				return s.VideoReplicationProject(project.UserID, project.ID)
			}
			return nil, err
		}
		values := map[string]any{"status": model.VideoReplicationStatusFailed, "stage": "片段提交失败", "error": clipText(failure, 600)}
		if err := s.repo.UpdateVideoReplicationProject(project.UserID, project.ID, values); err != nil {
			return nil, err
		}
		return s.VideoReplicationProject(project.UserID, project.ID)
	}
	if submitted {
		if err := s.repo.UpdateVideoReplicationProject(project.UserID, project.ID, map[string]any{"status": model.VideoReplicationStatusGenerating, "stage": "正在提交生成任务", "error": "", "progress": step.index * 100 / recovery.Total}); err != nil {
			return nil, err
		}
	}
	return s.VideoReplicationProject(project.UserID, project.ID)
}

// retryCompletedDeviatedSegment lets a user explicitly authorize a single-segment
// re-render on a completed output whose QC status is "deviated". Independent
// downstream segments (ChainFromPrev == false) are strictly preserved and never
// re-billed; only strictly contiguous chained downstream segments are unselected.
func (s *Service) retryCompletedDeviatedSegment(
	project *model.VideoReplicationProject,
	plan *VideoReplicationPlan,
	material *viralMaterial,
	runs []model.VideoReplicationShotRun,
	input ViralSegmentRetry,
) (*VideoReplicationProjectView, error) {
	outputs, err := s.repo.VideoReplicationOutputs(project.UserID, project.ID)
	if err != nil {
		return nil, err
	}
	var latest *model.VideoReplicationOutput
	for i := range outputs {
		if outputs[i].Status != "succeeded" {
			continue
		}
		if latest == nil || outputs[i].CreatedAt.After(latest.CreatedAt) {
			latest = &outputs[i]
		}
	}
	if latest == nil {
		return nil, BadAuthRequest("未找到可核对的已完成成片")
	}
	var quality VideoReplicationQuality
	modelOverrideRequested := strings.TrimSpace(input.Model) != "" || strings.TrimSpace(input.LogicalModelID) != ""
	if !modelOverrideRequested {
		if err := json.Unmarshal([]byte(latest.QualityJSON), &quality); err != nil || quality.Creative == nil || quality.Creative.Status != "deviated" {
			return nil, BadAuthRequest("仅当成片核对发现偏差时才支持局部修正重做")
		}
	}
	shots := material.storyboard.Shots
	targetIdx := -1
	targetShotID := strings.TrimSpace(input.ShotID)
	for i, sh := range shots {
		if sh.ID == targetShotID || (plan.Strategy == VideoReplicationStrategyNative && targetShotID == videoReplicationNativeShotID && i == 0) {
			targetIdx = i
			targetShotID = sh.ID
			break
		}
	}
	if targetIdx < 0 {
		return nil, &AppError{Status: 404, Code: 404, Reason: "viral_shot_not_found", Message: "未找到指定的视频片段"}
	}
	shot := shots[targetIdx]
	runShotID := targetShotID
	if plan.Strategy == VideoReplicationStrategyNative {
		runShotID = videoReplicationNativeShotID
	}
	prompt := strings.TrimSpace(input.Prompt)
	if prompt == "" {
		prompt = strings.TrimSpace(shot.Prompt)
	}
	if shot.ProductionMode != ProductionModeRealClipBgReplace {
		if prompt == "" || !viralPromptFits(prompt, targetIdx > 0 && shot.ChainFromPrev, len(material.references)+1, material.params, nil, "") {
			return nil, BadAuthRequest("请填写有效的片段提示词")
		}
	}
	key := "viral-fix-" + firstNonEmpty(strings.TrimSpace(input.AttemptID), runShotID)
	if used, err := s.repo.VideoReplicationKeyUsed(project.ID, key); err != nil {
		return nil, err
	} else if used {
		return s.VideoReplicationProject(project.UserID, project.ID)
	}

	// Invalidate ONLY the target shot and strictly contiguous chained downstream shots.
	invalidated := map[string]bool{runShotID: true}
	for j := targetIdx + 1; j < len(shots); j++ {
		if !shots[j].ChainFromPrev {
			break
		}
		invalidated[shots[j].ID] = true
	}
	for _, r := range runs {
		if r.Selected && invalidated[r.ShotID] {
			_ = s.repo.UpdateVideoReplicationRun(r.ID, map[string]any{"selected": false})
		}
	}
	if prompt != shot.Prompt {
		shots[targetIdx].Prompt = prompt
		material.storyboard.Shots = shots
		if rawSB, mErr := json.Marshal(material.storyboard); mErr == nil {
			_ = s.repo.UpdateVideoReplicationProject(project.UserID, project.ID, map[string]any{"storyboard_json": string(rawSB)})
		}
	}

	var prevRun *model.VideoReplicationShotRun
	if targetIdx > 0 && shot.ChainFromPrev {
		chosen, _ := videoReplicationChosenRuns(runs)
		if prev, ok := chosen[shots[targetIdx-1].ID]; ok {
			pCopy := prev
			prevRun = &pCopy
		}
	}
	overrideParams, overrideSec, err := s.resolveViralSegmentOverrideParams(project.UserID, material.params, input, shot)
	if err != nil {
		return nil, err
	}
	var overridePtr *VideoReplicationParameters
	if modelOverrideRequested {
		overridePtr = &overrideParams
	}
	target := viralTarget{
		shotID: runShotID, prompt: prompt, seconds: overrideSec, index: targetIdx,
		tail: prevRun, retryPrompt: prompt,
		allowRefVideo: shot.AllowRefVideo, chainFromPrev: shot.ChainFromPrev, storyboardShot: shot,
		overrideParams: overridePtr,
	}
	submitted, failure, err := s.submitViralTarget(project, plan, material, target, key, "")
	if err != nil || failure != "" {
		if err != nil {
			if used, _ := s.repo.VideoReplicationKeyUsed(project.ID, key); used {
				return s.VideoReplicationProject(project.UserID, project.ID)
			}
			return nil, err
		}
		return nil, BadAuthRequest(clipText(failure, 600))
	}
	if submitted {
		if err := s.repo.UpdateVideoReplicationProject(project.UserID, project.ID, map[string]any{
			"status":   model.VideoReplicationStatusGenerating,
			"stage":    fmt.Sprintf("正在局部修正第 %d 段", targetIdx+1),
			"error":    "",
			"progress": targetIdx * 100 / max(1, len(shots)),
			"paused":   false,
		}); err != nil {
			return nil, err
		}
	}
	return s.VideoReplicationProject(project.UserID, project.ID)
}
