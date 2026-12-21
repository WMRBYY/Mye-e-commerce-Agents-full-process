package app

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDouyinPackV6BGMSynthAndStyleMapping(t *testing.T) {
	if got := resolveDouyinBGMStyle("auto", "alien-science"); got != "scifi" {
		t.Fatalf("expected alien-science -> scifi, got %q", got)
	}
	if got := resolveDouyinBGMStyle("auto", "drama"); got != "drama" {
		t.Fatalf("expected drama -> drama, got %q", got)
	}
	if got := resolveDouyinBGMStyle("auto", "pain-test"); got != "upbeat" {
		t.Fatalf("expected pain-test -> upbeat, got %q", got)
	}
	if got := resolveDouyinBGMStyle("off", "alien-science"); got != "" {
		t.Fatalf("expected off -> empty, got %q", got)
	}

	dir := t.TempDir()
	for _, style := range []string{"scifi", "upbeat", "drama"} {
		out := filepath.Join(dir, style+".wav")
		if err := generateDouyinBGMWav(style, 8000, out); err != nil {
			t.Fatalf("generateDouyinBGMWav(%s) failed: %v", style, err)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		if len(data) < 44+48000*4*4 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
			t.Fatalf("invalid wav for %s: len=%d", style, len(data))
		}
		channels := binary.LittleEndian.Uint16(data[22:24])
		rate := binary.LittleEndian.Uint32(data[24:28])
		if channels != 2 || rate != 48000 {
			t.Fatalf("unexpected wav format: channels=%d rate=%d", channels, rate)
		}
		// Ensure non-silent audio samples exist.
		nonZero := false
		for i := 44; i+1 < len(data); i += 200 {
			if int16(binary.LittleEndian.Uint16(data[i:i+2])) != 0 {
				nonZero = true
				break
			}
		}
		if !nonZero {
			t.Fatalf("BGM %s appears completely silent", style)
		}
	}
}

func TestDouyinPackV6ASSBoldYellowAndAIDisclaimer(t *testing.T) {
	// Disclaimer-only plan must still generate valid ASS and require compose!
	script := ViralScript{Shots: []ViralScriptShot{{Start: 0, End: 5, Voiceover: "你好"}}}
	if !viralTextNeedsCompose(script, &ViralScriptInputs{AIDisclaimer: true}) {
		t.Fatal("expected AIDisclaimer to require compose even without subtitles/overlays")
	}
	discOnly := &ViralCaptionPlan{Style: "bold", Font: "sans", AIDisclaimer: true, DurationMs: 15000}
	ass, err := viralCaptionASS(discOnly, 720, 1280)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Style: Disclaimer", "本视频含 AI 生成内容，剧情为虚构演绎", "&H0075F2FF"} {
		if !strings.Contains(ass, want) {
			t.Fatalf("ASS missing %q:\n%s", want, ass)
		}
	}
	// Verify 9:16 bold captions stay in Douyin safe zone (marginV >= height/5 = 256).
	if !strings.Contains(ass, ",256,1") {
		t.Fatalf("expected 9:16 vertical safe marginV=256 in ASS:\n%s", ass)
	}
}

func TestDouyinPackV6FFmpegArgsBGMAndLoudnorm(t *testing.T) {
	base := renderPlan{
		Width: 720, Height: 1280,
		Segments: []renderSegment{{Kind: "gap", DurationMs: 5000}},
	}
	plainArgs := strings.Join(buildRenderFFmpegArgs(base, "out.mp4"), " ")
	if strings.Contains(plainArgs, "loudnorm") || strings.Contains(plainArgs, "-stream_loop") {
		t.Fatalf("plain render should not include BGM or loudnorm: %s", plainArgs)
	}

	packed := base
	packed.BGMPath = "/tmp/bgm.wav"
	packed.BGMVolume = 0.14
	packed.Loudnorm = true
	packArgs := strings.Join(buildRenderFFmpegArgs(packed, "out.mp4"), " ")
	for _, want := range []string{"-stream_loop -1 -i /tmp/bgm.wav", "normalize=0", "loudnorm=I=-14:TP=-1.5:LRA=11", "alimiter=limit=0.95:level=false"} {
		if !strings.Contains(packArgs, want) {
			t.Fatalf("packed FFmpeg args missing %q:\n%s", want, packArgs)
		}
	}
}
