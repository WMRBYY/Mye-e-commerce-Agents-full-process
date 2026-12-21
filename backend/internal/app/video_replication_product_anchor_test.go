package app

import (
	"encoding/json"
	"strings"
	"testing"

	"yingce/backend/internal/model"
)

func TestVideoReplicationAnchorSizeForRatio(t *testing.T) {
	cases := []struct {
		ratio string
		want  string
	}{
		{"9:16", "1024x1824"},
		{"16:9", "1824x1024"},
		{"1:1", "1024x1024"},
		{"3:4", "1024x1360"},
		{"4:3", "1360x1024"},
		{"", ""},
		{"unknown", ""},
	}
	for _, tc := range cases {
		if got := videoReplicationAnchorSizeForRatio(tc.ratio); got != tc.want {
			t.Fatalf("videoReplicationAnchorSizeForRatio(%q) = %q, want %q", tc.ratio, got, tc.want)
		}
	}
	p := VideoReplicationParameters{
		Ratio: "9:16",
		KeyframeParameters: &VideoReplicationImageParams{
			Size:            "1024x1024",
			ImageResolution: "1k",
			Count:           4,
		},
	}
	got := videoReplicationAnchorParameters(p)
	if got["size"] != "1024x1824" || got["count"] != 1 || got["imageResolution"] != "1k" {
		t.Fatalf("unexpected anchor parameters: %+v", got)
	}
}

func TestVideoReplicationAnchorSourceFramePrefersFrontAndSkipsBackOnly(t *testing.T) {
	one, zero := 1, 0
	video := VideoReplicationVideoAnalysis{
		DurationMs: 14000,
		Shots: []VideoReplicationSourceShot{
			{Index: 0, StartMs: 0, EndMs: 6650, SourceView: "斜前", KeyframeResourceID: "frame-front"},
			{Index: 1, StartMs: 6650, EndMs: 14000, SourceView: "背面", KeyframeResourceID: "frame-back"},
		},
	}
	// Front cut + back cut -> selects front cut.
	analysisFrontBack := &VideoReplicationAnalysis{
		Videos: []VideoReplicationVideoAnalysis{video},
		Structure: &VideoReplicationStructure{
			Segments: []VideoReplicationStructureSegment{{
				Index: 1,
				Placements: []replicationPlacement{
					{Cut: 1, Target: VideoReplicationTypeProduct, State: "visible", Count: &one},
					{Cut: 2, Target: VideoReplicationTypeProduct, State: "visible", Count: &one},
				},
				Physical: []replicationPhysicalPlan{
					{Cut: 1, SourceView: "斜前", View: "斜前"},
					{Cut: 2, SourceView: "背面", View: "背面"},
				},
			}},
		},
	}
	shot := VideoReplicationShot{ID: "s1", SourceStartMs: 0, SourceEndMs: 14000}
	if id := videoReplicationAnchorSourceFrame(video, analysisFrontBack, 0, shot); id != "frame-front" {
		t.Fatalf("expected frame-front, got %q", id)
	}

	// Packaging surface cut 1 + visible front cut 2 -> selects cut 2.
	videoPkg := VideoReplicationVideoAnalysis{
		DurationMs: 10000,
		Shots: []VideoReplicationSourceShot{
			{Index: 0, StartMs: 0, EndMs: 4000, SourceView: "正面", KeyframeResourceID: "frame-box"},
			{Index: 1, StartMs: 4000, EndMs: 10000, SourceView: "斜前", KeyframeResourceID: "frame-product"},
		},
	}
	analysisPkg := &VideoReplicationAnalysis{
		Videos: []VideoReplicationVideoAnalysis{videoPkg},
		Structure: &VideoReplicationStructure{
			Segments: []VideoReplicationStructureSegment{{
				Index: 1,
				Placements: []replicationPlacement{
					{Cut: 1, Target: VideoReplicationTypeProduct, State: "surface", Count: &zero},
					{Cut: 2, Target: VideoReplicationTypeProduct, State: "visible", Count: &one},
				},
			}},
		},
	}
	if id := videoReplicationAnchorSourceFrame(videoPkg, analysisPkg, 0, VideoReplicationShot{ID: "s1", SourceStartMs: 0, SourceEndMs: 10000}); id != "frame-product" {
		t.Fatalf("expected frame-product skipping packaging surface cut, got %q", id)
	}

	// Back-only visible cut -> returns empty string (do not synthesize front anchor).
	videoBackOnly := VideoReplicationVideoAnalysis{
		DurationMs: 7000,
		Shots: []VideoReplicationSourceShot{
			{Index: 0, StartMs: 0, EndMs: 7000, SourceView: "背面", KeyframeResourceID: "frame-back-only"},
		},
	}
	analysisBackOnly := &VideoReplicationAnalysis{
		Videos: []VideoReplicationVideoAnalysis{videoBackOnly},
		Structure: &VideoReplicationStructure{
			Segments: []VideoReplicationStructureSegment{{
				Index: 1,
				Placements: []replicationPlacement{
					{Cut: 1, Target: VideoReplicationTypeProduct, State: "visible", Count: &one},
				},
				Physical: []replicationPhysicalPlan{
					{Cut: 1, SourceView: "背面", View: "背面"},
				},
			}},
		},
	}
	if id := videoReplicationAnchorSourceFrame(videoBackOnly, analysisBackOnly, 0, VideoReplicationShot{ID: "s1", SourceStartMs: 0, SourceEndMs: 7000}); id != "" {
		t.Fatalf("expected empty frame for back-only shot, got %q", id)
	}
}

