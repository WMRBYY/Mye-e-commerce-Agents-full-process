package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"yingce/backend/internal/assets"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"

	"gorm.io/gorm"
)

const marketingWorkbenchSettingKey = "marketing_workbench_setting_v1"

const (
	MarketingModelSourceChannel = "channel_model"
	MarketingModelSourceCustom  = "custom_api"
)

type MarketingCustomAPIConfig struct {
	Protocol       string `json:"protocol,omitempty"`
	BaseURL        string `json:"baseUrl,omitempty"`
	APIKey         string `json:"apiKey,omitempty"`
	HasAPIKey      bool   `json:"hasApiKey,omitempty"`
	MaskedAPIKey   string `json:"maskedApiKey,omitempty"`
	ClearAPIKey    bool   `json:"clearApiKey,omitempty"`
	SecretKey      string `json:"secretKey,omitempty"`
	HasSecretKey   bool   `json:"hasSecretKey,omitempty"`
	MaskedSecret   string `json:"maskedSecret,omitempty"`
	ClearSecretKey bool   `json:"clearSecretKey,omitempty"`
	Model          string `json:"model,omitempty"`
	VisionModel    string `json:"visionModel,omitempty"`
	SupportsVision bool   `json:"supportsVision,omitempty"`
}

type MarketingTextStageSetting struct {
	Source             string                   `json:"source"`
	Model              EcommerceAgentModelRef   `json:"model"`
	Fallback           EcommerceAgentModelRef   `json:"fallback"`
	ThinkingLevel      string                   `json:"thinkingLevel,omitempty"`
	VisionModel        EcommerceAgentModelRef   `json:"visionModel"`
	VisionFallback     EcommerceAgentModelRef   `json:"visionFallback"`
	CustomAPI          MarketingCustomAPIConfig `json:"customApi"`
	SystemPromptAppend string                   `json:"systemPromptAppend,omitempty"`
}

type MarketingCoverStageSetting struct {
	Source            string                   `json:"source"`
	Model             EcommerceAgentModelRef   `json:"model"`
	Fallback          EcommerceAgentModelRef   `json:"fallback"`
	CustomAPI         MarketingCustomAPIConfig `json:"customApi"`
	Quality           string                   `json:"quality,omitempty"`
	Resolution        string                   `json:"resolution,omitempty"`
	UseReferenceImage bool                     `json:"useReferenceImage"`
	StylePrompt       string                   `json:"stylePrompt,omitempty"`
}

type MarketingWorkbenchSetting struct {
	Version                int                        `json:"version"`
	Enabled                bool                       `json:"enabled"`
	CopywritingEnabled     bool                       `json:"copywritingEnabled"`
	CoverGenerationEnabled bool                       `json:"coverGenerationEnabled"`
	DisabledPlatforms      []string                   `json:"disabledPlatforms,omitempty"`
	Text                   MarketingTextStageSetting  `json:"text"`
	Cover                  MarketingCoverStageSetting `json:"cover"`
	DefaultsApplied        bool                       `json:"defaultsApplied,omitempty"`
	UpdatedAt              time.Time                  `json:"updatedAt,omitempty"`
	UpdatedBy              string                     `json:"updatedBy,omitempty"`
}

type MarketingWorkbenchReadiness struct {
	WorkbenchEnabled     bool   `json:"workbenchEnabled"`
	TextReady            bool   `json:"textReady"`
	TextSource           string `json:"textSource"`
	TextEffectiveModel   string `json:"textEffectiveModel,omitempty"`
	TextDetail           string `json:"textDetail"`
	VisionReady          bool   `json:"visionReady"`
	VisionEffectiveModel string `json:"visionEffectiveModel,omitempty"`
	VisionDetail         string `json:"visionDetail"`
	CoverImageReady      bool   `json:"coverImageReady"`
	CoverSource          string `json:"coverSource"`
	CoverEffectiveModel  string `json:"coverEffectiveModel,omitempty"`
	CoverDetail          string `json:"coverDetail"`
	FFmpegReady          bool   `json:"ffmpegReady"`
}

type MarketingWorkbenchAdminStatus struct {
	Setting   MarketingWorkbenchSetting       `json:"setting"`
	Readiness MarketingWorkbenchReadiness     `json:"readiness"`
	Platforms []MarketingPlatformCapabilities `json:"platforms"`
	Stats     repository.MarketingAdminStats  `json:"stats"`
}

type MarketingWorkbenchTestRequest struct {
	Target  string                     `json:"target"` // "text" | "vision" | "cover"
	Setting *MarketingWorkbenchSetting `json:"setting,omitempty"`
}

type MarketingWorkbenchTestResult struct {
	Target     string `json:"target"`
	OK         bool   `json:"ok"`
	DurationMs int64  `json:"durationMs"`
	ModelUsed  string `json:"modelUsed"`
	Detail     string `json:"detail"`
}

// MarketingWorkbenchPublicConfig 前台登录用户读取的脱敏运行配置（不含任何渠道凭据或密钥）。
type MarketingWorkbenchPublicConfig struct {
	Enabled                bool `json:"enabled"`
	CopywritingEnabled     bool `json:"copywritingEnabled"`
	CoverGenerationEnabled bool `json:"coverGenerationEnabled"`
	TextReady              bool `json:"textReady"`
	VisionReady            bool `json:"visionReady"`
	CoverImageReady        bool `json:"coverImageReady"`
}

func (s *Service) GetMarketingPublicConfig(actorUserID string) (MarketingWorkbenchPublicConfig, error) {
	setting, _, err := s.loadStoredMarketingWorkbenchSetting()
	if err != nil {
		return MarketingWorkbenchPublicConfig{}, err
	}
	readiness := s.evaluateMarketingWorkbenchReadiness(actorUserID, setting)
	return MarketingWorkbenchPublicConfig{
		Enabled:                setting.Enabled,
		CopywritingEnabled:     setting.CopywritingEnabled,
		CoverGenerationEnabled: setting.CoverGenerationEnabled,
		TextReady:              readiness.TextReady,
		VisionReady:            readiness.VisionReady,
		CoverImageReady:        readiness.CoverImageReady,
	}, nil
}

func defaultMarketingWorkbenchSetting() MarketingWorkbenchSetting {
	return MarketingWorkbenchSetting{
		Version:                1,
		Enabled:                true,
		CopywritingEnabled:     true,
		CoverGenerationEnabled: true,
		DisabledPlatforms:      []string{},
		Text: MarketingTextStageSetting{
			Source:        MarketingModelSourceChannel,
			ThinkingLevel: "auto",
			CustomAPI: MarketingCustomAPIConfig{
				Protocol:       string(model.ChannelInterfaceChatCompletion),
				SupportsVision: true,
			},
		},
		Cover: MarketingCoverStageSetting{
			Source:            MarketingModelSourceChannel,
			Quality:           "auto",
			UseReferenceImage: true,
			CustomAPI: MarketingCustomAPIConfig{
				Protocol: string(model.ChannelInterfaceOpenAIImage),
			},
		},
		DefaultsApplied: true,
	}
}

func maskMarketingSecret(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	runes := []rune(trimmed)
	if len(runes) <= 8 {
		return "••••••••"
	}
	return string(runes[:4]) + "••••" + string(runes[len(runes)-4:])
}

func marketingRefEmpty(ref EcommerceAgentModelRef) bool {
	return strings.TrimSpace(ref.ChannelModelID) == "" && strings.TrimSpace(ref.LogicalModelID) == ""
}

func normalizeMarketingModelSource(source string) string {
	switch strings.ToLower(strings.TrimSpace(source)) {
	case MarketingModelSourceCustom:
		return MarketingModelSourceCustom
	default:
		return MarketingModelSourceChannel
	}
}

