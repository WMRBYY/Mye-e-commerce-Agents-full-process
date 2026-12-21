package app

import (
	"encoding/binary"
	"math"
	"slices"
	"strings"
	"testing"
)

func TestDouyinPackV7EnhancedBGMSynthAndPreview(t *testing.T) {
	svc := &Service{}
	for _, style := range []string{"scifi", "drama", "upbeat"} {
		wav, err := svc.DouyinBGMPreviewWAV(style)
		if err != nil {
			t.Fatalf("DouyinBGMPreviewWAV(%s) failed: %v", style, err)
		}
		if len(wav) <= 44 || string(wav[0:4]) != "RIFF" || string(wav[8:12]) != "WAVE" {
			t.Fatalf("%s invalid WAV header len=%d", style, len(wav))
		}
		channels := binary.LittleEndian.Uint16(wav[22:24])
		sampleRate := binary.LittleEndian.Uint32(wav[24:28])
		if channels != 2 || sampleRate != douyinBGMSampleRate {
			t.Fatalf("%s unexpected format ch=%d sr=%d", style, channels, sampleRate)
		}
		// Compute RMS energy and verify distinct dynamic groove (not silent or flat DC).
		var sumSq float64
		var peak float64
		frames := (len(wav) - 44) / 4
		for i := 0; i < frames; i++ {
			s := float64(int16(binary.LittleEndian.Uint16(wav[44+i*4:46+i*4]))) / 32768.0
			sumSq += s * s
			if math.Abs(s) > peak {
				peak = math.Abs(s)
			}
		}
		rms := math.Sqrt(sumSq / float64(frames))
		if rms < 0.04 || peak < 0.20 || peak > 0.99 {
			t.Fatalf("%s bad dynamics rms=%.4f peak=%.4f", style, rms, peak)
		}
		// Second call hits cache identically.
		cached, err := svc.DouyinBGMPreviewWAV(style)
		if err != nil || len(cached) != len(wav) {
			t.Fatalf("%s preview cache mismatch", style)
		}
	}
	if _, err := svc.DouyinBGMPreviewWAV("custom"); err == nil {
		t.Fatal("expected custom preview to fail")
	}
	if _, err := svc.DouyinBGMPreviewWAV("invalid"); err == nil {
		t.Fatal("expected invalid preview to fail")
	}
}

func TestDouyinPackV7CustomBGMModeAndNormalization(t *testing.T) {
	if got := normalizeDouyinBGMMode("custom"); got != "custom" {
		t.Fatalf("normalizeDouyinBGMMode(custom)=%q", got)
	}
	if got := resolveDouyinBGMStyle("custom", "alien-science"); got != "" {
		t.Fatalf("resolveDouyinBGMStyle(custom)=%q, want empty", got)
	}
	plan := renderPlan{
		Width:     720,
		Height:    1280,
		BGMPath:   "/tmp/custom-bgm.mp3",
		BGMVolume: douyinBGMDefaultVolume,
		Loudnorm:  true,
		Segments: []renderSegment{
			{Kind: "video", DurationMs: 5000, Source: &renderSource{Path: "/tmp/s1.mp4", Width: 720, Height: 1280, HasAudio: true}},
		},
	}
	args := strings.Join(buildRenderFFmpegArgs(plan, "/tmp/out.mp4"), " ")
	if !strings.Contains(args, "/tmp/custom-bgm.mp3") || !strings.Contains(args, "loudnorm=I=-14") || !strings.Contains(args, "normalize=0") {
		t.Fatalf("custom BGM FFmpeg args missing expected filters: %s", args)
	}
}

func TestDouyinPackV7StudioSegmentCap15s(t *testing.T) {
	allowed30 := make([]int, 0, 27)
	for s := 4; s <= 30; s++ {
		allowed30 = append(allowed30, s)
	}
	studioOpts := &ViralPlanOptions{Mode: "studio"}
	if got := viralGenerationSegments(60, viralPreferredSegmentAllowed(allowed30, 60, studioOpts)); !slices.Equal(got, []int{15, 15, 15, 15}) {
		t.Fatalf("60s studio segments=%v, want [15 15 15 15]", got)
	}
	if got := viralGenerationSegments(45, viralPreferredSegmentAllowed(allowed30, 45, studioOpts)); !slices.Equal(got, []int{15, 15, 15}) {
		t.Fatalf("45s studio segments=%v, want [15 15 15]", got)
	}
	if got := viralGenerationSegments(30, viralPreferredSegmentAllowed(allowed30, 30, studioOpts)); !slices.Equal(got, []int{15, 15}) {
		t.Fatalf("30s studio segments=%v, want [15 15]", got)
	}
	// Single-option [30] model must fall back cleanly instead of failing.
	if got := viralPreferredSegmentAllowed([]int{30}, 60, studioOpts); !slices.Equal(got, []int{30}) {
		t.Fatalf("fixed 30s fallback=%v, want [30]", got)
	}
	// Non-studio callers keep existing 30s grouping behavior untouched.
	if got := viralGenerationSegments(60, viralPreferredSegmentAllowed(allowed30, 60, &ViralPlanOptions{Mode: "direct"})); !slices.Equal(got, []int{30, 30}) {
		t.Fatalf("60s non-studio segments=%v, want [30 30]", got)
	}
	// viralAutoFitScript inputs helper respects studio mode too.
	if got := viralGenerationSegments(60, viralPreferredSegmentAllowedForInputs(allowed30, 60, &ViralScriptInputs{Mode: "studio"})); !slices.Equal(got, []int{15, 15, 15, 15}) {
		t.Fatalf("60s studio inputs segments=%v, want [15 15 15 15]", got)
	}
}

func TestDouyinPackV7AlienNaturalActingRule(t *testing.T) {
	for _, want := range []string{"自然表演与禁死寂收尾铁律", "动作僵硬", "机械感", "超过 3 秒的无对白", "2–3 个连贯动作"} {
		if !strings.Contains(alienScienceV4StoryHardRule, want) {
			t.Fatalf("alienScienceV4StoryHardRule missing %q", want)
		}
	}
}
