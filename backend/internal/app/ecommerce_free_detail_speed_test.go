package app

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"yingce/backend/internal/ecommercecatalog"
	"yingce/backend/internal/model"
)

func buildValidFreeDetailPage(idx int, role, view, camera, layout, subject, title, focus, state string) model.EcommercePlanTask {
	copyText := title + "\n" + fmt.Sprintf("自然日常第%d屏使用说明", idx)
	return model.EcommercePlanTask{
		ID:                   fmt.Sprintf("image-%d", idx),
		ImageType:            "detail",
		Platform:             "taobao",
		Language:             "zh-CN",
		Goal:                 "清晰回答消费者购买问题",
		Fidelity:             "严格保留商品原图轮廓、颜色与比例",
		Lighting:             "柔和自然光，层次干净",
		NegativePrompt:       "水印、多余文字、变形、无关配件",
		ImageModel:           "mock-image",
		Ratio:                "3:4",
		Resolution:           "2k",
		Theme:                fmt.Sprintf("主题%d", idx),
		Composition:          fmt.Sprintf("第%d屏独特构图：主体占幅%d%%，留白位置与邻屏错开", idx, 35+idx*3),
		MainVisual:           fmt.Sprintf("第%d屏独立画面内容：保温杯日常第%d个角度", idx, idx),
		PerformanceAngle:     fmt.Sprintf("可见设计｜第%d屏可见外观细节与比例", idx),
		InformationComponent: fmt.Sprintf("标题导语｜第%d屏左上留白放主标题并保持清晰可读字号层级", idx),
		Copy:                 copyText,
		Prompt:               fmt.Sprintf("第%d屏保温杯实物保持原图外形颜色，无新增配件", idx),
		ProductView:          view,
		BottomJoin:           "#F4F1EC 暖白自然底色无缝过渡",
		FreeDetailShot: &model.EcommerceFreeDetailShot{
			Role:          role,
			Camera:        camera,
			Layout:        layout,
			Subject:       subject,
			HumanFraming:  "none",
			Focus:         focus,
			ProductState:  state,
			BuyerQuestion: fmt.Sprintf("第%d个消费者关心的购买问题", idx),
			Interaction:   fmt.Sprintf("第%d屏真实静物摆放或自然使用状态", idx),
			Evidence:      "参考图1可见杯身轮廓、配色与顶部结构",
			CopySlots: []model.EcommerceFreeCopySlot{
				{ID: "headline-1", Role: "headline", Text: title, Position: "顶部左侧主标题区域"},
				{ID: "body-1", Role: "body", Text: fmt.Sprintf("自然日常第%d屏使用说明", idx), Position: "主标题下方辅助说明区域"},
			},
		},
	}
}

func buildValidElevenPageFreePlan() model.EcommercePlan {
	specs := []struct {
		role, view, cam, layout, subject, title, focus, state string
	}{
		{"hook", "whole", "front", "editorial", "product", "轻装随行双饮杯", "整体外观轮廓", "原样"},
		{"scene", "supporting", "eye-level", "full-scene", "environment", "晨间通勤随手带", "桌面随行比例", "桌面放置"},
		{"detail", "detail", "macro", "detail-window", "product", "杯口边缘看得见", "顶部杯口边缘", "微距俯看"},
		{"detail", "detail", "macro", "side-caption", "product", "表面涂层纹理清", "杯身表面质感", "侧光微距"},
		{"benefit", "supporting", "three-quarter", "split", "product", "双手一握刚刚好", "杯身握持比例", "侧斜摆放"},
		{"scene", "none", "eye-level", "collage", "environment", "周末户外轻松歇", "户外氛围情境", "无"},
		{"benefit", "whole", "three-quarter", "steps", "product", "开合顺手好操作", "杯盖开合结构", "半开示意"},
		{"detail", "detail", "overhead", "detail-window", "product", "底座贴合稳稳站", "杯底防滑轮廓", "俯视细节"},
		{"benefit", "supporting", "low", "information", "product", "包袋侧兜好收纳", "随身收纳尺度", "斜置靠放"},
		{"decision", "whole", "front", "split", "product", "日常选购看得清", "外观配色确认", "固定"},
		{"closing", "whole", "eye-level", "quiet-close", "product", "陪你喝完每一天", "整体收束氛围", "暮色陈列"},
	}
	plan := model.EcommercePlan{
		DesignDirection: "面向户外通勤用户的轻量双饮杯专题设计，从识别、日常携行、可见细节到自然收束递进。",
		ProductSummary:  "户外便携双饮保温杯，暖白配草绿拼接外观。",
		VisualStrategy:  "暖白#F4F1EC主底配草绿#7D8B5E点缀，人文无衬线字体，柔光大留白网格贯穿全页。",
		ConfirmedFacts:  []string{"草绿与暖白拼接杯身"},
		UncertainFacts:  []string{"具体材质与保温时长待商家确认"},
		QualityChecks:   []string{"核对每屏独立购买问题与无未证实材质"},
		Images:          make([]model.EcommercePlanTask, 0, len(specs)),
	}
	for i, sp := range specs {
		plan.Images = append(plan.Images, buildValidFreeDetailPage(i+1, sp.role, sp.view, sp.cam, sp.layout, sp.subject, sp.title, sp.focus, sp.state))
	}
	return plan
}

func TestPrepareFreeDetailPackageDisablesThinkingAndHidesUnconfirmedSuggestions(t *testing.T) {
	svc, db, _ := executionFixture(t)
	draft := EcommerceDraft{
		ImageType:          "detail",
		DetailCreationMode: "free",
		Platform:           "taobao",
		ProductName:        "户外便携双饮保温杯",
		Category:           "水具-保温杯",
		Language:           "zh-CN",
		Count:              11,
		Brand:              "未确认品牌X",
		Materials:          "不锈钢, 硅胶",
		Specifications:     "500ml",
		Packaging:          "礼盒装",
		Claims:             "12小时长效保温",
		Audience:           "户外运动爱好者",
		References:         []EcommerceReference{{ResourceID: "prod-1", Role: "primary"}},
		AutoPackage:        &EcommerceAutoPackage{Slots: make([]ecommercePackageSlot, 11)},
	}
	for i := range draft.AutoPackage.Slots {
		draft.AutoPackage.Slots[i] = ecommercePackageSlot{Kind: "detail", Ratio: "3:4"}
	}
	inRaw, _ := json.Marshal(map[string]any{"config": map[string]any{"count": 11}, "metadata": map[string]any{"stage": "package-recognition", "ecommerceDraft": draft}})
	recRaw, _ := json.Marshal(ecommercePackageRecognition{Product: ecommercePackageProduct{
		Brand: draft.Brand, Materials: draft.Materials, Specifications: draft.Specifications, Packaging: draft.Packaging, Claims: draft.Claims, Audience: draft.Audience,
	}})
	outRaw, _ := json.Marshal(map[string]any{"text": string(recRaw)})
	if err := db.Create(&model.Task{ID: "rec-speed-1", UserID: "user", Type: "canvas_text", Status: model.TaskStatusSucceeded, InputJSON: string(inRaw), ResultJSON: string(outRaw), CreatedAt: time.Now()}).Error; err != nil {
		t.Fatal(err)
	}
	gotDraft, err := svc.freeDetailPlanningDraft("user", draft)
	if err != nil {
		t.Fatal(err)
	}
	input := map[string]any{"textOptions": map[string]any{"thinkingLevel": "medium", "maxOutputTokens": 22800}}
	metadata := map[string]any{}
	prompt, err := svc.prepareFreeDetailPackage("user", "proj-1", gotDraft, input, metadata)
	if err != nil {
		t.Fatal(err)
	}
	opts := input["textOptions"].(map[string]any)
	if opts["thinkingLevel"] != ThinkingLevelOff {
		t.Fatalf("expected thinkingLevel=off, got %v", opts["thinkingLevel"])
	}
	if gotBudget := intValue(opts["maxOutputTokens"]); gotBudget != 3000+11*1800 {
		t.Fatalf("expected budget %d, got %d", 3000+11*1800, gotBudget)
	}
	// Verify 【用户设置】 brief cleared unconfirmed suggestion fields.
	briefStart := strings.Index(prompt, "【用户设置】")
	briefEnd := strings.Index(prompt, "【其他明确要求】")
	if briefStart < 0 || briefEnd <= briefStart {
		t.Fatalf("missing brief markers in prompt")
	}
	briefText := prompt[briefStart:briefEnd]
	for _, forbidden := range []string{"不锈钢", "硅胶", "未确认品牌X", "500ml", "12小时长效保温", "礼盒装"} {
		if strings.Contains(briefText, forbidden) {
			t.Fatalf("unconfirmed suggestion %q leaked into 【用户设置】: %s", forbidden, briefText)
		}
	}
	// Stored metadata draft keeps original merchant/draft values intact.
	storedDraft := metadata["ecommerceDraft"].(EcommerceDraft)
	if storedDraft.Materials != "不锈钢, 硅胶" {
		t.Fatalf("metadata ecommerceDraft was mutated: %+v", storedDraft)
	}
}

