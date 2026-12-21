package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"yingce/backend/internal/model"
)

func referenceAnalysisFixture() (EcommerceDraft, ecommercePackageRecognition) {
	zero := 0
	draft := EcommerceDraft{ImageType: "detail", DetailCreationMode: "reference", ReferenceMode: "detail", DetailScreenCount: &zero, Platform: "taobao", Language: "zh-CN", References: []EcommerceReference{{ResourceID: "product", Role: "primary"}}, LayoutReferences: []EcommerceReference{{ResourceID: "layout", Role: "style", Width: 800, Height: 2000}}, AutoPackage: &EcommerceAutoPackage{ReferenceAnalysisVersion: 1, Slots: []ecommercePackageSlot{}}}
	rec := ecommercePackageRecognition{Product: ecommercePackageProduct{ProductName: "保温杯"}, ReferenceSummary: "两个不同高度的灰白背景橙色标题内容屏"}
	for i, bounds := range [][2]float64{{0, .4}, {.4, 1}} {
		top, bottom := int(bounds[0]*2000), int(bounds[1]*2000)
		rec.Outline = append(rec.Outline, ecommercePackageOutline{Title: "外观展示", Description: "保留左侧标题与右侧商品", ReferenceScreen: &model.EcommerceReferenceScreen{SourceResourceID: "layout", ScreenIndex: i + 1, Top: bounds[0], Bottom: bounds[1], Content: "商品与标题", Layout: "橙色标题位于左侧，商品居右", Visual: "灰白背景与黑石台", ProductView: "whole", BottomJoin: "浅灰背景自然延续"}})
		rec.Outline[i].ReferenceScreen.TopPixel = &top
		rec.Outline[i].ReferenceScreen.BottomPixel = &bottom
		rec.Outline[i].ReferenceScreen.TextLayerVersion = 1
	}
	return draft, rec
}

func TestReferenceAnalysisMeasuresScreensAndRejectsMissingCoverage(t *testing.T) {
	draft, rec := referenceAnalysisFixture()
	raw, _ := json.Marshal(rec)
	result := map[string]any{"text": string(raw)}
	if err := (&Service{}).validateReferenceRecognition(draft, result); err != nil {
		t.Fatal(err)
	}
	var got ecommercePackageRecognition
	_ = ecommerceParseJSON(stringValue(result["text"]), &got)
	if got.Outline[0].Ratio != "800:800" || got.Outline[1].Ratio != "800:1200" {
		t.Fatalf("ratios not measured from original pixels: %+v", got.Outline)
	}
	// Missing pixel evidence must never fall back to guessed percentages.
	rec.Outline[0].ReferenceScreen.BottomPixel = nil
	raw, _ = json.Marshal(rec)
	result["text"] = string(raw)
	if err := (&Service{}).validateReferenceRecognition(draft, result); err == nil {
		t.Fatal("guessed normalized boundary accepted")
	}
	_, rec = referenceAnalysisFixture()
	*rec.Outline[1].ReferenceScreen.TopPixel = 1200
	raw, _ = json.Marshal(rec)
	result["text"] = string(raw)
	if err := (&Service{}).validateReferenceRecognition(draft, result); err == nil {
		t.Fatal("missing source section accepted")
	}
}

func TestReferenceAnalysisBindsOwnedReceiptAndRejectsStaleOrChangedRatio(t *testing.T) {
	svc, db, _ := executionFixture(t)
	draft, rec := referenceAnalysisFixture()
	input, _ := json.Marshal(map[string]any{"metadata": map[string]any{"stage": ecommercePackageRecognitionStage, "ecommerceReferenceAnalysisVersion": 1, "ecommerceDraft": draft}, "referenceImages": []model.EcommerceExecutionReference{{ID: "product"}, {ID: "layout"}, {ID: "reading"}}})
	raw, _ := json.Marshal(rec)
	result, _ := json.Marshal(map[string]any{"text": string(raw)})
	task := model.Task{ID: "analysis", UserID: "user", Type: "canvas_text", Status: model.TaskStatusSucceeded, InputJSON: string(input), ResultJSON: string(result)}
	if err := db.Create(&task).Error; err != nil {
		t.Fatal(err)
	}
	draft.Count = 2
	draft.AutoPackage = &EcommerceAutoPackage{ReferenceAnalysisVersion: 1, ReferenceTaskID: "analysis", Slots: []ecommercePackageSlot{{Kind: "detail", Ratio: "1024x1024"}, {Kind: "detail", Ratio: "1024x1536"}}}
	refs, err := svc.bindReferenceAnalysis("user", &draft)
	if err != nil || len(refs) != 3 || refs[2].ID != "reading" {
		t.Fatalf("analysis binding failed: %v %+v", err, refs)
	}
	if *draft.DetailScreenCount != 2 || draft.AutoPackage.Slots[1].ReferenceScreen.Top != .4 {
		t.Fatal("lost locked screen")
	}
	page := model.EcommercePlanTask{ReferenceScreen: &model.EcommerceReferenceScreen{SourceResourceID: "invented"}, Composition: "粉色背景居中", Lighting: "粉色光线", Prompt: "换成粉色装饰海报", MainVisual: "替换为用户商品", SceneAdaptation: "石台改为家居木桌，保留主体占比与文字区"}
	applyEcommercePackageSlot(draft, &page, 1)
	if page.ReferenceScreen.SourceResourceID != "layout" || page.Ratio != "1024x1536" {
		t.Fatal("planner changed locked mapping")
	}
	if page.Composition != rec.Outline[1].ReferenceScreen.Layout || page.Lighting != rec.Outline[1].ReferenceScreen.Visual || strings.Contains(page.Prompt, "粉色") {
		t.Fatal("planner redesigned locked layout or palette")
	}
	if !strings.Contains(page.Prompt, page.SceneAdaptation) || strings.Contains(page.NegativePrompt, "不改变参考背景") {
		t.Fatal("scene adaptation was dropped or contradicted")
	}
	if _, err := svc.bindReferenceAnalysis("other", &draft); err == nil {
		t.Fatal("another owner's analysis accepted")
	}
	// User-selected standard ratios (e.g. 9:16, 3:4) are now allowed for smart fill adaptation.
	draft.AutoPackage.Slots[1].Ratio = "9:16"
	if _, err := svc.bindReferenceAnalysis("user", &draft); err != nil {
		t.Fatalf("user-selected ratio should be accepted for smart fill adaptation: %v", err)
	}
	// Invalid ratio strings are still rejected.
	draft.AutoPackage.Slots[1].Ratio = "invalid-ratio"
	if _, err := svc.bindReferenceAnalysis("user", &draft); err == nil {
		t.Fatal("invalid ratio accepted")
	}
	draft.AutoPackage.Slots[1].Ratio = "2:3"
	draft.LayoutReferences[0].ResourceID = "replacement"
	if _, err := svc.bindReferenceAnalysis("user", &draft); err == nil {
		t.Fatal("stale analysis accepted")
	}
}

