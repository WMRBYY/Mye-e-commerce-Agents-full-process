package app

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type MarketingExistingPlatformCopy struct {
	Title        string   `json:"title,omitempty"`
	Description  string   `json:"description,omitempty"`
	Hashtags     []string `json:"hashtags,omitempty"`
	CoverTitle   string   `json:"coverTitle,omitempty"`
	LockedFields []string `json:"lockedFields,omitempty"` // ["title", "description", "hashtags", "coverTitle", "all"]
}

type MarketingCopywritingRequest struct {
	AssetID         string                                   `json:"assetId"`
	Platforms       []string                                 `json:"platforms"`
	ProductName     string                                   `json:"productName,omitempty"`
	SellingPoints   []string                                 `json:"sellingPoints,omitempty"`
	Material        string                                   `json:"material,omitempty"`
	TargetAudience  string                                   `json:"targetAudience,omitempty"`
	Tone            string                                   `json:"tone,omitempty"`
	Language        string                                   `json:"language,omitempty"`
	UserNotes       string                                   `json:"userNotes,omitempty"`
	AnalyzeVisuals  bool                                     `json:"analyzeVisuals,omitempty"`
	FrameDataURL    string                                   `json:"frameDataUrl,omitempty"`
	ExistingContent map[string]MarketingExistingPlatformCopy `json:"existingContent,omitempty"`
}

type MarketingPlatformGeneratedCopy struct {
	Platform               string   `json:"platform"`
	PlatformName           string   `json:"platformName"`
	Title                  string   `json:"title"`
	Description            string   `json:"description"`
	Hashtags               []string `json:"hashtags"`
	CoverTitle             string   `json:"coverTitle"`
	CoverPrompt            string   `json:"coverPrompt"`
	RecommendedPublishTime string   `json:"recommendedPublishTime"`
	RecommendedTimeNote    string   `json:"recommendedTimeNote"`
	ContentDisclosure      string   `json:"contentDisclosure"`
	Warnings               []string `json:"warnings"`
	PreservedLocks         []string `json:"preservedLocks,omitempty"`
}

type MarketingCopywritingResponse struct {
	AssetID         string                           `json:"assetId"`
	EvidenceSources []string                         `json:"evidenceSources"`
	VisionAnalyzed  bool                             `json:"visionAnalyzed"`
	VisionMode      string                           `json:"visionMode,omitempty"`
	VisualSummary   string                           `json:"visualSummary,omitempty"`
	KeyElements     []string                         `json:"keyElements,omitempty"`
	SourceNotice    string                           `json:"sourceNotice"`
	ModelUsed       string                           `json:"modelUsed"`
	Items           []MarketingPlatformGeneratedCopy `json:"items"`
}

const marketingCopySystemPrompt = `你是 MeiyeAI 资深多平台视频内容策划、电商种草与社媒分发专家。
请严格依据用户提供的【真实已核实素材信息与视频画面理解摘要】为每个目标平台独立撰写符合其社区生态、字数规范与合规红线的发布文案。

硬性红线（必须严格遵守）：
1. 忠实于真实视频画面内容！如果视频画面是职场故事、情感短剧、生活Vlog、穿搭出行或实景记录（未提供具体带货商品名），必须完全围绕视频真实的人物动作、场景氛围、剧情主题与情绪共鸣创作，严禁强行套用无关的泛化电商商品模板，也严禁把「上传视频 12-18 05:52」这类系统时间戳文件名当成作品标题或商品名！
2. 若提供了商品名称或商品卖点，则将真实视频画面呈现与已核实商品卖点自然融合；严禁编造素材中未提供的商品功能、权威认证（如 FDA/3C/CE/临床检测报告）、具体材质参数、历史销量或虚假用户好评。
3. 严禁编造虚假的第一人称亲身长期试用经历（如“我用了三个月治好了…”）；应采用真实画面呈现、剧情共鸣、客观商品展示或场景痛点切入口吻。
4. 若输入未包含真实视频画面分析，绝不假装已经“亲眼看过视频第几秒的细节”，只基于提供的剧本分镜、商品信息与提示词创作。
5. 国内短视频平台（抖音、小红书、快手、微信视频号）正文中严禁出现任何 http/https 网址、微信号或“加微/私信领链接”等违规导流词。
6. YouTube 标题与简介严禁包含 < 或 > 字符；微信视频号短标题必须严格为 6~16 个字符；小红书标题严格 ≤20 字；抖音标题严格 ≤30 字。
7. 推荐发布时间（recommendedPublishTime）仅作为行业通用活跃时段参考建议，必须在文案外保持客观。
8. 必须仅输出合法 JSON 对象，格式为：
{
  "items": [
    {
      "platform": "平台ID",
      "title": "符合字数限制且紧扣视频真实内容的标题（无标题字段的平台返回空字符串）",
      "description": "符合该平台风格且紧扣视频真实画面/卖点的发布正文（不含尾部的#话题，话题统一放入hashtags数组）",
      "hashtags": ["话题1", "话题2"],
      "coverTitle": "紧扣视频核心画面的封面大字建议（6-12字，手机缩略图一眼可读）",
      "coverPrompt": "紧扣视频真实人物/主体/场景构图的封面视觉描述",
      "recommendedPublishTime": "建议发布时间段，例如 工作日 18:30-20:30（通用活跃时段建议）",
      "contentDisclosure": "建议勾选的内容/原创/AI辅助声明",
      "warnings": ["需要发布前人工核实的事项"]
    }
  ]
}`

var suspiciousFabricationPatterns = []struct {
	keyword string
	warning string
}{
	{"销量破", "检测到销量表述，请确认具备真实后台销售凭证，否则务必删除以免违反广告法"},
	{"全网第一", "检测到极限词「全网第一」，违反广告法与平台审核规则，请修改"},
	{"国家级", "检测到「国家级」最高级/权威背书表述，请核实资质或删除"},
	{"权威检测", "检测到检测报告背书表述，若无对应报告编号请在发布前移除"},
	{"亲测一个月", "检测到疑似虚构长期亲身使用表述，建议改为真实展示口吻"},
	{"治好了", "检测到医疗功效暗示表述，严禁用于普通商品宣传"},
}