func TestEcommerceFreeDetailPlanningBatchableAndMergesTwoPhase(t *testing.T) {
	fullPlan := buildValidElevenPageFreePlan()
	draft := EcommerceDraft{
		ImageType:          "detail",
		DetailCreationMode: "free",
		Platform:           "taobao",
		ProductName:        "户外便携双饮保温杯",
		Category:           "水具-保温杯",
		Language:           "zh-CN",
		ImageModel:         "mock-image",
		Resolution:         "2k",
		Count:              11,
		AutoPackage:        &EcommerceAutoPackage{Slots: make([]ecommercePackageSlot, 11)},
	}
	for i := range draft.AutoPackage.Slots {
		draft.AutoPackage.Slots[i] = ecommercePackageSlot{Kind: "detail", Ratio: "3:4"}
	}
	bp := freeDetailBlueprintPlan{
		ProductSummary:  fullPlan.ProductSummary,
		ConfirmedFacts:  fullPlan.ConfirmedFacts,
		UncertainFacts:  fullPlan.UncertainFacts,
		DesignDirection: fullPlan.DesignDirection,
		VisualStrategy:  fullPlan.VisualStrategy,
		QualityChecks:   fullPlan.QualityChecks,
		Blueprint:       make([]freeDetailBlueprintItem, 0, len(fullPlan.Images)),
	}
	for _, img := range fullPlan.Images {
		s := img.FreeDetailShot
		bp.Blueprint = append(bp.Blueprint, freeDetailBlueprintItem{
			ID: img.ID, Role: s.Role, ProductView: img.ProductView, Camera: s.Camera, Layout: s.Layout,
			Subject: s.Subject, HumanFraming: s.HumanFraming, Focus: s.Focus, ProductState: s.ProductState,
			BuyerQuestion: s.BuyerQuestion, Theme: img.Theme, BottomJoin: img.BottomJoin, InfoComponentCategory: "标题导语",
		})
	}
	t.Setenv("CANVAS_ALLOWED_PRIVATE_UPSTREAM_HOSTS", "127.0.0.1")
	var mu sync.Mutex
	var calls int
	var phaseACalls, phaseBCalls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(body, &req)
		if req["enable_thinking"] != false {
			t.Errorf("expected enable_thinking=false, got %v", req["enable_thinking"])
		}
		prompt := ""
		if msgs, ok := req["messages"].([]any); ok && len(msgs) > 0 {
			for _, m := range msgs {
				if mm, ok := m.(map[string]any); ok {
					prompt += stringValue(mm["content"])
				}
			}
		}
		mu.Lock()
		calls++
		mu.Unlock()
		var content string
		if strings.Contains(prompt, "【唯一输出格式】") {
			if strings.Contains(prompt, "已审核知识检索结果") || strings.Contains(prompt, "每屏freeDetailShot追加copySlots数组") {
				t.Errorf("phase A prompt should not prepend single-call basePrompt: %s", prompt)
			}
			mu.Lock()
			phaseACalls++
			mu.Unlock()
			// Return ultra-slim Phase A "screens" schema
			screens := make([]map[string]any, 0, len(bp.Blueprint))
			for _, it := range bp.Blueprint {
				screens = append(screens, map[string]any{
					"id":          it.ID,
					"theme":       it.Theme,
					"focus":       it.Focus,
					"question":    it.BuyerQuestion,
					"productView": it.ProductView,
				})
			}
			b, _ := json.Marshal(map[string]any{
				"productSummary":  bp.ProductSummary,
				"designDirection": bp.DesignDirection,
				"visualStrategy":  bp.VisualStrategy,
				"confirmedFacts":  bp.ConfirmedFacts,
				"uncertainFacts":  bp.UncertainFacts,
				"screens":         screens,
			})
			content = string(b)
		} else {
			mu.Lock()
			phaseBCalls++
			mu.Unlock()
			if strings.Contains(prompt, "已审核知识检索结果") {
				t.Errorf("phase B prompt should not repeat full knowledge block")
			}
			var start, end int
			_, _ = fmt.Sscanf(prompt[strings.Index(prompt, "只撰写第 "):], "只撰写第 %d–%d 屏", &start, &end)
			// Return compact flat Phase B schema (no nested freeDetailShot, no locked fields)
			flat := make([]map[string]any, 0, end-start+1)
			for _, img := range fullPlan.Images[start-1 : end] {
				flat = append(flat, map[string]any{
					"id":                   img.ID,
					"theme":                img.Theme,
					"composition":          img.Composition,
					"mainVisual":           img.MainVisual,
					"performanceAngle":     img.PerformanceAngle,
					"informationComponent": img.InformationComponent,
					"prompt":               img.Prompt,
					"interaction":          img.FreeDetailShot.Interaction,
					"evidence":             img.FreeDetailShot.Evidence,
					"copySlots":            img.FreeDetailShot.CopySlots,
				})
			}
			b, _ := json.Marshal(map[string]any{"images": flat})
			content = string(b)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": content}}}})
	}))
	defer server.Close()

	input := canvasGenerationInput{
		Mode:   "text",
		Prompt: "【已审核知识检索结果】test\n【用户设置】test",
		Config: providerConfig{
			BaseURL:       server.URL,
			APIKey:        "test",
			Model:         "qwen3.8-flash",
			InterfaceType: "chat-completion",
			CapabilityConfig: &ModelCapabilityConfig{
				Text: &TextCapabilityConfig{
					MaxOutputTokens: 32000,
					Thinking: &TextThinkingConfig{
						Mode:      ThinkingModeToggle,
						Levels:    []string{ThinkingLevelOff, ThinkingLevelMedium},
						Switch:    ThinkingSwitchConfig{Kind: ThinkingSwitchEnableFlag},
						Intensity: ThinkingIntensityConfig{Kind: ThinkingIntensityNone},
					},
				},
			},
		},
		TextOptions: canvasTextOptions{ThinkingLevel: ThinkingLevelOff},
		Metadata: map[string]any{
			"source":                                  "ecommerce-agent",
			"stage":                                   "planning",
			"ecommerceAgentAdapter":                   "workbench-v1",
			"ecommerceDraft":                          draft,
			"ecommerceFreeDetailQualityVersion":       2,
			"ecommerceFreeDetailMerchandisingVersion": 3,
			"ecommerceFreeDetailProductDriven":        true,
			"ecommerceFreeDetailCopySlots":            true,
			"ecommerceFreeDetailManaged":              "杯具类要点",
		},
	}
	gotDraft, ok := ecommerceFreeDetailPlanningBatchable(input)
	if !ok {
		t.Fatal("expected free-detail 11-screen package to be batchable")
	}
	res, err := runEcommerceFreeDetailPlanningBatches(context.Background(), input, gotDraft)
	if err != nil {
		t.Fatalf("runEcommerceFreeDetailPlanningBatches failed: %v", err)
	}
	if phaseACalls != 1 || phaseBCalls != 6 || calls != 7 {
		t.Fatalf("expected 1 phase A + 6 phase B calls for 11 screens, got A=%d B=%d total=%d", phaseACalls, phaseBCalls, calls)
	}
	if err := (&Service{}).validateEcommerceWorkbenchResult("owner", input, res); err != nil {
		t.Fatalf("merged 11-page plan failed validation: %v", err)
	}
}

