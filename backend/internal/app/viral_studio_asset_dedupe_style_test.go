package app

import (
	"slices"
	"strings"
	"testing"
)

func TestSyncAssetsMergesFigure1EmperorAliasAndBindsVoice(t *testing.T) {
	segments := []ViralStorySegment{
		{
			StartSec: 0,
			EndSec:   4,
			Phase:    "开场",
			Action:   "主厨颠勺起锅",
			Dialogues: []ViralStoryDialogue{
				{Speaker: "主厨", Line: "这锅火候刚正好！"},
			},
			ProductState: ProductStateInUse,
		},
		{
			StartSec: 4,
			EndSec:   10,
			Phase:    "试吃",
			Action:   "微服皇帝夹起菜肴尝了一口",
			Dialogues: []ViralStoryDialogue{
				{Speaker: "皇帝", Line: "好嫩滑！这锅何来？"},
			},
			ProductState: ProductStateResult,
		},
	}
	rawAssets := []viralStudioStoryAsset{
		{
			Kind:        "character",
			Name:        "主厨",
			Description: "中年男性，身材挺拔结实，穿着宋代风格的粗布短褐围裙，袖口挽起",
			Prompt:      "纯白背景，同一角色三视图",
			VoiceGender: "male",
		},
		{
			Kind:        "character",
			Name:        "微服皇帝",
			Description: "成年男性，气质儒雅沉稳，穿着精致的宋代文人常服（深色圆领袍），头戴软脚幞头",
			Prompt:      "纯白背景，同一角色三视图",
			VoiceGender: "male",
			VoicePrompt: "低沉威严中带惊喜的男声干声",
		},
	}
	opening, plot := formatPlotFromSegments(segments)
	story := viralStudioStory{Opening: opening, Plot: plot, Segments: segments}
	syncAssetsWithSegments(&story, segments, rawAssets, true)

	if len(story.Assets) != 2 {
		t.Fatalf("expected 2 merged character assets, got %d: %+v", len(story.Assets), story.Assets)
	}
	var emperor *viralStudioStoryAsset
	for i := range story.Assets {
		if story.Assets[i].Name == "皇帝" {
			t.Fatalf("unexpected duplicate stub asset 皇帝: %+v", story.Assets)
		}
		if story.Assets[i].Name == "微服皇帝" {
			emperor = &story.Assets[i]
		}
	}
	if emperor == nil {
		t.Fatalf("missing canonical asset 微服皇帝: %+v", story.Assets)
	}
	if !strings.Contains(emperor.Description, "宋代文人常服") {
		t.Fatalf("lost rich description on 微服皇帝: %s", emperor.Description)
	}
	if emperor.VoiceText != "好嫩滑！这锅何来？" {
		t.Fatalf("expected voice bound to 微服皇帝, got %q", emperor.VoiceText)
	}
	if emperor.VoiceGender != "male" {
		t.Fatalf("expected VoiceGender male on 微服皇帝, got %q", emperor.VoiceGender)
	}
	if len(story.Segments) != 2 || story.Segments[1].Dialogues[0].Speaker != "微服皇帝" {
		t.Fatalf("expected rewritten speaker 微服皇帝 in segments, got: %+v", story.Segments)
	}
	if !strings.Contains(story.Plot, "微服皇帝：“好嫩滑！这锅何来？”") || strings.Contains(story.Plot, "\n皇帝：“") {
		t.Fatalf("expected plot speaker rewritten to 微服皇帝:\n%s", story.Plot)
	}
}