// loadStoredMarketingWorkbenchSetting 读取已持久化的营销工作台设置（包含已解密的服务端密钥，仅限后端内部使用）。
func (s *Service) loadStoredMarketingWorkbenchSetting() (MarketingWorkbenchSetting, bool, error) {
	def := defaultMarketingWorkbenchSetting()
	if s == nil || s.repo == nil {
		return def, false, nil
	}
	row, err := s.repo.SystemSetting(marketingWorkbenchSettingKey)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return def, false, nil
	}
	if err != nil {
		return def, false, err
	}
	var stored MarketingWorkbenchSetting
	if err := json.Unmarshal([]byte(row.ValueJSON), &stored); err != nil {
		return def, false, errors.New("营销工作台配置数据损坏")
	}
	if stored.Version == 0 {
		stored.Version = 1
	}
	stored.DefaultsApplied = false
	stored.UpdatedAt = row.UpdatedAt
	stored.UpdatedBy = row.UpdatedBy
	stored.Text.Source = normalizeMarketingModelSource(stored.Text.Source)
	stored.Cover.Source = normalizeMarketingModelSource(stored.Cover.Source)
	if stored.Text.ThinkingLevel == "" {
		stored.Text.ThinkingLevel = "auto"
	}
	if stored.Text.CustomAPI.Protocol == "" {
		stored.Text.CustomAPI.Protocol = string(model.ChannelInterfaceChatCompletion)
	}
	if stored.Cover.CustomAPI.Protocol == "" {
		stored.Cover.CustomAPI.Protocol = string(model.ChannelInterfaceOpenAIImage)
	}
	if stored.DisabledPlatforms == nil {
		stored.DisabledPlatforms = []string{}
	}

	// 解密自定义 API 密钥（仅在后端内存使用）
	if stored.Text.CustomAPI.APIKey != "" {
		dec, decErr := s.decryptSettingSecret(stored.Text.CustomAPI.APIKey)
		if decErr != nil {
			return def, false, fmt.Errorf("营销工作台文本 API Key 解密失败：%w", decErr)
		}
		stored.Text.CustomAPI.APIKey = dec
	}
	if stored.Text.CustomAPI.SecretKey != "" {
		dec, decErr := s.decryptSettingSecret(stored.Text.CustomAPI.SecretKey)
		if decErr != nil {
			return def, false, fmt.Errorf("营销工作台文本 Secret Key 解密失败：%w", decErr)
		}
		stored.Text.CustomAPI.SecretKey = dec
	}
	if stored.Cover.CustomAPI.APIKey != "" {
		dec, decErr := s.decryptSettingSecret(stored.Cover.CustomAPI.APIKey)
		if decErr != nil {
			return def, false, fmt.Errorf("营销工作台封面图片 API Key 解密失败：%w", decErr)
		}
		stored.Cover.CustomAPI.APIKey = dec
	}
	if stored.Cover.CustomAPI.SecretKey != "" {
		dec, decErr := s.decryptSettingSecret(stored.Cover.CustomAPI.SecretKey)
		if decErr != nil {
			return def, false, fmt.Errorf("营销工作台封面图片 Secret Key 解密失败：%w", decErr)
		}
		stored.Cover.CustomAPI.SecretKey = dec
	}
	return stored, true, nil
}

func sanitizeMarketingSettingForAdmin(setting MarketingWorkbenchSetting) MarketingWorkbenchSetting {
	out := setting
	sanitizeAPI := func(api MarketingCustomAPIConfig) MarketingCustomAPIConfig {
		hasKey := strings.TrimSpace(api.APIKey) != ""
		hasSec := strings.TrimSpace(api.SecretKey) != ""
		api.HasAPIKey = hasKey
		api.MaskedAPIKey = maskMarketingSecret(api.APIKey)
		api.APIKey = ""
		api.ClearAPIKey = false
		api.HasSecretKey = hasSec
		api.MaskedSecret = maskMarketingSecret(api.SecretKey)
		api.SecretKey = ""
		api.ClearSecretKey = false
		return api
	}
	out.Text.CustomAPI = sanitizeAPI(out.Text.CustomAPI)
	out.Cover.CustomAPI = sanitizeAPI(out.Cover.CustomAPI)
	return out
}

func mergeMarketingCustomAPISecrets(incoming, existing MarketingCustomAPIConfig) MarketingCustomAPIConfig {
	out := incoming
	out.Protocol = strings.TrimSpace(out.Protocol)
	out.BaseURL = strings.TrimRight(strings.TrimSpace(out.BaseURL), "/")
	out.Model = strings.TrimSpace(out.Model)
	out.VisionModel = strings.TrimSpace(out.VisionModel)
	if out.ClearAPIKey {
		out.APIKey = ""
	} else if strings.TrimSpace(out.APIKey) == "" {
		out.APIKey = existing.APIKey
	} else {
		out.APIKey = strings.TrimSpace(out.APIKey)
	}
	if out.ClearSecretKey {
		out.SecretKey = ""
	} else if strings.TrimSpace(out.SecretKey) == "" {
		out.SecretKey = existing.SecretKey
	} else {
		out.SecretKey = strings.TrimSpace(out.SecretKey)
	}
	out.ClearAPIKey = false
	out.ClearSecretKey = false
	out.HasAPIKey = false
	out.MaskedAPIKey = ""
	out.HasSecretKey = false
	out.MaskedSecret = ""
	return out
}

func (s *Service) GetAdminMarketingWorkbenchStatus(actor *model.User) (*MarketingWorkbenchAdminStatus, error) {
	if err := s.RequireAdmin(actor); err != nil {
		return nil, err
	}
	setting, _, err := s.loadStoredMarketingWorkbenchSetting()
	if err != nil {
		return nil, err
	}
	readiness := s.evaluateMarketingWorkbenchReadiness(actor.ID, setting)
	stats, _ := s.repo.GetMarketingAdminStats()
	return &MarketingWorkbenchAdminStatus{
		Setting:   sanitizeMarketingSettingForAdmin(setting),
		Readiness: readiness,
		Platforms: s.MarketingPlatformCatalogAll(),
		Stats:     stats,
	}, nil
}

func isNonGenerativeImageChannelModel(cm *model.ChannelModel, channel *model.ModelChannel) bool {
	if cm == nil {
		return true
	}
	proto := strings.TrimSpace(string(cm.Protocol))
	if strings.HasPrefix(proto, "bria-") || managedCanvasNodeForProtocol(proto) != "" {
		return true
	}
	key := strings.ToLower(strings.TrimSpace(cm.ModelKey))
	if strings.HasPrefix(key, "/v2/image/edit/") || strings.HasPrefix(key, "/v1/background/") {
		return true
	}
	if channel != nil && strings.EqualFold(strings.TrimSpace(channel.APIFormat), "bria") {
		return true
	}
	return false
}

func isNonGenerativeImageProvider(prov providerConfig) bool {
	proto := strings.TrimSpace(prov.InterfaceType)
	if strings.HasPrefix(proto, "bria-") || managedCanvasNodeForProtocol(proto) != "" {
		return true
	}
	key := strings.ToLower(strings.TrimSpace(prov.Model))
	return strings.HasPrefix(key, "/v2/image/edit/") || strings.HasPrefix(key, "/v1/background/")
}

func (s *Service) validateMarketingCatalogRef(catalog *ModelCatalogResponse, ref *EcommerceAgentModelRef, capability string, requireVision bool, label string) error {
	if ref == nil || marketingRefEmpty(*ref) {
		*ref = EcommerceAgentModelRef{}
		return nil
	}
	ref.ChannelModelID = strings.TrimSpace(ref.ChannelModelID)
	ref.LogicalModelID = strings.TrimSpace(ref.LogicalModelID)
	if (ref.ChannelModelID == "") == (ref.LogicalModelID == "") {
		return BadAuthRequest(label + "：不能同时指定渠道模型和逻辑模型")
	}
	if ref.ChannelModelID != "" {
		cm, err := s.repo.ChannelModel(ref.ChannelModelID)
		if err != nil || !cm.Enabled || cm.DeletedAt.Valid {
			return BadAuthRequest(label + "：所选渠道模型不存在或已停用")
		}
		if cm.Capability != capability {
			return BadAuthRequest(fmt.Sprintf("%s：所选模型能力为 %s，需要 %s 模型", label, cm.Capability, capability))
		}
		channels, chErr := s.repo.SystemChannelsByIDs([]string{cm.ChannelID}, false)
		if chErr != nil || len(channels) != 1 || !channels[0].Enabled {
			return BadAuthRequest(label + "：所属系统渠道未启用")
		}
		if capability == "image" && isNonGenerativeImageChannelModel(cm, &channels[0]) {
			return BadAuthRequest(label + "：所选模型为画布抠图/消除等专用工具节点，不支持作为视频封面生成大模型")
		}
		if requireVision {
			intent := ModelRequestIntent{Capability: "text", Inputs: map[string]int{"image": 1}}
			matched, mErr := s.channelModelMatchesIntent(cm, &intent)
			if mErr != nil || !matched {
				return BadAuthRequest(label + "：所选文本模型未开启图片输入（识图）能力，请去「渠道与模型」将最多识别图片数设为 1 以上")
			}
		}
		ref.ChannelID = cm.ChannelID
		ref.ModelKey = cm.ModelKey
		return nil
	}

	// LogicalModelID
	if catalog != nil {
		for _, item := range catalog.Models {
			if item.ID == ref.LogicalModelID && item.Available && item.Capability == capability {
				if requireVision && item.CapabilitySpec.Inputs["image"].Max < 1 {
					return BadAuthRequest(label + "：所选智能路由模型不支持图片输入")
				}
				ref.ChannelID = ""
				ref.ModelKey = ""
				return nil
			}
		}
	}
	lm, lmErr := s.repo.LogicalModel(ref.LogicalModelID)
	if lmErr != nil || !lm.Enabled || lm.ArchivedAt != nil || lm.Capability != capability {
		return BadAuthRequest(label + "：所选逻辑模型不可用或能力不匹配")
	}
	ref.ChannelID = ""
	ref.ModelKey = ""
	return nil
}

