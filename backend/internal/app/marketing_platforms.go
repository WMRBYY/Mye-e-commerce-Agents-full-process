package app

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// MarketingPlatformCapabilities 如实描述每个平台当前真实支持的接入能力与限制。
// 未获官方授权或未实现的自动直发功能绝不伪装成已接入。
type MarketingPlatformCapabilities struct {
	ID                        string                  `json:"id"`
	Name                      string                  `json:"name"`
	Region                    string                  `json:"region"` // domestic | global
	PriorityTier              int                     `json:"priorityTier"`
	AccessBadge               string                  `json:"accessBadge"`
	PrimaryExecutionMode      string                  `json:"primaryExecutionMode"` // official_api | browser_assisted | export_package
	SupportsOfficialAPI       bool                    `json:"supportsOfficialApi"`
	OfficialAPIConfigured     bool                    `json:"officialApiConfigured"`
	OfficialAPIStatusNote     string                  `json:"officialApiStatusNote"`
	RequiredOfficialScopes    []string                `json:"requiredOfficialScopes"`
	SupportsBrowserAssist     bool                    `json:"supportsBrowserAssist"`
	BrowserAssistNote         string                  `json:"browserAssistNote"`
	RequiresManualConfirm     bool                    `json:"requiresManualConfirm"`
	ManualConfirmReason       string                  `json:"manualConfirmReason"`
	SupportsCustomCover       bool                    `json:"supportsCustomCover"`
	CoverRatios               []string                `json:"coverRatios"`
	SupportsScheduledPublish  bool                    `json:"supportsScheduledPublish"`
	ScheduleModeNote          string                  `json:"scheduleModeNote"`
	ScheduleMinLeadMinutes    int                     `json:"scheduleMinLeadMinutes"`
	ScheduleMaxDays           int                     `json:"scheduleMaxDays"`
	SupportsAutoLinkBackfill  bool                    `json:"supportsAutoLinkBackfill"`
	SupportsMetricsSync       bool                    `json:"supportsMetricsSync"`
	SupportsProductLink       bool                    `json:"supportsProductLink"`
	ProductLinkPermissionNote string                  `json:"productLinkPermissionNote"`
	CreatorUploadURL          string                  `json:"creatorUploadUrl"`
	CreatorManageURL          string                  `json:"creatorManageUrl"`
	LoginURL                  string                  `json:"loginUrl"`
	SupportedFields           []string                `json:"supportedFields"`
	Limits                    MarketingPlatformLimits `json:"limits"`
	DefaultStylePrompt        string                  `json:"-"`
}

type MarketingPlatformLimits struct {
	TitleMinRunes       int      `json:"titleMinRunes"`
	TitleMaxRunes       int      `json:"titleMaxRunes"`
	TitleLabel          string   `json:"titleLabel"`
	DescriptionMinRunes int      `json:"descriptionMinRunes"`
	DescriptionMaxRunes int      `json:"descriptionMaxRunes"`
	DescriptionLabel    string   `json:"descriptionLabel"`
	MaxHashtags         int      `json:"maxHashtags"`
	MaxSingleTagRunes   int      `json:"maxSingleTagRunes,omitempty"`
	MaxTagsTotalChars   int      `json:"maxTagsTotalChars,omitempty"`
	AllowExternalLinks  bool     `json:"allowExternalLinks"`
	ForbidAngleBrackets bool     `json:"forbidAngleBrackets,omitempty"`
	UseXWeightedCount   bool     `json:"useXWeightedCount,omitempty"`
	XStandardWeightMax  int      `json:"xStandardWeightMax,omitempty"`
	MaxVideoSizeMB      int      `json:"maxVideoSizeMB"`
	MaxDurationSeconds  int      `json:"maxDurationSeconds"`
	AcceptedMimeTypes   []string `json:"acceptedMimeTypes"`
	CategoryOptions     []string `json:"categoryOptions,omitempty"`
	VisibilityOptions   []string `json:"visibilityOptions,omitempty"`
	DisclosureOptions   []string `json:"disclosureOptions,omitempty"`
}

func oauthConfigured(prefix string) bool {
	return strings.TrimSpace(os.Getenv(prefix+"_CLIENT_ID")) != "" &&
		strings.TrimSpace(os.Getenv(prefix+"_CLIENT_SECRET")) != ""
}

// MarketingPlatformCatalog 返回当前前台开放的营销分发平台目录（已过滤管理员关闭的平台）。
func (s *Service) MarketingPlatformCatalog() []MarketingPlatformCapabilities {
	all := s.MarketingPlatformCatalogAll()
	if s == nil || s.repo == nil {
		return all
	}
	setting, hasSaved, err := s.loadStoredMarketingWorkbenchSetting()
	if err != nil || !hasSaved || len(setting.DisabledPlatforms) == 0 {
		return all
	}
	disabled := make(map[string]bool, len(setting.DisabledPlatforms))
	for _, id := range setting.DisabledPlatforms {
		disabled[normalizeMarketingPlatformID(id)] = true
	}
	out := make([]MarketingPlatformCapabilities, 0, len(all))
	for _, p := range all {
		if !disabled[p.ID] {
			out = append(out, p)
		}
	}
	return out
}

