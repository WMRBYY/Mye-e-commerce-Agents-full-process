package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"yingce/backend/internal/model"
	protocolcontract "yingce/backend/internal/protocol"
)

func TestEcommerceRecognitionForcesThinkingOff(t *testing.T) {
	t.Setenv("AI_MODE", "disabled")
	svc, db, _, _ := ecommerceCreationTestService(t)
	setting := EcommerceOrchestrationSetting{
		Version:  1,
		Vision:   EcommerceOrchestrationRole{Model: EcommerceOrchestrationModel{ChannelModelID: "cm"}, ThinkingLevel: "medium"},
		Director: EcommerceOrchestrationRole{Model: EcommerceOrchestrationModel{ChannelModelID: "cm"}, ThinkingLevel: "deep"},
	}
	encoded, _ := json.Marshal(setting)
	if err := svc.repo.SaveSystemSetting(&model.SystemSetting{Key: ecommerceOrchestrationSettingKey, ValueJSON: string(encoded)}); err != nil {
		t.Fatal(err)
	}
	_ = db
	// Verify applyEcommerceRecognitionThinking emits disable flags cleanly.
	cases := []struct {
		modelName string
		wantField string
	}{
		{"deepseek-v4.1-flash-1017", "thinking"},
		{"qwen3.8-omni-flash", "reasoning_effort"},
		{"qwen3.8-flash", "enable_thinking"},
	}
	for _, tc := range cases {
		body := map[string]any{}
		input := canvasGenerationInput{
			Config:      providerConfig{Model: tc.modelName},
			TextOptions: canvasTextOptions{ThinkingLevel: ThinkingLevelOff},
			Metadata:    map[string]any{"source": "ecommerce-agent", "stage": ecommercePackageRecognitionStage},
		}
		fields := applyEcommerceRecognitionThinking(body, input, protocolcontract.TextWireChatCompletion)
		if len(fields) != 1 || fields[0] != tc.wantField {
			t.Fatalf("model %s injected fields = %v, want [%s]", tc.modelName, fields, tc.wantField)
		}
		if _, ok := body[tc.wantField]; !ok {
			t.Fatalf("model %s missing field %s in body: %#v", tc.modelName, tc.wantField, body)
		}
	}
}

func TestEcommerceRecognitionStripsThinkingParamOn400(t *testing.T) {
	allowLoopbackProviderTest(t)
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if n == 1 {
			if _, has := body["thinking"]; !has {
				t.Errorf("first call expected thinking field, got %#v", body)
			}
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"unknown parameter: thinking"}}`))
			return
		}
		if _, has := body["thinking"]; has {
			t.Errorf("retry call should have stripped thinking field, got %#v", body)
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"product\":{\"productName\":\"键盘\",\"category\":\"外设\"},\"outline\":[]}"}}]}`))
	}))
	defer srv.Close()

	input := canvasGenerationInput{
		Mode:   "text",
		Prompt: "test",
		Config: providerConfig{
			BaseURL:       srv.URL,
			APIKey:        "k",
			Model:         "deepseek-v4.1-flash-1017",
			InterfaceType: "chat-completion",
		},
		TextOptions: canvasTextOptions{ThinkingLevel: ThinkingLevelOff},
		Metadata:    map[string]any{"source": "ecommerce-agent", "stage": ecommercePackageRecognitionStage},
	}
	res, err := runTextTask(context.Background(), input)
	if err != nil {
		t.Fatalf("expected strip+retry recovery to succeed, got: %v", err)
	}
	if atomic.LoadInt32(&calls) != 2 {
		t.Fatalf("expected 2 HTTP calls, got %d", calls)
	}
	if !strings.Contains(stringValue(res["text"]), "键盘") {
		t.Fatalf("unexpected response: %#v", res)
	}
}

func TestNormalizeReferenceRecognitionSynthesizesSummaryAndSnapsBoundaries(t *testing.T) {
	draft, rec := referenceAnalysisFixture()
	rec.ReferenceSummary = ""
	// Simulate minor LLM drift in pixel boundaries.
	t1, b1 := 5, 795
	t2, b2 := 802, 1990
	rec.Outline[0].ReferenceScreen.TopPixel = &t1
	rec.Outline[0].ReferenceScreen.BottomPixel = &b1
	rec.Outline[1].ReferenceScreen.TopPixel = &t2
	rec.Outline[1].ReferenceScreen.BottomPixel = &b2
	raw, _ := json.Marshal(rec)
	result := map[string]any{"text": string(raw)}

	if !normalizeEcommerceRecognitionResult(draft, result) {
		t.Fatal("expected normalization to succeed")
	}
	if err := (&Service{}).validateReferenceRecognition(draft, result); err != nil {
		t.Fatalf("expected validated recognition after normalization, got: %v", err)
	}
	var got ecommercePackageRecognition
	if err := ecommerceParseJSON(stringValue(result["text"]), &got); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(got.ReferenceSummary) == "" {
		t.Fatal("expected synthesized referenceSummary")
	}
	if *got.Outline[0].ReferenceScreen.TopPixel != 0 || *got.Outline[1].ReferenceScreen.BottomPixel != 2000 {
		t.Fatalf("boundaries not snapped to source extents: %+v", got.Outline)
	}
	if *got.Outline[0].ReferenceScreen.BottomPixel != *got.Outline[1].ReferenceScreen.TopPixel {
		t.Fatalf("boundaries not contiguous: %+v", got.Outline)
	}
}

