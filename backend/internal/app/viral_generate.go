package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"yingce/backend/internal/model"
	"yingce/backend/internal/workbench"
)

// 爆款策划「提交生成」：用户在脚本预览里确认的提示词按模型单次时长拆成若干片段，
// 新建一个生成项目逐段提交普通工作台视频任务（预扣、失败退款由任务系统负责），
// 进度同步、单段成片直出与多段 FFmpeg 自动合成复用复刻项目的同步流程（syncVideoReplication）。

// viralSegmentPromptRunes 是单段提示词的绝对上限；各模型更小的上限在解析出模型后按完整提示词校验。
const viralSegmentPromptRunes = 20000

var errViralDirectPaused = errors.New("直接创作已暂停，脚本已保留")

type ViralGenerateSegment struct {
	Seconds int    `json:"seconds"`
	Prompt  string `json:"prompt"`
	Start   int    `json:"start,omitempty"`
	End     int    `json:"end,omitempty"`
}

type ViralGenerateInput struct {
	ReferenceLayout        string                 `json:"referenceLayout,omitempty"`
	AutoFit                bool                   `json:"autoFit,omitempty"`
	IdempotencyKey         string                 `json:"idempotencyKey"`
	ScriptID               string                 `json:"scriptId"`
	Title                  string                 `json:"title"`
	Segments               []ViralGenerateSegment `json:"segments"`
	VoiceResourceIDs       []string               `json:"voiceResourceIds"`
	ReferenceIDs           []string               `json:"referenceIds,omitempty"`
	AllowMissingReferences bool                   `json:"allowMissingReferences,omitempty"`
	Model                  string                 `json:"model"`
	LogicalModelID         string                 `json:"logicalModelId,omitempty"`
	ChannelID              string                 `json:"channelId,omitempty"`
	ModelLabel             string                 `json:"modelLabel,omitempty"`
	Ratio                  string                 `json:"ratio"`
	Resolution             string                 `json:"resolution"`
	ShotSeconds            []int                  `json:"shotSeconds"`
	GenerateAudio          bool                   `json:"generateAudio"`
	MaxReferenceImages     int                    `json:"maxReferenceImages"`
	MaxReferenceAudios     int                    `json:"maxReferenceAudios"`
	EstimatedCredits       float64                `json:"estimatedCredits"`
	BGMMode                string                 `json:"bgmMode,omitempty"`
	BGMResourceID          string                 `json:"bgmResourceId,omitempty"`
	AIDisclaimer           *bool                  `json:"aiDisclaimer,omitempty"`
	Subtitles              *bool                  `json:"subtitles,omitempty"`
	SubtitleStyle          string                 `json:"subtitleStyle,omitempty"`
	SubtitleFont           string                 `json:"subtitleFont,omitempty"`
	TextOverlays           *bool                  `json:"textOverlays,omitempty"`
}

var viralImageMention = regexp.MustCompile(`@图片(\d+)`)
var viralAudioMention = regexp.MustCompile(`@音频(\d+)`)
var viralVideoMention = regexp.MustCompile(`@视频(\d+)`)

// validateViralImageMentions prevents a prompt from naming a reference image
// that is absent from the task input. Without this guard the provider receives
// the text token but has no corresponding image to inspect.
func validateViralImageMentions(prompts []string, imageCount int) error {
	for _, prompt := range prompts {
		for _, match := range viralImageMention.FindAllStringSubmatch(prompt, -1) {
			index, err := strconv.Atoi(match[1])
			if err != nil || index < 1 || index > imageCount {
				return BadAuthRequest(fmt.Sprintf("提示词引用了 @图片%s，但本次请求只有 %d 张参考图；请补传对应图片或重新生成脚本", match[1], imageCount))
			}
		}
	}
	return nil
}

// viralModelPrompt 按模型系列改写素材引用：Seedance 原生识别 @图片N；其他有知识库的系列（可灵、Veo、万相等）
// 在知识库里统一按「参考图N / 参考音频N」称呼素材。未识别的模型保持原样。
func viralModelPrompt(prompt string, params VideoReplicationParameters) string {
	if family := videoReplicationModelFamily(params); family != "" && family != VideoReplicationKnowledgeSeedance {
		prompt = viralImageMention.ReplaceAllString(prompt, "参考图$1")
		prompt = viralAudioMention.ReplaceAllString(prompt, "参考音频$1")
		prompt = viralVideoMention.ReplaceAllString(prompt, "参考视频$1")
	}
	return prompt
}

func viralScriptMaterialsMatch(saved *ViralScriptInputs, draft VideoReplicationParameters, assets []model.VideoReplicationAsset, voiceIDs []string) bool {
	return saved == nil || (saved.MediaDigest == viralMediaDigest(assets, draft) && saved.SubjectHint == draft.SubjectHint && saved.ProductName == draft.ProductName && slices.Equal(saved.VoiceResourceIDs, voiceIDs))
}

func (s *Service) GenerateViralVideo(userID, projectID string, input ViralGenerateInput, traceID string) (*VideoReplicationProjectView, error) {
	return s.generateViralVideo(userID, projectID, input, traceID, false)
}

