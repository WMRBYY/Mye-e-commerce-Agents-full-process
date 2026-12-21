package app

import (
	"strings"
	"testing"
)

func TestViralStudioFlowSupportsAllScriptFormatsAndKeepsLegacyOff(t *testing.T) {
	for _, format := range []string{"", "scene-seed", "drama-commerce", "talking-sell", "pain-solve"} {
		p := VideoReplicationParameters{
			Workspace: "script",
			Viral:     &ViralPlanOptions{Mode: "studio", Format: format, StudioFlow: true},
		}
		if !viralStudioFlow(p) {
			t.Fatalf("expected viralStudioFlow=true for format=%q with StudioFlow=true", format)
		}
	}
	legacy := VideoReplicationParameters{
		Workspace: "script",
		Viral:     &ViralPlanOptions{Mode: "studio", Format: "scene-seed", StudioFlow: false},
	}
	if viralStudioFlow(legacy) {
		t.Fatal("expected legacy StudioFlow=false project to stay off viralStudioFlow")
	}
}

func TestBuildStudioLockedBlueprintCapturesTemplateStyleHookCreativeAndFormat(t *testing.T) {
	svc := &Service{}
	free := VideoReplicationParameters{
		Workspace: "script",
		Viral:     &ViralPlanOptions{Mode: "studio", Format: "", StudioFlow: true},
	}
	if bp := svc.buildStudioLockedBlueprint(free); bp.HasLocks {
		t.Fatalf("expected HasLocks=false when nothing selected, got: %+v", bp)
	}

	lockedParams := VideoReplicationParameters{
		Workspace: "script",
		Viral: &ViralPlanOptions{
			Mode:       "studio",
			Format:     "scene-seed",
			StudioFlow: true,
			VideoStyle: "复古武侠反差",
		},
	}
	bp := svc.buildStudioLockedBlueprint(lockedParams)
	if !bp.HasLocks {
		t.Fatal("expected HasLocks=true when scene format and video style are set")
	}
	if !strings.Contains(strings.Join(bp.Labels, " "), "全场景种草") || !strings.Contains(strings.Join(bp.Labels, " "), "复古武侠反差") {
		t.Fatalf("missing expected locked labels: %+v", bp.Labels)
	}
	if !strings.Contains(bp.SystemRule, "严禁风格/题材跑偏") || !strings.Contains(bp.ReviewRule, "story_completeness") {
		t.Fatalf("missing zero-drift system/review rules:\nSystem:\n%s\nReview:\n%s", bp.SystemRule, bp.ReviewRule)
	}

	dramaParams := VideoReplicationParameters{
		Workspace: "script",
		Viral: &ViralPlanOptions{
			Mode:       "studio",
			Format:     "drama-commerce",
			DramaStyle: "ancient",
			StudioFlow: true,
		},
	}
	dramaBP := svc.buildStudioLockedBlueprint(dramaParams)
	if !dramaBP.HasLocks || !strings.Contains(strings.Join(dramaBP.Labels, " "), "短剧带货") || !strings.Contains(strings.Join(dramaBP.Labels, " "), "短剧风格") {
		t.Fatalf("expected drama-commerce format + drama style lock, got: %+v", dramaBP)
	}
}

func TestStudioAttractionGuideRespectsLockedBlueprint(t *testing.T) {
	insight := ViralInsight{Name: "电动三轮车", Category: "电动三轮车"}
	autoSettings := ViralStoryCreativeSettings{AttractionDirection: "auto"}
	lockedGuide := studioAttractionCreativeGuide(autoSettings, insight, false, true)
	if !strings.Contains(lockedGuide, "严禁为了追求方向差异而跳出用户已选定的时代、题材或风格") {
		t.Fatalf("locked auto guide missing zero-drift instruction:\n%s", lockedGuide)
	}
	freeGuide := studioAttractionCreativeGuide(autoSettings, insight, false, false)
	if !strings.Contains(freeGuide, "3 种明显不同的吸引力类型") {
		t.Fatalf("free auto guide lost 3-track discovery instruction:\n%s", freeGuide)
	}
	explicitSettings := ViralStoryCreativeSettings{AttractionDirection: "comedy_contrast"}
	lockedExplicit := studioAttractionCreativeGuide(explicitSettings, insight, false, true)
	if !strings.Contains(lockedExplicit, "叠加在已锁定风格内部") {
		t.Fatalf("locked explicit attraction guide missing style lock constraint:\n%s", lockedExplicit)
	}
}

func TestViralStudioStoryMatchesChecksFormatAndDramaStyle(t *testing.T) {
	p := VideoReplicationParameters{
		Workspace:     "script",
		TargetSeconds: 30,
		GenerateAudio: true,
		Viral: &ViralPlanOptions{
			Mode:          "studio",
			Format:        "scene-seed",
			StudioFlow:    true,
			StudioStoryID: "st-1",
		},
	}
	story := &viralStudioStory{
		ID:            "st-1",
		Seconds:       30,
		GenerateAudio: true,
		Format:        "scene-seed",
	}
	if !viralStudioStoryMatches(story, p) {
		t.Fatal("expected matching format story to pass")
	}
	p.Viral.Format = "drama-commerce"
	if viralStudioStoryMatches(story, p) {
		t.Fatal("expected switching format to invalidate previous story")
	}
	legacyStory := &viralStudioStory{
		ID:            "st-2",
		Seconds:       30,
		GenerateAudio: true,
		Format:        "",
	}
	p.Viral.Format = ""
	p.Viral.StudioStoryID = "st-2"
	if !viralStudioStoryMatches(legacyStory, p) {
		t.Fatal("expected legacy Format='' story to remain valid on free format")
	}
}
