package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"yingce/backend/internal/ecommercecatalog"
	"yingce/backend/internal/model"
)

// A detail plan is written as three page ranges at the same time. Output
// tokens dominate the planning time, so three parallel calls that each write a
// third of the pages finish in roughly a third of the time. Every batch gets
// the same whole-set outline, so pages do not repeat each other.
const ecommercePlanningBatchCount = 3

// ecommerceDetailPageOutline is the fallback page role of each screen, for
// tasks without a drawn design variation (ecommerceDetailOutline). It keeps at
// least two close-ups, three goals, three compositions and four component
// types in nine pages, which the rhythm checks require.
var ecommerceDetailPageOutline = []string{
	"卖点总览｜首屏：品牌情绪双色大标题 + 完整新品站在主题台座 + 3–4 个图标卖点气泡与引线 + 底部标语（商品状态：完整新品正面展示）",
	"场景注释｜情感使用场景：与品类匹配的模特正在使用商品（母婴如宝宝双手抱奶瓶开心喝奶），全幅人物大图 + 一角大标题 + 2 个短标签（商品状态：日常使用中）",
	"细节放大窗｜核心细节：商品中景 + 1–2 个局部放大窗展示原图可见材质与工艺微距，每个放大窗配图标卖点卡片（商品状态：完整外观局部微距，不改结构不透视）",
	"图标组｜核心功能卖点：3–4 个功能图标卡（功能名 + 一句说明），商品采用原图可支撑的安全微侧视角（商品状态：完整新品微侧立体展示）",
	"场景注释｜多场景拼图：顶部大标题 + 3 宫格场景卡（如居家/外出/日常），每格配图标与短说明（商品状态：完整新品置入不同生活场景）",
	"双栏对照｜痛点对比：普通做法与本商品可见设计分栏对照，强对比色与对勾叉号图标（商品状态：完整商品自然姿态对照，不强行倒置或改造）",
	"细节放大窗｜工艺与结构细节：仅放大原图清晰可见的接缝、边缘、接口或表面纹理，逐项标注真实外观亮点（仅在用户上传拆解图时展示拆解）（商品状态：可见局部特写）",
	"场景注释｜另一真实使用场景：换环境、景别与人物动作（如外出携带或收纳摆放）（商品状态：收纳或日常摆放）",
	"规格卡｜产品信息收尾：上半部情感场景大图 + 大标题，下半部产品信息卡（仅列已确认的规格/材质/适用人群/核心特点）+ 底部标语（商品状态：完整新品收束）",
}

func ecommercePlanningOutline(count int) []string {
	outline := make([]string, count)
	for i := range outline {
		switch {
		case i == 0:
			outline[i] = ecommerceDetailPageOutline[0]
		case i == count-1 && count > 1:
			outline[i] = ecommerceDetailPageOutline[len(ecommerceDetailPageOutline)-1]
		default:
			outline[i] = ecommerceDetailPageOutline[1+(i-1)%(len(ecommerceDetailPageOutline)-2)]
		}
	}
	return outline
}

// ecommercePlanningBatchable selects ordinary detail plans: the model writes
// every page from the same direction, so the pages can be split by range.
// Long-image reference mode follows real screens and stays one call.
func ecommercePlanningBatchable(input canvasGenerationInput) (EcommerceDraft, bool) {
	var draft EcommerceDraft
	if intValue(input.Metadata["ecommerceResumeAfter"]) > 0 {
		return draft, false
	}
	if progressive, _ := input.Metadata["ecommerceProgressive"].(bool); progressive && input.StreamText {
		return draft, false
	}
	if input.Mode != "text" || input.AgentRequests != nil || metadataString(input.Metadata, "source") != "ecommerce-agent" || metadataString(input.Metadata, "stage") != "planning" || metadataString(input.Metadata, "ecommerceAgentAdapter") != "workbench-v1" {
		return draft, false
	}
	raw, _ := json.Marshal(input.Metadata["ecommerceDraft"])
	if json.Unmarshal(raw, &draft) != nil {
		return draft, false
	}
	return draft, draft.AutoPackage == nil && draft.ImageType == "detail" && draft.ReferenceMode != "detail" && draft.ReferenceMode != "layout" && draft.Count >= 6 && draft.Count <= 30
}

func ecommercePlanningBatchRanges(count int) [][2]int {
	ranges := make([][2]int, 0, ecommercePlanningBatchCount)
	start := 1
	for batch := 0; batch < ecommercePlanningBatchCount; batch++ {
		size := count / ecommercePlanningBatchCount
		if batch < count%ecommercePlanningBatchCount {
			size++
		}
		ranges = append(ranges, [2]int{start, start + size - 1})
		start += size
	}
	return ranges
}

// ecommercePlanningBatchPrompt asks one batch for its page range of the shared
// whole-set outline (one entry per page).
func ecommercePlanningBatchPrompt(prompt string, outline []string, span [2]int) string {
	count := len(outline)
	var b strings.Builder
	b.WriteString(prompt)
	fmt.Fprintf(&b, "\n\n【分批策划，优先于以上张数与 id 要求】整套共 %d 张，由三个并行任务按同一大纲分别撰写。本次只输出第 %d–%d 张：images 必须恰好 %d 项，id 依次为 image-%d 至 image-%d。productSummary、visualStrategy、confirmedFacts、uncertainFacts、qualityChecks 仍按整套撰写。只写本次负责的页面，不要重复大纲中其他页面的主题、标题和卖点。\n【整套页面大纲】\n", count, span[0], span[1], span[1]-span[0]+1, span[0], span[1])
	for i, page := range outline {
		marker := ""
		if i+1 >= span[0] && i+1 <= span[1] {
			marker = "（本次撰写）"
		}
		fmt.Fprintf(&b, "%d. %s%s\n", i+1, page, marker)
	}
	b.WriteString("本次每一页的 informationComponent 以大纲中对应的分类开头。")
	return b.String()
}

// runEcommercePlanningBatches runs the page ranges in parallel and merges them
// into one plan with the same JSON contract as a single call. A failed batch
// is retried once; the task fails only if a batch still cannot be parsed.
func runEcommercePlanningBatches(ctx context.Context, input canvasGenerationInput, draft EcommerceDraft) (map[string]interface{}, error) {
	ranges := ecommercePlanningBatchRanges(draft.Count)
	// All batches share the run's drawn outline, so their pages fit together.
	outline := ecommerceDetailOutline(input.Metadata, draft.Count)
	plans := make([]model.EcommercePlan, len(ranges))
	errs := make([]error, len(ranges))
	started := time.Now()
	var wg sync.WaitGroup
	for index, span := range ranges {
		wg.Add(1)
		go func() {
			defer wg.Done()
			batch := input
			batch.Prompt = ecommercePlanningBatchPrompt(input.Prompt, outline, span)
			// Parallel batches cannot share one live text draft.
			batch.StreamText, batch.OnTextDelta, batch.OnReasoningDelta = false, nil, nil
			want := span[1] - span[0] + 1
			for attempt := 0; attempt < 2; attempt++ {
				if ctx.Err() != nil {
					errs[index] = ctx.Err()
					return
				}
				result, err := runTextTask(ctx, batch)
				if err == nil {
					var plan model.EcommercePlan
					err = ecommerceParseJSON(stringValue(result["text"]), &plan)
					if err == nil && len(plan.Images) == draft.Count && want != draft.Count {
						// The model wrote the whole set; keep only this batch's pages.
						plan.Images = plan.Images[span[0]-1 : span[1]]
					}
					if err == nil && len(plan.Images) != want {
						err = fmt.Errorf("第 %d–%d 张只返回了 %d 张", span[0], span[1], len(plan.Images))
					}
					if err == nil {
						plans[index], errs[index] = plan, nil
						return
					}
				}
				errs[index] = err
				slog.Warn("ecommerce planning batch failed", "batch", index+1, "attempt", attempt+1, "error", err)
			}
		}()
	}
	wg.Wait()
	for index, err := range errs {
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil, err
			}
			return nil, BadAuthRequest(fmt.Sprintf("第 %d–%d 张的策划未完成：%v，请重新策划", ranges[index][0], ranges[index][1], err))
		}
	}
	merged := plans[0]
	merged.Images = nil
	checks := map[string]bool{}
	merged.QualityChecks = nil
	for _, plan := range plans {
		merged.Images = append(merged.Images, plan.Images...)
		for _, check := range plan.QualityChecks {
			if check = strings.TrimSpace(check); check != "" && !checks[check] {
				checks[check] = true
				merged.QualityChecks = append(merged.QualityChecks, check)
			}
		}
	}
	for i := range merged.Images {
		merged.Images[i].ID = fmt.Sprintf("image-%d", i+1)
	}
	if merged.ConfirmedFacts == nil {
		merged.ConfirmedFacts = []string{}
	}
	if merged.UncertainFacts == nil {
		merged.UncertainFacts = []string{}
	}
	raw, err := json.Marshal(merged)
	if err != nil {
		return nil, err
	}
	slog.Info("ecommerce planning batches merged", "pages", len(merged.Images), "batches", len(ranges), "ms", time.Since(started).Milliseconds())
	return map[string]interface{}{"mode": "text", "text": string(raw)}, nil
}

// ecommerceReferencePlanningBatchable selects locked reference detail plans
// with 6..20 screens. Reference detail mode never streams partial images
// (ecommerce_execution.go skips advanceStreamedEcommerceImages when
// DetailScreenCount != nil), so splitting across 3 parallel calls strictly
// reduces wall-clock latency without losing progressive submission.
func ecommerceReferencePlanningBatchable(input canvasGenerationInput) (EcommerceDraft, bool) {
	var draft EcommerceDraft
	if intValue(input.Metadata["ecommerceResumeAfter"]) > 0 {
		return draft, false
	}
	if input.Mode != "text" || input.AgentRequests != nil || metadataString(input.Metadata, "source") != "ecommerce-agent" || metadataString(input.Metadata, "stage") != "planning" || metadataString(input.Metadata, "ecommerceAgentAdapter") != "workbench-v1" {
		return draft, false
	}
	raw, _ := json.Marshal(input.Metadata["ecommerceDraft"])
	if json.Unmarshal(raw, &draft) != nil {
		return draft, false
	}
	return draft, draft.AutoPackage != nil && draft.AutoPackage.ReferenceTaskID != "" && len(draft.AutoPackage.Slots) >= 6 && len(draft.AutoPackage.Slots) <= 20
}