func TestReferenceReadingWindowsKeepFourteenProductVariants(t *testing.T) {
	count, err := referenceReadingWindowCount(658, 19573, 24-14-1)
	if err != nil || count != 9 {
		t.Fatalf("14 product photos and full long reference must fit: %d %v", count, err)
	}
	if _, err := referenceReadingWindowCount(658, 19573, 4); err == nil {
		t.Fatal("unreadable overview admitted")
	}
}

func TestReferenceAnalysisBlocksGenerationBeforeBilling(t *testing.T) {
	svc, db, req := executionFixture(t)
	req.Draft.ImageType, req.Draft.DetailCreationMode = "detail", "reference"
	req.Draft.AutoPackage = &EcommerceAutoPackage{ReferenceAnalysisVersion: 1, Slots: []ecommercePackageSlot{{Kind: "detail", Ratio: "1:1"}}}
	var before, after int64
	db.Model(&model.BillingOrder{}).Count(&before)
	_, err := svc.StartEcommerceExecution("user", req)
	if err == nil || !strings.Contains(err.Error(), "自动识别参考图分屏") {
		t.Fatalf("missing analysis admission: %v", err)
	}
	db.Model(&model.BillingOrder{}).Count(&after)
	if after != before {
		t.Fatal("missing analysis created a charge")
	}
}

func TestReferenceAnalysisCannotUseReceiptWithoutVersion(t *testing.T) {
	draft, _ := referenceAnalysisFixture()
	draft.AutoPackage.ReferenceAnalysisVersion = 0
	draft.AutoPackage.ReferenceTaskID = "forged"
	if err := validateEcommercePackageSettings(draft); err == nil {
		t.Fatal("unversioned receipt accepted")
	}
	draft.AutoPackage.ReferenceTaskID = ""
	draft.AutoPackage.Slots = []ecommercePackageSlot{{ReferenceScreen: &model.EcommerceReferenceScreen{SourceResourceID: "forged"}}}
	if err := validateEcommercePackageSettings(draft); err == nil {
		t.Fatal("unversioned crop accepted")
	}
}

func TestReferenceAnalysisDoesNotImportReferencePerformanceClaims(t *testing.T) {
	draft, _ := referenceAnalysisFixture()
	draft.ProductName = "便携水杯"
	page := model.EcommercePlanTask{Copy: "随行保温杯\n1200ml大容量", Prompt: "保持杯身渐变"}
	groundEcommercePageClaims(draft, model.EcommercePlan{}, &page, 0)
	if strings.Contains(page.Copy, "保温") || strings.Contains(page.Copy, "1200") {
		t.Fatal("reference claims reached consumer copy", page.Copy)
	}
	draft.ProductName = "保温杯"
	draft.Specifications = "容量1200ml"
	page.Copy = "保温杯\n1200ml大容量"
	groundEcommercePageClaims(draft, model.EcommercePlan{}, &page, 0)
	if !strings.Contains(page.Copy, "保温") || !strings.Contains(page.Copy, "1200") {
		t.Fatal("confirmed product facts removed")
	}
}

func TestReferenceAnalysisDoesNotPromoteInferredCategoryToSellerEvidence(t *testing.T) {
	draft, _ := referenceAnalysisFixture()
	product := ecommercePackageProduct{ProductName: "OPUS 保温杯", Category: "保温杯/随行水杯", Claims: "粉蓝渐变\n不保温\n高度245cm且保温\n1200ml\n食品级", Specifications: "高度245cm", Materials: "不锈钢\n塑料"}
	groundReferenceRecognizedProduct(draft, &product)
	if product.ProductName != "OPUS 杯" || strings.Contains(product.Category, "保温") || product.Specifications != "" || product.Materials != "" || product.Claims != "粉蓝渐变\n不保温" {
		t.Fatalf("inference became product evidence: %+v", product)
	}
	draft.Claims = "保温"
	draft.Dimensions = "高245cm"
	product.ProductName, product.Specifications = "保温杯", "高度245cm"
	groundReferenceRecognizedProduct(draft, &product)
	if product.ProductName != "保温杯" || product.Specifications != "高度245cm" {
		t.Fatal("seller facts lost")
	}
}