// MarketingPlatformCatalogAll 返回所有计划支持平台的完整能力目录（供管理后台开关与元信息展示使用）。
func (s *Service) MarketingPlatformCatalogAll() []MarketingPlatformCapabilities {
	acceptedVideoMimes := []string{"video/mp4", "video/quicktime"}
	return []MarketingPlatformCapabilities{
		{
			ID:                        "douyin",
			Name:                      "抖音",
			Region:                    "domestic",
			PriorityTier:              1,
			AccessBadge:               "浏览器辅助发布 · 需人工确认",
			PrimaryExecutionMode:      "browser_assisted",
			SupportsOfficialAPI:       true,
			OfficialAPIConfigured:     oauthConfigured("MEIYE_DOUYIN_OPEN"),
			OfficialAPIStatusNote:     conditionalOAuthNote("MEIYE_DOUYIN_OPEN", "抖音开放平台需企业主体申请 video.create 与 video.data 权限"),
			RequiredOfficialScopes:    []string{"user_info", "video.create", "video.list", "video.data"},
			SupportsBrowserAssist:     true,
			BrowserAssistNote:         "自动打开抖音创作者服务平台，完成云端视频流式注入、标题/简介/话题联想与 4:3+3:4 双封面填充，停在发布页由您点击发布。",
			RequiresManualConfirm:     true,
			ManualConfirmReason:       "遵循国内平台合规与防风控规范，需由创作者本人核对自主声明并点击最终「发布 / 定时发布」。",
			SupportsCustomCover:       true,
			CoverRatios:               []string{"3:4", "4:3"},
			SupportsScheduledPublish:  true,
			ScheduleModeNote:          "抖音创作者后台支持 2 小时后至 14 天内的定时发布设置（需浏览器助手在线完成预填并由人工确认提交）。",
			ScheduleMinLeadMinutes:    120,
			ScheduleMaxDays:           14,
			SupportsAutoLinkBackfill:  true,
			SupportsMetricsSync:       true,
			SupportsProductLink:       false,
			ProductLinkPermissionNote: "小黄车/精选联盟商品挂载需独立开通抖音电商带货口碑分与官方带货权限，普通视频发布权限不包含商品挂载，需在创作者页面手动添加。",
			CreatorUploadURL:          "https://creator.douyin.com/creator-micro/content/upload",
			CreatorManageURL:          "https://creator.douyin.com/creator-micro/content/manage",
			LoginURL:                  "https://creator.douyin.com/",
			SupportedFields:           []string{"title", "description", "hashtags", "cover", "visibility", "contentDisclosure", "scheduledAt"},
			Limits: MarketingPlatformLimits{
				TitleMinRunes:       1,
				TitleMaxRunes:       30,
				TitleLabel:          "作品标题",
				DescriptionMinRunes: 0,
				DescriptionMaxRunes: 1000,
				DescriptionLabel:    "作品简介",
				MaxHashtags:         5,
				MaxSingleTagRunes:   20,
				AllowExternalLinks:  false,
				MaxVideoSizeMB:      4096,
				MaxDurationSeconds:  1800,
				AcceptedMimeTypes:   acceptedVideoMimes,
				VisibilityOptions:   []string{"公开", "好友可见", "仅自己可见"},
				DisclosureOptions:   []string{"无声明", "内容由AI辅助生成", "自行拍摄"},
			},
			DefaultStylePrompt: "简短、有吸引力、黄金前3秒痛点/场景切入，突出真实使用场景与评论互动引导，禁止站外引流链接或微信号，话题精炼不超过5个。",
		},
		{
			ID:                        "xiaohongshu",
			Name:                      "小红书",
			Region:                    "domestic",
			PriorityTier:              1,
			AccessBadge:               "浏览器辅助发布 · 需人工确认",
			PrimaryExecutionMode:      "browser_assisted",
			SupportsOfficialAPI:       false,
			OfficialAPIConfigured:     false,
			OfficialAPIStatusNote:     "小红书未向通用第三方 SaaS 开放个人/商家视频直发公共 API，采用创作者服务平台低频 DOM 辅助填写。",
			RequiredOfficialScopes:    []string{},
			SupportsBrowserAssist:     true,
			BrowserAssistNote:         "仅以拟人低频 DOM 操作在小红书创作服务平台传视频、填标题与正文、点选同名话题，并在视频上传完成后自动补 3:4 封面，不直接调用小红书私有接口。",
			RequiresManualConfirm:     true,
			ManualConfirmReason:       "需由创作者核对原创声明、自主声明并点击最终「发布 / 定时发布」。",
			SupportsCustomCover:       true,
			CoverRatios:               []string{"3:4"},
			SupportsScheduledPublish:  true,
			ScheduleModeNote:          "小红书后台支持 2 小时后至 14 天内定时发布（由浏览器助手预填时间，您确认提交后由平台托管定时）。",
			ScheduleMinLeadMinutes:    120,
			ScheduleMaxDays:           14,
			SupportsAutoLinkBackfill:  true,
			SupportsMetricsSync:       true,
			SupportsProductLink:       false,
			ProductLinkPermissionNote: "小红书商品笔记挂车需开通小红书千帆店铺或买手选品中心资质，请在发布页确认前手动关联商品规格。",
			CreatorUploadURL:          "https://creator.xiaohongshu.com/publish/publish?source=official&target=video",
			CreatorManageURL:          "https://creator.xiaohongshu.com/new/note-manager",
			LoginURL:                  "https://creator.xiaohongshu.com/login",
			SupportedFields:           []string{"title", "description", "hashtags", "cover", "visibility", "contentDisclosure", "scheduledAt"},
			Limits: MarketingPlatformLimits{
				TitleMinRunes:       1,
				TitleMaxRunes:       20,
				TitleLabel:          "笔记标题",
				DescriptionMinRunes: 1,
				DescriptionMaxRunes: 1000,
				DescriptionLabel:    "笔记正文",
				MaxHashtags:         10,
				MaxSingleTagRunes:   20,
				AllowExternalLinks:  false,
				MaxVideoSizeMB:      4096,
				MaxDurationSeconds:  900,
				AcceptedMimeTypes:   acceptedVideoMimes,
				VisibilityOptions:   []string{"公开可见", "仅自己可见", "仅互关好友可见"},
				DisclosureOptions:   []string{"无声明", "原创声明", "AI合成内容声明"},
			},
			DefaultStylePrompt: "自然分享、生活化口吻、克制使用表情符号，突出商品细节与场景搭配；严禁编造虚假亲身试用体验，严禁站外链接与微信号，标题不超过20字。",
		},
		{
			ID:                        "kuaishou",
			Name:                      "快手",
			Region:                    "domestic",
			PriorityTier:              1,
			AccessBadge:               "浏览器辅助发布 · 需人工确认",
			PrimaryExecutionMode:      "browser_assisted",
			SupportsOfficialAPI:       true,
			OfficialAPIConfigured:     oauthConfigured("MEIYE_KUAISHOU_OPEN"),
			OfficialAPIStatusNote:     conditionalOAuthNote("MEIYE_KUAISHOU_OPEN", "快手开放平台需申请 user_video_publish 与 user_video_info 权限"),
			RequiredOfficialScopes:    []string{"user_info", "user_video_publish", "user_video_info"},
			SupportsBrowserAssist:     true,
			BrowserAssistNote:         "自动打开快手创作者服务平台上传视频、填写作品描述与话题标签、设置 3:4 竖版封面与定时时间，停在发布页等待您确认。",
			RequiresManualConfirm:     true,
			ManualConfirmReason:       "需由创作者勾选原创/AI声明并点击最终「发布」。",
			SupportsCustomCover:       true,
			CoverRatios:               []string{"3:4"},
			SupportsScheduledPublish:  true,
			ScheduleModeNote:          "快手创作者后台支持 2 小时后至 14 天内定时发布设置，需人工确认提交。",
			ScheduleMinLeadMinutes:    120,
			ScheduleMaxDays:           14,
			SupportsAutoLinkBackfill:  true,
			SupportsMetricsSync:       true,
			SupportsProductLink:       false,
			ProductLinkPermissionNote: "快手小黄车挂载需开通快手小店/快分销带货权限，普通内容发布不包含商品车自动绑定。",
			CreatorUploadURL:          "https://cp.kuaishou.com/article/publish/video",
			CreatorManageURL:          "https://cp.kuaishou.com/article/manage/video",
			LoginURL:                  "https://cp.kuaishou.com/",
			SupportedFields:           []string{"description", "hashtags", "cover", "category", "visibility", "contentDisclosure", "scheduledAt"},
			Limits: MarketingPlatformLimits{
				TitleMinRunes:       0,
				TitleMaxRunes:       30,
				TitleLabel:          "封面短标题（选填）",
				DescriptionMinRunes: 1,
				DescriptionMaxRunes: 500,
				DescriptionLabel:    "作品描述",
				MaxHashtags:         5,
				MaxSingleTagRunes:   20,
				AllowExternalLinks:  false,
				MaxVideoSizeMB:      4096,
				MaxDurationSeconds:  1800,
				AcceptedMimeTypes:   acceptedVideoMimes,
				VisibilityOptions:   []string{"公开", "好友可见", "仅自己可见"},
				DisclosureOptions:   []string{"无声明", "原创作品", "AI生成内容"},
			},
			DefaultStylePrompt: "口语化、接地气、节奏直白，开门见山展示商品核心特点与使用过程，描述控制在500字以内，不放外链。",
		},
		{
			ID:                        "wechat_channels",
			Name:                      "微信视频号",
			Region:                    "domestic",
			PriorityTier:              1,
			AccessBadge:               "浏览器辅助发布 · 需人工确认",
			PrimaryExecutionMode:      "browser_assisted",
			SupportsOfficialAPI:       false,
			OfficialAPIConfigured:     false,
			OfficialAPIStatusNote:     "微信视频号助手未提供第三方 SaaS 公开视频直发接口，采用视频号助手创作者后台浏览器辅助填充。",
			RequiredOfficialScopes:    []string{},
			SupportsBrowserAssist:     true,
			BrowserAssistNote:         "支持视频号助手 wujie-app Shadow DOM 表单：流式填入云端视频、填写 6-16 字短标题、描述与 #话题，并在上传完成后设置 3:4 与 4:3 封面（注：视频号作品无公开独立网页链接，仅回传发表状态与时间）。",
			RequiresManualConfirm:     true,
			ManualConfirmReason:       "视频号需微信扫码保活及人工核对原创声明、地理位置与定时时间后点击「发表」。",
			SupportsCustomCover:       true,
			CoverRatios:               []string{"3:4", "4:3"},
			SupportsScheduledPublish:  true,
			ScheduleModeNote:          "视频号后台支持定时发表，预填后需人工点击「发表」确认；建议发表后核对列表中的实际记录时间。",
			ScheduleMinLeadMinutes:    120,
			ScheduleMaxDays:           14,
			SupportsAutoLinkBackfill:  true,
			SupportsMetricsSync:       true,
			SupportsProductLink:       false,
			ProductLinkPermissionNote: "视频号小店商品链接挂载需绑定微信小店/视频号橱窗权限，请在视频号助手页面手动选择商品链接。",
			CreatorUploadURL:          "https://channels.weixin.qq.com/platform/post/create",
			CreatorManageURL:          "https://channels.weixin.qq.com/platform/post/list",
			LoginURL:                  "https://channels.weixin.qq.com/login.html",
			SupportedFields:           []string{"title", "description", "hashtags", "cover", "contentDisclosure", "scheduledAt"},
			Limits: MarketingPlatformLimits{
				TitleMinRunes:       6,
				TitleMaxRunes:       16,
				TitleLabel:          "短标题（6-16字）",
				DescriptionMinRunes: 1,
				DescriptionMaxRunes: 1000,
				DescriptionLabel:    "视频描述",
				MaxHashtags:         8,
				MaxSingleTagRunes:   20,
				AllowExternalLinks:  false,
				MaxVideoSizeMB:      4096,
				MaxDurationSeconds:  1800,
				AcceptedMimeTypes:   acceptedVideoMimes,
				DisclosureOptions:   []string{"无声明", "声明原创", "AI生成内容声明"},
			},
			DefaultStylePrompt: "清晰易懂、温和可信、适合微信熟人社交转发与圈层传播；短标题严格控制在6到16个汉字之间（仅限汉字/字母/数字与常见空格），不放站外引流信息。",
		},
		{
			ID:                        "bilibili",
			Name:                      "哔哩哔哩",
			Region:                    "domestic",
			PriorityTier:              2,
			AccessBadge:               "浏览器辅助发布 · 需人工确认",
			PrimaryExecutionMode:      "browser_assisted",
			SupportsOfficialAPI:       true,
			OfficialAPIConfigured:     oauthConfigured("MEIYE_BILIBILI_OPEN"),
			OfficialAPIStatusNote:     conditionalOAuthNote("MEIYE_BILIBILI_OPEN", "B站开放平台需申请 ARC_BASE 稿件投递与数据查询权限"),
			RequiredOfficialScopes:    []string{"USER_INFO", "ARC_BASE", "ARC_STAT"},
			SupportsBrowserAssist:     true,
			BrowserAssistNote:         "自动打开 B 站创作中心上传视频、设置 16:9/4:3 封面、填写稿件标题/简介/标签、选择分区与定时，停在投稿页由您勾选必选创作声明并提交。",
			RequiresManualConfirm:     true,
			ManualConfirmReason:       "B 站投稿必须由作者本人勾选「创作声明」与自制/转载属性并点击投稿。",
			SupportsCustomCover:       true,
			CoverRatios:               []string{"16:9", "4:3"},
			SupportsScheduledPublish:  true,
			ScheduleModeNote:          "B 站创作中心支持距离当前 2 小时以上、14 天以内的定时发布（需人工点击定时投稿确认）。",
			ScheduleMinLeadMinutes:    120,
			ScheduleMaxDays:           14,
			SupportsAutoLinkBackfill:  true,
			SupportsMetricsSync:       true,
			SupportsProductLink:       false,
			ProductLinkPermissionNote: "B站蓝链带货/悬赏计划需开通花火或悬赏带货权限并在评论置顶/商品栏手动绑定。",
			CreatorUploadURL:          "https://member.bilibili.com/platform/upload/video/frame",
			CreatorManageURL:          "https://member.bilibili.com/platform/upload-manager/article",
			LoginURL:                  "https://passport.bilibili.com/login",
			SupportedFields:           []string{"title", "description", "hashtags", "cover", "category", "contentDisclosure", "scheduledAt"},
			Limits: MarketingPlatformLimits{
				TitleMinRunes:       1,
				TitleMaxRunes:       80,
				TitleLabel:          "稿件标题",
				DescriptionMinRunes: 0,
				DescriptionMaxRunes: 2000,
				DescriptionLabel:    "稿件简介",
				MaxHashtags:         10,
				MaxSingleTagRunes:   20,
				AllowExternalLinks:  true,
				MaxVideoSizeMB:      8192,
				MaxDurationSeconds:  3600,
				AcceptedMimeTypes:   acceptedVideoMimes,
				CategoryOptions:     []string{"时尚", "生活", "科技", "数码", "美食", "家居房产", "汽车", "人工智能", "知识"},
				DisclosureOptions:   []string{"自制稿件", "AI辅助创作声明"},
			},
			DefaultStylePrompt: "突出内容信息量、产品细节拆解、对比看点或故事感，标题具体不标题党（≤80字），简介分段清晰，标签不超过10个且单个不超过20字。",
		},
		{
			ID:                        "youtube",
			Name:                      "YouTube",
			Region:                    "global",
			PriorityTier:              2,
			AccessBadge:               conditionalBadge("MEIYE_YOUTUBE_OAUTH", "官方授权发布 / 浏览器辅助", "浏览器辅助发布 · 需人工确认"),
			PrimaryExecutionMode:      conditionalMode("MEIYE_YOUTUBE_OAUTH", "official_api", "browser_assisted"),
			SupportsOfficialAPI:       true,
			OfficialAPIConfigured:     oauthConfigured("MEIYE_YOUTUBE_OAUTH"),
			OfficialAPIStatusNote:     conditionalOAuthNote("MEIYE_YOUTUBE_OAUTH", "需在 Google Cloud Console 配置 YouTube Data API v3 OAuth 客户端并通过配额审核"),
			RequiredOfficialScopes:    []string{"https://www.googleapis.com/auth/youtube.upload", "https://www.googleapis.com/auth/youtube.readonly", "https://www.googleapis.com/auth/yt-analytics.readonly"},
			SupportsBrowserAssist:     true,
			BrowserAssistNote:         "支持在 YouTube Studio 上传视频、填写英文/多语标题与描述（禁止含尖括号 <>）、上传 16:9 缩略图与标签，停在公开范围步骤由您核对儿童内容选项并确认发布。",
			RequiresManualConfirm:     !oauthConfigured("MEIYE_YOUTUBE_OAUTH"),
			ManualConfirmReason:       "浏览器辅助模式下需由创作者核对 COPPA「是否面向儿童」声明与公开/定时设置后确认保存。",
			SupportsCustomCover:       true,
			CoverRatios:               []string{"16:9"},
			SupportsScheduledPublish:  true,
			ScheduleModeNote:          "YouTube Studio 支持预设排期（Scheduled），官方 API 模式下可直接写入 publishAt，浏览器模式下预填后由您确认。",
			ScheduleMinLeadMinutes:    30,
			ScheduleMaxDays:           60,
			SupportsAutoLinkBackfill:  true,
			SupportsMetricsSync:       true,
			SupportsProductLink:       false,
			ProductLinkPermissionNote: "YouTube Shopping 商品挂载需频道满足合作伙伴计划门槛并关联 Google Merchant Center。",
			CreatorUploadURL:          "https://www.youtube.com/upload",
			CreatorManageURL:          "https://studio.youtube.com/",
			LoginURL:                  "https://accounts.google.com/",
			SupportedFields:           []string{"title", "description", "hashtags", "cover", "category", "visibility", "contentDisclosure", "scheduledAt"},
			Limits: MarketingPlatformLimits{
				TitleMinRunes:       1,
				TitleMaxRunes:       100,
				TitleLabel:          "Video Title",
				DescriptionMinRunes: 0,
				DescriptionMaxRunes: 5000,
				DescriptionLabel:    "Description",
				MaxHashtags:         15,
				MaxTagsTotalChars:   500,
				AllowExternalLinks:  true,
				ForbidAngleBrackets: true,
				MaxVideoSizeMB:      8192,
				MaxDurationSeconds:  3600,
				AcceptedMimeTypes:   acceptedVideoMimes,
				CategoryOptions:     []string{"Howto & Style", "People & Blogs", "Science & Technology", "Entertainment", "Education"},
				VisibilityOptions:   []string{"Public", "Unlisted", "Private"},
				DisclosureOptions:   []string{"Not Made for Kids", "Altered or synthetic content disclosure"},
			},
			DefaultStylePrompt: "地道自然的英文（或用户指定语种）标题与详细说明，包含搜索友好关键词、清晰段落结构与标签建议；严禁出现 < 或 > 尖括号字符。",
		},
		{
			ID:                        "tiktok",
			Name:                      "TikTok",
			Region:                    "global",
			PriorityTier:              3,
			AccessBadge:               conditionalBadge("MEIYE_TIKTOK_OPEN", "官方授权发布", "半自动引导 + 素材包导出"),
			PrimaryExecutionMode:      conditionalMode("MEIYE_TIKTOK_OPEN", "official_api", "browser_assisted"),
			SupportsOfficialAPI:       true,
			OfficialAPIConfigured:     oauthConfigured("MEIYE_TIKTOK_OPEN"),
			OfficialAPIStatusNote:     conditionalOAuthNote("MEIYE_TIKTOK_OPEN", "需在 TikTok for Developers 申请 Content Posting API (video.upload / video.publish) 应用审核"),
			RequiredOfficialScopes:    []string{"user.info.basic", "video.upload", "video.publish", "video.list"},
			SupportsBrowserAssist:     true,
			BrowserAssistNote:         "支持打开 TikTok Studio 网页上传页（tiktok.com/tiktokstudio/upload），辅助投递视频文件与配文草稿；若当前网络/风控拦截自动注入，自动切换为一键复制文案与下载素材包人工确认。",
			RequiresManualConfirm:     true,
			ManualConfirmReason:       "TikTok Studio 网页端涉及版税音乐检查、AI 内容标签与跨区安全校验，必须由本人人工确认 Post。",
			SupportsCustomCover:       false,
			CoverRatios:               []string{"9:16"},
			SupportsScheduledPublish:  false,
			ScheduleModeNote:          "TikTok 网页定时仅面向商业号/创作者账号特定地区开放，营销工作台仅提供到点发布提醒，不伪装自动定时发布。",
			ScheduleMinLeadMinutes:    60,
			ScheduleMaxDays:           10,
			SupportsAutoLinkBackfill:  false,
			SupportsMetricsSync:       false,
			SupportsProductLink:       false,
			ProductLinkPermissionNote: "TikTok Shop 小黄车挂载需通过 TikTok Shop Seller Center / Affiliate 独立绑定，仅可在 TikTok App 内挂载商品。",
			CreatorUploadURL:          "https://www.tiktok.com/tiktokstudio/upload",
			CreatorManageURL:          "https://www.tiktok.com/tiktokstudio/content",
			LoginURL:                  "https://www.tiktok.com/login",
			SupportedFields:           []string{"description", "hashtags", "visibility", "contentDisclosure"},
			Limits: MarketingPlatformLimits{
				TitleMinRunes:       0,
				TitleMaxRunes:       0,
				TitleLabel:          "",
				DescriptionMinRunes: 1,
				DescriptionMaxRunes: 2200,
				DescriptionLabel:    "Caption",
				MaxHashtags:         8,
				AllowExternalLinks:  false,
				MaxVideoSizeMB:      2048,
				MaxDurationSeconds:  600,
				AcceptedMimeTypes:   acceptedVideoMimes,
				VisibilityOptions:   []string{"Everyone", "Friends", "Only you"},
				DisclosureOptions:   []string{"None", "AI-generated content"},
			},
			DefaultStylePrompt: "简洁自然的海外短视频英语口吻，前两句抓眼球，搭配3-6个精准品类话题标签（#hashtag），不堆砌无关大词。",
		},
		{
			ID:                        "instagram",
			Name:                      "Instagram",
			Region:                    "global",
			PriorityTier:              3,
			AccessBadge:               "浏览器辅助发布 · 需人工确认",
			PrimaryExecutionMode:      "browser_assisted",
			SupportsOfficialAPI:       true,
			OfficialAPIConfigured:     oauthConfigured("MEIYE_INSTAGRAM_GRAPH"),
			OfficialAPIStatusNote:     conditionalOAuthNote("MEIYE_INSTAGRAM_GRAPH", "Instagram Graph API Reels 直发仅支持绑定 Facebook Page 的 Instagram Professional 专业号并通过 Meta App Review"),
			RequiredOfficialScopes:    []string{"instagram_basic", "instagram_content_publish", "instagram_manage_insights", "pages_show_list"},
			SupportsBrowserAssist:     true,
			BrowserAssistNote:         "支持 Instagram 网页版创建帖子弹窗：注入 ≤1GB 视频、切换「原版」比例、上传 16:9/竖版封面并填写配文与话题，停在弹窗由您点击「分享」并保持标签页直至分块上传结束。",
			RequiresManualConfirm:     true,
			ManualConfirmReason:       "Instagram 网页端点击「分享」后才开始分块上传视频，必须由用户确认并保持页面开启直至上传完成。",
			SupportsCustomCover:       true,
			CoverRatios:               []string{"9:16", "16:9"},
			SupportsScheduledPublish:  false,
			ScheduleModeNote:          "Instagram 网页端定时仅限部分专业号开放，当前统一按到点准备提醒执行，不伪装自动后台定时。",
			ScheduleMinLeadMinutes:    60,
			ScheduleMaxDays:           29,
			SupportsAutoLinkBackfill:  true,
			SupportsMetricsSync:       false,
			SupportsProductLink:       false,
			ProductLinkPermissionNote: "Instagram Shopping 商品标签需通过 Meta Commerce Manager 商品目录审核。",
			CreatorUploadURL:          "https://www.instagram.com/",
			CreatorManageURL:          "https://www.instagram.com/",
			LoginURL:                  "https://www.instagram.com/accounts/login/",
			SupportedFields:           []string{"description", "hashtags", "cover", "contentDisclosure"},
			Limits: MarketingPlatformLimits{
				TitleMinRunes:       0,
				TitleMaxRunes:       0,
				TitleLabel:          "",
				DescriptionMinRunes: 1,
				DescriptionMaxRunes: 2200,
				DescriptionLabel:    "Caption",
				MaxHashtags:         30,
				AllowExternalLinks:  false,
				MaxVideoSizeMB:      1024,
				MaxDurationSeconds:  1200,
				AcceptedMimeTypes:   acceptedVideoMimes,
				DisclosureOptions:   []string{"None", "AI Info label"},
			},
			DefaultStylePrompt: "简洁有美感的视觉生活方式分享配文（≤2200字符），正文不放不可点击的裸 URL（可提示 Link in bio），话题标签置底且不超过15个。",
		},
		{
			ID:                        "x",
			Name:                      "X",
			Region:                    "global",
			PriorityTier:              3,
			AccessBadge:               "浏览器辅助发布 · 需人工确认",
			PrimaryExecutionMode:      "browser_assisted",
			SupportsOfficialAPI:       true,
			OfficialAPIConfigured:     oauthConfigured("MEIYE_X_OAUTH2"),
			OfficialAPIStatusNote:     conditionalOAuthNote("MEIYE_X_OAUTH2", "X API v2 视频上传与发帖需开通 X Developer Basic/Pro 付费订阅及 OAuth 2.0 授权"),
			RequiredOfficialScopes:    []string{"tweet.read", "tweet.write", "users.read", "offline.access"},
			SupportsBrowserAssist:     true,
			BrowserAssistNote:         "支持打开 x.com/compose/post 自动填入推文与云端视频文件（普通账号推文权重 ≤280、视频 ≤140 秒；超长内容需账号具备 X Premium），停在发帖框由您点击 Post / Schedule。",
			RequiresManualConfirm:     true,
			ManualConfirmReason:       "需由用户核对推文权重、Premium 时长限制并点击 Post / Schedule，防止误发。",
			SupportsCustomCover:       false,
			CoverRatios:               []string{},
			SupportsScheduledPublish:  true,
			ScheduleModeNote:          "X 网页发帖框原生支持定时排期（Schedule），浏览器助手预填日期时间后由您点击确认提交。",
			ScheduleMinLeadMinutes:    30,
			ScheduleMaxDays:           30,
			SupportsAutoLinkBackfill:  true,
			SupportsMetricsSync:       false,
			SupportsProductLink:       false,
			ProductLinkPermissionNote: "X 无内置电商小黄车，支持在推文中附带合规商品落地页链接。",
			CreatorUploadURL:          "https://x.com/compose/post",
			CreatorManageURL:          "https://x.com/home",
			LoginURL:                  "https://x.com/i/flow/login",
			SupportedFields:           []string{"description", "hashtags", "scheduledAt"},
			Limits: MarketingPlatformLimits{
				TitleMinRunes:       0,
				TitleMaxRunes:       0,
				TitleLabel:          "",
				DescriptionMinRunes: 1,
				DescriptionMaxRunes: 4000,
				DescriptionLabel:    "Post Text",
				MaxHashtags:         4,
				AllowExternalLinks:  true,
				UseXWeightedCount:   true,
				XStandardWeightMax:  280,
				MaxVideoSizeMB:      512,
				MaxDurationSeconds:  140,
				AcceptedMimeTypes:   acceptedVideoMimes,
			},
			DefaultStylePrompt: "高信息密度、精炼直接的推文介绍，标准账号控制在 280 权重字符以内（CJK汉字计2、URL计23），仅保留1-2个核心标签。",
		},
	}
}

