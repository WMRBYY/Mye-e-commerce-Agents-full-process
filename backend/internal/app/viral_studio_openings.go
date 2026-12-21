package app

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"yingce/backend/internal/model"
	"yingce/backend/internal/viraldirector"
)

// Workflow generation statuses persisted on ViralPlanAnalysis.GenerationStatus.
const (
	ViralGenerationStatusSettingsReady      = "SETTINGS_READY"
	ViralGenerationStatusGeneratingOpenings = "GENERATING_OPENINGS"
	ViralGenerationStatusOpeningsReady      = "OPENINGS_READY"
	ViralGenerationStatusOpeningSelected    = "OPENING_SELECTED"
	ViralGenerationStatusGeneratingScript   = "GENERATING_SCRIPT"
	ViralGenerationStatusReviewingScript    = "REVIEWING_SCRIPT"
	ViralGenerationStatusRepairingScript    = "REPAIRING_SCRIPT"
	ViralGenerationStatusScriptReady        = "SCRIPT_READY"
	ViralGenerationStatusScriptConfirmed    = "SCRIPT_CONFIRMED"
	ViralGenerationStatusFailed             = "FAILED"
)

// ViralStoryCreativeSettings 保存「写剧情」阶段独立的剧情创作设置（与世界观/美术风格相互独立）。
type ViralStoryCreativeSettings struct {
	AttractionDirection string `json:"attractionDirection,omitempty"` // auto | male_power | female_drama | flirty_twist | suspense_mystery | comedy_contrast | family_emotion | time_travel_brain | extreme_challenge | healing_tearjerker | workplace_comeback | urban_emotion
	OpeningIntensity    string `json:"openingIntensity,omitempty"`    // natural | strong | high_conflict
	ProductEntryMode    string `json:"productEntryMode,omitempty"`    // auto | early | mid | late
	MarketingIntensity  string `json:"marketingIntensity,omitempty"`  // weak | balanced | strong
	CustomRequirement   string `json:"customRequirement,omitempty"`   // 用户自定义创作要求
}

// ViralOpeningCandidate 对应「黄金三秒」单个开场候选方案结构。
type ViralOpeningCandidate struct {
	ID                   string   `json:"id"`
	Title                string   `json:"title"`
	Category             string   `json:"category"`
	HookType             string   `json:"hookType"`
	FirstFrame           string   `json:"firstFrame"`
	Action               string   `json:"action"`
	Dialogue             string   `json:"dialogue"`
	Speaker              string   `json:"speaker"`
	DurationSeconds      int      `json:"durationSeconds"`
	Suspense             string   `json:"suspense"`
	StoryDirection       string   `json:"storyDirection"`
	ProductEntry         string   `json:"productEntry"`
	ProductEntryTiming   string   `json:"productEntryTiming"` // early | middle | late
	Payoff               string   `json:"payoff"`
	Characters           []string `json:"characters"`
	RecommendationReason string   `json:"recommendationReason"`
	Score                int      `json:"score"`
	ScoreBreakdown       []int    `json:"scoreBreakdown,omitempty"` // [25,20,15,10,10,10,10]
	IsCustom             bool     `json:"isCustom,omitempty"`
	Edited               bool     `json:"edited,omitempty"`
}

// ViralOpeningHistoryBatch 保存同一创作任务内历史生成的黄金三秒批次，支持刷新后恢复与回选。
type ViralOpeningHistoryBatch struct {
	Version          int                        `json:"version"`
	CreatedAt        time.Time                  `json:"createdAt"`
	CreativeSettings ViralStoryCreativeSettings `json:"creativeSettings"`
	Candidates       []ViralOpeningCandidate    `json:"candidates"`
	RecommendedID    string                     `json:"recommendedId"`
}

type ViralOpeningGenerateInput struct {
	CreativeSettings *ViralStoryCreativeSettings `json:"creativeSettings,omitempty"`
	TargetSeconds    int                         `json:"targetSeconds,omitempty"`
	Refresh          bool                        `json:"refresh,omitempty"`
}

type ViralOpeningRewriteInput struct {
	CreativeSettings *ViralStoryCreativeSettings `json:"creativeSettings,omitempty"`
	TargetSeconds    int                         `json:"targetSeconds,omitempty"`
	Reason           string                      `json:"reason,omitempty"`
}

type ViralOpeningCustomInput struct {
	CreativeSettings *ViralStoryCreativeSettings `json:"creativeSettings,omitempty"`
	TargetSeconds    int                         `json:"targetSeconds,omitempty"`
	Prompt           string                      `json:"prompt"`
	Title            string                      `json:"title,omitempty"`
	Action           string                      `json:"action,omitempty"`
	Dialogue         string                      `json:"dialogue,omitempty"`
	Speaker          string                      `json:"speaker,omitempty"`
}

type ViralOpeningEditInput struct {
	Title          string   `json:"title"`
	FirstFrame     string   `json:"firstFrame,omitempty"`
	Action         string   `json:"action"`
	Dialogue       string   `json:"dialogue"`
	Speaker        string   `json:"speaker,omitempty"`
	Characters     []string `json:"characters,omitempty"`
	Suspense       string   `json:"suspense,omitempty"`
	StoryDirection string   `json:"storyDirection"`
	ProductEntry   string   `json:"productEntry,omitempty"`
	Payoff         string   `json:"payoff,omitempty"`
}

type ViralOpeningSelectInput struct {
	OpeningID string `json:"openingId"`
	Version   int    `json:"version,omitempty"`
}

type ViralOpeningHistoryView struct {
	OpeningVersion       int                        `json:"openingVersion"`
	CreativeSettings     ViralStoryCreativeSettings `json:"creativeSettings"`
	Candidates           []ViralOpeningCandidate    `json:"candidates"`
	RecommendedOpeningID string                     `json:"recommendedOpeningId"`
	SelectedOpeningID    string                     `json:"selectedOpeningId"`
	History              []ViralOpeningHistoryBatch `json:"history"`
}

var validAttractionDirections = map[string]string{
	"auto":               "智能推荐",
	"male_power":         "男频爽剧",
	"female_drama":       "女频爽剧",
	"flirty_twist":       "暧昧反转",
	"suspense_mystery":   "悬疑揭秘",
	"comedy_contrast":    "搞笑反差",
	"family_emotion":     "家庭情感",
	"time_travel_brain":  "穿越脑洞",
	"extreme_challenge":  "极限挑战",
	"healing_tearjerker": "治愈催泪",
	"workplace_comeback": "职场逆袭",
	"urban_emotion":      "都市情感",
	"science_wonder":     "外星奇观科普",
}

func normalizeViralCreativeSettings(in *ViralStoryCreativeSettings, fallbackPace string) ViralStoryCreativeSettings {
	out := ViralStoryCreativeSettings{
		AttractionDirection: "auto",
		OpeningIntensity:    "strong",
		ProductEntryMode:    "auto",
		MarketingIntensity:  "weak",
	}
	if pace := normalizeViralProductEntryPace(fallbackPace); pace != "" && pace != "invalid" {
		out.ProductEntryMode = pace
	}
	if in == nil {
		return out
	}
	dir := strings.ToLower(strings.TrimSpace(in.AttractionDirection))
	if _, ok := validAttractionDirections[dir]; ok {
		out.AttractionDirection = dir
	} else {
		for code, label := range validAttractionDirections {
			if strings.TrimSpace(in.AttractionDirection) == label {
				out.AttractionDirection = code
				break
			}
		}
	}
	switch strings.ToLower(strings.TrimSpace(in.OpeningIntensity)) {
	case "natural", "自然开场":
		out.OpeningIntensity = "natural"
	case "high_conflict", "高冲突反转":
		out.OpeningIntensity = "high_conflict"
	default:
		out.OpeningIntensity = "strong"
	}
	switch strings.ToLower(strings.TrimSpace(in.ProductEntryMode)) {
	case "early", "前期露出":
		out.ProductEntryMode = "early"
	case "mid", "middle", "中段植入":
		out.ProductEntryMode = "mid"
	case "late", "后期揭晓":
		out.ProductEntryMode = "late"
	default:
		if out.ProductEntryMode == "" {
			out.ProductEntryMode = "auto"
		}
		if strings.ToLower(strings.TrimSpace(in.ProductEntryMode)) == "auto" || strings.TrimSpace(in.ProductEntryMode) == "智能安排" {
			out.ProductEntryMode = "auto"
		}
	}
	switch strings.ToLower(strings.TrimSpace(in.MarketingIntensity)) {
	case "balanced", "剧情与营销平衡":
		out.MarketingIntensity = "balanced"
	case "strong", "强营销·重转化", "强营销":
		out.MarketingIntensity = "strong"
	default:
		out.MarketingIntensity = "weak"
	}
	out.CustomRequirement = viralStudioStoryText(in.CustomRequirement, 600)
	return out
}

func validateViralCreativeSettings(in *ViralStoryCreativeSettings) error {
	if in == nil {
		return nil
	}
	if dir := strings.ToLower(strings.TrimSpace(in.AttractionDirection)); dir != "" {
		matched := false
		if _, ok := validAttractionDirections[dir]; ok {
			matched = true
		} else {
			for _, label := range validAttractionDirections {
				if strings.TrimSpace(in.AttractionDirection) == label {
					matched = true
					break
				}
			}
		}
		if !matched {
			return BadAuthRequest("剧情吸引力方向无效")
		}
	}
	if utf8.RuneCountInString(strings.TrimSpace(in.CustomRequirement)) > 600 {
		return BadAuthRequest("自定义创作要求最多 600 字")
	}
	return nil
}

func viralAttractionLabel(code string) string {
	if label, ok := validAttractionDirections[code]; ok {
		return label
	}
	return "智能推荐"
}