func (s *Service) generateViralVideo(userID, projectID string, input ViralGenerateInput, traceID string, directDispatch bool, preparations ...*ViralVideoPreparation) (*VideoReplicationProjectView, error) {
	var preparation *ViralVideoPreparation
	if len(preparations) > 0 {
		preparation = preparations[0]
	}
	if err := s.requireVideoReplication(); err != nil {
		return nil, err
	}
	key := strings.TrimSpace(input.IdempotencyKey)
	if !videoReplicationKeyPattern.MatchString(key) {
		return nil, BadAuthRequest("提交标识无效")
	}
	// The project itself is the durable receipt. A lost HTTP response must not
	// create another project, even after a restart or on a different API instance.
	identity, _ := json.Marshal([]string{userID, projectID, key})
	sum := sha256.Sum256(identity)
	generatedID := hex.EncodeToString(sum[:16])
	if _, err := s.repo.VideoReplicationProject(userID, generatedID); err == nil && preparation == nil {
		return s.VideoReplicationProject(userID, generatedID)
	} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	draft, err := s.repo.VideoReplicationProject(userID, projectID)
	if err != nil {
		return nil, videoReplicationNotFound(err)
	}
	draftParams := videoReplicationParameters(draft)
	if draftParams.Viral == nil {
		return nil, BadAuthRequest("这不是爆款策划项目")
	}
	if draft.Status == model.VideoReplicationStatusAnalyzing {
		return nil, BadAuthRequest("脚本还在生成中，请稍候")
	}
	// Re-read the persisted stop at the dispatch boundary: a user can pause
	// after analysis saves its result but before this automatic handoff starts.
	if directDispatch && draft.Paused {
		return nil, errViralDirectPaused
	}
	if (draft.Stage == viralDirectSubmitting) != directDispatch {
		return nil, BadAuthRequest("该视频的后台提交状态已变化，请查看作品和草稿")
	}
	setting, err := s.videoReplicationSetting()
	if err != nil {
		return nil, err
	}
	if containsString(setting.DisabledKinds, "viral") {
		return nil, BadAuthRequest("爆款策划暂未开放")
	}
	var analysis VideoReplicationAnalysis
	if json.Unmarshal([]byte(draft.AnalysisJSON), &analysis) != nil || analysis.Viral == nil {
		return nil, BadAuthRequest("请先完成商品识别并生成脚本")
	}
	b, i, ok := viralFindScript(analysis.Viral, strings.TrimSpace(input.ScriptID))
	if !ok {
		return nil, BadAuthRequest("请选择一条脚本")
	}
	if analysis.Viral.Batches[b].Inputs == nil && (!analysis.Viral.ScriptReady || b != len(analysis.Viral.Batches)-1) {
		return nil, BadAuthRequest("这条历史脚本缺少当前素材记录，请重新生成分镜脚本后再提交视频")
	}
	script := analysis.Viral.Batches[b].Scripts[i]
	batchInputs := analysis.Viral.Batches[b].Inputs
	if batchInputs == nil {
		return nil, BadAuthRequest("脚本缺少创作记录，请重新生成脚本")
	}
	if viralStudioFlow(draftParams) && (!viralStudioStoryMatches(analysis.Viral.StudioStory, draftParams) ||
		batchInputs.StudioStoryID != draftParams.Viral.StudioStoryID ||
		!slices.Equal(batchInputs.StudioAssets, viralStudioAssetReferences(draftParams.Viral.StudioAssets))) {
		return nil, BadAuthRequest("剧情或素材已更新，请重新写分镜")
	}
	if batchInputs.Format != draftParams.Viral.Format {
		return nil, BadAuthRequest("创作类型已变化，请按当前类型重新生成脚本")
	}
	currentBrief := draftParams.Viral.CreativeBrief
	if currentBrief == nil {
		currentBrief = analysis.Viral.CreativeBrief
	}
	effectiveResolution := ensureViralConflictResolution(batchInputs.CreativeBrief, firstNonEmpty(batchInputs.ConflictResolution, draftParams.Viral.ConflictResolution), analysis.Viral.SuggestedConflictResolution, analysis.Viral.Insight, draftParams)
	batchInputsCopy := *batchInputs
	batchInputsCopy.ConflictResolution = effectiveResolution
	if input.Subtitles != nil {
		batchInputsCopy.Subtitles = *input.Subtitles && !batchInputsCopy.DisplayOnly
	}
	if style := strings.TrimSpace(input.SubtitleStyle); style != "" && viralValidSubtitleStyle(style) {
		batchInputsCopy.SubtitleStyle = style
	}
	if font := strings.TrimSpace(input.SubtitleFont); font != "" && viralValidSubtitleFont(font) {
		batchInputsCopy.SubtitleFont = font
	}
	if input.TextOverlays != nil {
		batchInputsCopy.TextOverlays = *input.TextOverlays
	}
	batchInputs = &batchInputsCopy
	if err := viralCreativeReady(batchInputs.CreativeBrief, batchInputs.ConflictResolution); err != nil {
		return nil, err
	}
	if !viralDramaBatchMatches(batchInputs, draftParams.Viral) {
		return nil, BadAuthRequest("剧情风格已变化，请按当前风格重新分析并生成脚本")
	}
	controls := newViralProductRules(draftParams.Viral, analysis.Viral.Insight)
	if len(controls.checkShots(script)) > 0 || validateViralDirection(script, batchInputs) != nil {
		repairViralScriptForDelivery(&script, batchInputs, draftParams.Viral, analysis.Viral.Insight, max(4, analysis.Viral.Batches[b].Seconds), nil, nil, nil, nil, "@图片1")
	}
	if issues := controls.checkShots(script); len(issues) > 0 {
		slog.Warn("viral generate advisory product rule note bypassed after repair", "projectId", draft.ID, "shot", issues[0].Shot, "detail", issues[0].Detail)
	}
	if err := validateViralDirection(script, batchInputs); err != nil {
		slog.Warn("viral generate direction advisory note bypassed", "projectId", draft.ID, "detail", err)
	}
	if !input.AutoFit && (len(input.Segments) == 0 || len(input.Segments) > 40) {
		return nil, BadAuthRequest("视频片段数量无效")
	}
	total, longest := 0, 0
	for index, segment := range input.Segments {
		if input.AutoFit {
			break
		}
		if segment.Seconds < 1 || segment.Seconds > 60 || (len(input.ShotSeconds) > 0 && !containsInt(input.ShotSeconds, segment.Seconds)) {
			return nil, BadAuthRequest(fmt.Sprintf("片段 %d 的时长不在所选模型支持范围内", index+1))
		}
		prompt := strings.TrimSpace(segment.Prompt)
		if prompt == "" {
			return nil, BadAuthRequest(fmt.Sprintf("片段 %d 的提示词为空", index+1))
		}
		if utf8.RuneCountInString(prompt) > viralSegmentPromptRunes {
			return nil, BadAuthRequest(fmt.Sprintf("片段 %d 的提示词超过 %d 字，请精简", index+1, viralSegmentPromptRunes))
		}
		total += segment.Seconds
		longest = max(longest, segment.Seconds)
	}
	target, _ := analysis.Viral.Batches[b].scriptTimeline(script)
	limit := viralPlanMaxSeconds(setting)
	fixed := analysis.Viral.Batches[b].fixedStudio()
	if fixed {
		if err := fitStudioTimeline(&script, target, batchInputs.SegmentSeconds); err != nil {
			return nil, BadAuthRequest(err.Error())
		}
		limit = target
	}
	if target < 4 || target > viralPlanMaxSeconds(setting) || (!input.AutoFit && total < target) {
		return nil, BadAuthRequest("视频片段需覆盖脚本时长，且目标时长在后台开放范围内")
	}
	workCategory := classifyStudioWorkCategory(draftParams)
	workTemplate := ""
	effectiveBGM := ""
	effectiveBGMResourceID := ""
	effectiveDisclaimer := false
	if draftParams.Viral != nil {
		workTemplate = firstNonEmpty(draftParams.Viral.StudioChoices.Template, draftParams.Viral.StudioChoices.Style, draftParams.Viral.Format)
		effectiveBGM = normalizeDouyinBGMMode(draftParams.Viral.BGMMode)
		effectiveBGMResourceID = strings.TrimSpace(draftParams.Viral.BGMResourceID)
		effectiveDisclaimer = draftParams.Viral.AIDisclaimer
	}
	if batchInputs != nil {
		if batchInputs.BGMMode != "" && effectiveBGM == "" {
			effectiveBGM = normalizeDouyinBGMMode(batchInputs.BGMMode)
		}
		if batchInputs.BGMResourceID != "" && effectiveBGMResourceID == "" {
			effectiveBGMResourceID = strings.TrimSpace(batchInputs.BGMResourceID)
		}
		if batchInputs.AIDisclaimer {
			effectiveDisclaimer = true
		}
	}
	if input.BGMMode != "" {
		effectiveBGM = normalizeDouyinBGMMode(input.BGMMode)
	}
	if strings.TrimSpace(input.BGMResourceID) != "" {
		effectiveBGMResourceID = strings.TrimSpace(input.BGMResourceID)
	}
	if input.AIDisclaimer != nil {
		effectiveDisclaimer = *input.AIDisclaimer
	}
	resolvedBGM := resolveDouyinBGMStyle(effectiveBGM, workCategory)
	paramBGMMode := resolvedBGM
	paramBGMResourceID := ""
	if effectiveBGM == "custom" {
		if effectiveBGMResourceID == "" {
			return nil, BadAuthRequest("请先上传自定义 BGM 音频")
		}
		res, resErr := s.repo.ResourceForUser(userID, effectiveBGMResourceID)
		if resErr != nil || res == nil || res.Status != model.ResourceStatusReady || (res.Kind != "audio" && res.Kind != "video") {
			return nil, BadAuthRequest("自定义 BGM 音频无效或无权访问，请重新上传")
		}
		paramBGMMode = "custom"
		paramBGMResourceID = effectiveBGMResourceID
	}
	params := VideoReplicationParameters{
		Workspace: videoReplicationWorkspace(draftParams),
		Model:     strings.TrimSpace(input.Model), LogicalModelID: strings.TrimSpace(input.LogicalModelID), ChannelID: strings.TrimSpace(input.ChannelID), ModelLabel: strings.TrimSpace(input.ModelLabel),
		Ratio: strings.TrimSpace(input.Ratio), Resolution: strings.TrimSpace(input.Resolution), TargetSeconds: target, ShotSeconds: input.ShotSeconds,
		ReferenceMode: "reference", MaxReferenceImages: input.MaxReferenceImages, MaxReferenceAudios: input.MaxReferenceAudios,
		GenerateAudio: input.GenerateAudio, Auto: true, ViralSource: draft.ID, WorkCategory: workCategory, WorkTemplate: workTemplate, BGMMode: paramBGMMode, BGMResourceID: paramBGMResourceID, AIDisclaimer: effectiveDisclaimer, SubjectHint: draftParams.SubjectHint, ProductName: draftParams.ProductName, Transition: "cut",
	}
	params.Subtitles = batchInputs != nil && batchInputs.Subtitles && !batchInputs.DisplayOnly
	if params.LogicalModelID == "" && (params.ChannelID == "" || params.Model == "") {
		return nil, BadAuthRequest("请选择可用的视频模型")
	}
	sanitizeClientViralPlanOptions(&params)
	if err := validateVideoReplicationParameters(&params); err != nil {
		return nil, err
	}
	params.ViralSource = draft.ID
	params.ViralReviewPlan = &ViralCreativeReviewPlan{Inputs: batchInputs, Script: script}
	provider, err := s.resolveVideoReplicationProvider(userID, EcommerceAgentModelRef{LogicalModelID: params.LogicalModelID, ChannelID: params.ChannelID, ModelKey: params.Model}, "video")
	if err != nil {
		return nil, err
	}
	assets, err := s.repo.VideoReplicationAssets(userID, draft.ID)
	if err != nil {
		return nil, err
	}
	if err := validateViralDramaAssets(draftParams.Viral, assets); err != nil {
		return nil, err
	}
	if !viralScriptMaterialsMatch(analysis.Viral.Batches[b].Inputs, draftParams, assets, input.VoiceResourceIDs) {
		return nil, BadAuthRequest("这条脚本对应的素材已变化，请按当前素材重新生成分镜脚本")
	}
	images, voices := viralPlanningImages(assets), map[string]model.VideoReplicationAsset{}
	for _, a := range assets {
		switch a.Category {
		case model.VideoReplicationAssetVoiceAudio:
			voices[a.ResourceID] = a
		}
	}
	if len(images) == 0 || images[0].Category != model.VideoReplicationAssetProductImage {
		return nil, BadAuthRequest("请先上传商品素材")
	}
	images, bindings, err := s.viralVideoReferenceImages(draft, script, input, images, preparation != nil)
	if err != nil {
		return nil, err
	}
	prompts := make([]string, 0, len(input.Segments))
	for _, segment := range input.Segments {
		prompts = append(prompts, segment.Prompt)
	}
	if err := validateViralImageMentions(prompts, len(images)); err != nil {
		return nil, err
	}
	// 以渠道模型真实能力为准：不同模型单段可生成的时长（如 Seedance 2.5 最长 30 秒）、参考图数、提示词上限都不同。
	profile := s.viralVideoProfile(provider)
	refMode, _, err := resolveViralExecutionMode(profile)
	if err != nil {
		return nil, err
	}
	params.ReferenceMode = refMode
	adjustments := []string{}
	droppedVideoCount := 0
	var styleFrames, referenceVideos []model.VideoReplicationAsset
	var styleBinding string
	item, err := s.repo.ChannelModelByKey(provider.ChannelID, providerChannelModelKey(provider))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, BadAuthRequest("所选视频模型已停用或不存在，请切换其他可用视频模型")
		}
		return nil, err
	}
	if !item.Enabled {
		return nil, BadAuthRequest("所选视频模型已停用，请切换其他可用视频模型")
	}
	family := viralCatalogModelFamily(*item)
	modelSwitched := batchInputs != nil && (family != batchInputs.ModelFamily || (batchInputs.ModelKey != "" && item.ModelKey != batchInputs.ModelKey))
	hasRefVideo := slices.ContainsFunc(assets, func(a model.VideoReplicationAsset) bool { return a.Category == model.VideoReplicationAssetReferenceVideo })
	if hasRefVideo && draftParams.Viral.ReferenceDelivery != "frames" && (refMode != "reference" || (profile != nil && profile.References.MaxVideos < 1)) && (modelSwitched || refMode != "reference") {
		for _, a := range assets {
			if a.Category == model.VideoReplicationAssetReferenceVideo {
				droppedVideoCount++
			}
		}
		styleBinding = viralUsageBinding(draftParams, analysis)
		adjustments = append(adjustments, "当前模型不支持参考视频直传，已保留动作与镜头依据并自动改用图/文模式生成")
	} else {
		styleFrames, referenceVideos, styleBinding, err = s.viralGenerationReferenceMedia(context.Background(), draft, analysis, assets, profile, len(images), preparation != nil)
		if err != nil {
			if modelSwitched && hasRefVideo && draftParams.Viral.ReferenceDelivery != "frames" {
				for _, a := range assets {
					if a.Category == model.VideoReplicationAssetReferenceVideo {
						droppedVideoCount++
					}
				}
				styleFrames, referenceVideos, styleBinding = nil, nil, viralUsageBinding(draftParams, analysis)
				adjustments = append(adjustments, "当前模型不支持当前参考视频直传，已保留动作与镜头依据并自动改用图/文模式生成")
			} else {
				return nil, err
			}
		}
	}
	images = append(images, styleFrames...)
	if !videoDurationSupported(profile) {
		return nil, BadAuthRequest("所选模型不支持指定视频时长，请切换模型")
	}
	var allowed []int
	if profile != nil {
		allowed = viralVideoSeconds(profile)
	}
	allowed = viralAllowedSegmentSeconds(allowed)
	// Discard client labels and duration claims before assembling the task.
	params.Model = item.ModelKey
	params.ModelLabel = item.DisplayName
	params.ShotSeconds = allowed
	params.MaxReferenceTotal = videoModelReferenceTotalLimit(provider.InterfaceType, providerChannelModelKey(provider))
	if fixed && modelSwitched {
		limit = viralPlanMaxSeconds(setting)
	}
	var fittedSegments []ViralGenerateSegment
	script, fittedSegments, err = viralAutoFitScript(script, batchInputs, allowed, limit)
	if err != nil {
		return nil, err
	}
	needsSpeech := slices.ContainsFunc(script.Shots, func(shot ViralScriptShot) bool { return strings.TrimSpace(shot.Voiceover) != "" })
	audioMode := videoReplicationAudioNative
	droppedVoiceCount := 0
	var ttsVoiceCast VideoReplicationVoiceCast
	if profile != nil {
		params.MaxReferenceImages = profile.References.MaxImages
		params.MaxReferenceAudios = profile.References.MaxAudios
		if len(profile.Ratios) > 0 && params.Ratio != "" && !videoRatioAllowed(profile.Ratios, params.Ratio) {
			oldRatio := params.Ratio
			params.Ratio = profile.DefaultRatio
			if !videoRatioAllowed(profile.Ratios, params.Ratio) {
				params.Ratio = profile.Ratios[0]
			}
			if oldRatio != params.Ratio {
				adjustments = append(adjustments, fmt.Sprintf("画面比例已自动适配：%s → %s", oldRatio, params.Ratio))
			}
		}
		if len(profile.Resolutions) > 0 && !isAutomaticVideoResolution(params.Resolution) && videoResolutionNameRequest(profile, params.Resolution) == "" {
			oldRes := params.Resolution
			params.Resolution = profile.DefaultResolution
			if params.Resolution == "" {
				params.Resolution = profile.Resolutions[0]
			}
			if oldRes != params.Resolution {
				adjustments = append(adjustments, fmt.Sprintf("分辨率已自动适配：%s → %s", oldRes, params.Resolution))
			}
		}
		if needsSpeech {
			params.GenerateAudio = true
		}
		if params.GenerateAudio && !profile.GenerateAudio.Supported && !profile.GenerateAudio.Default {
			params.GenerateAudio = false
			if needsSpeech && setting.ttsReady() {
				audioMode = videoReplicationAudioTTS
				v := setting.TTS.Voices[0]
				ttsVoiceCast = VideoReplicationVoiceCast{Roles: []VideoReplicationVoiceRole{{SpeakerID: "S1", Label: "旁白", VoiceKey: v.Key, VoiceName: v.Name}}}
				adjustments = append(adjustments, "当前模型不支持原生声音，已自动切换为「无声生成画面 + 后期 TTS 配音合成」")
			} else {
				audioMode = videoReplicationAudioMute
				if needsSpeech {
					adjustments = append(adjustments, "当前模型不支持原生声音且后台未配置 TTS，将生成无声视频（台词保留在剧本与字幕中）")
				}
			}
		} else if !profile.GenerateAudio.Supported {
			params.GenerateAudio = profile.GenerateAudio.Default
			if !params.GenerateAudio {
				audioMode = videoReplicationAudioMute
			}
		}
		if refMode == "reference" && len(images) < profile.References.MinImages {
			return nil, BadAuthRequest(fmt.Sprintf("所选模型至少需要 %d 张参考图，请切换模型", profile.References.MinImages))
		}
		if allowed := viralVideoSeconds(profile); !input.AutoFit && len(allowed) > 0 {
			for index, segment := range input.Segments {
				if !containsInt(allowed, segment.Seconds) {
					return nil, BadAuthRequest(fmt.Sprintf("片段 %d 为 %d 秒，所选模型单段只能生成 %s 秒，请刷新页面后重新提交", index+1, segment.Seconds, viralSecondsLabel(allowed)))
				}
			}
		}
	}
	if !params.GenerateAudio && audioMode == videoReplicationAudioNative {
		audioMode = videoReplicationAudioMute
	}
	if refMode == "reference" && params.MaxReferenceImages < 1 {
		refMode = "text_only"
		params.ReferenceMode = refMode
	}
	if refMode == "first_frame" {
		adjustments = append(adjustments, "当前模型仅支持首帧图生视频，已自动切换为首帧/尾帧接力模式并补全文字视觉描述")
	} else if refMode == "text_only" {
		adjustments = append(adjustments, "当前模型仅支持文生视频，已自动将参考图引用转为文字视觉描述")
	}
	if err := s.videoReplicationModelAllowed(params); err != nil {
		return nil, err
	}
	selectedVoices := []model.VideoReplicationAsset{}
	for _, id := range input.VoiceResourceIDs {
		voice, ok := voices[strings.TrimSpace(id)]
		if !ok {
			return nil, BadAuthRequest("参考音频不属于本项目")
		}
		if audioMode != videoReplicationAudioNative {
			droppedVoiceCount++
			continue
		}
		if profile != nil && profile.References.MaxAudioDuration > 0 && voice.DurationMs > int64(profile.References.MaxAudioDuration)*1000 {
			droppedVoiceCount++
			continue
		}
		selectedVoices = append(selectedVoices, voice)
	}
	if audioMode == videoReplicationAudioNative && params.MaxReferenceAudios >= 0 && len(selectedVoices) > params.MaxReferenceAudios {
		droppedVoiceCount += len(selectedVoices) - params.MaxReferenceAudios
		selectedVoices = selectedVoices[:params.MaxReferenceAudios]
	}
	if audioMode == videoReplicationAudioNative && droppedVoiceCount > 0 {
		adjustments = append(adjustments, fmt.Sprintf("当前模型最多支持 %d 段参考音色，已保留完整台词并自动由模型生成口播声音", params.MaxReferenceAudios))
	}
	originalImages := images
	var referencePlan []map[string]string
	imageMapping := map[int]string{}
	layout := ""
	if refMode == "reference" {
		otherRefs := len(selectedVoices) + len(referenceVideos)
		// Multi-segment runs reserve 1 image slot for the tail frame when possible.
		if len(fittedSegments) > 1 && params.MaxReferenceImages >= 2 {
			totalBudget := params.MaxReferenceTotal
			if totalBudget > 0 {
				totalBudget = max(1, totalBudget-1)
			}
			referencePlan, imageMapping, err = viralFitImageReferences(images, analysis.Viral, params.MaxReferenceImages-1, totalBudget, otherRefs)
			if err != nil {
				referencePlan, imageMapping, err = viralFitImageReferences(images, analysis.Viral, params.MaxReferenceImages, params.MaxReferenceTotal, otherRefs)
			}
		} else {
			referencePlan, imageMapping, err = viralFitImageReferences(images, analysis.Viral, params.MaxReferenceImages, params.MaxReferenceTotal, otherRefs)
		}
		if err != nil {
			// Fallback: keep primary + most-cited images up to model cap, expand dropped images to text.
			limitCap := params.MaxReferenceImages
			if params.MaxReferenceTotal > 0 {
				limitCap = min(limitCap, max(1, params.MaxReferenceTotal-otherRefs))
			}
			if limitCap < 1 {
				return nil, err
			}
			kept, fallbackMap, dropped := viralFallbackPackImages(originalImages, script, analysis.Viral, limitCap)
			if len(dropped) == 0 {
				return nil, err
			}
			imageMapping = fallbackMap
			for i := range kept {
				referencePlan = append(referencePlan, map[string]string{"resourceId": kept[i].ResourceID, "assetId": kept[i].ID, "category": "protected", "primary": strconv.FormatBool(i == 0)})
			}
			images = kept
			adjustments = append(adjustments, "素材数超过目标模型参考图上限，已保留核心参考图并将多余素材转为文字视觉描述")
		} else {
			images = viralReferencePlanImages(referencePlan, originalImages)
		}
		layout = viralReferenceLayout(referencePlan)
		if !input.AutoFit && input.ReferenceLayout != "" && input.ReferenceLayout != layout {
			return nil, BadAuthRequest("素材布局已随模型变化，请基于当前预览保留手动修改")
		}
		if !input.AutoFit && input.ReferenceLayout == "" {
			for i := range input.Segments {
				input.Segments[i].Prompt = viralMapPromptImages(input.Segments[i].Prompt, imageMapping)
			}
		}
		styleBinding = viralMapPromptImages(styleBinding, imageMapping)
		hasExpandedDesc := false
		for i := range originalImages {
			if strings.Contains(imageMapping[i+1], "（") {
				hasExpandedDesc = true
				break
			}
		}
		if len(images) != len(originalImages) || hasExpandedDesc {
			script = viralRemapScriptImages(script, imageMapping)
			batchInputs = viralRemapExecutionInputs(batchInputs, imageMapping)
			script, fittedSegments, err = viralAutoFitScript(script, batchInputs, allowed, limit)
			if err != nil {
				return nil, err
			}
			if len(images) != len(originalImages) && !slices.ContainsFunc(adjustments, func(a string) bool { return strings.Contains(a, "多余素材") }) {
				adjustments = append(adjustments, fmt.Sprintf("将同一商品补充角度整理为 %d 张参考图，保留主图和独立人物/场景", len(images)))
			}
		}
		styleBinding += videoReplicationReferenceSheetRule(referencePlan)
		for i := range bindings {
			for newIndex, ref := range referencePlan {
				if slices.Contains(videoReplicationReferenceSources(ref, "ResourceIds"), bindings[i].run.OutputResourceID) {
					bindings[i].index = newIndex + 1
				}
			}
		}
		for i := range bindings {
			var cached viralReferenceObservation
			if json.Unmarshal([]byte(bindings[i].run.ParametersJSON), &cached) == nil && cached.ResourceID == bindings[i].run.OutputResourceID {
				bindings[i].description = viralMapPromptImages(cached.Description, imageMapping)
			}
		}
		// Per-segment identity locks are applied inside the segment loop below so
		// off-screen characters are never forced into every segment.
		if !viralUsesSegmentIdentityLocks(batchInputs) {
			styleBinding += viralDramaIdentityBindings(batchInputs, analysis.Viral.Materials, images)
		}
	} else {
		for i, img := range originalImages {
			referencePlan = append(referencePlan, map[string]string{"resourceId": img.ResourceID, "assetId": img.ID, "category": "protected", "primary": strconv.FormatBool(i == 0)})
			imageMapping[i+1] = viralImageDescription(i+1, originalImages, analysis.Viral)
		}
		layout = viralReferenceLayout(referencePlan)
	}
	// Assume a tail whenever a second segment could be added by prompt fitting.
	possibleTail := false
	switch refMode {
	case "first_frame":
		possibleTail = true
	case "text_only":
		possibleTail = false
	default:
		possibleTail = viralTailFrameFits(2, len(images), params.MaxReferenceImages, len(selectedVoices)+len(referenceVideos), params.MaxReferenceTotal)
	}
	script, fittedSegments, err = viralFitExecutionPrompts(script, batchInputs, fittedSegments, params, profile, provider.InterfaceType, allowed, limit, bindings, styleBinding, possibleTail, len(images)+1)
	if err != nil {
		return nil, err
	}
	if input.AutoFit {
		input.Segments = fittedSegments
	} else {
		if !slices.EqualFunc(fittedSegments, input.Segments, func(expected, actual ViralGenerateSegment) bool { return expected.Seconds == actual.Seconds }) {
			return nil, BadAuthRequest("手动提示词的分段时长已变化，请在当前预览分段中保留修改后再提交")
		}
		for i := range input.Segments {
			input.Segments[i].Start, input.Segments[i].End = fittedSegments[i].Start, fittedSegments[i].End
		}
	}
	if fixed && !modelSwitched && (script.ExtendedSeconds != target || !viralTimelineMatches(script.Shots, target) || len(input.Segments) == 0 || input.Segments[len(input.Segments)-1].End != target) {
		return nil, BadAuthRequest(fmt.Sprintf("当前分段无法保持所选 %d 秒，请精简分镜或切换模型", target))
	}
	if fixed && modelSwitched && script.ExtendedSeconds != target {
		adjustments = append(adjustments, fmt.Sprintf("已按目标模型时长档位重排为 %d 秒（原 %d 秒）", script.ExtendedSeconds, target))
	}
	target = script.ExtendedSeconds
	params.TargetSeconds, params.ViralReviewPlan.Script = target, script
	total, longest = 0, 0
	for _, segment := range input.Segments {
		total += segment.Seconds
		longest = max(longest, segment.Seconds)
	}
	if err := validateViralExecutionDialogue(script, input.Segments); err != nil {
		if input.AutoFit {
			return nil, BadAuthRequest(err.Error())
		}
		slog.Warn("viral generate manual segment prompt edit accepted", "projectId", draft.ID, "detail", err)
	}
	if err := validateViralCaptionSubmission(script, batchInputs, input); err != nil {
		return nil, BadAuthRequest(err.Error())
	}
	tailReference := false
	switch refMode {
	case "first_frame":
		tailReference = len(input.Segments) > 1
	case "text_only":
		tailReference = false
	default:
		tailReference = viralTailFrameFits(len(input.Segments), len(images), params.MaxReferenceImages, len(selectedVoices)+len(referenceVideos), params.MaxReferenceTotal)
	}
	tailRefs := 0
	textCompose := viralTextNeedsCompose(script, batchInputs)
	postPackCompose := textCompose || resolvedBGM != "" || paramBGMResourceID != "" || effectiveDisclaimer
	trimCompose := total > target
	smoothFPSCompose := !postPackCompose && len(input.Segments) == 1 && !trimCompose && audioMode != videoReplicationAudioTTS && hasFFmpegToolchain()
	if len(input.Segments) > 1 || postPackCompose || trimCompose || audioMode == videoReplicationAudioTTS {
		if tailReference && refMode == "reference" {
			tailRefs = 1
		}
		for _, binary := range []string{"ffmpeg", "ffprobe"} {
			if _, err := exec.LookPath(binary); err != nil {
				return nil, BadAuthRequest("视频拼接或字幕合成暂不可用，请稍后重试")
			}
		}
	}
	if textCompose || effectiveDisclaimer {
		font, style := "auto", "auto"
		if batchInputs != nil {
			font, style = batchInputs.SubtitleFont, batchInputs.SubtitleStyle
		}
		if err := requireCaptionRenderer(context.Background(), font, style); err != nil {
			return nil, BadAuthRequest(err.Error())
		}
	}
	if len(images)+len(selectedVoices)+len(referenceVideos)+tailRefs > 20 {
		return nil, BadAuthRequest("参考图、音频和衔接尾帧总计最多 20 个素材")
	}
	hybridSegs, shots := buildViralHybridSegments(script, batchInputs, allowed, target, input.Segments, referenceVideos, analysis.Viral.Materials, assets)
	planSegments := make([]VideoReplicationPlanSegment, 0, len(shots))
	total, longest = 0, 0
	start := 0
	for index := range shots {
		segment := hybridSegs[index]
		end := min(start+shots[index].DurationSec, target)
		segment.Start, segment.End = start, end
		segment.Prompt = scrubSegmentRawJSON(segment.Prompt)
		if audioMode == videoReplicationAudioTTS {
			var lines []string
			for _, ss := range script.Shots {
				if ss.End <= float64(start) || ss.Start >= float64(end) {
					continue
				}
				if vo := strings.TrimSpace(ss.Voiceover); vo != "" {
					lines = append(lines, vo)
				}
			}
			if len(lines) > 0 {
				shots[index].Voiceover = strings.Join(lines, " ")
				shots[index].Speaker = "S1"
			}
		}
		if shots[index].ProductionMode == ProductionModeRealClipBgReplace {
			shots[index].Prompt = segment.Prompt
		} else {
			if q, issue := controls.conflict(segment.Prompt); issue != "" {
				if instr := controls.instruction(); instr != "" && q != "" {
					segment.Prompt = strings.ReplaceAll(segment.Prompt, q, instr)
				}
			}
			if refMode == "first_frame" && tailReference && index > 0 {
				shots[index].ChainFromPrev = true
			}
			chained := tailReference && index > 0 && shots[index].ChainFromPrev
			tailIndex := len(images) + 1
			if refMode == "first_frame" {
				tailIndex = 0
			}
			prompt := compactViralPromptToModelBudget(script, batchInputs, segment, params, bindings, styleBinding, chained, tailIndex, profile, provider.InterfaceType)
			segLock := viralSegmentIdentityBindings(batchInputs, analysis.Viral.Materials, images, prompt)
			if segLock != "" {
				prompt += segLock
			}
			prompt = scrubSegmentRawJSON(prompt)
			if droppedVoiceCount > 0 {
				prompt = viralStripAudioMentionsOver(prompt, len(selectedVoices))
			}
			if refMode == "first_frame" {
				prompt = viralExpandImageMentions(prompt, originalImages, analysis.Viral, true, chained)
			} else if refMode == "text_only" {
				prompt = viralExpandImageMentions(prompt, originalImages, analysis.Viral, false, false)
			} else {
				if err := validateViralImageMentions([]string{prompt}, len(images)); err != nil {
					return nil, err
				}
			}
			shots[index].Prompt = prompt
			segment.Prompt = prompt
		}
		hybridSegs[index] = segment
		planSegments = append(planSegments, VideoReplicationPlanSegment{ShotID: shots[index].ID, Seconds: shots[index].DurationSec})
		total += shots[index].DurationSec
		longest = max(longest, shots[index].DurationSec)
		start = end
	}
	input.Segments = hybridSegs
	if blockingIssues := validateViralPreGeneration(script, batchInputs, input.Segments, shots, images, draftParams.SubjectHint); len(blockingIssues) > 0 {
		return nil, BadAuthRequest("生成前检查未通过：" + strings.Join(blockingIssues, "；"))
	}
	anyChained := slices.ContainsFunc(shots, func(sh VideoReplicationShot) bool { return sh.ChainFromPrev })
	if !anyChained || refMode == "text_only" {
		tailReference = false
		tailRefs = 0
	}
	strategy, continuity := VideoReplicationStrategySegmented, viralContinuityIndependent
	if tailReference {
		continuity = viralContinuityTail
	}
	if len(shots) == 1 && shots[0].ProductionMode != ProductionModeRealClipBgReplace {
		strategy, continuity = VideoReplicationStrategyNative, viralContinuityIndependent
		planSegments = []VideoReplicationPlanSegment{{ShotID: videoReplicationNativeShotID, Seconds: total}}
	}
	// Ensure final prompts with tail-frame instructions fit model ceilings while preserving per-segment identity locks.
	if profile != nil && profile.References.PromptMaxChars > 0 {
		for index := range shots {
			if shots[index].ProductionMode == ProductionModeRealClipBgReplace {
				continue
			}
			chained := continuity == viralContinuityTail && index > 0 && shots[index].ChainFromPrev
			tailIdx := len(images) + 1
			if refMode == "first_frame" {
				tailIdx = 0
			}
			final := viralFinalPrompt(shots[index].Prompt, chained, tailIdx, params)
			if utf8.RuneCountInString(final) > profile.References.PromptMaxChars || (provider.InterfaceType == "nezhagate-seedance-25-30s" && len(final) > 5000) {
				emptyFinal := viralFinalPrompt("", chained, tailIdx, params)
				body, tailLock := shots[index].Prompt, ""
				if idx := strings.LastIndex(body, "\n【本段角色一致性锁】\n"); idx >= 0 {
					tailLock = body[idx:]
					body = body[:idx]
				}
				maxRunes := max(80, profile.References.PromptMaxChars-utf8.RuneCountInString(emptyFinal)-utf8.RuneCountInString(tailLock)-8)
				body = videoReplicationClipRunes(body, maxRunes)
				if provider.InterfaceType == "nezhagate-seedance-25-30s" {
					maxBytes := max(240, 5000-len(emptyFinal)-len(tailLock)-16)
					for len(body) > maxBytes && utf8.RuneCountInString(body) > 40 {
						r := []rune(body)
						body = string(r[:len(r)-20])
					}
				}
				shots[index].Prompt = body + tailLock
			}
		}
	}
	if err := s.preflightViralVideo(userID, params, shots, images, selectedVoices, family, referenceVideos...); err != nil {
		return nil, err
	}
	estimatedCredits, err := s.quoteViralVideo(userID, params, shots, images, selectedVoices, referenceVideos...)
	if err != nil {
		return nil, err
	}
	if audioMode == videoReplicationAudioTTS && setting.ttsReady() && len(ttsVoiceCast.Roles) > 0 {
		role := ttsVoiceCast.Roles[0]
		for _, shot := range shots {
			if strings.TrimSpace(shot.Voiceover) == "" {
				continue
			}
			if price, ok, _ := s.quoteVideoReplicationTTSCredits(userID, setting, role.VoiceKey, role.Instructions, shot.Voiceover); ok {
				estimatedCredits += price
			}
		}
	}
	usesFFmpegCompose := strategy == VideoReplicationStrategySegmented || postPackCompose || smoothFPSCompose || trimCompose || audioMode == videoReplicationAudioTTS || (len(shots) == 1 && shots[0].ProductionMode == ProductionModeRealClipBgReplace)
	stitchReasons := []string{}
	if strategy == VideoReplicationStrategySegmented {
		stitchReasons = append(stitchReasons, fmt.Sprintf("%d 段自动拼接", len(shots)))
	}
	if smoothFPSCompose {
		stitchReasons = append(stitchReasons, "60fps 丝滑补帧高画质")
	}
	if trimCompose {
		stitchReasons = append(stitchReasons, fmt.Sprintf("生成 %ds 裁剪至 %ds", total, target))
	}
	if audioMode == videoReplicationAudioTTS {
		stitchReasons = append(stitchReasons, "后期 TTS 配音合成")
	}
	if textCompose {
		stitchReasons = append(stitchReasons, "字幕花字烧录")
	}
	if paramBGMResourceID != "" {
		stitchReasons = append(stitchReasons, "自定义抖音 BGM 混音")
	} else if resolvedBGM != "" {
		stitchReasons = append(stitchReasons, "抖音节奏 BGM 混音")
	}
	if effectiveDisclaimer {
		stitchReasons = append(stitchReasons, "AI 合规声明条")
	}
	stitchReason := strings.Join(stitchReasons, " + ")
	if preparation != nil {
		preparation.Adjustments = append(preparation.Adjustments, adjustments...)
		preparation.ReferenceMapping = map[string]string{}
		for oldIndex, image := range originalImages {
			preparation.ReferenceMapping[image.ResourceID] = imageMapping[oldIndex+1]
		}
		preparation.ReferenceLayout = layout
		sentImages := len(images)
		if refMode == "first_frame" {
			sentImages = min(1, len(images))
		} else if refMode == "text_only" {
			sentImages = 0
		}
		preparation.ReferenceCounts = map[string]int{"images": sentImages, "audios": len(selectedVoices), "videos": len(referenceVideos), "tail": tailRefs}
		preparation.Ratio, preparation.Resolution, preparation.GenerateAudio = params.Ratio, params.Resolution, params.GenerateAudio
		preparation.MaxReferenceImages, preparation.MaxReferenceAudios = params.MaxReferenceImages, params.MaxReferenceAudios
		preparation.Segments, preparation.ActualDuration, preparation.EstimatedCredits = input.Segments, target, estimatedCredits
		preparation.AutoFit, preparation.TailFrameContinuation = input.AutoFit, tailReference
		preparation.ExecutionMode = map[string]string{"first_frame": "image_to_video", "text_only": "text_to_video"}[refMode]
		if preparation.ExecutionMode == "" {
			preparation.ExecutionMode = "reference_to_video"
		}
		preparation.AudioDelivery = audioMode
		preparation.UsesFFmpegCompose = usesFFmpegCompose
		preparation.StitchReason = stitchReason
		preparation.DroppedVoiceCount = droppedVoiceCount
		preparation.DroppedVideoCount = droppedVideoCount
		if target != analysis.Viral.Batches[b].Seconds {
			preparation.Adjustments = append(preparation.Adjustments, fmt.Sprintf("按完整台词调整为 %d 秒", target))
		}
		if family != batchInputs.ModelFamily {
			preparation.Adjustments = append(preparation.Adjustments, "已按当前模型调整分段与素材引用")
		}
		return nil, nil
	}
	materialized, err := s.materializeVideoReplicationReferenceSheets(userID, referencePlan)
	if err != nil {
		return nil, err
	}
	images = viralReferencePlanImages(materialized, originalImages)
	title := strings.TrimSpace(input.Title)
	if title == "" {
		title = "爆款策划 · " + firstNonEmpty(script.Title, "视频")
	}
	paramsJSON, _ := json.Marshal(params)
	captionPlan := buildViralCaptionPlan(script, batchInputs)
	if effectiveDisclaimer {
		if captionPlan == nil {
			captionPlan = &ViralCaptionPlan{Style: "clean", Font: "sans", Cues: []ViralCaptionCue{}, AIDisclaimer: true}
		} else {
			captionPlan.AIDisclaimer = true
		}
	}
	storyboardJSON, _ := json.Marshal(VideoReplicationStoryboard{Notes: script.Hook, Shots: shots, Subtitles: params.Subtitles, ViralCaptions: captionPlan})
	voiceCastJSON := ""
	if audioMode == videoReplicationAudioTTS && len(ttsVoiceCast.Roles) > 0 {
		rawCast, _ := json.Marshal(ttsVoiceCast)
		voiceCastJSON = string(rawCast)
	}
	now := time.Now()
	// Asset registration syncs the project; block automatic submission until all assets are ready.
	project := &model.VideoReplicationProject{
		ID: generatedID, UserID: userID, Title: clipText(title, 60), Status: model.VideoReplicationStatusGenerating, Stage: "正在提交生成任务", Progress: 0,
		ParametersJSON: string(paramsJSON), StoryboardJSON: string(storyboardJSON), StoryboardRevision: 1, VoiceCastJSON: voiceCastJSON, Paused: true,
	}
	plan := VideoReplicationPlan{
		Strategy: strategy, Model: params.Model, ModelLabel: params.ModelLabel, TargetSeconds: target, TaskCount: len(shots), SegmentMaxSeconds: longest,
		Segments: planSegments, Continuity: continuity, AudioMode: audioMode, UsesFFmpegCompose: usesFFmpegCompose,
		EstimatedCredits: estimatedCredits, StoryboardRevision: 1, ConfirmedAt: now, Notes: []string{"爆款策划脚本：" + script.Title},
	}
	plan.Digest = videoReplicationDigest(project)
	planJSON, _ := json.Marshal(plan)
	project.PlanJSON, project.PlanConfirmedAt = string(planJSON), &now
	if err := s.repo.CreateVideoReplicationProject(project); err != nil {
		// The primary key elects a single submitter across processes. The other
		// request only restores its project; it must never register or submit again.
		if _, existingErr := s.repo.VideoReplicationProject(userID, generatedID); existingErr == nil {
			return s.VideoReplicationProject(userID, generatedID)
		}
		return nil, err
	}
	for index, image := range images {
		if _, err := s.AddVideoReplicationAsset(userID, project.ID, VideoReplicationAssetInput{Category: model.VideoReplicationAssetProductImage, ResourceID: image.ResourceID, Name: fmt.Sprintf("图片%d", index+1)}); err != nil {
			_ = s.repo.UpdateVideoReplicationProject(userID, project.ID, map[string]any{"status": model.VideoReplicationStatusFailed, "stage": "登记素材失败", "error": clipText(err.Error(), 600)})
			return nil, err
		}
	}
	for index, voice := range selectedVoices {
		if _, err := s.AddVideoReplicationAsset(userID, project.ID, VideoReplicationAssetInput{Category: model.VideoReplicationAssetVoiceAudio, ResourceID: voice.ResourceID, Name: fmt.Sprintf("音频%d", index+1)}); err != nil {
			_ = s.repo.UpdateVideoReplicationProject(userID, project.ID, map[string]any{"status": model.VideoReplicationStatusFailed, "stage": "登记素材失败", "error": clipText(err.Error(), 600)})
			return nil, err
		}
	}
	for index, video := range referenceVideos {
		if _, err := s.AddVideoReplicationAsset(userID, project.ID, VideoReplicationAssetInput{Category: model.VideoReplicationAssetReferenceVideo, ResourceID: video.ResourceID, Name: fmt.Sprintf("视频%d", index+1)}); err != nil {
			_ = s.repo.UpdateVideoReplicationProject(userID, project.ID, map[string]any{"status": model.VideoReplicationStatusFailed, "stage": "登记参考视频失败", "error": clipText(err.Error(), 600)})
			return nil, err
		}
	}
	created, err := s.repo.VideoReplicationProject(userID, project.ID)
	if err != nil {
		return nil, err
	}
	registeredAssets, err := s.repo.VideoReplicationAssets(userID, project.ID)
	if err != nil {
		return nil, err
	}
	plan.MediaDigest = videoReplicationMediaDigest(registeredAssets)
	plan.Digest = videoReplicationDigest(created, registeredAssets...)
	updatedPlanJSON, _ := json.Marshal(plan)
	if err := s.repo.UpdateVideoReplicationProject(userID, project.ID, map[string]any{"plan_json": string(updatedPlanJSON), "plan_confirmed_at": &now}); err != nil {
		return nil, err
	}
	created.PlanJSON = string(updatedPlanJSON)
	created.PlanConfirmedAt = &now
	if _, failure, err := s.submitViralRuns(created, &plan, key, false, traceID); err != nil || failure != "" {
		reason := failure
		if err != nil {
			reason = err.Error()
		}
		_ = s.repo.UpdateVideoReplicationProject(userID, project.ID, map[string]any{"status": model.VideoReplicationStatusFailed, "stage": "提交失败", "error": clipText(reason, 600), "progress": 100})
		if err != nil {
			return nil, err
		}
	} else {
		if plan.AudioMode == videoReplicationAudioTTS {
			if _, voiceFailure, voiceErr := s.submitVideoReplicationVoiceRuns(created, &plan, key); voiceErr != nil || voiceFailure != "" {
				reason := voiceFailure
				if voiceErr != nil {
					reason = voiceErr.Error()
				}
				_ = s.repo.UpdateVideoReplicationProject(userID, project.ID, map[string]any{"error": clipText("配音提交失败："+reason, 600)})
			}
		}
		if err := s.repo.UpdateVideoReplicationProject(userID, project.ID, map[string]any{"paused": false, "status": model.VideoReplicationStatusGenerating}); err != nil {
			return nil, err
		}
	}
	return s.VideoReplicationProject(userID, project.ID)
}