func conditionalOAuthNote(prefix, requirement string) string {
	if oauthConfigured(prefix) {
		return "官方 OAuth 应用凭据已就绪，支持用户发起真实官方授权。"
	}
	return "当前环境尚未配置官方开放平台应用密钥（" + prefix + "_CLIENT_ID），" + requirement + "；现阶段请使用浏览器辅助发布或导出素材包。"
}

func conditionalBadge(prefix, readyLabel, fallbackLabel string) string {
	if oauthConfigured(prefix) {
		return readyLabel
	}
	return fallbackLabel
}

func conditionalMode(prefix, readyMode, fallbackMode string) string {
	if oauthConfigured(prefix) {
		return readyMode
	}
	return fallbackMode
}

func (s *Service) MarketingPlatformByID(platformID string) (MarketingPlatformCapabilities, bool) {
	id := normalizeMarketingPlatformID(platformID)
	for _, p := range s.MarketingPlatformCatalog() {
		if p.ID == id {
			return p, true
		}
	}
	return MarketingPlatformCapabilities{}, false
}

func normalizeMarketingPlatformID(raw string) string {
	v := strings.ToLower(strings.TrimSpace(raw))
	switch v {
	case "xhs":
		return "xiaohongshu"
	case "channels", "wechat-channels":
		return "wechat_channels"
	case "twitter":
		return "x"
	default:
		return v
	}
}