func runEcommerceReferencePlanningBatches(ctx context.Context, input canvasGenerationInput, draft EcommerceDraft) (map[string]interface{}, error) {
	total := len(draft.AutoPackage.Slots)
	ranges := ecommercePlanningBatchRanges(total)
	knowledge := metadataString(input.Metadata, "ecommerceReferenceKnowledge")
	plans := make([]model.EcommercePlan, len(ranges))
	errs := make([]error, len(ranges))
	started := time.Now()
	var wg sync.WaitGroup
	for index, span := range ranges {
		wg.Add(1)
		go func(index int, span [2]int) {
			defer wg.Done()
			batch := input
			want := span[1] - span[0] + 1
			batch.Prompt = formatReferenceDetailPlanningPrompt(knowledge, draft, &span, len(ranges))
			limit := 2000 + want*1500
			if batch.Config.CapabilityConfig != nil && batch.Config.CapabilityConfig.Text != nil && batch.Config.CapabilityConfig.Text.MaxOutputTokens > 0 && limit > batch.Config.CapabilityConfig.Text.MaxOutputTokens {
				limit = batch.Config.CapabilityConfig.Text.MaxOutputTokens
			}
			batch.MaxOutputTokens = limit
			batch.TextOptions.MaxOutputTokens = limit
			batch.TextOptions.ThinkingLevel = ThinkingLevelOff
			batch.StreamText, batch.OnTextDelta, batch.OnReasoningDelta = false, nil, nil
			for attempt := 0; attempt < 2; attempt++ {
				if ctx.Err() != nil {
					errs[index] = ctx.Err()
					return
				}
				result, err := runTextTask(ctx, batch)
				if err == nil {
					var plan model.EcommercePlan
					err = ecommerceParseJSON(stringValue(result["text"]), &plan)
					if err == nil && len(plan.Images) == total && want != total {
						plan.Images = plan.Images[span[0]-1 : span[1]]
					}
					if err == nil && len(plan.Images) != want {
						err = fmt.Errorf("第 %d–%d 屏只返回了 %d 屏", span[0], span[1], len(plan.Images))
					}
					if err == nil {
						plans[index], errs[index] = plan, nil
						return
					}
				}
				errs[index] = err
				slog.Warn("ecommerce reference planning batch failed", "batch", index+1, "attempt", attempt+1, "error", err)
			}
		}(index, span)
	}
	wg.Wait()
	for index, err := range errs {
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil, err
			}
			return nil, BadAuthRequest(fmt.Sprintf("第 %d–%d 屏的策划未完成：%v，请重新策划", ranges[index][0], ranges[index][1], err))
		}
	}
	merged := model.EcommercePlan{
		ConfirmedFacts: []string{},
		UncertainFacts: []string{},
		QualityChecks:  []string{},
	}
	confirmedSeen := map[string]bool{}
	uncertainSeen := map[string]bool{}
	checksSeen := map[string]bool{}
	appendUnique := func(dst *[]string, seen map[string]bool, items []string) {
		for _, item := range items {
			if item = strings.TrimSpace(item); item != "" && !seen[item] {
				seen[item] = true
				*dst = append(*dst, item)
			}
		}
	}
	for _, plan := range plans {
		if merged.ProductSummary == "" && strings.TrimSpace(plan.ProductSummary) != "" {
			merged.ProductSummary = strings.TrimSpace(plan.ProductSummary)
		}
		merged.Images = append(merged.Images, plan.Images...)
		appendUnique(&merged.ConfirmedFacts, confirmedSeen, plan.ConfirmedFacts)
		appendUnique(&merged.UncertainFacts, uncertainSeen, plan.UncertainFacts)
		appendUnique(&merged.QualityChecks, checksSeen, plan.QualityChecks)
	}
	for i := range merged.Images {
		merged.Images[i].ID = fmt.Sprintf("image-%d", i+1)
	}
	raw, err := json.Marshal(merged)
	if err != nil {
		return nil, err
	}
	slog.Info("ecommerce reference planning batches merged", "pages", len(merged.Images), "batches", len(ranges), "ms", time.Since(started).Milliseconds())
	return map[string]interface{}{"mode": "text", "text": string(raw)}, nil
}

// ecommerceFreeDetailPlanningBatchable selects free-detail package plans with
// 6..20 screens. Free detail v2 never streams partial images before whole-set
// validation, so splitting into Phase A (compact global blueprint) + 3 parallel
// Phase B writers cuts wall-clock planning time from minutes to ~25-40 seconds.
func ecommerceFreeDetailPlanningBatchable(input canvasGenerationInput) (EcommerceDraft, bool) {
	var draft EcommerceDraft
	if intValue(input.Metadata["ecommerceResumeAfter"]) > 0 {
		return draft, false
	}
	if input.Mode != "text" || input.AgentRequests != nil || metadataString(input.Metadata, "source") != "ecommerce-agent" || metadataString(input.Metadata, "stage") != "planning" || metadataString(input.Metadata, "ecommerceAgentAdapter") != "workbench-v1" {
		return draft, false
	}
	raw, _ := json.Marshal(input.Metadata["ecommerceDraft"])
	if json.Unmarshal(raw, &draft) != nil {
		return draft, false
	}
	return draft, ecommerceFreeDetail(draft) && draft.AutoPackage != nil && draft.AutoPackage.ReferenceTaskID == "" && len(draft.AutoPackage.Slots) >= 6 && len(draft.AutoPackage.Slots) <= 20
}

type freeDetailBlueprintItem struct {
	ID                    string `json:"id"`
	Role                  string `json:"role"`
	ProductView           string `json:"productView"`
	Camera                string `json:"camera"`
	Layout                string `json:"layout"`
	Subject               string `json:"subject"`
	HumanFraming          string `json:"humanFraming"`
	Focus                 string `json:"focus"`
	ProductState          string `json:"productState"`
	BuyerQuestion         string `json:"buyerQuestion"`
	Question              string `json:"question,omitempty"`
	Theme                 string `json:"theme"`
	BottomJoin            string `json:"bottomJoin"`
	InfoComponentCategory string `json:"infoComponentCategory"`
}

type freeDetailBlueprintPlan struct {
	ProductSummary  string                    `json:"productSummary"`
	ConfirmedFacts  []string                  `json:"confirmedFacts"`
	UncertainFacts  []string                  `json:"uncertainFacts"`
	DesignDirection string                    `json:"designDirection"`
	VisualStrategy  string                    `json:"visualStrategy"`
	QualityChecks   []string                  `json:"qualityChecks"`
	Blueprint       []freeDetailBlueprintItem `json:"blueprint"`
	Screens         []freeDetailBlueprintItem `json:"screens"`
}

var freeDetailInfoComponentRe = regexp.MustCompile(`^(卖点总览|标题导语|细节放大窗|场景注释|侧栏目录|规格卡|步骤编号|双栏对照|图标组|买家实拍拼贴|买家分享|实拍拼贴|留白收束|无文字陈列)[｜|:：].{8,}`)

func freeDetailBatchTokenLimit(input canvasGenerationInput, want int) int {
	limit := want
	if input.Config.CapabilityConfig != nil && input.Config.CapabilityConfig.Text != nil && input.Config.CapabilityConfig.Text.MaxOutputTokens > 0 && limit > input.Config.CapabilityConfig.Text.MaxOutputTokens {
		limit = input.Config.CapabilityConfig.Text.MaxOutputTokens
	}
	return limit
}

func freeDetailPlanningBatchRanges(total int) [][2]int {
	batchCount := 3
	if total >= 15 {
		batchCount = 7
	} else if total >= 13 {
		batchCount = 6
	} else {
		batchCount = (total + 1) / 2
		if batchCount < 3 {
			batchCount = 3
		}
		if batchCount > 6 {
			batchCount = 6
		}
	}
	if batchCount > total {
		batchCount = total
	}
	ranges := make([][2]int, 0, batchCount)
	start := 1
	for batch := 0; batch < batchCount; batch++ {
		size := total / batchCount
		if batch < total%batchCount {
			size++
		}
		ranges = append(ranges, [2]int{start, start + size - 1})
		start += size
	}
	return ranges
}

func canonicalFreeDetailRole(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "hook", "intro", "hero", "opening", "cover":
		return "hook"
	case "benefit", "feature", "selling", "value", "function":
		return "benefit"
	case "scene", "usage", "lifestyle", "story", "environment":
		return "scene"
	case "detail", "closeup", "close-up", "macro", "spec", "specs", "craft":
		return "detail"
	case "decision", "compare", "comparison", "trust", "summary", "info":
		return "decision"
	case "closing", "end", "outro", "ending", "close":
		return "closing"
	default:
		return "benefit"
	}
}

func canonicalFreeDetailView(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "whole", "full", "product", "full-product":
		return "whole"
	case "detail", "closeup", "close-up", "macro", "zoom", "crop":
		return "detail"
	case "supporting", "scene", "context", "side", "secondary":
		return "supporting"
	case "none", "absent", "no-product", "empty":
		return "none"
	default:
		return ""
	}
}

func canonicalFreeDetailCamera(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "front":
		return "front"
	case "three-quarter", "side", "angle", "45-degree", "45deg", "three_quarter":
		return "three-quarter"
	case "overhead", "top", "top-down", "flat-lay", "flatlay":
		return "overhead"
	case "low", "low-angle":
		return "low"
	case "eye-level", "eye_level", "normal", "level":
		return "eye-level"
	case "macro", "closeup", "close-up", "detail":
		return "macro"
	default:
		return "eye-level"
	}
}

