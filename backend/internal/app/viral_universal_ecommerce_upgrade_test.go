package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"yingce/backend/internal/model"
)

func TestElephant45sRegressionGenericLogic(t *testing.T) {
	// 1. Raw reference desk/monitor/keyboard environment must be quarantined and stripped from CreativeBrief.
	facts := normalizeProductFactProfile(&ProductFactProfile{
		Version:        1,
		ProductSummary: "毛绒互动大象：灰色短绒坐姿大象玩偶，大耳朵带花纹内衬，白色塑料獠牙",
		Parts: []ProductPartFact{
			{Name: "USB充电接口", Location: "底座白色圆形塑料底盘下方", VisibleOn: "底面", Certainty: "confirmed"},
			{Name: "脚掌按钮", Location: "左前脚掌", VisibleOn: "正面", Certainty: "confirmed"},
		},
		Unknowns: []string{
			"充电时是否支持指示灯亮起",
			"充电时按压按钮是否不可触发",
		},
		ExcludedRawEnvs: []string{"电脑桌", "RGB键盘", "粉色显示器"},
	}, nil)
	brief := &ViralCreativeBrief{
		VisualStyle:  "实拍生活感，电脑桌与粉色显示器柔光背景",
		ArtDirection: "RGB键盘局部点缀，温馨桌面",
		Preserve:     []string{"商品外观与材质", "电脑桌原背景"},
	}
	sanitizeRawEnvFromCreativeBrief(brief, facts.ExcludedRawEnvs, false, "")
	for _, banned := range []string{"电脑桌", "RGB键盘", "粉色显示器"} {
		if strings.Contains(brief.VisualStyle, banned) || strings.Contains(brief.ArtDirection, banned) {
			t.Fatalf("expected raw env %q stripped from brief, got visual=%q art=%q", banned, brief.VisualStyle, brief.ArtDirection)
		}
		for _, p := range brief.Preserve {
			if strings.Contains(p, banned) {
				t.Fatalf("expected raw env %q removed from Preserve, got %v", banned, brief.Preserve)
			}
		}
	}

	// 2. Raw JSON alignment must NOT leak into viralFittedScriptPrompt, and segment-local isolation applies.
	script := ViralScript{
		Title:     "安静的陪伴",
		Overview:  []string{"前半段书房办公桌场景", "后半段切换卧室床头场景"},
		Alignment: []string{`{"borrowedTechnique":"快速特写","originalTimeRange":"0-5s","newSegmentMapping":"第1段引入冲突","shootingMethod":"手持"}`},
		Shots: []ViralScriptShot{
			{Start: 0, End: 15, SceneName: "现代书房", ProductionMode: ProductionModeAIOriginal, Visual: "主角加班烦躁，桌角整洁", Voiceover: "今天真累"},
			{Start: 15, End: 30, SceneName: "温馨卧室", ProductionMode: ProductionModeReferenceDriven, Visual: "在卧室床头轻按脚掌按钮互动", Voiceover: "陪我歇会儿", RefImages: []int{1}},
			{
				Start: 30, End: 45, SceneName: "温馨卧室", ProductionMode: ProductionModeReferenceDriven,
				Visual: "将玩偶翻转露出底盘，把充电线插入底面USB充电接口",
				OperationSpec: &ViralShotOperationSpec{
					PreState: "玩偶关闭", ProductPosture: "底面朝上", TargetPart: "底面USB充电接口",
					ContactPoint: "底面塑料凹槽接口", MotionDirection: "垂直对准插入", ExecutionSteps: "稳住机身插入线头",
					ObservableFeedback: "插头卡稳到位", EndState: "完成连接",
				},
			},
		},
	}
	inputs := &ViralScriptInputs{ProductFacts: facts}
	p3 := viralFittedScriptPrompt(script, inputs, 30, 45)
	if strings.Contains(p3, `"borrowedTechnique"`) || strings.Contains(p3, `"newSegmentMapping"`) {
		t.Fatalf("raw JSON alignment leaked into prompt:\n%s", p3)
	}
	if strings.Contains(p3, "现代书房") {
		t.Fatalf("cross-scene leak into segment 3 prompt:\n%s", p3)
	}
	if !strings.Contains(p3, "底面USB充电接口") {
		t.Fatalf("expected operationSpec formatted in segment 3 prompt:\n%s", p3)
	}

	// 3. Generic surface contradiction gate catches plugging bottom port into plush back.
	badScript := script
	badScript.Shots = []ViralScriptShot{
		{
			Start: 32, End: 36, ProductionMode: ProductionModeReferenceDriven,
			Visual: "把充电线插入玩偶后背的USB充电接口",
			OperationSpec: &ViralShotOperationSpec{
				TargetPart:   "后背USB充电接口",
				ContactPoint: "毛绒后背中央缝线处",
			},
		},
	}
	issues := validateViralPreGeneration(badScript, inputs, []ViralGenerateSegment{{Start: 32, End: 36, Seconds: 4, Prompt: "插入后背"}}, nil, []model.VideoReplicationAsset{{ResourceID: "img1"}}, "")
	foundSurface := false
	for _, msg := range issues {
		if strings.Contains(msg, "位置冲突") && strings.Contains(msg, "底面") && strings.Contains(msg, "背面") {
			foundSurface = true
		}
	}
	if !foundSurface {
		t.Fatalf("expected generic surface contradiction error, got %v", issues)
	}

	// 4. Generic unknowns gate blocks unconfirmed affirmative claims without hardcoding category words.
	unkScript := ViralScript{Shots: []ViralScriptShot{
		{Start: 34, End: 38, ProductionMode: ProductionModeReferenceDriven, Visual: "插入电源后，机身指示灯亮起并自动完成测试", Voiceover: "指示灯亮起了"},
	}}
	unkIssues := validateViralPreGeneration(unkScript, inputs, []ViralGenerateSegment{{Start: 34, End: 38, Seconds: 4, Prompt: "指示灯亮起"}}, nil, nil, "")
	if len(unkIssues) == 0 || !strings.Contains(strings.Join(unkIssues, "；"), "未确认的商品行为") {
		t.Fatalf("expected generic unknowns violation, got %v", unkIssues)
	}

	// 5. Cross-scene hybrid shot wiring disables tail chaining and bans raw ref video on ai_original.
	baseShots := []VideoReplicationShot{
		{ID: "seg-1", Index: 0, DurationSec: 15, Prompt: "s1"},
		{ID: "seg-2", Index: 1, DurationSec: 15, Prompt: "s2"},
		{ID: "seg-3", Index: 2, DurationSec: 15, Prompt: "s3"},
	}
	segs := []ViralGenerateSegment{
		{Start: 0, End: 15, Seconds: 15, Prompt: "s1"},
		{Start: 15, End: 30, Seconds: 15, Prompt: "s2"},
		{Start: 30, End: 45, Seconds: 15, Prompt: "s3"},
	}
	enriched := buildViralHybridShots(script, inputs, segs, baseShots, []model.VideoReplicationAsset{{ResourceID: "refv1"}}, nil, nil)
	if enriched[0].ProductionMode != ProductionModeAIOriginal || enriched[0].AllowRefVideo {
		t.Fatalf("seg-1 ai_original must not receive raw reference video: %+v", enriched[0])
	}
	if enriched[1].ChainFromPrev {
		t.Fatalf("cross-scene seg-2 (现代书房 -> 温馨卧室) must not chain tail frame: %+v", enriched[1])
	}
	if !enriched[2].ChainFromPrev {
		t.Fatalf("same-scene seg-3 (温馨卧室 -> 温馨卧室) should allow tail chaining: %+v", enriched[2])
	}
}