var (
	reExternalLink   = regexp.MustCompile(`(?i)https?://\S+|www\.[a-z0-9.-]+\.[a-z]{2,}`)
	reWechatLead     = regexp.MustCompile(`(?i)(?:微信|vx|v信|wx)\s*[:：号]?\s*[A-Za-z][-_A-Za-z0-9]{5,}|加微|私信领链接|主页搜|评论区领链接`)
	reExtendedCJKPic = regexp.MustCompile(`[\x{1100}-\x{11FF}\x{2E80}-\x{A4CF}\x{AC00}-\x{D7A3}\x{F900}-\x{FAFF}\x{FE10}-\x{FE6F}\x{FF00}-\x{FFEF}\x{1F300}-\x{1FAFF}]`)
)

// MarketingXWeightedLength 计算 X (Twitter) 真实字符权重：URL 统一计 23，中日韩与 Emoji 计 2，ASCII 计 1。
func MarketingXWeightedLength(text string) int {
	weight := 0
	rest := reExternalLink.ReplaceAllStringFunc(text, func(_ string) string {
		weight += 23
		return ""
	})
	for _, r := range rest {
		if reExtendedCJKPic.MatchString(string(r)) {
			weight += 2
		} else {
			weight++
		}
	}
	return weight
}

type MarketingValidationResult struct {
	Errors   []string `json:"errors"`
	Warnings []string `json:"warnings"`
}