// GenerateMarketingCopywriting 调用现有 AI 网关生成多平台独立文案，保留锁定字段并执行真实性守卫。
func (s *Service) GenerateMarketingCopywriting(ctx context.Context, actorUserID, teamID string, req MarketingCopywritingRequest) (*MarketingCopywritingResponse, error) {
	ownerKey, _, err := s.marketingScope(actorUserID, teamID)
	if err != nil {
		return nil, err
	}
	setting, _, settingErr := s.loadStoredMarketingWorkbenchSetting()
	if settingErr != nil {
		return nil, settingErr
	}
	if !setting.Enabled {
		return nil, Forbidden("管理员已关闭营销工作台功能")
	}
	if !setting.CopywritingEnabled {
		return nil, Forbidden("管理员已关闭营销工作台 AI 平台文案适配功能")
	}
	asset, err := s.ResolveMarketingAsset(actorUserID, teamID, req.AssetID)
	if err != nil {
		return nil, err
	}
	if len(req.Platforms) == 0 {
		return nil, BadAuthRequest("请至少选择一个目标发布平台")
	}

	targetCaps := make([]MarketingPlatformCapabilities, 0, len(req.Platforms))
	seenPlat := make(map[string]struct{})
	for _, rawP := range req.Platforms {
		cap, ok := s.MarketingPlatformByID(rawP)
		if !ok {
			return nil, BadAuthRequest("不支持的目标平台：" + rawP)
		}
		if _, dup := seenPlat[cap.ID]; dup {
			continue
		}
		seenPlat[cap.ID] = struct{}{}
		targetCaps = append(targetCaps, cap)
	}

	// 汇总真实素材证据链，明确标注信息来源（绝不把自动上传文件名误当成商品名，也绝不假装看过未分析的视频）
	nonPlaceholderAssetTitle := ""
	if !isAutoPlaceholderVideoTitle(asset.Title) {
		nonPlaceholderAssetTitle = asset.Title
	}
	cleanReqProd := strings.TrimSpace(req.ProductName)
	if isAutoPlaceholderVideoTitle(cleanReqProd) {
		cleanReqProd = ""
	}
	productName := firstNonEmptyMarketing(cleanReqProd, asset.ProductInfo.Name, nonPlaceholderAssetTitle)
	material := firstNonEmptyMarketing(req.Material, asset.ProductInfo.Material)
	audience := firstNonEmptyMarketing(req.TargetAudience, asset.ProductInfo.TargetAudience)
	sellingPoints := appendUniqueStrings(nil, req.SellingPoints...)
	sellingPoints = appendUniqueStrings(sellingPoints, asset.ProductInfo.SellingPoints...)

	evidence := []string{fmt.Sprintf("视频基础元数据（来源：%s，时长：%.1f秒，分辨率：%d×%d）", asset.SourceLabel, asset.Duration, asset.Width, asset.Height)}
	if productName != "" {
		evidence = append(evidence, "商品/作品主题名称")
	}
	if len(sellingPoints) > 0 {
		evidence = append(evidence, "已确认商品卖点")
	}
	if material != "" {
		evidence = append(evidence, "商品材质说明")
	}
	if asset.Prompt != "" {
		evidence = append(evidence, "视频原始创作提示词")
	}
	if asset.Script.Summary != "" || asset.Script.Hook != "" || asset.Script.Dialogue != "" {
		evidence = append(evidence, "视频策划剧本与口播台词")
	}
	if len(asset.Script.Shots) > 0 {
		evidence = append(evidence, fmt.Sprintf("视频分镜结构（共%d镜）", len(asset.Script.Shots)))
	}
	if strings.TrimSpace(req.UserNotes) != "" {
		evidence = append(evidence, "用户补充说明")
	}

	// 多模态完整视频 + 多时间点关键帧理解（真正让后台 qwen3.8-omni-flash / gemini 看懂视频内容）
	var visionImages []string
	var visualDigest *MarketingVideoVisualDigest
	visionAnalyzed := false
	visionMode := ""
	visualSummary := ""
	var keyElements []string

	if req.AnalyzeVisuals {
		if d, dErr := s.analyzeMarketingVideoScene(ctx, actorUserID, ownerKey, asset, setting, req.FrameDataURL, productName); dErr == nil && d != nil && strings.TrimSpace(d.VisualSummary) != "" {
			visualDigest = d
			visionAnalyzed = true
			visionMode = d.VisionMode
			visualSummary = d.VisualSummary
			keyElements = d.KeyElements
			if len(d.Keyframes) > 0 {
				visionImages = append(visionImages, d.Keyframes...)
			}
		}
		if len(visionImages) == 0 {
			visionImages = s.sampleMarketingVideoKeyframes(ctx, ownerKey, asset, req.FrameDataURL)
			if len(visionImages) > 0 {
				visionAnalyzed = true
				if visionMode == "" {
					visionMode = "multi_keyframes"
				}
			}
		}
		if len(visionImages) > 3 {
			visionImages = visionImages[:3]
		}
	}

	textCandidates, invokeErr := s.resolveMarketingTextCandidatesForSetting(actorUserID, setting, len(visionImages) > 0)
	if invokeErr != nil && len(visionImages) > 0 {
		// 降级为纯文本规划模型（若 visualDigest 已成功提取，纯文本模型依然能拿到完整视频画面摘要！）
		visionImages = nil
		if visualDigest == nil {
			visionAnalyzed = false
			visionMode = ""
		}
		textCandidates, invokeErr = s.resolveMarketingTextCandidatesForSetting(actorUserID, setting, false)
	}
	if invokeErr != nil || len(textCandidates) == 0 {
		if invokeErr != nil {
			return nil, invokeErr
		}
		return nil, ecommerceErr("UNAVAILABLE", "当前环境尚未配置可用的平台文案模型，请管理员在「后台 → 营销工作台」配置文本 API 或模型")
	}
	if visionAnalyzed {
		switch visionMode {
		case "full_video":
			evidence = append(evidence, "原视频全片多模态大模型画面与音轨理解")
		case "multi_keyframes":
			evidence = append(evidence, "原视频多时间点关键帧多模态视觉解析")
		default:
			evidence = append(evidence, "视频封面/商品实拍画面多模态视觉识别")
		}
	}

	sourceNotice := "本次文案基于：" + strings.Join(evidence, "、") + " 生成。"
	if !visionAnalyzed {
		sourceNotice += "（未开启视频多模态视觉理解，文案严格依据已有商品资料、剧本分镜与补充说明生成，建议勾选「多模态视频理解」以贴合画面。）"
	}

	promptBuilder := buildMarketingCopyUserPrompt(asset, targetCaps, productName, sellingPoints, material, audience, req.Tone, req.Language, req.UserNotes, visionAnalyzed, visualDigest)
	sysPrompt := marketingCopySystemPrompt
	if setting.Text.SystemPromptAppend != "" {
		sysPrompt = sysPrompt + "\n\n【站点管理员补充文案规范】\n" + setting.Text.SystemPromptAppend
	}

	var aiParsed struct {
		Items []MarketingPlatformGeneratedCopy `json:"items"`
	}

	modelName := textCandidates[0].ModelName
	if textCandidates[0].Config.Mode == "mock" {
		aiParsed.Items = buildDeterministicGroundedCopy(asset, targetCaps, productName, sellingPoints, material, audience, req.Language, visualDigest)
	} else {
		var lastCallErr error
		succeeded := false
		for _, cand := range textCandidates {
			aiParsed.Items = nil
			if callErr := s.ecommerceChatJSON(ctx, cand.Config, "marketing-copywriting", sysPrompt, promptBuilder, visionImages, &aiParsed); callErr != nil {
				lastCallErr = callErr
				continue
			}
			modelName = cand.ModelName
			succeeded = true
			break
		}
		// 如果带图请求在部分兼容网关失败，但已有 visualDigest 文字摘要，自动用纯文本 + 画面摘要兜底重试一次
		if !succeeded && len(visionImages) > 0 && visualDigest != nil {
			if fallbackCands, fbErr := s.resolveMarketingTextCandidatesForSetting(actorUserID, setting, false); fbErr == nil {
				for _, cand := range fallbackCands {
					aiParsed.Items = nil
					if callErr := s.ecommerceChatJSON(ctx, cand.Config, "marketing-copywriting", sysPrompt, promptBuilder, nil, &aiParsed); callErr != nil {
						lastCallErr = callErr
						continue
					}
					modelName = cand.ModelName
					succeeded = true
					break
				}
			}
		}
		if !succeeded {
			return nil, ecommerceErr("UPSTREAM_ERROR", "AI 多平台营销文案生成失败："+lastCallErr.Error())
		}
	}

	byPlat := make(map[string]MarketingPlatformGeneratedCopy, len(aiParsed.Items))
	for _, item := range aiParsed.Items {
		byPlat[normalizeMarketingPlatformID(item.Platform)] = item
	}

	verifiedCorpus := strings.Join([]string{productName, material, strings.Join(sellingPoints, " "), asset.Prompt, asset.Script.Summary, asset.Script.Dialogue, req.UserNotes, visualSummary}, "\n")
	now := time.Now()
	finalItems := make([]MarketingPlatformGeneratedCopy, 0, len(targetCaps))

	for _, cap := range targetCaps {
		gen := postProcessGeneratedPlatformCopy(byPlat[cap.ID], cap, productName, visualSummary, req.ExistingContent, verifiedCorpus, now)
		finalItems = append(finalItems, gen)
	}

	return &MarketingCopywritingResponse{
		AssetID:         asset.AssetID,
		EvidenceSources: evidence,
		VisionAnalyzed:  visionAnalyzed,
		VisionMode:      visionMode,
		VisualSummary:   visualSummary,
		KeyElements:     keyElements,
		SourceNotice:    sourceNotice,
		ModelUsed:       modelName,
		Items:           finalItems,
	}, nil
}

