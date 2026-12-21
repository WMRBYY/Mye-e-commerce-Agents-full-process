package app

import (
	"strings"
	"testing"

	"yingce/backend/internal/model"
	"yingce/backend/internal/viraldirector"
)

func TestVideoReplicationQualityUnblocksHistoricalOrientationAndSkippedFailures(t *testing.T) {
	p := VideoReplicationParameters{Workspace: "video", ReplaceMode: "product", Auto: true}
	for _, tc := range []struct {
		name   string
		checks []VideoReplicationQualityCheck
		errMsg string
	}{
		{
			name: "rotation orientation nitpick",
			checks: []VideoReplicationQualityCheck{
				{Name: "视频文件有效性", Status: "pass", Detail: "h264 · 720x1280 · 24.00 fps"},
				{Name: "视频时长", Status: "pass", Detail: "28.0 秒"},
				{Name: "音轨", Status: "pass", Detail: "包含音轨"},
				{Name: "黑屏", Status: "pass", Detail: "未发现长黑场"},
				{Name: "商品替换复核", Status: "fail", Detail: "0.5 秒：转动时商品朝向偏差，原片左侧，成片斜前"},
			},
			errMsg: "商品替换复核：0.5 秒：转动时商品朝向偏差",
		},
		{
			name: "skipped replacement verification",
			checks: []VideoReplicationQualityCheck{
				{Name: "视频文件有效性", Status: "pass", Detail: "h264 · 720x1280 · 24.00 fps"},
				{Name: "商品替换复核", Status: "skipped", Detail: "未能核实全部抽样画面的替换效果"},
			},
			errMsg: "未能核实完整替换，请对照原片检查",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			proj := model.VideoReplicationProject{
				ID:        "proj-1",
				VideoType: "product",
				Status:    model.VideoReplicationStatusFailed,
				Stage:     "成片质量检查未通过：" + tc.errMsg,
				Error:     tc.errMsg,
			}
			view := VideoReplicationOutputView{
				VideoReplicationOutput: model.VideoReplicationOutput{
					ID:         "out-1",
					ProjectID:  "proj-1",
					ResourceID: "res-playable-mp4",
					Status:     "quality_failed",
					Error:      tc.errMsg,
				},
				Quality: &VideoReplicationQuality{
					Passed:     false,
					DurationMs: 28000,
					Checks:     tc.checks,
				},
			}
			wantPassed := true
			for _, c := range tc.checks {
				if c.Status == "fail" || len(c.Issues) > 0 {
					wantPassed = false
					break
				}
			}
			applyReplicationVerdict(&proj, p, &view, true)
			if view.Status != "succeeded" || view.Error != "" || view.Quality.Passed != wantPassed {
				t.Fatalf("expected playable output to recover to succeeded (passed=%v), got %+v (quality=%+v)", wantPassed, view, view.Quality)
			}
			if proj.Status != model.VideoReplicationStatusCompleted || proj.Error != "" || proj.Stage != "完整视频已完成" {
				t.Fatalf("expected project to recover to completed, got status=%s stage=%s err=%s", proj.Status, proj.Stage, proj.Error)
			}
		})
	}
}

func TestVideoReplicationRepairStructureSatisfiesAllPhysicalAndPlacementGates(t *testing.T) {
	video := VideoReplicationVideoAnalysis{
		DurationMs: 10000,
		Shots: []VideoReplicationSourceShot{
			{Index: 0, StartMs: 0, EndMs: 5000, SourceView: "正面", ProductEffect: "light", ProductDisplay: "1.2秒按下按钮射出光束"},
			{Index: 1, StartMs: 5000, EndMs: 10000, SourceView: "转动", ProductEffect: "projection", ProductDisplay: "地面投影图案"},
		},
	}
	segments := []videoReplicationAutoSegment{
		{Index: 1, StartMs: 0, EndMs: 10000, Seconds: 10},
	}
	// Broken/incomplete LLM structure output: missing placements, unknown fit, bad source text, wrong view
	broken := VideoReplicationStructure{
		Segments: []VideoReplicationStructureSegment{
			{
				Index:    1,
				Presence: "",
				Source:   "目标不明确，无法确认 @" + strings.Repeat("超长描述", 200),
				Physical: []replicationPhysicalPlan{
					{Cut: 1, SourceView: "背面", View: "左侧", Support: "不确定", Parts: "同上", Action: "无光束", Fit: "unknown"},
				},
			},
		},
	}
	params := VideoReplicationParameters{Auto: true, ReplaceMode: "product", SubjectHint: "粉色旧小猪玩具", ProductName: "棕色松鼠跳跳毛绒玩具"}
	analysis := &VideoReplicationAnalysis{Videos: []VideoReplicationVideoAnalysis{video}, Product: map[string]any{"appearance": "棕色松鼠毛绒玩具"}}
	repairReplicationStructure("product", video, segments, &broken, analysis, params, "", true, true)

	if err := validateReplicationFunctions(video, segments, &broken, params, "", nil); err != nil {
		t.Fatalf("validateReplicationFunctions failed after repair: %v", err)
	}
	if err := validateReplicationPlacements("product", video, segments, &broken); err != nil {
		t.Fatalf("validateReplicationPlacements failed after repair: %v", err)
	}
	if err := validatePhysicalPlan(video, segments, &broken); err != nil {
		t.Fatalf("validatePhysicalPlan failed after repair: %v", err)
	}
	if err := validateReplicationProductMap(broken, 1); err != nil {
		t.Fatalf("validateReplicationProductMap failed after repair: %v", err)
	}
}

