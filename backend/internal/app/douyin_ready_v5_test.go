package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"sync"
	"testing"

	"yingce/backend/internal/model"
)

func TestDouyinReadyV5ConcurrentReferenceImageFit(t *testing.T) {
	svc, _, user, _ := creationTestService(t)
	// Create an oversized/extreme-aspect PNG (2400x600 -> 4:1 ratio > 2.5) that requires refitting.
	img := image.NewRGBA(image.Rect(0, 0, 2400, 600))
	for y := 0; y < 600; y += 20 {
		for x := 0; x < 2400; x += 20 {
			img.Set(x, y, color.RGBA{R: 120, G: 180, B: 220, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	res, _, err := svc.storeResource(user, "image", "wide-ref.png", "image/png", int64(buf.Len()), 2400, 600, 0, bytes.NewReader(buf.Bytes()), nil, false)
	if err != nil {
		t.Fatal(err)
	}

	const n = 5
	results := make([]*model.Resource, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func(idx int) {
			defer wg.Done()
			results[idx], errs[idx] = svc.ensureVideoReferenceImageResource(user, res)
		}(i)
	}
	wg.Wait()

	for i := 0; i < n; i++ {
		if errs[i] != nil {
			t.Fatalf("goroutine %d failed: %v", i, errs[i])
		}
		if results[i] == nil || results[i].ID == "" {
			t.Fatalf("goroutine %d returned empty resource", i)
		}
		if results[i].ID != results[0].ID {
			t.Fatalf("expected identical singleflight resource ID, got %s vs %s", results[i].ID, results[0].ID)
		}
	}
}

func TestDouyinReadyV5CreativeBriefCompositeSciFi(t *testing.T) {
	for _, raw := range []string{
		"实拍结合科幻特效",
		"真人实拍+科幻全息",
		"电影级写实科幻",
		"真人写实融合全息扫描",
	} {
		brief := &ViralCreativeBrief{Version: 1, Medium: raw}
		normalizeViralCreativeBrief(brief)
		if brief.Medium != "mixed" {
			t.Fatalf("medium %q -> got %q, want mixed", raw, brief.Medium)
		}
		if err := validateViralCreativeBrief(brief); err != nil {
			t.Fatalf("medium %q rejected after normalize: %v", raw, err)
		}
	}
}

func TestDouyinReadyV5ClassifyWorkCategory(t *testing.T) {
	cases := []struct {
		p    VideoReplicationParameters
		want string
	}{
		{VideoReplicationParameters{WorkCategory: "pain-test"}, "pain-test"},
		{VideoReplicationParameters{Viral: &ViralPlanOptions{StudioChoices: viralStudioChoices{Template: alienScienceCreativeID}}}, "alien-science"},
		{VideoReplicationParameters{Viral: &ViralPlanOptions{StudioChoices: viralStudioChoices{Style: scienceCommerceID}}}, "alien-science"},
		{VideoReplicationParameters{Viral: &ViralPlanOptions{StudioChoices: viralStudioChoices{Template: "retro-wuxia"}}}, "drama"},
		{VideoReplicationParameters{Viral: &ViralPlanOptions{Format: "drama-commerce"}}, "drama"},
		{VideoReplicationParameters{Viral: &ViralPlanOptions{StudioChoices: viralStudioChoices{Template: "douyin-hardcore-test"}}}, "pain-test"},
		{VideoReplicationParameters{Viral: &ViralPlanOptions{Format: "pain-solve"}}, "pain-test"},
		{VideoReplicationParameters{Viral: &ViralPlanOptions{Format: "talking-sell"}}, "seed-spoken"},
		{VideoReplicationParameters{Viral: &ViralPlanOptions{StudioChoices: viralStudioChoices{Template: "daily-vlog"}}}, "seed-spoken"},
		{VideoReplicationParameters{}, "other"},
	}
	for _, tc := range cases {
		if got := classifyStudioWorkCategory(tc.p); got != tc.want {
			t.Errorf("classifyStudioWorkCategory(%+v) = %q, want %q", tc.p, got, tc.want)
		}
	}
}

func TestDouyinReadyV5SafeZoneAndEndings(t *testing.T) {
	svc := &Service{}
	cat, err := svc.StudioCatalog()
	if err != nil {
		t.Fatal(err)
	}
	pVert := VideoReplicationParameters{
		Workspace: "script", Ratio: "9:16", GenerateAudio: true, TargetSeconds: 45,
		Viral: &ViralPlanOptions{Mode: "studio", StudioFlow: true, StudioChoices: viralStudioChoices{Style: scienceCommerceID}},
	}
	if b := cat.binding(pVert); !strings.Contains(b.Visual, "【抖音9:16安全区】") {
		t.Fatalf("missing 9:16 safe zone in vertical binding: %s", b.Visual)
	}
	pLand := pVert
	pLand.Ratio = "16:9"
	if b := cat.binding(pLand); strings.Contains(b.Visual, "【抖音9:16安全区】") {
		t.Fatalf("16:9 should not inject 9:16 safe zone: %s", b.Visual)
	}
	if !strings.Contains(douyinDirectPostEndingRule("balanced"), "千川/原生种草收口") {
		t.Fatal("default ending missing Qianchuan native close")
	}
	if !strings.Contains(douyinDirectPostEndingRule("strong"), "橱窗/囤货促单收口") {
		t.Fatal("strong ending missing stockpile close")
	}
}