func viralOpeningIntensityInstruction(code string) string {
	switch code {
	case "natural":
		return "【开场吸引力：自然开场】用真实、有趣、充满生活烟火气的反常小细节和人物动作在第一秒勾起好奇心，语气自然鲜活，不刻意吼叫。"
	case "high_conflict":
		return "【开场吸引力：高冲突反转】第一帧直接切入高利益赌约、明确倒计时压力、当面羞辱质疑、身份即将穿帮或结局危机的爆发瞬间，张力拉满。"
	default:
		return "【开场吸引力：强力吸睛】第一帧直接切入正在发生的冲突、情感/生活误会、秘密撞破或强烈身份反差，3秒内抛出明确悬念问题。"
	}
}

func viralProductEntryModeInstruction(mode string, seconds int) string {
	switch mode {
	case "early":
		return fmt.Sprintf("【商品介入方式：前期露出】商品可在较早阶段（0–%d秒）作为关键事件道具入画，但严禁开场口播念说明书或直接推销，必须以戏剧事件带出。", min(5, max(3, seconds/5)))
	case "mid":
		return fmt.Sprintf("【商品介入方式：中段植入】0–3秒及前段严禁提前暴露商品或品牌，先建立人物冲突与阻碍；在剧情中段（约%d–%d秒）让商品作为破局核心工具自然登场。", max(4, seconds/4), max(8, seconds*3/5))
	case "late":
		return fmt.Sprintf("【商品介入方式：后期揭晓】前中段完全隐藏商品，靠强悬念或误会推进观看；在后半程高潮前（约%d秒后）将商品作为核心谜底或反转答案揭晓，同时留足真实操作展示时间。", max(6, seconds/2))
	default:
		return "【商品介入方式：智能安排】根据商品属性、剧情冲突与总时长自动安排最自然的登场节点；前3秒优先抓人停滑，可完全不出现商品。"
	}
}

func viralMarketingIntensityInstruction(mode string) string {
	switch mode {
	case "strong":
		return "【营销浓度：强营销·重转化】保持完整短剧冲突与反转的同时，清晰展示1–2个经核实的核心卖点结果，结尾自然衔接记忆点与行动召唤，禁止编造未证实参数。"
	case "balanced":
		return "【营销浓度：剧情与营销平衡】前段靠短剧冲突留人，中后段把商品真实操作与人物局势逆转紧密结合，人物台词点出真实使用感受但不像传统电视推销员。"
	default:
		return "【营销浓度：弱营销·重剧情】短剧观看价值第一！大幅减少口播说教和直接推销，严禁角色像导购一样背卖点，完全通过人物使用商品的实际动作与逆转结果传递商品价值。结尾必须用纯剧情人物金句收束，严禁在结局硬塞“XX品牌专治各种不服”“赶紧下单”等广告口号或品牌标语！"
	}
}

// isChildOrBabyProduct 检测儿童/母婴/未成年向商品或人群，严格禁止暧昧反转方向。
func isChildOrBabyProduct(insight ViralInsight, supplement string) bool {
	joined := strings.ToLower(strings.Join(append([]string{
		insight.Name, insight.Category, insight.Identity, insight.Problem, supplement,
	}, append(insight.Audience, insight.Scenarios...)...), " "))
	for _, kw := range []string{"儿童", "宝宝", "婴儿", "幼儿", "少儿", "小学生", "母婴", "益智玩具", "童装", "奶瓶", "纸尿裤", "辅食"} {
		if strings.Contains(joined, kw) {
			return true
		}
	}
	return false
}

// studioLockedBlueprint captures every template, format, style, Hook, creative,
// and skill the user explicitly selected so openings, full story, review, and
// local repairs stay 100% locked inside that exact genre/world with zero drift.
type studioLockedBlueprint struct {
	HasLocks   bool
	Labels     []string
	Summary    string
	SystemRule string
	ReviewRule string
}

func (s *Service) buildStudioLockedBlueprint(p VideoReplicationParameters) studioLockedBlueprint {
	if p.Viral == nil {
		return studioLockedBlueprint{}
	}
	opts := p.Viral
	var labels []string
	var details []string

	if opts.Format != "" {
		if info, ok := viraldirector.Formats[opts.Format]; ok {
			labels = append(labels, "场景模板："+info.Label)
			detail := fmt.Sprintf("场景模板【%s（%s）】：核心目标=%s；验收标准=%s", info.Label, info.Scene, info.Goal, info.Evidence)
			if steps := viraldirector.Structure(opts.Format); len(steps) > 0 {
				detail += "；推荐叙事推进=" + strings.Join(steps, " → ")
			}
			details = append(details, detail)
		}
	}
	if opts.Format == viraldirector.DramaCommerceFormat && opts.DramaStyle != "" && opts.DramaStyle != "custom" {
		dramaStyleObj, dramaOK := viraldirector.FindDramaStyle(opts.DramaStyle)
		_, dramaLabel := viralDramaStyleLabel(opts.DramaStyle)
		if dramaLabel != "" {
			labels = append(labels, "短剧风格："+dramaLabel)
			dramaDetail := "短剧风格【" + dramaLabel + "】：必须贯穿人物造型、时代语境、对白口吻与故事冲突。"
			if dramaOK {
				if know := strings.TrimSpace(viraldirector.DramaStyleKnowledge(dramaStyleObj)); know != "" {
					dramaDetail += "\n" + videoReplicationClipRunes(stripStoryCameraJargon(know), 1200)
				}
			}
			details = append(details, dramaDetail)
		}
	}

	if opts.StudioChoices != (viralStudioChoices{}) {
		if setting, err := s.StudioCatalog(); err == nil && setting != nil {
			c := opts.StudioChoices
			type pickItem struct {
				kind    string
				id      string
				entries []StudioEntry
			}
			for _, pick := range []pickItem{
				{"创作模板", c.Template, setting.Creatives},
				{"创意玩法", c.Creative, setting.Creatives},
				{"Hook", c.Hook, setting.Hooks},
				{"画面风格", c.Style, setting.Styles},
				{"技能", c.Skill, setting.Skills},
			} {
				if pick.id == "" || (pick.kind == "创意玩法" && c.Creative == c.Template) {
					continue
				}
				e := studioPick(pick.entries, pick.id)
				if e.ID == "" {
					continue
				}
				labels = append(labels, pick.kind+"："+e.Label)
				parts := []string{}
				if pick.kind == "技能" && e.Mode != "video" {
					if render := studioSkillRender[e.ID]; render != "" {
						parts = append(parts, render+"（仅转化为可见画面动作，严禁把表格/报告/清单拍进画面）")
					} else if n := strings.TrimSpace(stripStoryCameraJargon(e.Note)); n != "" {
						parts = append(parts, videoReplicationClipRunes(n, 160)+"（仅转化为可见画面动作，严禁把表格/报告/清单拍进画面）")
					}
				} else {
					if n := strings.TrimSpace(stripStoryCameraJargon(e.Note)); n != "" {
						parts = append(parts, videoReplicationClipRunes(n, 160))
					}
					if g := strings.TrimSpace(stripStoryCameraJargon(e.Guidance)); g != "" {
						parts = append(parts, videoReplicationClipRunes(g, 1200))
					}
					if pick.kind == "技能" && strings.TrimSpace(e.Seed) != "" {
						parts = append(parts, videoReplicationClipRunes(stripStoryCameraJargon(e.Seed), 600))
					}
				}
				details = append(details, fmt.Sprintf("%s【%s】：%s", pick.kind, e.Label, strings.Join(parts, "；")))
			}
			if c.Template != "" && c.Creative != "" && c.Creative != c.Template {
				details = append(details, "【主模板优先级】以主模板为核心世界观、时代与核心结构，叠加创意仅作中段表现手法或情绪加分，严禁覆盖或推翻主模板！")
			}
			if c.Hook != "" && opts.CreativeSettings != nil && (opts.CreativeSettings.ProductEntryMode == "mid" || opts.CreativeSettings.ProductEntryMode == "late") && isEarlyProductHook(c.Hook) {
				details = append(details, "【Hook与中后段露品调和】用户同时选择了首帧强露品型Hook与中后段露品节奏：0-3秒请采用剪影/遮挡轮廓、痛点现场或物理原声悬念方式落实该Hook节奏，待计划登场段再完整揭晓@图片1商品正身！")
			}
			if isScienceCommerceChoice(c) && c.Skill != scienceCommerceID {
				if sci := studioPick(setting.Skills, scienceCommerceID); sci.ID != "" && strings.TrimSpace(sci.Guidance) != "" {
					details = append(details, "科普带货导演规范：\n"+videoReplicationClipRunes(stripStoryCameraJargon(sci.Guidance), 1400))
				}
			}
			var prodName, prodCat string
			if opts.Insight != nil {
				prodName, prodCat = opts.Insight.Name, opts.Insight.Category
			}
			if isScienceCommerceChoice(c) {
				if focus := strings.TrimSpace(scienceCommerceFocus(c, prodName, prodCat)); focus != "" {
					details = append(details, focus)
				}
			} else if focus := strings.TrimSpace(studioProductFocus(c, prodName, prodCat)); focus != "" {
				details = append(details, focus)
			}
		}
	}

	for _, manual := range []struct {
		kind string
		val  string
	}{
		{"内容类型", opts.ContentType},
		{"拍摄方式", opts.FilmingMethod},
		{"视频风格", opts.VideoStyle},
	} {
		v := strings.TrimSpace(manual.val)
		if v != "" && v != "智能匹配" && v != "不限定" {
			labels = append(labels, manual.kind+"："+v)
			details = append(details, manual.kind+"【"+v+"】")
		}
	}

	if len(labels) == 0 {
		return studioLockedBlueprint{}
	}
	summary := strings.Join(details, "\n")
	systemRule := fmt.Sprintf(`【最高优先级锁定约束 · 严禁风格跑偏】
用户已明确锁定以下创作基因：
%s
详细要求：
%s

执行铁律（违反任意一条视为废稿）：
1. 100%% 锁定已选模板、时代世界观、风格、Hook、创意与技能：所有 3 个黄金三秒候选方案及后续完整剧情，必须全部严格落在此锁定框架内！
2. 严禁风格/题材跑偏：例如用户选择了古装/武侠/反差剧情卖货，3 个方案和完整剧情必须全部是古装/武侠/反差剧情卖货，绝对禁止任何一个候选跑偏成现代都市、职场日常或其他无关风格！若用户选择了「全场景种草」「痛点解决」「口播带货」等场景模板，必须严格兑现该模板的核心结构与目标。
3. 同风格内做差异化：3 个黄金三秒候选通过「同一锁定风格/模板内部的不同戏剧切入点、人物关系、阻碍或反转包袱」拉开差异，而不是换风格或换题材！
4. Hook / 创意 / 技能逐项落地：若用户选择了 Hook，前 3 秒必须直接落实该 Hook 手法；若选择了创意玩法，核心冲突必须围绕该创意规则展开；若选择了技能，中后段动作须体现对应步骤。
5. 吸引力方向仅作情绪叠加：用户在写剧情面板选择的「剧情吸引力方向」是在已锁定风格/模板内部叠加的情绪张力，绝不能推翻或替换已锁定的时代与模板风格！`, strings.Join(labels, " ｜ "), summary)

	reviewRule := fmt.Sprintf(`
【用户已锁定模板/风格一致性核验（硬约束）】
本次用户明确锁定：%s
%s
请严格检查待审剧情的时代背景、人物关系、场景形态、开场 Hook 与核心结构是否与以上锁定项完全吻合：
- 若跑偏成其他时代/风格（例如锁定古装/武侠/反差剧情却写成现代都市日常，或锁定「全场景种草」「痛点解决」却偏离模板核心目标），必须输出 severity: "error", type: "story_completeness"，明确指出跑偏位置并给出拉回锁定风格的局部修改方案！`, strings.Join(labels, " ｜ "), summary)

	return studioLockedBlueprint{
		HasLocks:   true,
		Labels:     labels,
		Summary:    summary,
		SystemRule: systemRule,
		ReviewRule: reviewRule,
	}
}