func (s *Service) validateAndNormalizeMarketingSetting(actor *model.User, incoming, existing MarketingWorkbenchSetting) (MarketingWorkbenchSetting, error) {
	next := incoming
	next.Version = 1
	next.DefaultsApplied = false
	next.Text.Source = normalizeMarketingModelSource(next.Text.Source)
	next.Cover.Source = normalizeMarketingModelSource(next.Cover.Source)
	if next.Text.ThinkingLevel == "" {
		next.Text.ThinkingLevel = "auto"
	}
	if err := ValidateThinkingLevelRequest(next.Text.ThinkingLevel); err != nil {
		return MarketingWorkbenchSetting{}, BadAuthRequest("平台文案模型的思考等级无效")
	}
	next.Text.SystemPromptAppend = strings.TrimSpace(next.Text.SystemPromptAppend)
	if utf8.RuneCountInString(next.Text.SystemPromptAppend) > 2000 {
		return MarketingWorkbenchSetting{}, BadAuthRequest("文案附加系统提示词不能超过 2000 字")
	}
	next.Cover.StylePrompt = strings.TrimSpace(next.Cover.StylePrompt)
	if utf8.RuneCountInString(next.Cover.StylePrompt) > 1000 {
		return MarketingWorkbenchSetting{}, BadAuthRequest("封面风格补充提示词不能超过 1000 字")
	}
	next.Cover.Quality = strings.TrimSpace(next.Cover.Quality)
	if next.Cover.Quality == "" {
		next.Cover.Quality = "auto"
	}
	next.Cover.Resolution = strings.TrimSpace(next.Cover.Resolution)

	// 规范化禁用平台列表
	allPlatforms := s.MarketingPlatformCatalogAll()
	validPlat := make(map[string]bool, len(allPlatforms))
	for _, p := range allPlatforms {
		validPlat[p.ID] = true
	}
	cleanDisabled := make([]string, 0, len(next.DisabledPlatforms))
	for _, raw := range next.DisabledPlatforms {
		pid := normalizeMarketingPlatformID(raw)
		if validPlat[pid] && !slices.Contains(cleanDisabled, pid) {
			cleanDisabled = append(cleanDisabled, pid)
		}
	}
	next.DisabledPlatforms = cleanDisabled

	// 合并已保存密钥
	next.Text.CustomAPI = mergeMarketingCustomAPISecrets(next.Text.CustomAPI, existing.Text.CustomAPI)
	next.Cover.CustomAPI = mergeMarketingCustomAPISecrets(next.Cover.CustomAPI, existing.Cover.CustomAPI)
	if next.Text.CustomAPI.Protocol == "" {
		next.Text.CustomAPI.Protocol = string(model.ChannelInterfaceChatCompletion)
	}
	if next.Cover.CustomAPI.Protocol == "" {
		next.Cover.CustomAPI.Protocol = string(model.ChannelInterfaceOpenAIImage)
	}

	catalog, _ := s.ModelCatalogForUser(actor, nil)

	// 校验文本 API / 模型配置
	if next.Text.Source == MarketingModelSourceCustom {
		if next.Text.CustomAPI.BaseURL == "" {
			return MarketingWorkbenchSetting{}, BadAuthRequest("文本 API 设置：请填写 API Base URL")
		}
		if _, err := ValidateOutboundURL(next.Text.CustomAPI.BaseURL); err != nil {
			return MarketingWorkbenchSetting{}, BadAuthRequest("文本 API Base URL 校验未通过：" + err.Error())
		}
		if next.Text.CustomAPI.APIKey == "" {
			return MarketingWorkbenchSetting{}, BadAuthRequest("文本 API 设置：请填写 API Key")
		}
		if next.Text.CustomAPI.Model == "" {
			return MarketingWorkbenchSetting{}, BadAuthRequest("文本 API 设置：请填写文本模型名称（Model ID）")
		}
		if err := s.validateMarketingCustomProtocol("text", next.Text.CustomAPI.Protocol); err != nil {
			return MarketingWorkbenchSetting{}, BadAuthRequest("文本 API 协议无效：" + err.Error())
		}
	} else {
		if err := s.validateMarketingCatalogRef(catalog, &next.Text.Model, "text", false, "平台文案主模型"); err != nil {
			return MarketingWorkbenchSetting{}, err
		}
		if err := s.validateMarketingCatalogRef(catalog, &next.Text.Fallback, "text", false, "平台文案备用模型"); err != nil {
			return MarketingWorkbenchSetting{}, err
		}
		if !marketingRefEmpty(next.Text.Fallback) && (marketingRefEmpty(next.Text.Model) || sameMarketingModelRef(next.Text.Model, next.Text.Fallback)) {
			return MarketingWorkbenchSetting{}, BadAuthRequest("平台文案备用模型必须与主模型不同，且需先选择主模型")
		}
		if err := s.validateMarketingCatalogRef(catalog, &next.Text.VisionModel, "text", true, "封面视觉识图模型"); err != nil {
			return MarketingWorkbenchSetting{}, err
		}
		if err := s.validateMarketingCatalogRef(catalog, &next.Text.VisionFallback, "text", true, "封面视觉识图备用模型"); err != nil {
			return MarketingWorkbenchSetting{}, err
		}
		if !marketingRefEmpty(next.Text.VisionFallback) && (marketingRefEmpty(next.Text.VisionModel) || sameMarketingModelRef(next.Text.VisionModel, next.Text.VisionFallback)) {
			return MarketingWorkbenchSetting{}, BadAuthRequest("封面视觉识图备用模型必须与主模型不同")
		}
	}

	// 校验封面图片大模型 API / 模型配置
	if next.Cover.Source == MarketingModelSourceCustom {
		if next.Cover.CustomAPI.BaseURL == "" {
			return MarketingWorkbenchSetting{}, BadAuthRequest("封面图片大模型设置：请填写 API Base URL")
		}
		if _, err := ValidateOutboundURL(next.Cover.CustomAPI.BaseURL); err != nil {
			return MarketingWorkbenchSetting{}, BadAuthRequest("封面图片大模型 Base URL 校验未通过：" + err.Error())
		}
		if next.Cover.CustomAPI.APIKey == "" {
			return MarketingWorkbenchSetting{}, BadAuthRequest("封面图片大模型设置：请填写 API Key")
		}
		if next.Cover.CustomAPI.Model == "" {
			return MarketingWorkbenchSetting{}, BadAuthRequest("封面图片大模型设置：请填写图片模型名称（Model ID）")
		}
		if err := s.validateMarketingCustomProtocol("image", next.Cover.CustomAPI.Protocol); err != nil {
			return MarketingWorkbenchSetting{}, BadAuthRequest("封面图片大模型协议无效：" + err.Error())
		}
	} else {
		if err := s.validateMarketingCatalogRef(catalog, &next.Cover.Model, "image", false, "封面图片生成主模型"); err != nil {
			return MarketingWorkbenchSetting{}, err
		}
		if err := s.validateMarketingCatalogRef(catalog, &next.Cover.Fallback, "image", false, "封面图片生成备用模型"); err != nil {
			return MarketingWorkbenchSetting{}, err
		}
		if !marketingRefEmpty(next.Cover.Fallback) && (marketingRefEmpty(next.Cover.Model) || sameMarketingModelRef(next.Cover.Model, next.Cover.Fallback)) {
			return MarketingWorkbenchSetting{}, BadAuthRequest("封面图片生成备用模型必须与主模型不同，且需先选择主模型")
		}
	}
	return next, nil
}

func sameMarketingModelRef(a, b EcommerceAgentModelRef) bool {
	if a.ChannelModelID != "" && b.ChannelModelID != "" {
		return a.ChannelModelID == b.ChannelModelID
	}
	if a.LogicalModelID != "" && b.LogicalModelID != "" {
		return a.LogicalModelID == b.LogicalModelID
	}
	return false
}

func (s *Service) validateMarketingCustomProtocol(mode, interfaceType string) error {
	proto := strings.TrimSpace(interfaceType)
	if proto == "" {
		return errors.New("请选择接口协议")
	}
	switch mode {
	case "text":
		switch model.ChannelInterfaceType(proto) {
		case model.ChannelInterfaceChatCompletion, model.ChannelInterfaceOpenAIResponse, model.ChannelInterfaceClaudeAPI:
			return nil
		}
	case "image":
		switch model.ChannelInterfaceType(proto) {
		case model.ChannelInterfaceOpenAIImage,
			model.ChannelInterfaceVolcengineArkImage,
			model.ChannelInterfaceVolcengineArkAgentPlanImage,
			model.ChannelInterfaceVolcengineJiMengImage,
			model.ChannelInterfaceGeminiImage,
			model.ChannelInterfaceGrokImage:
			return nil
		}
	}
	return validateGenerationInterfaceWithRegistry(s.protocolRegistry(), mode, proto)
}