func canonicalFreeDetailLayout(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "editorial", "hero", "magazine":
		return "editorial"
	case "split", "dual-column", "two-column", "comparison", "compare", "double-column":
		return "split"
	case "side-caption", "side_caption", "aside":
		return "side-caption"
	case "full-scene", "full_scene", "scene", "lifestyle":
		return "full-scene"
	case "detail-window", "detail_window", "closeup", "close-up", "macro", "zoom":
		return "detail-window"
	case "steps", "step", "process", "sequence":
		return "steps"
	case "information", "info", "spec", "specs", "table", "card":
		return "information"
	case "collage", "grid", "gallery", "mosaic":
		return "collage"
	case "quiet-close", "quiet_close", "close", "closing", "ending":
		return "quiet-close"
	default:
		return "split"
	}
}

func canonicalFreeDetailSubject(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "product":
		return "product"
	case "person", "human", "model", "people", "user":
		return "person"
	case "pet", "animal", "dog", "cat":
		return "pet"
	case "environment", "scene", "background", "lifestyle":
		return "environment"
	case "information", "text", "spec", "info", "card":
		return "information"
	default:
		return "product"
	}
}

func canonicalFreeDetailHumanFraming(v, subject string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "none", "hands", "portrait", "half-body", "full-body":
		out := strings.ToLower(strings.TrimSpace(v))
		if subject == "person" && out == "none" {
			return "half-body"
		}
		return out
	default:
		if subject == "person" {
			return "half-body"
		}
		return "none"
	}
}

func freeDetailInfoCategoryFor(role, layout string) string {
	switch layout {
	case "collage":
		return "买家实拍拼贴"
	case "detail-window":
		return "细节放大窗"
	case "steps":
		return "步骤编号"
	case "information":
		return "规格卡"
	case "quiet-close":
		return "留白收束"
	case "full-scene":
		return "场景注释"
	case "split":
		if role == "decision" {
			return "双栏对照"
		}
		return "标题导语"
	case "editorial":
		if role == "hook" {
			return "卖点总览"
		}
		return "标题导语"
	default:
		return "标题导语"
	}
}