// viralRealismInstructions 是爆款策划每段都带的真人表演要求：脚本只写了画面和台词时，模型常把出镜人物做成
// 面无表情、动作僵硬、一字一顿念台词的样子。仅展示（无口播）时只要求表情动作，不提说话。
func viralRealismInstructions(inputs *ViralScriptInputs, generateAudio bool) string {
	return viralRealismInstructionsWithStylized(inputs, generateAudio, inputs != nil && viralStyledMedium(inputs.CreativeBrief))
}

func viralRealismInstructionsForParams(inputs *ViralScriptInputs, params VideoReplicationParameters) string {
	stylized := (inputs != nil && viralStyledMedium(inputs.CreativeBrief)) || studioUsesStylizedChoice(params)
	return viralRealismInstructionsWithStylized(inputs, params.GenerateAudio, stylized)
}

func viralRealismInstructionsWithStylized(inputs *ViralScriptInputs, generateAudio, stylized bool) string {
	rule := "\n\n## 真人表演\n只演已有角色和本段事件；按触发、反应、动作、完成态自然表演，皮肤保留真实纹理，服装、光线和道具状态连续。情绪随情境变化，不统一微笑或兴奋，动作不僵硬；不新增人物、文字、字幕和贴纸，后期统一加字。"
	if stylized {
		rule = "\n\n## 角色表演\n只对已有角色执行：事件触发、角色反应、目的性动作和完成态必须可读；遵守已确认媒介的造型、材质和运动规律。二维保持线条与色块，三维保持选定渲染，定格保持实体材质与节拍；混合媒介按各角色和场景设定执行。不得改成统一真人皮肤或写实摄影；但@图片1真实商品本体仍严格保持原材质、原色与包装标识。情绪有起伏，不统一微笑；后期统一加字。"
	}
	if (inputs != nil && inputs.DisplayOnly) || !generateAudio {
		return rule
	}
	return rule + "\n对白逐字说出本镜台词，保留说话者和情绪，不增词、不念角色标签或导演说明。语速和日常聊天一样自然，不像机器人念稿；中文每秒约 3–4 字，留出自然停顿和句尾。主要对白始终让观众听清，环境声与音乐让位于人声；剧情中的角色听不清用表演表达，不将主要台词处理成含混噪声。仅画内说话者对口型，旁白不对口型；参考音频锁定音色身份。"
}