func TestReferenceAnalysisReadsOriginalDimensionsAndSendsReadingWindows(t *testing.T) {
	t.Setenv("CANVAS_REFERENCE_LAYOUT_URL", "http://127.0.0.1:1")
	t.Setenv("CANVAS_LOCAL_THUMBNAILS", "off")
	svc, db, _ := executionFixture(t)
	saveEcommercePackageFixtureImage(t, svc, db, "layout", "user")
	var data bytes.Buffer
	_ = png.Encode(&data, image.NewNRGBA(image.Rect(0, 0, 40, 400)))
	if err := os.WriteFile(filepath.Join(svc.dataDir, "resources", "layout.png"), data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	draft, _ := referenceAnalysisFixture()
	refs, mapping, err := svc.prepareReferenceRecognition("user", &draft, []model.EcommerceExecutionReference{{ID: "product"}, {ID: "layout"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 6 || draft.LayoutReferences[0].Width != 40 || draft.LayoutReferences[0].Height != 400 || !strings.Contains(mapping, "输入图6") {
		t.Fatalf("lost readable original inputs: %d %s", len(refs), mapping)
	}
	for _, ref := range refs[2:] {
		resource, err := svc.repo.ResourceForUser("user", ref.ID)
		if err != nil || resource.Width != 220 || resource.Height < 100 {
			t.Fatalf("bad reading crop: %+v %v", resource, err)
		}
	}
}

func TestReferenceAnalysisCropPreservesExactPixelHeight(t *testing.T) {
	t.Setenv("CANVAS_LOCAL_THUMBNAILS", "off")
	svc, db, _ := executionFixture(t)
	saveEcommercePackageFixtureImage(t, svc, db, "layout", "user")
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewNRGBA(image.Rect(0, 0, 8, 19573))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(svc.dataDir, "resources", "layout.png"), data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	top, bottom := 10695, 11916
	screen := &model.EcommerceReferenceScreen{SourceResourceID: "layout", ScreenIndex: 12, Top: float64(top) / 19573, Bottom: float64(bottom) / 19573, TopPixel: &top, BottomPixel: &bottom}
	id, err := svc.ecommerceExecutionCrop("user", "exact-pixels", screen)
	if err != nil {
		t.Fatal(err)
	}
	resource, err := svc.repo.ResourceForUser("user", id)
	if err != nil || resource.Width != 8 || resource.Height != bottom-top {
		t.Fatalf("pixel crop drift: %+v %v", resource, err)
	}
}

func TestReferenceAnalysisStartExecutionAcceptsSanitizedPublicTaskInput(t *testing.T) {
	svc, db, req := executionFixture(t)
	for _, id := range []string{"product", "layout", "reading"} {
		saveEcommercePackageFixtureImage(t, svc, db, id, "user")
	}
	draft, rec := referenceAnalysisFixture()
	rawInput, _ := json.Marshal(map[string]any{
		"mode": "text",
		"metadata": map[string]any{
			"source":                            "ecommerce-agent",
			"stage":                             ecommercePackageRecognitionStage,
			"ecommerceReferenceAnalysisVersion": 1,
			"ecommerceDraft":                    draft,
		},
		"referenceImages": []map[string]any{
			{"id": "product", "name": "product", "type": "image/*", "storageKey": "resource:product"},
			{"id": "layout", "name": "layout", "type": "image/*", "storageKey": "resource:layout"},
			{"id": "reading", "name": "reading", "type": "image/*", "storageKey": "resource:reading"},
		},
	})
	sanitizedInput := publicTaskInputJSON(string(rawInput))
	if !strings.Contains(sanitizedInput, `"resourceId":"product"`) || strings.Contains(sanitizedInput, `"storageKey"`) {
		t.Fatalf("expected sanitized task input with resourceId only, got %s", sanitizedInput)
	}
	rawRec, _ := json.Marshal(rec)
	result, _ := json.Marshal(map[string]any{"text": string(rawRec)})
	task := model.Task{ID: "sanitized-analysis", UserID: "user", Type: "canvas_text", Status: model.TaskStatusSucceeded, InputJSON: sanitizedInput, ResultJSON: string(result)}
	if err := db.Create(&task).Error; err != nil {
		t.Fatal(err)
	}
	req.Draft.ImageType = "detail"
	req.Draft.DetailCreationMode = "reference"
	req.Draft.ReferenceMode = "detail"
	req.Draft.References = draft.References
	req.Draft.LayoutReferences = draft.LayoutReferences
	two := 2
	req.Draft.Count = 2
	req.Draft.DetailScreenCount = &two
	req.Draft.AutoPackage = &EcommerceAutoPackage{
		ReferenceAnalysisVersion: 1,
		ReferenceTaskID:          "sanitized-analysis",
		Slots: []ecommercePackageSlot{
			{Kind: "detail", Ratio: "3:4"},
			{Kind: "detail", Ratio: "3:4"},
		},
	}
	req.Draft.Ratio = "3:4"
	req.ReferenceImages = []model.EcommerceExecutionReference{
		{ID: "product", StorageKey: "resource:product"},
		{ID: "layout", StorageKey: "resource:layout"},
	}
	req.Image.Parameters["size"] = "3:4"
	project, err := svc.StartEcommerceExecution("user", req)
	if err != nil {
		t.Fatalf("StartEcommerceExecution rejected sanitized recognition input: %v", err)
	}
	var saved EcommerceDraft
	if err := json.Unmarshal([]byte(project.DraftJSON), &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Execution == nil || len(saved.Execution.ReferenceImages) != 3 {
		t.Fatalf("expected 3 bound reference images, got %+v", saved.Execution)
	}
	wantIDs := []string{"product", "layout", "reading"}
	for i, want := range wantIDs {
		got := saved.Execution.ReferenceImages[i]
		if got.ID != want || got.StorageKey != "resource:"+want {
			t.Fatalf("reference[%d] = %+v, want id=%s storageKey=resource:%s", i, got, want, want)
		}
	}
	// Mutating product/layout reference order must still be rejected.
	req.ID = "execution-client-456"
	req.Draft.References = []EcommerceReference{{ResourceID: "layout", Role: "primary"}}
	req.Draft.LayoutReferences = []EcommerceReference{{ResourceID: "product", Role: "style"}}
	if _, err := svc.StartEcommerceExecution("user", req); err == nil {
		t.Fatal("mutated reference order unexpectedly accepted")
	}
}

func TestPublicTaskInputPreservesTwentyFourPackageRecognitionReferences(t *testing.T) {
	refs := make([]map[string]any, 0, 24)
	for i := 1; i <= 24; i++ {
		refID := "ref-" + jsonNumber(i)
		refs = append(refs, map[string]any{"id": refID, "storageKey": "resource:" + refID, "type": "image/*"})
	}
	pkgInput, _ := json.Marshal(map[string]any{
		"mode":            "text",
		"metadata":        map[string]any{"source": "ecommerce-agent", "stage": ecommercePackageRecognitionStage},
		"referenceImages": refs,
	})
	var pkgOut map[string]any
	if err := json.Unmarshal([]byte(publicTaskInputJSON(string(pkgInput))), &pkgOut); err != nil {
		t.Fatal(err)
	}
	pkgRefs, _ := pkgOut["referenceImages"].([]any)
	if len(pkgRefs) != 24 {
		t.Fatalf("package-recognition referenceImages length = %d, want 24", len(pkgRefs))
	}
	genericInput, _ := json.Marshal(map[string]any{
		"mode":            "image",
		"metadata":        map[string]any{"source": "create-page"},
		"referenceImages": refs,
	})
	var genericOut map[string]any
	if err := json.Unmarshal([]byte(publicTaskInputJSON(string(genericInput))), &genericOut); err != nil {
		t.Fatal(err)
	}
	genericRefs, _ := genericOut["referenceImages"].([]any)
	if len(genericRefs) != 20 {
		t.Fatalf("generic referenceImages length = %d, want 20", len(genericRefs))
	}
}

func jsonNumber(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func makeThirteenScreenReferenceDraft(ratio string, withTextRegions bool) EcommerceDraft {
	thirteen := 13
	slots := make([]ecommercePackageSlot, 0, 13)
	for i := 0; i < 13; i++ {
		topPx := i * 1700
		bottomPx := (i + 1) * 1700
		screen := &model.EcommerceReferenceScreen{
			SourceResourceID: "layout-long-1",
			ScreenIndex:      i + 1,
			Top:              float64(i) / 13.0,
			Bottom:           float64(i+1) / 13.0,
			TopPixel:         &topPx,
			BottomPixel:      &bottomPx,
			Width:            1440,
			Height:           1700,
			Content:          fmt.Sprintf("第%d屏内容", i+1),
			Layout:           "居中大标题与产品展示",
			Visual:           "柔和浅底棚拍光",
			ProductView:      "whole",
			BottomJoin:       "浅灰背景自然延续",
		}
		if withTextRegions {
			screen.TextLayerVersion = 1
			screen.TextRegions = []model.EcommerceReferenceTextRegion{
				{
					ID:         fmt.Sprintf("text-%d-1", i+1),
					SourceText: fmt.Sprintf("标题 %d", i+1),
					Confidence: 0.987654,
					Polygon:    [][2]float64{{10, 20}, {200, 20}, {200, 60}, {10, 60}},
				},
			}
		}
		slots = append(slots, ecommercePackageSlot{
			Kind:            "detail",
			Ratio:           ratio,
			Title:           fmt.Sprintf("卖点%d", i+1),
			Description:     fmt.Sprintf("展示第%d屏可见细节", i+1),
			ReferenceScreen: screen,
		})
	}
	return EcommerceDraft{
		ProductName:        "测试键盘",
		Platform:           "douyin",
		Language:           "zh-CN",
		ImageType:          "detail",
		ImageModel:         "gpt-image-1",
		DetailCreationMode: "reference",
		ReferenceMode:      "detail",
		Count:              13,
		Ratio:              ratio,
		Resolution:         "4K",
		DetailScreenCount:  &thirteen,
		References:         []EcommerceReference{{ResourceID: "product-1", Role: "primary"}},
		LayoutReferences:   []EcommerceReference{{ResourceID: "layout-long-1", Role: "style", Width: 1440, Height: 22100}},
		AutoPackage: &EcommerceAutoPackage{
			ReferenceAnalysisVersion: 1,
			ReferenceTaskID:          "analysis-13",
			ReferenceSummary:         "13屏测试参考摘要",
			Slots:                    slots,
		},
	}
}

func TestReferenceDetailPlanningPromptCompactsTextRegions(t *testing.T) {
	// Case A: Smart-fill mode (ratio != source screen ratio) drops textRegions, polygon, confidence, topPixel, sourceResourceId.
	smartDraft := makeThirteenScreenReferenceDraft("2448x3264", true)
	smartPrompt := referenceDetailPlanningPrompt(smartDraft)
	for _, forbidden := range []string{`"textRegions"`, `"polygon"`, `"confidence"`, `"topPixel"`, `"sourceResourceId"`} {
		if strings.Contains(smartPrompt, forbidden) {
			t.Fatalf("smart-fill prompt must not contain %s", forbidden)
		}
	}
	if len(smartDraft.AutoPackage.Slots[0].ReferenceScreen.TextRegions) != 1 || len(smartDraft.AutoPackage.Slots[0].ReferenceScreen.TextRegions[0].Polygon) != 4 {
		t.Fatal("original draft.AutoPackage.Slots TextRegions was mutated")
	}

	// Case B: Exact-ratio text-overlay mode keeps id and sourceText only (no polygon/confidence).
	overlayDraft := makeThirteenScreenReferenceDraft("1440:1700", true)
	overlayPrompt := referenceDetailPlanningPrompt(overlayDraft)
	for _, required := range []string{`"textRegions"`, `"id":"text-1-1"`, `"sourceText":"标题 1"`} {
		if !strings.Contains(overlayPrompt, required) {
			t.Fatalf("overlay prompt missing %s", required)
		}
	}
	for _, forbidden := range []string{`"polygon"`, `"confidence"`, `"topPixel"`, `"sourceResourceId"`} {
		if strings.Contains(overlayPrompt, forbidden) {
			t.Fatalf("overlay prompt must not contain %s", forbidden)
		}
	}
}

func TestReferenceDetailLockedPlanningForcesThinkingOff(t *testing.T) {
	svc, _, _ := executionFixture(t)
	draft := makeThirteenScreenReferenceDraft("2448x3264", true)
	input := map[string]any{"mode": "text", "textOptions": map[string]any{"thinkingLevel": "medium"}}
	metadata := map[string]any{"source": "ecommerce-agent", "stage": "planning"}
	prompt, err := svc.prepareReferenceDetailPackage(draft, input, metadata)
	if err != nil {
		t.Fatal(err)
	}
	if locked, _ := metadata["ecommerceReferenceLockedPlanning"].(bool); !locked {
		t.Fatal("expected ecommerceReferenceLockedPlanning=true")
	}
	if strings.TrimSpace(stringValue(metadata["ecommerceReferenceKnowledge"])) == "" {
		t.Fatal("expected ecommerceReferenceKnowledge to be populated")
	}
	if strings.Contains(prompt, `"polygon"`) || strings.Contains(prompt, `"textRegions"`) {
		t.Fatal("prepared smart-fill prompt still contained OCR regions")
	}
	body := map[string]any{"model": "deepseek-v4.1-flash-1017"}
	genInput := canvasGenerationInput{
		Mode:        "text",
		Config:      providerConfig{Model: "deepseek-v4.1-flash-1017", InterfaceType: "deepseek-chat"},
		Metadata:    metadata,
		TextOptions: canvasTextOptions{ThinkingLevel: ThinkingLevelOff},
	}
	fields := applyEcommerceRecognitionThinking(body, genInput, "chat-completion")
	if len(fields) != 1 || fields[0] != "thinking" {
		t.Fatalf("expected thinking field injection, got %v", fields)
	}
	thinkingCfg, _ := body["thinking"].(map[string]interface{})
	if thinkingCfg["type"] != "disabled" {
		t.Fatalf("expected thinking.type=disabled, got %#v", body["thinking"])
	}
}

func TestRunEcommerceReferencePlanningBatchesMergesThirteenScreens(t *testing.T) {
	t.Setenv("CANVAS_ALLOWED_PRIVATE_UPSTREAM_HOSTS", "127.0.0.1")
	var mu sync.Mutex
	var prompts []string
	var thinkingTypes []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode request: %v", err)
			return
		}
		thinking, _ := req["thinking"].(map[string]any)
		tType, _ := thinking["type"].(string)
		msgs, _ := req["messages"].([]any)
		userMsg, _ := msgs[0].(map[string]any)
		promptText, _ := userMsg["content"].(string)
		mu.Lock()
		prompts = append(prompts, promptText)
		thinkingTypes = append(thinkingTypes, tType)
		mu.Unlock()
		var start, end int
		if _, err := fmt.Sscanf(promptText[strings.Index(promptText, "本次只输出第 "):], "本次只输出第 %d–%d 屏：", &start, &end); err != nil {
			t.Errorf("failed to parse batch range from prompt: %v", err)
			http.Error(w, "bad prompt", http.StatusBadRequest)
			return
		}
		images := make([]map[string]any, 0, end-start+1)
		for i := start; i <= end; i++ {
			images = append(images, map[string]any{
				"id":               fmt.Sprintf("image-%d", i),
				"imageType":        "detail",
				"theme":            fmt.Sprintf("主题%d", i),
				"mainVisual":       fmt.Sprintf("替换第%d屏主体为黑灰紫键盘", i),
				"performanceAngle": "可见设计｜展示键盘外观细节",
				"sceneAdaptation":  "纯细节屏，不额外添加场景",
				"copy":             fmt.Sprintf("第%d屏标题\n简洁卖点%d", i, i),
				"bottomJoin":       "深灰渐变自然衔接下一屏",
			})
		}
		planJSON, _ := json.Marshal(map[string]any{
			"productSummary": "黑灰紫75%键盘",
			"confirmedFacts": []string{"75%配列"},
			"uncertainFacts": []string{},
			"qualityChecks":  []string{"保持真实比例"},
			"images":         images,
		})
		resp, _ := json.Marshal(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{"content": string(planJSON)}},
			},
		})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(resp)
	}))
	defer server.Close()

	svc, _, _ := executionFixture(t)
	draft := makeThirteenScreenReferenceDraft("2448x3264", true)
	input := canvasGenerationInput{
		Mode:   "text",
		Prompt: "base",
		Config: providerConfig{
			BaseURL:       server.URL,
			APIKey:        "test-key",
			Model:         "deepseek-v4.1-flash-1017",
			InterfaceType: "chat-completion",
		},
		TextOptions: canvasTextOptions{ThinkingLevel: ThinkingLevelOff},
		Metadata: map[string]any{
			"source":                             "ecommerce-agent",
			"stage":                              "planning",
			"ecommerceAgentAdapter":              "workbench-v1",
			"ecommerceDraft":                     draft,
			"ecommerceReferenceLockedPlanning":   true,
			"ecommerceReferenceKnowledge":        "[]",
			"ecommerceReferenceTextOverlay":      false,
			"requireDetailProductView":           true,
			"ecommerceAutoPackage":               true,
		},
	}
	gotDraft, ok := ecommerceReferencePlanningBatchable(input)
	if !ok {
		t.Fatal("expected 13-screen locked reference draft to be batchable")
	}
	result, err := runEcommerceReferencePlanningBatches(context.Background(), input, gotDraft)
	if err != nil {
		t.Fatal(err)
	}
	if len(prompts) != 3 {
		t.Fatalf("expected 3 parallel batch requests, got %d", len(prompts))
	}
	for i, tt := range thinkingTypes {
		if tt != "disabled" {
			t.Fatalf("batch %d thinking.type = %q, want disabled", i+1, tt)
		}
	}
	for i, p := range prompts {
		if !strings.Contains(p, "【全套分屏总览（仅防跨屏重复，本次不输出其他屏）】") {
			t.Fatalf("batch %d missing whole-set overview", i+1)
		}
		if strings.Contains(p, `"polygon"`) || strings.Contains(p, `"textRegions"`) {
			t.Fatalf("batch %d prompt leaked OCR regions", i+1)
		}
	}
	var merged model.EcommercePlan
	if err := ecommerceParseJSON(stringValue(result["text"]), &merged); err != nil {
		t.Fatal(err)
	}
	if len(merged.Images) != 13 {
		t.Fatalf("merged image count = %d, want 13", len(merged.Images))
	}
	if merged.ConfirmedFacts == nil || merged.UncertainFacts == nil || merged.QualityChecks == nil {
		t.Fatalf("merged slices must be non-nil: %+v", merged)
	}
	for i, img := range merged.Images {
		if img.ID != fmt.Sprintf("image-%d", i+1) {
			t.Fatalf("image[%d].ID = %q, want image-%d", i, img.ID, i+1)
		}
	}
	if err := svc.validateEcommerceWorkbenchPlan("user", input, result, false); err != nil {
		t.Fatalf("merged plan failed validateEcommerceWorkbenchPlan: %v", err)
	}
}