func TestRepairFreeDetailQualityUsesTargetedSinglePageRepair(t *testing.T) {
	t.Setenv("CANVAS_ALLOWED_PRIVATE_UPSTREAM_HOSTS", "127.0.0.1")
	plan := buildValidElevenPageFreePlan()
	badPage := plan.Images[3]
	badPage.Copy = "不锈钢杯身更耐用\n日常携带更放心"
	badPage.FreeDetailShot.CopySlots = []model.EcommerceFreeCopySlot{
		{ID: "headline-1", Role: "headline", Text: "不锈钢杯身更耐用", Position: "顶部左侧主标题区域"},
		{ID: "body-1", Role: "body", Text: "日常携带更放心", Position: "主标题下方辅助说明区域"},
	}
	plan.Images[3] = badPage
	rawBad, _ := json.Marshal(plan)

	fixedPage := buildValidFreeDetailPage(4, "detail", "detail", "macro", "side-caption", "product", "杯身细纹清晰见", "杯身表面质感", "侧光微距")

	var calls atomic.Int32
	var seenPrompt string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(body, &req)
		if req["enable_thinking"] != false {
			t.Errorf("expected enable_thinking=false on repair, got %v", req["enable_thinking"])
		}
		if msgs, ok := req["messages"].([]any); ok && len(msgs) > 0 {
			for _, m := range msgs {
				if mm, ok := m.(map[string]any); ok {
					seenPrompt += stringValue(mm["content"])
				}
			}
		}
		resp, _ := json.Marshal(map[string]any{"pages": []model.EcommercePlanTask{fixedPage}})
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": string(resp)}}}})
	}))
	defer server.Close()

	draft := EcommerceDraft{
		ImageType:          "detail",
		DetailCreationMode: "free",
		Platform:           "taobao",
		ProductName:        "户外便携双饮保温杯",
		Category:           "水具-保温杯",
		Language:           "zh-CN",
		ImageModel:         "mock-image",
		Resolution:         "2k",
		Count:              11,
		AutoPackage:        &EcommerceAutoPackage{Slots: make([]ecommercePackageSlot, 11)},
	}
	for i := range draft.AutoPackage.Slots {
		draft.AutoPackage.Slots[i] = ecommercePackageSlot{Kind: "detail", Ratio: "3:4"}
	}
	input := canvasGenerationInput{
		Mode: "text",
		Config: providerConfig{
			BaseURL:       server.URL,
			APIKey:        "test",
			Model:         "qwen3.8-flash",
			InterfaceType: "chat-completion",
			CapabilityConfig: &ModelCapabilityConfig{
				Text: &TextCapabilityConfig{
					MaxOutputTokens: 32000,
					Thinking: &TextThinkingConfig{
						Mode:      ThinkingModeToggle,
						Levels:    []string{ThinkingLevelOff, ThinkingLevelMedium},
						Switch:    ThinkingSwitchConfig{Kind: ThinkingSwitchEnableFlag},
						Intensity: ThinkingIntensityConfig{Kind: ThinkingIntensityNone},
					},
				},
			},
		},
		TextOptions: canvasTextOptions{ThinkingLevel: ThinkingLevelMedium},
		Metadata: map[string]any{
			"source":                                  "ecommerce-agent",
			"stage":                                   "planning",
			"ecommerceAgentAdapter":                   "workbench-v1",
			"ecommerceDraft":                          draft,
			"ecommerceFreeDetailQualityVersion":       2,
			"ecommerceFreeDetailMerchandisingVersion": 3,
			"ecommerceFreeDetailProductDriven":        true,
			"ecommerceFreeDetailCopySlots":            true,
			"ecommerceRecognitionSuggestions":         map[string]string{"materials": "不锈钢, 硅胶"},
		},
	}
	result := map[string]any{"text": string(rawBad)}
	if err := (&Service{}).validateEcommerceWorkbenchText(context.Background(), "owner", input, result); err != nil {
		t.Fatalf("expected targeted repair to succeed, got: %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("expected strictly 1 targeted repair call, got %d", calls.Load())
	}
	if !strings.Contains(seenPrompt, `"id":"image-4"`) || strings.Contains(seenPrompt, `"id":"image-1"`) || strings.Contains(seenPrompt, `"id":"image-11"`) {
		t.Fatalf("repair prompt did not restrict payload to page 4 only: %s", seenPrompt)
	}
	var updated model.EcommercePlan
	if err := json.Unmarshal([]byte(stringValue(result["text"])), &updated); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(updated.Images[3].Copy, "杯身细纹清晰见") {
		t.Fatalf("page 4 was not spliced cleanly: %s", updated.Images[3].Copy)
	}
	if updated.Images[0].Copy != plan.Images[0].Copy || updated.Images[10].Copy != plan.Images[10].Copy {
		t.Fatal("unrelated pages were unexpectedly modified")
	}
}

func TestFreeDetailCopySlotsAcceptsShortChinesePositions(t *testing.T) {
	draft := EcommerceDraft{ImageType: "detail", DetailCreationMode: "free", Language: "zh-CN"}
	metadata := map[string]any{"ecommerceFreeDetailCopySlots": true}
	for _, pos := range []string{"左上角", "右下角", "左下侧", "顶部"} {
		page := model.EcommercePlanTask{
			ImageType: "detail",
			FreeDetailShot: &model.EcommerceFreeDetailShot{
				CopySlots: []model.EcommerceFreeCopySlot{
					{ID: "h1", Role: "headline", Text: "独立茶仓", Position: pos},
				},
			},
		}
		if err := applyFreeDetailCopySlots(draft, metadata, &page, 0); err != nil {
			t.Fatalf("expected valid position %q to pass, got %v", pos, err)
		}
	}
	for _, pos := range []string{"", "上"} {
		page := model.EcommercePlanTask{
			ImageType: "detail",
			FreeDetailShot: &model.EcommerceFreeDetailShot{
				CopySlots: []model.EcommerceFreeCopySlot{
					{ID: "h1", Role: "headline", Text: "独立茶仓", Position: pos},
				},
			},
		}
		if err := applyFreeDetailCopySlots(draft, metadata, &page, 0); err == nil {
			t.Fatalf("expected invalid position %q to fail", pos)
		}
	}
}