// viralPromptFits：这一段最终提交给模型的提示词（含衔接说明、反提示词）是否在模型上限内。
func viralPromptFits(prompt string, chained bool, tailIndex int, params VideoReplicationParameters, profile *VideoCapabilityConfig, interfaceType string) bool {
	if utf8.RuneCountInString(prompt) > viralSegmentPromptRunes {
		return false
	}
	final := viralFinalPrompt(prompt, chained, tailIndex, params)
	if profile != nil && profile.References.PromptMaxChars > 0 && utf8.RuneCountInString(final) > profile.References.PromptMaxChars {
		return false
	}
	return interfaceType != "nezhagate-seedance-25-30s" || len(final) <= 5000
}

func viralDeliveryInstructions(inputs *ViralScriptInputs) string {
	if inputs == nil {
		return ""
	}
	if inputs.DisplayOnly {
		return "\n\n## 声音要求\n仅展示。保留环境声和配乐，禁止口播、对白、旁白及人物对口型。"
	}
	if inputs.Language != "" {
		return "\n\n## 声音要求\n口播与对白统一使用" + inputs.Language + "。"
	}
	return ""
}

// RegenerateViralVideo 为生成项目重新提交还没有成功版本的片段（卡片上的「重新生成」）。
func (s *Service) regenerateViralVideo(project *model.VideoReplicationProject, submissionIDs ...string) (*VideoReplicationProjectView, error) {
	assets, err := s.repo.VideoReplicationAssets(project.UserID, project.ID)
	if err != nil {
		return nil, err
	}
	plan, err := requireConfirmedVideoReplicationPlan(project, assets...)
	if err != nil {
		return nil, err
	}
	// Fail before changing a completed work when its saved inputs cannot be used.
	if _, err := s.viralSubmitMaterial(project); err != nil {
		return nil, err
	}
	runs, err := s.repo.VideoReplicationRuns(project.UserID, project.ID)
	if err != nil {
		return nil, err
	}
	for _, run := range runs {
		if videoReplicationRunActive(run.Status) {
			return nil, BadAuthRequest("仍有片段在生成中")
		}
	}
	key := fmt.Sprintf("viral-retry-%d", time.Now().UnixNano())
	if len(submissionIDs) > 0 && submissionIDs[0] != "" {
		key = "viral-retry-" + submissionIDs[0]
	}
	storyboard := videoReplicationStoryboardOrEmpty(project)
	if plan.Strategy == VideoReplicationStrategySegmented && plan.Continuity == viralContinuityTail {
		// 尾帧衔接：链条已完整时从第 1 段整体重来；否则从断开的那一段继续（即使这段按同一尾帧失败过）。
		restart := viralChainNext(*storyboard, runs).complete
		if restart {
			if err := s.repo.ClearVideoReplicationRunSelection(project.UserID, project.ID); err != nil {
				return nil, err
			}
		}
		_ = s.repo.UpdateVideoReplicationProject(project.UserID, project.ID, map[string]any{"status": model.VideoReplicationStatusGenerating, "stage": "正在重新提交", "error": "", "progress": 0, "paused": false, "pause_reason": ""})
		project.Status, project.Error = model.VideoReplicationStatusGenerating, ""
		if _, failure, err := s.submitViralChain(project, plan, key, true, restart, ""); err != nil || failure != "" {
			reason := failure
			if err != nil {
				reason = err.Error()
			}
			_ = s.repo.UpdateVideoReplicationProject(project.UserID, project.ID, map[string]any{"status": model.VideoReplicationStatusFailed, "stage": "提交失败", "error": clipText(reason, 600), "progress": 100})
			return nil, BadAuthRequest(reason)
		}
		return s.VideoReplicationProject(project.UserID, project.ID)
	}
	_ = s.repo.UpdateVideoReplicationProject(project.UserID, project.ID, map[string]any{"status": model.VideoReplicationStatusGenerating, "stage": "正在重新提交", "error": "", "progress": 0, "paused": false, "pause_reason": ""})
	project.Status, project.Error = model.VideoReplicationStatusGenerating, ""
	// 已全部成功（再次生成新版本）时整体重来；否则只补失败的片段。
	allDone := true
	video, _ := videoReplicationChosenRuns(runs)
	if plan.Strategy == VideoReplicationStrategyNative {
		_, allDone = video[videoReplicationNativeShotID]
	} else {
		for _, shot := range storyboard.Shots {
			if _, ok := video[shot.ID]; !ok {
				allDone = false
			}
		}
	}
	if _, failure, err := s.submitViralRuns(project, plan, key, allDone, ""); err != nil || failure != "" {
		reason := failure
		if err != nil {
			reason = err.Error()
		}
		_ = s.repo.UpdateVideoReplicationProject(project.UserID, project.ID, map[string]any{"status": model.VideoReplicationStatusFailed, "stage": "提交失败", "error": clipText(reason, 600), "progress": 100})
		return nil, BadAuthRequest(reason)
	}
	return s.VideoReplicationProject(project.UserID, project.ID)
}