func normalizeFreeDetailBlueprint(draft EcommerceDraft, bp *freeDetailBlueprintPlan, total int) {
	if len(bp.Blueprint) == 0 && len(bp.Screens) > 0 {
		bp.Blueprint = bp.Screens
	}
	if len(bp.Blueprint) > total {
		bp.Blueprint = bp.Blueprint[:total]
	}
	for len(bp.Blueprint) < total {
		bp.Blueprint = append(bp.Blueprint, freeDetailBlueprintItem{})
	}
	if len([]rune(strings.TrimSpace(bp.DesignDirection))) < 12 {
		bp.DesignDirection = fmt.Sprintf("围绕%s的真实外观与使用情境构建详情页，按购买决策顺序从识别、细节、体验自然递进。", defaultString(strings.TrimSpace(draft.ProductName), "本商品"))
	}
	if strings.TrimSpace(bp.VisualStrategy) == "" {
		bp.VisualStrategy = "柔和浅中性底色搭配商品原色点缀，现代无衬线字体层次清晰，自然柔光大留白网格贯穿全页。"
	}
	if bp.ConfirmedFacts == nil {
		bp.ConfirmedFacts = []string{}
	}
	if bp.UncertainFacts == nil {
		bp.UncertainFacts = []string{}
	}
	if bp.QualityChecks == nil {
		bp.QualityChecks = []string{}
	}

	middleRoles := []string{"detail", "benefit", "scene", "detail", "benefit", "scene", "decision"}
	diverseLayouts := []string{"editorial", "detail-window", "split", "full-scene", "side-caption", "steps", "information", "collage", "quiet-close"}
	diverseCameras := []string{"front", "macro", "three-quarter", "eye-level", "overhead", "low"}

	for i := 0; i < total; i++ {
		item := &bp.Blueprint[i]
		item.ID = fmt.Sprintf("image-%d", i+1)
		if strings.TrimSpace(item.BuyerQuestion) == "" && strings.TrimSpace(item.Question) != "" {
			item.BuyerQuestion = strings.TrimSpace(item.Question)
		}
		if i == 0 {
			item.Role = "hook"
		} else if i == total-1 && total > 1 {
			item.Role = "closing"
		} else if strings.TrimSpace(item.Role) == "" {
			item.Role = middleRoles[(i-1)%len(middleRoles)]
		} else {
			item.Role = canonicalFreeDetailRole(item.Role)
		}

		item.ProductView = canonicalFreeDetailView(item.ProductView)
		if item.ProductView == "" {
			switch {
			case i == 0:
				item.ProductView = "whole"
			case item.Role == "detail":
				item.ProductView = "detail"
			case item.Role == "scene":
				item.ProductView = "supporting"
			default:
				item.ProductView = "supporting"
			}
		}
		item.Theme = strings.TrimSpace(item.Theme)
		if item.Theme == "" {
			item.Theme = fmt.Sprintf("核心亮点%d", i+1)
		}
		item.Focus = strings.TrimSpace(item.Focus)
		normFocus := ecommerceDesignNormalize(item.Focus)
		if normFocus == "" || normFocus == "无" || normFocus == "商品" || normFocus == "产品" || normFocus == "细节" || normFocus == "场景" {
			item.Focus = fmt.Sprintf("%s可见部位与体验", ecommerceTruncate(item.Theme, 12))
		}
	}

	instructions := freeDetailMerchantInstructions(draft)
	noPeople := freeDetailNoPeople.MatchString(instructions)
	explicitPres := freeDetailExplicitPresentation(draft)
	match := ecommercecatalog.ResolveDetail(draft.Category, draft.ProductName)
	nonPhysical := ecommercecatalog.DetailFor(match).NonPhysical
	minAbsent, merchMaxWhole, minPeople := freeDetailMerchandisingLimits(draft)
	presMaxWhole, minDetail, minLayouts := freeDetailPresentationLimits(draft)
	maxWhole := presMaxWhole
	if merchMaxWhole > 0 && (maxWhole == 0 || merchMaxWhole < maxWhole) {
		maxWhole = merchMaxWhole
	}

	// Enforce productView=none quota on middle screens (never screen 0 or closing screen)
	if total >= 6 && !freeDetailEveryScreenProduct(instructions) && !explicitPres {
		if bp.Blueprint[total-1].ProductView == "none" {
			bp.Blueprint[total-1].ProductView = "supporting"
			bp.Blueprint[total-1].ProductState = "固定"
			if bp.Blueprint[total-1].Subject == "environment" {
				bp.Blueprint[total-1].Subject = "product"
			}
		}
		noneCount := 0
		for _, it := range bp.Blueprint {
			if it.ProductView == "none" {
				noneCount++
			}
		}
		pickOrder := make([]int, 0, total)
		if total >= 2 {
			pickOrder = append(pickOrder, total-2)
		}
		for i := total - 3; i >= 1; i-- {
			if bp.Blueprint[i].Role == "scene" || bp.Blueprint[i].Role == "decision" {
				pickOrder = append(pickOrder, i)
			}
		}
		for i := total - 3; i >= 1; i-- {
			if bp.Blueprint[i].Role != "scene" && bp.Blueprint[i].Role != "decision" {
				pickOrder = append(pickOrder, i)
			}
		}
		for _, idx := range pickOrder {
			if noneCount >= minAbsent {
				break
			}
			if bp.Blueprint[idx].ProductView != "none" {
				bp.Blueprint[idx].ProductView = "none"
				bp.Blueprint[idx].ProductState = "无"
				bp.Blueprint[idx].Subject = "environment"
				bp.Blueprint[idx].Layout = "collage"
				noneCount++
			}
		}
	}

	// Enforce detail >= minDetail quota
	if minDetail > 0 {
		detailCount := 0
		for _, it := range bp.Blueprint {
			if it.ProductView == "detail" {
				detailCount++
			}
		}
		for pass := 0; pass < 3 && detailCount < minDetail; pass++ {
			for i := 1; i < total; i++ {
				if detailCount >= minDetail {
					break
				}
				it := &bp.Blueprint[i]
				if it.ProductView == "detail" || it.ProductView == "none" {
					continue
				}
				if (pass == 0 && it.Role == "detail") || (pass == 1 && it.ProductView == "whole") || pass == 2 {
					it.ProductView = "detail"
					it.Camera = "macro"
					it.Layout = "detail-window"
					detailCount++
				}
			}
		}
	}

	// Hard cap detail screens so the set never turns into a dry macro parts manual.
	if total >= 6 && !explicitPres && !nonPhysical {
		maxDetail := total / 3
		if maxDetail < minDetail {
			maxDetail = minDetail
		}
		detailCount := 0
		for _, it := range bp.Blueprint {
			if it.ProductView == "detail" {
				detailCount++
			}
		}
		convertedCycle := []struct {
			role, layout, cam string
		}{
			{"scene", "full-scene", "eye-level"},
			{"benefit", "split", "three-quarter"},
			{"decision", "information", "front"},
			{"scene", "collage", "eye-level"},
		}
		cyc := 0
		for pass := 0; pass < 2 && detailCount > maxDetail; pass++ {
			for i := total - 2; i >= 1 && detailCount > maxDetail; i-- {
				it := &bp.Blueprint[i]
				if it.ProductView != "detail" {
					continue
				}
				prefer := it.Role == "scene" || it.Role == "benefit" || it.Role == "decision"
				if pass == 0 && !prefer {
					continue
				}
				c := convertedCycle[cyc%len(convertedCycle)]
				cyc++
				it.ProductView = "supporting"
				it.Role = c.role
				it.Layout = c.layout
				it.Camera = c.cam
				it.InfoComponentCategory = freeDetailInfoCategoryFor(it.Role, it.Layout)
				detailCount--
			}
		}
	}

	// Enforce whole <= maxWhole quota
	if maxWhole > 0 {
		wholeCount := 0
		for _, it := range bp.Blueprint {
			if it.ProductView == "whole" {
				wholeCount++
			}
		}
		for i := total - 2; i >= 1 && wholeCount > maxWhole; i-- {
			if bp.Blueprint[i].ProductView == "whole" {
				bp.Blueprint[i].ProductView = "supporting"
				wholeCount--
			}
		}
		if wholeCount > maxWhole && total > 1 && bp.Blueprint[total-1].ProductView == "whole" {
			bp.Blueprint[total-1].ProductView = "supporting"
			wholeCount--
		}
		if wholeCount > maxWhole && total > 0 && bp.Blueprint[0].ProductView == "whole" && maxWhole == 0 {
			bp.Blueprint[0].ProductView = "supporting"
		}
	}

	// Enforce person quota for personal care products
	if total >= 6 && freeDetailNeedsPerson(draft) {
		personCount := 0
		for i := range bp.Blueprint {
			it := &bp.Blueprint[i]
			if canonicalFreeDetailSubject(it.Subject) == "person" {
				it.Subject = "person"
				it.HumanFraming = canonicalFreeDetailHumanFraming(it.HumanFraming, "person")
				if it.HumanFraming == "portrait" || it.HumanFraming == "half-body" || it.HumanFraming == "full-body" {
					personCount++
				}
			}
		}
		for i := 1; i < total-1 && personCount < minPeople; i++ {
			it := &bp.Blueprint[i]
			if it.Subject != "person" && (it.Role == "scene" || it.ProductView == "none" || it.ProductView == "supporting") {
				it.Subject = "person"
				it.HumanFraming = "half-body"
				personCount++
			}
		}
		for i := 1; i < total-1 && personCount < minPeople; i++ {
			it := &bp.Blueprint[i]
			if it.Subject != "person" {
				it.Subject = "person"
				it.HumanFraming = "portrait"
				personCount++
			}
		}
	}

	// Ensure consumer lifestyle warmth (scene, person, collage) when allowed.
	if total >= 6 && !noPeople && !explicitPres && !nonPhysical {
		sceneCount := 0
		for i := 1; i < total-1; i++ {
			if bp.Blueprint[i].Role == "scene" {
				sceneCount++
			}
		}
		if sceneCount == 0 {
			promoted := 0
			for i := 1; i < total-1 && promoted < 2; i++ {
				if bp.Blueprint[i].ProductView == "supporting" || bp.Blueprint[i].ProductView == "none" {
					bp.Blueprint[i].Role = "scene"
					if promoted == 0 {
						bp.Blueprint[i].Layout = "full-scene"
					} else {
						bp.Blueprint[i].Layout = "collage"
					}
					bp.Blueprint[i].InfoComponentCategory = freeDetailInfoCategoryFor(bp.Blueprint[i].Role, bp.Blueprint[i].Layout)
					promoted++
				}
			}
		}
		hasPerson := false
		for i := 1; i < total-1; i++ {
			if canonicalFreeDetailSubject(bp.Blueprint[i].Subject) == "person" {
				hasPerson = true
				break
			}
		}
		if !hasPerson {
			for i := 1; i < total-1; i++ {
				it := &bp.Blueprint[i]
				if it.Role == "scene" && (it.ProductView == "supporting" || it.ProductView == "none") {
					it.Subject = "person"
					it.HumanFraming = "half-body"
					break
				}
			}
		}
		if match.Playbook.BuyerShareFit() != "avoid" {
			hasCollage := false
			for i := 1; i < total-1; i++ {
				if canonicalFreeDetailLayout(bp.Blueprint[i].Layout) == "collage" {
					hasCollage = true
					break
				}
			}
			if !hasCollage {
				for i := total - 2; i >= 1; i-- {
					it := &bp.Blueprint[i]
					if it.Role == "scene" && (it.ProductView == "supporting" || it.ProductView == "none") {
						it.Layout = "collage"
						it.InfoComponentCategory = "买家实拍拼贴"
						break
					}
				}
			}
		}
	}

	// Canonicalize and diversify layout/camera/subject/humanFraming/bottomJoin/infoCategory
	layoutSet := make(map[string]bool)
	for i := range bp.Blueprint {
		it := &bp.Blueprint[i]
		if strings.TrimSpace(it.Camera) == "" {
			if it.ProductView == "detail" {
				it.Camera = "macro"
			} else if i == 0 {
				it.Camera = "front"
			} else {
				it.Camera = diverseCameras[i%len(diverseCameras)]
			}
		} else {
			it.Camera = canonicalFreeDetailCamera(it.Camera)
		}
		if strings.TrimSpace(it.Layout) == "" {
			switch {
			case i == 0:
				it.Layout = "editorial"
			case i == total-1 && total > 1:
				it.Layout = "quiet-close"
			case it.ProductView == "detail":
				it.Layout = "detail-window"
			case it.ProductView == "none":
				it.Layout = "collage"
			default:
				it.Layout = diverseLayouts[(i+1)%len(diverseLayouts)]
			}
		} else {
			it.Layout = canonicalFreeDetailLayout(it.Layout)
		}
		layoutSet[it.Layout] = true

		if strings.TrimSpace(it.Subject) == "" {
			if it.ProductView == "none" {
				it.Subject = "environment"
			} else {
				it.Subject = "product"
			}
		} else {
			it.Subject = canonicalFreeDetailSubject(it.Subject)
		}
		it.HumanFraming = canonicalFreeDetailHumanFraming(it.HumanFraming, it.Subject)

		if strings.TrimSpace(it.InfoComponentCategory) == "" {
			it.InfoComponentCategory = freeDetailInfoCategoryFor(it.Role, it.Layout)
		}
		if strings.TrimSpace(it.BottomJoin) == "" {
			if i == total-1 {
				it.BottomJoin = "整页统一纯净画布底色自然收尾"
			} else {
				it.BottomJoin = "整页统一纯净画布底色自然衔接（段内大胆切换商业棚拍舞台与图文模块）"
			}
		}
	}

	// Hard cap detail-window layout to at most 2 screens across the set.
	if total >= 6 && !explicitPres {
		dwCount := 0
		altLayouts := []string{"split", "full-scene", "side-caption", "steps", "information", "collage"}
		altIdx := 0
		for i := 1; i < total-1; i++ {
			it := &bp.Blueprint[i]
			if it.Layout != "detail-window" {
				continue
			}
			dwCount++
			if dwCount > 2 {
				var next string
				switch it.Role {
				case "scene":
					next = "full-scene"
				case "decision":
					next = "information"
				case "benefit":
					next = "split"
				default:
					next = altLayouts[altIdx%len(altLayouts)]
					altIdx++
				}
				it.Layout = next
				it.InfoComponentCategory = freeDetailInfoCategoryFor(it.Role, next)
			}
		}
		layoutSet = make(map[string]bool)
		for _, it := range bp.Blueprint {
			layoutSet[it.Layout] = true
		}
	}

	// Ensure sufficient layout diversity
	targetLayouts := minLayouts
	if targetLayouts < 4 && total >= 4 {
		targetLayouts = 4
	}
	if len(layoutSet) < targetLayouts {
		for i := 1; i < total-1 && len(layoutSet) < targetLayouts; i++ {
			for _, cand := range diverseLayouts {
				if !layoutSet[cand] {
					bp.Blueprint[i].Layout = cand
					bp.Blueprint[i].InfoComponentCategory = freeDetailInfoCategoryFor(bp.Blueprint[i].Role, cand)
					layoutSet[cand] = true
					break
				}
			}
		}
	}

	// Enforce unique (focus, productState), non-repeated temp states, unique themes and buyerQuestions
	seenThemes := make(map[string]bool)
	seenQuestions := make(map[string]bool)
	seenStates := make(map[string]bool)
	seenPairs := make(map[string]bool)
	for i := range bp.Blueprint {
		it := &bp.Blueprint[i]
		themeKey := ecommerceDesignNormalize(it.Theme)
		if themeKey == "" || seenThemes[themeKey] {
			it.Theme = fmt.Sprintf("%s·第%d屏", ecommerceTruncate(it.Theme, 10), i+1)
			themeKey = ecommerceDesignNormalize(it.Theme)
		}
		seenThemes[themeKey] = true

		if it.ProductView == "none" {
			it.ProductState = "无"
		} else {
			st := strings.TrimSpace(it.ProductState)
			normSt := ecommerceDesignNormalize(st)
			if normSt == "" || normSt == "无" {
				st = "固定"
				normSt = "固定"
			}
			if normSt != "固定" && seenStates[normSt] {
				st = "固定"
				normSt = "固定"
			}
			pair := ecommerceDesignNormalize(it.Focus) + "|" + normSt
			if seenPairs[pair] {
				it.Focus = fmt.Sprintf("%s（第%d屏视角）", ecommerceTruncate(it.Focus, 14), i+1)
				pair = ecommerceDesignNormalize(it.Focus) + "|" + normSt
			}
			it.ProductState = st
			seenStates[normSt] = true
			seenPairs[pair] = true
		}

		q := strings.TrimSpace(it.BuyerQuestion)
		qNorm := ecommerceDesignNormalize(q)
		if len([]rune(qNorm)) < 6 || seenQuestions[qNorm] {
			it.BuyerQuestion = fmt.Sprintf("%s能解决什么日常使用问题？", ecommerceTruncate(it.Focus, 12))
			qNorm = ecommerceDesignNormalize(it.BuyerQuestion)
			if seenQuestions[qNorm] {
				it.BuyerQuestion = fmt.Sprintf("第%d屏%s怎么用更顺手？", i+1, ecommerceTruncate(it.Theme, 10))
				qNorm = ecommerceDesignNormalize(it.BuyerQuestion)
			}
		}
		seenQuestions[qNorm] = true
	}
}

