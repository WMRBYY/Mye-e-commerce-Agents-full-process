package app

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func newResourceFallbackTestService(t *testing.T) (*Service, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+newID()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(
		&model.Resource{},
		&model.ResourceOffloadJob{},
		&model.UploadReservation{},
		&model.UserStorageGrant{},
		&model.UserStorageState{},
		&model.UserOSSSetting{},
		&model.SystemSetting{},
		&model.StorageLocation{},
		&model.UserDailyActivity{},
	); err != nil {
		t.Fatal(err)
	}
	return &Service{repo: repository.New(db), dataDir: t.TempDir()}, db
}

// TestStoreResourceFailsWhenOSSUnavailable ensures an enabled object-storage
// configuration does not silently change the resource to local storage.
func TestStoreResourceFailsWhenOSSUnavailable(t *testing.T) {
	t.Setenv("CANVAS_ALLOWED_PRIVATE_UPSTREAM_HOSTS", "127.0.0.1")
	service, db := newResourceFallbackTestService(t)
	seedOSSEnabled(t, db, "user-1", "http://127.0.0.1:1")

	resource, created, err := service.storeResource(
		"user-1", "video", "intro.mp4", "video/mp4", 1024,
		1920, 1080, 0, bytes.NewReader([]byte("fake-mp4-bytes")), nil, false,
	)
	if err == nil {
		t.Fatal("storeResource() error = nil, want OSS upload error")
	}
	if !created {
		t.Fatal("storeResource returned created=false, want true for persisted failed resource")
	}
	if resource != nil {
		t.Fatalf("storeResource returned resource = %#v, want nil on failed upload", resource)
	}

	var stored model.Resource
	if err := db.First(&stored).Error; err != nil {
		t.Fatalf("failed resource was not persisted: %v", err)
	}
	if stored.Status != model.ResourceStatusFailed {
		t.Fatalf("resource.Status = %q, want %q", stored.Status, model.ResourceStatusFailed)
	}
	if stored.Provider != "aliyun" || stored.Endpoint != "http://127.0.0.1:1" || stored.Bucket != "test-bucket" || stored.StorageSettingID == "" {
		t.Fatalf("resource OSS binding changed after failed upload: provider=%q endpoint=%q bucket=%q setting=%q", stored.Provider, stored.Endpoint, stored.Bucket, stored.StorageSettingID)
	}
	if _, err := os.Stat(filepath.Join(service.dataDir, "resources")); !os.IsNotExist(err) {
		t.Fatalf("local resources directory exists after failed OSS upload: err=%v", err)
	}
}

// TestStoreResourceLocalPathUnaffectedByOSS 未启用 OSS 时上传仍走本地存储，不受其他用户 OSS 设置影响。
func TestStoreResourceLocalPathUnaffectedByOSS(t *testing.T) {
	service, db := newResourceFallbackTestService(t)
	seedOSSEnabled(t, db, "user-other", "http://127.0.0.1:1")

	resource, created, err := service.storeResource(
		"user-2", "video", "local.mp4", "video/mp4", 512,
		1280, 720, 0, bytes.NewReader([]byte("local-bytes")), nil, false,
	)
	if err != nil {
		t.Fatalf("storeResource: %v", err)
	}
	if !created {
		t.Fatal("storeResource returned created=false, want true")
	}
	if resource.Provider != "local" {
		t.Fatalf("resource.Provider = %q, want local", resource.Provider)
	}
	payload, err := os.ReadFile(filepath.Join(service.dataDir, "resources", filepath.FromSlash(resource.ObjectKey)))
	if err != nil {
		t.Fatalf("local object not written: %v", err)
	}
	if string(payload) != "local-bytes" {
		t.Fatalf("local object content = %q, want local-bytes", payload)
	}
}