// studioAttractionCreativeGuide 构建第八部分与第二十三部分的剧情吸引力创意库提示词（引导机制，禁止死套固定台词）。
func studioAttractionCreativeGuide(settings ViralStoryCreativeSettings, insight ViralInsight, childProduct bool, hasLockedBlueprint bool) string {
	dir := settings.AttractionDirection
	if childProduct && dir == "flirty_twist" {
		dir = "family_emotion"
	}
	base := `
【剧情吸引力创意机制库（仅引导冲突机制与情绪路线，严禁机械照搬示例原句）】
- 男频爽剧：废柴逆袭、扮猪吃虎、隐藏身份、被看不起后当场证明实力、高价值赌约挑战、商业/手艺碾压、穿越开挂。情绪路线：质疑 → 压迫 → 期待 → 反转 → 爽感。
- 女频爽剧：豪门恩怨、先婚后爱、离婚/分手逆袭、婆媳矛盾、闺蜜反目、家庭秘密、情感误会解除、隐藏实力/富婆身份、独立女性成长。情绪路线：好奇 → 委屈 → 情绪积累 → 真相揭晓 → 解气。
- 悬疑揭秘：突然撞破秘密、神秘物品/包裹、异常行为、物品离奇消失、深夜异动、令人意外的调查真相。
- 搞笑反差：古人一本正经使用现代科技、身份与行为剧烈反差、离谱误解、预期落差、荒诞但逻辑自洽的破局方式。
- 家庭情感：夫妻拌嘴误会、父母默默付出、代际生活习惯碰撞、家庭消费矛盾翻转为暖心守护。
- 穿越脑洞：现代商品进入古代/修仙/武侠世界被误认成奇门神器，用真实物理功能化解古人危机。
- 极限挑战：明确时间倒计时、不可能完成的任务、全员不看好下的赌约破局。
- 治愈催泪：萌宠争宠或默默陪伴、成长回忆、离别重逢、生活遗憾的温柔弥补。
- 职场逆袭：新人被当众刁难、限时紧急救急、会议室/现场危机中普通员工用实操解决难题。
- 都市情感：成年男女日常拉扯、约会细节救场、双向暗恋或嘴硬心软的生活切片。
- 外星奇观科普：中文命名（禁Zog/Alex），写实非人外星观察员（光滑无发银灰/淡蓝皮肤+深邃大眼+极简冷调长袍，禁长发人类模特）配低沉磁性清冷冷幽默声线，在0-3秒用物理急停叫停、灵魂痛点拷问、观测日志降维吐槽或缩微/巨物奇观入场（禁“别瞎按了，看这儿！”平淡开场），中段用悬浮青色全息HUD/缩微微观/巨型道具拆穿误区，地球人嘴替反问，全息层与实物严格分层不改包装本色，结尾冷幽默回扣并回到真实自然光手持定格。`

	if !childProduct {
		base += `
- 暧昧反转（仅限明确成年角色）：高颜值成年男女有张力的眼神与近距离生活互动、欲言又止、带生活双关含义的台词、极易令观众产生误会的情境（例如类似“趁他人回来前赶紧弄走”“昨晚答应我的今天可不能反悔”“今天家里没人，快帮我试试这地方放不放得下”这类生活化双关悬念，禁止照抄原句，必须针对当前商品原创全新情境），后段必须通过真实生活任务与商品实际使用给出完全合理解释并转为反差喜剧！严禁未成年人参与、严禁裸露色情与低俗性暗示、严禁聚焦敏感部位、严禁骚扰或违背意愿情节。`
	} else {
		base += `
- 合规硬约束：当前商品涉及儿童/亲子场景，严禁生成任何暧昧、擦边、成人情感误会或性化营销内容，必须采用亲子互动、家庭喜剧、童趣冒险或温馨成长方向。`
	}

	switch dir {
	case "auto":
		if hasLockedBlueprint {
			return base + "\n【当前方向：智能推荐（锁定模板/风格内差异化）】当前用户已锁定具体模板/风格/Hook/创意，请严格在已锁定风格与世界观内部，针对商品真实属性（" + firstNonEmpty(insight.Category, insight.Name, "当前商品") + "）设计 3 种不同的冲突切入点、阻碍或反转包袱，**严禁为了追求方向差异而跳出用户已选定的时代、题材或风格**！"
		}
		return base + "\n【当前方向：智能推荐】请结合商品真实属性（" + firstNonEmpty(insight.Category, insight.Name, "当前商品") + "）、使用场景、目标人群及用户所选世界观风格，让 3 个候选开场分别采用 **3 种明显不同的吸引力类型**（例如分别覆盖爽剧赌约/逆袭、生活/情感误会反差、悬疑或脑洞喜剧等；成年场景下可包含1个高吸引力轻暧昧误会反转方案），严禁三个方案套用同一种套路！"
	default:
		label := viralAttractionLabel(dir)
		if hasLockedBlueprint {
			return base + fmt.Sprintf("\n【当前用户明确指定吸引力方向：%s（叠加在已锁定风格内部）】3 个候选开场必须在已锁定的模板、时代世界观与风格框架内，全部融入「%s」情绪张力，采用 3 种截然不同的核心冲突机制与人物切入点，严禁破坏或替换已锁定的时代与模板风格！", label, label)
		}
		return base + fmt.Sprintf("\n【当前用户明确指定吸引力方向：%s】3 个候选开场 **必须全部符合「%s」方向**，且与用户所选剧情风格世界观自然融合，但 3 个方案必须采用 **3 种截然不同的核心冲突机制与人物切入点**（严禁只换人名或改写同义词对白）！", label, label)
	}
}