func TestSyncAssetsMergesDuplicateRawAssetsAndParenthetical(t *testing.T) {
	segments := []ViralStorySegment{
		{
			StartSec:     0,
			EndSec:       5,
			Phase:        "开场",
			Action:       "微服皇帝推门而入",
			Dialogues:    []ViralStoryDialogue{{Speaker: "皇帝", Line: "好香！"}},
			ProductState: ProductStateVisible,
		},
	}
	rawAssets := []viralStudioStoryAsset{
		{
			Kind:        "character",
			Name:        "皇帝",
			Description: "皇帝，贴合本剧时代与身份的角色造型",
			Prompt:      "",
			VoiceGender: "male",
		},
		{
			Kind:        "character",
			Name:        "微服皇帝",
			Description: "成年男性，宋代文人常服深色圆领袍，头戴软脚幞头，神态从容",
			Prompt:      "纯白背景，宋代文人常服三视图",
		},
	}
	story := viralStudioStory{Plot: "placeholder"}
	syncAssetsWithSegments(&story, segments, rawAssets, true)
	if len(story.Assets) != 1 || story.Assets[0].Name != "微服皇帝" {
		t.Fatalf("expected single rich 微服皇帝 asset, got: %+v", story.Assets)
	}
	if story.Assets[0].VoiceText != "好香！" || story.Assets[0].VoiceGender != "male" {
		t.Fatalf("expected merged voice metadata preserved: %+v", story.Assets[0])
	}

	// Parenthetical alias merge
	rawParen := []viralStudioStoryAsset{
		{Kind: "character", Name: "皇帝（微服）", Description: "宋代深色圆领袍，儒雅沉稳", Prompt: "三视图"},
		{Kind: "character", Name: "皇帝", Description: "皇帝，贴合本剧时代与身份的角色造型"},
	}
	storyParen := viralStudioStory{Plot: "placeholder"}
	syncAssetsWithSegments(&storyParen, segments, rawParen, true)
	if len(storyParen.Assets) != 1 || storyParen.Assets[0].Name != "皇帝（微服）" {
		t.Fatalf("expected parenthetical alias merged into richer asset, got: %+v", storyParen.Assets)
	}
	if storyParen.Assets[0].VoiceText != "好香！" {
		t.Fatalf("expected voice bound after parenthetical merge, got: %+v", storyParen.Assets[0])
	}
}

func TestSyncAssetsProtectsDistinctCharactersFromFalseMerge(t *testing.T) {
	pairs := [][2]string{
		{"老板", "老板娘"},
		{"大姐", "大姐夫"},
		{"将军", "将军夫人"},
		{"皇帝", "皇帝侍卫"},
		{"大王爷", "小王爷"},
		{"真少爷", "假少爷"},
	}
	for _, pair := range pairs {
		segs := []ViralStorySegment{
			{
				StartSec: 0,
				EndSec:   6,
				Phase:    "对话",
				Action:   pair[0] + "与" + pair[1] + "争执",
				Dialogues: []ViralStoryDialogue{
					{Speaker: pair[0], Line: "你别走！"},
					{Speaker: pair[1], Line: "凭什么？"},
				},
				ProductState: ProductStateVisible,
			},
		}
		raw := []viralStudioStoryAsset{
			{Kind: "character", Name: pair[0], Description: pair[0] + "的写实造型，详细服饰说明", Prompt: "三视图A"},
			{Kind: "character", Name: pair[1], Description: pair[1] + "的写实造型，详细服饰说明", Prompt: "三视图B"},
		}
		var story viralStudioStory
		syncAssetsWithSegments(&story, segs, raw, true)
		if len(story.Assets) != 2 {
			t.Fatalf("false merge for %q vs %q: got %+v", pair[0], pair[1], story.Assets)
		}
	}
}

func TestMatchStudioAssetsMergesSpeakerAliasIntoVisibleCharacter(t *testing.T) {
	story := viralStudioStory{
		Opening: "【场景：御膳房】【角色：微服皇帝】推门而入",
		Plot:    "【皇帝】：“好嫩滑！这锅何来？”【角色：主厨】微笑行礼。",
		Assets: []viralStudioStoryAsset{
			{Kind: "scene", Name: "御膳房", Description: "宋代木构厨房", Prompt: "宋代木构厨房空镜"},
			{Kind: "character", Name: "微服皇帝", Description: "宋代文人常服深色圆领袍", Prompt: "三视图"},
			{Kind: "character", Name: "主厨", Description: "宋代粗布短褐围裙", Prompt: "三视图"},
		},
	}
	if !normalizeViralStudioStory(&story, true) || !matchStudioAssets(&story, true) {
		t.Fatalf("matchStudioAssets failed: %+v", story)
	}
	if len(story.Assets) != 3 {
		t.Fatalf("expected 3 assets without duplicate 皇帝, got %d: %+v", len(story.Assets), story.Assets)
	}
	found := slices.ContainsFunc(story.Assets, func(a viralStudioStoryAsset) bool {
		return a.Name == "微服皇帝" && !a.VoiceOnly && a.VoiceText == "好嫩滑！这锅何来？"
	})
	if !found {
		t.Fatalf("expected voice bound to visible 微服皇帝: %+v", story.Assets)
	}
}