func TestValidateWorkbenchPlanCollectsMultipleFreeDetailPageErrorsAndRepairsTogether(t *testing.T) {
	t.Setenv("CANVAS_ALLOWED_PRIVATE_UPSTREAM_HOSTS", "127.0.0.1")
	plan := buildValidElevenPageFreePlan()
	// Page 2: unverified material suggestion
	plan.Images[1].Copy = "透明硅胶吸嘴\n日常携带更放心"
	plan.Images[1].FreeDetailShot.CopySlots = []model.EcommerceFreeCopySlot{
		{ID: "s2-h1", Role: "headline", Text: "透明硅胶吸嘴", Position: "左上角"},
		{ID: "s2-b1", Role: "body", Text: "日常携带更放心", Position: "左下侧"},
	}
	// Page 5: bad position (< 2 runes) AND short informationComponent mentioning "至少"
	plan.Images[4].InformationComponent = "标题导语"
	plan.Images[4].FreeDetailShot.CopySlots = []model.EcommerceFreeCopySlot{
		{ID: "s5-h1", Role: "headline", Text: "双手一握刚刚好", Position: "上"},
	}
	rawBad, _ := json.Marshal(plan)

	draft := EcommerceDraft{
		ImageType:          "detail",
		DetailCreationMode: "free",
		Platform:           "taobao",
		ProductName:        "户外便携双饮保温杯",
		Category:           "水具-保温杯",
		Language:           "zh-CN",
		ImageModel:         "mock-image",
		Resolution:         "2k",
		Count:              11,
		AutoPackage:        &EcommerceAutoPackage{Slots: make([]ecommercePackageSlot, 11)},
	}
	for i := range draft.AutoPackage.Slots {
		draft.AutoPackage.Slots[i] = ecommercePackageSlot{Kind: "detail", Ratio: "3:4"}
	}
	input := canvasGenerationInput{
		Mode: "text",
		Config: providerConfig{
			APIKey:        "test",
			Model:         "qwen3.8-flash",
			InterfaceType: "chat-completion",
		},
		Metadata: map[string]any{
			"source":                                  "ecommerce-agent",
			"stage":                                   "planning",
			"ecommerceAgentAdapter":                   "workbench-v1",
			"ecommerceDraft":                          draft,
			"ecommerceFreeDetailQualityVersion":       2,
			"ecommerceFreeDetailMerchandisingVersion": 3,
			"ecommerceFreeDetailProductDriven":        true,
			"ecommerceFreeDetailCopySlots":            true,
			"ecommerceRecognitionSuggestions":         map[string]string{"materials": "不锈钢, 硅胶"},
		},
	}

	err := (&Service{}).validateEcommerceWorkbenchResult("owner", input, map[string]any{"text": string(rawBad)})
	if err == nil {
		t.Fatal("expected multi-page validation error")
	}
	if !strings.Contains(err.Error(), "第2屏") || !strings.Contains(err.Error(), "第5屏") {
		t.Fatalf("expected both page 2 and page 5 errors, got: %v", err)
	}
	idxs, ok := extractFailingFreeDetailPages(err.Error(), 11)
	if !ok || len(idxs) != 2 || idxs[0] != 2 || idxs[1] != 5 {
		t.Fatalf("expected failing pages [2 5], got ok=%v idxs=%v err=%v", ok, idxs, err)
	}

	fixed2 := buildValidFreeDetailPage(2, "scene", "supporting", "eye-level", "full-scene", "environment", "晨间通勤随手带", "桌面随行比例", "桌面放置")
	fixed5 := buildValidFreeDetailPage(5, "benefit", "supporting", "three-quarter", "split", "product", "双手一握刚刚好", "杯身握持比例", "侧斜摆放")
	var calls atomic.Int32
	var seenPrompt string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(body, &req)
		if msgs, ok := req["messages"].([]any); ok {
			for _, m := range msgs {
				if mm, ok := m.(map[string]any); ok {
					seenPrompt += stringValue(mm["content"])
				}
			}
		}
		resp, _ := json.Marshal(map[string]any{"pages": []model.EcommercePlanTask{fixed2, fixed5}})
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": string(resp)}}}})
	}))
	defer server.Close()
	input.Config.BaseURL = server.URL

	result := map[string]any{"text": string(rawBad)}
	if err := (&Service{}).validateEcommerceWorkbenchText(context.Background(), "owner", input, result); err != nil {
		t.Fatalf("expected single combined repair to pass, got: %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("expected strictly 1 combined targeted repair call, got %d", calls.Load())
	}
	if !strings.Contains(seenPrompt, `"id":"image-2"`) || !strings.Contains(seenPrompt, `"id":"image-5"`) {
		t.Fatalf("repair prompt missing page 2 or 5: %s", seenPrompt)
	}
}

func TestNormalizeFreeDetailMergedPagesFixesTrivialSlotGlitches(t *testing.T) {
	draft := EcommerceDraft{ImageType: "detail", DetailCreationMode: "free", Language: "zh-CN"}
	bp := freeDetailBlueprintPlan{
		Blueprint: []freeDetailBlueprintItem{
			{ID: "image-1", Role: "hook", ProductView: "whole", Camera: "front", Layout: "editorial", Subject: "product", HumanFraming: "none", Focus: "整体轮廓", ProductState: "原样", BuyerQuestion: "这是一款什么样的杯子？", BottomJoin: "暖白无缝过渡"},
		},
	}
	pages := []model.EcommercePlanTask{
		{
			ID:        "image-1",
			ImageType: "detail",
			FreeDetailShot: &model.EcommerceFreeDetailShot{
				CopySlots: []model.EcommerceFreeCopySlot{
					{ID: "dup", Role: "headline", Text: "第一行\n第二行", Position: "上"},
					{ID: "dup", Role: "label", Text: "便携提手", Position: "右下角"},
				},
			},
		},
	}
	normalizeFreeDetailMergedPages(draft, bp, pages)
	got := pages[0]
	if got.ProductView != "whole" || got.FreeDetailShot.Role != "hook" {
		t.Fatalf("expected blueprint backfill, got view=%q shot=%+v", got.ProductView, got.FreeDetailShot)
	}
	slots := got.FreeDetailShot.CopySlots
	if len(slots) != 2 {
		t.Fatalf("expected 2 slots, got %d", len(slots))
	}
	if strings.ContainsAny(slots[0].Text, "\r\n") || slots[0].Text != "第一行 第二行" {
		t.Fatalf("expected newline collapsed, got %q", slots[0].Text)
	}
	if slots[0].Position != "顶部居中" {
		t.Fatalf("expected 1-char position normalized to 顶部居中, got %q", slots[0].Position)
	}
	if slots[0].ID == "" || slots[1].ID == "" || slots[0].ID == slots[1].ID {
		t.Fatalf("expected unique slot IDs, got %q and %q", slots[0].ID, slots[1].ID)
	}
	if got.Copy != "第一行 第二行\n便携提手" {
		t.Fatalf("unexpected merged copy: %q", got.Copy)
	}
}

func TestNormalizeFreeDetailBlueprintEnforcesQuotasAndCanonicalEnums(t *testing.T) {
	draft := EcommerceDraft{
		ImageType:          "detail",
		DetailCreationMode: "free",
		Platform:           "taobao",
		ProductName:        "户外便携双饮保温杯",
		Category:           "水具-保温杯",
		Language:           "zh-CN",
		Count:              11,
		AutoPackage:        &EcommerceAutoPackage{Slots: make([]ecommercePackageSlot, 11)},
	}
	bp := freeDetailBlueprintPlan{
		ProductSummary:  "暖白配绿高筒保温杯",
		DesignDirection: "面向户外通勤用户的轻量双饮杯视觉专题设计。",
		VisualStrategy:  "暖白底配绿点缀，现代无衬线字体，柔光大留白。",
		Screens: []freeDetailBlueprintItem{
			{ID: "image-1", Theme: "开篇", ProductView: "whole", Focus: "杯身外观", Question: "这是什么？", ProductState: "开盖"},
			{ID: "image-2", Theme: "外观2", ProductView: "whole", Focus: "杯身整体2", Question: "好看吗？", ProductState: "开盖"},
			{ID: "image-3", Theme: "外观3", ProductView: "whole", Focus: "杯身整体3", Question: "怎么拿？", ProductState: "开盖"},
			{ID: "image-4", Theme: "外观4", ProductView: "whole", Focus: "杯身整体4", Question: "轻不轻？", ProductState: "开盖"},
			{ID: "image-5", Theme: "外观5", ProductView: "whole", Focus: "杯身整体5", Question: "方便吗？", ProductState: "开盖"},
			{ID: "image-6", Theme: "细节1", ProductView: "detail", Focus: "杯盖边缘", Question: "怎么开？"},
			{ID: "image-7", Theme: "细节2", ProductView: "supporting", Focus: "提手连接", Question: "牢不牢？"},
			{ID: "image-8", Theme: "场景1", ProductView: "supporting", Focus: "通勤携带", Question: "能放包吗？"},
			{ID: "image-9", Theme: "对比", ProductView: "supporting", Layout: "dual-column", Focus: "杯口对比", Question: "区别在哪？"},
			{ID: "image-10", Theme: "场景2", ProductView: "supporting", Focus: "户外休憩", Question: "适合户外？"},
			{ID: "image-11", Theme: "收尾", ProductView: "supporting", Focus: "生活定格", Question: "值不值得买？"},
		},
	}
	normalizeFreeDetailBlueprint(draft, &bp, 11)
	if len(bp.Blueprint) != 11 {
		t.Fatalf("expected 11 blueprint items, got %d", len(bp.Blueprint))
	}
	if bp.Blueprint[8].Layout != "split" {
		t.Fatalf("expected dual-column canonicalized to split, got %q", bp.Blueprint[8].Layout)
	}
	plan := model.EcommercePlan{
		DesignDirection: bp.DesignDirection,
		ProductSummary:  bp.ProductSummary,
		VisualStrategy:  bp.VisualStrategy,
		Images:          make([]model.EcommercePlanTask, 11),
	}
	for i := range plan.Images {
		it := bp.Blueprint[i]
		plan.Images[i] = buildValidFreeDetailPage(i+1, it.Role, it.ProductView, it.Camera, it.Layout, it.Subject, it.Theme, it.Focus, it.ProductState)
		plan.Images[i].FreeDetailShot.BuyerQuestion = it.BuyerQuestion
		plan.Images[i].FreeDetailShot.HumanFraming = it.HumanFraming
	}
	if err := validateFreeDetailQuality(draft, plan); err != nil {
		t.Fatalf("validateFreeDetailQuality failed: %v", err)
	}
	if err := validateFreeDetailMerchandising(draft, plan); err != nil {
		t.Fatalf("validateFreeDetailMerchandising failed: %v", err)
	}
	if err := validateFreeDetailPresentation(draft, plan); err != nil {
		t.Fatalf("validateFreeDetailPresentation failed: %v", err)
	}
}

