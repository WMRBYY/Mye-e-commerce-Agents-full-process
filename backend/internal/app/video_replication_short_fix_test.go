package app

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"yingce/backend/internal/model"
)

func TestViralCreativeTextEmitsStructuredChineseWithoutRawJSON(t *testing.T) {
	brief := &ViralCreativeBrief{
		Version:      1,
		Genre:        "母婴用品日常互动演示",
		Era:          "现代",
		World:        "写实生活场景",
		Medium:       "live-action",
		VisualStyle:  "明亮柔光",
		ArtDirection: "浅色爬行垫",
		Characters:   "婴儿与玩具",
		Performance:  "抬头注视",
		Sound:        "儿歌背景音乐",
		Preserve:     []string{"双耳向前合拢盖住眼睛再展开"},
		Adapt:        []string{"更换玩具外观"},
		Conflicts:    nil,
	}
	text := viralCreativeText(brief)
	if strings.Contains(text, `"version"`) || strings.Contains(text, `"conflicts"`) || strings.Contains(text, "{") || strings.Contains(text, "}") {
		t.Fatalf("viralCreativeText leaked raw JSON: %s", text)
	}
	for _, want := range []string{"题材：母婴用品日常互动演示", "媒介：live-action", "视觉风格：明亮柔光", "双耳向前合拢盖住眼睛再展开"} {
		if !strings.Contains(text, want) {
			t.Fatalf("viralCreativeText missing %q: %s", want, text)
		}
	}
	if !rawJSONLeakPattern.MatchString(`{"version":1,"genre":"test","visualStyle":"a","conflicts":null}`) {
		t.Fatal("rawJSONLeakPattern did not detect leaked creativeBrief JSON")
	}
}

func TestVideoReplicationModelAllowedRejectsZeroMaxVideos(t *testing.T) {
	svc, db := newVideoReplicationTestService(t)
	if err := db.AutoMigrate(&model.ModelChannel{}, &model.ChannelModel{}, &model.SystemSetting{}); err != nil {
		t.Fatal(err)
	}
	ch := model.ModelChannel{ID: "ch-no-vid", Name: "NoVid", Scope: model.ChannelScopeSystem, Enabled: true, BaseURL: "https://example.com"}
	cm := model.ChannelModel{
		ID:                   "cm-no-vid",
		ChannelID:            "ch-no-vid",
		ModelKey:             "no-video-ref",
		Capability:           "video",
		Enabled:              true,
		CapabilityConfigJSON: `{"version":1,"video":{"references":{"maxImages":9,"maxVideos":0,"maxAudios":0},"duration":{"selection":"range","min":4,"max":15,"step":1,"default":6},"ratios":["9:16"],"defaultRatio":"9:16","resolutions":["720p"],"defaultResolution":"720p","generateAudio":{"supported":true,"default":true},"watermark":{"supported":false,"default":false},"operations":["text_to_video","image_to_video","reference_to_video"]}}`,
	}
	if err := db.Create(&ch).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&cm).Error; err != nil {
		t.Fatal(err)
	}
	settingJSON := `{"restrictVideoModels":true,"videoModels":[{"channelModelId":"cm-no-vid","channelId":"ch-no-vid","modelKey":"no-video-ref","enabled":true,"ratios":["9:16"],"resolutions":["720p"],"defaultRatio":"9:16","defaultResolution":"720p","generateAudio":true,"allowAudioToggle":true}]}`
	if err := db.Create(&model.SystemSetting{Key: videoReplicationSettingKey, ValueJSON: settingJSON}).Error; err != nil {
		t.Fatal(err)
	}
	err := svc.videoReplicationModelAllowed(VideoReplicationParameters{ChannelID: "ch-no-vid", Model: "no-video-ref", Ratio: "9:16", Resolution: "720p", GenerateAudio: true, ReplaceMode: "product"})
	if err == nil || !strings.Contains(err.Error(), "参考视频") {
		t.Fatalf("expected rejection for maxVideos=0 in replication mode, got %v", err)
	}
	err = svc.videoReplicationModelAllowed(VideoReplicationParameters{ChannelID: "ch-no-vid", Model: "no-video-ref", Ratio: "9:16", Resolution: "720p", GenerateAudio: true, Viral: &ViralPlanOptions{Mode: "studio"}})
	if err != nil {
		t.Fatalf("short-film text/image mode should still allow maxVideos=0 model, got %v", err)
	}
}

func TestEnsureResourceOffloadedForProviderReturnsSafely(t *testing.T) {
	svc, db := newVideoReplicationTestService(t)
	if err := db.AutoMigrate(&model.Resource{}, &model.ResourceOffloadJob{}, &model.UserOSSSetting{}, &model.UploadReservation{}, &model.CanvasSnapshotResource{}, &model.UserDailyActivity{}, &model.UserDailyUploadUsage{}, &model.UserStorageState{}, &model.UserStorageGrant{}, &model.SystemSetting{}); err != nil {
		t.Fatal(err)
	}
	localKey := "users/u/video/2026/12/20/test.mp4"
	fullPath := filepath.Join(svc.dataDir, "resources", filepath.FromSlash(localKey))
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fullPath, []byte("mp4-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := &model.Resource{ID: "res-local-1", UserID: "u", Kind: "video", Status: model.ResourceStatusReady, Provider: "local", ObjectKey: localKey, MimeType: "video/mp4", Size: 9, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if err := db.Create(res).Error; err != nil {
		t.Fatal(err)
	}
	// Without an offload job, helper returns original resource safely without panic.
	got := svc.ensureResourceOffloadedForProvider(context.Background(), res)
	if got == nil || got.ID != res.ID {
		t.Fatalf("unexpected resource: %+v", got)
	}
	// UploadResourceFileSync writes directly to configured store (local when OSS disabled).
	saved, err := svc.UploadResourceFileSync("u", "clip.mp4", 8, "video", 720, 1280, 5000, bytes.NewReader([]byte("\x00\x00\x00\x18ftyp")), "sync-test-1")
	if err != nil || saved == nil || saved.Status != model.ResourceStatusReady {
		t.Fatalf("UploadResourceFileSync failed: saved=%+v err=%v", saved, err)
	}
	// Verify no async offload job is queued when platform storage is local.
	if job, err := svc.repo.ResourceOffloadJobByResourceID(saved.ID); err != nil || job != nil {
		t.Fatalf("expected no offload job, got job=%+v err=%v", job, err)
	}
}