func compactFreeDetailWebResearch(metadata map[string]any) string {
	if metadata == nil {
		return ""
	}
	rawResearch := metadata["ecommerceWebResearch"]
	if rawResearch == nil {
		return ""
	}
	var research *ecommerceWebResearch
	if direct, ok := rawResearch.(*ecommerceWebResearch); ok {
		research = direct
	} else if buf, err := json.Marshal(rawResearch); err == nil {
		_ = json.Unmarshal(buf, &research)
	}
	if research == nil {
		return ""
	}
	var market strings.Builder
	if fn := strings.TrimSpace(research.Functions.prompt()); fn != "" {
		market.WriteString(ecommerceTruncate(fn, 420))
		market.WriteByte('\n')
	}
	for i, src := range research.Sources {
		if i >= 6 {
			break
		}
		site := defaultString(strings.TrimSpace(src.Site), "参考")
		title := strings.TrimSpace(src.Title)
		summary := strings.ReplaceAll(strings.TrimSpace(src.Summary), "\n", " ")
		if title == "" && summary == "" {
			continue
		}
		fmt.Fprintf(&market, "- [%s] %s：%s\n", site, ecommerceTruncate(title, 56), ecommerceTruncate(summary, 180))
	}
	var design strings.Builder
	for i, ds := range research.DesignSources {
		if i >= 4 {
			break
		}
		site := defaultString(strings.TrimSpace(ds.Site), "设计参考")
		title := strings.TrimSpace(ds.Title)
		summary := strings.ReplaceAll(strings.TrimSpace(ds.Summary), "\n", " ")
		if title == "" && summary == "" {
			continue
		}
		fmt.Fprintf(&design, "- [%s] %s：%s\n", site, ecommerceTruncate(title, 56), ecommerceTruncate(summary, 130))
	}
	var b strings.Builder
	if m := strings.TrimSpace(market.String()); m != "" {
		b.WriteString("【市场痛点与爆品卖点参考】\n")
		b.WriteString(m)
		b.WriteByte('\n')
	}
	if d := strings.TrimSpace(design.String()); d != "" {
		b.WriteString("【商业详情页视觉与版式灵感】\n")
		b.WriteString(d)
		b.WriteByte('\n')
	}
	digest := strings.TrimSpace(b.String())
	if digest == "" {
		return ""
	}
	return ecommerceTruncate(digest, 1800) + "\n借鉴上述爆品痛点、商业棚拍视觉锤、模块化排版与高转化卖点顺序，转化为当前商品的原创卖点与画面（严禁照搬竞品硬参数/销量/认证）。"
}

func buildFreeDetailPhaseAPrompt(draft EcommerceDraft, metadata map[string]any, total int) string {
	suggestions := freeDetailSuggestionsFromMetadata(metadata)
	promptDraft := freeDetailPromptSafeDraft(draft, suggestions)
	constraints, _ := json.Marshal(map[string]any{
		"noText":        draft.NoText,
		"description":   draft.Description,
		"colors":        draft.Colors,
		"dimensions":    draft.Dimensions,
		"lockedDetails": draft.LockedDetails,
		"fidelity":      draft.Fidelity,
	})
	instructions := freeDetailMerchantInstructions(draft)
	noPeople := freeDetailNoPeople.MatchString(instructions)
	absent, whole, _ := freeDetailMerchandisingLimits(draft)
	maxWhole, minDetail, _ := freeDetailPresentationLimits(draft)
	if whole > 0 && maxWhole > 0 && whole < maxWhole {
		maxWhole = whole
	}
	maxDetail := total / 3
	if maxDetail < minDetail {
		maxDetail = minDetail
	}
	match := ecommercecatalog.ResolveDetail(draft.Category, draft.ProductName)
	var b strings.Builder
	b.WriteString("你是花瓣/一线天猫抖音旗舰电商详情页艺术总监。用户上传的图片只是产品多视角结构依据，绝不是成片背景模板！只输出一个紧凑单行JSON（无markdown围栏、无多余空格缩进、无解释）。\n")
	b.WriteString("【唯一输出格式】{\"productSummary\":\"40-90字不可变商品外观档案（精确轮廓比例、色块边界与准确本色、全部可见部件数量与位置如盖/提手/拉链/按键/接口/缝线/表盘/鞋底、表面材质光泽、商品自身真实印字或标明无印字）\",\"designDirection\":\"35-70字目标受众、核心购买痛点与花瓣级旗舰视觉方向\",\"visualStrategy\":\"140-220字四段式花瓣视觉系统：1)统一纯白/洁净标题带(#FFFFFF，高16%-20%，左双行深墨#221815+中灰#666666利益标，右(02)-(09)编号，严禁Lorem ipsum乱码)；2)1-2个高反差互补商业棚拍舞台色(Hex，按品类选色，禁用全篇寡淡米白)；3)统一12-16px纯白白缝gutter+16-20px微圆角与标注语言(手绘弧形细箭头/虚线亮色圆点引线/●实心圆点角标)；4)统一布光色温并严格轮换版式原型与景别，严禁相邻2屏重复同一网格或同一木桌碎叶影\",\"confirmedFacts\":[\"可见事实\"],\"uncertainFacts\":[\"待确认项\"],\"screens\":[{\"id\":\"image-1\",\"role\":\"hook|benefit|scene|detail|decision|closing\",\"layout\":\"editorial|split|side-caption|full-scene|detail-window|steps|information|collage|quiet-close\",\"productView\":\"whole|detail|supporting|none\",\"theme\":\"4-8字深墨核心利益短标题(禁用散文腔)\",\"focus\":\"具体卖点体验/概念隐喻舞台/使用场景/关键结构\",\"question\":\"8-16字真实消费痛点或购买疑问\"}]}\n")
	b.WriteString("严禁输出 images、prompt、copy、copySlots、composition、mainVisual、camera、subject、humanFraming、productState、bottomJoin、infoComponentCategory（由服务端自动补全并校验）。\n")
	fmt.Fprintf(&b, "【用户设置】%s\n【其他明确要求】%s\n【图片输入顺序】%s\n【商家大纲编辑】\n%s\n", ecommercePackageBrief(promptDraft), string(constraints), ecommercePackageInputOrder(draft), ecommercePackageOutlinePrompt(draft))
	if len(suggestions) > 0 {
		rawSug, _ := json.Marshal(suggestions)
		fmt.Fprintf(&b, "【来源核验】未经商家确认字段：%s。不要写入 confirmedFacts 或硬参数。\n", string(rawSug))
	}
	fmt.Fprintf(&b, "【品类方向】%s\n", freeDetailProductStory(draft, match.Playbook))
	if match.Playbook.HeroStyle != "" {
		fmt.Fprintf(&b, "- 首屏开篇建议：%s\n", match.Playbook.HeroStyle)
	}
	if match.Playbook.Typography != "" {
		fmt.Fprintf(&b, "- 推荐高级字体与字色：%s\n", match.Playbook.Typography)
	}
	if match.Playbook.StudioStage != "" {
		fmt.Fprintf(&b, "- 商业棚拍舞台与模块节奏：%s\n", match.Playbook.StudioStage)
	}
	if match.Playbook.FidelityGuard != "" {
		fmt.Fprintf(&b, "- 品类商品一致性红线：%s\n", match.Playbook.FidelityGuard)
	}
	b.WriteString("- 全类目自适应法则：若本商品属细分/长尾类目，必须依据其真实材质、准确本色与核心痛点，原创推导「纯白/洁净标题带 + 1-2个互补高反差商业舞台色(Hex) + 直观物理视觉证明道具」，绝不退化回单调米白木桌树影！\n")
	if total >= 6 && !noPeople {
		switch match.Playbook.BuyerShareFit() {
		case "recommended":
			fmt.Fprintf(&b, "- 买家实拍拼贴：%s。优先安排 1 屏 layout=collage。\n", ecommerceTruncate(match.Playbook.BuyerShareGuide, 120))
		case "avoid":
			b.WriteString("- 买家实拍拼贴：本品类不安排买家秀拼贴屏。\n")
		}
	}
	if managed := metadataString(metadata, "ecommerceFreeDetailManaged"); strings.TrimSpace(managed) != "" {
		fmt.Fprintf(&b, "【品类要点】%s\n", ecommerceTruncate(managed, 400))
	}
	if kbDigest := strings.TrimSpace(metadataString(metadata, "ecommerceFreeDetailKnowledgeDigest")); kbDigest != "" {
		fmt.Fprintf(&b, "【后台知识库商业设计精华（融合方法，不照搬他牌事实）】\n%s\n", ecommerceTruncate(kbDigest, 1550))
	}
	if digest := compactFreeDetailWebResearch(metadata); digest != "" {
		fmt.Fprintf(&b, "【联网调研摘要】\n%s\n", digest)
	}
	if metadata != nil {
		if rawRecent := metadata["ecommerceFreeDetailRecentPlans"]; rawRecent != nil {
			var recent []model.EcommercePlan
			if buf, err := json.Marshal(rawRecent); err == nil && json.Unmarshal(buf, &recent) == nil && len(recent) > 0 {
				b.WriteString("【最近方案（避免复用）】")
				for i, p := range recent {
					fmt.Fprintf(&b, " #%d %s/%s;", i+1, ecommerceTruncate(defaultString(p.DesignDirection, "旧版"), 80), ecommerceTruncate(p.VisualStrategy, 100))
				}
				b.WriteString("\n")
			}
		}
	}
	b.WriteString("【花瓣实测8原型高转化长页轮换铁律】\n")
	b.WriteString("明暗呼吸节奏（约60%洁净浅灰#F4F4F4/暖白#F7F6F2卡底与自然光生活实景 + 约40%高反差撞色概念舞台）：高饱和撞色舞台仅集中用于首屏(hook)与2-3个核心卖点屏(editorial/split)；概览格(information)、微距证明卡(detail-window)、生活场景(full-scene/collage)与收尾一览卡(quiet-close)必须交替使用洁净浅灰#F4F4F4/暖白#F7F6F2卡底与自然日光环境，严禁10屏全部堆满同一种重暗撞色背景！\n")
	b.WriteString("严禁做成重复的素淡米白窗光木桌散图或冰冷零件说明书！严格按花瓣Pin 6931386327与全品类高赞长图原型轮换（相邻两屏禁止重复同一种版式原型或景别）：\n")
	b.WriteString("1. 第1屏(role=hook,layout=editorial,productView=whole)：高反差立体棚拍视觉锤大片+强利益主标+精炼角标/卖点微条；\n")
	b.WriteString("2. 核心卖点总览(layout=information)：纯白标题带 + 4格错落12px白缝圆角概览网格（左上高+右上矮 / 左下矮+右下高）或Bento四格矩阵；\n")
	b.WriteString("3. 概念视觉隐喻主屏(role=benefit,layout=editorial)：纯白双行标题带((02)编号) + 高饱和互补撞色概念棚拍舞台（棋盘/道具阵列/光影隐喻直观证明#1卖点）；\n")
	fmt.Fprintf(&b, "4. 1+2白缝圆角微距标注(productView=detail)：全套至少 %d 屏、最多 %d 屏（detail-window 最多 2 屏），用1幅宽幅+2幅并排圆角特写+手绘弧形细箭头/虚线亮色圆点直指可见功能部件；\n", minDetail, maxDetail)
	b.WriteString("5. 斜切对照/操作分步(layout=split或steps)：利落斜切双模式对比或01/02/03白缝圆角操作步骤画册；\n")
	b.WriteString("6. 多元真实场景与上1大下2小拼贴(role=scene,layout=full-scene或collage)：至少 2-3 屏切换完全不同的空间与色温光线（如●实心圆点人物生活近景 + 上1大下2小白缝多场景拼贴）；\n")
	b.WriteString("7. 末屏收尾(role=closing,layout=quiet-close,productView=whole或supporting)：纯白标题带 + 浅灰#F4F4F4洁净信息一览卡（正面抠图+实心色点+下划线已确认事实）或雕塑感定格收束，绝不做无商品空景或猜数值。\n")
	fmt.Fprintf(&b, "【硬性约束】screens 恰好 %d 项，id 为 image-1..image-%d；whole 最多 %d 屏", total, total, maxWhole)
	if total >= 6 && !freeDetailEveryScreenProduct(instructions) && !freeDetailExplicitPresentation(draft) {
		fmt.Fprintf(&b, "，none 至少 %d 屏", absent)
	}
	b.WriteString("。每屏 theme、focus、question 均不重复，question 至少 6 字；confirmedFacts/uncertainFacts 均为数组。")
	return b.String()
}

