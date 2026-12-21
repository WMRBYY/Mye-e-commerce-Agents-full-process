package app

import (
	"strings"
	"testing"

	"yingce/backend/internal/model"
	"yingce/backend/internal/viraldirector"
)

func TestAlienScienceCommerceCatalogAndLockedBlueprint(t *testing.T) {
	svc := &Service{}
	cat, err := svc.StudioCatalog()
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, e := range cat.Creatives {
		if e.ID == alienScienceCreativeID {
			found = true
			if e.Label != "外星人科普带货" {
				t.Fatalf("unexpected label: %q", e.Label)
			}
			break
		}
	}
	if !found {
		t.Fatalf("missing %s in StudioCatalog().Creatives", alienScienceCreativeID)
	}
	for _, c := range []viralStudioChoices{
		{Template: alienScienceCreativeID},
		{Creative: alienScienceCreativeID},
		{Style: scienceCommerceID},
		{Skill: scienceCommerceID},
	} {
		if !isScienceCommerceChoice(c) {
			t.Fatalf("isScienceCommerceChoice false for %+v", c)
		}
	}
	ctxText, err := cat.analysisContext(viralStudioChoices{Template: alienScienceCreativeID})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"科普带货导演 V3.0", "缩微微观实景探险", "巨型比例具象化道具", "青色全息 HUD"} {
		if !strings.Contains(ctxText, want) {
			t.Fatalf("analysisContext missing %q", want)
		}
	}
	params := VideoReplicationParameters{
		Workspace: "script",
		Viral: &ViralPlanOptions{
			Mode:          "studio",
			StudioFlow:    true,
			StudioChoices: viralStudioChoices{Template: alienScienceCreativeID},
			Insight:       &ViralInsight{Name: "双饮保温杯", Category: "家居日用"},
		},
	}
	bp := svc.buildStudioLockedBlueprint(params)
	if !bp.HasLocks || !strings.Contains(bp.Summary, "科普带货导演 V3.0") || !strings.Contains(bp.Summary, "缩微微观实景探险") {
		t.Fatalf("blueprint truncated or missing full science-commerce V3.0 guidance: %s", bp.Summary)
	}
	if !strings.Contains(bp.Summary, "家居") {
		t.Fatalf("blueprint missing category scienceCommerceFocus: %s", bp.Summary)
	}

	dramaParams := VideoReplicationParameters{
		Workspace: "script",
		Viral: &ViralPlanOptions{
			Mode:       "studio",
			Format:     viraldirector.DramaCommerceFormat,
			DramaStyle: "ancient-absurd-commerce",
			StudioFlow: true,
		},
	}
	dramaBP := svc.buildStudioLockedBlueprint(dramaParams)
	if !dramaBP.HasLocks || len([]rune(dramaBP.Summary)) <= 220 {
		t.Fatalf("expected full DramaStyleKnowledge without 220-rune truncation, got len=%d", len([]rune(dramaBP.Summary)))
	}
}

func TestAlienScienceStyleBindingAndAttractionDirection(t *testing.T) {
	cat, err := (&Service{}).StudioCatalog()
	if err != nil {
		t.Fatal(err)
	}
	b := cat.binding(VideoReplicationParameters{
		Workspace:     "script",
		GenerateAudio: true,
		Viral: &ViralPlanOptions{
			Mode:          "studio",
			StudioFlow:    true,
			StudioChoices: viralStudioChoices{Template: alienScienceCreativeID},
		},
	})
	if !strings.Contains(b.Visual, "【外星科普实物绝对隔离锁】") || !strings.Contains(b.Character, "外星研究员") {
		t.Fatalf("unexpected alien-science binding: %+v", b)
	}
	if validAttractionDirections["science_wonder"] != "外星奇观科普" {
		t.Fatalf("missing science_wonder attraction direction")
	}
	guide := studioAttractionCreativeGuide(ViralStoryCreativeSettings{AttractionDirection: "science_wonder"}, ViralInsight{Name: "牙膏"}, false, true)
	if !strings.Contains(guide, "外星奇观科普") {
		t.Fatalf("attraction guide missing science_wonder: %s", guide)
	}
}

