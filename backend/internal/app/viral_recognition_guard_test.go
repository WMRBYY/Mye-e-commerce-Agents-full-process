package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"yingce/backend/internal/model"
)

func TestSanitizeRecognizedViralCreativeBriefHandlesCompositeAndAlienScienceMediums(t *testing.T) {
	p := VideoReplicationParameters{
		Workspace:     "script",
		TargetSeconds: 30,
		Viral: &ViralPlanOptions{
			Stage:      "recognize",
			Mode:       "studio",
			StudioFlow: true,
			Scene:      "电商带货",
			StudioChoices: viralStudioChoices{
				Style: "science-commerce",
			},
			Supplement: "本产品为宠物玩具，围绕外星人科普带货的角度生成抖音爆款视频",
		},
	}
	insight := ViralInsight{Name: "松鼠毛绒跳跳玩具", Category: "宠物玩具"}

	cases := []struct {
		name       string
		rawMedium  string
		wantMedium string
	}{
		{name: "live action plus hologram", rawMedium: "生活实拍结合科幻扫描光与全息示意", wantMedium: "mixed"},
		{name: "live action plus cgi", rawMedium: "真人实拍+CG特效", wantMedium: "mixed"},
		{name: "copied schema enum list", rawMedium: "live-action|animation-2d|animation-3d|stop-motion|mixed|unknown", wantMedium: "mixed"},
		{name: "3d cg render", rawMedium: "三维CG渲染动画", wantMedium: "animation-3d"},
		{name: "2d hand drawn", rawMedium: "二维手绘卡通动画", wantMedium: "animation-2d"},
		{name: "clay stop motion", rawMedium: "黏土定格动画", wantMedium: "stop-motion"},
		{name: "pure pet live filming", rawMedium: "室内宠物手持实拍", wantMedium: "live-action"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := &ViralCreativeBrief{
				Version:     0, // Model omitted version
				Genre:       strings.Repeat("科幻科普宠物品鉴", 90),
				Medium:      tc.rawMedium,
				VisualStyle: "",
				Preserve:    []string{"松鼠三视图造型", "松鼠三视图造型"},
				// Hallucinated invalid evidence on an image-only project (!hasVideo)
				Evidence: []ViralCreativeEvidence{{Video: 0, Start: 0, End: 0, Observation: "图片1", Confidence: "高"}},
			}
			sanitized := sanitizeRecognizedViralCreativeBrief(raw, p, nil, nil, insight)
			if sanitized == nil {
				t.Fatal("expected non-nil sanitized brief")
			}
			if sanitized.Medium != tc.wantMedium {
				t.Fatalf("medium %q -> got %q, want %q", tc.rawMedium, sanitized.Medium, tc.wantMedium)
			}
			if len(sanitized.Evidence) != 0 {
				t.Fatalf("image-only project must clear hallucinated evidence, got %+v", sanitized.Evidence)
			}
			if err := validateViralCreativeBrief(sanitized); err != nil {
				t.Fatalf("validateViralCreativeBrief rejected sanitized brief: %v", err)
			}
		})
	}

	// Nil CreativeBrief from model must also synthesize a valid brief instead of failing recognition.
	synthesized := sanitizeRecognizedViralCreativeBrief(nil, p, nil, nil, insight)
	if err := validateViralCreativeBrief(synthesized); err != nil {
		t.Fatalf("nil brief synthesis failed validation: %v", err)
	}
	if synthesized.Medium != "mixed" || synthesized.Genre == "" || synthesized.VisualStyle == "" {
		t.Fatalf("unexpected synthesized brief: %+v", synthesized)
	}
}