func TestReferenceDetailImagePromptEnforcesProductPaletteAndPlannedSeam(t *testing.T) {
	two := 2
	draft := EcommerceDraft{
		ProductName:        "黑灰紫75%键盘",
		Platform:           "douyin",
		Language:           "zh-CN",
		ImageType:          "detail",
		ImageModel:         "gpt-image-1",
		DetailCreationMode: "reference",
		ReferenceMode:      "detail",
		Count:              2,
		Ratio:              "3:4",
		Resolution:         "4K",
		Style:              "主底色#14151C，辅色#1F2230，电光紫#7C4DFF点缀，接缝底色#14151C",
		DetailScreenCount:  &two,
		References:         []EcommerceReference{{ResourceID: "prod-1", Role: "primary"}},
		LayoutReferences:   []EcommerceReference{{ResourceID: "layout-1", Role: "style", Width: 1440, Height: 3400}},
		AutoPackage: &EcommerceAutoPackage{
			ReferenceAnalysisVersion: 1,
			ReferenceTaskID:          "analysis-2",
			Slots:                    []ecommercePackageSlot{{Kind: "detail", Ratio: "3:4"}, {Kind: "detail", Ratio: "3:4"}},
		},
	}
	page1 := model.EcommercePlanTask{
		ID:         "image-1",
		ImageType:  "detail",
		Ratio:      "3:4",
		BottomJoin: "底部8%平滑收束为统一纯色#14151C，无波浪",
		ReferenceScreen: &model.EcommerceReferenceScreen{
			SourceResourceID: "layout-1",
			ScreenIndex:      1,
			Width:            1440,
			Height:           1700,
			TextLayerVersion: 1,
			Content:          "首屏高光",
			Layout:           "居中大标题",
			Visual:           "暖黄与草绿分区",
			BottomJoin:       "黄色波浪衔接草绿底",
			ResourceID:       "crop-1",
			ProductView:      "whole",
		},
	}
	page2 := model.EcommercePlanTask{
		ID:          "image-2",
		ImageType:   "detail",
		Ratio:       "3:4",
		Prompt:      "展示键盘细节",
		Composition: "左右分栏",
		MainVisual:  "黑灰紫键盘局部",
		Copy:        "细节尽显",
		BottomJoin:  "底部8%平滑收束为统一纯色#14151C",
		ReferenceScreen: &model.EcommerceReferenceScreen{
			SourceResourceID: "layout-1",
			ScreenIndex:      2,
			Width:            1440,
			Height:           1700,
			TextLayerVersion: 1,
			Content:          "细节卖点",
			Layout:           "左右分栏",
			Visual:           "暖黄与草绿分区",
			BottomJoin:       "黄色波浪衔接草绿底",
			ResourceID:       "crop-2",
			ProductView:      "detail",
		},
	}
	plan := model.EcommercePlan{Images: []model.EcommercePlanTask{page1, page2}}
	refs := ecommerceExecutionReferencesForSlot(draft, &page2, 1)
	prompt := ecommerceExecutionImagePromptForRefs(draft, plan, page2, refs)
	for _, want := range []string{
		"【全套商品统一配色（最高优先级，覆盖参考裁片原色）】",
		"#14151C",
		"【上边缘衔接】底部8%平滑收束为统一纯色#14151C，无波浪",
		"【下边缘衔接】底部8%平滑收束为统一纯色#14151C",
		"【无缝拼接硬性规则】",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("reference detail prompt missing %q\nprompt:\n%s", want, prompt)
		}
	}
	for _, forbidden := range []string{
		"商品图只决定商品身份，不决定背景色或强调色",
		"不能据此把整套背景改成商品颜色",
		"背景与卡片不改",
		"黄色波浪衔接草绿底",
		"当前屏空白版式底板",
	} {
		if strings.Contains(prompt, forbidden) {
			t.Fatalf("reference detail prompt must not contain %q\nprompt:\n%s", forbidden, prompt)
		}
	}
}