func (s *Service) UpdateAdminMarketingWorkbenchSetting(actor *model.User, req MarketingWorkbenchSetting) (*MarketingWorkbenchAdminStatus, error) {
	if err := s.RequireAdmin(actor); err != nil {
		return nil, err
	}
	existing, hasSaved, err := s.loadStoredMarketingWorkbenchSetting()
	if err != nil {
		return nil, err
	}
	normalized, err := s.validateAndNormalizeMarketingSetting(actor, req, existing)
	if err != nil {
		return nil, err
	}

	// 持久化前对所有自定义 API 密钥做 AES-GCM 加密
	toStore := normalized
	if toStore.Text.CustomAPI.APIKey != "" {
		enc, encErr := s.encryptSettingSecret(toStore.Text.CustomAPI.APIKey)
		if encErr != nil {
			return nil, encErr
		}
		toStore.Text.CustomAPI.APIKey = enc
	}
	if toStore.Text.CustomAPI.SecretKey != "" {
		enc, encErr := s.encryptSettingSecret(toStore.Text.CustomAPI.SecretKey)
		if encErr != nil {
			return nil, encErr
		}
		toStore.Text.CustomAPI.SecretKey = enc
	}
	if toStore.Cover.CustomAPI.APIKey != "" {
		enc, encErr := s.encryptSettingSecret(toStore.Cover.CustomAPI.APIKey)
		if encErr != nil {
			return nil, encErr
		}
		toStore.Cover.CustomAPI.APIKey = enc
	}
	if toStore.Cover.CustomAPI.SecretKey != "" {
		enc, encErr := s.encryptSettingSecret(toStore.Cover.CustomAPI.SecretKey)
		if encErr != nil {
			return nil, encErr
		}
		toStore.Cover.CustomAPI.SecretKey = enc
	}

	encoded, err := json.Marshal(toStore)
	if err != nil {
		return nil, err
	}
	row := model.SystemSetting{
		Key:       marketingWorkbenchSettingKey,
		ValueJSON: string(encoded),
		UpdatedBy: actor.ID,
	}
	if hasSaved {
		if oldRow, oldErr := s.repo.SystemSetting(marketingWorkbenchSettingKey); oldErr == nil {
			row.CreatedAt = oldRow.CreatedAt
		}
	}
	if err := s.repo.SaveSystemSetting(&row); err != nil {
		return nil, err
	}
	_ = s.appendAdminAudit(actor, "marketing_workbench.setting.update", "system_setting", marketingWorkbenchSettingKey, "更新营销工作台模型与 API 配置", map[string]any{
		"enabled":                normalized.Enabled,
		"copywritingEnabled":     normalized.CopywritingEnabled,
		"coverGenerationEnabled": normalized.CoverGenerationEnabled,
		"textSource":             normalized.Text.Source,
		"textModel":              normalized.Text.Model,
		"textCustomBaseUrl":      normalized.Text.CustomAPI.BaseURL,
		"textCustomModel":        normalized.Text.CustomAPI.Model,
		"coverSource":            normalized.Cover.Source,
		"coverModel":             normalized.Cover.Model,
		"coverCustomBaseUrl":     normalized.Cover.CustomAPI.BaseURL,
		"coverCustomModel":       normalized.Cover.CustomAPI.Model,
		"disabledPlatforms":      normalized.DisabledPlatforms,
	})
	return s.GetAdminMarketingWorkbenchStatus(actor)
}

// ---------- 运行时解析：文本/识图 API 与 封面图片大模型 ----------

type resolvedMarketingTextCandidate struct {
	Config    ecommerceProviderConfig
	ModelName string
	Source    string
}

func (s *Service) resolveMarketingChannelModelProvider(userID string, ref EcommerceAgentModelRef, capability string, requireVision bool) (providerConfig, string, error) {
	if marketingRefEmpty(ref) {
		return providerConfig{}, "", errors.New("未选择模型")
	}
	channelID, modelKey := ref.ChannelID, ref.ModelKey
	var access *userGroupAccess
	var accessErr error
	if userID != "" {
		access, accessErr = s.userGroupAccess(userID)
	} else {
		access, accessErr = s.systemGroupAccess()
	}
	if accessErr != nil {
		return providerConfig{}, "", accessErr
	}

	if ref.ChannelModelID != "" {
		cm, err := s.repo.ChannelModel(ref.ChannelModelID)
		if err != nil || !cm.Enabled || cm.DeletedAt.Valid || cm.Capability != capability {
			return providerConfig{}, "", errors.New("所选渠道模型已停用或不存在")
		}
		if capability == "image" && isNonGenerativeImageChannelModel(cm, nil) {
			return providerConfig{}, "", errors.New("所选模型为画布专用工具节点，不支持封面文生图")
		}
		if requireVision {
			intent := ModelRequestIntent{Capability: "text", Inputs: map[string]int{"image": 1}}
			matched, mErr := s.channelModelMatchesIntent(cm, &intent)
			if mErr != nil || !matched {
				return providerConfig{}, "", errors.New("所选模型不支持图片输入")
			}
		}
		channelID, modelKey = cm.ChannelID, cm.ModelKey
	} else if ref.LogicalModelID != "" {
		intent := ModelRequestIntent{Capability: capability}
		if requireVision {
			intent.Inputs = map[string]int{"image": 1}
		}
		routed, routeErr := s.ResolveLogicalModel(access, ref.LogicalModelID, intent)
		if routeErr != nil {
			return providerConfig{}, "", routeErr
		}
		channelID, modelKey = routed.ChannelModel.ChannelID, routed.ChannelModel.ModelKey
	}

	if channelID == "" || modelKey == "" {
		return providerConfig{}, "", errors.New("渠道模型参数不完整")
	}
	if userID != "" {
		if err := access.requireChannel(channelID); err != nil {
			return providerConfig{}, "", err
		}
	}
	resolved, err := s.resolveProviderConfig(providerConfig{
		ChannelID:       channelID,
		ChannelModelKey: modelKey,
		Model:           modelKey,
	}, nil)
	if err != nil {
		return providerConfig{}, "", err
	}
	if capability == "image" && isNonGenerativeImageProvider(resolved) {
		return providerConfig{}, "", errors.New("所选模型为画布专用工具节点，不支持封面文生图")
	}
	if requireVision {
		if resolved.CapabilityConfig == nil || resolved.CapabilityConfig.Text == nil || resolved.CapabilityConfig.Text.References.MaxImages < 1 {
			return providerConfig{}, "", errors.New("所选模型未开启图片输入")
		}
	}
	display := firstNonEmptyMarketing(resolved.Model, modelKey)
	return resolved, display, nil
}

func (s *Service) buildCustomTextProviderCandidate(baseCfg ecommerceProviderConfig, api MarketingCustomAPIConfig, thinkingLevel string, preferVision bool) (resolvedMarketingTextCandidate, error) {
	if strings.TrimSpace(api.BaseURL) == "" || strings.TrimSpace(api.APIKey) == "" || strings.TrimSpace(api.Model) == "" {
		return resolvedMarketingTextCandidate{}, errors.New("自定义文本 API 尚未填全 Base URL、API Key 与模型名称")
	}
	if preferVision && !api.SupportsVision && strings.TrimSpace(api.VisionModel) == "" {
		return resolvedMarketingTextCandidate{}, errors.New("自定义文本 API 未开启多模态识图")
	}
	if _, err := ValidateOutboundURL(api.BaseURL); err != nil {
		return resolvedMarketingTextCandidate{}, err
	}
	proto := firstNonEmptyMarketing(api.Protocol, string(model.ChannelInterfaceChatCompletion))
	modelName := strings.TrimSpace(api.Model)
	if preferVision && strings.TrimSpace(api.VisionModel) != "" {
		modelName = strings.TrimSpace(api.VisionModel)
	}
	registry := s.protocolRegistry()
	profile := DefaultModelCapabilityConfigForModel(proto, modelName)
	if profile != nil && profile.Text != nil && (api.SupportsVision || strings.TrimSpace(api.VisionModel) != "") && profile.Text.References.MaxImages < 1 {
		profile.Text.References.MaxImages = 4
	}
	normalizedProfile, normErr := NormalizeModelCapabilityConfigForModel("text", proto, modelName, profile, registry)
	if normErr == nil && normalizedProfile != nil {
		profile = normalizedProfile
	}
	prov := providerConfig{
		InterfaceType:    proto,
		BaseURL:          strings.TrimRight(strings.TrimSpace(api.BaseURL), "/"),
		APIKey:           strings.TrimSpace(api.APIKey),
		SecretKey:        strings.TrimSpace(api.SecretKey),
		Model:            modelName,
		CapabilityConfig: profile,
		registry:         registry,
	}
	live := baseCfg
	live.Mode = "live"
	live.TextProvider = &prov
	live.TextModel = modelName
	live.TextThinkingLevel = thinkingLevel
	return resolvedMarketingTextCandidate{
		Config:    live,
		ModelName: modelName,
		Source:    "营销工作台 · 自定义文本 API",
	}, nil
}