func postProcessGeneratedPlatformCopy(
	gen MarketingPlatformGeneratedCopy,
	cap MarketingPlatformCapabilities,
	productName string,
	visualSummary string,
	existingContent map[string]MarketingExistingPlatformCopy,
	verifiedCorpus string,
	now time.Time,
) MarketingPlatformGeneratedCopy {
	gen.Platform = cap.ID
	gen.PlatformName = cap.Name

	fallbackSubject := productName
	if fallbackSubject == "" && visualSummary != "" {
		fallbackSubject = clampRunes(visualSummary, 14)
	}

	gen.Hashtags = sanitizeGeneratedHashtags(gen.Hashtags, cap.Limits.MaxHashtags, cap.Limits.MaxSingleTagRunes)
	if cap.Limits.TitleMaxRunes == 0 {
		gen.Title = ""
	} else {
		gen.Title = clampMarketingTitle(gen.Title, fallbackSubject, cap)
	}
	if cap.Limits.ForbidAngleBrackets {
		gen.Title = strings.NewReplacer("<", "‹", ">", "›").Replace(gen.Title)
		gen.Description = strings.NewReplacer("<", "‹", ">", "›").Replace(gen.Description)
	}
	if cap.Limits.DescriptionMaxRunes > 0 && utf8.RuneCountInString(gen.Description) > cap.Limits.DescriptionMaxRunes {
		r := []rune(gen.Description)
		gen.Description = string(r[:cap.Limits.DescriptionMaxRunes])
	}
	if strings.TrimSpace(gen.RecommendedPublishTime) == "" {
		gen.RecommendedPublishTime = defaultRecommendedTimeHint(cap.ID)
	}
	gen.RecommendedTimeNote = "建议发布时间基于平台常规活跃时段提供参考建议，非您账号的真实历史受众统计。"
	if strings.TrimSpace(gen.ContentDisclosure) == "" && len(cap.Limits.DisclosureOptions) > 0 {
		gen.ContentDisclosure = cap.Limits.DisclosureOptions[0]
	}

	if prev, ok := existingContent[cap.ID]; ok && len(prev.LockedFields) > 0 {
		locks := make(map[string]bool, len(prev.LockedFields))
		for _, lf := range prev.LockedFields {
			locks[lf] = true
		}
		if locks["all"] || locks["title"] {
			gen.Title = prev.Title
			gen.PreservedLocks = appendUniqueStrings(gen.PreservedLocks, "title")
		}
		if locks["all"] || locks["description"] {
			gen.Description = prev.Description
			gen.PreservedLocks = appendUniqueStrings(gen.PreservedLocks, "description")
		}
		if locks["all"] || locks["hashtags"] {
			gen.Hashtags = prev.Hashtags
			gen.PreservedLocks = appendUniqueStrings(gen.PreservedLocks, "hashtags")
		}
		if (locks["all"] || locks["coverTitle"]) && prev.CoverTitle != "" {
			gen.CoverTitle = prev.CoverTitle
			gen.PreservedLocks = appendUniqueStrings(gen.PreservedLocks, "coverTitle")
		}
	}

	gen.Warnings = verifyGeneratedCopyWarnings(cap, gen, verifiedCorpus, now)
	return gen
}

