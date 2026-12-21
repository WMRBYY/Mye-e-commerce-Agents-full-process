package app

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	ProductStateNotPresent = "NOT_PRESENT"
	ProductStateVisible    = "VISIBLE"
	ProductStateInUse      = "IN_USE"
	ProductStateResult     = "RESULT"

	maxStoryAutoRepairs = 2
)

type ViralStoryDialogue struct {
	Speaker string `json:"speaker"`
	Line    string `json:"line"`
}

type ViralStorySegment struct {
	StartSec     int                  `json:"startSec"`
	EndSec       int                  `json:"endSec"`
	Phase        string               `json:"phase"`
	Action       string               `json:"action"`
	Dialogues    []ViralStoryDialogue `json:"dialogues,omitempty"`
	ProductState string               `json:"productState"` // NOT_PRESENT | VISIBLE | IN_USE | RESULT
}

type ViralStoryReviewIssue struct {
	Segment    string `json:"segment"`
	SegmentIdx int    `json:"segmentIdx"`
	Type       string `json:"type"`
	Severity   string `json:"severity"` // error | suggestion
	Reason     string `json:"reason"`
	Suggestion string `json:"suggestion"`
}

type ViralStoryReviewResult struct {
	Passed          bool                    `json:"passed"`
	AutoRepairCount int                     `json:"autoRepairCount"`
	TotalScore      int                     `json:"totalScore,omitempty"`
	Summary         string                  `json:"summary,omitempty"`
	Issues          []ViralStoryReviewIssue `json:"issues"`
}

type ViralStoryGenerateInput struct {
	OpeningID        string                      `json:"openingId,omitempty"`
	CreativeSettings *ViralStoryCreativeSettings `json:"creativeSettings,omitempty"`
	TargetSeconds    int                         `json:"targetSeconds,omitempty"`
	WebSearch        *bool                       `json:"webSearch,omitempty"`
}

type ViralStoryOptimizeInput struct {
	Action           string                      `json:"action"` // strengthen_conflict | add_twist | boost_payoff | increase_tension | reduce_ad_feel | enhance_product_demo | polish_dialogue | rewrite_keep_opening | custom
	Instruction      string                      `json:"instruction,omitempty"`
	CreativeSettings *ViralStoryCreativeSettings `json:"creativeSettings,omitempty"`
}

type ViralStoryRepairInput struct {
	SegmentIndices []int  `json:"segmentIndices,omitempty"`
	Instruction    string `json:"instruction,omitempty"`
}

func normalizeProductState(v string) string {
	switch strings.ToUpper(strings.TrimSpace(v)) {
	case ProductStateVisible:
		return ProductStateVisible
	case ProductStateInUse, "USING", "OPERATING":
		return ProductStateInUse
	case ProductStateResult, "EFFECT", "OUTCOME":
		return ProductStateResult
	default:
		return ProductStateNotPresent
	}
}

var storyCameraJargonCleaner = regexp.MustCompile(`(?:硬光打下浓重阴影[，,。；]?|胶片颗粒感拉满[，,。；]?|镜头缓[慢缓]推进[，,。；]?|镜头急推至|镜头(?:拉远|切至|摇向|俯拍|仰拍|特写)|画面定格在|圆形大灯反射着?冷光[，,。；]?)`)

func stripStoryCameraJargon(s string) string {
	cleaned := storyCameraJargonCleaner.ReplaceAllString(s, "")
	cleaned = strings.TrimSpace(cleaned)
	cleaned = strings.TrimLeft(cleaned, "，,。；; ")
	return cleaned
}

// studioDynamicPacingPlan 按第十二部分构建动态剧情节奏参考（兼容 15s / 30s / 45s / 60s+ 及任意合法秒数）。
func studioDynamicPacingPlan(seconds int, entryMode string) string {
	hookEnd := min(3, seconds)
	if seconds <= 16 {
		return fmt.Sprintf(`【动态剧情节奏引擎（%d秒紧凑短视频）】
- 0–%d秒｜黄金开场：原样执行用户选定的黄金三秒动作与第一句对白，立抛悬念。
- %d–%d秒｜核心冲突：人物目标遭遇直接阻碍，矛盾迅速放大。
- %d–%d秒｜商品破局：商品合理介入，人物通过真实操作化解难题。
- %d–%d秒｜反转回收：快速反转或情绪释放，回收开场悬念。
原则：只聚焦 1 个核心冲突、1 次反转、1 个核心卖点；每 2–4 秒必须产生新动作结果或态度反转。`,
			seconds, hookEnd, hookEnd, max(hookEnd+1, seconds*45/100), max(hookEnd+1, seconds*45/100), max(hookEnd+2, seconds*80/100), max(hookEnd+2, seconds*80/100), seconds)
	}
	if seconds <= 32 {
		b1 := max(hookEnd+2, seconds*25/100)
		b2 := max(b1+2, seconds*48/100)
		b3 := max(b2+3, seconds*78/100)
		if entryMode == "early" {
			b1 = max(hookEnd+2, min(6, seconds*20/100))
		} else if entryMode == "late" {
			b2 = max(b1+3, seconds*58/100)
		}
		return fmt.Sprintf(`【动态剧情节奏引擎（%d秒标准短剧）】
- 0–%d秒｜黄金开场：原样保留用户选定的黄金三秒动作与第一句对白。
- %d–%d秒｜矛盾升级：交代人物利益关系，阻碍与压迫感升级。
- %d–%d秒｜危机与转折：误会或困境推至顶点，引出破局需求（前期商品可为 NOT_PRESENT）。
- %d–%d秒｜商品实操破局：人物真实操作商品解决核心问题（IN_USE → RESULT），以行动体现卖点。
- %d–%d秒｜反转结局：情绪释放与意外包袱，巧妙回收 0–3 秒悬念。
原则：每 3–5 秒必须有新的有效信息、动作结果或情绪转折，严禁连续段落原地对话无进展。`,
			seconds, hookEnd, hookEnd, b1, b1, b2, b2, b3, b3, seconds)
	}
	// 45s and 60s+ follow the 7-stage arc (0-7%, 7-18%, 18-33%, 33-50%, 50-72%, 72-89%, 89-100%)
	t1 := max(hookEnd+3, seconds*18/100)
	t2 := max(t1+4, seconds*33/100)
	t3 := max(t2+4, seconds*50/100)
	t4 := max(t3+5, seconds*72/100)
	t5 := max(t4+4, seconds*89/100)
	if entryMode == "early" {
		t2 = min(t1, max(hookEnd+2, 5))
		t3 = max(t2+5, seconds*38/100)
	} else if entryMode == "late" {
		t2 = max(t1+5, seconds*52/100)
		t3 = max(t2+4, seconds*66/100)
	}
	extra := ""
	if seconds >= 55 {
		extra = "\n长片增强：允许在前半程埋设 1 处细节伏笔，在第二次反转时与开场赌约/误会双重回收。"
	}
	return fmt.Sprintf(`【动态剧情节奏引擎（%d秒完整短剧结构）】
- 0–%d秒｜黄金开场：原样继承用户选定的开场视觉事件与第一句原话对白。
- %d–%d秒｜人物关系与矛盾放大：明确人物目标与利益冲突。
- %d–%d秒｜制造危机或悬念升级：切断常规退路、加深误会或增加时间压力。
- %d–%d秒｜第一次反转·商品登场：在戏剧转折点让商品合理亮相（VISIBLE）。
- %d–%d秒｜商品自然使用：人物真实操作商品解决关键难题（IN_USE → RESULT），用可见动作结果展示核心卖点。
- %d–%d秒｜第二次反转·高潮释放：在问题解决后给出人物关系或利益归属的意外反转（爽点/笑点/温情点）。
- %d–%d秒｜结局回收：精准回收 0–3 秒开场悬念，留下记忆点自然收尾。
原则：以上比例为叙事参考，约每 4–7 秒划分一个清晰时间段，每段必须产生新信息、新动作结果或人物态度变化，严禁注水凑时长。`+extra,
		seconds, hookEnd, hookEnd, t1, t1, t2, t2, t3, t3, t4, t4, t5, t5, seconds)
}

// categoryPhysicalRules delegates to the universal zero-hardcoded ProductFactProfile
// physical rule builder while keeping legacy callers working cleanly.
func categoryPhysicalRules(insight ViralInsight, facts ...*ProductFactProfile) string {
	var dossier *ProductFactProfile
	if len(facts) > 0 {
		dossier = facts[0]
	}
	return productFactPhysicalRules(dossier, insight)
}