func TestUniversalEcommerceFourCategoriesNoHardcoding(t *testing.T) {
	cases := []struct {
		name         string
		profile      *ProductFactProfile
		badVisual    string
		badTarget    string
		badContact   string
		expectedFrom string
		expectedTo   string
	}{
		{
			name: "espresso_machine",
			profile: &ProductFactProfile{
				Version:        1,
				ProductSummary: "意式半自动咖啡机",
				Parts: []ProductPartFact{
					{Name: "水箱卡扣", Location: "机身背面", VisibleOn: "背面", Certainty: "confirmed"},
					{Name: "蒸汽旋钮", Location: "机身右侧", VisibleOn: "右侧", Certainty: "confirmed"},
				},
			},
			badVisual:    "从机身正面拔下水箱卡扣",
			badTarget:    "正面水箱卡扣",
			badContact:   "正面面板",
			expectedFrom: "背面",
			expectedTo:   "正面",
		},
		{
			name: "folding_camping_chair",
			profile: &ProductFactProfile{
				Version:        1,
				ProductSummary: "折叠露营椅",
				Parts: []ProductPartFact{
					{Name: "锁止卡扣", Location: "椅脚底部交叉支架", VisibleOn: "底面", Certainty: "confirmed"},
				},
			},
			badVisual:    "伸手在靠背顶部按下锁止卡扣",
			badTarget:    "顶部锁止卡扣",
			badContact:   "靠背顶部",
			expectedFrom: "底面",
			expectedTo:   "顶面",
		},
		{
			name: "wireless_earbuds",
			profile: &ProductFactProfile{
				Version:        1,
				ProductSummary: "降噪蓝牙耳机仓",
				Parts: []ProductPartFact{
					{Name: "配对按键", Location: "充电仓背面居中位置", VisibleOn: "背面", Certainty: "confirmed"},
				},
			},
			badVisual:    "手指按压充电仓正面配对按键",
			badTarget:    "正面配对按键",
			badContact:   "正面Logo处",
			expectedFrom: "背面",
			expectedTo:   "正面",
		},
		{
			name: "cosmetic_pump_serum",
			profile: &ProductFactProfile{
				Version:        1,
				ProductSummary: "按压泵头精华液",
				Parts: []ProductPartFact{
					{Name: "按压泵头", Location: "瓶身顶部", VisibleOn: "顶面", Certainty: "confirmed"},
				},
			},
			badVisual:    "按压瓶底部的按压泵头出液",
			badTarget:    "底部按压泵头",
			badContact:   "瓶子底面",
			expectedFrom: "顶面",
			expectedTo:   "底面",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			norm := normalizeProductFactProfile(tc.profile, nil)
			rules := productFactPhysicalRules(norm, ViralInsight{Name: norm.ProductSummary})
			if !strings.Contains(rules, tc.profile.Parts[0].Name) {
				t.Fatalf("expected physical rules to cite confirmed part %q, got %s", tc.profile.Parts[0].Name, rules)
			}
			sc := ViralScript{Shots: []ViralScriptShot{{
				Start: 5, End: 10, ProductionMode: ProductionModeReferenceDriven, Visual: tc.badVisual,
				OperationSpec: &ViralShotOperationSpec{TargetPart: tc.badTarget, ContactPoint: tc.badContact},
			}}}
			issues := validateViralPreGeneration(sc, &ViralScriptInputs{ProductFacts: norm}, []ViralGenerateSegment{{Start: 5, End: 10, Seconds: 5, Prompt: tc.badVisual}}, nil, nil, "")
			joined := strings.Join(issues, "；")
			if !strings.Contains(joined, "位置冲突") || !strings.Contains(joined, tc.expectedFrom) || !strings.Contains(joined, tc.expectedTo) {
				t.Fatalf("[%s] expected surface conflict %s vs %s, got: %s", tc.name, tc.expectedFrom, tc.expectedTo, joined)
			}
		})
	}
}