// StreamMarketingCopywriting 支持按平台并行生成并通过回调（SSE）逐平台实时流式推送结果：
// 先输出完整视频理解摘要（vision_ready），再按平台就绪顺序逐个推送（platform_item），最后推送完整聚合结果（done）。
func (s *Service) StreamMarketingCopywriting(
	ctx context.Context,
	actorUserID, teamID string,
	req MarketingCopywritingRequest,
	emit func(event string, data any) error,
) (*MarketingCopywritingResponse, error) {
	ownerKey, _, err := s.marketingScope(actorUserID, teamID)
	if err != nil {
		return nil, err
	}
	setting, _, settingErr := s.loadStoredMarketingWorkbenchSetting()
	if settingErr != nil {
		return nil, settingErr
	}
	if !setting.Enabled {
		return nil, Forbidden("管理员已关闭营销工作台功能")
	}
	if !setting.CopywritingEnabled {
		return nil, Forbidden("管理员已关闭营销工作台 AI 平台文案适配功能")
	}
	asset, err := s.ResolveMarketingAsset(actorUserID, teamID, req.AssetID)
	if err != nil {
		return nil, err
	}
	if len(req.Platforms) == 0 {
		return nil, BadAuthRequest("请至少选择一个目标发布平台")
	}

	targetCaps := make([]MarketingPlatformCapabilities, 0, len(req.Platforms))
	seenPlat := make(map[string]struct{})
	for _, rawP := range req.Platforms {
		cap, ok := s.MarketingPlatformByID(rawP)
		if !ok {
			return nil, BadAuthRequest("不支持的目标平台：" + rawP)
		}
		if _, dup := seenPlat[cap.ID]; dup {
			continue
		}
		seenPlat[cap.ID] = struct{}{}
		targetCaps = append(targetCaps, cap)
	}

	var emitMu sync.Mutex
	safeEmit := func(event string, payload any) {
		if emit == nil {
			return
		}
		emitMu.Lock()
		defer emitMu.Unlock()
		_ = emit(event, payload)
	}

	nonPlaceholderAssetTitle := ""
	if !isAutoPlaceholderVideoTitle(asset.Title) {
		nonPlaceholderAssetTitle = asset.Title
	}
	cleanReqProd := strings.TrimSpace(req.ProductName)
	if isAutoPlaceholderVideoTitle(cleanReqProd) {
		cleanReqProd = ""
	}
	productName := firstNonEmptyMarketing(cleanReqProd, asset.ProductInfo.Name, nonPlaceholderAssetTitle)
	material := firstNonEmptyMarketing(req.Material, asset.ProductInfo.Material)
	audience := firstNonEmptyMarketing(req.TargetAudience, asset.ProductInfo.TargetAudience)
	sellingPoints := appendUniqueStrings(nil, req.SellingPoints...)
	sellingPoints = appendUniqueStrings(sellingPoints, asset.ProductInfo.SellingPoints...)

	evidence := []string{fmt.Sprintf("视频基础元数据（来源：%s，时长：%.1f秒，分辨率：%d×%d）", asset.SourceLabel, asset.Duration, asset.Width, asset.Height)}
	if productName != "" {
		evidence = append(evidence, "商品/作品主题名称")
	}
	if len(sellingPoints) > 0 {
		evidence = append(evidence, "已确认商品卖点")
	}
	if material != "" {
		evidence = append(evidence, "商品材质说明")
	}
	if asset.Prompt != "" {
		evidence = append(evidence, "视频原始创作提示词")
	}
	if asset.Script.Summary != "" || asset.Script.Hook != "" || asset.Script.Dialogue != "" {
		evidence = append(evidence, "视频策划剧本与口播台词")
	}
	if len(asset.Script.Shots) > 0 {
		evidence = append(evidence, fmt.Sprintf("视频分镜结构（共%d镜）", len(asset.Script.Shots)))
	}
	if strings.TrimSpace(req.UserNotes) != "" {
		evidence = append(evidence, "用户补充说明")
	}

	var visionImages []string
	var visualDigest *MarketingVideoVisualDigest
	visionAnalyzed := false
	visionMode := ""
	visualSummary := ""
	var keyElements []string

	if req.AnalyzeVisuals {
		safeEmit("stage", map[string]any{
			"stage":   "video_understanding",
			"message": "多模态视频大模型正在观看并解析视频画面剧情与主体…",
			"total":   len(targetCaps),
		})
		if d, dErr := s.analyzeMarketingVideoScene(ctx, actorUserID, ownerKey, asset, setting, req.FrameDataURL, productName); dErr == nil && d != nil && strings.TrimSpace(d.VisualSummary) != "" {
			visualDigest = d
			visionAnalyzed = true
			visionMode = d.VisionMode
			visualSummary = d.VisualSummary
			keyElements = d.KeyElements
			if len(d.Keyframes) > 0 {
				visionImages = append(visionImages, d.Keyframes...)
			}
			safeEmit("vision_ready", map[string]any{
				"visionMode":      d.VisionMode,
				"visualSummary":   d.VisualSummary,
				"keyElements":     d.KeyElements,
				"contentCategory": d.ContentCategory,
				"modelUsed":       d.ModelUsed,
			})
		}
		if len(visionImages) == 0 {
			visionImages = s.sampleMarketingVideoKeyframes(ctx, ownerKey, asset, req.FrameDataURL)
			if len(visionImages) > 0 {
				visionAnalyzed = true
				if visionMode == "" {
					visionMode = "multi_keyframes"
				}
			}
		}
		if len(visionImages) > 2 {
			visionImages = visionImages[:2]
		}
	}

	// 当 visualDigest 已经完整提炼了视频画面与台词摘要后，分平台并发撰写优先使用纯文本极速模型（更快且零重复传图开销）；若无纯文本模型则回退多模态候选
	preferVisionForCopy := len(visionImages) > 0 && visualDigest == nil
	textCandidates, invokeErr := s.resolveMarketingTextCandidatesForSetting(actorUserID, setting, preferVisionForCopy)
	if (invokeErr != nil || len(textCandidates) == 0) && preferVisionForCopy {
		visionImages = nil
		textCandidates, invokeErr = s.resolveMarketingTextCandidatesForSetting(actorUserID, setting, false)
	}
	if invokeErr != nil || len(textCandidates) == 0 {
		if invokeErr != nil {
			return nil, invokeErr
		}
		return nil, ecommerceErr("UNAVAILABLE", "当前环境尚未配置可用的平台文案模型，请管理员在「后台 → 营销工作台」配置文本 API 或模型")
	}

	if visionAnalyzed {
		switch visionMode {
		case "full_video":
			evidence = append(evidence, "原视频全片多模态大模型画面与音轨理解")
		case "multi_keyframes":
			evidence = append(evidence, "原视频多时间点关键帧多模态视觉解析")
		default:
			evidence = append(evidence, "视频封面/商品实拍画面多模态视觉识别")
		}
	}
	sourceNotice := "本次文案基于：" + strings.Join(evidence, "、") + " 生成。"
	if !visionAnalyzed {
		sourceNotice += "（未开启视频多模态视觉理解，文案严格依据已有商品资料、剧本分镜与补充说明生成。）"
	}

	sysPrompt := marketingCopySystemPrompt
	if setting.Text.SystemPromptAppend != "" {
		sysPrompt = sysPrompt + "\n\n【站点管理员补充文案规范】\n" + setting.Text.SystemPromptAppend
	}

	safeEmit("stage", map[string]any{
		"stage":   "platform_copywriting",
		"message": fmt.Sprintf("画面理解就绪，正在并行撰写 %d 个平台专属文案…", len(targetCaps)),
		"total":   len(targetCaps),
	})

	verifiedCorpus := strings.Join([]string{productName, material, strings.Join(sellingPoints, " "), asset.Prompt, asset.Script.Summary, asset.Script.Dialogue, req.UserNotes, visualSummary}, "\n")
	now := time.Now()

	type platResult struct {
		idx       int
		item      MarketingPlatformGeneratedCopy
		modelName string
		err       error
	}

	results := make([]platResult, len(targetCaps))
	sem := make(chan struct{}, 3)
	var wg sync.WaitGroup
	var completedMu sync.Mutex
	completedCount := 0

	imagesForCopy := visionImages
	if !preferVisionForCopy {
		imagesForCopy = nil
	}

	for idx, capItem := range targetCaps {
		wg.Add(1)
		go func(i int, cap MarketingPlatformCapabilities) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				results[i] = platResult{idx: i, err: ctx.Err()}
				return
			}

			singlePrompt := buildMarketingCopyUserPrompt(asset, []MarketingPlatformCapabilities{cap}, productName, sellingPoints, material, audience, req.Tone, req.Language, req.UserNotes, visionAnalyzed, visualDigest)
			var parsed struct {
				Items []MarketingPlatformGeneratedCopy `json:"items"`
			}
			usedModel := textCandidates[0].ModelName
			if textCandidates[0].Config.Mode == "mock" {
				parsed.Items = buildDeterministicGroundedCopy(asset, []MarketingPlatformCapabilities{cap}, productName, sellingPoints, material, audience, req.Language, visualDigest)
			} else {
				var lastErr error
				okCall := false
				for _, cand := range textCandidates {
					parsed.Items = nil
					if callErr := s.ecommerceChatJSON(ctx, cand.Config, "marketing-copywriting-stream", sysPrompt, singlePrompt, imagesForCopy, &parsed); callErr != nil {
						lastErr = callErr
						continue
					}
					usedModel = cand.ModelName
					okCall = true
					break
				}
				if !okCall {
					results[i] = platResult{idx: i, err: lastErr}
					return
				}
			}

			var rawGen MarketingPlatformGeneratedCopy
			if len(parsed.Items) > 0 {
				rawGen = parsed.Items[0]
			}
			finalItem := postProcessGeneratedPlatformCopy(rawGen, cap, productName, visualSummary, req.ExistingContent, verifiedCorpus, now)
			results[i] = platResult{idx: i, item: finalItem, modelName: usedModel}

			completedMu.Lock()
			completedCount++
			doneNow := completedCount
			completedMu.Unlock()

			safeEmit("platform_item", map[string]any{
				"item":      finalItem,
				"completed": doneNow,
				"total":     len(targetCaps),
				"modelUsed": usedModel,
			})
		}(idx, capItem)
	}
	wg.Wait()

	finalItems := make([]MarketingPlatformGeneratedCopy, 0, len(targetCaps))
	modelUsed := textCandidates[0].ModelName
	var firstErr error
	for _, r := range results {
		if r.err != nil {
			if firstErr == nil {
				firstErr = r.err
			}
			continue
		}
		if r.modelName != "" {
			modelUsed = r.modelName
		}
		finalItems = append(finalItems, r.item)
	}
	if len(finalItems) == 0 && firstErr != nil {
		return nil, ecommerceErr("UPSTREAM_ERROR", "AI 多平台营销文案生成失败："+firstErr.Error())
	}
	if visualDigest != nil && visualDigest.ModelUsed != "" && modelUsed != "" && visualDigest.ModelUsed != modelUsed {
		modelUsed = visualDigest.ModelUsed + " + " + modelUsed
	}

	resp := &MarketingCopywritingResponse{
		AssetID:         asset.AssetID,
		EvidenceSources: evidence,
		VisionAnalyzed:  visionAnalyzed,
		VisionMode:      visionMode,
		VisualSummary:   visualSummary,
		KeyElements:     keyElements,
		SourceNotice:    sourceNotice,
		ModelUsed:       modelUsed,
		Items:           finalItems,
	}
	safeEmit("done", resp)
	return resp, nil
}

