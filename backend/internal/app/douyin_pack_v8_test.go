package app

import (
	"strings"
	"testing"
)

func TestDouyinPackV8Universal60FPSAndQuality(t *testing.T) {
	if got := resolveComposeTargetFPS(0); got != 60 {
		t.Fatalf("resolveComposeTargetFPS(0)=%d, want 60", got)
	}
	if got := resolveComposeTargetFPS(24); got != 60 {
		t.Fatalf("resolveComposeTargetFPS(24)=%d, want 60", got)
	}
	if got := resolveComposeTargetFPS(60); got != 60 {
		t.Fatalf("resolveComposeTargetFPS(60)=%d, want 60", got)
	}

	// Both known low-fps (24) and unknown fps ("") should get 60fps smooth interpolation and crisp CRF 19 / 192k AAC.
	for _, srcRate := range []string{"24/1", ""} {
		plan := renderPlan{
			Width:     720,
			Height:    1280,
			Fit:       renderFitCrop,
			TargetFPS: 60,
			Segments: []renderSegment{
				{Kind: "video", DurationMs: 5000, Source: &renderSource{Path: "s1.mp4", Width: 720, Height: 1280, FrameRate: srcRate, HasAudio: true}},
			},
		}
		args := strings.Join(buildRenderFFmpegArgs(plan, "out.mp4"), " ")
		for _, want := range []string{"framerate=fps=60:interp_start=0:interp_end=255:scene=8.2", "-crf 19", "-b:a 192k", "-r 60"} {
			if !strings.Contains(args, want) {
				t.Fatalf("srcRate=%q missing %q in args: %s", srcRate, want, args)
			}
		}
	}
}

func TestDouyinPackV8ClearDialogueAndAntiVanishRules(t *testing.T) {
	for _, want := range []string{"一镜一人清晰口播铁律", "严禁在 2–3 秒短镜内用“ / ”", "女声/男声"} {
		if !strings.Contains(viralDialoguePlanningRule, want) {
			t.Fatalf("viralDialoguePlanningRule missing %q", want)
		}
	}
	for _, want := range []string{
		"外星观察员全程在场与四幕均匀配比铁律",
		"绝不允许外星人在后半段消失",
		"严禁在第 1 段提前演完结局或出现“淡出黑场/音乐骤停”",
		"商品实物零偏差与防假货污染铁律",
		"严禁在未引用 @图片1 时画出同类假商品污染全片",
		"严禁凭空脑补原商品图未展示且剧情不必要的配件",
	} {
		if !strings.Contains(alienScienceV4StoryHardRule, want) {
			t.Fatalf("alienScienceV4StoryHardRule missing %q", want)
		}
	}

	if got := normalizeShotVoiceoverForClarity("全是锈！ / 毁护盾。"); got != "全是锈！\n毁护盾。" {
		t.Fatalf("normalizeShotVoiceoverForClarity=%q, want newline split", got)
	}
	if got := normalizeShotVoiceoverForClarity("住手，你在谋杀寿命。"); got != "住手，你在谋杀寿命。" {
		t.Fatalf("single line unexpectedly modified: %q", got)
	}
}