func TestPackageRecognitionPromptGuardsAgainstPartHallucination(t *testing.T) {
	svc, _, _ := executionFixture(t)
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	res, err := svc.UploadResourceFile("user", "keyboard.png", int64(buf.Len()), "image", 8, 8, 0, bytes.NewReader(buf.Bytes()), "rec-prod-key")
	if err != nil {
		t.Fatal(err)
	}
	draft := EcommerceDraft{
		ImageType:  "detail",
		Platform:   "douyin",
		Language:   "zh-CN",
		Count:      1,
		References: []EcommerceReference{{ResourceID: res.ID, Role: "primary"}},
		AutoPackage: &EcommerceAutoPackage{
			Slots: []ecommercePackageSlot{{Kind: "detail", Ratio: "3:4"}},
		},
	}
	input := map[string]any{"mode": "text"}
	metadata := map[string]any{"ecommerceDraft": draft}
	prompt, err := svc.prepareEcommercePackageRecognition("user", input, metadata)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"全套上下屏接缝共用底色色值",
		"绝不能把印有圆形图案的方形键帽或普通平面按键误判为旋钮",
		"空格键、机身、面板、包装与角落上的清晰品牌名",
		"严禁提取或保留任何“AI生成”“含AI生成”",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("package recognition prompt missing %q", want)
		}
	}
}