func (s *Service) resolveMarketingTextConfig(userID string, preferVision bool) (ecommerceProviderConfig, string, error) {
	setting, _, err := s.loadStoredMarketingWorkbenchSetting()
	if err != nil {
		return ecommerceConfig(), "", err
	}
	cands, resErr := s.resolveMarketingTextCandidatesForSetting(userID, setting, preferVision)
	if resErr != nil || len(cands) == 0 {
		if resErr != nil {
			return ecommerceConfig(), "", resErr
		}
		return ecommerceConfig(), "", ecommerceErr("UNAVAILABLE", "当前环境尚未配置可用的文本模型，请管理员在「后台 → 营销工作台」中配置文本 API 或渠道模型")
	}
	return cands[0].Config, cands[0].ModelName, nil
}

func (s *Service) loadSmallImageDataURLForVision(ownerKey string, asset *MarketingVideoAsset) string {
	candidates := []string{}
	if asset.CoverResourceID != "" {
		candidates = append(candidates, asset.CoverResourceID)
	}
	candidates = append(candidates, asset.ProductInfo.ImageResourceIDs...)
	for _, resID := range candidates {
		res, reader, err := s.OpenResource(ownerKey, resID)
		if err != nil {
			continue
		}
		raw, readErr := io_ReadAllLimitForVision(reader, 2<<20)
		reader.Close()
		if readErr != nil || len(raw) == 0 {
			continue
		}
		mimeType := res.MimeType
		if !strings.HasPrefix(mimeType, "image/") {
			continue
		}
		return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(raw)
	}
	return ""
}

func io_ReadAllLimitForVision(r interface{ Read([]byte) (int, error) }, max int64) ([]byte, error) {
	buf := make([]byte, 0, 64*1024)
	tmp := make([]byte, 16*1024)
	var total int64
	for {
		n, err := r.Read(tmp)
		if n > 0 {
			total += int64(n)
			if total > max {
				return nil, fmt.Errorf("image exceeds vision inline limit")
			}
			buf = append(buf, tmp[:n]...)
		}
		if err != nil {
			if err.Error() == "EOF" {
				return buf, nil
			}
			return nil, err
		}
	}
}

func ioReadAllVisionHelper() {} // keep file self-contained

func (s *Service) loadSmallImageDataURLForVisionSafe(ownerKey string, asset *MarketingVideoAsset) string {
	return s.loadSmallImageDataURLForVision(ownerKey, asset)
}

func buildMarketingCopyUserPrompt(
	asset *MarketingVideoAsset,
	caps []MarketingPlatformCapabilities,
	productName string,
	sellingPoints []string,
	material, audience, tone, language, userNotes string,
	visionAnalyzed bool,
	digest *MarketingVideoVisualDigest,
) string {
	var b strings.Builder
	b.WriteString("【真实素材档案】\n")
	if !isAutoPlaceholderVideoTitle(asset.Title) {
		b.WriteString(fmt.Sprintf("- 视频原标题：%s\n", asset.Title))
	} else {
		b.WriteString("- 视频原标题：（本地上传原始文件，无预设标题，请完全依据视频真实画面内容拟定标题）\n")
	}
	b.WriteString(fmt.Sprintf("- 视频来源：%s（时长 %.1f 秒，尺寸 %d×%d）\n", asset.SourceLabel, asset.Duration, asset.Width, asset.Height))
	if productName != "" {
		b.WriteString(fmt.Sprintf("- 用户指定商品/主题名称：%s\n", productName))
	}
	if asset.ProductInfo.Category != "" {
		b.WriteString(fmt.Sprintf("- 商品类目：%s\n", asset.ProductInfo.Category))
	}
	if len(sellingPoints) > 0 {
		b.WriteString(fmt.Sprintf("- 已确认商品卖点：%s\n", strings.Join(sellingPoints, "；")))
	}
	if material != "" {
		b.WriteString(fmt.Sprintf("- 已确认商品材质：%s\n", material))
	}
	if audience != "" {
		b.WriteString(fmt.Sprintf("- 目标人群：%s\n", audience))
	}
	if asset.Prompt != "" {
		b.WriteString(fmt.Sprintf("- 原始视频生成提示词：%s\n", asset.Prompt))
	}
	if asset.Script.Hook != "" {
		b.WriteString(fmt.Sprintf("- 视频开场钩子：%s\n", asset.Script.Hook))
	}
	if asset.Script.Summary != "" {
		b.WriteString(fmt.Sprintf("- 视频剧本梗概：%s\n", asset.Script.Summary))
	}
	if asset.Script.Dialogue != "" {
		b.WriteString(fmt.Sprintf("- 视频口播/对白：%s\n", asset.Script.Dialogue))
	}
	if len(asset.Script.Shots) > 0 {
		b.WriteString(fmt.Sprintf("- 视频分镜列表：%s\n", strings.Join(asset.Script.Shots, " | ")))
	}
	if digest != nil && strings.TrimSpace(digest.VisualSummary) != "" {
		b.WriteString("\n【多模态视频大模型真实画面解析（最高优先级核心依据）】\n")
		b.WriteString(fmt.Sprintf("- 内容形态分类：%s\n", digest.ContentCategory))
		b.WriteString(fmt.Sprintf("- 真实视频画面与剧情摘要：%s\n", digest.VisualSummary))
		if len(digest.KeyElements) > 0 {
			b.WriteString(fmt.Sprintf("- 画面关键视觉事实：%s\n", strings.Join(digest.KeyElements, "；")))
		}
		if digest.SpokenOrSubtitleHint != "" {
			b.WriteString(fmt.Sprintf("- 视频字幕/口播核心句：%s\n", digest.SpokenOrSubtitleHint))
		}
		if digest.CoverHeroDescription != "" {
			b.WriteString(fmt.Sprintf("- 封面主体视觉还原基准：%s\n", digest.CoverHeroDescription))
		}
	}
	if strings.TrimSpace(userNotes) != "" {
		b.WriteString(fmt.Sprintf("- 用户补充要求：%s\n", strings.TrimSpace(userNotes)))
	}
	if strings.TrimSpace(tone) != "" {
		b.WriteString(fmt.Sprintf("- 期望语气风格：%s\n", strings.TrimSpace(tone)))
	}
	if strings.TrimSpace(language) != "" {
		b.WriteString(fmt.Sprintf("- 指定输出语言：%s（若未指定，国内平台用简体中文，海外平台用英文）\n", strings.TrimSpace(language)))
	}
	if visionAnalyzed {
		b.WriteString("- 视觉创作要求：请严格紧扣【真实视频画面与剧情摘要】中的人物动作、场景与情绪（以及用户填写的商品信息，若有）撰写标题、正文、话题与封面大字，让观众一看文案就觉得与视频画面严丝合缝！\n")
	} else {
		b.WriteString("- 视觉说明：未提供视频逐帧画面识别，请严格基于上述文字事实撰写，不得假装看到了未提及的画面细节。\n")
	}

	b.WriteString("\n【需要生成的目标平台及硬性规则】\n")
	for _, cap := range caps {
		lim := cap.Limits
		titleRule := "无独立标题字段（title 返回空串）"
		if lim.TitleMaxRunes > 0 {
			titleRule = fmt.Sprintf("%s %d~%d 字", lim.TitleLabel, lim.TitleMinRunes, lim.TitleMaxRunes)
		}
		b.WriteString(fmt.Sprintf("- platform=%q (%s)：%s；%s ≤%d 字；话题标签 ≤%d 个；外链允许=%v；风格要求：%s\n",
			cap.ID, cap.Name, titleRule, lim.DescriptionLabel, lim.DescriptionMaxRunes, lim.MaxHashtags, lim.AllowExternalLinks, cap.DefaultStylePrompt))
	}
	return b.String()
}

