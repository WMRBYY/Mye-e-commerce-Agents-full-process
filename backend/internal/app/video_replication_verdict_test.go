package app

import (
	"encoding/json"
	"os"
	"testing"
	"yingce/backend/internal/model"
)

func TestVideoReplicationHistoricalResidual(t *testing.T) {
	raw := []byte(`{"params":{"replaceMode":"product"},"quality":{"passed":true,"durationMs":15000,"checks":[{"name":"商品替换复核","status":"warn","detail":"旧商品","issues":[{"start":4.44,"end":5,"evidence":"旧玩具"},{"start":5,"end":6.11,"evidence":"旧按钮"},{"start":11.67,"end":15,"evidence":"片尾回变"}]}]}}`)
	if path := os.Getenv("REPLICATION_CASE"); path != "" {
		var err error
		raw, err = os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
	}
	var record struct {
		Params  VideoReplicationParameters
		Quality json.RawMessage
	}
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatal(err)
	}
	svc, db := newVideoReplicationTestService(t)
	params, _ := json.Marshal(record.Params)
	project := model.VideoReplicationProject{ID: "p", UserID: "u", Status: "completed", VideoType: "product", ParametersJSON: string(params)}
	out := model.VideoReplicationOutput{ID: "o", UserID: "u", ProjectID: "p", ResourceID: "old", Status: "succeeded", QualityJSON: string(record.Quality)}
	if err := db.Create(&project).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&out).Error; err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		v, err := svc.videoReplicationView(&project)
		if err != nil || len(v.Outputs) != 1 {
			t.Fatal(err)
		}
		o := v.Outputs[0]
		if v.Status != "completed" || o.Status != "succeeded" || o.ResourceID != "old" || o.Quality == nil || o.Quality.Passed {
			t.Fatalf("playable output with review issues should remain deliverable but report honest passed=false: %+v (quality=%+v)", o, o.Quality)
		}
		last := o.Quality.Checks[len(o.Quality.Checks)-1]
		if len(last.Issues) != 3 || last.Issues[0].Start != 4.44 || last.Issues[2].End != 15 {
			t.Fatal(last)
		}
	}
	saved, err := svc.repo.VideoReplicationOutputs("u", "p")
	if err != nil || len(saved) != 1 || saved[0].Status != "succeeded" || saved[0].QualityJSON != out.QualityJSON {
		t.Fatal("mutated archived output")
	}
}

func TestVideoReplicationEveryReplacementMode(t *testing.T) {
	for mode, types := range map[string]string{"model": "model", "face": "face", "product": "product", "background": "background", "clothing": "apparel", "precise-person": "model", "precise-product": "product", "dance": "model", "combination": "product,model,background"} {
		t.Run(mode, func(t *testing.T) {
			p := VideoReplicationParameters{ReplaceMode: mode}
			if mode == "dance" {
				p.Dance = true
				p.ReplaceMode = "model"
			}
			ts := videoReplicationTargets(types)
			w := replicationReviewWindows(15000, 4)
			if len(w) != 1 || w[0].Count != 4 {
				t.Fatal(w)
			}
			for _, target := range ts {
				w[0].Reports = append(w[0].Reports, replicationTargetReport{target, true, []string{"000001111", "111111111", "111000011", "111111111"}, []videoReplicationProductIssue{}})
			}
			judge := func() string {
				return replacementFailure(types, p, &VideoReplicationQuality{Passed: true, Checks: replacementChecks(ts, w, 15000)})
			}
			if s := judge(); s != "" {
				t.Fatal(s)
			}
			// Advisory visual checks downgrade to warn/skipped without failing playable files.
			last := &w[0].Reports[len(ts)-1]
			for _, bad := range []string{"11111111X", "?11111111", "1", "1111111111", ""} {
				last.Sheets[3] = bad
				if judge() != "" {
					t.Fatalf("advisory sheet %q should not block playable video delivery", bad)
				}
			}
			// Only genuine file integrity failure blocks delivery.
			corrupt := &VideoReplicationQuality{Passed: false, Checks: []VideoReplicationQualityCheck{{Name: "视频文件有效性", Status: "fail", Detail: "文件损坏"}}}
			if replacementFailure(types, p, corrupt) == "" {
				t.Fatal("corrupt video file should still fail")
			}
		})
	}
	if replacementFailure("product", VideoReplicationParameters{ViralSource: "viral"}, nil) != "" {
		t.Fatal("affected viral creation")
	}
}

func TestVideoReplicationWindowCoverage(t *testing.T) {
	for _, n := range []int{1, 2, 3, 4} {
		w := replicationReviewWindows(119977, n)
		if len(w) > 4 || len(w) == 0 {
			t.Fatal(w)
		}
		for i := range w {
			w[i].Reports = []replicationTargetReport{{"product", true, make([]string, w[i].Count), []videoReplicationProductIssue{}}}
			for j := range w[i].Reports[0].Sheets {
				w[i].Reports[0].Sheets[j] = "000000000"
			}
		}
		check := func() VideoReplicationQualityCheck { return replacementChecks([]string{"product"}, w, 119977)[0] }
		if check().Status != "skipped" {
			t.Fatal("never saw target")
		}
		w[0].Reports[0].Sheets[0] = "001100000"
		if check().Status != "pass" {
			t.Fatal(check())
		}
		w[len(w)-1].Reports = nil
		if check().Status != "skipped" {
			t.Fatal("missing final window")
		}
	}
}

func TestVideoReplicationReviewReservesTargets(t *testing.T) {
	var as []model.VideoReplicationAsset
	for _, c := range []string{"product_image", "product_image", "model_image", "background_image", "packaging_image", "product_detail_image"} {
		as = append(as, model.VideoReplicationAsset{ResourceID: c, Category: c})
	}
	refs, capacity := replicationReviewReferences("product,model,background", as, "anchor", 8)
	if capacity != 1 || len(refs) != 6 || refs[0].ResourceID != "anchor" {
		t.Fatal(refs)
	}
	if _, capacity = replicationReviewReferences("product,model,background", as, "anchor", 7); capacity != 0 {
		t.Fatal("dropped target to fit channel")
	}
	if _, capacity = replicationReviewReferences("product,face", as, "", 12); capacity != 0 {
		t.Fatal("missing face reference")
	}
}