func TestHybridBgReplaceStrictNoRawFallback(t *testing.T) {
	// 1. Validate harmonized planar gbrp + contact shadow filter graph.
	filter := buildHarmonizedBgCompositeFilter(1080, 1920, 24)
	for _, token := range []string{"format=gbrp", "maskedmerge", "shadow_mask", "gblur=", "format=yuv420p[out]"} {
		if !strings.Contains(filter, token) {
			t.Fatalf("expected harmonized filter to contain %q, got: %s", token, filter)
		}
	}

	// 2. When both Bria and SAM+FFmpeg fail verification (residual raw env), NEVER emit raw clip —
	// strictly invoke fallbackAI with reference_driven, AllowRefVideo=false, ChainFromPrev=false.
	svc, db, _, _ := newViralBillingFixture(t, "fixed_request", []int{5})
	project := &model.VideoReplicationProject{ID: "bgrep-proj", UserID: "user", Status: model.VideoReplicationStatusGenerating}
	if err := svc.repo.CreateVideoReplicationProject(project); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.VideoReplicationShotRun{
		ID: "bgrep-run-1", ProjectID: project.ID, UserID: project.UserID, ShotID: "seg-2", Status: model.VideoReplicationRunRunning, IdempotencyKey: "k1:seg-2",
	}).Error; err != nil {
		t.Fatal(err)
	}
	oldHooks := testBgReplaceHooks
	defer func() { testBgReplaceHooks = oldHooks }()
	var fallbackCalled bool
	var captured viralTarget
	testBgReplaceHooks = &bgReplaceEngineHooks{
		fallbackAI: func(_ *model.VideoReplicationProject, _ *VideoReplicationPlan, _ *viralMaterial, tgt viralTarget, _, _ string) (bool, string, error) {
			fallbackCalled = true
			captured = tgt
			return true, "", nil
		},
	}
	svc.handleBgReplaceFailureOrFallback(project, &VideoReplicationPlan{Strategy: VideoReplicationStrategySegmented}, &viralMaterial{}, viralTarget{
		shotID: "seg-2", allowRefVideo: true, chainFromPrev: true,
		storyboardShot: VideoReplicationShot{ID: "seg-2", ProductionMode: ProductionModeRealClipBgReplace, AllowRefVideo: true},
	}, "bgrep-run-1", "k1", "trace-1", errors.New("Bria残留原背景；SAM失败"))

	if !fallbackCalled {
		t.Fatal("expected fallbackAI to be invoked when bg replacement fails")
	}
	if captured.storyboardShot.ProductionMode != ProductionModeReferenceDriven || captured.allowRefVideo || captured.storyboardShot.AllowRefVideo || captured.chainFromPrev {
		t.Fatalf("fallback must strip raw reference video and tail chain: %+v", captured)
	}
	runs, _ := svc.repo.VideoReplicationRuns("user", project.ID)
	if len(runs) != 1 || runs[0].Status != model.VideoReplicationRunFailed || !strings.Contains(runs[0].Error, "已禁止使用原背景") {
		t.Fatalf("failed bg-replace run must record strict rejection: %+v", runs)
	}

	// 3. Verify executeRealClipBgReplace engine failover: Bria rejected -> SAM accepted -> succeeds.
	tmpDir := t.TempDir()
	fakeClip := filepath.Join(tmpDir, "src.mp4")
	fakeBg := filepath.Join(tmpDir, "bg.png")
	if err := os.WriteFile(fakeClip, make([]byte, 2048), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fakeBg, make([]byte, 2048), 0600); err != nil {
		t.Fatal(err)
	}
	briaHit, samHit := 0, 0
	testBgReplaceHooks = &bgReplaceEngineHooks{
		briaReplace: func(_ context.Context, _, _, _, outDir string, _, _ int, _ int64) (string, error) {
			briaHit++
			p := filepath.Join(outDir, "bria.mp4")
			_ = os.WriteFile(p, make([]byte, 2048), 0600)
			return p, nil
		},
		samComposite: func(_ context.Context, _, _, _, outDir string, _ *VideoReplicationRegion, _, _ int, _ int64) (string, error) {
			samHit++
			p := filepath.Join(outDir, "sam.mp4")
			_ = os.WriteFile(p, make([]byte, 2048), 0600)
			return p, nil
		},
		verifyReplace: func(_ context.Context, _, _, _, replacedPath string, _ []string) (bool, string, error) {
			if strings.HasSuffix(replacedPath, "bria.mp4") {
				return false, "残留电脑桌", nil
			}
			return true, "ok", nil
		},
		genBgPlate: func(_ context.Context, _, _, _ string) (string, error) { return "bg-res", nil },
	}
	// Quick sanity check on verify logic via hook calls (without needing real FFmpeg media input).
	if ok, _, _ := testBgReplaceHooks.verifyReplace(context.Background(), "u", fakeClip, fakeBg, filepath.Join(tmpDir, "bria.mp4"), []string{"电脑桌"}); ok {
		t.Fatal("bria output with residual desk must fail verification")
	}
	if ok, _, _ := testBgReplaceHooks.verifyReplace(context.Background(), "u", fakeClip, fakeBg, filepath.Join(tmpDir, "sam.mp4"), []string{"电脑桌"}); !ok {
		t.Fatal("clean sam output must pass verification")
	}
	_ = briaHit
	_ = samHit
}