func (s *Service) resolveMarketingTextCandidatesForSetting(userID string, setting MarketingWorkbenchSetting, preferVision bool) ([]resolvedMarketingTextCandidate, error) {
	baseCfg := ecommerceConfig()
	if baseCfg.Mode == "mock" {
		return []resolvedMarketingTextCandidate{{
			Config:    baseCfg,
			ModelName: "mock",
			Source:    "测试桩模式 (mock)",
		}}, nil
	}

	var out []resolvedMarketingTextCandidate

	// 1. 营销工作台专属配置优先
	if setting.Text.Source == MarketingModelSourceCustom {
		cand, err := s.buildCustomTextProviderCandidate(baseCfg, setting.Text.CustomAPI, setting.Text.ThinkingLevel, preferVision)
		if err != nil {
			return nil, ecommerceErr("UNAVAILABLE", "营销工作台文本 API 配置不可用："+err.Error())
		}
		return []resolvedMarketingTextCandidate{cand}, nil
	}

	// channel_model 模式
	var refs []EcommerceAgentModelRef
	if preferVision {
		if !marketingRefEmpty(setting.Text.VisionModel) {
			refs = append(refs, setting.Text.VisionModel)
		}
		if !marketingRefEmpty(setting.Text.VisionFallback) {
			refs = append(refs, setting.Text.VisionFallback)
		}
		// 若未单独指定识图模型，尝试复用文案主模型/备用模型（只要其开启了识图能力）
		if !marketingRefEmpty(setting.Text.Model) {
			refs = append(refs, setting.Text.Model)
		}
		if !marketingRefEmpty(setting.Text.Fallback) {
			refs = append(refs, setting.Text.Fallback)
		}
	} else {
		if !marketingRefEmpty(setting.Text.Model) {
			refs = append(refs, setting.Text.Model)
		}
		if !marketingRefEmpty(setting.Text.Fallback) {
			refs = append(refs, setting.Text.Fallback)
		}
	}

	for _, ref := range refs {
		prov, display, err := s.resolveMarketingChannelModelProvider(userID, ref, "text", preferVision)
		if err == nil {
			live := baseCfg
			live.Mode = "live"
			p := prov
			live.TextProvider = &p
			live.TextModel = display
			live.TextThinkingLevel = setting.Text.ThinkingLevel
			out = append(out, resolvedMarketingTextCandidate{
				Config:    live,
				ModelName: display,
				Source:    "营销工作台 · 专属渠道模型",
			})
		}
	}
	if len(out) > 0 {
		return out, nil
	}

	// 若管理员显式选了营销工作台文本主模型，但当前两个模型都已停用或不可用：非识图场景直接如实报错，不静默串模型
	if !preferVision && !marketingRefEmpty(setting.Text.Model) {
		return nil, ecommerceErr("UNAVAILABLE", "后台「营销工作台」所选的平台文案模型已停用或当前账号无权访问，请管理员前往「后台 → 营销工作台」重新选择")
	}

	// 2. 兼容未单独配置时的自动回退：电商 Agent 阶段模型 -> 环境变量 live -> 站点第一个可用文本渠道模型
	if baseCfg.Mode == "live" {
		var resolved ecommerceProviderConfig
		var err error
		if preferVision {
			resolved, err = s.ecommerceVisionText(userID, baseCfg)
		} else {
			resolved, err = s.ecommerceConfiguredText(userID, baseCfg)
		}
		if err == nil && resolved.validate() == nil {
			return []resolvedMarketingTextCandidate{{
				Config:    resolved,
				ModelName: firstNonEmptyMarketing(resolved.TextModel, baseCfg.Mode),
				Source:    "继承电商 Agent 阶段模型",
			}}, nil
		}
	}

	if ecSetting, setErr := s.EcommerceAgentSetting(); setErr == nil {
		liveCfg := baseCfg
		liveCfg.Mode = "live"
		ref := ecSetting.planningRef()
		stage := "策划"
		if preferVision {
			ref = ecSetting.visionRef()
			stage = "识图"
		}
		if resolved, resErr := s.ecommerceConfiguredTextFor(userID, liveCfg, ref, stage); resErr == nil {
			return []resolvedMarketingTextCandidate{{
				Config:    resolved,
				ModelName: resolved.TextModel,
				Source:    "继承电商 Agent " + stage + "模型",
			}}, nil
		}
	}

	if access, accErr := s.userGroupAccess(userID); accErr == nil {
		if channels, chErr := s.repo.EnabledChannelModelsByCapability("text"); chErr == nil {
			for _, cm := range channels {
				if userID != "" && access.requireChannel(cm.ChannelID) != nil {
					continue
				}
				if preferVision {
					intent := ModelRequestIntent{Capability: "text", Inputs: map[string]int{"image": 1}}
					if matched, mErr := s.channelModelMatchesIntent(&cm, &intent); mErr != nil || !matched {
						continue
					}
				}
				if resolved, pErr := s.resolveProviderConfig(providerConfig{ChannelID: cm.ChannelID, ChannelModelKey: cm.ModelKey, Model: cm.ModelKey}, nil); pErr == nil {
					liveCfg := baseCfg
					liveCfg.Mode = "live"
					liveCfg.TextProvider = &resolved
					liveCfg.TextModel = resolved.Model
					return []resolvedMarketingTextCandidate{{
						Config:    liveCfg,
						ModelName: resolved.Model,
						Source:    "站点默认可用文本渠道",
					}}, nil
				}
			}
		}
	}

	return nil, ecommerceErr("UNAVAILABLE", "当前环境尚未配置可用的平台文案模型，请管理员在「后台 → 营销工作台」中配置文本 API 或选择渠道模型")
}

type resolvedMarketingImageCandidate struct {
	Provider  providerConfig
	ModelName string
	Source    string
}

func (s *Service) buildCustomImageProviderCandidate(api MarketingCustomAPIConfig, quality, resolution string) (resolvedMarketingImageCandidate, error) {
	if strings.TrimSpace(api.BaseURL) == "" || strings.TrimSpace(api.APIKey) == "" || strings.TrimSpace(api.Model) == "" {
		return resolvedMarketingImageCandidate{}, errors.New("自定义图片大模型 API 尚未填全 Base URL、API Key 与模型名称")
	}
	if _, err := ValidateOutboundURL(api.BaseURL); err != nil {
		return resolvedMarketingImageCandidate{}, err
	}
	proto := firstNonEmptyMarketing(api.Protocol, string(model.ChannelInterfaceOpenAIImage))
	modelName := strings.TrimSpace(api.Model)
	registry := s.protocolRegistry()
	if err := s.validateMarketingCustomProtocol("image", proto); err != nil {
		return resolvedMarketingImageCandidate{}, err
	}
	prov := providerConfig{
		InterfaceType:   proto,
		BaseURL:         strings.TrimRight(strings.TrimSpace(api.BaseURL), "/"),
		APIKey:          strings.TrimSpace(api.APIKey),
		SecretKey:       strings.TrimSpace(api.SecretKey),
		Model:           modelName,
		Count:           "1",
		Quality:         quality,
		ImageResolution: resolution,
		registry:        registry,
	}
	capCfg, capErr := customMediaCapability("image", prov, registry)
	if capErr != nil {
		return resolvedMarketingImageCandidate{}, capErr
	}
	prov.CapabilityConfig = capCfg
	return resolvedMarketingImageCandidate{
		Provider:  prov,
		ModelName: modelName,
		Source:    "营销工作台 · 自定义图片大模型 API",
	}, nil
}

func (s *Service) resolveMarketingCoverImageCandidatesForSetting(userID string, setting MarketingWorkbenchSetting) ([]resolvedMarketingImageCandidate, error) {
	if setting.Cover.Source == MarketingModelSourceCustom {
		cand, err := s.buildCustomImageProviderCandidate(setting.Cover.CustomAPI, setting.Cover.Quality, setting.Cover.Resolution)
		if err != nil {
			return nil, ecommerceErr("UNAVAILABLE", "营销工作台封面图片大模型 API 配置不可用："+err.Error())
		}
		return []resolvedMarketingImageCandidate{cand}, nil
	}

	var out []resolvedMarketingImageCandidate
	for _, ref := range []EcommerceAgentModelRef{setting.Cover.Model, setting.Cover.Fallback} {
		if marketingRefEmpty(ref) {
			continue
		}
		prov, display, err := s.resolveMarketingChannelModelProvider(userID, ref, "image", false)
		if err == nil {
			prov.Count = "1"
			if setting.Cover.Quality != "" && setting.Cover.Quality != "auto" {
				prov.Quality = setting.Cover.Quality
			}
			if setting.Cover.Resolution != "" {
				prov.ImageResolution = setting.Cover.Resolution
			}
			out = append(out, resolvedMarketingImageCandidate{
				Provider:  prov,
				ModelName: display,
				Source:    "营销工作台 · 专属封面图片大模型",
			})
		}
	}
	if len(out) > 0 {
		return out, nil
	}

	if !marketingRefEmpty(setting.Cover.Model) {
		return nil, ecommerceErr("UNAVAILABLE", "后台「营销工作台」所选的封面图片大模型已停用或无权访问，请管理员前往「后台 → 营销工作台」重新配置")
	}

	// 未显式指定时，尝试查找当前用户组可用的第一个已启用图片生成渠道模型作为回退
	var access *userGroupAccess
	var accErr error
	if userID != "" {
		access, accErr = s.userGroupAccess(userID)
	} else {
		access, accErr = s.systemGroupAccess()
	}
	if accErr == nil {
		if channels, chErr := s.repo.EnabledChannelModelsByCapability("image"); chErr == nil {
			sysChannelCache := make(map[string]*model.ModelChannel)
			for _, cm := range channels {
				if isNonGenerativeImageChannelModel(&cm, nil) {
					continue
				}
				if userID != "" && access.requireChannel(cm.ChannelID) != nil {
					continue
				}
				sysCh, seen := sysChannelCache[cm.ChannelID]
				if !seen {
					if list, sysErr := s.repo.SystemChannelsByIDs([]string{cm.ChannelID}, false); sysErr == nil && len(list) == 1 {
						chCopy := list[0]
						sysCh = &chCopy
					}
					sysChannelCache[cm.ChannelID] = sysCh
				}
				if isNonGenerativeImageChannelModel(&cm, sysCh) {
					continue
				}
				if resolved, pErr := s.resolveProviderConfig(providerConfig{ChannelID: cm.ChannelID, ChannelModelKey: cm.ModelKey, Model: cm.ModelKey, Count: "1"}, nil); pErr == nil {
					if isNonGenerativeImageProvider(resolved) {
						continue
					}
					return []resolvedMarketingImageCandidate{{
						Provider:  resolved,
						ModelName: resolved.Model,
						Source:    "站点默认可用图片渠道",
					}}, nil
				}
			}
		}
	}

	return nil, ecommerceErr("UNAVAILABLE", "尚未配置封面图片大模型，请管理员在「后台 → 营销工作台 → 封面图片大模型」中选择图片模型或填写图片 API")
}