func buildDeterministicGroundedCopy(
	asset *MarketingVideoAsset,
	caps []MarketingPlatformCapabilities,
	productName string,
	sellingPoints []string,
	material, audience, language string,
	digest *MarketingVideoVisualDigest,
) []MarketingPlatformGeneratedCopy {
	nonPlaceholder := ""
	if !isAutoPlaceholderVideoTitle(asset.Title) {
		nonPlaceholder = asset.Title
	}
	digestHint := ""
	if digest != nil && digest.VisualSummary != "" {
		digestHint = clampRunes(digest.VisualSummary, 16)
	}
	subject := firstNonEmptyMarketing(productName, nonPlaceholder, digestHint, "本期视频实拍")
	pointText := "细节实拍与场景展示"
	if len(sellingPoints) > 0 {
		pointText = strings.Join(sellingPoints, "、")
	} else if digest != nil && len(digest.KeyElements) > 0 {
		pointText = strings.Join(digest.KeyElements, "、")
	}
	matText := ""
	if material != "" {
		matText = "材质：" + material + "。"
	}
	audText := ""
	if audience != "" {
		audText = "适合" + audience + "日常搭配与使用。"
	}
	scriptBrief := firstNonEmptyMarketing(asset.Script.Summary, asset.Script.Hook, asset.Prompt)
	if scriptBrief == "" && digest != nil {
		scriptBrief = digest.VisualSummary
	}

	items := make([]MarketingPlatformGeneratedCopy, 0, len(caps))
	for _, cap := range caps {
		isEN := strings.EqualFold(language, "en") || (language == "" && cap.Region == "global")
		var title, desc, coverTitle, coverPrompt string
		var tags []string

		if isEN {
			title = clampRunes(fmt.Sprintf("%s — Closer Look & Everyday Scene Showcase", subject), cap.Limits.TitleMaxRunes)
			desc = fmt.Sprintf("A close-up look at %s. Key highlights: %s. %s", subject, pointText, firstNonEmptyMarketing(scriptBrief, "Check out how it fits naturally into daily routines."))
			tags = []string{"VideoStory", "EverydayMoments", "SceneShowcase"}
			coverTitle = clampRunes(subject, 24)
			coverPrompt = fmt.Sprintf("Cinematic video cover for %s, high contrast typography area, aspect ratio %v", subject, cap.CoverRatios)
		} else {
			switch cap.ID {
			case "xiaohongshu":
				title = clampRunes(fmt.Sprintf("%s｜真实画面与日常场景分享", subject), 20)
				desc = fmt.Sprintf("分享一支 %s 的真实画面。\n画面重点：%s。%s%s\n%s\n你看到这一幕有什么感触？欢迎在评论区聊聊。",
					subject, pointText, matText, audText, scriptBrief)
				tags = []string{sanitizeTagWord(subject), "日常记录", "真实画面", "生活碎片"}
			case "wechat_channels":
				baseTitle := sanitizeTagWord(subject) + "真实场景分享"
				if utf8.RuneCountInString(baseTitle) < 6 {
					baseTitle = "本期视频真实场景分享"
				}
				title = clampRunes(baseTitle, 16)
				desc = fmt.Sprintf("%s 画面记录：%s。%s%s", subject, pointText, matText, audText)
				tags = []string{sanitizeTagWord(subject), "视频号日常", "真实记录"}
			case "kuaishou":
				title = clampRunes(subject+"真实记录", 30)
				desc = fmt.Sprintf("和大家分享 %s！核心看点：%s。%s%s", subject, pointText, matText, audText)
				tags = []string{sanitizeTagWord(subject), "真实实拍", "日常分享"}
			case "bilibili":
				title = clampRunes(fmt.Sprintf("【实拍记录】%s：%s", subject, pointText), 80)
				desc = fmt.Sprintf("本期视频完整呈现 %s 的真实场景表现。\n核心看点：%s\n%s%s\n%s", subject, pointText, matText, audText, scriptBrief)
				tags = []string{sanitizeTagWord(subject), "视频记录", "场景实拍", "日常观察"}
			default: // douyin etc.
				title = clampRunes(fmt.Sprintf("%s：%s", subject, pointText), 30)
				desc = fmt.Sprintf("看看 %s 的真实画面：%s。%s%s", subject, pointText, matText, audText)
				tags = []string{sanitizeTagWord(subject), "日常实拍", "场景分享"}
			}
			coverTitle = clampRunes(subject, 12)
			coverPrompt = fmt.Sprintf("%s 原视频主角与场景电影感构图，预留醒目主标题排版区", subject)
		}

		if cap.Limits.TitleMaxRunes == 0 {
			title = ""
		}
		items = append(items, MarketingPlatformGeneratedCopy{
			Platform:               cap.ID,
			PlatformName:           cap.Name,
			Title:                  title,
			Description:            strings.TrimSpace(desc),
			Hashtags:               sanitizeGeneratedHashtags(tags, cap.Limits.MaxHashtags, cap.Limits.MaxSingleTagRunes),
			CoverTitle:             coverTitle,
			CoverPrompt:            coverPrompt,
			RecommendedPublishTime: defaultRecommendedTimeHint(cap.ID),
			RecommendedTimeNote:    "建议发布时间基于平台常规活跃时段提供参考建议，非您账号的真实历史受众统计。",
			ContentDisclosure:      firstOrEmpty(cap.Limits.DisclosureOptions),
		})
	}
	return items
}

type marketingCoverPlan struct {
	CoverTitle          string
	CoverSubTag         string
	CoverPrompt         string
	SubjectMatchSummary string
	VisualSummary       string
	Frames              []string
}

func buildCoverSubjectMatchSummary(personProfile, productProfile, fallbackName string) string {
	person := clampRunes(strings.TrimSpace(personProfile), 22)
	product := clampRunes(firstNonEmptyMarketing(strings.TrimSpace(productProfile), strings.TrimSpace(fallbackName)), 22)
	switch {
	case person != "" && product != "":
		return fmt.Sprintf("人物：%s × 主体：%s", person, product)
	case product != "":
		return fmt.Sprintf("主体精修：%s", product)
	case person != "":
		return fmt.Sprintf("人物焦点：%s", person)
	default:
		return "已自动匹配原视频主角与核心产品商业构图"
	}
}

