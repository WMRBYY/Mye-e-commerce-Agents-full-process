package app

import (
	"testing"

	"strings"
	"yingce/backend/internal/model"
)

func TestVideoReplicationEditClipFPSNormalizesHighFPS(t *testing.T) {
	cases := []struct {
		src  float64
		want int
	}{
		{60, 24},
		{59.94, 24},
		{30, 24},
		{29.97, 24},
		{15, 24},
		{0, 24},
		{24, 0},
		{23.98, 0},
		{25, 0},
	}
	for _, tc := range cases {
		if got := videoReplicationEditClipFPS(tc.src); got != tc.want {
			t.Fatalf("videoReplicationEditClipFPS(%v) = %d, want %d", tc.src, got, tc.want)
		}
	}
	if videoReplicationEditClipVersion < 5 {
		t.Fatalf("expected videoReplicationEditClipVersion >= 5, got %d", videoReplicationEditClipVersion)
	}
}

func TestWholeReplicationSingleSegmentWithinModelMax(t *testing.T) {
	base := VideoReplicationParameters{
		Auto:                     true,
		ReplaceMode:              "product",
		ReferenceMode:            "reference",
		MaxReferenceVideos:       3,
		MaxReferenceVideoSeconds: 15,
		MaxVideoTasks:            1,
		SegmentSeconds:           15,
		ShotSeconds:              []int{4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15},
		GenerateAudio:            true,
		AudioMode:                "keep",
	}

	// 14.817s with a hard cut at 6.65s must stay a single 14s segment.
	p14 := base
	p14.TargetSeconds = replicationSourceSeconds(p14, []model.VideoReplicationAsset{
		{Category: model.VideoReplicationAssetReferenceVideo, IsPrimary: true, DurationMs: 14817, FPS: 60},
	})
	if p14.TargetSeconds != 14 {
		t.Fatalf("expected 14817ms to floor to 14s, got %d", p14.TargetSeconds)
	}
	v14 := VideoReplicationVideoAnalysis{
		DurationMs: 14000,
		FPS:        60,
		Shots: []VideoReplicationSourceShot{
			{Index: 0, StartMs: 0, EndMs: 6650},
			{Index: 1, StartMs: 6650, EndMs: 14000},
		},
	}
	segs14 := wholeReplicationSegments(v14, p14)
	if len(segs14) != 1 || segs14[0].Seconds != 14 || segs14[0].StartMs != 0 || segs14[0].EndMs != 14000 {
		t.Fatalf("expected single 14s segment for 14.817s source with cut, got %+v", segs14)
	}
	splitBoard14 := &VideoReplicationStoryboard{
		Shots: []VideoReplicationShot{
			{ID: "s1", DurationSec: 7, SourceStartMs: 0, SourceEndMs: 6650},
			{ID: "s2", DurationSec: 7, SourceStartMs: 6650, SourceEndMs: 14000},
		},
	}
	if isValidCutAlignedWholeBoard(p14, 14, 0, splitBoard14) {
		t.Fatal("expected 2-shot [7,7] board to be rejected when total 14 <= longest 15")
	}

	// 15.99s floors to 15s and must also stay a single 15s segment even with a hard cut.
	p15 := base
	p15.TargetSeconds = replicationSourceSeconds(p15, []model.VideoReplicationAsset{
		{Category: model.VideoReplicationAssetReferenceVideo, IsPrimary: true, DurationMs: 15990, FPS: 60},
	})
	if p15.TargetSeconds != 15 {
		t.Fatalf("expected 15990ms to floor to 15s, got %d", p15.TargetSeconds)
	}
	v15 := VideoReplicationVideoAnalysis{
		DurationMs: 15000,
		FPS:        60,
		Shots: []VideoReplicationSourceShot{
			{Index: 0, StartMs: 0, EndMs: 7200},
			{Index: 1, StartMs: 7200, EndMs: 15000},
		},
	}
	segs15 := wholeReplicationSegments(v15, p15)
	if len(segs15) != 1 || segs15[0].Seconds != 15 || segs15[0].StartMs != 0 || segs15[0].EndMs != 15000 {
		t.Fatalf("expected single 15s segment for 15.99s source with cut, got %+v", segs15)
	}
}