func (s *Service) evaluateMarketingWorkbenchReadiness(adminUserID string, setting MarketingWorkbenchSetting) MarketingWorkbenchReadiness {
	_, ffmpegErr := exec.LookPath("ffmpeg")
	r := MarketingWorkbenchReadiness{
		WorkbenchEnabled: setting.Enabled,
		TextSource:       setting.Text.Source,
		CoverSource:      setting.Cover.Source,
		FFmpegReady:      ffmpegErr == nil,
	}

	textCands, textErr := s.resolveMarketingTextCandidatesForSetting(adminUserID, setting, false)
	if textErr == nil && len(textCands) > 0 {
		r.TextReady = true
		r.TextEffectiveModel = textCands[0].ModelName
		r.TextDetail = fmt.Sprintf("已就绪（%s：%s）", textCands[0].Source, textCands[0].ModelName)
	} else if textErr != nil {
		r.TextDetail = textErr.Error()
	}

	visionCands, visionErr := s.resolveMarketingTextCandidatesForSetting(adminUserID, setting, true)
	if visionErr == nil && len(visionCands) > 0 {
		r.VisionReady = true
		r.VisionEffectiveModel = visionCands[0].ModelName
		r.VisionDetail = fmt.Sprintf("支持封面与商品多模态识图（%s）", visionCands[0].ModelName)
	} else {
		r.VisionDetail = "未配置支持识图的模型（开启识图时将自动退回纯文本依据剧本与卖点撰写文案）"
	}

	coverCands, coverErr := s.resolveMarketingCoverImageCandidatesForSetting(adminUserID, setting)
	if coverErr == nil && len(coverCands) > 0 {
		r.CoverImageReady = true
		r.CoverEffectiveModel = coverCands[0].ModelName
		r.CoverDetail = fmt.Sprintf("已就绪（%s：%s）", coverCands[0].Source, coverCands[0].ModelName)
	} else if coverErr != nil {
		r.CoverDetail = coverErr.Error()
	}
	return r
}

// ---------- 管理端连通性实时测试（支持未保存草稿一键测试） ----------

func (s *Service) TestAdminMarketingWorkbenchModel(ctx context.Context, actor *model.User, req MarketingWorkbenchTestRequest) (*MarketingWorkbenchTestResult, error) {
	if err := s.RequireAdmin(actor); err != nil {
		return nil, err
	}
	existing, _, err := s.loadStoredMarketingWorkbenchSetting()
	if err != nil {
		return nil, err
	}
	effective := existing
	if req.Setting != nil {
		normalized, normErr := s.validateAndNormalizeMarketingSetting(actor, *req.Setting, existing)
		if normErr != nil {
			return nil, normErr
		}
		effective = normalized
	}

	target := strings.ToLower(strings.TrimSpace(req.Target))
	if target == "" {
		target = "text"
	}
	started := time.Now()

	switch target {
	case "text", "vision":
		preferVision := target == "vision"
		cands, resErr := s.resolveMarketingTextCandidatesForSetting(actor.ID, effective, preferVision)
		if resErr != nil || len(cands) == 0 {
			return nil, BadAuthRequest("未找到可测试的模型配置：" + errorStringOr(resErr, "请先选择模型或填写 API"))
		}
		cand := cands[0]
		if cand.Config.Mode == "mock" {
			return &MarketingWorkbenchTestResult{
				Target:     target,
				OK:         true,
				DurationMs: time.Since(started).Milliseconds(),
				ModelUsed:  "mock",
				Detail:     "当前处于本地 mock 模式，测试通过",
			}, nil
		}
		var probeImages []string
		if preferVision {
			// 1x1 纯色 PNG 用于验证多模态图片输入协议兼容性
			probeImages = []string{"data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="}
		}
		var out struct {
			Status string `json:"status"`
		}
		testCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
		defer cancel()
		if callErr := s.ecommerceChatJSON(testCtx, cand.Config, "marketing-admin-test", `请严格只输出合法 JSON：{"status":"ok"}`, `测试连通性，返回 {"status":"ok"}`, probeImages, &out); callErr != nil {
			return nil, WrapAppError(http.StatusBadGateway, "文本 API 连通性测试失败："+providerUserFacingErrorMessage(callErr), callErr)
		}
		return &MarketingWorkbenchTestResult{
			Target:     target,
			OK:         true,
			DurationMs: time.Since(started).Milliseconds(),
			ModelUsed:  cand.ModelName,
			Detail:     fmt.Sprintf("%s 响应正常（%d ms）", cand.ModelName, time.Since(started).Milliseconds()),
		}, nil

	case "cover":
		cands, resErr := s.resolveMarketingCoverImageCandidatesForSetting(actor.ID, effective)
		if resErr != nil || len(cands) == 0 {
			return nil, BadAuthRequest("未找到可测试的封面图片大模型：" + errorStringOr(resErr, "请先选择图片模型或填写图片 API"))
		}
		cand := cands[0]
		if ecommerceConfig().Mode == "mock" && cand.Provider.BaseURL == "" {
			return &MarketingWorkbenchTestResult{
				Target:     target,
				OK:         true,
				DurationMs: time.Since(started).Milliseconds(),
				ModelUsed:  "mock-image",
				Detail:     "当前处于本地 mock 模式，测试通过",
			}, nil
		}
		input, prepErr := prepareMarketingImageGenerationInput(cand.Provider, "Minimalist clean e-commerce product podium studio background, soft lighting, high contrast", "3:4", effective.Cover.Quality, effective.Cover.Resolution, nil)
		if prepErr != nil {
			return nil, BadAuthRequest("封面图片参数初始化失败：" + prepErr.Error())
		}
		testCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
		defer cancel()
		registry := cand.Provider.registry
		if registry == nil {
			registry = s.protocolRegistry()
		}
		testCtx = context.WithValue(testCtx, providerAnalyticsKey{}, providerAnalyticsContext{
			Service: s, Billing: s.taskBilling(), UserID: actor.ID, ChannelID: cand.Provider.ChannelID,
			Capability: "image", Operation: "admin_marketing_cover_test", Model: cand.ModelName,
		})
		testCtx = withProtocolRegistry(testCtx, registry)
		result, callErr := runImageTask(testCtx, input)
		if callErr != nil {
			return nil, WrapAppError(http.StatusBadGateway, "封面图片大模型测试失败："+providerUserFacingErrorMessage(callErr), callErr)
		}
		imgURL, imgDataURL := extractFirstGeneratedImageRef(result)
		if imgURL == "" && imgDataURL == "" {
			return nil, WrapAppError(http.StatusBadGateway, "上游返回成功但未提取到生成的图片数据，请检查生图协议与模型名称是否匹配", nil)
		}
		return &MarketingWorkbenchTestResult{
			Target:     target,
			OK:         true,
			DurationMs: time.Since(started).Milliseconds(),
			ModelUsed:  cand.ModelName,
			Detail:     fmt.Sprintf("%s 生图成功（%d ms）", cand.ModelName, time.Since(started).Milliseconds()),
		}, nil

	default:
		return nil, BadAuthRequest("不支持的测试目标：" + req.Target)
	}
}

func errorStringOr(err error, fallback string) string {
	if err != nil {
		return err.Error()
	}
	return fallback
}

// ---------- AI 封面图片大模型真实生图流水线 ----------

func matchMarketingCaseInsensitiveOption(requested string, allowed []string) (string, bool) {
	req := strings.TrimSpace(requested)
	if req == "" {
		return "", false
	}
	if len(allowed) == 0 {
		return req, true
	}
	for _, item := range allowed {
		if strings.EqualFold(strings.TrimSpace(item), req) {
			return strings.TrimSpace(item), true
		}
	}
	// 兼容后台旧枚举 "hd" -> gpt-image-2 / OpenAI 新枚举 "high"
	if strings.EqualFold(req, "hd") {
		for _, item := range allowed {
			if strings.EqualFold(strings.TrimSpace(item), "high") {
				return strings.TrimSpace(item), true
			}
		}
	}
	if strings.EqualFold(req, "standard") {
		for _, item := range allowed {
			if strings.EqualFold(strings.TrimSpace(item), "medium") {
				return strings.TrimSpace(item), true
			}
		}
	}
	return "", false
}