func TestVideoReplicationWithProductAnchorAndLeadCommand(t *testing.T) {
	baseRefs := []map[string]string{
		{"assetId": "a1", "category": model.VideoReplicationAssetProductImage, "resourceId": "prod-1", "role": "reference"},
	}
	shot := VideoReplicationShot{ID: "s1", DurationSec: 14, ProductPresence: videoReplicationPresenceHero, AnchorResourceID: "anchor-1"}

	// Respect limit=1: never evict user product image.
	if same := videoReplicationWithProductAnchor(baseRefs, shot, 1); len(same) != 1 || same[0]["resourceId"] != "prod-1" {
		t.Fatalf("expected anchor skipped when at limit=1, got %+v", same)
	}

	refs := videoReplicationWithProductAnchor(baseRefs, shot, 9)
	if len(refs) != 2 || refs[1]["category"] != videoReplicationAnchorCategory || refs[1]["resourceId"] != "anchor-1" {
		t.Fatalf("expected anchor appended as @图片2, got %+v", refs)
	}
	// Duplicate call must be idempotent.
	refsAgain := videoReplicationWithProductAnchor(refs, shot, 9)
	if len(refsAgain) != 2 {
		t.Fatalf("expected idempotent anchor append, got %+v", refsAgain)
	}

	assets := []model.VideoReplicationAsset{
		{ID: "a1", Category: model.VideoReplicationAssetProductImage, ResourceID: "prod-1", IsPrimary: true},
	}
	if err := videoReplicationValidateReferences(VideoReplicationTypeProduct, assets, refs); err != nil {
		t.Fatalf("videoReplicationValidateReferences rejected product_anchor: %v", err)
	}

	params := VideoReplicationParameters{Auto: true, ReplaceMode: "product", ProductName: "新品玩具"}
	board := VideoReplicationStoryboard{
		SourceLook: "瘦长旧款",
		NewSubject: "圆胖新款",
		Shots:      []VideoReplicationShot{shot},
	}
	lead := videoReplicationEditLeadCommand(VideoReplicationTypeProduct, params, shot, board, refs)
	if !strings.HasPrefix(lead, "编辑视频：") {
		t.Fatalf("missing edit prefix: %s", lead)
	}
	lines := strings.Split(lead, "\n")
	if len(lines) < 3 || !strings.HasPrefix(lines[1], "整件替换锁：") || !strings.HasPrefix(lines[2], "首帧定妆锚点：@图片2") {
		t.Fatalf("unexpected lead line ordering:\n%s", lead)
	}
	for _, want := range []string{"静态外观、完整体型比例", "严禁沿用旧物骨架做局部贴皮", "100% 逐帧严格跟随 @视频1"} {
		if !strings.Contains(lines[2], want) {
			t.Fatalf("anchor directive missing %q: %s", want, lines[2])
		}
	}
	if !strings.Contains(lines[1], "@视频1 动作权威") || !strings.Contains(lines[1], "无条件服从 @视频1") {
		t.Fatalf("whole product lock missing @视频1 motion supremacy: %s", lines[1])
	}
}