func TestStudioStyleBindingAndLiveActionConsistencyLock(t *testing.T) {
	s := &Service{}
	p := VideoReplicationParameters{
		Workspace:     "script",
		GenerateAudio: true,
		TargetSeconds: 30,
		Viral: &ViralPlanOptions{
			Mode:          "studio",
			StudioFlow:    true,
			StudioChoices: viralStudioChoices{Template: "ancient-figure"},
		},
	}
	assets := []viralStudioStoryAsset{
		{Kind: "character", Name: "主厨", Description: "宋代粗布短褐围裙", Prompt: "纯白背景三视图", VoiceText: "来了"},
		{Kind: "character", Name: "微服皇帝", Description: "宋代深色圆领袍", Prompt: "纯白背景三视图", VoiceText: "好嫩滑！"},
	}
	b := s.studioStyle(p)
	b.bind(assets)
	ensureStudioCharacterStyleConsistency(p, assets)

	for _, a := range assets {
		if !strings.Contains(a.Description, "古风名人短剧") {
			t.Fatalf("missing template label in description: %s", a.Description)
		}
		if strings.Contains(a.Description, "用近景变化推进并回扣开头") || strings.Contains(a.Prompt, "用近景变化推进并回扣开头") {
			t.Fatalf("camera editing cue leaked into character asset: desc=%q prompt=%q", a.Description, a.Prompt)
		}
		if !strings.Contains(a.Description, studioLiveActionCharacterLock) || !strings.Contains(a.Prompt, studioLiveActionCharacterLock) {
			t.Fatalf("missing live-action realism lock: desc=%q prompt=%q", a.Description, a.Prompt)
		}
	}

	// Idempotency: calling bind + ensure twice must not duplicate strings.
	descOnce, promptOnce, voiceOnce := assets[0].Description, assets[0].Prompt, assets[0].VoicePrompt
	b.bind(assets)
	ensureStudioCharacterStyleConsistency(p, assets)
	if assets[0].Description != descOnce || assets[0].Prompt != promptOnce || assets[0].VoicePrompt != voiceOnce {
		t.Fatalf("not idempotent:\nONCE:  desc=%q prompt=%q voice=%q\nTWICE: desc=%q prompt=%q voice=%q",
			descOnce, promptOnce, voiceOnce, assets[0].Description, assets[0].Prompt, assets[0].VoicePrompt)
	}

	// Free mode (empty StudioChoices) still locks live-action realism.
	freeP := VideoReplicationParameters{Workspace: "script", Viral: &ViralPlanOptions{Mode: "studio", StudioFlow: true}}
	freeAssets := []viralStudioStoryAsset{{Kind: "character", Name: "皇帝", Description: "皇帝，宋代背景，写实真人", Prompt: "三视图"}}
	ensureStudioCharacterStyleConsistency(freeP, freeAssets)
	if !strings.Contains(freeAssets[0].Description, studioLiveActionCharacterLock) || !strings.Contains(freeAssets[0].Prompt, studioLiveActionCharacterLock) {
		t.Fatalf("free mode missing live-action lock: %+v", freeAssets[0])
	}

	// Stylized opt-out: catalog styles and explicit user keywords must NOT be forced live-action.
	for _, styleID := range []string{"eastern-6", "eastern-9", "youth-13"} {
		stP := VideoReplicationParameters{
			Workspace: "script",
			Viral:     &ViralPlanOptions{Mode: "studio", StudioFlow: true, StudioChoices: viralStudioChoices{Style: styleID}},
		}
		stAssets := []viralStudioStoryAsset{{Kind: "character", Name: "主角", Description: "角色造型", Prompt: "三视图"}}
		ensureStudioCharacterStyleConsistency(stP, stAssets)
		if strings.Contains(stAssets[0].Description, studioLiveActionCharacterLock) {
			t.Fatalf("style %s should opt out of live-action lock: %+v", styleID, stAssets[0])
		}
	}
	for _, hint := range []string{"Q版3D盲盒", "国漫二次元"} {
		stP := VideoReplicationParameters{
			Workspace: "script",
			Viral:     &ViralPlanOptions{Mode: "studio", StudioFlow: true, VideoStyle: hint},
		}
		stAssets := []viralStudioStoryAsset{{Kind: "character", Name: "主角", Description: "角色造型", Prompt: "三视图"}}
		ensureStudioCharacterStyleConsistency(stP, stAssets)
		if strings.Contains(stAssets[0].Description, studioLiveActionCharacterLock) {
			t.Fatalf("videoStyle %q should opt out of live-action lock: %+v", hint, stAssets[0])
		}
	}
}
