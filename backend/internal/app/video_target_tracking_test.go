package app

import (
	"errors"
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"yingce/backend/internal/model"
)

func TestTargetTrackingRejectsInvalidSelections(t *testing.T) {
	valid := VideoTargetTrackingInput{ResourceID: "source", Kind: "product", StartMs: 0, EndMs: 4000, Prompts: []VideoTargetPrompt{{FrameMs: 0, Box: &VideoReplicationRegion{X: .2, Y: .2, W: .3, H: .4}}}}
	if err := validateTargetTracking(valid); err != nil {
		t.Fatal(err)
	}
	// Allow minor audio-padding container slack around 120s (e.g. 120104ms), reject > 120600ms.
	slackCopy := valid
	slackCopy.EndMs = 120200
	if err := validateTargetTracking(slackCopy); err != nil {
		t.Fatalf("expected minor container audio slack to pass, got: %v", err)
	}
	for _, modify := range []func(*VideoTargetTrackingInput){
		func(v *VideoTargetTrackingInput) { v.EndMs = 121000 },
		func(v *VideoTargetTrackingInput) { v.Kind = "background" },
		func(v *VideoTargetTrackingInput) {
			v.Prompts = []VideoTargetPrompt{{FrameMs: 4000, Box: valid.Prompts[0].Box}}
		},
		func(v *VideoTargetTrackingInput) {
			v.Prompts = []VideoTargetPrompt{{FrameMs: 0, Box: &VideoReplicationRegion{X: math.NaN(), W: .3, H: .4}}}
		},
		func(v *VideoTargetTrackingInput) {
			v.Prompts = []VideoTargetPrompt{{FrameMs: 0, Box: &VideoReplicationRegion{X: .9, Y: .2, W: .3, H: .4}}}
		},
	} {
		copy := valid
		modify(&copy)
		if validateTargetTracking(copy) == nil {
			t.Fatalf("accepted invalid selection: %+v", copy)
		}
	}
}

func TestTargetTrackingRequiresCompleteActualFrames(t *testing.T) {
	box := &VideoReplicationRegion{X: .1, Y: .1, W: .4, H: .4}
	shape := [][][]float64{{{.1, .1}, {.5, .1}, {.5, .5}, {.1, .5}}}
	frames := []VideoTargetFrame{{FrameMs: 0, Polygons: shape, Box: box}, {FrameMs: 500, Polygons: [][][]float64{}}, {FrameMs: 1000, Polygons: shape, Box: box}, {FrameMs: 1500, Polygons: shape, Box: box}}
	if err := validateTargetFrames(frames, 2, 0, 2000); err != nil {
		t.Fatal(err)
	}
	if validateTargetFrames(frames[:1], 2, 0, 2000) == nil {
		t.Fatal("partial tracking accepted as full video")
	}
	if validateTargetFrames(frames, math.NaN(), 0, 2000) == nil {
		t.Fatal("invalid fps accepted")
	}
	if validateTargetFrames([]VideoTargetFrame{frames[1], frames[1]}, 2, 0, 2000) == nil {
		t.Fatal("duplicate timestamps accepted")
	}
}

func TestTargetTrackingCrossProcessHeartbeatDoesNotFailEarly(t *testing.T) {
	now := time.Now()
	freshOtherProcess := &VideoTargetTracking{
		ID:           "track1",
		Status:       "running",
		OwnerProcess: "another-container-process-uuid",
		CreatedAt:    now.Add(-15 * time.Second),
		UpdatedAt:    now.Add(-1 * time.Second),
	}
	if isTargetTrackingStale(freshOtherProcess, now) {
		t.Fatal("freshly updated running track from another process must not be marked interrupted")
	}
	stale := &VideoTargetTracking{
		ID:           "track2",
		Status:       "running",
		OwnerProcess: targetTrackingProcess,
		CreatedAt:    now.Add(-5 * time.Minute),
		UpdatedAt:    now.Add(-4 * time.Minute),
	}
	if !isTargetTrackingStale(stale, now) {
		t.Fatal("stale heartbeat running track must be marked interrupted")
	}
}

func TestBestTargetTrackingAnchorPrefersPromptedFrame(t *testing.T) {
	tiny := &VideoReplicationRegion{X: 0.01, Y: 0.01, W: 0.03, H: 0.03}
	clearBox := &VideoReplicationRegion{X: 0.25, Y: 0.35, W: 0.40, H: 0.35}
	track := &VideoTargetTracking{
		VideoTargetTrackingInput: VideoTargetTrackingInput{
			Prompts: []VideoTargetPrompt{{FrameMs: 6042}},
		},
		FPS: 24,
		Frames: []VideoTargetFrame{
			{FrameMs: 0, Box: tiny},
			{FrameMs: 42, Box: tiny},
			{FrameMs: 6042, Box: clearBox},
		},
	}
	frameMs, got := bestTargetTrackingAnchor(track)
	if frameMs != 6042 || got == nil || got.W != clearBox.W {
		t.Fatalf("expected prompted frame 6042, got frameMs=%d box=%+v", frameMs, got)
	}
}