func TestNormalizeFreeRecognitionPadsAndTrimsOutline(t *testing.T) {
	slots := make([]ecommercePackageSlot, 6)
	for i := range slots {
		slots[i] = ecommercePackageSlot{Kind: "detail", Ratio: "3:4"}
	}
	draft := EcommerceDraft{
		ImageType:          "detail",
		DetailCreationMode: "free",
		Count:              6,
		AutoPackage:        &EcommerceAutoPackage{Slots: slots},
	}
	rec := ecommercePackageRecognition{
		Product: ecommercePackageProduct{ProductName: "机械键盘", Category: "数码外设"},
		Outline: []ecommercePackageOutline{
			{Title: "首屏高光", Description: "紫黑键盘悬浮主视觉"},
			{Title: "", Description: ""},
		},
	}
	raw, _ := json.Marshal(rec)
	result := map[string]any{"text": string(raw)}

	if !normalizeEcommerceRecognitionResult(draft, result) {
		t.Fatal("expected free recognition normalization to succeed")
	}
	if err := validateEcommercePackageRecognition(draft, result); err != nil {
		t.Fatalf("expected free recognition validation to pass, got: %v", err)
	}
	var got ecommercePackageRecognition
	_ = ecommerceParseJSON(stringValue(result["text"]), &got)
	if len(got.Outline) != 6 {
		t.Fatalf("expected outline padded to 6, got %d", len(got.Outline))
	}
	for i, page := range got.Outline {
		if strings.TrimSpace(page.Title) == "" || strings.TrimSpace(page.Description) == "" {
			t.Fatalf("outline item %d has empty title/description: %+v", i, page)
		}
	}
}

func TestRepairTruncatedRecognitionJSON(t *testing.T) {
	truncated := `{"product":{"productName":"机械键盘","category":"数码外设"},"referenceSummary":"暗色科技风","outline":[{"title":"首屏","description":"主视觉"},{"title":"细节","description":"未完`
	res := map[string]any{"text": truncated}
	rec, ok := extractRecognitionCandidate(res)
	if !ok {
		t.Fatal("expected truncated recognition JSON to be recovered")
	}
	if rec.Product.ProductName != "机械键盘" || len(rec.Outline) != 1 {
		t.Fatalf("unexpected recovered recognition: %+v", rec)
	}
}

func TestSmartRatioAdaptationSkipsOverlayAndAddsSeamlessPrompt(t *testing.T) {
	draft, rec := referenceAnalysisFixture()
	rec.Outline[0].ReferenceScreen.Width, rec.Outline[0].ReferenceScreen.Height = 800, 800
	rec.Outline[1].ReferenceScreen.Width, rec.Outline[1].ReferenceScreen.Height = 800, 1200
	draft.AutoPackage = &EcommerceAutoPackage{
		ReferenceAnalysisVersion: 1,
		ReferenceTaskID:          "analysis-1",
		Slots: []ecommercePackageSlot{
			{Kind: "detail", Ratio: "3:4", ReferenceScreen: rec.Outline[0].ReferenceScreen},
			{Kind: "detail", Ratio: "3:4", ReferenceScreen: rec.Outline[1].ReferenceScreen},
		},
	}
	if usesReferenceTextOverlay(draft, "3:4", rec.Outline[0].ReferenceScreen) {
		t.Fatal("3:4 ratio on 800:800 screen should not use exact pixel text overlay")
	}
	if !usesReferenceTextOverlay(draft, "1:1", rec.Outline[0].ReferenceScreen) {
		t.Fatal("1:1 ratio on 800:800 screen with TextLayerVersion=1 should use exact pixel text overlay")
	}
	if err := validateReferenceCopy(draft, model.EcommercePlanTask{Ratio: "3:4", ReferenceScreen: rec.Outline[0].ReferenceScreen}, 0); err != nil {
		t.Fatalf("smart ratio mode must skip strict OCR slot copy validation: %v", err)
	}
	pkgPrompt := ecommercePackageImagePrompt(draft, 0)
	if !strings.Contains(pkgPrompt, "智能比例适配") || !strings.Contains(pkgPrompt, "无接缝长图衔接") {
		t.Fatalf("expected smart ratio & seamless stitching directives, got: %s", pkgPrompt)
	}
}