func (s *Service) generateAICoverSuggestion(
	ctx context.Context,
	userID, ownerKey string,
	asset *MarketingVideoAsset,
	setting MarketingWorkbenchSetting,
	req MarketingCoverRequest,
	ratio, prodName string,
) (marketingCoverPlan, error) {
	// 1. 先调用多模态视频大模型（qwen3.8-omni-flash / gemini）理解完整视频并结构化拆解「人物+产品+互动钩子」
	digest, _ := s.analyzeMarketingVideoScene(ctx, userID, ownerKey, asset, setting, req.FrameDataURL, prodName)
	var frames []string
	visualSummary := ""
	coverHero := ""
	personProfile := ""
	productProfile := ""
	interactionPose := ""
	ctrHook := ""
	subTag := ""
	if digest != nil {
		visualSummary = strings.TrimSpace(digest.VisualSummary)
		coverHero = strings.TrimSpace(digest.CoverHeroDescription)
		personProfile = strings.TrimSpace(digest.PersonProfile)
		productProfile = strings.TrimSpace(digest.ProductProfile)
		interactionPose = strings.TrimSpace(digest.InteractionPose)
		ctrHook = strings.TrimSpace(digest.CTRHookAngle)
		subTag = strings.TrimSpace(digest.RecommendedSubTag)
		if len(digest.Keyframes) > 0 {
			frames = append(frames, digest.Keyframes...)
		}
	}
	if len(frames) == 0 {
		frames = s.sampleMarketingVideoKeyframes(ctx, ownerKey, asset, req.FrameDataURL)
	}

	cands, err := s.resolveMarketingTextCandidatesForSetting(userID, setting, len(frames) > 0)
	if (err != nil || len(cands) == 0) && len(frames) > 0 {
		cands, err = s.resolveMarketingTextCandidatesForSetting(userID, setting, false)
	}
	fallbackLabel := prodName
	if fallbackLabel == "" && visualSummary != "" {
		fallbackLabel = clampRunes(visualSummary, 10)
	}
	if fallbackLabel == "" && !isAutoPlaceholderVideoTitle(asset.Title) {
		fallbackLabel = asset.Title
	}
	if fallbackLabel == "" {
		fallbackLabel = "精选好物实拍"
	}
	if subTag == "" {
		subTag = "高定实拍"
	}

	sellingPoints := appendUniqueStrings(nil, asset.ProductInfo.SellingPoints...)
	sellingPoints = appendUniqueStrings(sellingPoints, req.SellingPoints...)
	material := firstNonEmptyMarketing(req.Material, asset.ProductInfo.Material)
	audience := firstNonEmptyMarketing(req.TargetAudience, asset.ProductInfo.TargetAudience)
	matchSummary := buildCoverSubjectMatchSummary(personProfile, productProfile, fallbackLabel)

	if err != nil || len(cands) == 0 || cands[0].Config.Mode == "mock" {
		title := clampRunes(fallbackLabel+"｜一眼种草", 12)
		hero := firstNonEmptyMarketing(coverHero, visualSummary, fallbackLabel)
		pose := firstNonEmptyMarketing(interactionPose, "黄金三角前景互动构图，人物表情生动自然并突出产品质感细节")
		prompt := fmt.Sprintf("商业杂志级高点击率短视频封面大片，比例 %s。核心主体融合：%s。互动构图：%s。灯光升级：电影级暖色主光搭配柔和轮廓边缘光，清晰分离人物发丝与产品质感，85mm f/1.4 大光圈奶油虚化背景，去杂乱高审美生活方式场景，徕卡通透高级调色与细腻微反差。构图顶部预留干净呼吸感标题安全区，画面内严禁生成任何文字、字幕或水印", ratio, hero, pose)
		return marketingCoverPlan{
			CoverTitle:          title,
			CoverSubTag:         subTag,
			CoverPrompt:         prompt,
			SubjectMatchSummary: matchSummary,
			VisualSummary:       visualSummary,
			Frames:              frames,
		}, nil
	}

	orientationHint := "竖版 3:4 杂志级构图（主体与产品居中偏下形成黄金视觉三角，顶部 26% 留出干净柔焦呼吸区供爆款标题叠印）"
	if ratioOrientation(ratio) == "landscape" {
		orientationHint = "横版 16:9 宽屏电影感构图（人物与核心产品置于黄金分割右侧或左侧焦点，另一侧留出干净虚化景深区供高级大字排版）"
	}

	sys := `你是百万赞短视频与一线电商视觉封面艺术总监。你的任务不是“复刻一张平淡视频截图”，而是把原视频的真实人物与真实产品自动匹配并升级为【点击率极高的商业杂志级封面大片】。

硬性要求：
1. 人物与产品自动匹配：coverPrompt 必须忠实保留原视频真实人物的面貌气质与服装风格（若原视频无人出镜，则自动匹配最符合商品与目标人群的高颜值自然出镜模特），并忠实还原核心商品的真实造型、配色与材质细节，将两者融合成极具情绪张力与购买欲望的互动构图。
2. 全面视觉升维（拒绝普通截帧感）：明确写明商业棚拍/电影级暖调主光 + 轮廓边缘光（发丝光、产品高光）、85mm f/1.4 大光圈浅景深奶油虚化、清理杂乱居家背景为高审美极简生活方式布景、通透微反差商业色彩分级（高级小红书/抖音头图质感）。
3. 严禁把「上传视频 12-18 05:52」等系统占位文件名当成商品名或标题。
4. 严禁在生图画面内直接绘制文字、字母、水印或假字幕（所有中文标题与角标由前端高 DPI 排版引擎独立精排叠印）。
5. coverTitle 必须有极强点击欲望、口语化抓人、禁止平淡陈述句，优先采用「｜」双段节奏（6-11字，例如“软萌治愈｜宝宝一眼爱上”、“高级显白｜早秋闭眼冲”），严禁广告法极限词（最/第一/顶级/100%）。
6. 仅输出合法 JSON：
{
  "coverTitle": "6-11字高点击率双段式封面主标题",
  "coverSubTag": "2-5字精致角标短词（如 治愈好物 / 实拍质感 / 显瘦神裤）",
  "subjectMatchSummary": "一句话概括本次自动匹配的人物与产品组合（28字以内）",
  "coverPrompt": "100-180字商业大片级高点击率摄影生图提示词（包含人物特征、产品细节、互动姿势、黄金分割构图、主光+轮廓光、85mm虚化、通透调色与标题安全留白，并写明无任何文字水印）"
}`

	var usrBuilder strings.Builder
	usrBuilder.WriteString(fmt.Sprintf("目标平台：%s\n目标封面比例：%s（%s）\n", firstNonEmptyMarketing(req.Platform, "douyin"), ratio, orientationHint))
	if prodName != "" {
		usrBuilder.WriteString("核心商品/主题名称：" + prodName + "\n")
	}
	if len(sellingPoints) > 0 {
		usrBuilder.WriteString("已确认真实卖点：" + strings.Join(sellingPoints, "；") + "\n")
	}
	if material != "" {
		usrBuilder.WriteString("商品材质/规格：" + material + "\n")
	}
	if audience != "" {
		usrBuilder.WriteString("目标人群：" + audience + "\n")
	}
	if strings.TrimSpace(req.Tone) != "" {
		usrBuilder.WriteString("内容调性：" + strings.TrimSpace(req.Tone) + "\n")
	}
	if visualSummary != "" {
		usrBuilder.WriteString("原视频多模态画面摘要：" + visualSummary + "\n")
	}
	if personProfile != "" {
		usrBuilder.WriteString("已识别/推荐出镜人物特征：" + personProfile + "\n")
	}
	if productProfile != "" {
		usrBuilder.WriteString("已识别核心产品/主体特征：" + productProfile + "\n")
	}
	if interactionPose != "" {
		usrBuilder.WriteString("高点击率人物×产品互动构图建议：" + interactionPose + "\n")
	}
	if ctrHook != "" {
		usrBuilder.WriteString("信息流点击情绪钩子：" + ctrHook + "\n")
	}
	if coverHero != "" {
		usrBuilder.WriteString("原视频核心视觉基准：" + coverHero + "\n")
	}
	if digest != nil && len(digest.KeyElements) > 0 {
		usrBuilder.WriteString("原视频关键视觉元素：" + strings.Join(digest.KeyElements, "；") + "\n")
	}
	if scriptText := firstNonEmptyMarketing(asset.Script.Summary, asset.Prompt); scriptText != "" {
		usrBuilder.WriteString("剧本/提示词线索：" + scriptText + "\n")
	}
	if strings.TrimSpace(req.StylePrompt) != "" {
		usrBuilder.WriteString("用户封面风格偏好：" + strings.TrimSpace(req.StylePrompt) + "\n")
	}

	visionImgs := frames
	if len(visionImgs) > 2 {
		visionImgs = visionImgs[:2]
	}

	var out struct {
		CoverTitle          string `json:"coverTitle"`
		CoverSubTag         string `json:"coverSubTag"`
		SubjectMatchSummary string `json:"subjectMatchSummary"`
		CoverPrompt         string `json:"coverPrompt"`
	}
	var lastErr error
	for _, cand := range cands {
		out.CoverTitle, out.CoverSubTag, out.SubjectMatchSummary, out.CoverPrompt = "", "", "", ""
		imgs := visionImgs
		if callErr := s.ecommerceChatJSON(ctx, cand.Config, "marketing-cover-suggest", sys, usrBuilder.String(), imgs, &out); callErr != nil {
			if len(imgs) > 0 {
				// 兼容不支持多图输入的备用文本模型
				if retryErr := s.ecommerceChatJSON(ctx, cand.Config, "marketing-cover-suggest", sys, usrBuilder.String(), nil, &out); retryErr == nil {
					return marketingCoverPlan{
						CoverTitle:          firstNonEmptyMarketing(strings.TrimSpace(out.CoverTitle), fallbackLabel),
						CoverSubTag:         clampRunes(firstNonEmptyMarketing(strings.TrimSpace(out.CoverSubTag), subTag), 6),
						CoverPrompt:         strings.TrimSpace(out.CoverPrompt),
						SubjectMatchSummary: firstNonEmptyMarketing(strings.TrimSpace(out.SubjectMatchSummary), matchSummary),
						VisualSummary:       visualSummary,
						Frames:              frames,
					}, nil
				}
			}
			lastErr = callErr
			continue
		}
		return marketingCoverPlan{
			CoverTitle:          firstNonEmptyMarketing(strings.TrimSpace(out.CoverTitle), fallbackLabel),
			CoverSubTag:         clampRunes(firstNonEmptyMarketing(strings.TrimSpace(out.CoverSubTag), subTag), 6),
			CoverPrompt:         strings.TrimSpace(out.CoverPrompt),
			SubjectMatchSummary: firstNonEmptyMarketing(strings.TrimSpace(out.SubjectMatchSummary), matchSummary),
			VisualSummary:       visualSummary,
			Frames:              frames,
		}, nil
	}
	return marketingCoverPlan{
		VisualSummary:       visualSummary,
		SubjectMatchSummary: matchSummary,
		Frames:              frames,
	}, ecommerceErr("UPSTREAM_ERROR", "AI 封面建议生成失败："+errorStringOr(lastErr, "无可用模型"))
}