func TestWholeReplicationSplitsAtHardCutsWithinExactBudget(t *testing.T) {
	p := VideoReplicationParameters{
		Auto:                     true,
		ReplaceMode:              "product",
		ReferenceMode:            "reference",
		MaxReferenceVideos:       3,
		MaxReferenceVideoSeconds: 15,
		MaxVideoTasks:            2,
		TargetSeconds:            20,
		SegmentSeconds:           15,
		ShotSeconds:              []int{4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15},
		GenerateAudio:            true,
		AudioMode:                "keep",
	}
	video := VideoReplicationVideoAnalysis{
		DurationMs: 20000,
		FPS:        60,
		Shots: []VideoReplicationSourceShot{
			{Index: 0, StartMs: 0, EndMs: 9800},
			{Index: 1, StartMs: 9800, EndMs: 20000},
		},
	}
	segs := wholeReplicationSegments(video, p)
	if len(segs) != 2 {
		t.Fatalf("expected 2 cut-aligned segments for 20s source, got %d: %+v", len(segs), segs)
	}
	if segs[0].StartMs != 0 || segs[0].EndMs != 9800 || segs[0].Seconds != 10 {
		t.Fatalf("unexpected seg 0: %+v", segs[0])
	}
	if segs[1].StartMs != 9800 || segs[1].EndMs != 20000 || segs[1].Seconds != 10 {
		t.Fatalf("unexpected seg 1: %+v", segs[1])
	}
	if segs[0].Seconds+segs[1].Seconds != p.TargetSeconds {
		t.Fatalf("total seconds changed: %d + %d != %d", segs[0].Seconds, segs[1].Seconds, p.TargetSeconds)
	}

	assets := []model.VideoReplicationAsset{
		{Category: model.VideoReplicationAssetReferenceVideo, IsPrimary: true, DurationMs: 20400, FPS: 60},
	}
	board := &VideoReplicationStoryboard{
		Shots: []VideoReplicationShot{
			{ID: "s1", DurationSec: 10, SourceStartMs: 0, SourceEndMs: 9800},
			{ID: "s2", DurationSec: 10, SourceStartMs: 9800, SourceEndMs: 20000},
		},
	}
	if err := checkWholeReplication(p, assets, board); err != nil {
		t.Fatalf("checkWholeReplication rejected valid cut-aligned 20s board: %v", err)
	}
	review := &VideoReplicationExecution{
		matchesSubmission:      true,
		cutAlignedWithinBudget: true,
		VideoTasks:             2,
		VideoCredits:           8,
	}
	p.AutoScope = "scope"
	p.AutoEstimate = 8
	if !review.canStart(p) {
		t.Fatal("cut-aligned auto execution within exact budget should be allowed to start")
	}

	// 20s source with 2 hard cuts (3 spans > minTasks=2) must NOT inflate task count;
	// it must fall back to wholeReplicationPlan ([15, 5]).
	videoThreeSpans := VideoReplicationVideoAnalysis{
		DurationMs: 20000,
		FPS:        60,
		Shots: []VideoReplicationSourceShot{
			{Index: 0, StartMs: 0, EndMs: 6000},
			{Index: 1, StartMs: 6000, EndMs: 13000},
			{Index: 2, StartMs: 13000, EndMs: 20000},
		},
	}
	segsFallback := wholeReplicationSegments(videoThreeSpans, p)
	if len(segsFallback) != 2 || segsFallback[0].Seconds != 15 || segsFallback[1].Seconds != 5 {
		t.Fatalf("expected fallback to [15, 5] without inflating tasks, got %+v", segsFallback)
	}

	// Verify discrete incompatible shot options still fall back to wholeReplicationPlan safely.
	pDisc := p
	pDisc.ShotSeconds = []int{5, 10, 15}
	pDisc.TargetSeconds = 15
	segsDisc := wholeReplicationSegments(VideoReplicationVideoAnalysis{
		DurationMs: 15000,
		Shots:      []VideoReplicationSourceShot{{StartMs: 0, EndMs: 6650}, {StartMs: 6650, EndMs: 15000}},
	}, pDisc)
	if len(segsDisc) != 1 || segsDisc[0].Seconds != 15 {
		t.Fatalf("expected fallback to [15] for incompatible discrete options, got %+v", segsDisc)
	}
}