// ValidateMarketingPlatformContent 按各平台真实规则校验标题、正文、话题、视频体积/时长与定时时间。
func ValidateMarketingPlatformContent(
	cap MarketingPlatformCapabilities,
	title, description string,
	hashtags []string,
	videoSizeBytes int64,
	durationSec int,
	scheduledAt *time.Time,
	now time.Time,
) MarketingValidationResult {
	res := MarketingValidationResult{Errors: []string{}, Warnings: []string{}}
	lim := cap.Limits
	titleRunes := utf8.RuneCountInString(strings.TrimSpace(title))
	descRunes := utf8.RuneCountInString(strings.TrimSpace(description))

	if lim.TitleMaxRunes > 0 {
		if lim.TitleMinRunes > 0 && titleRunes < lim.TitleMinRunes {
			res.Errors = append(res.Errors, fmt.Sprintf("%s：%s至少需要 %d 个字（当前 %d 字）", cap.Name, lim.TitleLabel, lim.TitleMinRunes, titleRunes))
		}
		if titleRunes > lim.TitleMaxRunes {
			res.Errors = append(res.Errors, fmt.Sprintf("%s：%s不能超过 %d 个字（当前 %d 字）", cap.Name, lim.TitleLabel, lim.TitleMaxRunes, titleRunes))
		}
	}
	if lim.DescriptionMinRunes > 0 && descRunes < lim.DescriptionMinRunes {
		res.Errors = append(res.Errors, fmt.Sprintf("%s：%s不能为空", cap.Name, lim.DescriptionLabel))
	}
	if lim.DescriptionMaxRunes > 0 && descRunes > lim.DescriptionMaxRunes {
		res.Errors = append(res.Errors, fmt.Sprintf("%s：%s不能超过 %d 个字（当前 %d 字）", cap.Name, lim.DescriptionLabel, lim.DescriptionMaxRunes, descRunes))
	}

	if lim.MaxHashtags > 0 && len(hashtags) > lim.MaxHashtags {
		res.Errors = append(res.Errors, fmt.Sprintf("%s：话题/标签最多 %d 个（当前 %d 个）", cap.Name, lim.MaxHashtags, len(hashtags)))
	}
	if lim.MaxSingleTagRunes > 0 {
		for _, tag := range hashtags {
			clean := strings.TrimPrefix(strings.TrimSpace(tag), "#")
			if utf8.RuneCountInString(clean) > lim.MaxSingleTagRunes {
				res.Errors = append(res.Errors, fmt.Sprintf("%s：标签「%s」超过 %d 字上限", cap.Name, clean, lim.MaxSingleTagRunes))
			}
		}
	}
	if lim.MaxTagsTotalChars > 0 {
		joined := strings.Join(hashtags, ",")
		if utf8.RuneCountInString(joined) > lim.MaxTagsTotalChars {
			res.Errors = append(res.Errors, fmt.Sprintf("%s：标签总长度超过 %d 字符上限", cap.Name, lim.MaxTagsTotalChars))
		}
	}

	combined := title + "\n" + description + "\n" + strings.Join(hashtags, " ")
	if !lim.AllowExternalLinks {
		if reExternalLink.MatchString(combined) {
			if cap.ID == "instagram" {
				res.Warnings = append(res.Warnings, "Instagram：配文中的网址无法直接点击，建议改为引导查看主页简介链接（Link in bio）")
			} else {
				res.Errors = append(res.Errors, fmt.Sprintf("%s：平台规则禁止在文案中附带站外网址链接，容易触发限流或拦截", cap.Name))
			}
		}
		if cap.Region == "domestic" && reWechatLead.MatchString(combined) {
			res.Errors = append(res.Errors, fmt.Sprintf("%s：检测到微信号或强导流话术，违反平台社区规范", cap.Name))
		}
	}
	if lim.ForbidAngleBrackets && strings.ContainsAny(combined, "<>") {
		res.Errors = append(res.Errors, fmt.Sprintf("%s：标题与简介中禁止包含尖括号 < 或 >", cap.Name))
	}
	if lim.UseXWeightedCount && lim.XStandardWeightMax > 0 {
		w := MarketingXWeightedLength(description)
		if w > lim.XStandardWeightMax {
			res.Warnings = append(res.Warnings, fmt.Sprintf("X：当前推文权重为 %d（标准账号上限 %d），需确认目标账号已开通 X Premium", w, lim.XStandardWeightMax))
		}
	}
	if lim.MaxVideoSizeMB > 0 && videoSizeBytes > int64(lim.MaxVideoSizeMB)*1024*1024 {
		res.Errors = append(res.Errors, fmt.Sprintf("%s：视频体积 %.1f MB 超过网页上传上限 %d MB", cap.Name, float64(videoSizeBytes)/(1024*1024), lim.MaxVideoSizeMB))
	}
	if lim.MaxDurationSeconds > 0 && durationSec > lim.MaxDurationSeconds {
		if cap.ID == "x" {
			res.Warnings = append(res.Warnings, fmt.Sprintf("X：视频时长 %d 秒超过标准账号 140 秒上限，需 X Premium 账号才可上传", durationSec))
		} else {
			res.Errors = append(res.Errors, fmt.Sprintf("%s：视频时长 %d 秒超过平台网页上传上限 %d 秒", cap.Name, durationSec, lim.MaxDurationSeconds))
		}
	}
	if scheduledAt != nil {
		if !cap.SupportsScheduledPublish {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s：不支持自动后台定时发布，系统将在计划时间为您提供准备就绪与发布提醒", cap.Name))
		} else {
			minLead := time.Duration(cap.ScheduleMinLeadMinutes) * time.Minute
			if scheduledAt.Before(now.Add(minLead)) {
				res.Errors = append(res.Errors, fmt.Sprintf("%s：定时发布时间需至少晚于当前时间 %d 分钟", cap.Name, cap.ScheduleMinLeadMinutes))
			}
			if cap.ScheduleMaxDays > 0 && scheduledAt.After(now.Add(time.Duration(cap.ScheduleMaxDays)*24*time.Hour)) {
				res.Errors = append(res.Errors, fmt.Sprintf("%s：定时发布时间最多支持未来 %d 天以内", cap.Name, cap.ScheduleMaxDays))
			}
		}
	}
	return res
}
