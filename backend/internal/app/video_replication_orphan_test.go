package app

import (
	"context"
	"testing"
	"time"

	"yingce/backend/internal/model"
)

func TestVideoReplicationOrphanedAnalysisRecoversAfterStaleHeartbeat(t *testing.T) {
	svc, db := newVideoReplicationTestService(t)
	if err := db.AutoMigrate(&model.SystemSetting{}); err != nil {
		t.Fatal(err)
	}
	analysisJSON := `{"viral":{"studioStory":{"id":"story-1","plot":"剧情已保留"}}}`
	project := &model.VideoReplicationProject{
		ID: newID(), UserID: "user-orphan", Status: model.VideoReplicationStatusDraft,
		AnalysisJSON: analysisJSON,
	}
	if err := svc.repo.CreateVideoReplicationProject(project); err != nil {
		t.Fatal(err)
	}
	lease := time.Now().Add(videoReplicationAnalysisLease).UTC().Truncate(time.Second)
	if claimed, err := svc.repo.ClaimVideoReplicationAnalysis(project.UserID, project.ID, lease, map[string]any{"stage": "正在检查"}); err != nil || !claimed {
		t.Fatalf("claim failed: %v %v", claimed, err)
	}

	// Freshly updated analyzing project must NOT be expired prematurely.
	stored, err := svc.repo.VideoReplicationProject(project.UserID, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	stored, err = svc.maybeExpireStuckVideoReplicationAnalysis(project.UserID, stored)
	if err != nil {
		t.Fatal(err)
	}
	freshView, err := svc.videoReplicationView(stored)
	if err != nil {
		t.Fatal(err)
	}
	if freshView.Status != model.VideoReplicationStatusAnalyzing {
		t.Fatalf("fresh analyzing project was prematurely expired: %s", freshView.Status)
	}

	// Backdate updated_at past stale threshold with no active in-memory runner.
	staleAt := time.Now().UTC().Add(-videoReplicationAnalysisStaleAfter - time.Minute)
	if err := db.Model(&model.VideoReplicationProject{}).Where("id = ?", project.ID).Update("updated_at", staleAt).Error; err != nil {
		t.Fatal(err)
	}

	stored, err = svc.repo.VideoReplicationProject(project.UserID, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	stored, err = svc.maybeExpireStuckVideoReplicationAnalysis(project.UserID, stored)
	if err != nil {
		t.Fatal(err)
	}
	recovered, err := svc.videoReplicationView(stored)
	if err != nil {
		t.Fatal(err)
	}
	if recovered.Status != model.VideoReplicationStatusFailed || recovered.Stage != "分析中断" || recovered.AnalysisLeaseUntil != nil {
		t.Fatalf("expected orphaned project to recover cleanly, got status=%s stage=%s lease=%v", recovered.Status, recovered.Stage, recovered.AnalysisLeaseUntil)
	}
	if recovered.Analysis == nil || recovered.Analysis.Viral == nil || recovered.Analysis.Viral.StudioStory == nil || recovered.Analysis.Viral.StudioStory.ID != "story-1" {
		t.Fatalf("expected Step 1-3 story data to be preserved after orphan recovery, got %+v", recovered.Analysis)
	}
}

func TestVideoReplicationDrainAndStartupSweep(t *testing.T) {
	svc, db := newVideoReplicationTestService(t)

	// Active runner should block Drain until it finishes cleanly.
	_, cancel := context.WithCancel(context.Background())
	defer cancel()
	unreg := registerVideoReplicationAnalysis("active-proj", cancel)
	drained := make(chan struct{})
	go func() {
		ctx, c := context.WithTimeout(context.Background(), 2*time.Second)
		defer c()
		svc.DrainVideoReplicationAnalyses(ctx)
		close(drained)
	}()
	select {
	case <-drained:
		t.Fatal("drain returned while analysis runner was still active")
	case <-time.After(80 * time.Millisecond):
	}
	unreg()
	select {
	case <-drained:
	case <-time.After(1 * time.Second):
		t.Fatal("drain did not finish after runner exited")
	}

	// Startup sweep recovers stale orphaned rows while leaving fresh rows alone.
	staleProj := &model.VideoReplicationProject{ID: newID(), UserID: "u1", Status: model.VideoReplicationStatusDraft, AnalysisJSON: `{"viral":{"scriptVersion":2}}`}
	freshProj := &model.VideoReplicationProject{ID: newID(), UserID: "u1", Status: model.VideoReplicationStatusDraft}
	for _, p := range []*model.VideoReplicationProject{staleProj, freshProj} {
		if err := svc.repo.CreateVideoReplicationProject(p); err != nil {
			t.Fatal(err)
		}
		lease := time.Now().Add(videoReplicationAnalysisLease).UTC().Truncate(time.Second)
		if ok, err := svc.repo.ClaimVideoReplicationAnalysis(p.UserID, p.ID, lease, nil); err != nil || !ok {
			t.Fatalf("claim failed: %v %v", ok, err)
		}
	}
	staleAt := time.Now().UTC().Add(-videoReplicationAnalysisStaleAfter - time.Minute)
	if err := db.Model(&model.VideoReplicationProject{}).Where("id = ?", staleProj.ID).Update("updated_at", staleAt).Error; err != nil {
		t.Fatal(err)
	}
	svc.RecoverOrphanedVideoReplicationAnalyses()

	gotStale, _ := svc.repo.VideoReplicationProject("u1", staleProj.ID)
	gotFresh, _ := svc.repo.VideoReplicationProject("u1", freshProj.ID)
	if gotStale.Status != model.VideoReplicationStatusFailed || gotStale.AnalysisLeaseUntil != nil {
		t.Fatalf("stale project not swept: status=%s lease=%v", gotStale.Status, gotStale.AnalysisLeaseUntil)
	}
	if gotFresh.Status != model.VideoReplicationStatusAnalyzing {
		t.Fatalf("fresh project was erroneously swept: status=%s", gotFresh.Status)
	}
}