// submitViralRuns 按生成项目的片段提交视频任务；regenerate 为 false 时跳过已成功或进行中的片段。
// 尾帧衔接的多段项目一次只提交一段（见 submitViralChain）。
func (s *Service) submitViralRuns(project *model.VideoReplicationProject, plan *VideoReplicationPlan, key string, regenerate bool, traceID string) (int, string, error) {
	if plan.Strategy == VideoReplicationStrategySegmented && plan.Continuity == viralContinuityTail {
		return s.submitViralChain(project, plan, key, true, regenerate, traceID)
	}
	material, err := s.viralSubmitMaterial(project)
	if err != nil {
		return 0, "", err
	}
	runs, err := s.repo.VideoReplicationRuns(project.UserID, project.ID)
	if err != nil {
		return 0, "", err
	}
	succeeded, active := map[string]bool{}, map[string]bool{}
	for _, run := range runs {
		if run.Status == model.VideoReplicationRunSucceeded && run.OutputResourceID != "" {
			succeeded[run.ShotID] = true
		}
		if videoReplicationRunActive(run.Status) {
			active[run.ShotID] = true
		}
	}
	targets := []viralTarget{}
	if plan.Strategy == VideoReplicationStrategyNative {
		shot0 := material.storyboard.Shots[0]
		targets = append(targets, viralTarget{shotID: videoReplicationNativeShotID, prompt: shot0.Prompt, seconds: shot0.DurationSec, index: -1, allowRefVideo: shot0.AllowRefVideo, storyboardShot: shot0})
	} else {
		for index, shot := range material.storyboard.Shots {
			targets = append(targets, viralTarget{shotID: shot.ID, prompt: shot.Prompt, seconds: shot.DurationSec, index: index, allowRefVideo: shot.AllowRefVideo, chainFromPrev: shot.ChainFromPrev, storyboardShot: shot})
		}
	}
	submitted := 0
	for _, t := range targets {
		if active[t.shotID] || (succeeded[t.shotID] && !regenerate) {
			continue
		}
		ok, failure, err := s.submitViralTarget(project, plan, material, t, key, traceID)
		if ok {
			submitted++
		}
		if err != nil || failure != "" {
			return submitted, failure, err
		}
	}
	return submitted, "", nil
}

