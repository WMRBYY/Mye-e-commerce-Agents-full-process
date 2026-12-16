package app

import (
	"encoding/csv"
	"strings"
	"testing"
	"time"

	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func openAuditTestDB(t *testing.T, models ...any) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+newID()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(models...); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestAuditAdminAccountSecurityRemediation(t *testing.T) {
	db := openAuditTestDB(t, &model.User{}, &model.AuthSession{}, &model.AdminAuditEvent{})
	svc := &Service{repo: repository.New(db)}
	now := time.Now().UTC()
	admin := &model.User{ID: "admin-1", Username: "admin", Email: "admin@example.com", Role: model.UserRoleAdmin, Status: model.UserStatusActive}
	member := &model.User{
		ID:              "user-1",
		Username:        "alice",
		Email:           "alice@example.com",
		EmailVerifiedAt: &now,
		DisplayName:     "Alice",
		Role:            model.UserRoleUser,
		Status:          model.UserStatusActive,
		AvatarVersion:   "v7",
	}
	for _, u := range []*model.User{admin, member} {
		if err := db.Create(u).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Create(&model.AuthSession{ID: "sess-1", UserID: member.ID, TokenHash: hashToken("secret-1"), ExpiresAt: time.Now().Add(time.Hour)}).Error; err != nil {
		t.Fatal(err)
	}

	// H01: last active admin cannot be demoted or disabled.
	if _, err := svc.UpdateUser(admin, admin.ID, UpdateUserRequest{Role: model.UserRoleUser}); err == nil {
		t.Fatal("demoting last active admin unexpectedly succeeded")
	}
	if _, err := svc.UpdateUser(admin, admin.ID, UpdateUserRequest{Status: model.UserStatusDisabled}); err == nil {
		t.Fatal("disabling last active admin unexpectedly succeeded")
	}
	if err := svc.DeleteUser(admin, admin.ID); err == nil {
		t.Fatal("DeleteUser on last active admin unexpectedly succeeded")
	}

	// H02/H03: changing email clears email_verified_at, revokes sessions, and does not clobber unrelated columns.
	updated, err := svc.UpdateUser(admin, member.ID, UpdateUserRequest{Email: "alice-new@example.com"})
	if err != nil {
		t.Fatalf("UpdateUser email failed: %v", err)
	}
	if updated.EmailVerifiedAt != nil {
		t.Fatalf("EmailVerifiedAt = %v, want nil after email change", updated.EmailVerifiedAt)
	}
	if updated.AvatarVersion != "v7" {
		t.Fatalf("AvatarVersion = %q, want preserved v7", updated.AvatarVersion)
	}
	var sessionCount int64
	if err := db.Model(&model.AuthSession{}).Where("user_id = ?", member.ID).Count(&sessionCount).Error; err != nil {
		t.Fatal(err)
	}
	if sessionCount != 0 {
		t.Fatalf("email change left %d active sessions, want 0", sessionCount)
	}
}

func TestAuditAnalyticsCSVEscapesFormulaCells(t *testing.T) {
	db := openAuditTestDB(t, &model.User{}, &model.ModelChannel{}, &model.BillingOrder{}, &model.Task{}, &model.ApiCallLog{})
	svc := &Service{repo: repository.New(db)}
	admin := &model.User{ID: "admin-1", Username: "admin", Role: model.UserRoleAdmin, Status: model.UserStatusActive}
	user := &model.User{ID: "user-1", Username: "=cmd|'/C calc'!A0", DisplayName: "+evil", Role: model.UserRoleUser, Status: model.UserStatusActive}
	for _, u := range []*model.User{admin, user} {
		if err := db.Create(u).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Create(&model.ApiCallLog{
		ID:           "log-csv-1",
		UserID:       user.ID,
		Capability:   "text",
		Model:        "@SUM(A1:A2)",
		Status:       "failed",
		Error:        "-2+3",
		ErrorCode:    "=1+1",
		StartedAt:    time.Now().UTC(),
		CreatedAt:    time.Now().UTC(),
	}).Error; err != nil {
		t.Fatal(err)
	}

	raw, err := svc.AdminAPICallLogsCSV(admin, APICallLogQuery{})
	if err != nil {
		t.Fatalf("AdminAPICallLogsCSV failed: %v", err)
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(raw), "\xEF\xBB\xBF"))).ReadAll()
	if err != nil {
		t.Fatalf("parse csv failed: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("csv rows = %d, want 2", len(rows))
	}
	row := rows[1]
	// Columns: 1=用户(displayName), 2=用户账号(username), 4=模型, 18=错误码, 19=错误
	for _, idx := range []int{1, 2, 4, 18, 19} {
		if !strings.HasPrefix(row[idx], "'") {
			t.Errorf("csv col %d = %q, want leading single quote formula escape", idx, row[idx])
		}
	}
}

func TestAuditVideoReplicationAssetMutationInvalidatesPlanAndRejectsDuplicateReorder(t *testing.T) {
	params := VideoReplicationParameters{
		ReplaceMode:        "product",
		ChannelID:          "system",
		Model:              "video",
		ReferenceMode:      "reference",
		MaxReferenceImages: 4,
		ShotSeconds:        []int{10},
	}
	svc, project, db := videoReplicationAcceptanceProject(t, params, 1)
	if _, err := svc.ConfirmVideoReplicationPlan(project.UserID, project.ID, VideoReplicationPlanInput{
		Strategy:  VideoReplicationStrategySegmented,
		AudioMode: videoReplicationAudioMute,
	}); err != nil {
		t.Fatalf("ConfirmVideoReplicationPlan failed: %v", err)
	}
	confirmed, err := svc.repo.VideoReplicationProject(project.UserID, project.ID)
	if err != nil || confirmed.PlanConfirmedAt == nil {
		t.Fatalf("plan not confirmed: err=%v confirmed=%v", err, confirmed)
	}

	// Add second product image directly so reorder has 2 assets.
	assetsBefore, err := svc.repo.VideoReplicationAssets(project.UserID, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	var prodID string
	for _, a := range assetsBefore {
		if a.Category == model.VideoReplicationAssetProductImage {
			prodID = a.ID
			break
		}
	}
	second := model.VideoReplicationAsset{
		ID:         newID(),
		ProjectID:  project.ID,
		UserID:     project.UserID,
		Category:   model.VideoReplicationAssetProductImage,
		ResourceID: "res-product-2",
		SortOrder:  2,
	}
	if err := db.Create(&second).Error; err != nil {
		t.Fatal(err)
	}

	// Duplicate IDs in reorder must be rejected.
	if _, err := svc.ReorderVideoReplicationAssets(project.UserID, project.ID, VideoReplicationReorderInput{
		Category: model.VideoReplicationAssetProductImage,
		IDs:      []string{prodID, prodID},
	}); err == nil {
		t.Fatal("duplicate asset IDs in reorder unexpectedly succeeded")
	}

	// Valid reorder must invalidate PlanConfirmedAt.
	if _, err := svc.ReorderVideoReplicationAssets(project.UserID, project.ID, VideoReplicationReorderInput{
		Category:  model.VideoReplicationAssetProductImage,
		IDs:       []string{second.ID, prodID},
		PrimaryID: second.ID,
	}); err != nil {
		t.Fatalf("valid reorder failed: %v", err)
	}
	afterReorder, err := svc.repo.VideoReplicationProject(project.UserID, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if afterReorder.PlanConfirmedAt != nil {
		t.Fatalf("PlanConfirmedAt remained %v after asset reorder, want nil", afterReorder.PlanConfirmedAt)
	}
}