func TestTargetCompositeFilterEliminatesChromaBleed(t *testing.T) {
	bin, err := renderFfmpegBinary()
	if err != nil {
		t.Skip("ffmpeg not available")
	}
	w, h, filter := buildTargetCompositeFilter(128, 128, 24)
	if !strings.Contains(filter, "format=gbrp") || !strings.Contains(filter, "gblur=") {
		t.Fatalf("expected gbrp feathered filter, got %s", filter)
	}
	dir := t.TempDir()
	maskFile := filepath.Join(dir, "mask.mp4")
	// Black 128x128 video with a 48x48 white square centered at (40,40).
	if out, err := exec.Command(bin, "-y", "-v", "error", "-f", "lavfi", "-i", "color=c=black:s=128x128:r=24:d=0.2",
		"-vf", "drawbox=x=40:y=40:w=48:h=48:color=white:t=fill,format=yuv420p", "-c:v", "libx264", "-crf", "0", maskFile).CombinedOutput(); err != nil {
		t.Fatalf("create mask failed: %v %s", err, string(out))
	}
	compFile := filepath.Join(dir, "comp.mp4")
	if out, err := exec.Command(bin, "-y", "-v", "error",
		"-f", "lavfi", "-i", fmt.Sprintf("color=c=red:s=%dx%d:r=24:d=0.2", w, h),
		"-f", "lavfi", "-i", fmt.Sprintf("color=c=blue:s=%dx%d:r=24:d=0.2", w, h),
		"-i", maskFile,
		"-filter_complex", filter, "-map", "[out]", "-t", "0.15", "-c:v", "libx264", "-crf", "10", compFile).CombinedOutput(); err != nil {
		t.Fatalf("composite failed: %v %s", err, string(out))
	}
	raw, err := exec.Command(bin, "-v", "error", "-i", compFile, "-vf", "format=rgb24", "-frames:v", "1", "-f", "rawvideo", "-").Output()
	if err != nil || len(raw) < w*h*3 {
		t.Fatalf("read composite frame failed: %v len=%d", err, len(raw))
	}
	// Corner pixel (2,2) outside dilated+feathered zone must remain pure red (no purple chroma bleed!).
	cornerOff := (2*w + 2) * 3
	rOut, gOut, bOut := raw[cornerOff], raw[cornerOff+1], raw[cornerOff+2]
	if rOut < 235 || gOut > 20 || bOut > 20 {
		t.Fatalf("chroma bleed outside mask at (2,2): RGB=(%d,%d,%d)", rOut, gOut, bOut)
	}
	// Center pixel (64,64) inside mask must be pure blue.
	centerOff := (64*w + 64) * 3
	rIn, gIn, bIn := raw[centerOff], raw[centerOff+1], raw[centerOff+2]
	if bIn < 235 || rIn > 20 || gIn > 20 {
		t.Fatalf("unexpected interior color at (64,64): RGB=(%d,%d,%d)", rIn, gIn, bIn)
	}
}

func TestPreciseAudioKeepContract(t *testing.T) {
	personKeep := VideoReplicationParameters{ReplaceMode: "precise-person", AudioMode: "keep", KeepOriginalAudio: true, GenerateAudio: true, RewriteVoice: true}
	if videoReplicationAdaptVoice("model", personKeep, "更换人物") {
		t.Fatal("precise-person must preserve original speech when AudioMode=keep")
	}
	productKeep := VideoReplicationParameters{ReplaceMode: "precise-product", AudioMode: "keep", KeepOriginalAudio: true, GenerateAudio: true}
	if !videoReplicationAdaptVoice("product", productKeep, "更换商品") {
		t.Fatal("precise-product must adapt old product speech even when preserving music/rhythm")
	}
	for _, kind := range []string{"precise-product", "precise-person"} {
		replaceParams := VideoReplicationParameters{ReplaceMode: kind, AudioMode: "replace", GenerateAudio: true, RewriteVoice: true}
		if !videoReplicationAdaptVoice("product", replaceParams, "更换商品") {
			t.Fatalf("%s does not adapt replacement audio", kind)
		}
	}
}

func TestPreciseModesFollowAdminAvailability(t *testing.T) {
	svc, _ := newVideoLinkTestService(t, nil)
	for _, kind := range []string{"precise-person", "precise-product"} {
		params := VideoReplicationParameters{ReplaceMode: kind}
		if err := svc.videoReplicationKindDisabled(params); err != nil {
			t.Fatal(err)
		}
	}
	admin := &model.User{ID: "admin", Role: model.UserRoleAdmin}
	if _, err := svc.UpdateVideoReplicationSetting(admin, VideoReplicationSetting{DisabledKinds: []string{"precise-person"}}); err != nil {
		t.Fatal(err)
	}
	if err := svc.videoReplicationKindDisabled(VideoReplicationParameters{ReplaceMode: "precise-person"}); err == nil {
		t.Fatal("disabled precise person allowed")
	}
	if err := svc.videoReplicationKindDisabled(VideoReplicationParameters{ReplaceMode: "precise-product"}); err != nil {
		t.Fatal(err)
	}
}

func TestApplyTargetCompositeQualityFailsExplicitlyOnError(t *testing.T) {
	ok := VideoReplicationQuality{Passed: true, Checks: []VideoReplicationQualityCheck{{Name: "基础画质", Status: "pass"}}}
	applyTargetCompositeQuality(&ok, nil)
	if !ok.Passed || len(ok.Checks) != 1 {
		t.Fatalf("expected nil composite error to preserve passing quality, got %+v", ok)
	}

	failed := VideoReplicationQuality{Passed: true, Checks: []VideoReplicationQualityCheck{{Name: "基础画质", Status: "pass"}}}
	applyTargetCompositeQuality(&failed, errors.New("duration mismatch"))
	if failed.Passed {
		t.Fatalf("expected composite failure to mark quality failed, got %+v", failed)
	}
	if len(failed.Checks) < 2 || failed.Checks[0].Name != "精准选区蒙版融合" || failed.Checks[0].Status != "fail" || !strings.Contains(failed.Checks[0].Detail, "duration mismatch") {
		t.Fatalf("expected leading fail check for composite error, got %+v", failed.Checks)
	}
}