func TestResolveViralMaterialDescriptionsHandlesZeroBasedAndPositionalIndices(t *testing.T) {
	products := []model.VideoReplicationAsset{
		{ResourceID: "res-1", Category: model.VideoReplicationAssetProductImage, Name: "squirrel.png"},
		{ResourceID: "res-2", Category: model.VideoReplicationAssetViralReference, Name: "scene.png"},
	}
	// 0-based indices must preserve exact image order without off-by-one theft
	raw := []viralRecognizedMaterial{
		{Index: 0, Description: "三视图展示一只棕色松鼠造型毛绒玩具"},
		{Index: 1, Description: "人物穿蓝色夹克"},
	}
	descs, complete := resolveViralMaterialDescriptions(raw, products, 0, 2)
	if !complete {
		t.Fatalf("expected complete descriptions, got %v", descs)
	}
	if descs[0] != "三视图展示一只棕色松鼠造型毛绒玩具" || descs[1] != "人物穿蓝色夹克" {
		t.Fatalf("expected verbatim descriptions in exact order, got %v", descs)
	}

	// Batch 2 (start=8, end=10) with batch-relative 1-based indices (1, 2)
	batchProducts := make([]model.VideoReplicationAsset, 10)
	for i := range batchProducts {
		batchProducts[i] = model.VideoReplicationAsset{ResourceID: "r", Category: model.VideoReplicationAssetProductImage}
	}
	batchRaw := []viralRecognizedMaterial{
		{Index: 1, Description: "【商品】正面细节"},
		{Index: 2, Description: "【商品】背面细节"},
	}
	batchDescs, batchComplete := resolveViralMaterialDescriptions(batchRaw, batchProducts, 8, 10)
	if !batchComplete || batchDescs[0] != "【商品】正面细节" || batchDescs[1] != "【商品】背面细节" {
		t.Fatalf("batch-relative indices failed: complete=%v descs=%v", batchComplete, batchDescs)
	}
}

func TestCallViralRecognitionProfileRetriesNonStreamingOnIncompleteFirstPass(t *testing.T) {
	svc, _, _, _ := creationTestService(t)
	t.Setenv("CANVAS_ALLOWED_PRIVATE_UPSTREAM_HOSTS", "127.0.0.1")
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if n == 1 {
			// Simulate truncated/invalid JSON on streaming pass 1
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"materials\":[]"}}]} `))
			return
		}
		reply := map[string]any{
			"choices": []any{
				map[string]any{
					"message": map[string]any{
						"content": `{"materials":[{"index":1,"description":"【商品】三视图展示棕色松鼠毛绒玩具"}],"insight":{"name":"跳跳松鼠","category":"宠物玩具"},"creativeBrief":{"version":1,"genre":"外星人科普带货","medium":"生活实拍结合全息投影","visualStyle":"明亮居家结合蓝色扫描线"}}`,
					},
				},
			},
		}
		_ = json.NewEncoder(w).Encode(reply)
	}))
	defer upstream.Close()

	cfg := ecommerceProviderConfig{
		TextProvider: &providerConfig{
			InterfaceType: "chat-completion",
			BaseURL:       upstream.URL,
			Model:         "qwen-vision-test",
			APIKey:        "test",
		},
		TextTimeout: 15 * time.Second,
	}
	products := []model.VideoReplicationAsset{{ResourceID: "p1", Category: model.VideoReplicationAssetProductImage}}
	p := VideoReplicationParameters{Workspace: "script", TargetSeconds: 30, Viral: &ViralPlanOptions{Mode: "studio", Stage: "recognize", StudioFlow: true, StudioChoices: viralStudioChoices{Style: "science-commerce"}}}
	streamCtx := withEcommerceOutputDelta(context.Background(), func(string) {})

	var result viralRecognitionProfileResult
	descs, err := svc.callViralRecognitionProfile(context.Background(), streamCtx, cfg, "proj-test", "sys", "prompt", nil, products, 0, 1, p, &result)
	if err != nil {
		t.Fatalf("unexpected error after retry: %v", err)
	}
	if calls.Load() != 2 {
		t.Fatalf("expected 2 calls (1 failed + 1 retry), got %d", calls.Load())
	}
	if len(descs) != 1 || !strings.Contains(descs[0], "棕色松鼠毛绒玩具") {
		t.Fatalf("unexpected descriptions: %v", descs)
	}
	sanitized := sanitizeRecognizedViralCreativeBrief(result.CreativeBrief, p, nil, nil, result.Insight)
	if err := validateViralCreativeBrief(sanitized); err != nil || sanitized.Medium != "mixed" {
		t.Fatalf("sanitized brief invalid: brief=%+v err=%v", sanitized, err)
	}
}

func TestEmptyStudioStyleBindingIsNoOp(t *testing.T) {
	var empty studioStyleBinding
	if got := empty.direction(); got != "" {
		t.Fatalf("expected empty direction for zero binding, got %q", got)
	}
	assets := []viralStudioStoryAsset{{Kind: "character", Name: "研究员", Description: "外星研究员", Prompt: "白底三视图"}}
	empty.bind(assets)
	if assets[0].Description != "外星研究员" || assets[0].Prompt != "白底三视图" {
		t.Fatalf("zero binding mutated assets: %+v", assets[0])
	}
}