func TestNormalizeFreeDetailPageCopySlotsSynthesizesWhenEmpty(t *testing.T) {
	draft := EcommerceDraft{ImageType: "detail", DetailCreationMode: "free", Language: "zh-CN"}
	page := model.EcommercePlanTask{
		ID:        "image-3",
		ImageType: "detail",
		Theme:     "双饮杯盖",
		Copy:      "双饮杯盖\n单手开合",
		FreeDetailShot: &model.EcommerceFreeDetailShot{
			CopySlots: []model.EcommerceFreeCopySlot{},
		},
	}
	normalizeFreeDetailPageCopySlots(draft, &page, 2)
	if len(page.FreeDetailShot.CopySlots) != 2 {
		t.Fatalf("expected 2 synthesized copySlots, got %d", len(page.FreeDetailShot.CopySlots))
	}
	if page.FreeDetailShot.CopySlots[0].Role != "headline" || page.FreeDetailShot.CopySlots[1].Role != "body" {
		t.Fatalf("unexpected roles: %+v", page.FreeDetailShot.CopySlots)
	}
	if err := applyFreeDetailCopySlots(draft, map[string]any{"ecommerceFreeDetailCopySlots": true}, &page, 2); err != nil {
		t.Fatalf("synthesized copySlots failed validation: %v", err)
	}
}

func TestNormalizeFreeDetailBlueprintCapsDetailAndDetailWindowAndKeepsClosingProduct(t *testing.T) {
	draft := EcommerceDraft{
		ImageType:          "detail",
		DetailCreationMode: "free",
		Platform:           "douyin",
		ProductName:        "户外便携双饮保温杯",
		Category:           "水具-保温杯",
		Language:           "zh-CN",
		Count:              11,
		AutoPackage:        &EcommerceAutoPackage{Slots: make([]ecommercePackageSlot, 11)},
	}
	bp := freeDetailBlueprintPlan{
		ProductSummary:  "米白配灰绿高筒双饮保温杯",
		DesignDirection: "面向通勤与户外人群的旗舰商业详情页设计。",
		VisualStrategy:  "米白灰绿品牌色板，人文无衬线字体，通透自然光。",
		Screens: []freeDetailBlueprintItem{
			{ID: "image-1", Role: "hook", Layout: "editorial", ProductView: "whole", Theme: "开篇", Focus: "整杯外观", Question: "为什么值得买？"},
			{ID: "image-2", Role: "detail", Layout: "detail-window", ProductView: "detail", Theme: "盖面", Focus: "杯盖双口", Question: "双饮怎么切换？"},
			{ID: "image-3", Role: "benefit", Layout: "detail-window", ProductView: "detail", Theme: "吸嘴", Focus: "吸嘴收纳", Question: "吸嘴卫生吗？"},
			{ID: "image-4", Role: "scene", Layout: "detail-window", ProductView: "detail", Theme: "直饮口", Focus: "翻盖直饮", Question: "畅饮顺手吗？"},
			{ID: "image-5", Role: "detail", Layout: "detail-window", ProductView: "detail", Theme: "滤网1", Focus: "提起滤网", Question: "泡茶方便吗？"},
			{ID: "image-6", Role: "benefit", Layout: "detail-window", ProductView: "detail", Theme: "滤网2", Focus: "细孔滤网", Question: "会喝茶渣吗？"},
			{ID: "image-7", Role: "scene", Layout: "detail-window", ProductView: "detail", Theme: "杯身", Focus: "收腰杯身", Question: "好握持吗？"},
			{ID: "image-8", Role: "decision", Layout: "detail-window", ProductView: "detail", Theme: "杯底", Focus: "防滑杯底", Question: "放桌稳吗？"},
			{ID: "image-9", Role: "detail", Layout: "detail-window", ProductView: "detail", Theme: "提手", Focus: "拱形提手", Question: "好拎吗？"},
			{ID: "image-10", Role: "benefit", Layout: "split", ProductView: "supporting", Theme: "随行", Focus: "通勤车载", Question: "多场景能用吗？"},
			{ID: "image-11", Role: "closing", Layout: "quiet-close", ProductView: "none", Theme: "收尾", Focus: "空石头", Question: "值得入手吗？"},
		},
	}
	normalizeFreeDetailBlueprint(draft, &bp, 11)
	detailCount, detailWindowCount, wholeCount, noneCount, personCount, collageCount := 0, 0, 0, 0, 0, 0
	for _, it := range bp.Blueprint {
		if it.ProductView == "detail" {
			detailCount++
		}
		if it.Layout == "detail-window" {
			detailWindowCount++
		}
		if it.ProductView == "whole" {
			wholeCount++
		}
		if it.ProductView == "none" {
			noneCount++
		}
		if it.Subject == "person" {
			personCount++
		}
		if it.Layout == "collage" {
			collageCount++
		}
	}
	if detailCount < 2 || detailCount > 3 {
		t.Fatalf("expected detailCount in [2,3], got %d", detailCount)
	}
	if detailWindowCount > 2 {
		t.Fatalf("expected detail-window layout <= 2, got %d", detailWindowCount)
	}
	if wholeCount > 4 {
		t.Fatalf("expected wholeCount <= 4, got %d", wholeCount)
	}
	if noneCount < 1 {
		t.Fatalf("expected noneCount >= 1, got %d", noneCount)
	}
	if bp.Blueprint[10].ProductView == "none" {
		t.Fatalf("closing screen must not be empty none view, got %+v", bp.Blueprint[10])
	}
	if personCount < 1 {
		t.Fatalf("expected at least 1 person scene screen, got %d", personCount)
	}
	if collageCount < 1 {
		t.Fatalf("expected at least 1 collage screen, got %d", collageCount)
	}
	plan := model.EcommercePlan{
		DesignDirection: bp.DesignDirection,
		ProductSummary:  bp.ProductSummary,
		VisualStrategy:  bp.VisualStrategy,
		Images:          make([]model.EcommercePlanTask, 11),
	}
	for i := range plan.Images {
		it := bp.Blueprint[i]
		plan.Images[i] = buildValidFreeDetailPage(i+1, it.Role, it.ProductView, it.Camera, it.Layout, it.Subject, it.Theme, it.Focus, it.ProductState)
		plan.Images[i].FreeDetailShot.BuyerQuestion = it.BuyerQuestion
		plan.Images[i].FreeDetailShot.HumanFraming = it.HumanFraming
	}
	if err := validateFreeDetailQuality(draft, plan); err != nil {
		t.Fatalf("validateFreeDetailQuality failed: %v", err)
	}
	if err := validateFreeDetailMerchandising(draft, plan); err != nil {
		t.Fatalf("validateFreeDetailMerchandising failed: %v", err)
	}
	if err := validateFreeDetailPresentation(draft, plan); err != nil {
		t.Fatalf("validateFreeDetailPresentation failed: %v", err)
	}
}