func TestStripEcommerceAIWatermarksFromRecognitionAndPlan(t *testing.T) {
	recognized := ecommercePackageRecognition{
		Product: ecommercePackageProduct{
			ProductName:  "AI生成圣诞驯鹿毛绒公仔",
			Category:     "毛绒公仔",
			PrintedTexts: "含AI生成, MERRY",
			Claims:       "含AI生成\n柔软亲肤",
		},
		Outline: []ecommercePackageOutline{
			{
				Title:       "首屏高光",
				Description: "右上角保留新品标签，去掉含AI生成",
				ReferenceScreen: &model.EcommerceReferenceScreen{
					SourceCopy: "豆包AI生成\n萌趣驯鹿",
				},
			},
		},
	}
	rawRec, err := json.Marshal(recognized)
	if err != nil {
		t.Fatal(err)
	}
	res := map[string]any{"text": string(rawRec)}
	draft := EcommerceDraft{
		ImageType:  "detail",
		Platform:   "douyin",
		Language:   "zh-CN",
		Count:      1,
		References: []EcommerceReference{{ResourceID: "p1", Role: "primary"}},
		AutoPackage: &EcommerceAutoPackage{
			Slots: []ecommercePackageSlot{{Kind: "detail", Ratio: "3:4"}},
		},
	}
	if err := validateEcommercePackageRecognition(draft, res); err != nil {
		t.Fatal(err)
	}
	var cleaned ecommercePackageRecognition
	if err := json.Unmarshal([]byte(stringValue(res["text"])), &cleaned); err != nil {
		t.Fatal(err)
	}
	if cleaned.Product.ProductName != "圣诞驯鹿毛绒公仔" {
		t.Fatalf("productName = %q", cleaned.Product.ProductName)
	}
	if cleaned.Product.PrintedTexts != "MERRY" {
		t.Fatalf("printedTexts = %q", cleaned.Product.PrintedTexts)
	}
	if cleaned.Product.Claims != "柔软亲肤" {
		t.Fatalf("claims = %q", cleaned.Product.Claims)
	}
	if strings.Contains(cleaned.Outline[0].ReferenceScreen.SourceCopy, "AI生成") {
		t.Fatalf("sourceCopy still has watermark: %q", cleaned.Outline[0].ReferenceScreen.SourceCopy)
	}

	plan := model.EcommercePlan{
		ProductSummary: "AI生成圣诞驯鹿毛绒公仔",
		Images: []model.EcommercePlanTask{
			{
				Copy: "萌趣驯鹿\n含AI生成\nGenerated by AI",
				ReferenceCopy: []model.EcommerceReferenceCopy{
					{ID: "t1", Text: "含AI生成"},
					{ID: "t2", Text: "萌趣驯鹿"},
				},
				Prompt: "展示圣诞驯鹿公仔，角标含AI生成",
			},
		},
	}
	sanitizeEcommercePlanWatermarks(&plan)
	if strings.Contains(plan.ProductSummary, "AI生成") {
		t.Fatalf("productSummary still has watermark: %q", plan.ProductSummary)
	}
	if plan.Images[0].Copy != "萌趣驯鹿" {
		t.Fatalf("copy = %q", plan.Images[0].Copy)
	}
	if plan.Images[0].ReferenceCopy[0].Text != "" || plan.Images[0].ReferenceCopy[1].Text != "萌趣驯鹿" {
		t.Fatalf("referenceCopy = %#v", plan.Images[0].ReferenceCopy)
	}
	if strings.Contains(plan.Images[0].Prompt, "AI生成") {
		t.Fatalf("prompt still has watermark: %q", plan.Images[0].Prompt)
	}
}