const golden3sOpeningAgentSystemPrompt = `你是一名擅长抖音短视频、短剧带货、商业创意广告以及用户注意力设计的资深短剧编剧。
你的任务是根据商品真实信息、目标用户、剧情风格（世界观/时代/美学）和剧情吸引力方向，设计能够让抖音观众在 0–3 秒立刻停滑、产生强烈继续观看欲望的黄金三秒开场方案。
注意：你当前【只负责创作黄金三秒开场以及简短的后续故事走向】，绝不生成完整分镜或完整长剧本！

【创作最高优先级】
第一：黄金三秒吸引力 ＞ 第二：继续观看的欲望 ＞ 第三：人物关系与利益/情绪冲突 ＞ 第四：反转与情绪价值 ＞ 第五：商品与故事的自然融合。
前 3 秒可以完全不出现商品、不提品牌名与功能卖点（除非用户明确要求前期露出），前期必须具备独立短剧观看价值！

【黄金三秒核心铁律】
1. 第一帧必须直接处于正在发生的强视觉事件中间（in medias res）：激烈争执、撞破秘密、身份即将曝光、违反常识的画面、当众羞辱或质疑、明确时间倒计时、成年人看似暧昧实则另有隐情的拉扯、高价值赌约挑战、危机已发生。
2. 第一秒抓眼球（异常动作或强张力对白）；第二秒让观众看懂关键冲突；第三秒留下一个具体且挠心的问题（如：他为什么这样做？她到底藏了什么？没了马他怎么运走？两人到底在干嘛？）。
3. 第一句人物对白必须：口语化、有潜台词、带情绪张力，且在自然语速下 **3 秒内能说完（中文严格控制在 4–16 字以内）**！严禁书面腔、严禁像销售员念广告词。
4. 【严禁低质量开场】绝对禁止使用：阳光洒进房间/透过窗户、清晨的小镇/宁静的早晨、镜头缓缓推进、胶片颗粒感/硬光阴影等摄影机术语堆砌、主角正常起床/走路/走进房间/正常工作、主角拿起商品开始介绍、“今天给大家推荐一款…”、“你是否还在为…烦恼”、普通商品静物特写、无戏剧冲突的日常动作、与后续故事无关的虚假诈骗钩子。
5. 【悬念必须可兑现】每个开场必须同步想清楚：观众好奇什么（suspense）→ 故事如何推进（storyDirection）→ 商品以什么真实功能合理介入破局（productEntry）→ 结尾如何巧妙回收开场悬念（payoff）。拿掉商品仍能用同样方式解决的问题不算有效植入；严禁编造素材未证实的商品尺寸、载重、功率、续航、价格、销量或疗效参数！

【内部多案评分择优机制】
请在内部先构思至少 5 个不同切入点的开场创意，按以下 100 分制标准内部评估：
- 黄金三秒吸引力：25分
- 继续观看欲望：20分
- 剧情冲突强度：15分
- 情绪价值：10分
- 悬念回收合理性：10分
- 商品植入自然度：10分
- AI视频生成可执行性（角色少而精、动作单镜头可拍、无百人群演或复杂特效）：10分
从中选出 **综合质量最高且创意机制彼此截然不同的 3 个方案** 输出，并将最高分且完全合规可拍的方案 ID 设为 recommendedId。
严禁在 recommendationReason 或任何字段中伪造“预计完播率95%”“爆款概率98%”“预计播放量100万”等虚假平台数据！只写具体的戏剧冲突与商品契合推荐理由。
只输出严格合法的 JSON，不含 Markdown 代码块或额外解释。`

var fakePlatformMetricPattern = regexp.MustCompile(`(?:预计|预测|预估)?(?:完播率|爆款率|爆款概率|点击率|转化率|播放量|点赞量|官方推荐指数)\s*[0-9]+(?:\.[0-9]+)?\s*(?:%|％|万|w|W)?`)

func cleanFakePlatformMetrics(s string) string {
	cleaned := strings.TrimSpace(fakePlatformMetricPattern.ReplaceAllString(s, ""))
	cleaned = strings.Trim(cleaned, "，,。；;、 ")
	return cleaned
}

func normalizeProductEntryTimingTag(v string, fallbackMode string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "early", "前期", "前期露出":
		return "early"
	case "late", "后期", "后期揭晓":
		return "late"
	case "middle", "mid", "中段", "中段植入":
		return "middle"
	}
	switch fallbackMode {
	case "early":
		return "early"
	case "late":
		return "late"
	default:
		return "middle"
	}
}