func TestCompactFreeDetailWebResearchPreservesKeyInsightsInBothPhases(t *testing.T) {
	research := &ecommerceWebResearch{
		Status: "found",
		Sources: []webSearchItem{
			{Site: "京东", Title: "双饮口保温杯怎么选", Summary: "口碑聚焦颜值、磨砂手感、双饮切换、职场通勤与车载多场景。"},
			{Site: "搜狐", Title: "内置吸管保温杯痛点", Summary: "解决单一饮口不顺手、吸嘴防呛以及户外运动单手补水需求。"},
			{Site: "哔哩哔哩", Title: "详情页首屏三秒测试", Summary: "首屏三秒必须说清核心场景、差异化亮点和购买理由。"},
		},
		DesignSources: []webSearchItem{
			{Title: "Water Bottle Flagship Art Direction", Summary: "Bold hero typography with lifestyle collage rhythm."},
		},
	}
	draft := EcommerceDraft{
		ImageType:          "detail",
		DetailCreationMode: "free",
		Platform:           "douyin",
		ProductName:        "户外便携双饮保温杯",
		Category:           "水具-保温杯",
		Language:           "zh-CN",
		Count:              11,
		WebSearch:          true,
		AutoPackage:        &EcommerceAutoPackage{Slots: make([]ecommercePackageSlot, 11)},
	}
	metadata := map[string]any{"ecommerceWebResearch": research}
	digest := compactFreeDetailWebResearch(metadata)
	for _, want := range []string{"双饮口保温杯怎么选", "职场通勤与车载多场景", "详情页首屏三秒测试", "Bold hero typography"} {
		if !strings.Contains(digest, want) {
			t.Fatalf("compact digest missing %q: %s", want, digest)
		}
	}
	phaseA := buildFreeDetailPhaseAPrompt(draft, metadata, 11)
	if !strings.Contains(phaseA, "详情页首屏三秒测试") || !strings.Contains(phaseA, "Bold hero typography") {
		t.Fatalf("phase A prompt missing full web research digest")
	}
	bp := freeDetailBlueprintPlan{
		ProductSummary:  "米白灰绿保温杯",
		DesignDirection: "面向通勤与户外人群的旗舰商业详情页。",
		VisualStrategy:  "米白灰绿品牌色板。",
		Blueprint:       make([]freeDetailBlueprintItem, 11),
	}
	normalizeFreeDetailBlueprint(draft, &bp, 11)
	phaseB := buildFreeDetailPhaseBBatchPrompt(draft, metadata, bp, [2]int{1, 2})
	if !strings.Contains(phaseB, "详情页首屏三秒测试") || !strings.Contains(phaseB, "户外运动单手补水需求") {
		t.Fatalf("phase B prompt missing web research digest")
	}
	if !strings.Contains(phaseA, "【市场痛点与爆品卖点参考】") || !strings.Contains(phaseA, "【商业详情页视觉与版式灵感】") {
		t.Fatalf("phase A prompt missing structured web research sections: %s", digest)
	}
}

func TestFreeDetailKnowledgeDigestFlowsIntoBothPhasesWithoutLegacyMarker(t *testing.T) {
	svc, db, _ := executionFixture(t)
	if err := db.Create(&model.EcommerceKnowledgeSource{
		ID: "src-custom-huaban", Name: "Custom Huaban Guide", URL: "https://example.com/guide",
		License: "MIT", Version: "v1", Status: "ready",
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.EcommerceKnowledgeEntry{
		ID: "ext-huaban-1", SourceID: "src-custom-huaban", KnowledgeDomain: "KB04", KnowledgeType: "layout_pattern",
		Category: "general", Title: "花瓣高赞撞色概念视觉锤",
		ContentJSON: `{"guidance":"用高反差互补色棚拍舞台搭配洁净顶部标题带((02)编号)和白缝圆角微距多格卡，打造即生即用旗舰详情页。"}`,
		TagsJSON: "[]", PlatformsJSON: "[]", LanguagesJSON: "[]", RegionsJSON: "[]",
		ReviewStatus: "approved", TrustLevel: "reviewed_community", Version: "v1",
		DedupHash: "ext-huaban-1-hash",
	}).Error; err != nil {
		t.Fatal(err)
	}
	draft := EcommerceDraft{
		ImageType:          "detail",
		DetailCreationMode: "free",
		Platform:           "douyin",
		ProductName:        "户外便携双饮保温杯",
		Category:           "餐饮具/水杯",
		Language:           "zh-CN",
		Count:              11,
		AutoPackage:        &EcommerceAutoPackage{Slots: make([]ecommercePackageSlot, 11)},
	}
	for i := range draft.AutoPackage.Slots {
		draft.AutoPackage.Slots[i] = ecommercePackageSlot{Kind: "detail", Ratio: "3:4"}
	}
	input := map[string]any{"textOptions": map[string]any{}}
	metadata := map[string]any{}
	if _, err := svc.prepareFreeDetailPackage("user", "proj-kb", draft, input, metadata); err != nil {
		t.Fatal(err)
	}
	digest := metadataString(metadata, "ecommerceFreeDetailKnowledgeDigest")
	if !strings.Contains(digest, "花瓣高赞撞色概念视觉锤") {
		t.Fatalf("expected external/admin KB entry in digest, got: %s", digest)
	}
	if strings.Contains(digest, "已审核知识检索结果") {
		t.Fatalf("digest must not contain legacy raw-JSON marker phrase")
	}
	phaseA := buildFreeDetailPhaseAPrompt(draft, metadata, 11)
	if !strings.Contains(phaseA, "【后台知识库商业设计精华") || !strings.Contains(phaseA, "花瓣高赞撞色概念视觉锤") || strings.Contains(phaseA, "已审核知识检索结果") {
		t.Fatalf("phase A KB digest wiring invalid")
	}
	bp := freeDetailBlueprintPlan{ProductSummary: "双饮杯", DesignDirection: "商业视觉锤", VisualStrategy: "高反差撞色舞台"}
	normalizeFreeDetailBlueprint(draft, &bp, 11)
	phaseB := buildFreeDetailPhaseBBatchPrompt(draft, metadata, bp, [2]int{1, 2})
	if !strings.Contains(phaseB, "【后台知识库视觉与文案精华】") || !strings.Contains(phaseB, "花瓣高赞撞色概念视觉锤") || strings.Contains(phaseB, "已审核知识检索结果") {
		t.Fatalf("phase B KB digest wiring invalid")
	}
}

func TestAllPlaybooksHaveStudioStageAndDrinkwarePlaybookResolves(t *testing.T) {
	if len(ecommercecatalog.RootPlaybooks) != 26 {
		t.Fatalf("expected 26 root playbooks, got %d", len(ecommercecatalog.RootPlaybooks))
	}
	for _, pb := range ecommercecatalog.RootPlaybooks {
		if strings.TrimSpace(pb.StudioStage) == "" {
			t.Fatalf("root playbook %s missing StudioStage", pb.ID)
		}
	}
	match := ecommercecatalog.ResolveDetail("餐饮具/水杯", "户外便携双饮保温杯")
	if strings.TrimSpace(match.Playbook.StudioStage) == "" {
		t.Fatalf("drinkware match missing StudioStage: %+v", match)
	}
	if !strings.Contains(match.Playbook.StudioStage, "标题带") || !strings.Contains(match.Playbook.StudioStage, "圆角") {
		t.Fatalf("expected flagship drinkware StudioStage, got: %s", match.Playbook.StudioStage)
	}
}

func TestIsNoisyDesignSummaryFiltersHuabanBoardSpam(t *testing.T) {
	spam := "水杯详情页\n《武*莹》水杯详情页\n《武*莹》水杯详情页\n《武*莹》水杯详情页\n《武*莹》水杯详情页"
	if !isNoisyDesignSummary("水杯详情页", spam) {
		t.Fatalf("expected repeated 《...》 board list to be filtered")
	}
	untitled := "X_水杯详情\n未标题-1\n未标题-2\n@阿肯 @陶淑琴 @默默"
	if !isNoisyDesignSummary("X_水杯详情", untitled) {
		t.Fatalf("expected untitled/mention board spam to be filtered")
	}
	good := "为保温杯品牌设计的整套电商视觉，采用洁净浅石白顶部标题带、高反差陶土色概念舞台与白缝双格细节微距卡。"
	if isNoisyDesignSummary("暖阳保温杯详情页设计", good) {
		t.Fatalf("genuine design breakdown should not be filtered")
	}
}

func TestSampleBottomEdgeContinuityAllowsInteriorContrast(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 60, 60))
	bg := color.RGBA{R: 247, G: 246, B: 242, A: 255}
	for y := 0; y < 60; y++ {
		for x := 0; x < 60; x++ {
			img.Set(x, y, bg)
		}
	}
	got := sampleBottomEdgeContinuity(img)
	if !strings.Contains(got, "#F7F6F2") {
		t.Fatalf("expected measured hex color in continuity directive, got: %s", got)
	}
	if !strings.Contains(got, "绝不锁死本屏内部主视觉背景与布光") {
		t.Fatalf("expected interior contrast permission, got: %s", got)
	}
}