func buildFreeDetailPhaseBBatchPrompt(draft EcommerceDraft, metadata map[string]any, bp freeDetailBlueprintPlan, span [2]int) string {
	suggestions := freeDetailSuggestionsFromMetadata(metadata)
	promptDraft := freeDetailPromptSafeDraft(draft, suggestions)
	constraints, _ := json.Marshal(map[string]any{
		"noText":        draft.NoText,
		"description":   draft.Description,
		"colors":        draft.Colors,
		"dimensions":    draft.Dimensions,
		"lockedDetails": draft.LockedDetails,
		"fidelity":      draft.Fidelity,
	})
	globalJSON, _ := json.Marshal(map[string]any{
		"productSummary":  bp.ProductSummary,
		"designDirection": bp.DesignDirection,
		"visualStrategy":  bp.VisualStrategy,
		"confirmedFacts":  bp.ConfirmedFacts,
		"uncertainFacts":  bp.UncertainFacts,
	})
	type compactOtherBlueprint struct {
		ID            string `json:"id"`
		Theme         string `json:"theme"`
		BuyerQuestion string `json:"buyerQuestion"`
		Focus         string `json:"focus"`
	}
	startIdx := max(0, span[0]-1)
	endIdx := min(len(bp.Blueprint), span[1])
	targetBP := bp.Blueprint[startIdx:endIdx]
	others := make([]compactOtherBlueprint, 0, len(bp.Blueprint))
	for i, item := range bp.Blueprint {
		if i+1 < span[0] || i+1 > span[1] {
			others = append(others, compactOtherBlueprint{
				ID:            item.ID,
				Theme:         item.Theme,
				BuyerQuestion: item.BuyerQuestion,
				Focus:         item.Focus,
			})
		}
	}
	targetJSON, _ := json.Marshal(targetBP)
	otherJSON, _ := json.Marshal(others)
	want := span[1] - span[0] + 1
	match := ecommercecatalog.ResolveDetail(draft.Category, draft.ProductName)
	var b strings.Builder
	b.WriteString("你是电商旗舰详情页资深文案与视觉导演。严格按已锁定蓝图只输出紧凑单行JSON（无markdown围栏、无多余空格缩进、无解释）。\n")
	fmt.Fprintf(&b, "【用户设置】%s\n【其他明确要求】%s\n【图片输入顺序】%s\n【商家大纲编辑】\n%s\n", ecommercePackageBrief(promptDraft), string(constraints), ecommercePackageInputOrder(draft), ecommercePackageOutlinePrompt(draft))
	if managed := metadataString(metadata, "ecommerceFreeDetailManaged"); strings.TrimSpace(managed) != "" {
		fmt.Fprintf(&b, "【品类要点】%s\n", ecommerceTruncate(managed, 400))
	}
	if match.Playbook.HeroStyle != "" {
		fmt.Fprintf(&b, "【品类首屏风格】%s\n", match.Playbook.HeroStyle)
	}
	if match.Playbook.Typography != "" {
		fmt.Fprintf(&b, "【推荐字体与字色】%s\n", match.Playbook.Typography)
	}
	if match.Playbook.StudioStage != "" {
		fmt.Fprintf(&b, "【品类商业棚拍舞台】%s\n", match.Playbook.StudioStage)
	}
	if match.Playbook.FidelityGuard != "" {
		fmt.Fprintf(&b, "【品类商品一致性红线（最高优先级）】%s\n", match.Playbook.FidelityGuard)
	}
	if kbDigest := strings.TrimSpace(metadataString(metadata, "ecommerceFreeDetailKnowledgeDigest")); kbDigest != "" {
		fmt.Fprintf(&b, "【后台知识库视觉与文案精华】\n%s\n", ecommerceTruncate(kbDigest, 900))
	}
	if digest := compactFreeDetailWebResearch(metadata); digest != "" {
		fmt.Fprintf(&b, "【联网调研摘要（直接用于痛点、场景与卖点文案）】\n%s\n", digest)
	}
	if len(suggestions) > 0 {
		rawSug, _ := json.Marshal(suggestions)
		fmt.Fprintf(&b, "【来源核验：严禁写入文案/提示词】未经商家确认字段：%s。严禁把其中具体材质（如不锈钢/硅胶/PP）、品牌、容量、尺寸或功效写入 copySlots 或 prompt。\n", string(rawSug))
	}
	fmt.Fprintf(&b, "【已锁定全局策划】%s\n【本批目标蓝图】%s\n【其他分屏摘要（避重复）】%s\n", string(globalJSON), string(targetJSON), string(otherJSON))
	fmt.Fprintf(&b, "【本次任务】只撰写第 %d–%d 屏，images 恰好 %d 项，id 依次为 image-%d 至 image-%d。只输出创作字段：{\"images\":[{\"id\":\"image-X\",\"theme\":\"...\",\"composition\":\"一句独特花瓣模块化构图\",\"mainVisual\":\"一句独立视觉锤/场景画面\",\"performanceAngle\":\"可见设计｜...\",\"informationComponent\":\"分类｜12字以上位置与层级说明\",\"prompt\":\"120-220字花瓣商业排版分区(内页以顶部18%%纯白#FFFFFF非对称双行标题带+右侧(0X)编号起手，接下方对应网格/撞色概念舞台/白缝圆角卡片与标注箭头)、统一色温主光+轮廓光+保真要点\",\"interaction\":\"具体动作或静物状态(>=4字)\",\"evidence\":\"参考图可见部位依据(>=4字)\",\"copySlots\":[{\"id\":\"sX-h1\",\"role\":\"headline\",\"text\":\"...\",\"position\":\"...\"}]}]}。\n", span[0], span[1], want, span[0], span[1])
	b.WriteString("不要输出 imageType、productView、bottomJoin、role、camera、layout、subject、humanFraming、focus、productState、buyerQuestion、copy（服务端已按蓝图自动回填）。\n")
	b.WriteString("【五重商品一致性硬锁（与花瓣商业美感同等重要）】\n")
	b.WriteString("- 1)本色绝对隔离：撞色舞台色与氛围光只作用于背景、道具与文字排版，严禁向商品投射强偏色反光、染色、洗白浅色标签或改变商品材质光泽；\n")
	b.WriteString("- 2)多格同款零变形：4格错落/1+2微距/步骤/上1大下2小内每一格出现的商品必须严格一致锁定@商品图1..N的轮廓比例、部件数量与准确配色，严禁分格间漂移；\n")
	b.WriteString("- 3)证据溯源：每屏 evidence 必须显式引用对应输入图编号（如“参照@商品图2可见双饮杯盖与提手转轴”）；\n")
	b.WriteString("- 4)道具边界与零脑补：概念道具必须与商品清晰分离绝不粘连；未上传拆解/剖面/背面实拍时严禁脑补内部零件或未知背面。\n")
	b.WriteString("【花瓣实测商业文案与模块化版式铁律（最高优先级）】\n")
	b.WriteString("- 上传原图只是多视角结构依据，严禁复刻原图平淡背景、手部或杂乱环境！内页模块（benefit/detail/scene/decision/closing）prompt 明确写：顶部18%纯白(#FFFFFF)非对称双行标题带（左侧首行#221815深墨粗标+次行#666666中灰回报句，右侧克制编号(0X)放入copySlots且role=label），绝不印出Lorem ipsum或乱码占位英文！\n")
	b.WriteString("- 严禁软弱文艺/日记散文标题！禁止写“忙里也能小口喝”“给午后留杯茶”“杯底，多一圈包覆”“家里的随手喝水角”“喝完收好再出发”等无转化力废话！严禁解剖腔（“露出圆角长孔”“同心圆环纹”）。必须写成双行高转化商业标题（首行4-8字利益钩子+次行6-10字回报），严格基于可见结构与已确认事实，绝不虚构未证实材质/容量/时长/认证。\n")
	b.WriteString("- 严禁全篇同质化发黄米白木桌或相邻两屏重复同一网格！明暗呼吸节奏（约60%洁净浅灰#F4F4F4/暖白#F7F6F2卡底与自然光生活实景 + 约40%高反差撞色概念舞台）：高饱和撞色舞台仅集中用于首屏(hook)与2-3个核心卖点屏，概览格/微距卡/生活场景/收尾卡必须交替浅色洁净底色与自然光线！按版式严格执行花瓣原型：hook=高反差立体棚拍视觉锤大片(1headline+1body+3label)；information=4格错落12px纯白白缝圆角概览(左高右矮/左矮右高)或Bento矩阵；editorial=互补撞色概念隐喻棚拍舞台(棋盘/道具阵列)；detail-window=1+2白缝圆角微距标注卡+手绘弧形细箭头/虚线亮色圆点引线；split/steps=斜切双模式对照或01/02/03步骤卡片；full-scene=全新空间色温生活近景+●实心圆点角标；collage=上1大下2小(或4-6格)12px白缝多场景拼贴；closing=浅灰#F4F4F4洁净一览卡(正面抠图+实心色点+下划线已确认信息)或雕塑感定格收束，绝不拍无商品空景。\n")
	b.WriteString("- 规则：composition/mainVisual 各一句且与邻屏明显不同；interaction 和 evidence 用中文各至少 4 字（禁填 none）；performanceAngle 以 可见设计｜/实际操作｜/场景体验｜/选购决策｜/已证实性能｜ 之一开头；informationComponent 以蓝图 infoComponentCategory 开头，格式为“分类｜至少12个汉字的具体位置与层级说明”。严禁出现“选购前先看清”“01..05目录清单”“包装原文主张”“背景呼应”。\n")
	if !ecommercePlanImageAllowsText(draft, "detail") {
		b.WriteString("【无文字模式】每屏 copySlots 必须为 []。\n")
	} else {
		b.WriteString("【copySlots】每屏 1–8 项（严禁空数组），恰好 1 个 role=headline，role 仅限 headline/body/label/caption，id 本屏唯一，text 单行无换行且不含未证实材质/功能，position 至少 2 字（如“左上角”“底部居中”）；标题不与其他屏重复。\n")
	}
	b.WriteString(freeDetailWholePageMethod)
	return b.String()
}