func TestViralSegmentIdentityBindingsPerSegmentAndStudioTemplates(t *testing.T) {
	inputs := &ViralScriptInputs{
		StudioStoryID:       "story-1",
		studioChoicesPrompt: "模板：外星人科普带货",
	}
	materials := []ViralMaterialAnalysis{
		{ResourceID: "prod-1", Description: "【商品】奶油白保温杯"},
		{ResourceID: "alien-1", Description: "【人物】冷面外星研究员，银蓝肤质与极简冷调长袍"},
		{ResourceID: "human-1", Description: "【人物】职场女生，齐肩黑发米白针织衫"},
	}
	images := []model.VideoReplicationAsset{
		{ResourceID: "prod-1"},
		{ResourceID: "alien-1"},
		{ResourceID: "human-1"},
	}
	segOnlyAlien := viralSegmentIdentityBindings(inputs, materials, images, "0-5秒 @图片2 拿出全息面板扫描 @图片1 保温杯")
	if !strings.Contains(segOnlyAlien, "@图片2") || !strings.Contains(segOnlyAlien, "外星/科幻角色") {
		t.Fatalf("expected alien character lock for @图片2, got: %s", segOnlyAlien)
	}
	if strings.Contains(segOnlyAlien, "@图片3") {
		t.Fatalf("off-screen character @图片3 leaked into segment: %s", segOnlyAlien)
	}
	segProductOnly := viralSegmentIdentityBindings(inputs, materials, images, "10-15秒 特写 @图片1 静置桌面")
	if segProductOnly != "" {
		t.Fatalf("expected empty character lock when no character @图片N cited, got: %s", segProductOnly)
	}
}

func TestSoftenViralPromptForModerationPreservesDialogueAndRefs(t *testing.T) {
	raw := "第1镜 @图片2 甩巴掌冲突后激光穿透人体展示原理，台词：“甩巴掌我也认了！”"
	got := softenViralPromptForModeration(raw)
	if !strings.Contains(got, "@图片2") {
		t.Fatalf("lost @图片2 ref: %s", got)
	}
	if !strings.Contains(got, "“甩巴掌我也认了！”") {
		t.Fatalf("dialogue quote was mutated: %s", got)
	}
	if strings.Contains(got, "@图片2 甩巴掌") || strings.Contains(got, "激光穿透人体") {
		t.Fatalf("visual triggers were not softened: %s", got)
	}
	if !strings.Contains(got, "【影视合规安全镜头】") {
		t.Fatalf("missing safety framing note: %s", got)
	}
	if again := softenViralPromptForModeration(got); strings.Count(again, "【影视合规安全镜头】") != 1 {
		t.Fatalf("safety framing note duplicated: %s", again)
	}
}

func TestStudioFlowAllowsSubtitlesWhenEnabled(t *testing.T) {
	p := VideoReplicationParameters{
		Workspace: "script",
		Viral:     &ViralPlanOptions{Stage: "script", Mode: "studio", StudioFlow: true, Subtitles: true, TextOverlays: true},
	}
	if err := validateViralPlanOptions(&p); err != nil {
		t.Fatal(err)
	}
	if !p.Viral.Subtitles || !p.Viral.TextOverlays {
		t.Fatalf("expected studioFlow to preserve Subtitles=true and TextOverlays=true, got %+v", p.Viral)
	}
	ass, err := viralCaptionASS(&ViralCaptionPlan{
		Style: "bold",
		Cues:  []ViralCaptionCue{{StartMs: 0, EndMs: 2000, Text: "外星研究员喊停"}},
	}, 1080, 1920)
	if err != nil {
		t.Fatal(err)
	}
	// MarginV should be >= 1920/5 = 384 on 9:16 vertical Douyin safe zone; bold horizontal margin stays 128 (>= 1080/11 = 98).
	if !strings.Contains(ass, ",128,128,384,1") {
		t.Fatalf("expected Douyin 9:16 safe-zone margins (128,128,384), got:\n%s", ass)
	}
}