func TestFreeDetailExecutionPromptIncludesFlagshipDirectives(t *testing.T) {
	draft := EcommerceDraft{ImageType: "detail", DetailCreationMode: "free", Language: "zh-CN", ProductName: "户外便携双饮保温杯", Category: "餐饮具/水杯"}
	page := buildValidFreeDetailPage(2, "benefit", "detail", "macro", "detail-window", "product", "双饮切换 随心饮水", "杯盖双饮口", "微距俯看")
	plan := model.EcommercePlan{ProductSummary: "米白灰绿双饮杯", VisualStrategy: "浅石白#F7F6F2配陶土橘#B5623B撞色舞台"}
	prompt := freeDetailExecutionPromptForRefs(draft, plan, page, nil)
	for _, want := range []string{"必须在成图中清晰排版", "逐部件保真", "【本屏拍摄合同】", "8%–92%", "【高级字体与版式审美", "花瓣/一线旗舰商业视觉与排版标准", "手绘弧形细箭头", "12px纯白#FFFFFF白缝(gutter)", "Lorem ipsum"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("execution prompt missing %q", want)
		}
	}
}

func TestHuabanMasterKBEntriesAndPhasePrompts(t *testing.T) {
	shipped := ecommerceBuiltinKnowledgeEntries()
	wantIDs := map[string]bool{
		"kb03-huaban-category-palettes":       false,
		"kb04-huaban-header-band-grid":        false,
		"kb04-huaban-visual-proof-archetypes": false,
		"kb04-huaban-spec-closing-card":       false,
	}
	for _, entry := range shipped {
		if _, ok := wantIDs[entry.ID]; ok {
			wantIDs[entry.ID] = true
		}
	}
	for id, found := range wantIDs {
		if !found {
			t.Fatalf("missing shipped Huaban KB entry %s", id)
		}
	}
	digest := freeDetailKnowledgeDigest([]model.EcommerceKnowledgeEntry{
		{ID: "kb01-dummy", SourceID: "meiye-kb01", KnowledgeDomain: "KB01", Title: "占位", ContentJSON: `{"guidance":"方法"}`},
	})
	for _, want := range []string{"花瓣非对称双行白底标题带与白缝网格模板", "花瓣全品类14类卖点视觉证明与标注语言", "花瓣全品类14套双调性高级配色与光影系统"} {
		if !strings.Contains(digest, want) {
			t.Fatalf("digest missing curated Huaban entry %q: %s", want, digest)
		}
	}
	draft := EcommerceDraft{
		ImageType: "detail", DetailCreationMode: "free", Platform: "tmall",
		ProductName: "户外便携双饮保温杯", Category: "餐饮具/水杯", Language: "zh-CN", Count: 11,
		AutoPackage: &EcommerceAutoPackage{Slots: make([]ecommercePackageSlot, 11)},
	}
	metadata := map[string]any{"ecommerceFreeDetailKnowledgeDigest": digest}
	phaseA := buildFreeDetailPhaseAPrompt(draft, metadata, 11)
	for _, want := range []string{"花瓣实测8原型", "Lorem ipsum", "1+2白缝圆角微距标注", "上1大下2小"} {
		if !strings.Contains(phaseA, want) {
			t.Fatalf("phase A missing Huaban rule %q", want)
		}
	}
	if strings.Contains(phaseA, "已审核知识检索结果") {
		t.Fatalf("phase A must not contain legacy raw-JSON marker")
	}
	bp := freeDetailBlueprintPlan{ProductSummary: "双饮杯", DesignDirection: "花瓣视觉锤", VisualStrategy: "纯白标题带+撞色舞台"}
	normalizeFreeDetailBlueprint(draft, &bp, 11)
	phaseB := buildFreeDetailPhaseBBatchPrompt(draft, metadata, bp, [2]int{1, 2})
	for _, want := range []string{"非对称双行标题带", "Lorem ipsum", "手绘弧形细箭头", "1+2白缝圆角微距标注卡"} {
		if !strings.Contains(phaseB, want) {
			t.Fatalf("phase B missing Huaban rule %q", want)
		}
	}
	if strings.Contains(phaseB, "已审核知识检索结果") {
		t.Fatalf("phase B must not contain legacy raw-JSON marker")
	}
}

func TestAllCategoryFidelityGuardAndFiveLayerConsistencyLocks(t *testing.T) {
	shipped := ecommerceBuiltinKnowledgeEntries()
	foundKB10 := false
	for _, entry := range shipped {
		if entry.ID == "kb10-huaban-product-consistency-lock" {
			foundKB10 = true
			break
		}
	}
	if !foundKB10 {
		t.Fatalf("missing shipped kb10-huaban-product-consistency-lock entry")
	}
	digest := freeDetailKnowledgeDigest([]model.EcommerceKnowledgeEntry{
		{ID: "kb01-dummy", SourceID: "meiye-kb01", KnowledgeDomain: "KB01", Title: "占位", ContentJSON: `{"guidance":"方法"}`},
	})
	if !strings.Contains(digest, "花瓣商业舞台下五重商品一致性硬锁") {
		t.Fatalf("digest missing consistency lock KB entry: %s", digest)
	}
	draft := EcommerceDraft{
		ImageType: "detail", DetailCreationMode: "free", Platform: "tmall",
		ProductName: "Reebok锐步运动户外双肩包", Category: "箱包/背包", Language: "zh-CN", Count: 11,
		AutoPackage: &EcommerceAutoPackage{Slots: make([]ecommercePackageSlot, 11)},
	}
	metadata := map[string]any{"ecommerceFreeDetailKnowledgeDigest": digest}
	phaseA := buildFreeDetailPhaseAPrompt(draft, metadata, 11)
	if !strings.Contains(phaseA, "品类商品一致性红线") || !strings.Contains(phaseA, "全类目自适应法则") {
		t.Fatalf("phase A missing FidelityGuard or adaptive rule")
	}
	bp := freeDetailBlueprintPlan{ProductSummary: "深灰运动双肩包，双拉链前袋与侧网袋", DesignDirection: "户外功能美学", VisualStrategy: "纯白标题带+山野对比"}
	normalizeFreeDetailBlueprint(draft, &bp, 11)
	phaseB := buildFreeDetailPhaseBBatchPrompt(draft, metadata, bp, [2]int{1, 2})
	if !strings.Contains(phaseB, "【品类商品一致性红线（最高优先级）】") || !strings.Contains(phaseB, "【五重商品一致性硬锁") {
		t.Fatalf("phase B missing FidelityGuard or 5-layer lock")
	}
	plan := model.EcommercePlan{ProductSummary: bp.ProductSummary, VisualStrategy: bp.VisualStrategy}
	for _, layout := range []string{"information", "detail-window", "split", "steps", "collage"} {
		page := buildValidFreeDetailPage(2, "detail", "detail", "macro", layout, "product", "高效分区 清晰取物", "前袋与拉链", "平视")
		execPrompt := freeDetailExecutionPromptForRefs(draft, plan, page, nil)
		for _, want := range []string{"【商品本体不可变外观档案", "【品类商品一致性红线】", "【商品本色与形态绝对隔离锁】", "【多格同款零变形铁律】"} {
			if !strings.Contains(execPrompt, want) {
				t.Fatalf("layout %s missing %q", layout, want)
			}
		}
	}
	nonePage := buildValidFreeDetailPage(3, "scene", "none", "eye-level", "collage", "environment", "多元出行氛围", "户外山径", "无")
	noneExec := freeDetailExecutionPromptForRefs(draft, plan, nonePage, nil)
	if strings.Contains(noneExec, "【商品本色与形态绝对隔离锁】") || strings.Contains(noneExec, "【多格同款零变形铁律】") {
		t.Fatalf("productView=none should not emit product fidelity locks")
	}
}