func seedOSSEnabled(t *testing.T, db *gorm.DB, userID string, endpoint string) {
	t.Helper()
	platform := model.SystemSetting{Key: ossSettingKey, ValueJSON: `{"allowUserS3":true}`}
	if err := db.Create(&platform).Error; err != nil {
		t.Fatal(err)
	}
	setting := model.UserOSSSetting{
		ID:        newID(),
		UserID:    userID,
		Enabled:   true,
		ValueJSON: `{"provider":"aliyun","endpoint":"` + endpoint + `","bucket":"test-bucket","accessKeyId":"ak-test","accessKeySecret":"sk-plaintext","region":"cn-shenzhen"}`,
	}
	if err := db.Create(&setting).Error; err != nil {
		t.Fatal(err)
	}
}

// TestStoreUploadedResourceLocalFirstForPlatformStorage ensures large/video uploads
// bound for platform object storage complete immediately to local disk and enqueue a
// background offload job, while user-owned OSS stays synchronous and fails closed.
func TestStoreUploadedResourceLocalFirstForPlatformStorage(t *testing.T) {
	t.Setenv("CANVAS_ALLOWED_PRIVATE_UPSTREAM_HOSTS", "127.0.0.1")
	service, db := newResourceFallbackTestService(t)

	// 1. Seed a platform storage location (Scope: "platform") bound to an unreachable endpoint
	//    so synchronous upload would fail immediately if local-first didn't engage.
	loc := model.StorageLocation{
		ID:             newID(),
		Scope:          "platform",
		Provider:       "aliyun",
		LocationDigest: "plat-digest-1",
		ValueJSON:      `{"provider":"aliyun","endpoint":"http://127.0.0.1:1","bucket":"plat-bucket"}`,
		Active:         true,
	}
	if err := db.Create(&loc).Error; err != nil {
		t.Fatal(err)
	}
	res := &model.Resource{
		ID:               newID(),
		UserID:           "user-plat",
		Kind:             "video",
		Status:           model.ResourceStatusPending,
		Provider:         "aliyun",
		Endpoint:         "http://127.0.0.1:1",
		Bucket:           "plat-bucket",
		StorageSettingID: loc.ID,
		ObjectKey:        "users/user-plat/video/clip.mp4",
		MimeType:         "video/mp4",
		Size:             12,
	}
	if err := db.Create(res).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := service.storeUploadedResourceObject(res, "clip.mp4", bytes.NewReader([]byte("0123456789ab"))); err != nil {
		t.Fatalf("expected platform video upload local-first to succeed, got %v", err)
	}
	if res.Provider != "local" {
		t.Fatalf("expected resource provider=local after local-first, got %q", res.Provider)
	}
	var job model.ResourceOffloadJob
	if err := db.Where("resource_id = ?", res.ID).First(&job).Error; err != nil {
		t.Fatalf("expected pending offload job created, got %v", err)
	}
	if job.TargetProvider != "aliyun" || job.TargetBucket != "plat-bucket" || job.Status != model.ResourceOffloadStatusPending {
		t.Fatalf("unexpected offload job: %+v", job)
	}
	payload, err := os.ReadFile(filepath.Join(service.dataDir, "resources", filepath.FromSlash(res.ObjectKey)))
	if err != nil || string(payload) != "0123456789ab" {
		t.Fatalf("local-first file mismatch: err=%v data=%q", err, string(payload))
	}

	// 2. User-owned OSS upload MUST NOT use local-first.
	seedOSSEnabled(t, db, "user-own", "http://127.0.0.1:1")
	ownRes, created, err := service.storeUploadedResource(
		"user-own", "video", "own.mp4", "video/mp4", 12,
		1280, 720, 0, bytes.NewReader([]byte("0123456789ab")), nil, false,
	)
	if err == nil || !created || ownRes != nil {
		t.Fatalf("expected user-owned OSS upload to fail synchronously without local fallback (created=%v res=%v err=%v)", created, ownRes, err)
	}
	var ownJobCount int64
	db.Model(&model.ResourceOffloadJob{}).Where("user_id = ?", "user-own").Count(&ownJobCount)
	if ownJobCount != 0 {
		t.Fatalf("expected zero offload jobs for user-owned OSS, got %d", ownJobCount)
	}
}