func TestReferenceSpecScreenWithDiagramKeepsProductPhoto(t *testing.T) {
	draft := EcommerceDraft{
		ImageType:          "detail",
		DetailCreationMode: "reference",
		ReferenceMode:      "detail",
		Platform:           "douyin",
		Language:           "zh-CN",
		Count:              1,
		References:         []EcommerceReference{{ResourceID: "reindeer-1", Role: "primary"}},
		LayoutReferences:   []EcommerceReference{{ResourceID: "layout-1", Role: "layout"}},
		AutoPackage: &EcommerceAutoPackage{
			ReferenceAnalysisVersion: 1,
			ReferenceTaskID:          "analysis-reindeer",
			Slots:                    []ecommercePackageSlot{{Kind: "detail", Ratio: "3:4"}},
		},
	}
	specPage := model.EcommercePlanTask{
		ID:         "image-8",
		ImageType:  "detail",
		Ratio:      "3:4",
		MainVisual: "底部放置两只圣诞驯鹿尺寸对比示意图",
		Prompt:     "在参考版式内替换商品及批准文案；商品内容：底部尺寸示意图",
		ReferenceScreen: &model.EcommerceReferenceScreen{
			SourceResourceID: "layout-1",
			ScreenIndex:      8,
			Width:            1080,
			Height:           1440,
			Content:          "宝贝信息与尺寸规格",
			Layout:           "上方参数表，下方双款商品示意图",
			Visual:           "浅米底色卡片",
			ResourceID:       "crop-8",
			ProductView:      "none",
		},
	}
	refs := ecommerceExecutionReferencesForSlot(draft, &specPage, 0)
	foundProduct := false
	for _, ref := range refs {
		if ref.ResourceID == "reindeer-1" {
			foundProduct = true
		}
	}
	if !foundProduct {
		t.Fatalf("expected product photo reindeer-1 to be kept on spec diagram screen, got %#v", refs)
	}
	prompt := ecommerceExecutionImagePromptForRefs(draft, model.EcommercePlan{Images: []model.EcommercePlanTask{specPage}}, specPage, refs)
	for _, want := range []string{
		"必须使用输入商品图中的本商品真实外观等比替换",
		"【严禁AI水印】",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q\n%s", want, prompt)
		}
	}
	if strings.Contains(prompt, "本屏商品不出镜") {
		t.Fatalf("spec diagram prompt must not say product is hidden:\n%s", prompt)
	}

	// Explicit pure icon/text screen without diagram cues still hides the product photo.
	pureIconPage := model.EcommercePlanTask{
		ID:         "image-2",
		ImageType:  "detail",
		Ratio:      "3:4",
		MainVisual: "纯图标展示四个服务说明",
		ReferenceScreen: &model.EcommerceReferenceScreen{
			SourceResourceID: "layout-1",
			ScreenIndex:      2,
			Content:          "纯文字服务说明",
			Layout:           "四宫格纯图标卡片，商品不出镜",
			ResourceID:       "crop-2",
			ProductView:      "none",
		},
	}
	iconRefs := ecommerceExecutionReferencesForSlot(draft, &pureIconPage, 0)
	for _, ref := range iconRefs {
		if ref.ResourceID == "reindeer-1" {
			t.Fatalf("expected pure icon screen to drop product photo, got %#v", iconRefs)
		}
	}
}