func TestRepairViralScriptForDeliveryFixesMissingDirectorHookLinkAndReferences(t *testing.T) {
	inputs := &ViralScriptInputs{
		Format:          viraldirector.DramaCommerceFormat,
		DirectorVersion: "2026-12-01",
		GenerateAudio:   true,
		TextOverlays:    true,
	}
	options := &ViralPlanOptions{
		Mode:         "studio",
		Format:       viraldirector.DramaCommerceFormat,
		TextOverlays: true,
	}
	insight := ViralInsight{Name: "松鼠宠物玩具", Category: "宠物用品"}
	// Missing @图片1 in HookProductLink, missing Shots[0].Evidence, missing @图片2/@图片3 references,
	// unbound @音频1 tag, undecided action note, missing Transition/Performance/Delivery, drifted timeline.
	script := ViralScript{
		Title: "",
		Director: &ViralDirectorPlan{
			HookProductLink: "通过外星飞船扫描悬念自然带出宠物玩具", // no @图片N!
		},
		Shots: []ViralScriptShot{
			{Start: 0, End: 4.3, Visual: "开场客厅猫咪抬头（或改为狗狗扑向镜头）", Voiceover: "【@音频1】这是什么动静？"},
			{Start: 4.3, End: 14.1, Visual: "主人拿出玩具展示细节"},
		},
	}
	repairViralScriptForDelivery(&script, inputs, options, insight, 15, []int{5, 15}, []string{"2", "3"}, []string{"1", "2", "3"}, nil, "@图片1")

	if !viralTimelineMatches(script.Shots, 15) || !viralTimelineMatchesSegmentCuts(script.Shots, []int{5, 15}) {
		t.Fatalf("timeline/cuts not repaired: %+v", script.Shots)
	}
	if err := validateViralDirection(script, inputs); err != nil {
		t.Fatalf("validateViralDirection failed after repair: %v", err)
	}
	if err := validateViralExecution(script); err != nil {
		t.Fatalf("validateViralExecution failed after repair: %v", err)
	}
	if !viralScriptUsesPlanningReferences(script.Shots, []string{"2", "3"}) {
		t.Fatalf("missing planning references after repair: %+v", script.Shots)
	}
	if err := validateViralScriptChunkReferences(script, []string{"1", "2", "3"}, nil); err != nil {
		t.Fatalf("chunk reference validation failed after repair: %v", err)
	}
}

func TestRepairReferenceViralCreativeBriefClampsTimestampsAndFillsDefaults(t *testing.T) {
	videos := []VideoReplicationVideoAnalysis{
		{
			DurationMs: 12400,
			Shots:      []VideoReplicationSourceShot{{Index: 0, StartMs: 0, EndMs: 3200, Scene: "暖光卧室", Action: "猫咪扑咬毛绒玩具"}},
		},
	}
	raw := &ViralCreativeBrief{
		Medium:   "unknown",
		Evidence: []ViralCreativeEvidence{{Video: 1, Start: 10.0, End: 18.5, Observation: "结尾特写", Confidence: "不确定"}},
	}
	repaired := repairReferenceViralCreativeBrief(raw, videos)
	if err := validateViralReferenceBrief(repaired, videos); err != nil {
		t.Fatalf("validateViralReferenceBrief failed on repaired brief: %v (%+v)", err, repaired)
	}
}