func TestFreeDetailCleanHeaderSuppressesDarkEdgeAndSplitsHeroClosing(t *testing.T) {
	closingPage := buildValidFreeDetailPage(10, "closing", "whole", "eye-level", "quiet-close", "product", "白绿双色一览", "整杯正面", "平视")
	if !freeDetailPageHasCleanHeaderBand(&closingPage) {
		t.Fatalf("expected quiet-close page to suppress dark edge continuity")
	}
	headerPage := buildValidFreeDetailPage(2, "benefit", "detail", "macro", "detail-window", "product", "四处巧设计", "细节微距", "俯视")
	headerPage.Prompt = "顶部18%纯白(#FFFFFF)非对称双行标题带"
	if !freeDetailPageHasCleanHeaderBand(&headerPage) {
		t.Fatalf("expected #FFFFFF header-band page to suppress dark edge continuity")
	}
	bleedPage := buildValidFreeDetailPage(3, "scene", "supporting", "eye-level", "full-scene", "environment", "日常场景", "街拍", "平视")
	bleedPage.Prompt = "满幅城市街景与自然光"
	bleedPage.Composition = "满幅前景虚化构图"
	if freeDetailPageHasCleanHeaderBand(&bleedPage) {
		t.Fatalf("expected full-bleed page without clean header band to keep edge continuity")
	}
	draft := EcommerceDraft{
		ImageType: "detail", DetailCreationMode: "free", Platform: "taobao",
		ProductName: "LUMI 双饮随行杯", Category: "餐饮具/水杯", Language: "zh-CN", Count: 10,
		AutoPackage: &EcommerceAutoPackage{Slots: make([]ecommercePackageSlot, 10)},
	}
	heroPage := buildValidFreeDetailPage(1, "hook", "whole", "front", "editorial", "product", "一杯双饮 随手提", "整杯正面", "正面")
	plan := model.EcommercePlan{ProductSummary: "奶油白鼠尾草绿双饮杯", VisualStrategy: "明暗交替商业棚拍"}
	heroExec := freeDetailExecutionPromptForRefs(draft, plan, heroPage, nil)
	if !strings.Contains(heroExec, "至少10%呼吸留白") {
		t.Fatalf("hero execution prompt missing top breathing rule: %s", heroExec)
	}
	if strings.Contains(heroExec, "内页为顶部18%纯白") {
		t.Fatalf("hero execution prompt must not include inner-page header clause")
	}
	closingExec := freeDetailExecutionPromptForRefs(draft, plan, closingPage, nil)
	if !strings.Contains(closingExec, "严禁画成重色撞色舞台") {
		t.Fatalf("closing execution prompt missing clean light-gray guard: %s", closingExec)
	}
	phaseA := buildFreeDetailPhaseAPrompt(draft, map[string]any{}, 10)
	if !strings.Contains(phaseA, "明暗呼吸节奏") {
		t.Fatalf("phase A missing light/dark breathing rhythm rule")
	}
	bp := freeDetailBlueprintPlan{ProductSummary: "奶油白鼠尾草绿双饮杯", DesignDirection: "花瓣商业视觉", VisualStrategy: "明暗交替商业棚拍"}
	normalizeFreeDetailBlueprint(draft, &bp, 10)
	phaseB := buildFreeDetailPhaseBBatchPrompt(draft, map[string]any{}, bp, [2]int{1, 2})
	if !strings.Contains(phaseB, "明暗呼吸节奏") {
		t.Fatalf("phase B missing light/dark breathing rhythm rule")
	}
}

func TestRegenerateEcommerceExecutionImageAcceptsClientSubmissionID(t *testing.T) {
	svc, db, req := executionFixture(t)
	saveEcommercePackageFixtureImage(t, svc, db, "free-cup", "user")
	saveEcommercePackageFixtureImage(t, svc, db, "gen-screen-1", "user")
	if err := db.Create(&model.Task{
		ID:         "task-screen-1",
		UserID:     "user",
		Type:       "image",
		Status:     model.TaskStatusSucceeded,
		ResultJSON: `{"images":[{"url":"resource:gen-screen-1"}]}`,
	}).Error; err != nil {
		t.Fatal(err)
	}
	draft := req.Draft
	draft.ImageType = "detail"
	draft.DetailCreationMode = "free"
	draft.ReferenceMode = "product"
	draft.ProductName = "LUMI 双饮随行杯"
	draft.Category = "餐饮具/水杯"
	draft.Language = "zh-CN"
	draft.Count = 2
	draft.Ratio = "1:1"
	draft.Resolution = "1k"
	draft.References = []EcommerceReference{{ResourceID: "free-cup", Role: "primary"}}
	draft.AutoPackage = &EcommerceAutoPackage{Slots: []ecommercePackageSlot{{Kind: "detail", Ratio: "1:1"}, {Kind: "detail", Ratio: "1:1"}}}
	draft.Execution = &model.EcommerceExecution{
		ID:         "exec-regen-test",
		Status:     "completed",
		Stage:      "submitted",
		Model:      req.Image.Model,
		ChannelID:  req.Image.ChannelID,
		Parameters: map[string]any{"size": "1:1", "imageResolution": "1k", "count": 1},
	}
	page1 := buildValidFreeDetailPage(1, "hook", "whole", "front", "editorial", "product", "一杯双饮 随手提", "整杯正面", "固定")
	page1.TaskID = "task-screen-1"
	page1.Ratio = "1:1"
	page1.Resolution = "1k"
	page2 := buildValidFreeDetailPage(2, "closing", "whole", "eye-level", "quiet-close", "product", "白绿双色一览", "整杯正面与色点", "固定")
	page2.Ratio = "1:1"
	page2.Resolution = "1k"
	page2.Prompt = "顶部18%纯白(#FFFFFF)非对称双行标题带，下接#F4F4F4浅灰18px圆角一览卡"
	plan := model.EcommercePlan{
		ProductSummary:  "奶油白鼠尾草绿双饮杯",
		DesignDirection: "花瓣商业视觉",
		VisualStrategy:  "明暗交替商业棚拍",
		Images:          []model.EcommercePlanTask{page1, page2},
	}
	draftJSON, _ := json.Marshal(draft)
	planJSON, _ := json.Marshal(plan)
	project := model.EcommerceProject{
		ID:        "proj-regen-idemp",
		UserID:    "user",
		Name:      draft.ProductName,
		Status:    "completed",
		DraftJSON: string(draftJSON),
		PlanJSON:  string(planJSON),
		Revision:  1,
	}
	if err := db.Create(&project).Error; err != nil {
		t.Fatal(err)
	}
	regenReq := EcommerceRegenerateImageRequest{
		ImageID:            "image-2",
		ClientSubmissionID: "regen-screen-2-idemp-001",
		Prompt:             page2.Prompt,
		Copy:               page2.Copy,
		Model:              req.Image.Model,
		ChannelID:          req.Image.ChannelID,
		Ratio:              "1:1",
		Resolution:         "1k",
	}
	_, task1, err := svc.RegenerateEcommerceExecutionImage("user", project.ID, regenReq)
	if err != nil {
		t.Fatalf("expected regenerate with ClientSubmissionID to succeed, got: %v", err)
	}
	if !strings.HasPrefix(task1.ID, "ci-") {
		t.Fatalf("expected idempotent ci- task ID, got %q", task1.ID)
	}
	if strings.Contains(task1.Prompt, "【实际接续参考】") {
		t.Fatalf("expected quiet-close regeneration to omit dark edge continuity reference")
	}
	if !strings.Contains(task1.Prompt, "严禁画成重色撞色舞台") {
		t.Fatalf("expected quiet-close regeneration to include clean light-gray guard")
	}
	_, task2, err := svc.RegenerateEcommerceExecutionImage("user", project.ID, regenReq)
	if err != nil {
		t.Fatalf("expected identical retry to return existing receipt, got: %v", err)
	}
	if task2.ID != task1.ID {
		t.Fatalf("expected idempotent replay to return same task %q, got %q", task1.ID, task2.ID)
	}
	conflictReq := regenReq
	conflictReq.Prompt = page2.Prompt + " 修改版"
	if _, _, err := svc.RegenerateEcommerceExecutionImage("user", project.ID, conflictReq); err == nil {
		t.Fatalf("expected changed prompt with same ClientSubmissionID to be rejected")
	}
}