func openingSimilarityKey(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

func normalizeSingleOpeningCandidate(c ViralOpeningCandidate, idx int, version int, settings ViralStoryCreativeSettings, targetSeconds int) (ViralOpeningCandidate, error) {
	if strings.TrimSpace(c.ID) == "" {
		c.ID = fmt.Sprintf("opening_v%d_%02d", max(1, version), idx+1)
	} else {
		c.ID = videoReplicationClipRunes(strings.TrimSpace(c.ID), 48)
	}
	c.Title = strings.Trim(viralStudioStoryText(c.Title, 40), "《》\"'“” ")
	c.Category = viralStudioStoryText(c.Category, 24)
	if c.Category == "" {
		c.Category = viralAttractionLabel(settings.AttractionDirection)
	}
	c.HookType = viralStudioStoryText(c.HookType, 32)
	if c.HookType == "" {
		c.HookType = "强冲突悬念"
	}
	c.FirstFrame = viralStudioStoryText(c.FirstFrame, 160)
	c.Action = viralStudioStoryText(c.Action, 220)
	if c.FirstFrame == "" && c.Action != "" {
		c.FirstFrame = videoReplicationClipRunes(c.Action, 100)
	}
	if c.Action == "" && c.FirstFrame != "" {
		c.Action = c.FirstFrame
	}
	c.Dialogue = strings.Trim(viralStudioStoryText(c.Dialogue, 60), "“”\"'「」『』 ")
	c.Speaker = viralStudioStoryText(c.Speaker, 32)
	maxHookDur := min(3, max(1, targetSeconds))
	if c.DurationSeconds <= 0 || c.DurationSeconds > maxHookDur {
		c.DurationSeconds = maxHookDur
	}
	c.Suspense = viralStudioStoryText(c.Suspense, 180)
	c.StoryDirection = viralStudioStoryText(c.StoryDirection, 240)
	c.ProductEntry = viralStudioStoryText(c.ProductEntry, 220)
	c.ProductEntryTiming = normalizeProductEntryTimingTag(c.ProductEntryTiming, settings.ProductEntryMode)
	c.Payoff = viralStudioStoryText(c.Payoff, 220)
	var chars []string
	seenChar := map[string]bool{}
	for _, ch := range c.Characters {
		name := viralStudioStoryText(ch, 32)
		if name != "" && !seenChar[name] {
			seenChar[name] = true
			chars = append(chars, name)
			if len(chars) == 5 {
				break
			}
		}
	}
	if c.Speaker != "" && !seenChar[c.Speaker] && len(chars) < 5 {
		chars = append([]string{c.Speaker}, chars...)
	}
	c.Characters = chars
	c.RecommendationReason = cleanFakePlatformMetrics(viralStudioStoryText(c.RecommendationReason, 160))
	if c.RecommendationReason == "" {
		c.RecommendationReason = "开场冲突直接抓人，后续反转与商品真实功能衔接自然"
	}
	weights := []int{25, 20, 15, 10, 10, 10, 10}
	if len(c.ScoreBreakdown) == len(weights) {
		sum := 0
		valid := true
		for i, val := range c.ScoreBreakdown {
			if val < 0 || val > weights[i] {
				valid = false
				break
			}
			sum += val
		}
		if valid {
			c.Score = sum
		} else {
			c.ScoreBreakdown = nil
		}
	} else {
		c.ScoreBreakdown = nil
	}
	if c.Score <= 0 || c.Score > 100 {
		c.Score = 85
	}
	if c.Title == "" || c.Action == "" || c.Suspense == "" || c.StoryDirection == "" || c.ProductEntry == "" {
		return c, fmt.Errorf("候选开场字段不完整")
	}
	return c, nil
}

func validateAndNormalizeOpeningCandidates(rawCandidates []ViralOpeningCandidate, recommendedID string, version int, settings ViralStoryCreativeSettings, targetSeconds int, speechEnabled bool) ([]ViralOpeningCandidate, string, error) {
	if len(rawCandidates) < 3 {
		return nil, "", fmt.Errorf("黄金三秒候选数量不足 3 个")
	}
	out := make([]ViralOpeningCandidate, 0, 3)
	seenIDs := map[string]bool{}
	seenTitles := map[string]bool{}
	seenDialogues := map[string]bool{}
	seenActions := map[string]bool{}
	for idx, item := range rawCandidates {
		norm, err := normalizeSingleOpeningCandidate(item, idx, version, settings, targetSeconds)
		if err != nil {
			continue
		}
		if speechEnabled && norm.Dialogue == "" {
			continue
		}
		if !speechEnabled {
			norm.Dialogue = ""
		}
		if seenIDs[norm.ID] {
			norm.ID = fmt.Sprintf("opening_v%d_%02d", max(1, version), len(out)+1)
		}
		tKey := openingSimilarityKey(norm.Title)
		dKey := openingSimilarityKey(norm.Dialogue)
		aKey := openingSimilarityKey(norm.Action)
		if (tKey != "" && seenTitles[tKey]) || (speechEnabled && dKey != "" && seenDialogues[dKey]) || (aKey != "" && seenActions[aKey]) {
			continue
		}
		seenIDs[norm.ID] = true
		if tKey != "" {
			seenTitles[tKey] = true
		}
		if dKey != "" {
			seenDialogues[dKey] = true
		}
		if aKey != "" {
			seenActions[aKey] = true
		}
		out = append(out, norm)
		if len(out) == 3 {
			break
		}
	}
	if len(out) != 3 {
		return nil, "", fmt.Errorf("有效且互不重复的黄金三秒候选不足 3 个")
	}
	rec := strings.TrimSpace(recommendedID)
	hasRec := false
	bestIdx := 0
	for i, c := range out {
		if c.Score > out[bestIdx].Score {
			bestIdx = i
		}
		if c.ID == rec {
			hasRec = true
		}
	}
	if !hasRec {
		rec = out[bestIdx].ID
	}
	return out, rec, nil
}

func (s *Service) loadReadyStudioStoryProject(userID, projectID string) (*model.VideoReplicationProject, VideoReplicationParameters, *VideoReplicationAnalysis, []model.VideoReplicationAsset, error) {
	if err := s.requireVideoReplication(); err != nil {
		return nil, VideoReplicationParameters{}, nil, nil, err
	}
	project, err := s.repo.VideoReplicationProject(userID, projectID)
	if err != nil {
		return nil, VideoReplicationParameters{}, nil, nil, videoReplicationNotFound(err)
	}
	if project.Status == model.VideoReplicationStatusAnalyzing || project.Stage == viralDirectSubmitting {
		return nil, VideoReplicationParameters{}, nil, nil, BadAuthRequest("当前任务正在生成中，请稍候")
	}
	p := videoReplicationParameters(project)
	if p.Viral == nil {
		return nil, VideoReplicationParameters{}, nil, nil, BadAuthRequest("请先在灵犀中枢完成商品识别")
	}
	var analysis VideoReplicationAnalysis
	if err := json.Unmarshal([]byte(project.AnalysisJSON), &analysis); err != nil || analysis.Viral == nil || (len(analysis.Viral.Materials) == 0 && strings.TrimSpace(analysis.Viral.Insight.Name) == "" && analysis.Viral.Reference == nil) {
		return nil, VideoReplicationParameters{}, nil, nil, BadAuthRequest("请先完成商品识别，再生成黄金三秒或剧情")
	}
	assets, err := s.repo.VideoReplicationAssets(userID, projectID)
	if err != nil {
		return nil, VideoReplicationParameters{}, nil, nil, err
	}
	return project, p, &analysis, assets, nil
}

func (s *Service) saveStudioProjectParamsAndAnalysis(project *model.VideoReplicationProject, p VideoReplicationParameters, analysis VideoReplicationAnalysis) (*VideoReplicationProjectView, error) {
	sanitizeClientViralPlanOptions(&p)
	paramRaw, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	analysis.AnalyzedAt = time.Now()
	analysisRaw, err := json.Marshal(analysis)
	if err != nil {
		return nil, err
	}
	updates := map[string]any{
		"parameters_json": string(paramRaw),
		"analysis_json":   string(analysisRaw),
		"status":          model.VideoReplicationStatusAnalyzed,
		"error":           "",
	}
	if err := s.repo.UpdateVideoReplicationProject(project.UserID, project.ID, updates); err != nil {
		return nil, err
	}
	return s.VideoReplicationProject(project.UserID, project.ID)
}

func (s *Service) buildOpeningGenerationSource(p VideoReplicationParameters, analysis *VideoReplicationAnalysis, settings ViralStoryCreativeSettings) (map[string]any, studioLockedBlueprint, bool, error) {
	options := p.Viral
	insight := analysis.Viral.Insight
	if options.Insight != nil {
		insight = viralCleanInsight(*options.Insight)
	}
	insight = studioWritingInsight(insight, analysis.Viral.Insight)
	childProduct := isChildOrBabyProduct(insight, options.Supplement+" "+settings.CustomRequirement)

	blueprint := s.buildStudioLockedBlueprint(p)
	// World/style context WITHOUT camera/film-grain prose so story hooks stay pure drama!
	styleSummary := blueprint.Summary
	if styleSummary == "" {
		styleSummary = s.viralStudioWorldContextOnly(p)
	}
	if cb := options.CreativeBrief; cb != nil {
		styleSummary = strings.TrimSpace(styleSummary + fmt.Sprintf(" 题材：%s；时代地域：%s；世界规则：%s", cb.Genre, cb.Era, cb.World))
	} else if cb := analysis.Viral.CreativeBrief; cb != nil {
		styleSummary = strings.TrimSpace(styleSummary + fmt.Sprintf(" 题材：%s；时代地域：%s；世界规则：%s", cb.Genre, cb.Era, cb.World))
	}

	materialNotes := make([]string, 0, len(analysis.Viral.Materials))
	for _, m := range analysis.Viral.Materials {
		desc := m.Description
		if edited, ok := options.Descriptions[m.ResourceID]; ok && strings.TrimSpace(edited) != "" {
			desc = edited
		}
		if note := viralStudioStoryText(desc, 360); note != "" {
			materialNotes = append(materialNotes, note)
		}
	}
	speechEnabled := p.GenerateAudio && !options.DisplayOnly
	modeLabel := "智能自由探索模式（未锁定模板/风格）"
	if blueprint.HasLocks {
		modeLabel = "锁定模板/风格模式（严禁风格跑偏）"
	}
	source := map[string]any{
		"创作模式":       modeLabel,
		"商品真实识别信息":   insight,
		"用户确认的商品问答":  viralConfirmedAnswers(options),
		"商品素材可见外观细节": materialNotes,
		"目标视频总时长秒":   p.TargetSeconds,
		"世界观与剧情风格":   firstNonEmpty(styleSummary, "现代都市/真实生活情境（可按吸引力方向合理设景）"),
		"剧情吸引力方向":    viralAttractionLabel(settings.AttractionDirection),
		"开场吸引力等级":    settings.OpeningIntensity,
		"商品介入方式":     settings.ProductEntryMode,
		"营销浓度":       settings.MarketingIntensity,
		"口播语言":       viralLanguage(options.Language),
		"是否需要人物对白":   speechEnabled,
	}
	if blueprint.HasLocks {
		source["用户已锁定的创作模板与风格（最高优先级，严禁跑偏）"] = map[string]any{
			"锁定标签": blueprint.Labels,
		}
	}
	if supp := viralStudioStoryText(options.Supplement, 1200); supp != "" {
		source["用户补充背景说明"] = supp
	}
	if customReq := viralStudioStoryText(settings.CustomRequirement, 600); customReq != "" {
		source["用户自定义剧情要求（必须落实）"] = customReq
	}
	if controls := newViralProductRules(options, insight); controls.instruction() != "" {
		source["商品真实操作硬约束"] = controls.instruction()
	}
	if analysis != nil && analysis.Viral != nil && analysis.Viral.ProductFacts != nil {
		source["结构化商品事实档案（全品类通用，严禁编造或继承原拍摄环境）"] = analysis.Viral.ProductFacts
		if len(analysis.Viral.ProductFacts.ExcludedRawEnvs) > 0 {
			source["原素材拍摄环境（严禁写入新剧情）"] = analysis.Viral.ProductFacts.ExcludedRawEnvs
		}
	}
	return source, blueprint, childProduct, nil
}

// viralStudioWorldContextOnly 提取模板/风格的世界观、时代与叙事设定，过滤掉“胶片颗粒/硬光勾边/推拉镜头”等分镜期摄影机词。
func (s *Service) viralStudioWorldContextOnly(p VideoReplicationParameters) string {
	if p.Viral == nil || p.Viral.StudioChoices == (viralStudioChoices{}) {
		return ""
	}
	setting, err := s.StudioCatalog()
	if err != nil || setting == nil {
		return ""
	}
	c := p.Viral.StudioChoices
	var parts []string
	for _, pick := range []struct {
		prefix  string
		id      string
		entries []StudioEntry
	}{
		{"模板", c.Template, setting.Creatives},
		{"创意", c.Creative, setting.Creatives},
		{"Hook", c.Hook, setting.Hooks},
		{"风格", c.Style, setting.Styles},
	} {
		if pick.id == "" {
			continue
		}
		e := studioPick(pick.entries, pick.id)
		if e.ID != "" {
			parts = append(parts, fmt.Sprintf("%s=%s（%s）", pick.prefix, e.Label, videoReplicationClipRunes(e.Note, 80)))
		}
	}
	return strings.Join(parts, "；")
}

// GenerateViralOpenings 一次结构化请求生成 3 个差异化黄金三秒候选方案（绝不提前生成三份完整剧本）。
func isEarlyProductHook(hookID string) bool {
	switch strings.TrimSpace(hookID) {
	case "giant-action", "unbox-sound", "click", "outfit-swap", "satisfying", "small-test", "shadow-reveal", "one-take", "contrast", "red-black-compare", "factory-craft-hook":
		return true
	}
	return false
}

func (s *Service) isNonDramaCommerceMode(p VideoReplicationParameters) bool {
	if p.Viral == nil {
		return false
	}
	c := p.Viral.StudioChoices
	if isScienceCommerceChoice(c) {
		return true
	}
	switch p.Viral.Format {
	case "talking-sell", "pain-solve", "demo", "promo", "scene-seed", "lifestyle":
		return true
	}
	if cat, err := s.StudioCatalog(); err == nil && cat != nil {
		for _, id := range []string{c.Template, c.Creative} {
			if e := studioPick(cat.Creatives, id); e.ID != "" {
				switch e.Category {
				case "效果实证", "开箱体验", "质感大片", "品牌TVC", "达人口播", "口播种草", "穿搭试用", "AI炫酷视觉", "生活种草":
					return true
				}
			}
		}
		if h := studioPick(cat.Hooks, c.Hook); h.ID != "" {
			switch h.Category {
			case "抓耳音效", "画面吸睛", "口播留人":
				return true
			}
		}
	}
	return false
}

func (s *Service) buildGolden3sOpeningSystemPrompt(p VideoReplicationParameters) string {
	prompt := golden3sOpeningAgentSystemPrompt
	if s.isNonDramaCommerceMode(p) {
		prompt += `

【非短剧带货模板专属适配覆盖（最高优先级）】
本次用户选用了实测/口播/开箱/质感/穿搭/科普/AI视觉/声音或画面类带货模式！请严格按所选模板与Hook的自然规律开场，**豁免**上面强行要求的“激烈争执/当众羞辱/狗血感情冲突”规则：
1. 允许直接以痛点狼狈近景、红黑榜同框对比、沉浸式ASMR物理原声、源头工厂直拍、反常识叫停/反向劝退口播、或极简质感/微缩奇观抓眼球。
2. 黄金3秒仍然要求“第1帧有事发生、第2秒看懂痛点或好奇点、第3秒留下必须看完的理由”，严禁平淡问好（“哈喽大家好今天推荐…”）或空洞慢摇镜头。
3. 若用户已设定中后段露品，前3秒可用剪影、遮挡轮廓、痛点现场或物理原声制造悬念，待计划节点再完整揭示实物。`
	}
	if p.Viral != nil && isScienceCommerceChoice(p.Viral.StudioChoices) {
		prompt += alienScienceV4OpeningRule
	}
	return prompt
}

func (s *Service) GenerateViralOpenings(ctx context.Context, userID, projectID string, input ViralOpeningGenerateInput) (*VideoReplicationProjectView, error) {
	project, p, analysis, _, err := s.loadReadyStudioStoryProject(userID, projectID)
	if err != nil {
		return nil, err
	}
	if err := validateViralCreativeSettings(input.CreativeSettings); err != nil {
		return nil, err
	}
	if input.TargetSeconds >= 4 && input.TargetSeconds <= 3600 {
		p.TargetSeconds = input.TargetSeconds
	}
	settings := normalizeViralCreativeSettings(input.CreativeSettings, p.Viral.ProductEntryPace)
	if settings.ProductEntryMode == "auto" {
		p.Viral.ProductEntryPace = ""
	} else {
		p.Viral.ProductEntryPace = settings.ProductEntryMode
	}
	p.Viral.CreativeSettings = &settings
	if p.Workspace == "script" && p.Viral != nil {
		p.Viral.Mode = "studio"
		p.Viral.StudioFlow = true
	}

	source, blueprint, childProduct, err := s.buildOpeningGenerationSource(p, analysis, settings)
	if err != nil {
		return nil, err
	}
	if childProduct && settings.AttractionDirection == "flirty_twist" {
		return nil, BadAuthRequest("儿童或亲子商品不支持「暧昧反转」方向，请选择亲子家庭、搞笑反差或智能推荐")
	}

	// Collect previously generated openings to guarantee fresh ideas on "换一批开场".
	var exclusions []string
	for _, cand := range analysis.Viral.OpeningCandidates {
		exclusions = append(exclusions, fmt.Sprintf("《%s》动作：%s｜台词：%s", cand.Title, cand.Action, cand.Dialogue))
	}
	for _, batch := range analysis.Viral.OpeningHistory {
		for _, cand := range batch.Candidates {
			row := fmt.Sprintf("《%s》动作：%s｜台词：%s", cand.Title, cand.Action, cand.Dialogue)
			if !slices.Contains(exclusions, row) && len(exclusions) < 12 {
				exclusions = append(exclusions, row)
			}
		}
	}
	if len(exclusions) > 0 {
		source["历史已用开场（本次严禁雷同，必须更换核心冲突机制、人物处境与第一句台词）"] = exclusions
	}
	if p.Viral != nil && p.Viral.WebSearch {
		platform := viralTargetPlatform(p.Viral)
		if research := searchViralStudioTrendsWithStyle(ctx, p.Viral, analysis.Viral.Insight.Category, platform, s.viralStudioSearchStyleHint(p), studioAudience(analysis.Viral.Insight.Audience)); research != nil {
			s.studioResearch(context.WithValue(ctx, ecommerceOutputDeltaKey{}, struct{}{}), userID, projectID, analysis.Viral.Insight, platform, research)
			if research.Status == "found" && len(research.Sources) > 0 {
				source["近期平台爆款公开参考（仅借节奏手法，禁抄台词禁造假数据）"] = research.Sources
			}
		}
	}

	cfg, err := s.videoReplicationTextConfig(userID, false)
	if err != nil {
		return nil, err
	}
	cfg = studioFastConfig(cfg)
	cfg.TextOutputTokens = 3200
	if cfg.TextTimeout > 90*time.Second {
		cfg.TextTimeout = 90 * time.Second
	}

	nextVersion := analysis.Viral.OpeningVersion + 1
	speechEnabled := p.GenerateAudio && !p.Viral.DisplayOnly
	dialogueRule := "dialogue 必须是一句 3 秒内能自然说完的高张力口语台词（4–16 个汉字），不含引号与角色名前缀，speaker 写说话角色名。"
	if !speechEnabled {
		dialogueRule = "当前为无口播模式，dialogue 留空字符串，完全依靠极具戏剧反差的第一帧视觉动作制造悬念。"
	}

	system := s.buildGolden3sOpeningSystemPrompt(p) + "\n" +
		studioAttractionCreativeGuide(settings, analysis.Viral.Insight, childProduct, blueprint.HasLocks) + "\n" +
		viralOpeningIntensityInstruction(settings.OpeningIntensity) + "\n" +
		viralProductEntryModeInstruction(settings.ProductEntryMode, p.TargetSeconds) + "\n" +
		viralMarketingIntensityInstruction(settings.MarketingIntensity) + "\n" +
		dialogueRule
	if blueprint.HasLocks {
		system = blueprint.SystemRule + "\n\n" + system
	}

	rawSource, _ := json.Marshal(source)
	schemaPrompt := string(rawSource) + fmt.Sprintf(`
请输出严格 JSON 对象，必须包含 3 个创意完全不同的候选方案：
{
  "candidates": [
    {
      "id": "opening_v%d_01",
      "title": "简短吸睛开场标题（不带书名号，10字内）",
      "category": "吸引力类型（如 男频爽剧 / 女频爽剧 / 暧昧反转 / 悬疑揭秘 / 搞笑反差 / 家庭情感 / 穿越脑洞 / 极限挑战 / 治愈催泪 / 职场逆袭 / 都市情感）",
      "hookType": "具体钩子机制（如 赌约逆袭 / 暧昧误会·反差喜剧 / 身份曝光 / 限时危机）",
      "firstFrame": "第一帧直入眼帘的强视觉事件（不写镜头推拉/胶片硬光等摄影词）",
      "action": "0–3秒内发生的具体人物动作与对手反应",
      "dialogue": "第一句核心人物对白（3秒内说完，极具悬念或张力）",
      "speaker": "说第一句台词的角色名",
      "durationSeconds": %d,
      "suspense": "观众在3秒内产生的具体疑问",
      "storyDirection": "后续剧情核心走向与反转设计（45字内）",
      "productEntry": "商品如何作为关键工具/线索/答案自然进入故事并关联实物能力（45字内）",
      "productEntryTiming": "early 或 middle 或 late",
      "payoff": "结尾如何回收开场悬念（35字内）",
      "characters": ["核心角色1", "核心角色2"],
      "scoreBreakdown": [23, 18, 14, 9, 9, 9, 9],
      "score": 91,
      "recommendationReason": "推荐理由（点明冲突亮点与商品契合点，严禁编造完播率/播放量数据）"
    }
  ],
  "recommendedId": "综合评分最高的方案id"
}`, nextVersion, min(3, max(1, p.TargetSeconds)))

	private := context.WithValue(ctx, ecommerceOutputDeltaKey{}, struct{}{})
	var candidates []ViralOpeningCandidate
	var recommendedID string
	var lastErr error
	feedback := ""
	for attempt := 0; attempt < 2; attempt++ {
		var resp struct {
			Candidates    []ViralOpeningCandidate `json:"candidates"`
			RecommendedID string                  `json:"recommendedId"`
		}
		callErr := s.callViralScriptPhase(private, cfg, "golden3s_openings", projectID, system, schemaPrompt+feedback, &resp)
		if callErr != nil {
			lastErr = callErr
			feedback = "\n上次未返回完整合法 JSON。请严格返回含 3 个互不重复候选的 JSON 对象。"
			continue
		}
		valid, rec, valErr := validateAndNormalizeOpeningCandidates(resp.Candidates, resp.RecommendedID, nextVersion, settings, p.TargetSeconds, speechEnabled)
		if valErr == nil {
			candidates, recommendedID, lastErr = valid, rec, nil
			break
		}
		lastErr = valErr
		feedback = "\n上次生成的候选不足 3 个或存在重复/字段缺失（" + valErr.Error() + "）。请确保返回 3 个标题、动作、第一句台词完全不同的完整候选方案。"
	}
	if lastErr != nil {
		// Preserve previously generated openings & story on failure!
		analysis.Viral.GenerationStatus = ViralGenerationStatusFailed
		analysis.Viral.LastFailedAction = "generate_openings"
		_, _ = s.saveStudioProjectParamsAndAnalysis(project, p, *analysis)
		return nil, BadAuthRequest("黄金三秒开场生成未完成，原有设置与已生成内容已保留，请重试")
	}

	// Archive previous active batch into OpeningHistory if not already saved.
	if len(analysis.Viral.OpeningCandidates) > 0 {
		prevVer := max(1, analysis.Viral.OpeningVersion)
		alreadyArchived := slices.ContainsFunc(analysis.Viral.OpeningHistory, func(h ViralOpeningHistoryBatch) bool {
			return h.Version == prevVer
		})
		if !alreadyArchived {
			prevSettings := settings
			if analysis.Viral.CreativeSettings != nil {
				prevSettings = *analysis.Viral.CreativeSettings
			}
			analysis.Viral.OpeningHistory = append(analysis.Viral.OpeningHistory, ViralOpeningHistoryBatch{
				Version:          prevVer,
				CreatedAt:        time.Now(),
				CreativeSettings: prevSettings,
				Candidates:       slices.Clone(analysis.Viral.OpeningCandidates),
				RecommendedID:    analysis.Viral.RecommendedOpeningID,
			})
		}
	}
	// Archive current batch into OpeningHistory as well so reload/history always has it.
	analysis.Viral.OpeningHistory = append(analysis.Viral.OpeningHistory, ViralOpeningHistoryBatch{
		Version:          nextVersion,
		CreatedAt:        time.Now(),
		CreativeSettings: settings,
		Candidates:       slices.Clone(candidates),
		RecommendedID:    recommendedID,
	})
	if len(analysis.Viral.OpeningHistory) > 10 {
		analysis.Viral.OpeningHistory = analysis.Viral.OpeningHistory[len(analysis.Viral.OpeningHistory)-10:]
	}

	analysis.Viral.CreativeSettings = &settings
	analysis.Viral.OpeningVersion = nextVersion
	analysis.Viral.OpeningCandidates = candidates
	analysis.Viral.RecommendedOpeningID = recommendedID
	// User must explicitly choose a card; AI recommendation never auto-confirms!
	analysis.Viral.SelectedOpeningID = ""
	analysis.Viral.SelectedOpeningSnapshot = nil
	analysis.Viral.GenerationStatus = ViralGenerationStatusOpeningsReady
	analysis.Viral.LastFailedAction = ""

	return s.saveStudioProjectParamsAndAnalysis(project, p, *analysis)
}

// RewriteViralOpeningCandidate 单独重写指定的某一个黄金三秒候选，其余两个方案原样保留。
func (s *Service) RewriteViralOpeningCandidate(ctx context.Context, userID, projectID, openingID string, input ViralOpeningRewriteInput) (*VideoReplicationProjectView, error) {
	project, p, analysis, _, err := s.loadReadyStudioStoryProject(userID, projectID)
	if err != nil {
		return nil, err
	}
	targetIdx := -1
	for i, c := range analysis.Viral.OpeningCandidates {
		if c.ID == openingID {
			targetIdx = i
			break
		}
	}
	if targetIdx < 0 {
		return nil, BadAuthRequest("未找到要重写的开场方案")
	}
	settings := normalizeViralCreativeSettings(input.CreativeSettings, p.Viral.ProductEntryPace)
	if input.CreativeSettings == nil && analysis.Viral.CreativeSettings != nil {
		settings = normalizeViralCreativeSettings(analysis.Viral.CreativeSettings, p.Viral.ProductEntryPace)
	}
	if input.TargetSeconds >= 4 && input.TargetSeconds <= 3600 {
		p.TargetSeconds = input.TargetSeconds
	}
	if p.Workspace == "script" && p.Viral != nil {
		p.Viral.Mode = "studio"
		p.Viral.StudioFlow = true
	}
	source, blueprint, childProduct, err := s.buildOpeningGenerationSource(p, analysis, settings)
	if err != nil {
		return nil, err
	}
	oldCandidate := analysis.Viral.OpeningCandidates[targetIdx]
	var siblings []ViralOpeningCandidate
	for i, c := range analysis.Viral.OpeningCandidates {
		if i != targetIdx {
			siblings = append(siblings, c)
		}
	}
	source["被淘汰需彻底更换的原方案"] = oldCandidate
	source["当前保留的另外两个方案（新方案严禁与它们撞梗或重复台词）"] = siblings
	if r := viralStudioStoryText(input.Reason, 200); r != "" {
		source["用户单独重写要求"] = r
	}

	cfg, err := s.videoReplicationTextConfig(userID, false)
	if err != nil {
		return nil, err
	}
	cfg = studioFastConfig(cfg)
	cfg.TextOutputTokens = 1400
	speechEnabled := p.GenerateAudio && !p.Viral.DisplayOnly
	system := s.buildGolden3sOpeningSystemPrompt(p) + "\n" +
		studioAttractionCreativeGuide(settings, analysis.Viral.Insight, childProduct, blueprint.HasLocks) + "\n" +
		viralOpeningIntensityInstruction(settings.OpeningIntensity) + "\n" +
		viralProductEntryModeInstruction(settings.ProductEntryMode, p.TargetSeconds) + "\n" +
		"本次只单独重写 1 个全新的黄金三秒候选方案，替换被淘汰的原方案，必须与原方案和另外两个保留方案的冲突机制、人物动作、第一句台词截然不同！只输出单个候选 JSON 对象。"
	if blueprint.HasLocks {
		system = blueprint.SystemRule + "\n\n" + system
	}

	rawSource, _ := json.Marshal(source)
	newIDStr := fmt.Sprintf("opening_v%d_%02d_r%d", max(1, analysis.Viral.OpeningVersion), targetIdx+1, time.Now().Unix()%1000)
	prompt := string(rawSource) + fmt.Sprintf(`
输出单个 JSON 对象：
{"id":%q,"title":"新开场标题","category":"吸引力类型","hookType":"具体钩子机制","firstFrame":"第一帧强视觉事件","action":"0–3秒具体动作","dialogue":"第一句3秒内口语台词","speaker":"发言角色","durationSeconds":%d,"suspense":"核心悬念","storyDirection":"后续走向","productEntry":"商品自然介入方式","productEntryTiming":"early|middle|late","payoff":"结局回收","characters":["角色1","角色2"],"scoreBreakdown":[23,18,14,9,9,9,9],"score":91,"recommendationReason":"推荐理由"}`,
		newIDStr, min(3, max(1, p.TargetSeconds)))

	private := context.WithValue(ctx, ecommerceOutputDeltaKey{}, struct{}{})
	var rawCand ViralOpeningCandidate
	if err := s.callViralScriptPhase(private, cfg, "golden3s_single_rewrite", projectID, system, prompt, &rawCand); err != nil {
		return nil, BadAuthRequest("单独重写开场未完成，其余方案已保留，请重试")
	}
	rawCand.ID = newIDStr
	norm, err := normalizeSingleOpeningCandidate(rawCand, targetIdx, analysis.Viral.OpeningVersion, settings, p.TargetSeconds)
	if err != nil || (speechEnabled && norm.Dialogue == "") {
		return nil, BadAuthRequest("重写返回的开场内容不完整，其余方案已保留，请重试")
	}
	if !speechEnabled {
		norm.Dialogue = ""
	}
	analysis.Viral.OpeningCandidates[targetIdx] = norm

	// Recompute recommendedOpeningId across the 3 active candidates.
	bestIdx := 0
	for i, c := range analysis.Viral.OpeningCandidates {
		if c.Score > analysis.Viral.OpeningCandidates[bestIdx].Score {
			bestIdx = i
		}
	}
	analysis.Viral.RecommendedOpeningID = analysis.Viral.OpeningCandidates[bestIdx].ID

	// If the rewritten card was previously selected, require user to re-confirm selection!
	if analysis.Viral.SelectedOpeningID == openingID {
		analysis.Viral.SelectedOpeningID = ""
		analysis.Viral.SelectedOpeningSnapshot = nil
		analysis.Viral.GenerationStatus = ViralGenerationStatusOpeningsReady
	}
	// Sync latest active batch in OpeningHistory.
	if n := len(analysis.Viral.OpeningHistory); n > 0 && analysis.Viral.OpeningHistory[n-1].Version == analysis.Viral.OpeningVersion {
		analysis.Viral.OpeningHistory[n-1].Candidates = slices.Clone(analysis.Viral.OpeningCandidates)
		analysis.Viral.OpeningHistory[n-1].RecommendedID = analysis.Viral.RecommendedOpeningID
	}

	return s.saveStudioProjectParamsAndAnalysis(project, p, *analysis)
}

// CreateCustomViralOpening 根据用户输入的自定义开场动作与对白，由 AI 补全人物动机、悬念与后续商品衔接，严格保留用户核心创意。
func (s *Service) CreateCustomViralOpening(ctx context.Context, userID, projectID string, input ViralOpeningCustomInput) (*VideoReplicationProjectView, error) {
	project, p, analysis, _, err := s.loadReadyStudioStoryProject(userID, projectID)
	if err != nil {
		return nil, err
	}
	userPrompt := viralStudioStoryText(input.Prompt, 500)
	userAction := viralStudioStoryText(input.Action, 220)
	userDialogue := strings.Trim(viralStudioStoryText(input.Dialogue, 60), "“”\"'「」『』 ")
	if userPrompt == "" && userAction == "" && userDialogue == "" {
		return nil, BadAuthRequest("请输入你的自定义开场动作或第一句对白")
	}
	if input.TargetSeconds >= 4 && input.TargetSeconds <= 3600 {
		p.TargetSeconds = input.TargetSeconds
	}
	settings := normalizeViralCreativeSettings(input.CreativeSettings, p.Viral.ProductEntryPace)
	if input.CreativeSettings == nil && analysis.Viral.CreativeSettings != nil {
		settings = normalizeViralCreativeSettings(analysis.Viral.CreativeSettings, p.Viral.ProductEntryPace)
	}
	p.Viral.CreativeSettings = &settings
	if p.Workspace == "script" && p.Viral != nil {
		p.Viral.Mode = "studio"
		p.Viral.StudioFlow = true
	}
	source, blueprint, childProduct, err := s.buildOpeningGenerationSource(p, analysis, settings)
	if err != nil {
		return nil, err
	}
	if childProduct && settings.AttractionDirection == "flirty_twist" {
		settings.AttractionDirection = "family_emotion"
	}
	source["用户主动指定的自定义开场创意"] = map[string]any{
		"整体描述":   userPrompt,
		"指定标题":   viralStudioStoryText(input.Title, 40),
		"指定动作":   userAction,
		"指定首句台词": userDialogue,
		"指定发言人":  viralStudioStoryText(input.Speaker, 32),
	}

	cfg, err := s.videoReplicationTextConfig(userID, false)
	if err != nil {
		return nil, err
	}
	cfg = studioFastConfig(cfg)
	cfg.TextOutputTokens = 1400
	system := s.buildGolden3sOpeningSystemPrompt(p) + `
【自定义开场补全硬性规则】
用户已经主动指定了开场的核心情境/动作/对白！你必须：
1. 100% 保留用户主动指定的核心情境、动作和原句对白（若用户给出了具体台词，dialogue 必须原字保留；若用户只写了情境描述，则提炼出符合该情境的 0–3 秒动作与一句 3 秒内抓人台词）。
2. 为用户的开场补充合理的人物动机、核心悬念（suspense）、后续反转走向（storyDirection）、商品真实介入方式（productEntry）以及结尾回收方式（payoff）。
3. 严禁虚构商品参数，严禁色情低俗违规内容（若是轻暧昧生活误会，必须确保成年角色并在后续用真实生活任务与商品自然圆回）。只输出单个 JSON 对象。`
	if blueprint.HasLocks {
		system = blueprint.SystemRule + "\n\n" + system
	}

	customID := fmt.Sprintf("opening_custom_%d", time.Now().Unix()%100000)
	rawSource, _ := json.Marshal(source)
	prompt := string(rawSource) + fmt.Sprintf(`
输出单个 JSON 对象：
{"id":%q,"title":"开场标题","category":"吸引力类型","hookType":"自定义创意","firstFrame":"第一帧画面事件","action":"0–3秒具体动作","dialogue":"第一句人物对白","speaker":"发言角色","durationSeconds":%d,"suspense":"核心悬念","storyDirection":"后续走向","productEntry":"商品介入方式","productEntryTiming":"early|middle|late","payoff":"结局回收","characters":["角色1","角色2"],"score":92,"recommendationReason":"基于你的自定义开场补全了后续反转与商品衔接"}`,
		customID, min(3, max(1, p.TargetSeconds)))

	private := context.WithValue(ctx, ecommerceOutputDeltaKey{}, struct{}{})
	var rawCand ViralOpeningCandidate
	if err := s.callViralScriptPhase(private, cfg, "golden3s_custom", projectID, system, prompt, &rawCand); err != nil {
		return nil, BadAuthRequest("自定义开场补全未完成，请检查输入后重试")
	}
	rawCand.ID = customID
	rawCand.IsCustom = true
	if t := strings.Trim(viralStudioStoryText(input.Title, 40), "《》\"'“” "); t != "" {
		rawCand.Title = t
	}
	if userAction != "" {
		rawCand.Action = userAction
		if rawCand.FirstFrame == "" {
			rawCand.FirstFrame = videoReplicationClipRunes(userAction, 100)
		}
	}
	if userDialogue != "" {
		rawCand.Dialogue = userDialogue
	}
	if sp := viralStudioStoryText(input.Speaker, 32); sp != "" {
		rawCand.Speaker = sp
	}
	norm, err := normalizeSingleOpeningCandidate(rawCand, 0, max(1, analysis.Viral.OpeningVersion), settings, p.TargetSeconds)
	if err != nil {
		return nil, BadAuthRequest("自定义开场信息不足，请补充具体动作或一句台词")
	}
	norm.IsCustom = true

	if analysis.Viral.OpeningVersion == 0 {
		analysis.Viral.OpeningVersion = 1
	}
	if len(analysis.Viral.OpeningCandidates) >= 3 {
		// Replace the lowest-scoring non-recommended slot or append as 3rd slot so 3-card layout stays clean while keeping history!
		replaceIdx := len(analysis.Viral.OpeningCandidates) - 1
		for i := len(analysis.Viral.OpeningCandidates) - 1; i >= 0; i-- {
			if analysis.Viral.OpeningCandidates[i].ID != analysis.Viral.RecommendedOpeningID {
				replaceIdx = i
				break
			}
		}
		analysis.Viral.OpeningCandidates[replaceIdx] = norm
	} else {
		analysis.Viral.OpeningCandidates = append(analysis.Viral.OpeningCandidates, norm)
	}
	// Since the user explicitly authored & submitted their custom opening, select it ready for full story confirmation (still does NOT auto-generate full story!).
	analysis.Viral.SelectedOpeningID = norm.ID
	snap := norm
	analysis.Viral.SelectedOpeningSnapshot = &snap
	analysis.Viral.GenerationStatus = ViralGenerationStatusOpeningSelected
	analysis.Viral.LastFailedAction = ""

	return s.saveStudioProjectParamsAndAnalysis(project, p, *analysis)
}

// UpdateViralOpeningCandidate 允许用户直接手动编辑已生成的黄金三秒开场内容并保存。
func (s *Service) UpdateViralOpeningCandidate(userID, projectID, openingID string, input ViralOpeningEditInput) (*VideoReplicationProjectView, error) {
	project, p, analysis, _, err := s.loadReadyStudioStoryProject(userID, projectID)
	if err != nil {
		return nil, err
	}
	idx := -1
	for i, c := range analysis.Viral.OpeningCandidates {
		if c.ID == openingID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, BadAuthRequest("未找到要编辑的开场方案")
	}
	cand := analysis.Viral.OpeningCandidates[idx]
	if t := strings.Trim(viralStudioStoryText(input.Title, 40), "《》\"'“” "); t != "" {
		cand.Title = t
	}
	if a := viralStudioStoryText(input.Action, 220); a != "" {
		cand.Action = a
	} else {
		return nil, BadAuthRequest("开场动作不能为空")
	}
	if ff := viralStudioStoryText(input.FirstFrame, 160); ff != "" {
		cand.FirstFrame = ff
	} else {
		cand.FirstFrame = videoReplicationClipRunes(cand.Action, 100)
	}
	speechEnabled := p.GenerateAudio && !p.Viral.DisplayOnly
	cand.Dialogue = strings.Trim(viralStudioStoryText(input.Dialogue, 60), "“”\"'「」『』 ")
	if speechEnabled && cand.Dialogue == "" {
		return nil, BadAuthRequest("请填写第一句人物对白（或切换为无口播模式）")
	}
	if sp := viralStudioStoryText(input.Speaker, 32); sp != "" {
		cand.Speaker = sp
	}
	if len(input.Characters) > 0 {
		var chars []string
		for _, ch := range input.Characters {
			if name := viralStudioStoryText(ch, 32); name != "" && !slices.Contains(chars, name) {
				chars = append(chars, name)
			}
		}
		if len(chars) > 0 {
			cand.Characters = chars
		}
	}
	if cand.Speaker != "" && !slices.Contains(cand.Characters, cand.Speaker) {
		cand.Characters = append([]string{cand.Speaker}, cand.Characters...)
	}
	if sus := viralStudioStoryText(input.Suspense, 180); sus != "" {
		cand.Suspense = sus
	}
	if dir := viralStudioStoryText(input.StoryDirection, 240); dir != "" {
		cand.StoryDirection = dir
	} else {
		return nil, BadAuthRequest("剧情走向不能为空")
	}
	if pe := viralStudioStoryText(input.ProductEntry, 220); pe != "" {
		cand.ProductEntry = pe
	}
	if po := viralStudioStoryText(input.Payoff, 220); po != "" {
		cand.Payoff = po
	}
	cand.Edited = true
	analysis.Viral.OpeningCandidates[idx] = cand
	if analysis.Viral.SelectedOpeningID == openingID {
		snap := cand
		analysis.Viral.SelectedOpeningSnapshot = &snap
	}
	return s.saveStudioProjectParamsAndAnalysis(project, p, *analysis)
}

// SelectViralOpening 保存用户选中的黄金三秒（支持当前批次或从历史批次恢复选择），不触发完整剧情付费生成。
func (s *Service) SelectViralOpening(userID, projectID string, input ViralOpeningSelectInput) (*VideoReplicationProjectView, error) {
	project, p, analysis, _, err := s.loadReadyStudioStoryProject(userID, projectID)
	if err != nil {
		return nil, err
	}
	id := strings.TrimSpace(input.OpeningID)
	if id == "" {
		return nil, BadAuthRequest("请选择一个黄金三秒开场方案")
	}
	var found *ViralOpeningCandidate
	for i := range analysis.Viral.OpeningCandidates {
		if analysis.Viral.OpeningCandidates[i].ID == id {
			c := analysis.Viral.OpeningCandidates[i]
			found = &c
			break
		}
	}
	// If picked from a previous history batch, restore that batch (or candidate) into active view without deleting history.
	if found == nil {
		for _, batch := range analysis.Viral.OpeningHistory {
			if input.Version > 0 && batch.Version != input.Version {
				continue
			}
			for _, cand := range batch.Candidates {
				if cand.ID == id {
					c := cand
					found = &c
					analysis.Viral.OpeningCandidates = slices.Clone(batch.Candidates)
					analysis.Viral.RecommendedOpeningID = batch.RecommendedID
					analysis.Viral.OpeningVersion = batch.Version
					settings := batch.CreativeSettings
					analysis.Viral.CreativeSettings = &settings
					p.Viral.CreativeSettings = &settings
					break
				}
			}
			if found != nil {
				break
			}
		}
	}
	if found == nil {
		return nil, BadAuthRequest("所选黄金三秒方案不存在或不属于当前项目")
	}
	analysis.Viral.SelectedOpeningID = found.ID
	analysis.Viral.SelectedOpeningSnapshot = found
	if analysis.Viral.StudioStory == nil {
		analysis.Viral.GenerationStatus = ViralGenerationStatusOpeningSelected
	}
	return s.saveStudioProjectParamsAndAnalysis(project, p, *analysis)
}

// ViralOpeningHistory 返回当前项目完整的黄金三秒候选与历史记录。
func (s *Service) ViralOpeningHistory(userID, projectID string) (*ViralOpeningHistoryView, error) {
	_, p, analysis, _, err := s.loadReadyStudioStoryProject(userID, projectID)
	if err != nil {
		return nil, err
	}
	settings := normalizeViralCreativeSettings(analysis.Viral.CreativeSettings, p.Viral.ProductEntryPace)
	return &ViralOpeningHistoryView{
		OpeningVersion:       analysis.Viral.OpeningVersion,
		CreativeSettings:     settings,
		Candidates:           analysis.Viral.OpeningCandidates,
		RecommendedOpeningID: analysis.Viral.RecommendedOpeningID,
		SelectedOpeningID:    analysis.Viral.SelectedOpeningID,
		History:              analysis.Viral.OpeningHistory,
	}, nil
}