func normalizeFreeDetailPageCopySlots(draft EcommerceDraft, page *model.EcommercePlanTask, index int) {
	if page == nil || page.FreeDetailShot == nil || !ecommercePlanImageAllowsText(draft, page.ImageType) {
		return
	}
	rawSlots := page.FreeDetailShot.CopySlots
	if len(rawSlots) == 0 {
		var lines []string
		for _, ln := range strings.Split(strings.TrimSpace(page.Copy), "\n") {
			if t := strings.TrimSpace(ln); t != "" {
				lines = append(lines, t)
			}
		}
		if len(lines) == 0 {
			lines = []string{firstNonEmpty(strings.TrimSpace(page.Theme), fmt.Sprintf("核心亮点%d", index+1))}
		}
		if len(lines) > 8 {
			lines = lines[:8]
		}
		rawSlots = make([]model.EcommerceFreeCopySlot, 0, len(lines))
		for i, ln := range lines {
			role, pos := "body", "主标题下方说明区域"
			if i == 0 {
				role, pos = "headline", "顶部主标题区域"
			}
			rawSlots = append(rawSlots, model.EcommerceFreeCopySlot{
				ID:       fmt.Sprintf("s%d-%s-%d", index+1, role, i+1),
				Role:     role,
				Text:     ln,
				Position: pos,
			})
		}
	}
	cleaned := make([]model.EcommerceFreeCopySlot, 0, len(rawSlots))
	for _, slot := range rawSlots {
		text := strings.ReplaceAll(slot.Text, "\r\n", " ")
		text = strings.ReplaceAll(text, "\r", " ")
		text = strings.ReplaceAll(text, "\n", " ")
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		role := strings.ToLower(strings.TrimSpace(slot.Role))
		switch role {
		case "headline", "body", "label", "caption":
		default:
			role = "body"
		}
		pos := strings.TrimSpace(slot.Position)
		if len([]rune(pos)) < 2 {
			switch pos {
			case "上":
				pos = "顶部居中"
			case "下":
				pos = "底部居中"
			case "左":
				pos = "画面左侧"
			case "右":
				pos = "画面右侧"
			case "中":
				pos = "画面居中"
			default:
				pos = "画面留白处"
			}
		}
		cleaned = append(cleaned, model.EcommerceFreeCopySlot{
			ID:       strings.TrimSpace(slot.ID),
			Role:     role,
			Text:     text,
			Position: pos,
		})
	}
	if len(cleaned) == 0 {
		fallback := firstNonEmpty(strings.TrimSpace(page.Theme), fmt.Sprintf("核心亮点%d", index+1))
		cleaned = []model.EcommerceFreeCopySlot{{
			ID:       fmt.Sprintf("s%d-headline-1", index+1),
			Role:     "headline",
			Text:     fallback,
			Position: "顶部主标题区域",
		}}
	}
	if len(cleaned) > 8 {
		keep := make([]model.EcommerceFreeCopySlot, 0, 8)
		headlineIdx := -1
		for i, s := range cleaned {
			if s.Role == "headline" {
				headlineIdx = i
				break
			}
		}
		if headlineIdx >= 0 {
			keep = append(keep, cleaned[headlineIdx])
		}
		for i, s := range cleaned {
			if len(keep) >= 8 {
				break
			}
			if i == headlineIdx {
				continue
			}
			keep = append(keep, s)
		}
		cleaned = keep
	}
	headlineCount := 0
	for i := range cleaned {
		if cleaned[i].Role == "headline" {
			headlineCount++
			if headlineCount > 1 {
				cleaned[i].Role = "body"
			}
		}
	}
	if headlineCount == 0 {
		cleaned[0].Role = "headline"
	}
	seenID := make(map[string]bool, len(cleaned))
	texts := make([]string, 0, len(cleaned))
	for i := range cleaned {
		id := cleaned[i].ID
		if id == "" || seenID[id] {
			id = fmt.Sprintf("s%d-%s-%d", index+1, cleaned[i].Role, i+1)
			for seenID[id] {
				id += "x"
			}
			cleaned[i].ID = id
		}
		seenID[id] = true
		texts = append(texts, cleaned[i].Text)
	}
	page.FreeDetailShot.CopySlots = cleaned
	page.Copy = strings.Join(texts, "\n")
}

func normalizeFreeDetailShotTextFields(shot *model.EcommerceFreeDetailShot) {
	if shot == nil {
		return
	}
	inter := strings.TrimSpace(shot.Interaction)
	interLow := strings.ToLower(inter)
	if len([]rune(inter)) < 4 || interLow == "none" || interLow == "n/a" || interLow == "null" || inter == "无" {
		if shot.Subject == "person" || shot.Subject == "pet" {
			shot.Interaction = "日常真实场景自然使用"
		} else {
			shot.Interaction = "商品自然静态陈列展示"
		}
	}
	ev := strings.TrimSpace(shot.Evidence)
	evLow := strings.ToLower(ev)
	if len([]rune(ev)) < 4 || evLow == "visual-feature" || evLow == "none" || evLow == "n/a" || evLow == "null" {
		shot.Evidence = fmt.Sprintf("参考图可见%s与整体外形配色", ecommerceTruncate(defaultString(strings.TrimSpace(shot.Focus), "外观轮廓"), 24))
	}
}

func normalizeFreeDetailMergedPages(draft EcommerceDraft, bp freeDetailBlueprintPlan, pages []model.EcommercePlanTask) {
	seenHeadlines := make(map[string]bool, len(pages))
	seenVisuals := make(map[string]bool, len(pages))
	for i := range pages {
		page := &pages[i]
		page.ImageType = "detail"
		if page.FreeDetailShot == nil {
			page.FreeDetailShot = &model.EcommerceFreeDetailShot{}
		}
		shot := page.FreeDetailShot
		var item freeDetailBlueprintItem
		hasBP := i < len(bp.Blueprint)
		if hasBP {
			item = bp.Blueprint[i]
			// Always enforce blueprint-locked structural fields so Phase B cannot break quotas or invent synonyms.
			page.ProductView = item.ProductView
			page.BottomJoin = firstNonEmpty(strings.TrimSpace(page.BottomJoin), item.BottomJoin)
			shot.Role = item.Role
			shot.Camera = canonicalFreeDetailCamera(firstNonEmpty(shot.Camera, item.Camera))
			shot.Layout = item.Layout
			shot.Subject = item.Subject
			shot.HumanFraming = canonicalFreeDetailHumanFraming(item.HumanFraming, item.Subject)
			shot.Focus = item.Focus
			shot.ProductState = item.ProductState
			shot.BuyerQuestion = item.BuyerQuestion
			if strings.TrimSpace(page.Theme) == "" {
				page.Theme = item.Theme
			}
		} else {
			shot.Role = canonicalFreeDetailRole(shot.Role)
			shot.Camera = canonicalFreeDetailCamera(shot.Camera)
			shot.Layout = canonicalFreeDetailLayout(shot.Layout)
			shot.Subject = canonicalFreeDetailSubject(shot.Subject)
			shot.HumanFraming = canonicalFreeDetailHumanFraming(shot.HumanFraming, shot.Subject)
		}
		normalizeFreeDetailShotTextFields(shot)

		page.PerformanceAngle = repairEcommercePerformanceAngle(page.PerformanceAngle, true)
		comp := strings.TrimSpace(page.InformationComponent)
		if !freeDetailInfoComponentRe.MatchString(comp) {
			cat := defaultString(strings.TrimSpace(item.InfoComponentCategory), freeDetailInfoCategoryFor(shot.Role, shot.Layout))
			if !strings.ContainsAny(comp, "｜|:") && !strings.Contains(comp, "：") {
				if comp == "" {
					comp = cat + "｜主副标题层级分明，文字与画面留白清晰可读"
				} else {
					comp = cat + "｜" + comp
				}
			}
			if !freeDetailInfoComponentRe.MatchString(comp) {
				comp += "，主副标题层级分明且移动端留白清晰可读"
			}
			page.InformationComponent = comp
		}

		if strings.TrimSpace(page.Prompt) == "" {
			page.Prompt = fmt.Sprintf("展示%s，保持参考图原色、外形轮廓与真实比例，画面干净自然。", defaultString(strings.TrimSpace(shot.Focus), "商品可见结构"))
		}
		if strings.TrimSpace(page.Composition) == "" {
			page.Composition = fmt.Sprintf("采用%s版式呈现%s，文字置于留白区域层次清楚。", shot.Layout, defaultString(strings.TrimSpace(shot.Focus), "核心主体"))
		}
		if strings.TrimSpace(page.MainVisual) == "" {
			page.MainVisual = fmt.Sprintf("聚焦%s的自然光实拍画面，突出可见细节。", defaultString(strings.TrimSpace(shot.Focus), "商品本体"))
		}
		visKey := ecommerceDesignNormalize(page.MainVisual)
		if visKey != "" && seenVisuals[visKey] {
			page.MainVisual = fmt.Sprintf("%s（聚焦%s）", strings.TrimSpace(page.MainVisual), ecommerceTruncate(defaultString(strings.TrimSpace(shot.Focus), fmt.Sprintf("第%d屏", i+1)), 16))
			visKey = ecommerceDesignNormalize(page.MainVisual)
		}
		seenVisuals[visKey] = true

		if i > 0 {
			prev := pages[i-1]
			if ecommerceDesignNormalize(prev.Composition) == ecommerceDesignNormalize(page.Composition) && ecommerceDesignNormalize(prev.MainVisual) == ecommerceDesignNormalize(page.MainVisual) {
				page.Composition = fmt.Sprintf("%s（第%d屏错开构图重心）", strings.TrimSpace(page.Composition), i+1)
			}
		}

		normalizeFreeDetailPageCopySlots(draft, page, i)

		if ecommercePlanImageAllowsText(draft, page.ImageType) && len(shot.CopySlots) > 0 {
			headLine := ecommerceDesignNormalize(strings.Split(strings.TrimSpace(page.Copy), "\n")[0])
			if headLine != "" && seenHeadlines[headLine] {
				newHead := strings.TrimSpace(item.Theme)
				if newHead == "" || seenHeadlines[ecommerceDesignNormalize(newHead)] {
					newHead = fmt.Sprintf("%s·%s", strings.TrimSpace(shot.CopySlots[0].Text), ecommerceTruncate(defaultString(strings.TrimSpace(shot.Focus), fmt.Sprintf("第%d屏", i+1)), 6))
				}
				shot.CopySlots[0].Text = newHead
				lines := make([]string, 0, len(shot.CopySlots))
				for _, s := range shot.CopySlots {
					lines = append(lines, s.Text)
				}
				page.Copy = strings.Join(lines, "\n")
				headLine = ecommerceDesignNormalize(newHead)
			}
			if headLine != "" {
				seenHeadlines[headLine] = true
			}
		}
	}
}