func sanitizeGeneratedHashtags(tags []string, maxCount, maxSingleRunes int) []string {
	out := make([]string, 0, len(tags))
	seen := make(map[string]struct{})
	for _, raw := range tags {
		clean := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "#"))
		clean = strings.ReplaceAll(clean, " ", "")
		if clean == "" {
			continue
		}
		if maxSingleRunes > 0 && utf8.RuneCountInString(clean) > maxSingleRunes {
			r := []rune(clean)
			clean = string(r[:maxSingleRunes])
		}
		key := strings.ToLower(clean)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, clean)
		if maxCount > 0 && len(out) >= maxCount {
			break
		}
	}
	return out
}

func clampMarketingTitle(title, fallbackSubject string, cap MarketingPlatformCapabilities) string {
	t := strings.TrimSpace(title)
	if t == "" {
		t = firstNonEmptyMarketing(fallbackSubject, "精选视频分享")
	}
	// 微信视频号至少 6 字、最多 16 字
	if cap.Limits.TitleMinRunes > 0 && utf8.RuneCountInString(t) < cap.Limits.TitleMinRunes {
		pad := " · 实拍细节分享"
		t = t + pad
	}
	if cap.Limits.TitleMaxRunes > 0 && utf8.RuneCountInString(t) > cap.Limits.TitleMaxRunes {
		r := []rune(t)
		t = string(r[:cap.Limits.TitleMaxRunes])
	}
	return strings.TrimSpace(t)
}

func clampRunes(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 {
		return s
	}
	r := []rune(s)
	if len(r) > max {
		return string(r[:max])
	}
	return s
}

func sanitizeTagWord(s string) string {
	var out []rune
	for _, r := range s {
		if r == '#' || r == ' ' || r == '\n' || r == '\t' || r == '｜' || r == '|' || r == '·' {
			continue
		}
		out = append(out, r)
		if len(out) >= 12 {
			break
		}
	}
	if len(out) == 0 {
		return "好物推荐"
	}
	return string(out)
}

func firstOrEmpty(list []string) string {
	if len(list) > 0 {
		return list[0]
	}
	return ""
}

func defaultRecommendedTimeHint(platformID string) string {
	switch platformID {
	case "douyin", "kuaishou":
		return "12:00-13:30 或 19:00-21:30（短视频常规高峰参考建议）"
	case "xiaohongshu":
		return "12:30-14:00 或 20:00-22:30（种草浏览常规高峰参考建议）"
	case "wechat_channels":
		return "11:30-13:00 或 19:30-21:30（社交圈层活跃时段参考建议）"
	case "bilibili":
		return "18:00-22:00 或周末午间（中长视频活跃时段参考建议）"
	case "youtube", "tiktok", "instagram", "x":
		return "目标受众当地时区 17:00-20:00（海外社媒常规活跃参考建议）"
	default:
		return "18:30-21:00（通用活跃时段参考建议）"
	}
}

func verifyGeneratedCopyWarnings(cap MarketingPlatformCapabilities, copyItem MarketingPlatformGeneratedCopy, verifiedCorpus string, now time.Time) []string {
	warnings := appendUniqueStrings(nil, copyItem.Warnings...)
	v := ValidateMarketingPlatformContent(cap, copyItem.Title, copyItem.Description, copyItem.Hashtags, 0, 0, nil, now)
	warnings = appendUniqueStrings(warnings, v.Errors...)
	warnings = appendUniqueStrings(warnings, v.Warnings...)

	combined := copyItem.Title + "\n" + copyItem.Description
	normCorpus := normalizeEcommerceClaim(verifiedCorpus)
	for _, pat := range ecommerceClaimPatterns {
		if loc := pat.pattern.FindStringIndex(combined); loc != nil && !ecommerceClaimIsNegated(combined, loc[0]) {
			matched := combined[loc[0]:loc[1]]
			if !strings.Contains(normCorpus, normalizeEcommerceClaim(matched)) {
				warnings = appendUniqueStrings(warnings, fmt.Sprintf("检测到素材未明确提供的%s表述「%s」，请核实商品真实资质或手动删除", pat.label, matched))
			}
		}
	}
	for _, sp := range suspiciousFabricationPatterns {
		if strings.Contains(combined, sp.keyword) && !strings.Contains(verifiedCorpus, sp.keyword) {
			warnings = appendUniqueStrings(warnings, sp.warning)
		}
	}
	return warnings
}
