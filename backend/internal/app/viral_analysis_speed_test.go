package app

import (
	"slices"
	"strings"
	"testing"
)

func TestQianwenViralThinkingCoversVideoAnalysisStages(t *testing.T) {
	for _, stage := range []string{"structure", "vision", "asr", "profile"} {
		input := canvasGenerationInput{
			Config:      providerConfig{Model: "qwen3.8-omni-flash", BaseURL: "https://maas.qianwenaiapi.com/compatible-mode/v1"},
			TextOptions: canvasTextOptions{ThinkingLevel: ThinkingLevelOff},
			Metadata:    map[string]any{"source": "video-replication", "stage": stage},
		}
		body := map[string]any{}
		if !applyQianwenViralThinking(body, input, "chat-completion") || body["reasoning_effort"] != "none" {
			t.Fatalf("stage %s must explicitly disable reasoning on qwen3.8-omni-flash, got %v", stage, body)
		}
	}

	// Preserve admin contract & scoping guards.
	base := canvasGenerationInput{
		Config:      providerConfig{Model: "qwen3.8-omni-flash", BaseURL: "https://maas.qianwenaiapi.com/compatible-mode/v1"},
		TextOptions: canvasTextOptions{ThinkingLevel: ThinkingLevelOff},
		Metadata:    map[string]any{"source": "video-replication", "stage": "vision"},
	}
	for _, mutate := range []func(*canvasGenerationInput){
		func(i *canvasGenerationInput) { i.TextOptions.ThinkingLevel = ThinkingIntentDeep },
		func(i *canvasGenerationInput) { i.Metadata = map[string]any{"source": "canvas", "stage": "vision"} },
		func(i *canvasGenerationInput) { i.Metadata = map[string]any{"source": "video-replication", "stage": "unknown"} },
		func(i *canvasGenerationInput) { i.Config.BaseURL = "https://other.example/v1" },
		func(i *canvasGenerationInput) {
			i.Config.CapabilityConfig = &ModelCapabilityConfig{Text: &TextCapabilityConfig{Thinking: &TextThinkingConfig{Mode: ThinkingModeAlways}}}
		},
	} {
		cp := base
		mutate(&cp)
		if applyQianwenViralThinking(map[string]any{}, cp, "chat-completion") {
			t.Fatalf("guard failed for mutated input: %+v", cp)
		}
	}
}

func TestViralSkipsSeparateASRAndReplicationKeepsIt(t *testing.T) {
	if videoReplicationNeedsTranscript(VideoReplicationParameters{Viral: &ViralPlanOptions{}, ConfirmFirst: true, AudioMode: "replace", Talking: true}) {
		t.Fatal("viral/studio Step 1 must skip separate ASR call")
	}
	if videoReplicationNeedsTranscript(VideoReplicationParameters{Auto: true, AudioMode: "keep"}) {
		t.Fatal("auto keep-audio replication should skip ASR")
	}
	if !videoReplicationNeedsTranscript(VideoReplicationParameters{Auto: true, AudioMode: "replace"}) {
		t.Fatal("replace-audio replication must keep ASR")
	}
	if !videoReplicationNeedsTranscript(VideoReplicationParameters{Auto: true, ConfirmFirst: true}) {
		t.Fatal("confirm-first replication must keep ASR")
	}
}

func TestReplicationFastVisionConfigRespectsExplicitAdminSetting(t *testing.T) {
	origMeta := map[string]any{"trace": "abc"}
	base := ecommerceProviderConfig{TextMetadata: origMeta, TextOutputTokens: 16384}
	got := replicationFastVisionConfig(base, "vision", 4096)
	if got.TextThinkingLevel != ThinkingLevelOff {
		t.Fatalf("empty thinking should default to off, got %q", got.TextThinkingLevel)
	}
	if got.TextOutputTokens != 4096 {
		t.Fatalf("output tokens should cap to 4096, got %d", got.TextOutputTokens)
	}
	if got.TextMetadata["source"] != "video-replication" || got.TextMetadata["stage"] != "vision" {
		t.Fatalf("unexpected scoped metadata: %v", got.TextMetadata)
	}
	if _, mutated := origMeta["source"]; mutated {
		t.Fatalf("caller metadata map was mutated: %v", origMeta)
	}

	explicit := ecommerceProviderConfig{TextThinkingLevel: ThinkingIntentDeep, TextOutputTokens: 2048}
	gotExplicit := replicationFastVisionConfig(explicit, "asr", 4096)
	if gotExplicit.TextThinkingLevel != ThinkingIntentDeep {
		t.Fatalf("explicit admin thinking level must not be overridden, got %q", gotExplicit.TextThinkingLevel)
	}
	if gotExplicit.TextOutputTokens != 2048 {
		t.Fatalf("smaller output limit must not be inflated, got %d", gotExplicit.TextOutputTokens)
	}
}

func TestEnrichViralUsageStepsFromOpClips(t *testing.T) {
	insight := &ViralInsight{UsageSteps: []string{"轻按左侧按钮播放音乐"}}
	clips := []ReferenceOperationClip{
		{ID: "c1", OperationName: "左侧按钮播放", TargetPart: "左前脚", ActionSequence: "轻按左侧按钮播放音乐", FunctionalFeedback: "开始播放", Reusable: true},
		{ID: "c2", OperationName: "插线充电", TargetPart: "底面USB口", ActionSequence: "翻转露出底面后插入充电线", FunctionalFeedback: "插头卡稳", Reusable: true},
		{ID: "c3", OperationName: "模糊晃动", TargetPart: "背面", ActionSequence: "模糊画面", Reusable: false},
	}
	enrichViralUsageStepsFromOpClips(insight, clips)
	if len(insight.UsageSteps) != 2 {
		t.Fatalf("expected 1 unique reusable clip added (skipping dup & non-reusable), got %v", insight.UsageSteps)
	}
	if !strings.HasPrefix(insight.UsageSteps[1], "【参考实拍】") || !strings.Contains(insight.UsageSteps[1], "底面USB口") {
		t.Fatalf("unexpected enriched step: %q", insight.UsageSteps[1])
	}
	// Re-running must be idempotent.
	before := slices.Clone(insight.UsageSteps)
	enrichViralUsageStepsFromOpClips(insight, clips)
	if !slices.Equal(before, insight.UsageSteps) {
		t.Fatalf("enrichViralUsageStepsFromOpClips must be idempotent: %v vs %v", before, insight.UsageSteps)
	}
}