func prepareMarketingImageGenerationInput(
	prov providerConfig,
	prompt string,
	targetRatio string,
	requestedQuality string,
	requestedResolution string,
	references []providerMedia,
) (canvasGenerationInput, error) {
	var imageProfile *ImageCapabilityConfig
	if prov.CapabilityConfig != nil {
		imageProfile = prov.CapabilityConfig.Image
	}
	if imageProfile == nil {
		imageProfile = DefaultImageCapabilityConfig(prov.InterfaceType, prov.Model)
		prov.CapabilityConfig = &ModelCapabilityConfig{Image: imageProfile}
	}

	prov.Count = "1"

	if imageProfile.Quality.Supported {
		q := strings.TrimSpace(requestedQuality)
		if q != "" && !strings.EqualFold(q, "auto") {
			if matched, ok := matchMarketingCaseInsensitiveOption(q, imageProfile.Quality.Values); ok {
				prov.Quality = matched
			} else {
				prov.Quality = strings.TrimSpace(imageProfile.Quality.Default)
			}
		} else {
			prov.Quality = strings.TrimSpace(imageProfile.Quality.Default)
		}
	} else {
		prov.Quality = ""
	}

	if imageProfile.Resolution.Supported {
		res := strings.TrimSpace(requestedResolution)
		if matched, ok := matchMarketingCaseInsensitiveOption(res, imageProfile.Resolution.Values); ok {
			prov.ImageResolution = matched
		} else {
			prov.ImageResolution = strings.TrimSpace(imageProfile.Resolution.Default)
		}
	} else {
		prov.ImageResolution = ""
	}

	prov.Size = selectMarketingCoverImageSize(imageProfile, targetRatio, prov.ImageResolution)

	// 注意：declaredImageParameterValues 会让 prov.ImageParameters 覆盖顶层字段，
	// 因此仅填充未显式指定的扩展参数默认值，确保 targetRatio / quality / imageResolution 不被默认 1:1 覆盖！
	if len(imageProfile.Parameters) > 0 {
		merged := imageParameterDefaults(imageProfile.Parameters)
		for k, v := range prov.ImageParameters {
			merged[k] = v
		}
		if prov.Size != "" {
			delete(merged, "size")
		}
		if prov.Quality != "" {
			delete(merged, "quality")
		}
		if prov.ImageResolution != "" {
			delete(merged, "imageResolution")
		}
		if prov.Count != "" {
			delete(merged, "count")
		}
		prov.ImageParameters = merged
	}
	if err := applyImageParameterValues(&prov, imageProfile); err != nil {
		return canvasGenerationInput{}, err
	}

	var allowedRefs []providerMedia
	if len(references) > 0 && imageProfile.References.MaxImages > 0 {
		maxRefs := imageProfile.References.MaxImages
		if len(references) > maxRefs {
			allowedRefs = references[:maxRefs]
		} else {
			allowedRefs = references
		}
	}

	return canvasGenerationInput{
		Mode:            "image",
		Prompt:          prompt,
		Config:          prov,
		ImageCapability: imageProfile,
		ReferenceImages: allowedRefs,
		Metadata:        map[string]interface{}{"source": "marketing_cover"},
	}, nil
}

func selectMarketingCoverImageSize(profile *ImageCapabilityConfig, targetRatio string, activeResolution ...string) string {
	if profile == nil || profile.Size.Parameter == "none" {
		return ""
	}
	ratio := strings.TrimSpace(targetRatio)
	if ratio == "" {
		ratio = "3:4"
	}

	// 1. 优先精确匹配 Values 中声明的比例字符串（如 gpt-image-2 的 "3:4" / "16:9"），
	//    交由 applyImageParameterValues 结合实际 ImageResolution (如 4k) 映射像素档位，避免 1k 像素预设与 4k 分辨率冲突！
	for _, val := range profile.Size.Values {
		if strings.EqualFold(strings.TrimSpace(val), ratio) {
			return strings.TrimSpace(val)
		}
	}

	// 2. 若模型仅声明像素枚举或预设档位，优先按当前实际分辨率档位（回退 DefaultTier）匹配精确比例预设
	if len(profile.Size.Presets) > 0 {
		tier := strings.TrimSpace(profile.Size.DefaultTier)
		if len(activeResolution) > 0 && strings.TrimSpace(activeResolution[0]) != "" {
			tier = strings.TrimSpace(activeResolution[0])
		}
		if tier != "" {
			for _, preset := range profile.Size.Presets {
				if strings.EqualFold(preset.Tier, tier) && strings.EqualFold(preset.Ratio, ratio) {
					return firstNonEmptyMarketing(preset.Size, preset.Ratio)
				}
			}
		}
		for _, preset := range profile.Size.Presets {
			if strings.EqualFold(preset.Ratio, ratio) {
				return firstNonEmptyMarketing(preset.Size, preset.Ratio)
			}
		}
	}

	// 3. 按横竖构图方向匹配像素尺寸（如 1024x1536 / 1536x1024 / 1024x1024）
	wantOrientation := ratioOrientation(ratio)
	for _, val := range profile.Size.Values {
		if pixelSizeOrientation(val) == wantOrientation {
			return strings.TrimSpace(val)
		}
	}

	if profile.Size.AllowCustom && profile.Size.Parameter == "aspect_ratio" {
		return ratio
	}
	return strings.TrimSpace(profile.Size.Default)
}

func ratioOrientation(ratio string) string {
	parts := strings.Split(strings.TrimSpace(ratio), ":")
	if len(parts) != 2 {
		return "portrait"
	}
	w, errW := strconv.Atoi(strings.TrimSpace(parts[0]))
	h, errH := strconv.Atoi(strings.TrimSpace(parts[1]))
	if errW != nil || errH != nil || w <= 0 || h <= 0 {
		return "portrait"
	}
	if w == h {
		return "square"
	}
	if w > h {
		return "landscape"
	}
	return "portrait"
}

func pixelSizeOrientation(val string) string {
	clean := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(val), "×", "x"))
	if strings.Contains(clean, ":") {
		return ratioOrientation(clean)
	}
	parts := strings.Split(clean, "x")
	if len(parts) != 2 {
		return ""
	}
	w, errW := strconv.Atoi(strings.TrimSpace(parts[0]))
	h, errH := strconv.Atoi(strings.TrimSpace(parts[1]))
	if errW != nil || errH != nil || w <= 0 || h <= 0 {
		return ""
	}
	if w == h {
		return "square"
	}
	if w > h {
		return "landscape"
	}
	return "portrait"
}

func extractFirstGeneratedImageRef(result map[string]interface{}) (remoteURL string, dataURL string) {
	if result == nil {
		return "", ""
	}
	for _, item := range layeredResultImages(result) {
		for _, k := range []string{"dataUrl", "url", "content", "coverUrl"} {
			v := strings.TrimSpace(stringField(item, k))
			if strings.HasPrefix(v, "data:image/") {
				return "", v
			}
			if strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://") {
				return v, ""
			}
		}
	}
	for _, k := range []string{"dataUrl", "url", "imageUrl"} {
		if v, ok := result[k].(string); ok {
			v = strings.TrimSpace(v)
			if strings.HasPrefix(v, "data:image/") {
				return "", v
			}
			if strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://") {
				return v, ""
			}
		}
	}
	return "", ""
}

func buildMockMarketingCoverPNGDataURL() string {
	// 最小合法 PNG 供测试桩环境无外部上游时验证完整资源入库链路
	return "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAQAAAAECAYAAACp8Z5+AAAAFElEQVR42mNk+M9QzwAEjDAGNgYAAsoaBft652cAAAAASUVORK5CYII="
}

func (s *Service) persistMarketingCoverDataURL(ownerKey, dataURL string) (string, string, error) {
	persisted, err := s.persistGeneratedMediaResultMode(ownerKey, map[string]interface{}{"dataUrl": dataURL}, false, false)
	if err != nil {
		return "", "", err
	}
	resID, _ := persisted["resourceId"].(string)
	resURL, _ := persisted["url"].(string)
	if resID == "" {
		resID = extractCanonicalResourceID(resURL)
	}
	if resURL == "" && resID != "" {
		resURL = assets.FileURL(resID)
	}
	if resID == "" || resURL == "" {
		return "", "", errors.New("封面图片写入资源库失败")
	}
	return resID, resURL, nil
}

func (s *Service) loadMarketingProductRefImages(ownerKey string, asset *MarketingVideoAsset, maxCount int) []string {
	if asset == nil || maxCount <= 0 || len(asset.ProductInfo.ImageResourceIDs) == 0 {
		return nil
	}
	out := make([]string, 0, maxCount)
	for _, resID := range asset.ProductInfo.ImageResourceIDs {
		resID = strings.TrimSpace(resID)
		if resID == "" {
			continue
		}
		res, reader, err := s.OpenResource(ownerKey, resID)
		if err != nil {
			continue
		}
		raw, readErr := io_ReadAllLimitForVision(reader, 3<<20)
		reader.Close()
		if readErr != nil || len(raw) == 0 {
			continue
		}
		mimeType := strings.TrimSpace(res.MimeType)
		if !strings.HasPrefix(mimeType, "image/") {
			continue
		}
		out = append(out, "data:"+mimeType+";base64,"+base64.StdEncoding.EncodeToString(raw))
		if len(out) >= maxCount {
			break
		}
	}
	return out
}

