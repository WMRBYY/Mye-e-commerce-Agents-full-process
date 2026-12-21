package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestViralFittedPromptOmitsEvidenceFieldAndKeepsDialogue(t *testing.T) {
	script := ViralScript{
		Shots: []ViralScriptShot{
			{
				Start:       0,
				End:         3.5,
				Visual:      "反派镖师一脚踹开木箱，指着少侠挑衅",
				Camera:      "中景微仰拍",
				Performance: "表情嚣张，手指前点",
				Evidence:    "已确认剧情0-3秒台词：“这三十斤石头，你能扛到山顶？”",
				Voiceover:   "【@音频2】这三十斤石头，你能扛到山顶？",
				Delivery:    "挑衅质问，重音落在扛到山顶",
			},
		},
	}
	prompt := viralFittedScriptPrompt(script, &ViralScriptInputs{StudioStoryID: "story-1", GenerateAudio: true}, 0, 15)
	if strings.Contains(prompt, "证据：") {
		t.Fatalf("compiled video prompt must not include raw internal 证据： field:\n%s", prompt)
	}
	if !strings.Contains(prompt, "口播：【@音频2】这三十斤石头，你能扛到山顶？") {
		t.Fatalf("compiled video prompt lost verbatim 口播 dialogue:\n%s", prompt)
	}
	if !strings.Contains(prompt, "语气：挑衅质问") {
		t.Fatalf("compiled video prompt lost 语气 delivery guidance:\n%s", prompt)
	}
}

func TestViralExecutionPromptStripsGhostBriefAndConflictInStudioFlow(t *testing.T) {
	brief := &ViralCreativeBrief{
		Version:      1,
		Genre:        "武侠短剧",
		Era:          "架空古代江湖",
		World:        "邵氏复古演武场",
		Medium:       "live-action",
		VisualStyle:  "胶片暖黄对比",
		ArtDirection: "青砖木构镖局",
		Characters:   "旧草稿角色：一位焦虑看沙漏的镖师",
		Performance:  "情绪外放干脆",
		Sound:        "锣鼓点缀",
		Preserve:     []string{"邵氏武侠画风"},
		Adapt:        []string{"将骑行艺术化为轻功施展", "将装货转化为内力灌注"},
		Conflicts:    []string{"古代背景与现代三轮车"},
	}
	script := ViralScript{
		Shots: []ViralScriptShot{{Start: 0, End: 4, Visual: "少侠推开木门", Camera: "中景", Performance: "眼神笃定"}},
	}
	seg := ViralGenerateSegment{Start: 0, End: 4, Seconds: 4, Prompt: "0-4秒：少侠推开木门"}

	studioInputs := &ViralScriptInputs{
		StudioStoryID:      "story-confirmed-1",
		CreativeBrief:      brief,
		ConflictResolution: "第2秒一道蓝光划破棚景，三轮车如墨家神驹冲入",
	}
	studioPrompt := viralExecutionPrompt(script, studioInputs, seg, VideoReplicationParameters{Model: "seedance-2"}, nil, "")
	for _, banned := range []string{"沙漏", "轻功施展", "内力灌注", "墨家神驹", "已确认的冲突处理"} {
		if strings.Contains(studioPrompt, banned) {
			t.Fatalf("studio execution prompt leaked obsolete creativeBrief/conflictResolution text %q:\n%s", banned, studioPrompt)
		}
	}
	for _, want := range []string{"架空古代江湖", "胶片暖黄对比", "live-action"} {
		if !strings.Contains(studioPrompt, want) {
			t.Fatalf("studio execution prompt lost style field %q:\n%s", want, studioPrompt)
		}
	}

	legacyInputs := &ViralScriptInputs{
		CreativeBrief:      brief,
		ConflictResolution: "保留年代画风，现代商品后段亮相",
	}
	legacyPrompt := viralExecutionPrompt(script, legacyInputs, seg, VideoReplicationParameters{Model: "seedance-2"}, nil, "")
	if !strings.Contains(legacyPrompt, "已确认的冲突处理：保留年代画风") || !strings.Contains(legacyPrompt, "旧草稿角色") {
		t.Fatalf("legacy non-studio prompt should keep full creativeBrief and conflictResolution:\n%s", legacyPrompt)
	}
}