func TestVideoReplicationInlineMaxFPS(t *testing.T) {
	cases := []struct {
		ms    int64
		count int
		want  float64
	}{
		{14000, 1, 2.5},
		{30000, 1, 2.5},
		{45000, 1, 1.5},
		{60000, 1, 1.5},
		{90000, 1, 1.0},
		{14000, 2, 1.0},
	}
	for _, tc := range cases {
		if got := videoReplicationInlineMaxFPS(tc.ms, tc.count); got != tc.want {
			t.Fatalf("videoReplicationInlineMaxFPS(%d, %d) = %v, want %v", tc.ms, tc.count, got, tc.want)
		}
	}
}

func TestVideoReplicationImageAdmissionUsesEcommerceVideoFeature(t *testing.T) {
	f := newVideoReplicationCostFixture(t)
	if err := f.db.AutoMigrate(&model.VideoReplicationProject{}); err != nil {
		t.Fatal(err)
	}
	// Disable standalone image workbench while keeping ecommerce video enabled.
	avail := defaultFeatureAvailability()
	avail.ImageWorkbenchEnabled = false
	avail.EcommerceVideoEnabled = true
	raw, err := json.Marshal(avail)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.repo.SaveSystemSetting(&model.SystemSetting{Key: featureAvailabilitySettingKey, ValueJSON: string(raw)}); err != nil {
		t.Fatal(err)
	}
	project := &model.VideoReplicationProject{
		ID:        "vr-owned-1",
		UserID:    "owner",
		VideoType: VideoReplicationTypeProduct,
		Status:    model.VideoReplicationStatusAnalyzed,
	}
	if err := f.db.Create(project).Error; err != nil {
		t.Fatal(err)
	}
	// 1. Standalone canvas_image without videoReplicationProjectId must stay blocked.
	if err := f.svc.requireTaskGenerationFeatures("owner", "", "canvas_image", "", WorkbenchKindImage, map[string]any{"metadata": map[string]any{}}, false); err == nil || !strings.Contains(err.Error(), "生图暂未开放") {
		t.Fatalf("expected standalone canvas_image rejected with 生图暂未开放, got %v", err)
	}
	// 2. Owned VideoReplicationProject passes under FeatureEcommerceVideo.
	if err := f.svc.requireTaskGenerationFeatures("owner", "", "canvas_image", "", WorkbenchKindImage, map[string]any{"metadata": map[string]any{"videoReplicationProjectId": "vr-owned-1"}}, false); err != nil {
		t.Fatalf("expected owned video replication image task allowed, got %v", err)
	}
	// 3. Foreign or missing project must be rejected.
	if err := f.svc.requireTaskGenerationFeatures("other", "", "canvas_image", "", WorkbenchKindImage, map[string]any{"metadata": map[string]any{"videoReplicationProjectId": "vr-owned-1"}}, false); err == nil || !strings.Contains(err.Error(), "视频复刻项目不存在") {
		t.Fatalf("expected foreign project rejected, got %v", err)
	}
}