type viralMaterial struct {
	videos     []string
	params     VideoReplicationParameters
	storyboard *VideoReplicationStoryboard
	references []map[string]string
	voices     []string
}

type viralTarget struct {
	shotID, prompt string
	seconds, index int
	retryPrompt    string
	// tail 是本段要衔接的上一段版本（仅同场景且 chainFromPrev=true 时使用）。
	tail           *model.VideoReplicationShotRun
	allowRefVideo  bool
	chainFromPrev  bool
	storyboardShot VideoReplicationShot
	overrideParams *VideoReplicationParameters
}

func viralVideoTask(params VideoReplicationParameters, prompt string, seconds int, refs []workbench.TaskReference) WorkbenchTaskInput {
	parameters := map[string]any{"seconds": seconds, "generateAudio": params.GenerateAudio, "watermark": false}
	if params.Ratio != "" {
		parameters["ratio"] = params.Ratio
	}
	if params.Resolution != "" {
		parameters["resolution"] = params.Resolution
	}
	request := WorkbenchTaskInput{Kind: WorkbenchKindVideo, Prompt: prompt, Model: params.Model, Parameters: parameters, References: refs}
	if params.LogicalModelID != "" {
		request.LogicalModelID = params.LogicalModelID
	} else {
		request.ChannelID = params.ChannelID
	}
	return request
}