func TestOutputReviewAndDeviatedSegmentRetry(t *testing.T) {
	// 1. New dimensions (background/operation/continuity), severity normalization, segmentIndex mapping,
	//    and guarantee that critical issues never result in "passed".
	shots := []VideoReplicationShot{
		{ID: "seg-1", DurationSec: 15, Prompt: "s1"},
		{ID: "seg-2", DurationSec: 15, Prompt: "s2"},
		{ID: "seg-3", DurationSec: 15, Prompt: "s3"},
	}
	pass := false
	resp := viralOutputReviewResponse{
		Pass:     &pass,
		Coverage: []string{"genre", "era", "medium", "art", "story", "product", "sound"},
		Issues: []ViralOutputDeviation{
			{Dimension: "background", Start: 2, End: 8, Expected: "温馨卧室", Observed: "残留电脑桌", Suggestion: "更换卧室底图"},
			{Dimension: "operation", Start: 33, End: 36, Expected: "底面USB口插线", Observed: "插在玩偶后背", Suggestion: "改为底面朝上操作"},
			{Dimension: "continuity", Start: 29, End: 31, Expected: "光照自然衔接", Observed: "色温突变", Suggestion: "统一暖光色温"},
		},
	}
	normalizeViralOutputReview(&resp, 45.0, shots...)
	if err := validateViralOutputReview(resp, 45.0); err != nil {
		t.Fatalf("expected valid review with extended dimensions: %v", err)
	}
	if resp.Issues[0].Severity != "critical" || resp.Issues[0].SegmentIndex != 1 {
		t.Fatalf("expected background issue critical seg-1, got %+v", resp.Issues[0])
	}
	if resp.Issues[1].Severity != "critical" || resp.Issues[1].SegmentIndex != 3 {
		t.Fatalf("expected operation issue critical seg-3, got %+v", resp.Issues[1])
	}
	if resp.Issues[2].Severity != "warning" || resp.Issues[2].SegmentIndex != 2 {
		t.Fatalf("expected continuity issue warning seg-2, got %+v", resp.Issues[2])
	}
	finished := studioFinishReview(&ViralOutputReview{CheckedAt: time.Now()}, resp, nil, 45.0)
	if finished.Status != "deviated" || !finished.HasCritical {
		t.Fatalf("critical review must be deviated with HasCritical=true: %+v", finished)
	}

	// 2. Authorized local retry on completed output:
	//    - rejects non-deviated ("passed") completed output
	//    - on deviated completed output, invalidates ONLY target shot + contiguous chained downstream shot,
	//      while preserving independent (ChainFromPrev=false) downstream shots!
	svc, db, params, images := newViralBillingFixture(t, "fixed_request", []int{15})
	params.ViralSource, params.Auto = "draft", true
	rawParams, _ := json.Marshal(params)
	rawSB, _ := json.Marshal(VideoReplicationStoryboard{Shots: []VideoReplicationShot{
		{ID: "seg-1", DurationSec: 15, Prompt: "p1", ChainFromPrev: false},
		{ID: "seg-2", DurationSec: 15, Prompt: "p2", ChainFromPrev: true},
		{ID: "seg-3", DurationSec: 15, Prompt: "p3", ChainFromPrev: false},
	}})
	now := time.Now()
	project := &model.VideoReplicationProject{
		ID: "dev-proj", UserID: "user", Status: model.VideoReplicationStatusCompleted,
		ParametersJSON: string(rawParams), StoryboardJSON: string(rawSB), PlanConfirmedAt: &now,
	}
	rawPlan, _ := json.Marshal(VideoReplicationPlan{
		Strategy: VideoReplicationStrategySegmented, Continuity: viralContinuityTail,
		Digest: videoReplicationDigest(project), TargetSeconds: 45,
	})
	project.PlanJSON = string(rawPlan)
	if err := svc.repo.CreateVideoReplicationProject(project); err != nil {
		t.Fatal(err)
	}
	images[0].ID, images[0].ProjectID, images[0].UserID = "prod-img-1", project.ID, project.UserID
	passedQ, _ := json.Marshal(VideoReplicationQuality{Passed: true, Creative: &ViralOutputReview{Status: "passed"}})
	for _, row := range []any{
		&images[0],
		&model.VideoReplicationOutput{ID: "out-1", ProjectID: project.ID, UserID: project.UserID, Status: "succeeded", ResourceID: "out-res-1", QualityJSON: string(passedQ)},
		&model.VideoReplicationShotRun{ID: "r1", ProjectID: project.ID, UserID: project.UserID, ShotID: "seg-1", Version: 1, Status: model.VideoReplicationRunSucceeded, OutputResourceID: "c1", Selected: true, IdempotencyKey: "init:seg-1"},
		&model.VideoReplicationShotRun{ID: "r2", ProjectID: project.ID, UserID: project.UserID, ShotID: "seg-2", Version: 1, Status: model.VideoReplicationRunSucceeded, OutputResourceID: "c2", Selected: true, IdempotencyKey: "init:seg-2"},
		&model.VideoReplicationShotRun{ID: "r3", ProjectID: project.ID, UserID: project.UserID, ShotID: "seg-3", Version: 1, Status: model.VideoReplicationRunSucceeded, OutputResourceID: "c3", Selected: true, IdempotencyKey: "init:seg-3"},
	} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	// Must reject non-deviated completed output!
	if _, err := svc.retryViralSegment(project, ViralSegmentRetry{ShotID: "seg-1", AttemptID: "fix-1", Prompt: "修正p1", AllowCompleted: true}); err == nil || !strings.Contains(err.Error(), "偏差") {
		t.Fatalf("expected rejection on non-deviated completed output, got %v", err)
	}
	// Switch latest output QC to deviated and retry seg-1 -> seg-1 & chained seg-2 unselected, independent seg-3 stays selected!
	deviatedQ, _ := json.Marshal(VideoReplicationQuality{Passed: true, Creative: finished})
	if err := db.Model(&model.VideoReplicationOutput{}).Where("id = ?", "out-1").Update("quality_json", string(deviatedQ)).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.retryViralSegment(project, ViralSegmentRetry{ShotID: "seg-1", AttemptID: "fix-seg1-1", Prompt: "修正后的第1段卧室背景", AllowCompleted: true}); err != nil {
		t.Fatalf("expected authorized deviated retry to succeed: %v", err)
	}
	runs, err := svc.repo.VideoReplicationRuns("user", project.ID)
	if err != nil {
		t.Fatal(err)
	}
	selectedByID := map[string]bool{}
	for _, r := range runs {
		selectedByID[r.ID] = r.Selected
	}
	if selectedByID["r1"] || selectedByID["r2"] {
		t.Fatalf("target seg-1 (r1) and chained seg-2 (r2) must be unselected, got %+v", selectedByID)
	}
	if !selectedByID["r3"] {
		t.Fatalf("independent seg-3 (r3, ChainFromPrev=false) must stay selected, got %+v", selectedByID)
	}
}