func TestVideoReplicationAnchorAutoPipelineNonBlocking(t *testing.T) {
	f := newVideoReplicationCostFixture(t)
	if err := f.db.AutoMigrate(&model.VideoReplicationProject{}); err != nil {
		t.Fatal(err)
	}
	project := &model.VideoReplicationProject{
		ID:        "proj-anchor-skip",
		UserID:    "owner",
		VideoType: VideoReplicationTypeProduct,
		Status:    model.VideoReplicationStatusAnalyzed,
		Paused:    false,
	}
	if err := f.db.Create(project).Error; err != nil {
		t.Fatal(err)
	}
	// Empty KeyframeModel must fail-open immediately without pausing the project.
	f.svc.prepareVideoReplicationProductAnchors("owner", project.ID, VideoReplicationParameters{
		Auto:          true,
		ReplaceMode:   "product",
		ReferenceMode: "reference",
		MaxReferenceVideos: 1,
	})
	after, err := f.svc.repo.VideoReplicationProject("owner", project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.Paused || after.PauseReason != "" || after.Status != model.VideoReplicationStatusAnalyzed {
		t.Fatalf("expected non-blocking no-op, got status=%s paused=%v reason=%q", after.Status, after.Paused, after.PauseReason)
	}
}

func TestVideoReplicationPlacementAndFunctionAntiBleedRules(t *testing.T) {
	placeReq := replicationPlacementRequest(VideoReplicationTypeProduct)
	for _, want := range []string{"隐约透出/露出正面或内侧花纹", "旧轮廓、旧比例及旧色块特征"} {
		if !strings.Contains(placeReq, want) {
			t.Fatalf("replicationPlacementRequest missing %q: %s", want, placeReq)
		}
	}
	for _, want := range []string{"严禁写“露出正面或内侧花纹/内衬”", "严禁脑补原片未出现的挥臂、摇头、移位"} {
		if !strings.Contains(replicationFunctionRequest, want) {
			t.Fatalf("replicationFunctionRequest missing %q: %s", want, replicationFunctionRequest)
		}
	}
}

func TestVideoReplicationHoistSkillLeadKeepsUserBriefBeforeClipping(t *testing.T) {
	refs := []map[string]string{
		{"assetId": "a1", "category": model.VideoReplicationAssetProductImage, "resourceId": "prod-1", "role": "reference"},
		{"category": videoReplicationAnchorCategory, "resourceId": "anchor-1", "role": "reference"},
	}
	shot := VideoReplicationShot{ID: "s1", DurationSec: 14, ProductPresence: videoReplicationPresenceHero, AnchorResourceID: "anchor-1"}
	params := VideoReplicationParameters{Auto: true, ReplaceMode: "product", ProductName: "新品商品"}
	board := VideoReplicationStoryboard{
		SourceLook: "旧款外观",
		NewSubject: "新款外观",
		Changes:    "桌面背景换成浅木纹",
		Shots:      []VideoReplicationShot{shot},
	}
	prompt := replicationSkillEdit(VideoReplicationTypeProduct, params, shot, board, "去掉吊牌\n保留蓝色蝴蝶结", refs)
	lead, rest := videoReplicationHoistSkillLead(prompt)
	if lead == "" {
		t.Fatalf("expected hoisted lead from skill edit prompt:\n%s", prompt)
	}
	hugeRequired := strings.Repeat("逐镜合同说明与长文本占位内容。", 180)
	combined := lead + "\n" + hugeRequired
	if rest != "" {
		combined += "\n" + rest
	}
	clipped := (videoReplicationPromptBudget{limit: 1200, runes: true}).clip(combined)
	for _, want := range []string{"编辑视频：", "首帧定妆锚点：@图片2", "用户补充要求（最高优先级", "去掉吊牌；保留蓝色蝴蝶结", "画面改动清单（必须执行）"} {
		if !strings.Contains(clipped, want) {
			t.Fatalf("clipped prompt missing %q:\n%s", want, clipped)
		}
	}
}

func TestVideoReplicationProductAnchorPromptIncludesUserBrief(t *testing.T) {
	longDesc := strings.Repeat("细密织物纹理与哑光金属配件细节描述，", 120)
	board := VideoReplicationStoryboard{
		SourceLook: "旧款",
		NewSubject: "新款",
		Changes:    "右侧摆件换成绿色盆栽",
	}
	analysis := &VideoReplicationAnalysis{
		Product: map[string]any{
			"appearance": longDesc,
		},
	}
	got := videoReplicationProductAnchorPrompt(board, analysis, VideoReplicationShot{}, 1, "去掉吊牌\n保留蓝色蝴蝶结")
	idxBrief := strings.Index(got, "用户补充要求（最高优先级")
	idxChanges := strings.Index(got, "画面改动清单")
	idxFeature := strings.Index(got, "新商品本体特征")
	if idxBrief < 0 || !strings.Contains(got, "去掉吊牌；保留蓝色蝴蝶结") {
		t.Fatalf("anchor prompt missing flattened user brief:\n%s", got)
	}
	if !strings.Contains(got, "忽略纯动态、口播或配乐类要求") {
		t.Fatalf("anchor prompt missing static-frame scoping rule:\n%s", got)
	}
	if idxChanges < 0 || !strings.Contains(got, "右侧摆件换成绿色盆栽") {
		t.Fatalf("anchor prompt missing changes:\n%s", got)
	}
	if idxFeature >= 0 && (idxBrief > idxFeature || idxChanges > idxFeature) {
		t.Fatalf("user brief and changes must precede product features:\n%s", got)
	}
}