// Validate the selected model, its actual input resources and each duration through
// the same admission resolver used for dispatch, before creating a child project.
func (s *Service) preflightViralVideo(userID string, params VideoReplicationParameters, shots []VideoReplicationShot, images, voices []model.VideoReplicationAsset, expectedFamily string, videos ...model.VideoReplicationAsset) error {
	if err := validateVideoReferenceImageDimensions(images, expectedFamily, params.Model); err != nil {
		return err
	}
	checked := map[[3]int]bool{}
	for i, shot := range shots {
		if shot.ProductionMode == ProductionModeRealClipBgReplace {
			continue
		}
		var shotVideos []model.VideoReplicationAsset
		if shot.AllowRefVideo {
			shotVideos = videos
		}
		useVideo := 0
		if len(shotVideos) > 0 {
			useVideo = 1
		}
		key := [3]int{shot.DurationSec, 0, useVideo}
		if (params.ReferenceMode == "" || params.ReferenceMode == "reference") && i > 0 && shot.ChainFromPrev && params.LogicalModelID != "" && viralTailFrameFits(len(shots), len(images), params.MaxReferenceImages, len(voices)+len(shotVideos), params.MaxReferenceTotal) {
			key[1] = 1
		}
		if checked[key] {
			continue
		}
		checked[key] = true
		refs := viralTaskReferencesForMode(params.ReferenceMode, images, voices, shotVideos)
		request := viralVideoTask(params, shot.Prompt, shot.DurationSec, refs)
		resolved, err := s.workbenchDomain().ResolveTask(userID, request)
		if err != nil {
			return err
		}
		if resolved.LogicalModelID == "" {
			if _, err = s.resolveWorkbenchProviderConfig(userID, request.Kind, resolved.Operation, resolved.Model, "", resolved.ChannelID, resolved.Parameters, resolved.Input); err != nil {
				return wrapViralModelUnavailable(err)
			}
			continue
		}
		config, err := s.resolveWorkbenchProviderConfig(userID, request.Kind, resolved.Operation, resolved.Model, resolved.LogicalModelID, resolved.ChannelID, resolved.Parameters, resolved.Input)
		if err != nil {
			return wrapViralModelUnavailable(err)
		}
		resolved.Input["config"] = config
		normalized, err := normalizeTaskInput(resolved.Input)
		if err != nil {
			return err
		}
		access, err := s.userGroupAccess(userID)
		if err != nil {
			return err
		}
		intent := ModelRequestIntentFromTaskInput(normalized, resolved.TaskType, resolved.Operation)
		intent.Inputs["image"] += key[1]
		routed, err := s.ResolveLogicalModel(access, resolved.LogicalModelID, intent)
		if err != nil {
			return err
		}
		if viralCatalogModelFamily(routed.ChannelModel) != expectedFamily {
			return BadAuthRequest("当前模型供应线路的系列发生变化，请重新分析素材")
		}
	}
	return nil
}

func (s *Service) viralSubmitMaterial(project *model.VideoReplicationProject) (*viralMaterial, error) {
	storyboard := videoReplicationStoryboard(project)
	if storyboard == nil || len(storyboard.Shots) == 0 {
		return nil, BadAuthRequest("没有可提交的片段")
	}
	assets, err := s.repo.VideoReplicationAssets(project.UserID, project.ID)
	if err != nil {
		return nil, err
	}
	material := &viralMaterial{params: videoReplicationParameters(project), storyboard: storyboard, references: []map[string]string{}, voices: []string{}}
	for _, a := range assets {
		switch a.Category {
		case model.VideoReplicationAssetReferenceVideo:
			material.videos = append(material.videos, a.ResourceID)
		case model.VideoReplicationAssetProductImage:
			material.references = append(material.references, map[string]string{"resourceId": a.ResourceID, "role": "reference", "category": a.Category})
		case model.VideoReplicationAssetVoiceAudio:
			material.voices = append(material.voices, a.ResourceID)
		}
	}
	return material, nil
}

// viralPruneSegmentReferences drops image references that are never cited in a
// segment's prompt (for example, omitting @图片1 product in a delayed-reveal
// opening segment so the video model cannot hallucinate the product early) and
// remaps the remaining @图片N indices in a single collision-free pass.
func viralPruneSegmentReferences(prompt string, references []map[string]string) (string, []map[string]string) {
	if len(references) <= 1 {
		return prompt, references
	}
	used := map[int]bool{}
	for _, match := range viralImageMention.FindAllStringSubmatch(prompt, -1) {
		index, err := strconv.Atoi(match[1])
		if err == nil && index >= 1 && index <= len(references) {
			used[index] = true
		}
	}
	if len(used) == 0 || len(used) == len(references) {
		return prompt, references
	}
	kept := make([]map[string]string, 0, len(used))
	remap := make(map[int]int, len(used))
	for i, ref := range references {
		oldIndex := i + 1
		if !used[oldIndex] {
			continue
		}
		kept = append(kept, ref)
		remap[oldIndex] = len(kept)
	}
	remapped := viralImageMention.ReplaceAllStringFunc(prompt, func(token string) string {
		match := viralImageMention.FindStringSubmatch(token)
		if len(match) != 2 {
			return token
		}
		oldIndex, err := strconv.Atoi(match[1])
		if err != nil {
			return token
		}
		if newIndex, ok := remap[oldIndex]; ok {
			return fmt.Sprintf("@图片%d", newIndex)
		}
		return token
	})
	return remapped, kept
}

var viralDialogueQuotePattern = regexp.MustCompile(`“[^”]*”|「[^」]*」|『[^』]*』`)

var viralSafetySoftenRules = []struct {
	from, to string
}{
	{"甩巴掌", "抬手借位冲突与震惊反应反打"},
	{"扇耳光", "抬手借位冲突与震惊反应反打"},
	{"打耳光", "抬手借位冲突与震惊反应反打"},
	{"血淋淋", "戏剧化冲突情绪特写（无血腥画面）"},
	{"鲜血直流", "戏剧化冲突情绪特写（无血腥画面）"},
	{"流血", "情绪紧绷反应特写（无血腥画面）"},
	{"激光穿透人体", "悬浮青色全息原理示意图（与人体和实物分层，无真实照射画面）"},
	{"解剖人体", "悬浮青色全息原理示意图（与人体和实物分层，无切开画面）"},
	{"切开皮肤", "悬浮青色全息表层示意（无切开画面）"},
	{"性感挑逗", "克制得体的戏剧张力眼神互动"},
	{"衣衫不整", "整洁得体的日常穿搭"},
}

// softenViralPromptForModeration deterministically softens high-risk visual
// trigger phrases into safe broadcast-grade cinematic framing without altering
// @图片N references or quoted dialogue lines.
func softenViralPromptForModeration(prompt string) string {
	if prompt == "" {
		return prompt
	}
	var quotes []string
	masked := viralDialogueQuotePattern.ReplaceAllStringFunc(prompt, func(q string) string {
		placeholder := fmt.Sprintf("\x00QUOTE_%d\x00", len(quotes))
		quotes = append(quotes, q)
		return placeholder
	})
	changed := false
	for _, rule := range viralSafetySoftenRules {
		if strings.Contains(masked, rule.from) {
			masked = strings.ReplaceAll(masked, rule.from, rule.to)
			changed = true
		}
	}
	for i, q := range quotes {
		masked = strings.Replace(masked, fmt.Sprintf("\x00QUOTE_%d\x00", i), q, 1)
	}
	if (changed || strings.Contains(masked, "全息") || strings.Contains(masked, "冲突")) && !strings.Contains(masked, "【影视合规安全镜头】") {
		masked += "\n【影视合规安全镜头】动作冲突与科普示意采用借位、反应反打及独立悬浮全息图层表现，服装得体，无血腥暴力或低俗画面。"
	}
	return masked
}