func (s *Service) generateMarketingCoverWithImageModel(
	ctx context.Context,
	actorUserID, ownerKey string,
	asset *MarketingVideoAsset,
	req MarketingCoverRequest,
	ratio, prodName string,
) (*MarketingCoverResponse, error) {
	setting, _, err := s.loadStoredMarketingWorkbenchSetting()
	if err != nil {
		return nil, err
	}
	if !setting.Enabled {
		return nil, Forbidden("管理员已关闭营销工作台功能")
	}
	if !setting.CoverGenerationEnabled {
		return nil, Forbidden("管理员已关闭营销工作台 AI 封面生成功能")
	}

	// 1. 先由多模态视频理解 + 封面艺术总监模型看懂真实视频画面，自动匹配「人物 × 产品」生成高点击率商业封面方案
	plan, suggestErr := s.generateAICoverSuggestion(ctx, actorUserID, ownerKey, asset, setting, req, ratio, prodName)
	coverTitle := plan.CoverTitle
	coverSubTag := plan.CoverSubTag
	coverPrompt := plan.CoverPrompt
	subjectMatchSummary := plan.SubjectMatchSummary
	visualSummary := plan.VisualSummary
	keyframes := plan.Frames
	if suggestErr != nil || strings.TrimSpace(coverPrompt) == "" {
		fallbackSubj := firstNonEmptyMarketing(prodName, clampRunes(visualSummary, 16))
		if fallbackSubj == "" && !isAutoPlaceholderVideoTitle(asset.Title) {
			fallbackSubj = asset.Title
		}
		if fallbackSubj == "" {
			fallbackSubj = "核心人物与产品实拍大片"
		}
		coverTitle = clampRunes(fallbackSubj+"｜一眼种草", 12)
		if coverSubTag == "" {
			coverSubTag = "精选实拍"
		}
		if subjectMatchSummary == "" {
			subjectMatchSummary = buildCoverSubjectMatchSummary("", fallbackSubj, fallbackSubj)
		}
		coverPrompt = fmt.Sprintf("商业杂志级高点击率短视频封面大片，比例 %s，围绕真实人物与产品核心内容（%s）重构黄金三角前景构图，电影级暖调主光搭配柔和轮廓边缘光，85mm f/1.4 大光圈奶油虚化，高审美极简生活方式背景，通透高级调色，顶部预留干净标题安全留白，画面内禁止生成任何文字或水印", ratio, firstNonEmptyMarketing(visualSummary, fallbackSubj))
	}
	fullImagePrompt := coverPrompt
	if strings.TrimSpace(req.StylePrompt) != "" {
		fullImagePrompt = fullImagePrompt + "。封面视觉风格：" + strings.TrimSpace(req.StylePrompt)
	}
	if setting.Cover.StylePrompt != "" {
		fullImagePrompt = fullImagePrompt + "。风格补充要求：" + setting.Cover.StylePrompt
	}

	// 测试桩模式直接落库测试封面资源，确保单元测试无外网也可完整验收
	if ecommerceConfig().Mode == "mock" && setting.Cover.Source != MarketingModelSourceCustom && marketingRefEmpty(setting.Cover.Model) {
		mockDataURL := buildMockMarketingCoverPNGDataURL()
		coverID, storedURL, storeErr := s.persistMarketingCoverDataURL(ownerKey, mockDataURL)
		if storeErr != nil {
			return nil, storeErr
		}
		return &MarketingCoverResponse{
			Mode:                "ai_generate",
			CoverResourceID:     coverID,
			CoverURL:            storedURL,
			CoverTitle:          coverTitle,
			CoverSubTag:         coverSubTag,
			CoverPrompt:         fullImagePrompt,
			SubjectMatchSummary: subjectMatchSummary,
			VisualSummary:       visualSummary,
			Ratio:               ratio,
			ModelUsed:           "mock-image",
		}, nil
	}

	// 2. 解析封面图片大模型（支持主模型失败自动切换备用模型）
	cands, resErr := s.resolveMarketingCoverImageCandidatesForSetting(actorUserID, setting)
	if resErr != nil || len(cands) == 0 {
		return nil, resErr
	}

	// 3. 若开启参考图：融合「真实商品图(最多1张) + 原视频最佳关键帧(最多2帧)」，共最多 3 张参考图，
	//    让 gpt-image-2 同时看清真实人物面部形象与真实商品细节，完成商业级海报重拍升维！
	var refMedia []providerMedia
	hasProductRef := false
	if setting.Cover.UseReferenceImage {
		productRefs := s.loadMarketingProductRefImages(ownerKey, asset, 1)
		candidateFrames := keyframes
		if len(candidateFrames) == 0 {
			candidateFrames = s.sampleMarketingVideoKeyframes(ctx, ownerKey, asset, req.FrameDataURL)
		}
		seenFrame := make(map[string]struct{})
		for _, pf := range productRefs {
			pf = strings.TrimSpace(pf)
			if !strings.HasPrefix(pf, "data:image/") {
				continue
			}
			seenFrame[pf] = struct{}{}
			refMedia = append(refMedia, providerMedia{DataURL: pf})
			hasProductRef = true
		}
		for _, f := range candidateFrames {
			f = strings.TrimSpace(f)
			if !strings.HasPrefix(f, "data:image/") {
				continue
			}
			if _, dup := seenFrame[f]; dup {
				continue
			}
			seenFrame[f] = struct{}{}
			refMedia = append(refMedia, providerMedia{DataURL: f})
			if len(refMedia) >= 3 {
				break
			}
		}
	}
	promptWithRefGuide := fullImagePrompt
	if len(refMedia) > 0 {
		refScopeNote := "参考图包含原视频真实人物与场景关键帧"
		if hasProductRef {
			refScopeNote = "参考图同时包含真实商品实拍图与原视频真实人物关键帧"
		}
		promptWithRefGuide = "请作为顶级商业摄影团队进行【高点击率杂志封面级重拍升维】（切勿简单复刻平淡原片截图！）：" + refScopeNote + "。严格保留原人物真实面貌特征与商品真实外观/材质/配色，同时全面升级人物与产品的互动姿势（黄金分割前景视觉焦点、极具感染力的眼神与神态），彻底升级光线（暖调商业主光+精致轮廓边缘光）、85mm f/1.4 大光圈奶油虚化景深、干净高审美极简布景与通透高级色彩分级，留出干净标题排版安全区，画面内严禁生成任何文字、伪字幕或水印。" + fullImagePrompt
	}

	var lastErr error
	for _, cand := range cands {
		activePrompt := fullImagePrompt
		if len(refMedia) > 0 {
			activePrompt = promptWithRefGuide
		}
		dataURL, genErr := s.invokeMarketingCoverImageCandidate(ctx, actorUserID, cand, activePrompt, ratio, setting.Cover.Quality, setting.Cover.Resolution, refMedia)
		if genErr != nil && len(refMedia) > 0 {
			// 若上游生图网关仅实现了 /images/generations 文生图而拒绝参考图输入，自动降级为携带视频视觉摘要的纯文生图重试一次
			dataURL, genErr = s.invokeMarketingCoverImageCandidate(ctx, actorUserID, cand, fullImagePrompt, ratio, setting.Cover.Quality, setting.Cover.Resolution, nil)
		}
		if genErr != nil {
			lastErr = genErr
			continue
		}

		coverID, storedURL, storeErr := s.persistMarketingCoverDataURL(ownerKey, dataURL)
		if storeErr != nil {
			return nil, storeErr
		}
		return &MarketingCoverResponse{
			Mode:                "ai_generate",
			CoverResourceID:     coverID,
			CoverURL:            storedURL,
			CoverTitle:          coverTitle,
			CoverSubTag:         coverSubTag,
			CoverPrompt:         fullImagePrompt,
			SubjectMatchSummary: subjectMatchSummary,
			VisualSummary:       visualSummary,
			Ratio:               ratio,
			ModelUsed:           cand.ModelName,
		}, nil
	}

	return nil, ecommerceErr("UPSTREAM_ERROR", "AI 封面图片大模型生成失败："+providerUserFacingErrorMessage(lastErr))
}

func (s *Service) invokeMarketingCoverImageCandidate(
	ctx context.Context,
	actorUserID string,
	cand resolvedMarketingImageCandidate,
	prompt, ratio, quality, resolution string,
	refs []providerMedia,
) (string, error) {
	input, err := prepareMarketingImageGenerationInput(cand.Provider, prompt, ratio, quality, resolution, refs)
	if err != nil {
		return "", err
	}
	callCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	registry := cand.Provider.registry
	if registry == nil {
		registry = s.protocolRegistry()
	}
	callCtx = context.WithValue(callCtx, providerAnalyticsKey{}, providerAnalyticsContext{
		Service: s, Billing: s.taskBilling(), UserID: actorUserID, ChannelID: cand.Provider.ChannelID,
		Capability: "image", Operation: "marketing_cover_generate", Model: cand.ModelName,
	})
	callCtx = withProtocolRegistry(callCtx, registry)
	result, err := runImageTask(callCtx, input)
	if err != nil {
		return "", err
	}
	remoteURL, inlineDataURL := extractFirstGeneratedImageRef(result)
	if inlineDataURL != "" {
		return inlineDataURL, nil
	}
	if remoteURL != "" {
		maxBytes := int64(32 << 20)
		if policy, pErr := s.RuntimePolicy(); pErr == nil && policy.Resource.GeneratedFileMB > 0 {
			maxBytes = megabytes(policy.Resource.GeneratedFileMB)
		}
		downloaded, dlErr := downloadRemoteResource(remoteURL, maxBytes)
		if dlErr != nil {
			return "", dlErr
		}
		mimeType := downloaded.mimeType
		if !strings.HasPrefix(mimeType, "image/") {
			mimeType = "image/png"
		}
		return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(downloaded.data), nil
	}
	return "", errors.New("生图模型未返回有效图片数据")
}