func TestVideoReplicationPromptSurfaceAndMotionFidelity(t *testing.T) {
	params := VideoReplicationParameters{Auto: true, ReplaceMode: "product", ProductName: "新品玩具"}
	board := VideoReplicationStoryboard{
		SourceLook: "旧商品外观",
		NewSubject: "新品外观",
		Shots:      []VideoReplicationShot{{ID: "s1", DurationSec: 14, ProductPresence: videoReplicationPresenceHero}},
	}
	refs := []map[string]string{{"assetId": "a1", "category": model.VideoReplicationAssetProductImage, "resourceId": "r1"}}
	lead := videoReplicationEditLeadCommand(VideoReplicationTypeProduct, params, board.Shots[0], board, refs)
	if !strings.HasPrefix(lead, "编辑视频：") || !strings.Contains(lead, "\n整件替换锁：") {
		t.Fatalf("lead command prefix broken: %s", lead)
	}
	for _, want := range []string{"可动部件满幅度还原", "@视频1 动作权威", "运动方向、轨迹、幅度、速度", "正反与内外表面隔离", "严禁把仅属于正面或内侧的花纹"} {
		if !strings.Contains(lead, want) {
			t.Fatalf("lead command missing %q: %s", want, lead)
		}
	}
	for _, stage := range []string{"inspect", "plan", "generate", "review"} {
		txt := replicationSkillText(VideoReplicationTypeProduct, params, stage)
		if !strings.Contains(txt, "正面") || !strings.Contains(txt, "背面") || !strings.Contains(txt, "幅度") {
			t.Fatalf("product skill stage %q missing surface/motion fidelity rules: %s", stage, txt)
		}
	}
	apparelGen := replicationSkillText(VideoReplicationTypeApparel, VideoReplicationParameters{ReplaceMode: "clothing"}, "generate")
	if !strings.Contains(apparelGen, "严禁将正面印花、图案或标志错误贴到背面") {
		t.Fatalf("apparel skill generate missing anti front-to-back bleed rule: %s", apparelGen)
	}
}

func TestRenderPlanUsesSmoothFramerateWhenTargetFPSHigherThanSource(t *testing.T) {
	seg := renderSegment{
		Kind:       "video",
		DurationMs: 7350,
		Clip:       renderClip{ID: "c1", Kind: "video", DurationMs: 7350, Volume: 1},
		Source:     &renderSource{Path: "seg.mp4", Width: 720, Height: 1280, DurationMs: 7000, FrameRate: "24/1", HasAudio: true},
	}
	plan60 := renderPlan{Width: 720, Height: 1280, Fit: renderFitPad, TargetFPS: 60, Segments: []renderSegment{seg}}
	if got := plan60.frameRate(); got != "60" {
		t.Fatalf("expected frameRate=60, got %s", got)
	}
	args60 := strings.Join(buildRenderFFmpegArgs(plan60, "out.mp4"), " ")
	for _, want := range []string{"setpts=(PTS-STARTPTS)*7350/7000,", "framerate=fps=60:interp_start=0:interp_end=255:scene=8.2", "-r 60"} {
		if !strings.Contains(args60, want) {
			t.Fatalf("missing %q in ffmpeg args: %s", want, args60)
		}
	}

	planKeep := renderPlan{Width: 720, Height: 1280, Fit: renderFitPad, TargetFPS: 0, Segments: []renderSegment{seg}}
	if got := planKeep.frameRate(); got != "24" {
		t.Fatalf("expected frameRate=24 when TargetFPS=0, got %s", got)
	}
	argsKeep := strings.Join(buildRenderFFmpegArgs(planKeep, "out.mp4"), " ")
	if !strings.Contains(argsKeep, "fps=24,") || strings.Contains(argsKeep, "framerate=fps=") || strings.Contains(argsKeep, "setpts=(PTS-STARTPTS)*7350/7000") {
		t.Fatalf("default TargetFPS=0 path unexpectedly changed: %s", argsKeep)
	}
}