// submitViralTarget 提交一段；返回是否新建了任务，以及给用户看的失败说明。
func (s *Service) submitViralTarget(project *model.VideoReplicationProject, plan *VideoReplicationPlan, material *viralMaterial, t viralTarget, key, traceID string) (bool, string, error) {
	userID, projectID, params := project.UserID, project.ID, material.params
	if t.overrideParams != nil {
		params = *t.overrideParams
	}
	label := "视频"
	if t.index >= 0 {
		label = fmt.Sprintf("片段 %d", t.index+1)
	}
	// Hybrid production routing: real operation clips run our background-replacement
	// pipeline (Bria /v2/video/edit/replace_background -> local SAM 2.1 + FFmpeg harmonizer)
	// with strict no-raw-background verification and clean AI fallback if both fail.
	if t.storyboardShot.ProductionMode == ProductionModeRealClipBgReplace && t.storyboardShot.RefVideoResourceID != "" {
		return s.submitRealClipBgReplaceTarget(project, plan, material, t, key, traceID)
	}
	prompt, references := viralPruneSegmentReferences(t.prompt, material.references)
	// Strip any unused full-video reference from ai_original segments or segments
	// where the planner did not authorize motion-video reference (prevents raw
	// shooting background leakage across scenes!).
	useRefVideos := t.allowRefVideo && len(material.videos) > 0 && params.ReferenceMode != "first_frame" && params.ReferenceMode != "text_only"
	if !useRefVideos {
		prompt = viralVideoMention.ReplaceAllString(prompt, "")
	}
	tailFrame, tailRun := "", ""
	prepareFailure := ""
	explicitFirstFrame := false
	if t.tail != nil && t.chainFromPrev && params.ReferenceMode != "text_only" {
		tailRun = t.tail.ID
		tail, err := s.extractDramaTailFrame(userID, t.tail.OutputResourceID, 0)
		if err != nil {
			prepareFailure = "上一段尾帧抽取失败：" + err.Error()
		} else {
			tailFrame = tail
			role := "reference"
			if params.ReferenceMode == "first_frame" {
				role, explicitFirstFrame = "first_frame", true
				references = []map[string]string{{"resourceId": tail, "role": role, "category": "tail_frame"}}
			} else {
				// MiniMax's direct protocol supports a first frame alongside subject images.
				// Don't assume the same contract on a logical model whose channel can change.
				if params.LogicalModelID == "" && !useRefVideos && len(material.voices) == 0 {
					if channel, err := s.repo.ChannelModelByKey(params.ChannelID, params.Model); err == nil && channel.Protocol == model.ChannelInterfaceMiniMaxVideo && viralCatalogModelFamily(*channel) == VideoReplicationKnowledgeMiniMax {
						role, explicitFirstFrame = "first_frame", true
					}
				}
				references = append(append([]map[string]string{}, references...), map[string]string{"resourceId": tail, "role": role, "category": "tail_frame"})
			}
		}
	}
	switch params.ReferenceMode {
	case "first_frame":
		if tailFrame == "" {
			if len(references) > 0 {
				first := references[0]
				first["role"] = "first_frame"
				references = []map[string]string{first}
			} else {
				references = nil
			}
		}
		if viralImageSheetMention.MatchString(prompt) {
			assets := make([]model.VideoReplicationAsset, 0, len(material.references))
			for _, ref := range material.references {
				assets = append(assets, model.VideoReplicationAsset{ResourceID: ref["resourceId"]})
			}
			prompt = viralExpandImageMentions(prompt, assets, nil, true, tailFrame != "")
		}
	case "text_only":
		references = nil
		if viralImageSheetMention.MatchString(prompt) {
			assets := make([]model.VideoReplicationAsset, 0, len(material.references))
			for _, ref := range material.references {
				assets = append(assets, model.VideoReplicationAsset{ResourceID: ref["resourceId"]})
			}
			prompt = viralExpandImageMentions(prompt, assets, nil, false, false)
		}
	}
	tailIndex := len(references)
	if explicitFirstFrame {
		tailIndex = 0
	}
	prompt = softenViralPromptForModeration(prompt)
	prompt = viralFinalPrompt(prompt, tailFrame != "", tailIndex, params)
	taskReferences := []workbench.TaskReference{}
	for _, reference := range references {
		taskReferences = append(taskReferences, workbench.TaskReference{ResourceID: reference["resourceId"], Kind: "image", Role: reference["role"]})
	}
	if params.GenerateAudio {
		for _, voice := range material.voices {
			taskReferences = append(taskReferences, workbench.TaskReference{ResourceID: voice, Kind: "audio", Role: "reference"})
		}
	}
	traceReferences := append([]map[string]string{}, references...)
	if useRefVideos {
		for _, video := range material.videos {
			taskReferences = append(taskReferences, workbench.TaskReference{ResourceID: video, Kind: "video", Role: "reference"})
			traceReferences = append(traceReferences, map[string]string{"resourceId": video, "role": "reference", "category": model.VideoReplicationAssetReferenceVideo, "kind": "video"})
		}
	}
	runParams, _ := json.Marshal(videoReplicationRunParameters{Seconds: t.seconds, Ratio: params.Ratio, Resolution: params.Resolution, Model: params.Model, ModelLabel: params.ModelLabel, VideoType: "viral", References: traceReferences, Mentions: []VideoReplicationMention{}, Strategy: plan.Strategy, TailFrame: tailFrame, TailRun: tailRun, RetryPrompt: t.retryPrompt})
	run := &model.VideoReplicationShotRun{ID: newID(), ProjectID: projectID, UserID: userID, ShotID: t.shotID, IdempotencyKey: key + ":" + t.shotID, Status: model.VideoReplicationRunSubmitting, Prompt: prompt, ParametersJSON: string(runParams)}
	if prepareFailure != "" {
		run.Status, run.Error = model.VideoReplicationRunFailed, clipText(prepareFailure, 400)
	}
	created, err := s.repo.ReserveVideoReplicationRun(run)
	if err != nil || !created {
		return false, "", err
	}
	if prepareFailure != "" {
		return false, label + "：" + prepareFailure, nil
	}
	request := viralVideoTask(params, prompt, t.seconds, taskReferences)
	task, err := s.CreateWorkbenchTask(userID, request, traceID, run.ID)
	if err != nil {
		message := err.Error()
		_ = s.repo.UpdateVideoReplicationRun(run.ID, map[string]any{"status": model.VideoReplicationRunFailed, "error": "提交失败（未扣费）：" + clipText(message, 400)})
		return false, label + "：" + message, nil
	}
	_ = s.repo.UpdateVideoReplicationRun(run.ID, map[string]any{"task_id": task.ID, "status": videoReplicationRunStatus(task.Status)})
	return true, "", nil
}

func wrapViralModelUnavailable(err error) error {
	if err == nil {
		return nil
	}
	var appErr *AppError
	if errors.As(err, &appErr) {
		return err
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return BadAuthRequest("所选视频模型已停用或不存在，请切换其他可用视频模型")
	}
	msg := err.Error()
	for _, marker := range []string{"系统渠道不存在或已停用", "未授权该模型", "尚未配置请求协议", "模型未配置"} {
		if strings.Contains(msg, marker) {
			return BadAuthRequest("所选视频模型当前不可用（" + msg + "），请切换其他可用视频模型")
		}
	}
	return err
}

func videoReferenceMinEdge(family, modelKey string) int {
	// 极小图标（< 64px）缺乏可识别的商品/人物结构，提前拦截；
	// 常规电商小图（如 200~350px 缩略图）及长条三视图在视频任务水合阶段会自动无损放大与补白适配。
	_ = family
	_ = modelKey
	return 64
}

func validateVideoReferenceImageDimensions(assets []model.VideoReplicationAsset, family, modelKey string) error {
	minEdge := videoReferenceMinEdge(family, modelKey)
	for _, asset := range assets {
		if asset.Category == model.VideoReplicationAssetReferenceVideo || asset.Category == model.VideoReplicationAssetVoiceAudio {
			continue
		}
		if asset.Width > 0 && asset.Height > 0 && (asset.Width < minEdge || asset.Height < minEdge) {
			return BadAuthRequest(fmt.Sprintf("参考图「%s」尺寸为 %d×%d 像素，所选模型要求宽高至少 %d×%d 像素，请更换更清晰的图片后重试", firstNonEmpty(asset.Name, "素材"), asset.Width, asset.Height, minEdge, minEdge))
		}
	}
	return nil
}

// viralAutoRunFailure 提取剧本创作/爆款策划生成项目已失败的片段报错，避免误走视频复刻重试覆盖真实错误。
func (s *Service) viralAutoRunFailure(project *model.VideoReplicationProject, plan *VideoReplicationPlan, storyboard *VideoReplicationStoryboard) string {
	runs, err := s.repo.VideoReplicationRuns(project.UserID, project.ID)
	if err != nil {
		return ""
	}
	succeeded, pending, failedErr := map[string]bool{}, map[string]bool{}, map[string]string{}
	for _, run := range runs {
		if run.Kind == "voice" {
			continue
		}
		if run.Status == model.VideoReplicationRunCancelled {
			return ""
		}
		if run.Status == model.VideoReplicationRunSucceeded && run.OutputResourceID != "" {
			succeeded[run.ShotID] = true
			continue
		}
		if run.Status == model.VideoReplicationRunFailed {
			failedErr[run.ShotID] = run.Error
			continue
		}
		pending[run.ShotID] = true
	}
	if plan != nil && plan.Strategy == VideoReplicationStrategyNative {
		if !succeeded[videoReplicationNativeShotID] && !pending[videoReplicationNativeShotID] {
			if msg, failed := failedErr[videoReplicationNativeShotID]; failed {
				return fmt.Sprintf("视频生成失败：%s", firstNonEmpty(msg, "上游未返回原因"))
			}
		}
		return ""
	}
	for index, shot := range storyboard.Shots {
		if succeeded[shot.ID] || pending[shot.ID] {
			continue
		}
		if msg, failed := failedErr[shot.ID]; failed {
			return fmt.Sprintf("第 %d 段生成失败：%s", index+1, firstNonEmpty(msg, "上游未返回原因"))
		}
	}
	return ""
}