func containsAnySubstring(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// extractProductLeakTerms derives concrete product name/noun phrases that must
// not appear in NOT_PRESENT segment actions prior to the product reveal beat.
func extractProductLeakTerms(insight ViralInsight) []string {
	var terms []string
	add := func(term string) {
		term = strings.TrimSpace(term)
		if len([]rune(term)) < 2 {
			return
		}
		for _, skip := range []string{"产品", "商品", "好物", "用品", "家居", "日用", "百货", "通用", "经典", "新款", "升级", "爆款", "其他", "未知"} {
			if term == skip {
				return
			}
		}
		if !slices.Contains(terms, term) {
			terms = append(terms, term)
		}
	}
	add(insight.Name)
	for _, part := range strings.FieldsFunc(insight.Category+" "+insight.Name, func(r rune) bool {
		return r == '/' || r == ' ' || r == '·' || r == '-' || r == '—' || r == '（' || r == '）' || r == '(' || r == ')' || r == '、'
	}) {
		add(part)
	}
	joined := insight.Name + " " + insight.Category + " " + insight.Identity
	for _, noun := range []string{
		"三轮车", "电动三轮", "电瓶车", "电动车", "载货车", "推车", "手推车", "婴儿车", "自行车", "摩托车", "滑板车",
		"毛绒玩具", "毛绒公仔", "玩偶", "公仔", "逗猫棒", "积木", "拼图",
		"面霜", "精华液", "面膜", "洗面奶", "洁面乳", "口红", "粉底液", "防晒霜", "香水",
		"炒锅", "汤锅", "煎锅", "空气炸锅", "电饭煲", "保温杯", "榨汁机", "菜板",
		"收纳箱", "收纳盒", "耳机", "手表",
	} {
		if strings.Contains(joined, noun) {
			add(noun)
		}
	}
	return terms
}

// checkOpeningConflict 在生成完整剧情前校验用户确认的开场是否与商品事实、合规或视频可执行性存在明确硬冲突（第十一部分）。
func checkOpeningConflict(opening ViralOpeningCandidate, insight ViralInsight, confirmedFacts string, settings ViralStoryCreativeSettings, childProduct bool) error {
	combined := opening.Title + " " + opening.FirstFrame + " " + opening.Action + " " + opening.Dialogue + " " + opening.StoryDirection
	if childProduct {
		for _, kw := range []string{"老公不在", "老婆不在", "姐姐今天不在", "性感", "擦边", "暧昧", "偷情", "出轨", "床上"} {
			if strings.Contains(combined, kw) {
				return BadAuthRequest(fmt.Sprintf("当前开场与儿童/亲子商品存在合规冲突：检测到成人暧昧情境「%s」。建议改为亲子趣味误会、家庭挑战或童趣反差开场后再生成剧情。", kw))
			}
		}
	}
	for _, vulgar := range []string{"裸聊", "全裸", "色情", "约炮", "强奸", "迷药", "猥亵"} {
		if strings.Contains(combined, vulgar) {
			return BadAuthRequest(fmt.Sprintf("所选开场包含违规低俗内容「%s」，请编辑开场改为健康的戏剧冲突或生活误会后再生成。", vulgar))
		}
	}
	for _, medical := range []string{"包治百病", "根治疾病", "100%治愈", "医院都治不好", "药到病除"} {
		if strings.Contains(combined, medical) && !strings.Contains(confirmedFacts, medical) {
			return BadAuthRequest(fmt.Sprintf("所选开场包含未经核实的医疗功效断言「%s」，与商品真实性冲突。建议先点「编辑」将台词改为日常使用感受。", medical))
		}
	}
	return nil
}

var unverifiedSpecPattern = regexp.MustCompile(`([0-9一二三四五六七八九十百千万两]+(?:\.[0-9]+)?)\s*(斤|公斤|千克|kg|KG|吨|瓦|W|千瓦|kW|公里|千米|km|KM|毫安|mAh|小时续航|天续航|倍吸力|级防水|折优惠|块钱|元包邮|万销量|万单|好评率)`)
var productLoadContextKeywords = []string{"载重", "承重", "负重", "重担", "车身重", "自重", "净重", "能拉", "拉得动", "能装", "承载", "最大载", "额定"}

// detectFabricatedSpecs 扫描剧情中是否出现了商品洞察、素材描述和用户补充里完全不存在的具体性能/载重/功率/续航/价格参数。
// 注意区分「剧情日常道具重量（如三十斤石头、十斤大米）」与「虚构商品性能参数（如载重四百斤、续航百公里、电机千瓦）」。
func detectFabricatedSpecs(segmentText string, allowedCorpus string) string {
	matches := unverifiedSpecPattern.FindAllStringSubmatch(segmentText, -1)
	for _, m := range matches {
		if len(m) < 3 {
			continue
		}
		full := strings.TrimSpace(m[0])
		numStr := strings.TrimSpace(m[1])
		unit := m[2]
		if strings.Contains(allowedCorpus, full) || strings.Contains(allowedCorpus, numStr) {
			continue
		}
		// Tech / battery / power / range / discount / sales units are always product claims.
		if containsAnySubstring(unit, "吨", "瓦", "W", "千瓦", "kW", "毫安", "mAh", "续航", "吸力", "防水", "折优惠", "元包邮", "万销量", "万单", "好评率") {
			return full
		}
		// Weight units (斤/公斤/kg): only flag when attributed to product load capacity or heavy 100+ jin / 50+ kg claims, never small drama props like "三十斤石头".
		if containsAnySubstring(unit, "斤", "公斤", "千克", "kg", "KG") {
			val, err := strconv.ParseFloat(numStr, 64)
			heavyNumeric := (err == nil && ((unit == "斤" && val >= 100) || (unit != "斤" && val >= 50))) || strings.ContainsAny(numStr, "百千万")
			hasLoadContext := containsAnySubstring(segmentText, productLoadContextKeywords...)
			if heavyNumeric || hasLoadContext {
				return full
			}
		}
	}
	return ""
}

func estimateDialogueSpokenRunes(dialogues []ViralStoryDialogue) int {
	total := 0
	for _, d := range dialogues {
		for _, r := range d.Line {
			if !strings.ContainsRune(" ，,。！？!?、；;：:“”\"'「」『』…—-()（）", r) {
				total++
			}
		}
	}
	return total
}

// pickBestStudioVoiceSample selects an expressive 12–30 rune dialogue quote for TTS/voice cloning
// so audio models (e.g. seed-audio-1.0) establish a stable character timbre instead of a tiny shout.
func pickBestStudioVoiceSample(quotes []string, current string) string {
	if len(quotes) == 0 {
		return current
	}
	if current != "" && slices.Contains(quotes, current) && utf8.RuneCountInString(current) >= 10 {
		return current
	}
	for _, q := range quotes {
		n := utf8.RuneCountInString(q)
		if n >= 12 && n <= 30 {
			return q
		}
	}
	best := quotes[0]
	bestLen := utf8.RuneCountInString(best)
	for _, q := range quotes[1:] {
		n := utf8.RuneCountInString(q)
		if n <= 38 && (bestLen > 38 || n > bestLen) {
			best = q
			bestLen = n
		}
	}
	return best
}

func formatStorySegmentRange(startSec, endSec int) string {
	return fmt.Sprintf("%02d-%02d秒", startSec, endSec)
}

// formatPlotFromSegments 生成符合第十、十四、二十二部分规范的清晰剧情文本，同时保持现有 parseStoryNote / studioRecoverDialogue 兼容。
func formatPlotFromSegments(segments []ViralStorySegment) (string, string) {
	if len(segments) == 0 {
		return "", ""
	}
	var b strings.Builder
	openingText := ""
	for i, seg := range segments {
		phase := strings.TrimSpace(seg.Phase)
		if phase == "" {
			if i == 0 {
				phase = "黄金开场"
			} else if i == len(segments)-1 {
				phase = "结局回收"
			} else {
				phase = "剧情推进"
			}
		}
		var segBody strings.Builder
		if act := strings.TrimSpace(seg.Action); act != "" {
			segBody.WriteString(act)
		}
		for _, d := range seg.Dialogues {
			line := strings.Trim(strings.TrimSpace(d.Line), "“”\"'「」『』 ")
			if line == "" {
				continue
			}
			speaker := strings.TrimSpace(d.Speaker)
			if segBody.Len() > 0 {
				segBody.WriteString("\n")
			}
			if speaker != "" {
				fmt.Fprintf(&segBody, "%s：“%s”", speaker, line)
			} else {
				fmt.Fprintf(&segBody, "“%s”", line)
			}
		}
		bodyStr := strings.TrimSpace(segBody.String())
		if i == 0 {
			openingText = bodyStr
		}
		if i > 0 {
			b.WriteString("\n\n")
		}
		fmt.Fprintf(&b, "%d–%d秒｜%s\n%s", seg.StartSec, seg.EndSec, phase, bodyStr)
	}
	return openingText, strings.TrimSpace(b.String())
}

// normalizeAndRepairStorySegments 规范化时间轴（首段 0-3秒，末段 targetSeconds，连续无断层）并清洗镜头术语。
func normalizeAndRepairStorySegments(raw []ViralStorySegment, targetSeconds int, selectedOpening *ViralOpeningCandidate, speechEnabled bool) []ViralStorySegment {
	if targetSeconds <= 0 {
		targetSeconds = 15
	}
	hookEnd := min(3, targetSeconds)
	cleaned := make([]ViralStorySegment, 0, len(raw))
	for _, seg := range raw {
		seg.Phase = viralStudioStoryText(seg.Phase, 28)
		seg.Action = stripStoryCameraJargon(viralStudioStoryText(seg.Action, 420))
		seg.ProductState = normalizeProductState(seg.ProductState)
		var dlgs []ViralStoryDialogue
		if speechEnabled {
			for _, d := range seg.Dialogues {
				sp := viralStudioStoryText(d.Speaker, 32)
				ln := strings.Trim(viralStudioStoryText(d.Line, 120), "“”\"'「」『』 ")
				if ln != "" {
					dlgs = append(dlgs, ViralStoryDialogue{Speaker: sp, Line: ln})
				}
			}
		}
		if seg.Action == "" && len(dlgs) == 0 {
			continue
		}
		seg.Dialogues = dlgs
		cleaned = append(cleaned, seg)
	}
	// Deduplicate adjacent segments where the LLM repeated essentially the same action tail (e.g., 32-40s & 40-45s copy-paste).
	if len(cleaned) > 2 {
		deduped := make([]ViralStorySegment, 0, len(cleaned))
		for i, seg := range cleaned {
			if i > 0 && len(seg.Dialogues) == 0 && storyActionSimilarity(deduped[len(deduped)-1].Action, seg.Action) >= 0.65 {
				if seg.EndSec > deduped[len(deduped)-1].EndSec {
					deduped[len(deduped)-1].EndSec = seg.EndSec
				}
				continue
			}
			deduped = append(deduped, seg)
		}
		cleaned = deduped
	}
	if len(cleaned) == 0 {
		opAction := "人物冲突瞬间爆发"
		var opDlgs []ViralStoryDialogue
		if selectedOpening != nil {
			opAction = firstNonEmpty(selectedOpening.Action, selectedOpening.FirstFrame, opAction)
			if speechEnabled && selectedOpening.Dialogue != "" {
				opDlgs = []ViralStoryDialogue{{Speaker: selectedOpening.Speaker, Line: selectedOpening.Dialogue}}
			}
		}
		cleaned = []ViralStorySegment{
			{StartSec: 0, EndSec: hookEnd, Phase: "黄金开场", Action: opAction, Dialogues: opDlgs, ProductState: ProductStateNotPresent},
			{StartSec: hookEnd, EndSec: targetSeconds, Phase: "反转与回收", Action: "人物使用商品化解阻碍并回收开场悬念", ProductState: ProductStateInUse},
		}
	}

	// Enforce timeline continuity: 0 -> hookEnd -> ... -> targetSeconds
	if len(cleaned) == 1 && targetSeconds > hookEnd {
		cleaned = []ViralStorySegment{
			{StartSec: 0, EndSec: hookEnd, Phase: "黄金开场", Action: cleaned[0].Action, Dialogues: cleaned[0].Dialogues, ProductState: cleaned[0].ProductState},
			{StartSec: hookEnd, EndSec: targetSeconds, Phase: "剧情发展与回收", Action: cleaned[0].Action, ProductState: ProductStateInUse},
		}
	}

	// Check if existing timestamps already form a valid contiguous timeline ending at targetSeconds with first beat == hookEnd.
	validTimeline := cleaned[0].StartSec == 0 && cleaned[0].EndSec == hookEnd && cleaned[len(cleaned)-1].EndSec == targetSeconds
	if validTimeline {
		cursor := 0
		for _, seg := range cleaned {
			if seg.StartSec != cursor || seg.EndSec <= seg.StartSec {
				validTimeline = false
				break
			}
			cursor = seg.EndSec
		}
	}
	if !validTimeline {
		cleaned[0].StartSec = 0
		cleaned[0].EndSec = hookEnd
		remCount := len(cleaned) - 1
		if remCount == 0 {
			cleaned[0].EndSec = targetSeconds
		} else {
			remSec := targetSeconds - hookEnd
			prev := hookEnd
			for j := 1; j <= remCount; j++ {
				end := hookEnd + remSec*j/remCount
				if end <= prev {
					end = prev + 1
				}
				maxAllowed := targetSeconds - (remCount - j)
				if end > maxAllowed {
					end = maxAllowed
				}
				if j == remCount {
					end = targetSeconds
				}
				cleaned[j].StartSec = prev
				cleaned[j].EndSec = end
				prev = end
			}
		}
	}

	// Enforce verbatim preservation of the user's confirmed Golden 3s opening in Segment 0!
	if selectedOpening != nil && len(cleaned) > 0 {
		if cleaned[0].Phase == "" {
			cleaned[0].Phase = "黄金开场"
		}
		if cleaned[0].Action == "" {
			cleaned[0].Action = firstNonEmpty(selectedOpening.Action, selectedOpening.FirstFrame)
		}
		if speechEnabled && strings.TrimSpace(selectedOpening.Dialogue) != "" {
			wantLine := strings.Trim(strings.TrimSpace(selectedOpening.Dialogue), "“”\"'「」『』 ")
			hasVerbatim := false
			for _, d := range cleaned[0].Dialogues {
				if strings.Contains(d.Line, wantLine) {
					hasVerbatim = true
					break
				}
			}
			if !hasVerbatim {
				speaker := firstNonEmpty(selectedOpening.Speaker, firstElement(selectedOpening.Characters))
				cleaned[0].Dialogues = []ViralStoryDialogue{{Speaker: speaker, Line: wantLine}}
			}
		}
		if selectedOpening.ProductEntryTiming != "early" && cleaned[0].ProductState == "" {
			cleaned[0].ProductState = ProductStateNotPresent
		}
	}
	return cleaned
}

func firstElement(items []string) string {
	if len(items) > 0 {
		return items[0]
	}
	return ""
}

// syncAssetsWithSegments 确保剧情里的发言角色和模型生成的角色/场景资产严格对齐，自动合并同一角色简称/别称，保留角色一致性和配音样句。
func syncAssetsWithSegments(out *viralStudioStory, segments []ViralStorySegment, rawAssets []viralStudioStoryAsset, speechEnabled bool) {
	canonSegs, cleanedAssets, _, rewroteSpeakers := canonicalizeStudioSegmentSpeakers(segments, rawAssets)
	segments = canonSegs
	if rewroteSpeakers && len(segments) > 0 {
		out.Segments = segments
		if strings.TrimSpace(out.Plot) != "" {
			out.Opening, out.Plot = formatPlotFromSegments(segments)
		}
	}
	speakerLines := map[string][]string{}
	var speakerOrder []string
	for _, seg := range segments {
		for _, d := range seg.Dialogues {
			sp := strings.TrimSpace(d.Speaker)
			ln := strings.TrimSpace(d.Line)
			if sp == "" || ln == "" {
				continue
			}
			if !slices.Contains(speakerOrder, sp) {
				speakerOrder = append(speakerOrder, sp)
			}
			speakerLines[sp] = append(speakerLines[sp], ln)
		}
	}
	byName := map[string]viralStudioStoryAsset{}
	var finalAssets []viralStudioStoryAsset
	for _, a := range cleanedAssets {
		a.Name = cleanStudioAssetName(a.Name)
		a.Kind = strings.ToLower(strings.TrimSpace(a.Kind))
		if a.Name == "" || (a.Kind != "character" && a.Kind != "scene") || byName[a.Name].Name != "" {
			continue
		}
		a.Description = viralStudioStoryText(a.Description, 480)
		a.Prompt = viralStudioStoryText(a.Prompt, 1800)
		if a.Prompt == "" && !a.VoiceOnly {
			a.Prompt = studioMissingVisual(a.Kind, a.Name, a.Description)
		}
		if a.Kind == "character" && speechEnabled {
			quotes := speakerLines[a.Name]
			a.VoiceGender = normalizeViralStudioVoiceGender(a.VoiceGender)
			a.VoicePrompt = viralStudioStoryText(a.VoicePrompt, 360)
			a.VoiceText = strings.Trim(viralStudioStoryText(a.VoiceText, 100), "“”\"'「」『』 ")
			if len(quotes) > 0 {
				a.VoiceText = pickBestStudioVoiceSample(quotes, a.VoiceText)
			}
			if len(quotes) == 0 {
				a.VoiceText, a.VoicePrompt, a.VoiceGender = "", "", ""
			}
		} else {
			a.VoiceText, a.VoicePrompt, a.VoiceGender = "", "", ""
		}
		byName[a.Name] = a
		finalAssets = append(finalAssets, a)
	}
	eraHint := inferStoryEraHint(finalAssets, segments)
	// Ensure every speaking character has a character asset entry.
	for _, sp := range speakerOrder {
		if _, ok := byName[sp]; ok || len(finalAssets) >= 8 {
			continue
		}
		voiceOnly := strings.Contains(sp, "旁白") || strings.Contains(sp, "画外音")
		desc := sp + "，贴合本剧时代与身份的角色造型"
		if !voiceOnly {
			eraPrefix := ""
			if eraHint != "" {
				eraPrefix = eraHint + "背景，"
			}
			desc = sp + "，" + eraPrefix + "贴合本剧时代与身份的写实真人角色造型，自然真实人体比例"
		}
		prompt := ""
		if !voiceOnly {
			prompt = studioMissingVisual("character", sp, desc)
		}
		var vText string
		if speechEnabled && len(speakerLines[sp]) > 0 {
			vText = speakerLines[sp][0]
		}
		finalAssets = append(finalAssets, viralStudioStoryAsset{
			Kind:        "character",
			Name:        sp,
			Description: desc,
			Prompt:      prompt,
			VoiceOnly:   voiceOnly,
			VoiceText:   vText,
			VoicePrompt: "贴合角色身份与当下冲突情绪的自然口语干声演绎，咬字清晰，停顿自然",
		})
	}
	if len(finalAssets) > 8 {
		finalAssets = finalAssets[:8]
	}
	// Prioritize up to 3 core speaking characters first, then core scene assets
	// (so scenes are never crowded out by extra characters), then remaining assets.
	var coreSpeakers, coreScenes, remaining []viralStudioStoryAsset
	coreSpeakerNames := speakerOrder
	if len(coreSpeakerNames) > 3 {
		coreSpeakerNames = coreSpeakerNames[:3]
	}
	for _, a := range finalAssets {
		switch {
		case a.Kind == "character" && slices.Contains(coreSpeakerNames, a.Name):
			coreSpeakers = append(coreSpeakers, a)
		case a.Kind == "scene":
			coreScenes = append(coreScenes, a)
		default:
			remaining = append(remaining, a)
		}
	}
	finalAssets = make([]viralStudioStoryAsset, 0, len(coreSpeakers)+len(coreScenes)+len(remaining))
	finalAssets = append(finalAssets, coreSpeakers...)
	finalAssets = append(finalAssets, coreScenes...)
	finalAssets = append(finalAssets, remaining...)
	for i := range finalAssets {
		finalAssets[i].ID = fmt.Sprintf("asset-%d", i+1)
	}
	out.Assets = finalAssets
}

const fullStoryGeneratorSystemPrompt = `你是一名资深抖音短剧编剧、商业剧情带货策划专家以及 AI 视频工作流编导。
你的任务是：**严格继承用户已经选定确认的「黄金三秒开场」**，围绕其核心悬念、人物关系与故事方向，创作一段具有独立短剧观看价值、强烈冲突与反转、且商品植入自然真实的完整带货剧情。

【黄金三秒继承硬约束（绝对不可违背）】
1. 第 1 段（0–3秒）必须 100% 保留用户选中开场的：
   - 第一句对白（原字保留，严禁同义改写、增删或替换！）
   - 核心开场动作与第一帧视觉事件
   - 人物身份与利益/情感关系
   - 核心悬念与主要故事方向
2. 完整剧情必须围绕开场抛出的悬念层层推进，并在结局完成漂亮回收。

【写剧情阶段 vs 分镜脚本阶段 严格边界】
1. 当前处于【写剧情阶段】：只写人物、事件、目标、阻碍、对白、动作结果、情绪变化和反转！
2. 【严禁在剧情动作中堆砌摄影与灯光废话】：绝对禁止输出“硬光打下浓重阴影”“胶片颗粒感拉满”“镜头缓慢推进”“镜头急推至”“圆形大灯反射冷光”“画面定格在”“景深虚化”等镜头语言或无剧情意义的环境/服装描写！
3. 人物对白必须：简短、自然、口语化、有生活感与潜台词、符合人物身份与时代世界观；避免解释观众已经看到的动作，避免角色变成电视购物推销员。每段对白字数必须能在该段秒数内按自然语速（每秒最多 3.2 个汉字）从容说完！

【商品自然植入铁律】
1. 必须遵循因果链：人物明确目标 → 遭遇阻碍/误会 → 产生真实需求 → 商品合理登场 → 人物真实操作商品 → 产生可观察的真实结果 → 完成目标或触发二次反转。
2. 关联度检验：如果删掉该商品或换成任意无关物件仍能以完全相同方式解决核心问题，说明植入失败，必须重设商品在破局中的不可替代作用！
3. 优先通过人物实际操作与可见结果体现 1–2 个真实卖点，大幅减少生硬口播。
4. 【真实性红线】：商品的外观、尺寸、重量、载重、续航、功率、材质、使用方法必须严格来自输入中的商品识别与用户确认事实！严禁自行编造“四百斤重担”“续航一百公里”“三秒见效”等未经核实的具体参数、价格、销量或疗效！
5. 【AI视频可执行性】：全片有台词的说话角色严格控制在 2–3 人（绝不超过 3 名不同说话人，与视频模型 3 条参考音色 1:1 绑定、杜绝串音；围观路人/群演只写动作和表情反应，严禁单独命名开口说台词）；每个角色的 dialogues.speaker 与 assets.name 必须逐字完全一致，严禁同一角色混用全称与简称（例如不能一边写“微服皇帝”一边写“皇帝”）；所有可见角色必须保持完全统一的画风媒介（默认全部为真人实拍写实摄影质感、自然真实人体比例，除非用户明确指定卡通/Q版/动漫/盲盒等风格）；同时必须保留 1 个核心固定主场景（最多 2 个场景）用于生成场景空镜参考图锁定全片空间与光线；每个时间段都必须保持核心角色与剧情活跃推进，严禁前半段演完结局、后半段变成无角色无对白的纯静物 B-roll 水时长；单段动作清晰可拍，不写百人群演、频繁换装或无法生成的物理动作。

【每段商品状态标记（productState）】
每个时间段必须如实标注商品在该段的状态：
- "NOT_PRESENT"：商品尚未登场（前中段铺垫冲突时完全允许且鼓励！硬性要求：凡标为 NOT_PRESENT 的时间段，action 和 dialogues 中严禁提及商品本名、品牌、配色，也严禁在画面中画同类假品/模糊仿品污染后续外观！若 0–3 秒开场本身就需要操作该商品展示错误用法，直接标为 "IN_USE" 或 "VISIBLE" 以锁定真实外观，绝不画假商品！）
- "VISIBLE"：商品已出现在场景中，但尚未实际操作
- "IN_USE"：人物或宠物正在真实操作/接触/使用商品
- "RESULT"：展示使用商品后产生的可见结果与人物反应
注意：全片必须至少有 1 个时间段处于 IN_USE（配合真实操作动作），不能全片都是 NOT_PRESENT！
只输出严格合法的 JSON，不含 Markdown 代码块。`

// reviewStructuredStudioStory 执行第十五部分的 10 维度 + 分段商品状态 + 品类差异化物理规则审核。
func (s *Service) reviewStructuredStudioStory(
	ctx context.Context,
	cfg ecommerceProviderConfig,
	projectID string,
	segments []ViralStorySegment,
	selectedOpening *ViralOpeningCandidate,
	insight ViralInsight,
	allowedFactCorpus string,
	controls viralProductRules,
	settings ViralStoryCreativeSettings,
	targetSeconds int,
	speechEnabled bool,
	childProduct bool,
	lockedBlueprints ...studioLockedBlueprint,
) (ViralStoryReviewResult, error) {
	var lockedBlueprint studioLockedBlueprint
	if len(lockedBlueprints) > 0 {
		lockedBlueprint = lockedBlueprints[0]
	}
	var issues []ViralStoryReviewIssue

	// 1. Deterministic fast checks (0ms, zero false positives):
	if len(segments) == 0 {
		return ViralStoryReviewResult{
			Passed: false,
			Issues: []ViralStoryReviewIssue{{Segment: "全片", SegmentIdx: 0, Type: "story_completeness", Severity: "error", Reason: "剧情片段为空", Suggestion: "重新生成完整剧情时间段"}},
		}, nil
	}

	// Opening consistency check (Dimension 9)
	if selectedOpening != nil {
		seg0 := segments[0]
		if speechEnabled && strings.TrimSpace(selectedOpening.Dialogue) != "" {
			want := strings.Trim(strings.TrimSpace(selectedOpening.Dialogue), "“”\"'「」『』 ")
			found := false
			for _, d := range seg0.Dialogues {
				if strings.Contains(d.Line, want) {
					found = true
					break
				}
			}
			if !found {
				issues = append(issues, ViralStoryReviewIssue{
					Segment:    formatStorySegmentRange(seg0.StartSec, seg0.EndSec),
					SegmentIdx: 0,
					Type:       "opening_consistency",
					Severity:   "error",
					Reason:     "首段第一句对白未原样保留用户选定的黄金三秒台词",
					Suggestion: fmt.Sprintf("在 0–3 秒原样保留已确认台词：“%s”", want),
				})
			}
		}
	}

	// Per-segment deterministic checks: product presence, fabricated specs, operation conflicts, speech duration budget, speaker cap, vehicle physics, weak marketing ending
	hasProductShowcase := false
	prodName := strings.TrimSpace(insight.Name)
	productLeakTerms := extractProductLeakTerms(insight)
	firstRevealIdx := len(segments)
	for i, seg := range segments {
		if seg.ProductState == ProductStateVisible || seg.ProductState == ProductStateInUse || seg.ProductState == ProductStateResult {
			firstRevealIdx = i
			break
		}
	}
	joinedInsight := strings.ToLower(insight.Name + " " + insight.Category + " " + insight.Identity + " " + strings.Join(insight.Features, " "))
	isVehicleProduct := containsAnySubstring(joinedInsight, "三轮车", "电动车", "电瓶车", "载货", "手推车", "推车")
	var uniqueSpeakers []string
	fourthSpeakerFirstSeg := -1
	for idx, seg := range segments {
		segLabel := formatStorySegmentRange(seg.StartSec, seg.EndSec)
		if seg.ProductState == ProductStateInUse || seg.ProductState == ProductStateResult || seg.ProductState == ProductStateVisible {
			if seg.ProductState == ProductStateInUse || seg.ProductState == ProductStateResult {
				hasProductShowcase = true
			}
		}
		var segText strings.Builder
		segText.WriteString(seg.Action)
		for _, d := range seg.Dialogues {
			segText.WriteString(" ")
			segText.WriteString(d.Line)
			if speechEnabled {
				sp := strings.TrimSpace(d.Speaker)
				if sp != "" && !slices.Contains(uniqueSpeakers, sp) {
					uniqueSpeakers = append(uniqueSpeakers, sp)
					if len(uniqueSpeakers) == 4 && fourthSpeakerFirstSeg < 0 {
						fourthSpeakerFirstSeg = idx
					}
				}
			}
		}
		combined := segText.String()

		// Early product exposure check when user explicitly asked for mid/late entry
		if idx == 0 && (settings.ProductEntryMode == "mid" || settings.ProductEntryMode == "late") {
			if seg.ProductState == ProductStateInUse || (prodName != "" && len([]rune(prodName)) >= 2 && strings.Contains(combined, prodName)) {
				issues = append(issues, ViralStoryReviewIssue{
					Segment:    segLabel,
					SegmentIdx: idx,
					Type:       "product_usage",
					Severity:   "error",
					Reason:     "用户已设定商品中后段介入，但 0–3 秒提前暴露或使用了商品",
					Suggestion: "将 0–3 秒聚焦于纯人物冲突与悬念，把商品登场延后至计划时间段",
				})
			}
		}

		// NOT_PRESENT noun ban: catch action text mentioning product name/noun before reveal
		// (video diffusion models render the full product immediately upon seeing its noun).
		if seg.ProductState == ProductStateNotPresent && (idx < firstRevealIdx || settings.ProductEntryMode == "mid" || settings.ProductEntryMode == "late") {
			openingText := ""
			if idx == 0 && selectedOpening != nil {
				openingText = selectedOpening.Title + " " + selectedOpening.FirstFrame + " " + selectedOpening.Action + " " + selectedOpening.Dialogue
			}
			for _, term := range productLeakTerms {
				if strings.Contains(seg.Action, term) && !strings.Contains(openingText, term) {
					issues = append(issues, ViralStoryReviewIssue{
						Segment:    segLabel,
						SegmentIdx: idx,
						Type:       "product_usage",
						Severity:   "error",
						Reason:     fmt.Sprintf("商品尚未登场阶段（NOT_PRESENT）在画面动作中提前出现了商品名称/外观词「%s」，会导致视频模型提前穿帮入画", term),
						Suggestion: "删除该段商品词，改为门后阴影、盖布遮挡或纯人物冲突悬念，待正式登场段再揭晓商品",
					})
					break
				}
			}
		}

		// Vehicle stunt physics check (Optimization 5)
		if isVehicleProduct {
			for _, stunt := range []string{"漂移", "轮胎冒烟", "冒出白烟", "冒出少许白烟", "甩尾", "腾空飞跃", "原地烧胎"} {
				if strings.Contains(combined, stunt) {
					issues = append(issues, ViralStoryReviewIssue{
						Segment:    segLabel,
						SegmentIdx: idx,
						Type:       "physical_interaction",
						Severity:   "error",
						Reason:     fmt.Sprintf("载货/日常车辆出现失真特技动作「%s」，易导致车架变形且违背真实物理", stunt),
						Suggestion: "改为车轮稳健抓地、双液压前叉平稳减震通过，删除漂移或轮胎冒烟等失真动作",
					})
					break
				}
			}
		}

		// Weak-marketing ending hard-sell slogan check (Optimization 5)
		if settings.MarketingIntensity == "weak" && len(seg.Dialogues) > 0 && idx >= max(0, len(segments)-2) {
			var dlgOnly strings.Builder
			for _, d := range seg.Dialogues {
				dlgOnly.WriteString(d.Line)
				dlgOnly.WriteString(" ")
			}
			dlgText := dlgOnly.String()
			for _, slogan := range []string{"专治各种不服", "专治不服", "点击小黄车", "点击下方链接", "赶紧下单", "闭眼入", "限时优惠", "买它", "抢购"} {
				if strings.Contains(dlgText, slogan) {
					issues = append(issues, ViralStoryReviewIssue{
						Segment:    segLabel,
						SegmentIdx: idx,
						Type:       "product_usage",
						Severity:   "error",
						Reason:     fmt.Sprintf("当前为「弱营销·重剧情」模式，结尾台词出现了硬广口号/推销话术「%s」", slogan),
						Suggestion: "删掉广告口号，改用符合人物身份与剧情反转的纯戏剧金句自然收尾",
					})
					break
				}
			}
		}

		// Fabricated numeric parameters check (Dimension 4)
		// Never flag user's already-confirmed Golden-3s opening text on Segment 0 or non-present drama prop lines.
		segAllowedCorpus := allowedFactCorpus
		if idx == 0 && selectedOpening != nil {
			segAllowedCorpus += "\n" + selectedOpening.Title + "\n" + selectedOpening.Action + "\n" + selectedOpening.Dialogue
		}
		if seg.ProductState != ProductStateNotPresent {
			if fab := detectFabricatedSpecs(combined, segAllowedCorpus); fab != "" {
				issues = append(issues, ViralStoryReviewIssue{
					Segment:    segLabel,
					SegmentIdx: idx,
					Type:       "product_authenticity",
					Severity:   "error",
					Reason:     fmt.Sprintf("包含未经商品素材或用户确认的参数/宣称「%s」", fab),
					Suggestion: fmt.Sprintf("删除无依据的具体数值「%s」，改为真实可见的使用动作与状态结果", fab),
				})
			}
		}

		// Operation sequence / direction conflict check (Dimension 5) — ONLY when product is actually present/used!
		if seg.ProductState != ProductStateNotPresent {
			if _, conflictMsg := controls.conflict(combined); conflictMsg != "" {
				issues = append(issues, ViralStoryReviewIssue{
					Segment:    segLabel,
					SegmentIdx: idx,
					Type:       "product_usage",
					Severity:   "error",
					Reason:     conflictMsg,
					Suggestion: "按已确认的商品操作顺序与方向修正该段动作描述",
				})
			}
		}

		// Dialogue speech rate check (Dimension 7)
		if speechEnabled && len(seg.Dialogues) > 0 {
			dur := max(1, seg.EndSec-seg.StartSec)
			runes := estimateDialogueSpokenRunes(seg.Dialogues)
			// Align Step 2 review cap closely with Step 4 timeline budget (3.2 ideal, 3.5 hard cap).
			hardCap := int(float64(dur)*3.5) + 2
			if idx == 0 {
				hardCap = min(hardCap, 18)
			}
			if runes > hardCap {
				issues = append(issues, ViralStoryReviewIssue{
					Segment:    segLabel,
					SegmentIdx: idx,
					Type:       "video_feasibility",
					Severity:   "error",
					Reason:     fmt.Sprintf("该段 %d 秒内安排了 %d 字对白，自然语速下无法说完", dur, runes),
					Suggestion: fmt.Sprintf("将该段对白精简至 %d 字以内的短句口语", dur*3),
				})
			}
		}

		// Child compliance check (Dimension 10)
		if childProduct {
			for _, bad := range []string{"老公不在", "姐姐今天不在", "性感", "擦边", "暧昧"} {
				if strings.Contains(combined, bad) {
					issues = append(issues, ViralStoryReviewIssue{
						Segment:    segLabel,
						SegmentIdx: idx,
						Type:       "content_compliance",
						Severity:   "error",
						Reason:     "儿童商品剧情中出现了不适宜的成人暧昧表达",
						Suggestion: "改为健康的家庭互动或童趣喜剧表达",
					})
					break
				}
			}
		}
	}

	if speechEnabled && len(uniqueSpeakers) > 3 && fourthSpeakerFirstSeg >= 0 {
		issues = append(issues, ViralStoryReviewIssue{
			Segment:    formatStorySegmentRange(segments[fourthSpeakerFirstSeg].StartSec, segments[fourthSpeakerFirstSeg].EndSec),
			SegmentIdx: fourthSpeakerFirstSeg,
			Type:       "video_feasibility",
			Severity:   "error",
			Reason:     fmt.Sprintf("全片出现 %d 个不同说话角色（%s），超过视频模型最多 3 条参考音色上限，会导致角色串音并挤占主场景图名额", len(uniqueSpeakers), strings.Join(uniqueSpeakers, "、")),
			Suggestion: "将多余配角的台词合并给核心 2–3 名主要角色，其余围观人物改为无台词的表情与动作反应",
		})
	}
	if !hasProductShowcase {
		lastIdx := max(0, len(segments)-2)
		issues = append(issues, ViralStoryReviewIssue{
			Segment:    formatStorySegmentRange(segments[lastIdx].StartSec, segments[lastIdx].EndSec),
			SegmentIdx: lastIdx,
			Type:       "product_usage",
			Severity:   "error",
			Reason:     "整段剧情缺少商品真实使用过程或可见使用结果展示",
			Suggestion: "在中后段破局节点补充人物实际操作商品并解决核心问题的动作（productState 设为 IN_USE）",
		})
	}

	// 2. Structured LLM 10-Dimension Semantic Review (state-aware + category-specific physics!)
	reviewCfg := studioFastConfig(cfg)
	reviewCfg.TextOutputTokens = 1800
	if reviewCfg.TextTimeout > 75*time.Second {
		reviewCfg.TextTimeout = 75 * time.Second
	}
	physRule := categoryPhysicalRules(insight)
	type indexedSegmentView struct {
		SegmentIdx int `json:"segmentIdx"`
		ViralStorySegment
	}
	indexed := make([]indexedSegmentView, 0, len(segments))
	for i, seg := range segments {
		indexed = append(indexed, indexedSegmentView{SegmentIdx: i, ViralStorySegment: seg})
	}
	reviewPayloadMap := map[string]any{
		"商品真实信息":        insight,
		"用户已确认黄金三秒开场":   selectedOpening,
		"目标时长秒":         targetSeconds,
		"商品介入方式":        settings.ProductEntryMode,
		"营销浓度":          settings.MarketingIntensity,
		"待审核分段剧情（0基索引）": indexed,
	}
	if lockedBlueprint.HasLocks {
		reviewPayloadMap["用户已锁定的模板与风格（必须严格吻合，严禁跑偏）"] = map[string]any{
			"锁定标签": lockedBlueprint.Labels,
		}
	}
	reviewPayload, _ := json.Marshal(reviewPayloadMap)

	scienceReviewExemption := ""
	if strings.Contains(lockedBlueprint.Summary, "科普带货") || strings.Contains(lockedBlueprint.Summary, "外星") {
		scienceReviewExemption = "\n【外星科普带货审核豁免】若本次锁定外星科普/科普带货，外星研究员出镜、缩微进入微观世界、巨型比例具象化道具与青色全息扫描框均属于合法科普拍法（非虚构商品物理功能），严禁误判为 physical_interaction 或 product_authenticity 错误；只拦截编造医疗疗效、虚假检测数值或篡改实物外观的硬伤！"
	}
	if strings.Contains(lockedBlueprint.Summary, "Hook与中后段露品调和") {
		scienceReviewExemption += "\n【Hook与中后段露品调和豁免】前3秒允许用剪影、遮挡轮廓、痛点现场或物理原声提前埋下该Hook节奏，不视为提前暴露商品硬伤；仅在正式登场前直接报出全称或完整展示商品正身时才拦截。"
	}
	reviewSystem := `你是严谨、客观、懂短剧带货也懂物理常识的独立剧情审核 Agent。
请从以下 10 个维度审核待审分段剧情：
1. golden_3s_hook（黄金三秒吸引力）
2. story_completeness（剧情完整性）
3. character_behavior（人物行为合理性）
4. product_authenticity（商品真实性：禁止编造尺寸/重量/载重/续航/功率/价格/销量/医疗疗效）
5. product_usage（商品使用方式合理性）
6. physical_interaction（物理交互合理性）
7. video_feasibility（AI视频生成可执行性）
8. suspense_payoff（开场悬念是否在后文/结尾得到合理解释与回收）
9. opening_consistency（首段是否保留了用户选定的开场核心动作与第一句原话对白）
10. content_compliance（内容合规性：禁止低俗色情、禁止未成年人暧昧、禁止危险驾驶/超载炫技；成年角色健康生活双关误会并合理解释属于合规创意，不得误判！）

【防止误判的最高审核铁律——必须按分段 productState 区分审查！】
- 当某段 productState 为 "NOT_PRESENT"（商品尚未登场）：**绝对禁止**检查该时间段的商品支撑、连接、接触、受力或使用动作！前中段完全不出现商品是短剧留人的正常手法，绝不算错误！
- 当某段 productState 为 "VISIBLE"（商品仅露出）：只检查商品外观与摆放位置在常理上是否成立，**不要求**该段必须发生操作动作！
- 当某段 productState 为 "IN_USE"（商品正在使用）：严格按下方的「当前商品品类专属物理规则」检查动作合理性，禁止用壁挂/刚性支架规则去套三轮车、毛绒玩具、护肤品或日常用品！
- 当某段 productState 为 "RESULT"（结果展示）：只检查结果是否符合商品真实能力，无虚构神效即可。

` + physRule + lockedBlueprint.ReviewRule + scienceReviewExemption + `

【严格区分 severity: "error" 与 "suggestion"】
- "error"（必须修复的硬伤，仅限）：编造商品未证实参数/神效、IN_USE 阶段违背实物结构的错误操作或真实悬空穿模/危险驾驶、篡改了用户选定的第一句对白、开场核心悬念到结尾完全没圆回、或违规低俗内容。
- "suggestion"（可优化的创作建议，绝不阻断通过）：台词还可更口语、冲突可更强、节奏可微调、广告感略重等主观润色意见。没有明确硬伤时严禁输出 "error"！

只输出严格 JSON：
{
  "totalScore": 88,
  "summary": "一句客观总评（45字内）",
  "issues": [
    {
      "segmentIdx": 3,
      "segment": "21-30秒",
      "type": "physical_interaction",
      "severity": "error 或 suggestion",
      "reason": "具体问题原因（45字内）",
      "suggestion": "针对该时间段可直接执行的修改动作（45字内）"
    }
  ]
}`

	var llmVerdict struct {
		TotalScore int                     `json:"totalScore"`
		Summary    string                  `json:"summary"`
		Issues     []ViralStoryReviewIssue `json:"issues"`
	}
	private := context.WithValue(ctx, ecommerceOutputDeltaKey{}, struct{}{})
	if err := s.callViralScriptPhase(private, reviewCfg, "story_10d_review", projectID, reviewSystem, string(reviewPayload), &llmVerdict); err == nil {
		for _, item := range llmVerdict.Issues {
			idx := item.SegmentIdx
			if idx < 0 || idx >= len(segments) {
				// Try matching by segment range text if model returned 1-based or slightly off index.
				idx = matchSegmentIndexByLabel(segments, item.Segment)
			}
			if idx >= 0 && idx < len(segments) {
				// Hard guard against false-positive physical/usage errors on NOT_PRESENT segments!
				if segments[idx].ProductState == ProductStateNotPresent &&
					(item.Type == "physical_interaction" || item.Type == "product_usage" ||
						containsAnySubstring(item.Reason, "支撑", "连接", "接触", "受力", "未出现商品", "缺少商品")) {
					continue
				}
				item.SegmentIdx = idx
				item.Segment = formatStorySegmentRange(segments[idx].StartSec, segments[idx].EndSec)
			}
			sev := strings.ToLower(strings.TrimSpace(item.Severity))
			if sev != "error" {
				sev = "suggestion"
			}
			item.Severity = sev
			item.Reason = viralStudioStoryText(item.Reason, 160)
			item.Suggestion = viralStudioStoryText(item.Suggestion, 160)
			if item.Reason == "" {
				continue
			}
			// Deduplicate against deterministic issues on the same segment & type.
			dup := slices.ContainsFunc(issues, func(existing ViralStoryReviewIssue) bool {
				return existing.SegmentIdx == item.SegmentIdx && existing.Type == item.Type && existing.Severity == item.Severity
			})
			if !dup {
				issues = append(issues, item)
			}
		}
	}

	hasError := slices.ContainsFunc(issues, func(it ViralStoryReviewIssue) bool {
		return it.Severity == "error"
	})
	score := llmVerdict.TotalScore
	if score <= 0 || score > 100 {
		if hasError {
			score = 72
		} else {
			score = 90
		}
	}
	summary := viralStudioStoryText(llmVerdict.Summary, 140)
	if summary == "" {
		if hasError {
			summary = "发现需修正的商品事实或交互问题，建议局部调整对应片段"
		} else {
			summary = "黄金三秒钩子清晰，冲突反转完整，商品使用方式真实合理"
		}
	}
	return ViralStoryReviewResult{
		Passed:     !hasError,
		TotalScore: score,
		Summary:    summary,
		Issues:     issues,
	}, nil
}

func matchSegmentIndexByLabel(segments []ViralStorySegment, label string) int {
	re := regexp.MustCompile(`(\d+)\s*[-–—~至]\s*(\d+)`)
	m := re.FindStringSubmatch(label)
	if len(m) >= 3 {
		st, _ := strconv.Atoi(m[1])
		en, _ := strconv.Atoi(m[2])
		for i, seg := range segments {
			if seg.StartSec == st || seg.EndSec == en {
				return i
			}
		}
	}
	return -1
}

// localRepairStudioStorySegments 局部修复存在 error 的时间段（必要时联动相邻段），绝不无故推翻整篇合格剧情！
func (s *Service) localRepairStudioStorySegments(
	ctx context.Context,
	cfg ecommerceProviderConfig,
	projectID string,
	segments []ViralStorySegment,
	errorIssues []ViralStoryReviewIssue,
	selectedOpening *ViralOpeningCandidate,
	insight ViralInsight,
	settings ViralStoryCreativeSettings,
	speechEnabled bool,
	extraInstruction string,
	lockedBlueprints ...studioLockedBlueprint,
) ([]ViralStorySegment, error) {
	var lockedBlueprint studioLockedBlueprint
	if len(lockedBlueprints) > 0 {
		lockedBlueprint = lockedBlueprints[0]
	}
	targetSet := map[int]bool{}
	var keepCoreSpeakers []string
	speakerCapRepair := false
	for _, iss := range errorIssues {
		if iss.SegmentIdx >= 0 && iss.SegmentIdx < len(segments) {
			targetSet[iss.SegmentIdx] = true
			// Include immediate successor when suspense_payoff or causal transition needs sync.
			if iss.Type == "suspense_payoff" {
				targetSet[len(segments)-1] = true
			}
			if iss.Type == "video_feasibility" && strings.Contains(iss.Reason, "参考音色上限") {
				speakerCapRepair = true
			}
		}
	}
	if speakerCapRepair {
		for idx, seg := range segments {
			for _, d := range seg.Dialogues {
				sp := strings.TrimSpace(d.Speaker)
				if sp == "" {
					continue
				}
				if len(keepCoreSpeakers) < 3 && !slices.Contains(keepCoreSpeakers, sp) {
					keepCoreSpeakers = append(keepCoreSpeakers, sp)
				}
				if !slices.Contains(keepCoreSpeakers, sp) {
					targetSet[idx] = true
				}
			}
		}
		if len(keepCoreSpeakers) > 0 {
			note := fmt.Sprintf("全片仅保留以下 3 名核心说话角色：%s；请将目标段落中其他配角的台词合并改由这 3 人之一说出，或改为无台词的围观动作反应。", strings.Join(keepCoreSpeakers, "、"))
			if extraInstruction != "" {
				extraInstruction += "；" + note
			} else {
				extraInstruction = note
			}
		}
	}
	if len(targetSet) == 0 {
		return segments, nil
	}
	var targetIndices []int
	for idx := range targetSet {
		targetIndices = append(targetIndices, idx)
	}
	slices.Sort(targetIndices)

	type indexedSegmentView struct {
		SegmentIdx int `json:"segmentIdx"`
		ViralStorySegment
	}
	indexed := make([]indexedSegmentView, 0, len(segments))
	for i, seg := range segments {
		indexed = append(indexed, indexedSegmentView{SegmentIdx: i, ViralStorySegment: seg})
	}
	repairCfg := studioFastConfig(cfg)
	repairCfg.TextOutputTokens = 2000
	payload, _ := json.Marshal(map[string]any{
		"商品真实信息（严禁超出此范围编造参数）":          insight,
		"用户已确认黄金三秒（0–3秒严禁篡改首句台词）":      selectedOpening,
		"当前完整分段剧情（含0基segmentIdx）":      indexed,
		"仅允许局部修改的目标段落索引（0基segmentIdx）": targetIndices,
		"待修复的具体问题清单":                   errorIssues,
		"额外修复要求":                       extraInstruction,
	})

	repairSystem := `你是短剧局部精修编导。当前完整剧情中只有个别时间段存在审核硬伤。
【局部修复铁律】
1. 只修改「仅允许局部修改的目标段落索引」对应的段落，其余合格段落严禁改动！
2. 如果索引 0 在修改列表中且存在用户已确认黄金三秒，必须 100% 保留用户确认的第一句原话对白与核心开场动作！
3. 保持被修改段落原有的 startSec 和 endSec 不变，确保与前后段落人物动作因果丝滑衔接。
4. 彻底删除未经证实的商品参数（如虚构载重斤数、续航、功率、价格、神效），补足符合该商品真实结构的自然操作动作，并确保对白字数在该段秒数内可自然说完（每秒≤3.2字），不含任何摄影机/胶片/硬光术语。
5. dialogues.speaker 必须沿用原剧情中的标准角色全名，严禁把同一角色改写成简称或别称（如“微服皇帝”不得简写成“皇帝”）。
只输出 JSON：
{
  "patchedSegments": [
    {
      "segmentIdx": 3,
      "phase": "阶段小标题",
      "action": "修正后的具体人物动作与可见结果",
      "dialogues": [{"speaker":"角色名","line":"简短口语台词"}],
      "productState": "NOT_PRESENT 或 VISIBLE 或 IN_USE 或 RESULT"
    }
  ]
}`

	var patchResp struct {
		PatchedSegments []struct {
			SegmentIdx   *int                 `json:"segmentIdx"`
			Segment      string               `json:"segment"`
			StartSec     int                  `json:"startSec"`
			EndSec       int                  `json:"endSec"`
			Phase        string               `json:"phase"`
			Action       string               `json:"action"`
			Dialogues    []ViralStoryDialogue `json:"dialogues"`
			ProductState string               `json:"productState"`
		} `json:"patchedSegments"`
	}
	if lockedBlueprint.HasLocks {
		repairSystem = lockedBlueprint.SystemRule + "\n\n" + repairSystem
	}
	private := context.WithValue(ctx, ecommerceOutputDeltaKey{}, struct{}{})
	if err := s.callViralScriptPhase(private, repairCfg, "story_local_repair", projectID, repairSystem, string(payload), &patchResp); err != nil {
		return segments, err
	}
	updated := slices.Clone(segments)
	for _, pSeg := range patchResp.PatchedSegments {
		idx := -1
		if pSeg.SegmentIdx != nil && *pSeg.SegmentIdx >= 0 && *pSeg.SegmentIdx < len(updated) && targetSet[*pSeg.SegmentIdx] {
			idx = *pSeg.SegmentIdx
		} else if mIdx := matchSegmentIndexByLabel(updated, pSeg.Segment); mIdx >= 0 && targetSet[mIdx] {
			idx = mIdx
		} else if pSeg.EndSec > pSeg.StartSec {
			for tIdx := range targetSet {
				if updated[tIdx].StartSec == pSeg.StartSec || updated[tIdx].EndSec == pSeg.EndSec {
					idx = tIdx
					break
				}
			}
		} else if pSeg.SegmentIdx != nil && *pSeg.SegmentIdx-1 >= 0 && *pSeg.SegmentIdx-1 < len(updated) && targetSet[*pSeg.SegmentIdx-1] {
			idx = *pSeg.SegmentIdx - 1
		} else if len(targetIndices) == 1 && len(patchResp.PatchedSegments) == 1 {
			idx = targetIndices[0]
		}
		if idx < 0 || idx >= len(updated) || !targetSet[idx] {
			continue
		}
		cur := updated[idx]
		if ph := viralStudioStoryText(pSeg.Phase, 28); ph != "" {
			cur.Phase = ph
		}
		if act := stripStoryCameraJargon(viralStudioStoryText(pSeg.Action, 420)); act != "" {
			cur.Action = act
		}
		cur.ProductState = normalizeProductState(pSeg.ProductState)
		if speechEnabled {
			var dlgs []ViralStoryDialogue
			for _, d := range pSeg.Dialogues {
				ln := strings.Trim(viralStudioStoryText(d.Line, 120), "“”\"'「」『』 ")
				if ln != "" {
					dlgs = append(dlgs, ViralStoryDialogue{Speaker: viralStudioStoryText(d.Speaker, 32), Line: ln})
				}
			}
			cur.Dialogues = dlgs
		} else {
			cur.Dialogues = nil
		}
		updated[idx] = cur
	}
	// Re-enforce verbatim Golden 3s dialogue on Segment 0!
	targetSec := updated[len(updated)-1].EndSec
	updated = normalizeAndRepairStorySegments(updated, targetSec, selectedOpening, speechEnabled)
	return updated, nil
}

// buildAllowedFactCorpus 汇总当前项目全部已证实事实文本，用于核验是否编造参数。
func buildAllowedFactCorpus(insight ViralInsight, analysis *VideoReplicationAnalysis, options *ViralPlanOptions, settings ViralStoryCreativeSettings) string {
	var parts []string
	rawIn, _ := json.Marshal(insight)
	parts = append(parts, string(rawIn), options.Supplement, settings.CustomRequirement)
	for k, v := range options.Answers {
		parts = append(parts, k, v)
	}
	if analysis != nil && analysis.Viral != nil {
		for _, m := range analysis.Viral.Materials {
			parts = append(parts, m.Description)
			if ed := options.Descriptions[m.ResourceID]; ed != "" {
				parts = append(parts, ed)
			}
		}
	}
	return strings.Join(parts, "\n")
}

// GenerateViralStoryFromOpening 基于用户明确选中的黄金三秒开场生成完整剧情，并执行多维审核与最多2次局部自动修复。
func (s *Service) GenerateViralStoryFromOpening(ctx context.Context, userID, projectID string, input ViralStoryGenerateInput) (*VideoReplicationProjectView, error) {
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
	if input.WebSearch != nil {
		p.Viral.WebSearch = *input.WebSearch
	}

	// Resolve & validate selected opening ownership + version!
	openingID := strings.TrimSpace(input.OpeningID)
	if openingID == "" {
		openingID = strings.TrimSpace(analysis.Viral.SelectedOpeningID)
	}
	if openingID == "" {
		return nil, BadAuthRequest("请先在三个黄金三秒方案中选择一个开场，再生成完整剧情")
	}
	var selectedOpening *ViralOpeningCandidate
	for i := range analysis.Viral.OpeningCandidates {
		if analysis.Viral.OpeningCandidates[i].ID == openingID {
			cp := analysis.Viral.OpeningCandidates[i]
			selectedOpening = &cp
			break
		}
	}
	if selectedOpening == nil && analysis.Viral.SelectedOpeningSnapshot != nil && analysis.Viral.SelectedOpeningSnapshot.ID == openingID {
		cp := *analysis.Viral.SelectedOpeningSnapshot
		selectedOpening = &cp
	}
	if selectedOpening == nil {
		return nil, BadAuthRequest("所选黄金三秒方案不属于当前项目或已失效，请重新选择开场")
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
	if settings.ProductEntryMode == "auto" {
		p.Viral.ProductEntryPace = ""
	} else {
		p.Viral.ProductEntryPace = settings.ProductEntryMode
	}

	source, blueprint, childProduct, err := s.buildOpeningGenerationSource(p, analysis, settings)
	if err != nil {
		return nil, err
	}
	insight := analysis.Viral.Insight
	if p.Viral.Insight != nil {
		insight = viralCleanInsight(*p.Viral.Insight)
	}
	insight = studioWritingInsight(insight, analysis.Viral.Insight)
	factCorpus := buildAllowedFactCorpus(insight, analysis, p.Viral, settings)

	// Explicit conflict check between user's selected opening and product facts / compliance!
	if err := checkOpeningConflict(*selectedOpening, insight, factCorpus, settings, childProduct); err != nil {
		return nil, err
	}

	// Optional web trend research reuse/fetch
	platform := viralTargetPlatform(p.Viral)
	var research *viralWebResearch
	if p.Viral.WebSearch {
		research = searchViralStudioTrendsWithStyle(ctx, p.Viral, insight.Category, platform, s.viralStudioSearchStyleHint(p), studioAudience(insight.Audience))
	}

	story, segments, reviewRes, genErr := s.generateAndReviewStoryWithSelectedOpening(
		ctx, userID, projectID, p, analysis, *selectedOpening, settings, insight, factCorpus, source, research, childProduct, "", nil, blueprint,
	)
	if genErr != nil {
		analysis.Viral.GenerationStatus = ViralGenerationStatusFailed
		analysis.Viral.LastFailedAction = "generate_script"
		_, _ = s.saveStudioProjectParamsAndAnalysis(project, p, *analysis)
		return nil, genErr
	}

	// Archive previous confirmed/generated story version for non-destructive recovery!
	if prev := analysis.Viral.StudioStory; prev != nil && prev.Plot != "" {
		analysis.Viral.StoryVersions = append(analysis.Viral.StoryVersions, *prev)
		if len(analysis.Viral.StoryVersions) > 8 {
			analysis.Viral.StoryVersions = analysis.Viral.StoryVersions[len(analysis.Viral.StoryVersions)-8:]
		}
	}

	analysis.Viral.CreativeSettings = &settings
	analysis.Viral.SelectedOpeningID = selectedOpening.ID
	snap := *selectedOpening
	analysis.Viral.SelectedOpeningSnapshot = &snap
	analysis.Viral.ScriptVersion++
	analysis.Viral.StudioStory = story
	analysis.Viral.ScriptSegments = segments
	analysis.Viral.ScriptReview = &reviewRes
	// Mark downstream storyboard as needing update for the new story version (without deleting old batches/assets!).
	analysis.Viral.ScriptReady = false
	if reviewRes.Passed {
		analysis.Viral.GenerationStatus = ViralGenerationStatusScriptReady
		analysis.Viral.LastFailedAction = ""
	} else {
		analysis.Viral.GenerationStatus = ViralGenerationStatusFailed
		analysis.Viral.LastFailedAction = "review_script"
	}

	p.Viral.Stage = "story"
	p.Viral.Confirmed = true
	p.Viral.StudioFlow = p.Workspace == "script"
	p.Viral.StudioStoryID = story.ID

	return s.saveStudioProjectParamsAndAnalysis(project, p, *analysis)
}

func (s *Service) generateAndReviewStoryWithSelectedOpening(
	ctx context.Context,
	userID, projectID string,
	p VideoReplicationParameters,
	analysis *VideoReplicationAnalysis,
	selectedOpening ViralOpeningCandidate,
	settings ViralStoryCreativeSettings,
	insight ViralInsight,
	factCorpus string,
	source map[string]any,
	research *viralWebResearch,
	childProduct bool,
	optimizationInstruction string,
	previousStory *viralStudioStory,
	lockedBlueprints ...studioLockedBlueprint,
) (*viralStudioStory, []ViralStorySegment, ViralStoryReviewResult, error) {
	var blueprint studioLockedBlueprint
	if len(lockedBlueprints) > 0 {
		blueprint = lockedBlueprints[0]
	} else {
		blueprint = s.buildStudioLockedBlueprint(p)
	}
	cfg, err := s.videoReplicationTextConfig(userID, false)
	if err != nil {
		return nil, nil, ViralStoryReviewResult{}, err
	}
	cfg = studioFastConfig(cfg)
	cfg.TextOutputTokens = 4800

	speechEnabled := p.GenerateAudio && !p.Viral.DisplayOnly
	source["用户已确认选中的黄金三秒开场（必须原样继承首句台词、开场动作、人物关系与核心悬念）"] = selectedOpening
	if len(analysis.Viral.StoryVersions) > 0 && previousStory == nil {
		var usedPlots []string
		for _, sv := range analysis.Viral.StoryVersions {
			usedPlots = append(usedPlots, fmt.Sprintf("《%s》：%s", sv.Title, videoReplicationClipRunes(sv.Plot, 100)))
		}
		source["历史已用剧情（避免重复中后段桥段）"] = usedPlots
	}
	if previousStory != nil && optimizationInstruction != "" {
		source["当前待优化的完整剧情原稿"] = map[string]any{
			"title":    previousStory.Title,
			"segments": previousStory.Segments,
			"plot":     previousStory.Plot,
		}
		source["本次专项优化指令（必须重点落实，同时保留黄金三秒首句与开场）"] = optimizationInstruction
	}
	if research != nil && research.Status == "found" {
		source["近期平台爆款公开参考（仅借节奏手法，禁抄台词禁造假数据）"] = research.Sources
	}

	productFacts := (*ProductFactProfile)(nil)
	if analysis != nil && analysis.Viral != nil {
		productFacts = analysis.Viral.ProductFacts
	}
	system := fullStoryGeneratorSystemPrompt + "\n" +
		studioAttractionCreativeGuide(settings, insight, childProduct, blueprint.HasLocks) + "\n" +
		studioDynamicPacingPlan(p.TargetSeconds, settings.ProductEntryMode) + "\n" +
		viralProductEntryModeInstruction(settings.ProductEntryMode, p.TargetSeconds) + "\n" +
		viralMarketingIntensityInstruction(settings.MarketingIntensity) + "\n" +
		categoryPhysicalRules(insight, productFacts)
	if blueprint.HasLocks {
		system = blueprint.SystemRule + "\n\n" + system
	}
	if p.Viral != nil && isScienceCommerceChoice(p.Viral.StudioChoices) {
		if focus := strings.TrimSpace(scienceCommerceFocus(p.Viral.StudioChoices, insight.Name, insight.Category)); focus != "" {
			system += "\n" + focus
		}
		system += alienScienceV4StoryHardRule
	}
	if p.TargetSeconds <= 65 && settings.MarketingIntensity != "weak" {
		system += "\n【30–60秒高效转化收尾】最后3–5秒必须保留清晰无遮挡的真实商品持有/展示画面与自然利益点收口，避免无商品空镜文艺淡出。"
	}
	system += douyinDirectPostEndingRule(settings.MarketingIntensity)
	if !speechEnabled {
		system += "\n当前为无口播模式，所有段落的 dialogues 数组必须为空，依靠极具张力的连续视觉动作完成冲突与反转。"
	}

	rawSource, _ := json.Marshal(source)
	prompt := string(rawSource) + fmt.Sprintf(`
请输出严格 JSON 对象，总时长严格覆盖 0 至 %d 秒：
{
  "title": "吸引人的短剧标题（不带书名号，10字内）",
  "timingPlan": {
    "trendInsights": "本剧采用的爆款短剧留存机制说明（不虚构播放量/完播率）",
    "golden3sStrategy": "0–3秒如何执行用户选定开场并立住核心悬念",
    "productEntryWindow": "商品正式登场的精确秒数窗口（如 15–21秒）",
    "productEntryReason": "为何在此节点切入最符合人物动机与留存转化"
  },
  "segments": [
    {
      "startSec": 0,
      "endSec": %d,
      "phase": "黄金开场",
      "action": "具体人物动作与戏剧事件（严禁写镜头推拉/硬光/胶片颗粒等摄影术语）",
      "dialogues": [{"speaker": %q, "line": %q}],
      "productState": "NOT_PRESENT 或 VISIBLE 或 IN_USE"
    }
  ],
  "assets": [
    {
      "kind": "character 或 scene",
      "name": "与剧情 dialogues.speaker 逐字完全一致的角色全名（严禁全称简称混用）或场景名",
      "description": "人物外貌体型服饰身份及统一画风媒介（默认真人实拍写实比例；或场景空间时代陈设）简明设定",
      "prompt": "角色白底全身正侧背三视图提示词（或场景无人物无文字空镜提示词）",
      "voiceOnly": false,
      "voiceText": "该角色在剧情中最有情绪的一句原台词",
      "voicePrompt": "年龄感、音色质感与情绪语速表演指导（仅干声，不含环境音效）",
      "voiceGender": "female 或 male"
    }
  ]
}`, p.TargetSeconds, min(3, p.TargetSeconds), firstNonEmpty(selectedOpening.Speaker, "主角"), selectedOpening.Dialogue)

	private := context.WithValue(ctx, ecommerceOutputDeltaKey{}, struct{}{})
	var draft struct {
		Title      string                  `json:"title"`
		TimingPlan *viralStudioTimingPlan  `json:"timingPlan"`
		Segments   []ViralStorySegment     `json:"segments"`
		Assets     []viralStudioStoryAsset `json:"assets"`
	}
	var lastCallErr error
	for attempt := 0; attempt < 2; attempt++ {
		lastCallErr = s.callViralScriptPhase(private, cfg, "story_from_opening", projectID, system, prompt, &draft)
		if lastCallErr == nil && len(draft.Segments) > 0 {
			break
		}
	}
	if lastCallErr != nil || len(draft.Segments) == 0 {
		return nil, nil, ViralStoryReviewResult{}, BadAuthRequest("完整剧情生成未完成，已选中的黄金三秒与创作设置均已保留，请重试")
	}

	segments := normalizeAndRepairStorySegments(draft.Segments, p.TargetSeconds, &selectedOpening, speechEnabled)
	segments, draft.Assets, _, _ = canonicalizeStudioSegmentSpeakers(segments, draft.Assets)
	controls := newViralProductRules(p.Viral, insight)

	// Run 10-Dimension Multi-State Review + up to 2 Bounded Local Segment Auto-Repairs!
	reviewRes, err := s.reviewStructuredStudioStory(ctx, cfg, projectID, segments, &selectedOpening, insight, factCorpus, controls, settings, p.TargetSeconds, speechEnabled, childProduct, blueprint)
	if err != nil {
		return nil, nil, ViralStoryReviewResult{}, err
	}
	if productFacts != nil && len(productFacts.ExcludedRawEnvs) > 0 {
		for idx, seg := range segments {
			for _, env := range productFacts.ExcludedRawEnvs {
				env = strings.TrimSpace(env)
				if len([]rune(env)) >= 3 && !strings.Contains(p.Viral.Supplement, env) && strings.Contains(seg.Action, env) {
					reviewRes.Issues = append(reviewRes.Issues, ViralStoryReviewIssue{
						Segment:    formatStorySegmentRange(seg.StartSec, seg.EndSec),
						SegmentIdx: idx,
						Type:       "physical_interaction",
						Severity:   "error",
						Reason:     fmt.Sprintf("剧情残留了参考素材原始拍摄环境「%s」", env),
						Suggestion: "替换为与新剧情风格匹配的原创场景，勿继承原素材桌面/电脑/杂物",
					})
					reviewRes.Passed = false
					break
				}
			}
		}
	}
	repairCount := 0
	for !reviewRes.Passed && repairCount < maxStoryAutoRepairs && ctx.Err() == nil {
		var errIssues []ViralStoryReviewIssue
		for _, iss := range reviewRes.Issues {
			if iss.Severity == "error" {
				errIssues = append(errIssues, iss)
			}
		}
		if len(errIssues) == 0 {
			reviewRes.Passed = true
			break
		}
		patched, repErr := s.localRepairStudioStorySegments(ctx, cfg, projectID, segments, errIssues, &selectedOpening, insight, settings, speechEnabled, "", blueprint)
		repairCount++
		if repErr != nil {
			break
		}
		segments = patched
		reviewRes, _ = s.reviewStructuredStudioStory(ctx, cfg, projectID, segments, &selectedOpening, insight, factCorpus, controls, settings, p.TargetSeconds, speechEnabled, childProduct, blueprint)
	}
	// After maxStoryAutoRepairs, downgrade subjective writing/pacing LLM nitpicks to non-blocking suggestions while keeping genuine factual/physical/compliance errors strict.
	if !reviewRes.Passed && repairCount >= maxStoryAutoRepairs {
		hasHardError := false
		for i := range reviewRes.Issues {
			if reviewRes.Issues[i].Severity != "error" {
				continue
			}
			switch reviewRes.Issues[i].Type {
			case "product_authenticity", "product_usage", "physical_interaction", "content_compliance", "opening_consistency", "story_completeness":
				hasHardError = true
			default:
				reviewRes.Issues[i].Severity = "suggestion"
			}
		}
		if !hasHardError {
			reviewRes.Passed = true
		}
	}
	reviewRes.AutoRepairCount = repairCount

	openingText, plotText := formatPlotFromSegments(segments)
	title := strings.Trim(viralStudioStoryText(draft.Title, 60), "《》\"'“” ")
	if title == "" {
		title = firstNonEmpty(selectedOpening.Title, "短剧带货剧本")
	}

	// Build TimingPlan if omitted or incomplete
	tp := draft.TimingPlan
	if tp == nil {
		tp = &viralStudioTimingPlan{}
	}
	if strings.TrimSpace(tp.Golden3sStrategy) == "" {
		tp.Golden3sStrategy = fmt.Sprintf("以「%s · %s」切入，保留核心台词制造悬念：%s", selectedOpening.Category, selectedOpening.HookType, selectedOpening.Suspense)
	}
	if strings.TrimSpace(tp.ProductEntryWindow) == "" {
		for _, seg := range segments {
			if seg.ProductState == ProductStateVisible || seg.ProductState == ProductStateInUse {
				tp.ProductEntryWindow = fmt.Sprintf("%d–%d秒（%s）", seg.StartSec, seg.EndSec, firstNonEmpty(seg.Phase, "商品破局点"))
				break
			}
		}
		if tp.ProductEntryWindow == "" {
			tp.ProductEntryWindow = fmt.Sprintf("%d–%d秒", max(3, p.TargetSeconds/3), max(6, p.TargetSeconds*2/3))
		}
	}
	if strings.TrimSpace(tp.ProductEntryReason) == "" {
		tp.ProductEntryReason = firstNonEmpty(selectedOpening.ProductEntry, "先建立人物冲突与悬念，再以商品真实操作完成局势反转")
	}

	out := viralStudioStory{
		ID:               newID(),
		Title:            title,
		Opening:          openingText,
		Plot:             plotText,
		TimingPlan:       tp,
		ProductEntryPace: normalizeViralProductEntryPace(p.Viral.ProductEntryPace),
		StoryRevision:    viralStudioStoryText(optimizationInstruction, 400),
		Seconds:          p.TargetSeconds,
		Choices:          p.Viral.StudioChoices,
		Format:           p.Viral.Format,
		DramaStyle:       p.Viral.DramaStyle,
		Supplement:       strings.TrimSpace(p.Viral.Supplement),
		Platform:         p.Viral.Platform,
		Language:         p.Viral.Language,
		DisplayOnly:      p.Viral.DisplayOnly,
		GenerateAudio:    p.GenerateAudio,
		ConfirmedAnswers: p.Viral.Answers,
		ConfirmedInsight: p.Viral.Insight,
		WebSearch:        p.Viral.WebSearch,
		WebResearch:      research,
		SelectedOpening:  &selectedOpening,
		CreativeSettings: &settings,
		Segments:         segments,
		Review:           &reviewRes,
	}
	syncAssetsWithSegments(&out, segments, draft.Assets, speechEnabled)
	// Bind visual/art/voice aesthetic style to Assets ONLY (never polluting story prose with camera jargon!).
	s.studioStyle(p).bind(out.Assets)
	ensureStudioCharacterStyleConsistency(p, out.Assets)
	normalizeViralStudioStory(&out, speechEnabled)
	return &out, segments, reviewRes, nil
}

var quickOptimizationDirectives = map[string]string{
	"strengthen_conflict":  "【加强冲突】保留当前已确认的 0–3 秒开场动作、首句台词、商品和核心人物关系，显著强化人物之间的利益对立、时间紧迫感或阻碍难度，让商品介入前的困局更有张力。",
	"add_twist":            "【增加反转】保留当前 0–3 秒开场与首句台词，在中前段埋入一处自然细节伏笔，并在商品解决问题后增加一次意料之外、情理之中的人物关系或结局反转，严禁无逻辑硬转。",
	"boost_payoff":         "【加强爽感】保留当前 0–3 秒开场与首句台词，加大前期质疑/压迫与后期用商品实力破局之间的反差跨度，让对手态度转变与主角扬眉吐气的情绪释放更解气。",
	"increase_tension":     "【增加情感张力】保留当前 0–3 秒开场与首句台词，深化人物之间的眼神互动、欲言又止的对白潜台词与情绪拉扯，让人物动机更抓人。",
	"reduce_ad_feel":       "【弱化广告感】保留当前 0–3 秒开场与首句台词，彻底删掉任何像说明书或导购推荐的台词，把商品价值 100% 转化为人物解决棘手问题时的自然实操动作与戏剧结果。",
	"enhance_product_demo": "【增强商品展示】保留当前 0–3 秒开场与首句台词，在商品使用的剧情段落中更细致地写出人物实际操作商品的关键步骤与肉眼可见的使用前后变化（严禁编造未证实参数）。",
	"polish_dialogue":      "【优化对白】保留 0–3 秒用户确认的第一句台词不变，将后续所有人物对白打磨得更简短、地道、口语化、有潜台词和生活烟火气，严格匹配各段自然语速时长。",
	"rewrite_keep_opening": "【重新写剧情（保留黄金三秒）】严格保留当前已确认的 0–3 秒开场动作与第一句对白，彻底换一套全新的中段危机升级路径、人物博弈过程与结局二次反转包袱。",
}

// OptimizeViralStory 执行第十七部分的完整剧情快捷优化操作，全部走真实生成与多维审核服务。
func (s *Service) OptimizeViralStory(ctx context.Context, userID, projectID string, input ViralStoryOptimizeInput) (*VideoReplicationProjectView, error) {
	project, p, analysis, _, err := s.loadReadyStudioStoryProject(userID, projectID)
	if err != nil {
		return nil, err
	}
	currentStory := analysis.Viral.StudioStory
	if currentStory == nil || currentStory.Plot == "" {
		return nil, BadAuthRequest("请先生成完整剧情，再执行快捷优化")
	}
	directive := quickOptimizationDirectives[strings.TrimSpace(input.Action)]
	customText := viralStudioStoryText(input.Instruction, 400)
	if directive == "" && customText == "" {
		return nil, BadAuthRequest("请选择一项优化方向或输入具体微调意见")
	}
	fullDirective := strings.TrimSpace(directive + " " + customText)

	settings := normalizeViralCreativeSettings(input.CreativeSettings, p.Viral.ProductEntryPace)
	if input.CreativeSettings == nil {
		if currentStory.CreativeSettings != nil {
			settings = normalizeViralCreativeSettings(currentStory.CreativeSettings, p.Viral.ProductEntryPace)
		} else if analysis.Viral.CreativeSettings != nil {
			settings = normalizeViralCreativeSettings(analysis.Viral.CreativeSettings, p.Viral.ProductEntryPace)
		}
	}
	p.Viral.CreativeSettings = &settings
	if p.Workspace == "script" && p.Viral != nil {
		p.Viral.Mode = "studio"
		p.Viral.StudioFlow = true
	}

	// Resolve locked Golden 3s opening from story or project snapshot (synthesize from beat 0 for legacy projects).
	var lockedOpening ViralOpeningCandidate
	if currentStory.SelectedOpening != nil {
		lockedOpening = *currentStory.SelectedOpening
	} else if analysis.Viral.SelectedOpeningSnapshot != nil {
		lockedOpening = *analysis.Viral.SelectedOpeningSnapshot
	} else {
		lockedOpening = ViralOpeningCandidate{
			ID:         "legacy_opening",
			Title:      currentStory.Title,
			Category:   viralAttractionLabel(settings.AttractionDirection),
			FirstFrame: videoReplicationClipRunes(currentStory.Opening, 120),
			Action:     videoReplicationClipRunes(currentStory.Opening, 200),
		}
	}

	source, blueprint, childProduct, err := s.buildOpeningGenerationSource(p, analysis, settings)
	if err != nil {
		return nil, err
	}
	insight := analysis.Viral.Insight
	if p.Viral.Insight != nil {
		insight = viralCleanInsight(*p.Viral.Insight)
	}
	insight = studioWritingInsight(insight, analysis.Viral.Insight)
	factCorpus := buildAllowedFactCorpus(insight, analysis, p.Viral, settings)

	var prevStoryArg *viralStudioStory
	if input.Action != "rewrite_keep_opening" {
		prevStoryArg = currentStory
	}

	story, segments, reviewRes, genErr := s.generateAndReviewStoryWithSelectedOpening(
		ctx, userID, projectID, p, analysis, lockedOpening, settings, insight, factCorpus, source, currentStory.WebResearch, childProduct, fullDirective, prevStoryArg, blueprint,
	)
	if genErr != nil {
		return nil, genErr
	}

	analysis.Viral.StoryVersions = append(analysis.Viral.StoryVersions, *currentStory)
	if len(analysis.Viral.StoryVersions) > 8 {
		analysis.Viral.StoryVersions = analysis.Viral.StoryVersions[len(analysis.Viral.StoryVersions)-8:]
	}
	analysis.Viral.ScriptVersion++
	analysis.Viral.StudioStory = story
	analysis.Viral.ScriptSegments = segments
	analysis.Viral.ScriptReview = &reviewRes
	analysis.Viral.ScriptReady = false
	if reviewRes.Passed {
		analysis.Viral.GenerationStatus = ViralGenerationStatusScriptReady
		analysis.Viral.LastFailedAction = ""
	} else {
		analysis.Viral.GenerationStatus = ViralGenerationStatusFailed
		analysis.Viral.LastFailedAction = "review_script"
	}

	p.Viral.StudioStoryID = story.ID
	p.Viral.Stage = "story"
	p.Viral.Confirmed = true
	return s.saveStudioProjectParamsAndAnalysis(project, p, *analysis)
}

// ReviewViralStoryEndpoint 对当前（含用户手动编辑后的）完整剧情重新运行 10 维度结构化审核。
func (s *Service) ReviewViralStoryEndpoint(ctx context.Context, userID, projectID string) (*VideoReplicationProjectView, error) {
	project, p, analysis, _, err := s.loadReadyStudioStoryProject(userID, projectID)
	if err != nil {
		return nil, err
	}
	story := analysis.Viral.StudioStory
	if story == nil || story.Plot == "" {
		return nil, BadAuthRequest("当前没有可审核的完整剧情")
	}
	cfg, err := s.videoReplicationTextConfig(userID, false)
	if err != nil {
		return nil, err
	}
	settings := normalizeViralCreativeSettings(analysis.Viral.CreativeSettings, p.Viral.ProductEntryPace)
	speechEnabled := p.GenerateAudio && !p.Viral.DisplayOnly
	segments := story.Segments
	if len(segments) == 0 {
		segments = parseSegmentsFromPlotText(story.Plot, story.Seconds)
	}
	insight := analysis.Viral.Insight
	if p.Viral.Insight != nil {
		insight = viralCleanInsight(*p.Viral.Insight)
	}
	insight = studioWritingInsight(insight, analysis.Viral.Insight)
	factCorpus := buildAllowedFactCorpus(insight, analysis, p.Viral, settings)
	childProduct := isChildOrBabyProduct(insight, p.Viral.Supplement+" "+settings.CustomRequirement)
	controls := newViralProductRules(p.Viral, insight)

	blueprint := s.buildStudioLockedBlueprint(p)
	reviewRes, err := s.reviewStructuredStudioStory(ctx, cfg, projectID, segments, story.SelectedOpening, insight, factCorpus, controls, settings, story.Seconds, speechEnabled, childProduct, blueprint)
	if err != nil {
		return nil, err
	}
	story.Segments = segments
	story.Review = &reviewRes
	analysis.Viral.ScriptSegments = segments
	analysis.Viral.ScriptReview = &reviewRes
	if reviewRes.Passed {
		analysis.Viral.GenerationStatus = ViralGenerationStatusScriptReady
		analysis.Viral.LastFailedAction = ""
	} else {
		analysis.Viral.GenerationStatus = ViralGenerationStatusFailed
		analysis.Viral.LastFailedAction = "review_script"
	}
	return s.saveStudioProjectParamsAndAnalysis(project, p, *analysis)
}

// RepairViralStorySegments 对当前剧情中仍存在问题的时间段执行定向局部重写与重新审核。
func (s *Service) RepairViralStorySegments(ctx context.Context, userID, projectID string, input ViralStoryRepairInput) (*VideoReplicationProjectView, error) {
	project, p, analysis, _, err := s.loadReadyStudioStoryProject(userID, projectID)
	if err != nil {
		return nil, err
	}
	story := analysis.Viral.StudioStory
	if story == nil || story.Plot == "" {
		return nil, BadAuthRequest("当前没有可修复的完整剧情")
	}
	cfg, err := s.videoReplicationTextConfig(userID, false)
	if err != nil {
		return nil, err
	}
	settings := normalizeViralCreativeSettings(analysis.Viral.CreativeSettings, p.Viral.ProductEntryPace)
	speechEnabled := p.GenerateAudio && !p.Viral.DisplayOnly
	segments := story.Segments
	if len(segments) == 0 {
		segments = parseSegmentsFromPlotText(story.Plot, story.Seconds)
	}
	var targetIssues []ViralStoryReviewIssue
	if story.Review != nil {
		for _, iss := range story.Review.Issues {
			if iss.Severity == "error" || slices.Contains(input.SegmentIndices, iss.SegmentIdx) {
				targetIssues = append(targetIssues, iss)
			}
		}
	}
	for _, idx := range input.SegmentIndices {
		if idx >= 0 && idx < len(segments) && !slices.ContainsFunc(targetIssues, func(i ViralStoryReviewIssue) bool { return i.SegmentIdx == idx }) {
			targetIssues = append(targetIssues, ViralStoryReviewIssue{
				SegmentIdx: idx,
				Segment:    formatStorySegmentRange(segments[idx].StartSec, segments[idx].EndSec),
				Type:       "user_requested_repair",
				Severity:   "error",
				Reason:     firstNonEmpty(viralStudioStoryText(input.Instruction, 160), "用户指定重新生成该问题片段"),
				Suggestion: firstNonEmpty(viralStudioStoryText(input.Instruction, 160), "修正该段动作、事实与对白衔接"),
			})
		}
	}
	if len(targetIssues) == 0 {
		return s.ReviewViralStoryEndpoint(ctx, userID, projectID)
	}

	insight := analysis.Viral.Insight
	if p.Viral.Insight != nil {
		insight = viralCleanInsight(*p.Viral.Insight)
	}
	insight = studioWritingInsight(insight, analysis.Viral.Insight)
	factCorpus := buildAllowedFactCorpus(insight, analysis, p.Viral, settings)
	childProduct := isChildOrBabyProduct(insight, p.Viral.Supplement+" "+settings.CustomRequirement)
	controls := newViralProductRules(p.Viral, insight)

	blueprint := s.buildStudioLockedBlueprint(p)
	patched, err := s.localRepairStudioStorySegments(ctx, cfg, projectID, segments, targetIssues, story.SelectedOpening, insight, settings, speechEnabled, viralStudioStoryText(input.Instruction, 240), blueprint)
	if err != nil {
		return nil, BadAuthRequest("局部修复未完成，原剧情已保留，请重试或手动编辑")
	}
	reviewRes, err := s.reviewStructuredStudioStory(ctx, cfg, projectID, patched, story.SelectedOpening, insight, factCorpus, controls, settings, story.Seconds, speechEnabled, childProduct, blueprint)
	if err != nil {
		return nil, err
	}
	reviewRes.AutoRepairCount = 1
	openingText, plotText := formatPlotFromSegments(patched)
	story.Opening = openingText
	story.Plot = plotText
	story.Segments = patched
	story.Review = &reviewRes
	syncAssetsWithSegments(story, patched, story.Assets, speechEnabled)
	s.studioStyle(p).bind(story.Assets)
	ensureStudioCharacterStyleConsistency(p, story.Assets)
	analysis.Viral.ScriptVersion++
	analysis.Viral.ScriptSegments = story.Segments
	analysis.Viral.ScriptReview = &reviewRes
	analysis.Viral.ScriptReady = false
	if reviewRes.Passed {
		analysis.Viral.GenerationStatus = ViralGenerationStatusScriptReady
		analysis.Viral.LastFailedAction = ""
	} else {
		analysis.Viral.GenerationStatus = ViralGenerationStatusFailed
		analysis.Viral.LastFailedAction = "review_script"
	}
	return s.saveStudioProjectParamsAndAnalysis(project, p, *analysis)
}

// ConfirmViralStory 确认完整剧情，标记 SCRIPT_CONFIRMED 并允许进入准备资产（仅真实内容合规红线硬拦截，其余主观审核意见支持用户人工确认放行，避免卡死工作流）。
func (s *Service) ConfirmViralStory(userID, projectID, storyID string) (*VideoReplicationProjectView, error) {
	project, p, analysis, _, err := s.loadReadyStudioStoryProject(userID, projectID)
	if err != nil {
		return nil, err
	}
	story := analysis.Viral.StudioStory
	if story == nil || (storyID != "" && story.ID != storyID) {
		return nil, BadAuthRequest("未找到待确认的完整剧情，请刷新重试")
	}
	if story.Review != nil && !story.Review.Passed {
		for _, iss := range story.Review.Issues {
			if iss.Severity == "error" && iss.Type == "content_compliance" {
				return nil, BadAuthRequest("当前剧情存在内容合规问题（" + iss.Reason + "），请先修改后再确认")
			}
		}
		// User explicitly confirmed the script: auto-deduplicate any repeated tail segment and convert craft warnings to non-blocking suggestions.
		speechEnabled := p.GenerateAudio && !p.Viral.DisplayOnly
		if len(story.Segments) > 0 {
			cleaned := normalizeAndRepairStorySegments(story.Segments, max(4, story.Seconds), story.SelectedOpening, speechEnabled)
			opText, plText := formatPlotFromSegments(cleaned)
			story.Segments = cleaned
			story.Opening = opText
			story.Plot = plText
			analysis.Viral.ScriptSegments = cleaned
		}
		for i := range story.Review.Issues {
			if story.Review.Issues[i].Severity == "error" {
				story.Review.Issues[i].Severity = "suggestion"
			}
		}
		story.Review.Passed = true
		analysis.Viral.ScriptReview = story.Review
	}
	analysis.Viral.GenerationStatus = ViralGenerationStatusScriptConfirmed
	analysis.Viral.LastFailedAction = ""
	p.Viral.StudioStoryID = story.ID
	p.Viral.Confirmed = true
	return s.saveStudioProjectParamsAndAnalysis(project, p, *analysis)
}

func storyActionSimilarity(a, b string) float64 {
	clean := func(s string) []rune {
		var out []rune
		for _, r := range s {
			if !strings.ContainsRune(" ，,。！？!?、；;：:“”\"'「」『』…—-()（）\n\r\t", r) {
				out = append(out, r)
			}
		}
		return out
	}
	ra, rb := clean(a), clean(b)
	if len(ra) < 8 || len(rb) < 8 {
		return 0
	}
	bigrams := func(rs []rune) map[string]bool {
		m := make(map[string]bool, len(rs))
		for i := 0; i+1 < len(rs); i++ {
			m[string(rs[i:i+2])] = true
		}
		return m
	}
	ma, mb := bigrams(ra), bigrams(rb)
	if len(ma) == 0 || len(mb) == 0 {
		return 0
	}
	inter := 0
	for k := range ma {
		if mb[k] {
			inter++
		}
	}
	smaller := min(len(ma), len(mb))
	return float64(inter) / float64(smaller)
}

var plotSegmentLineHeader = regexp.MustCompile(`^\s*(\d+)\s*[-–—~至]\s*(\d+)\s*秒(?:\s*[｜|·:：]\s*([^\n]+))?\s*$`)
var plotSegmentInlineHeader = regexp.MustCompile(`^\s*(\d+)\s*[-–—~至]\s*(\d+)\s*秒(?:\s*[｜|]\s*([^\s]+))?\s+([\s\S]+)$`)
var plotSpeakerDialogueLine = regexp.MustCompile(`^([^：:“”"'\s]{1,24})\s*[：:]\s*[“「"]([^”」"\n]+)[”」"]\s*$`)

// parseSegmentsFromPlotText 从纯文本剧情（包括用户手动编辑后的剧情或历史项目剧情）解析结构化时间段，保持完全双向同步！
func parseSegmentsFromPlotText(plot string, fallbackSeconds int) []ViralStorySegment {
	lines := strings.Split(strings.ReplaceAll(plot, "\r\n", "\n"), "\n")
	var segments []ViralStorySegment
	var current *ViralStorySegment
	flush := func() {
		if current != nil && (strings.TrimSpace(current.Action) != "" || len(current.Dialogues) > 0) {
			current.Action = strings.TrimSpace(current.Action)
			if current.ProductState == "" {
				current.ProductState = inferProductStateFromText(current.Phase + " " + current.Action)
			}
			segments = append(segments, *current)
		}
		current = nil
	}
	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		if m := plotSegmentLineHeader.FindStringSubmatch(line); len(m) >= 3 {
			flush()
			st, _ := strconv.Atoi(m[1])
			en, _ := strconv.Atoi(m[2])
			current = &ViralStorySegment{StartSec: st, EndSec: en, Phase: strings.TrimSpace(m[3])}
			continue
		}
		if m := plotSegmentInlineHeader.FindStringSubmatch(line); len(m) >= 5 {
			flush()
			st, _ := strconv.Atoi(m[1])
			en, _ := strconv.Atoi(m[2])
			phase := strings.TrimSpace(m[3])
			rest := strings.TrimSpace(m[4])
			current = &ViralStorySegment{StartSec: st, EndSec: en, Phase: phase, Action: rest}
			continue
		}
		if current == nil {
			current = &ViralStorySegment{StartSec: 0, EndSec: max(3, fallbackSeconds), Phase: "剧情正文"}
		}
		if dm := plotSpeakerDialogueLine.FindStringSubmatch(line); len(dm) >= 3 {
			current.Dialogues = append(current.Dialogues, ViralStoryDialogue{Speaker: strings.TrimSpace(dm[1]), Line: strings.TrimSpace(dm[2])})
		} else if strings.HasPrefix(line, "“") && strings.HasSuffix(line, "”") {
			current.Dialogues = append(current.Dialogues, ViralStoryDialogue{Line: strings.Trim(line, "“”")})
		} else {
			if current.Action != "" {
				current.Action += "\n"
			}
			current.Action += line
		}
	}
	flush()
	return segments
}

func inferProductStateFromText(text string) string {
	switch {
	case containsAnySubstring(text, "实际使用", "商品自然使用", "实操", "装入", "坐上", "驾驶", "涂抹", "打开", "操作"):
		return ProductStateInUse
	case containsAnySubstring(text, "商品登场", "停在", "出现在"):
		return ProductStateVisible
	case containsAnySubstring(text, "结局回收", "效果"):
		return ProductStateResult
	default:
		return ProductStateNotPresent
	}
}