type freeDetailPhaseBItem struct {
	model.EcommercePlanTask
	Interaction string                        `json:"interaction"`
	Evidence    string                        `json:"evidence"`
	CopySlots   []model.EcommerceFreeCopySlot `json:"copySlots"`
}

func runEcommerceFreeDetailPlanningBatches(ctx context.Context, input canvasGenerationInput, draft EcommerceDraft) (map[string]interface{}, error) {
	total := len(draft.AutoPackage.Slots)
	started := time.Now()

	phaseAInput := input
	phaseAInput.Prompt = buildFreeDetailPhaseAPrompt(draft, input.Metadata, total)
	phaseALimit := freeDetailBatchTokenLimit(input, 1100+total*120)
	phaseAInput.MaxOutputTokens = phaseALimit
	phaseAInput.TextOptions.MaxOutputTokens = phaseALimit
	phaseAInput.TextOptions.ThinkingLevel = ThinkingLevelOff
	phaseAInput.StreamText, phaseAInput.OnTextDelta, phaseAInput.OnReasoningDelta = false, nil, nil

	var bp freeDetailBlueprintPlan
	var phaseAErr error
	for attempt := 0; attempt < 2; attempt++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		bp = freeDetailBlueprintPlan{}
		res, err := runTextTask(ctx, phaseAInput)
		if err == nil {
			err = ecommerceParseJSON(stringValue(res["text"]), &bp)
			if err == nil && len(bp.Blueprint) == 0 && len(bp.Screens) > 0 {
				bp.Blueprint = bp.Screens
			}
			if err == nil && len(bp.Blueprint) != total {
				err = fmt.Errorf("蓝图屏数不匹配：期望 %d，实际 %d", total, len(bp.Blueprint))
			}
		}
		if err == nil {
			phaseAErr = nil
			break
		}
		phaseAErr = err
		slog.Warn("ecommerce free detail phase A failed", "attempt", attempt+1, "error", err)
	}
	phaseAMs := time.Since(started).Milliseconds()
	if phaseAErr != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		slog.Warn("ecommerce free detail phase A falling back to single call", "error", phaseAErr)
		singleInput := input
		singleLimit := freeDetailBatchTokenLimit(input, 2400+total*1200)
		singleInput.MaxOutputTokens = singleLimit
		singleInput.TextOptions.MaxOutputTokens = singleLimit
		singleInput.TextOptions.ThinkingLevel = ThinkingLevelOff
		singleInput.StreamText, singleInput.OnTextDelta, singleInput.OnReasoningDelta = false, nil, nil
		return runTextTask(ctx, singleInput)
	}
	normalizeFreeDetailBlueprint(draft, &bp, total)

	phaseBStart := time.Now()
	phaseBRefs := append([]providerMedia(nil), input.ReferenceImages...)
	for i := range phaseBRefs {
		shrinkInlineVisionMedia(&phaseBRefs[i], ecommerceDirectionsVisionEdge)
	}
	ranges := freeDetailPlanningBatchRanges(total)
	batchPages := make([][]model.EcommercePlanTask, len(ranges))
	errs := make([]error, len(ranges))
	var wg sync.WaitGroup
	for index, span := range ranges {
		wg.Add(1)
		go func(index int, span [2]int) {
			defer wg.Done()
			want := span[1] - span[0] + 1
			batch := input
			batch.ReferenceImages = phaseBRefs
			batch.Prompt = buildFreeDetailPhaseBBatchPrompt(draft, input.Metadata, bp, span)
			limit := freeDetailBatchTokenLimit(input, 1000+want*850)
			batch.MaxOutputTokens = limit
			batch.TextOptions.MaxOutputTokens = limit
			batch.TextOptions.ThinkingLevel = ThinkingLevelOff
			batch.StreamText, batch.OnTextDelta, batch.OnReasoningDelta = false, nil, nil
			for attempt := 0; attempt < 2; attempt++ {
				if ctx.Err() != nil {
					errs[index] = ctx.Err()
					return
				}
				result, err := runTextTask(ctx, batch)
				if err == nil {
					var wrapper struct {
						Images []freeDetailPhaseBItem `json:"images"`
					}
					err = ecommerceParseJSON(stringValue(result["text"]), &wrapper)
					if err == nil && len(wrapper.Images) == total && want != total {
						wrapper.Images = wrapper.Images[span[0]-1 : span[1]]
					}
					if err == nil && len(wrapper.Images) != want {
						err = fmt.Errorf("第 %d–%d 屏只返回了 %d 屏", span[0], span[1], len(wrapper.Images))
					}
					if err == nil {
						pages := make([]model.EcommercePlanTask, len(wrapper.Images))
						for i, it := range wrapper.Images {
							p := it.EcommercePlanTask
							if p.FreeDetailShot == nil {
								p.FreeDetailShot = &model.EcommerceFreeDetailShot{}
							}
							if strings.TrimSpace(p.FreeDetailShot.Interaction) == "" && strings.TrimSpace(it.Interaction) != "" {
								p.FreeDetailShot.Interaction = it.Interaction
							}
							if strings.TrimSpace(p.FreeDetailShot.Evidence) == "" && strings.TrimSpace(it.Evidence) != "" {
								p.FreeDetailShot.Evidence = it.Evidence
							}
							if len(p.FreeDetailShot.CopySlots) == 0 && len(it.CopySlots) > 0 {
								p.FreeDetailShot.CopySlots = it.CopySlots
							}
							pages[i] = p
						}
						batchPages[index], errs[index] = pages, nil
						return
					}
				}
				errs[index] = err
				slog.Warn("ecommerce free detail phase B batch failed", "batch", index+1, "attempt", attempt+1, "error", err)
			}
		}(index, span)
	}
	wg.Wait()
	for index, err := range errs {
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil, err
			}
			return nil, BadAuthRequest(fmt.Sprintf("第 %d–%d 屏的策划未完成：%v，请重新策划", ranges[index][0], ranges[index][1], err))
		}
	}

	merged := model.EcommercePlan{
		DesignDirection: bp.DesignDirection,
		ProductSummary:  bp.ProductSummary,
		ConfirmedFacts:  bp.ConfirmedFacts,
		UncertainFacts:  bp.UncertainFacts,
		VisualStrategy:  bp.VisualStrategy,
		QualityChecks:   bp.QualityChecks,
		Images:          make([]model.EcommercePlanTask, 0, total),
	}
	if merged.ConfirmedFacts == nil {
		merged.ConfirmedFacts = []string{}
	}
	if merged.UncertainFacts == nil {
		merged.UncertainFacts = []string{}
	}
	if merged.QualityChecks == nil {
		merged.QualityChecks = []string{}
	}
	for _, pages := range batchPages {
		merged.Images = append(merged.Images, pages...)
	}
	for i := range merged.Images {
		merged.Images[i].ID = fmt.Sprintf("image-%d", i+1)
	}
	normalizeFreeDetailMergedPages(draft, bp, merged.Images)
	raw, err := json.Marshal(merged)
	if err != nil {
		return nil, err
	}
	slog.Info("ecommerce free detail planning batches merged", "pages", len(merged.Images), "batches", len(ranges), "phaseAMs", phaseAMs, "phaseBMs", time.Since(phaseBStart).Milliseconds(), "totalMs", time.Since(started).Milliseconds())
	return map[string]interface{}{"mode": "text", "text": string(raw)}, nil
}