func mockPassingStoryReviewServer(t *testing.T) (*httptest.Server, ecommerceProviderConfig) {
	t.Helper()
	t.Setenv("CANVAS_ALLOWED_PRIVATE_UPSTREAM_HOSTS", "127.0.0.1")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{"content": `{"totalScore":92,"summary":"ok","issues":[]}`}},
			},
		})
	}))
	t.Cleanup(srv.Close)
	cfg := ecommerceProviderConfig{
		TextProvider: &providerConfig{
			InterfaceType: "chat-completion",
			BaseURL:       srv.URL,
			Model:         "review-test",
			APIKey:        "test",
		},
		TextTimeout: 15 * time.Second,
	}
	return srv, cfg
}

func TestReviewStructuredStoryGuardsEarlyProductLeakage(t *testing.T) {
	_, cfg := mockPassingStoryReviewServer(t)
	svc := &Service{}
	insight := ViralInsight{Name: "国威电动载货三轮车", Category: "电动三轮车"}
	segments := []ViralStorySegment{
		{StartSec: 0, EndSec: 3, Phase: "黄金开场", Action: "反派踢开木箱指着少侠", Dialogues: []ViralStoryDialogue{{Speaker: "反派", Line: "你能扛上山？"}}, ProductState: ProductStateNotPresent},
		{StartSec: 3, EndSec: 8, Phase: "冲突升级", Action: "少侠转身走向后院，隐约可见一辆亮蓝色三轮车的车尾一角", Dialogues: []ViralStoryDialogue{{Speaker: "少侠", Line: "等着瞧。"}}, ProductState: ProductStateNotPresent},
		{StartSec: 8, EndSec: 15, Phase: "商品破局", Action: "少侠掀开盖布推出蓝色电动三轮车并装货上坡", Dialogues: []ViralStoryDialogue{{Speaker: "少侠", Line: "上车！"}}, ProductState: ProductStateInUse},
	}
	settings := ViralStoryCreativeSettings{ProductEntryMode: "mid", MarketingIntensity: "weak"}
	res, err := svc.reviewStructuredStudioStory(context.Background(), cfg, "proj-1", segments, nil, insight, "", viralProductRules{}, settings, 15, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Passed {
		t.Fatalf("expected early product noun leakage in NOT_PRESENT segment to fail review: %+v", res)
	}
	foundLeak := slices.ContainsFunc(res.Issues, func(it ViralStoryReviewIssue) bool {
		return it.SegmentIdx == 1 && it.Type == "product_usage" && it.Severity == "error" && strings.Contains(it.Reason, "三轮车")
	})
	if !foundLeak {
		t.Fatalf("expected product_usage error on segment 1 mentioning 三轮车, got: %+v", res.Issues)
	}
}

func TestReviewStructuredStoryCapsSpeakingCharactersAndPrioritizesSceneAssets(t *testing.T) {
	_, cfg := mockPassingStoryReviewServer(t)
	svc := &Service{}
	insight := ViralInsight{Name: "收纳箱", Category: "家居收纳"}
	segments := []ViralStorySegment{
		{StartSec: 0, EndSec: 3, Phase: "开场", Action: "甲把盒子拍桌", Dialogues: []ViralStoryDialogue{{Speaker: "甲", Line: "乱死了！"}}, ProductState: ProductStateNotPresent},
		{StartSec: 3, EndSec: 6, Phase: "冲突", Action: "乙反驳", Dialogues: []ViralStoryDialogue{{Speaker: "乙", Line: "你行你来！"}}, ProductState: ProductStateNotPresent},
		{StartSec: 6, EndSec: 10, Phase: "围观", Action: "丙和丁插嘴", Dialogues: []ViralStoryDialogue{{Speaker: "丙", Line: "我看悬。"}, {Speaker: "丁", Line: "确实乱。"}}, ProductState: ProductStateNotPresent},
		{StartSec: 10, EndSec: 15, Phase: "破局", Action: "甲把杂物装进收纳箱盖好", Dialogues: []ViralStoryDialogue{{Speaker: "甲", Line: "整齐了。"}}, ProductState: ProductStateInUse},
	}
	res, err := svc.reviewStructuredStudioStory(context.Background(), cfg, "proj-1", segments, nil, insight, "", viralProductRules{}, ViralStoryCreativeSettings{MarketingIntensity: "balanced"}, 15, true, false)
	if err != nil {
		t.Fatal(err)
	}
	foundSpeakerCap := slices.ContainsFunc(res.Issues, func(it ViralStoryReviewIssue) bool {
		return it.Type == "video_feasibility" && it.Severity == "error" && strings.Contains(it.Reason, "参考音色上限")
	})
	if !foundSpeakerCap {
		t.Fatalf("expected >3 speaking characters error, got: %+v", res.Issues)
	}

	var story viralStudioStory
	rawAssets := []viralStudioStoryAsset{
		{Kind: "character", Name: "甲", Description: "主角"},
		{Kind: "character", Name: "乙", Description: "对手"},
		{Kind: "character", Name: "丙", Description: "配角"},
		{Kind: "character", Name: "丁", Description: "多余配角"},
		{Kind: "scene", Name: "客厅主场景", Description: "现代暖光客厅"},
	}
	syncAssetsWithSegments(&story, segments, rawAssets, true)
	if len(story.Assets) != 5 {
		t.Fatalf("expected 5 assets, got %d", len(story.Assets))
	}
	if story.Assets[3].Kind != "scene" || story.Assets[3].Name != "客厅主场景" {
		t.Fatalf("expected core scene asset to be ordered ahead of 4th character, got order: %+v", story.Assets)
	}
}

func TestReviewStructuredStoryBlocksVehicleStuntsAndWeakMarketingSlogans(t *testing.T) {
	_, cfg := mockPassingStoryReviewServer(t)
	svc := &Service{}
	insight := ViralInsight{Name: "国威电动载货三轮车", Category: "电动三轮车"}
	segments := []ViralStorySegment{
		{StartSec: 0, EndSec: 4, Phase: "开场", Action: "反派踹箱子", Dialogues: []ViralStoryDialogue{{Speaker: "反派", Line: "送不上去！"}}, ProductState: ProductStateNotPresent},
		{StartSec: 4, EndSec: 10, Phase: "破局", Action: "少侠驾驶三轮车高速漂移过弯，后轮轮胎冒出少许白烟", Dialogues: []ViralStoryDialogue{{Speaker: "少侠", Line: "稳着呢！"}}, ProductState: ProductStateInUse},
		{StartSec: 10, EndSec: 15, Phase: "收尾", Action: "少侠停好车微笑", Dialogues: []ViralStoryDialogue{{Speaker: "少侠", Line: "国威三轮，专治各种不服！"}}, ProductState: ProductStateResult},
	}
	res, err := svc.reviewStructuredStudioStory(context.Background(), cfg, "proj-1", segments, nil, insight, "", viralProductRules{}, ViralStoryCreativeSettings{MarketingIntensity: "weak"}, 15, true, false)
	if err != nil {
		t.Fatal(err)
	}
	foundStunt := slices.ContainsFunc(res.Issues, func(it ViralStoryReviewIssue) bool {
		return it.Type == "physical_interaction" && it.Severity == "error" && strings.Contains(it.Reason, "漂移")
	})
	foundSlogan := slices.ContainsFunc(res.Issues, func(it ViralStoryReviewIssue) bool {
		return it.Type == "product_usage" && it.Severity == "error" && strings.Contains(it.Reason, "专治各种不服")
	})
	if !foundStunt || !foundSlogan {
		t.Fatalf("expected both stunt and weak-marketing slogan errors, got: %+v", res.Issues)
	}
}

func TestViralUsageBindingIncludesGroundedCloseupAnchor(t *testing.T) {
	p := VideoReplicationParameters{Viral: &ViralPlanOptions{}}
	analysis := VideoReplicationAnalysis{Viral: &ViralPlanAnalysis{Insight: ViralInsight{Name: "电动三轮车"}}}
	binding := viralUsageBinding(p, analysis)
	if !strings.Contains(binding, "特写镜头只拍商品原图中清晰可见的外部结构") {
		t.Fatalf("viralUsageBinding missing grounded closeup anchor rule: %s", binding)
	}
}
