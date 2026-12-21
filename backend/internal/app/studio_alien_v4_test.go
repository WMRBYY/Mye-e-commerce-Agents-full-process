package app

import (
	"strings"
	"testing"
)

func TestStudioAlienV4RoleAwareAssetBinding(t *testing.T) {
	svc := &Service{}
	cat, err := svc.StudioCatalog()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []viralStudioChoices{
		{Style: scienceCommerceID},
		{Template: alienScienceCreativeID},
		{Template: alienScienceCreativeID, Style: scienceCommerceID},
	} {
		p := VideoReplicationParameters{
			Workspace: "script", GenerateAudio: true, TargetSeconds: 45,
			Viral: &ViralPlanOptions{Mode: "studio", StudioFlow: true, StudioChoices: c},
		}
		b := cat.binding(p)
		if !b.Science {
			t.Fatalf("expected Science=true for %+v", c)
		}
		assets := []viralStudioStoryAsset{
			{Kind: "character", Name: "零号观察员", Description: "外星观察员，银灰皮肤", Prompt: "外星人三视图", VoiceText: "观测日志提醒，你们碳基生物怎么还在摸黑硬按？"},
			{Kind: "character", Name: "小宇", Description: "中国年轻上班族，普通地球人", Prompt: "年轻人三视图", VoiceText: "真的假的，我天天都这么用也没觉得不对啊？"},
			{Kind: "scene", Name: "书桌", Prompt: "真实居家书桌"},
		}
		b.bind(assets)
		// Alien must get alien look + low-magnetic deadpan alien voice without earthling pollution.
		for _, want := range []string{"外星人科普带货", "光滑无发", "深邃暗黑大眼"} {
			if !strings.Contains(assets[0].Prompt, want) {
				t.Errorf("alien prompt missing %q: %s", want, assets[0].Prompt)
			}
		}
		if strings.Contains(assets[0].Prompt, "地球人搭档") {
			t.Errorf("alien prompt polluted with earthling rule: %s", assets[0].Prompt)
		}
		for _, want := range []string{"外星人科普带货", "低沉磁性清冷科幻观察员声线", "降维冷幽默"} {
			if !strings.Contains(assets[0].VoicePrompt, want) {
				t.Errorf("alien voice missing %q: %s", want, assets[0].VoicePrompt)
			}
		}
		if strings.Contains(assets[0].VoicePrompt, "地球人") {
			t.Errorf("alien voice polluted with earthling rule: %s", assets[0].VoicePrompt)
		}
		// Earthling must get natural look + lively colloquial voice without alien pollution.
		for _, want := range []string{"外星人科普带货", "真实中国普通地球人"} {
			if !strings.Contains(assets[1].Prompt, want) {
				t.Errorf("earthling prompt missing %q: %s", want, assets[1].Prompt)
			}
		}
		if strings.Contains(assets[1].Prompt, "光滑无发") || strings.Contains(assets[1].Prompt, "银灰") {
			t.Errorf("earthling prompt polluted with alien look: %s", assets[1].Prompt)
		}
		for _, want := range []string{"外星人科普带货", "日常口语声线"} {
			if !strings.Contains(assets[1].VoicePrompt, want) {
				t.Errorf("earthling voice missing %q: %s", want, assets[1].VoicePrompt)
			}
		}
		if strings.Contains(assets[1].VoicePrompt, "科幻观察员") || strings.Contains(assets[1].VoicePrompt, "光滑无发") {
			t.Errorf("earthling voice polluted with alien rule: %s", assets[1].VoicePrompt)
		}
	}
}

func TestStudioAlienV4PickBestVoiceSample(t *testing.T) {
	quotes := []string{
		"别瞎按了，看这儿！",
		"观测日志提醒，你们碳基生物怎么还在摸黑硬按？",
		"带回母星。",
	}
	if got := pickBestStudioVoiceSample(quotes, ""); got != quotes[1] {
		t.Fatalf("expected expressive 12-30 rune quote, got %q", got)
	}
	if got := pickBestStudioVoiceSample(quotes, "别瞎按了，看这儿！"); got != quotes[1] {
		t.Fatalf("expected short current quote to be upgraded, got %q", got)
	}
	customRich := "先停下，你这做法在母星会被扣分。"
	if got := pickBestStudioVoiceSample(append(quotes, customRich), customRich); got != customRich {
		t.Fatalf("expected valid rich current quote kept, got %q", got)
	}
}

func TestStudioAlienV4OpeningPromptAndCatalog(t *testing.T) {
	svc := &Service{}
	cat, err := svc.StudioCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.Creatives) != 186 || len(cat.Hooks) != 40 || len(cat.Styles) != 113 || len(cat.Skills) != 33 {
		t.Fatalf("catalog counts drifted: %d/%d/%d/%d", len(cat.Creatives), len(cat.Hooks), len(cat.Styles), len(cat.Skills))
	}
	alienCreative := studioPick(cat.Creatives, alienScienceCreativeID)
	if alienCreative.Label != "外星人科普带货" || !strings.Contains(alienCreative.Guidance, "科普带货导演 V4.0") {
		t.Fatalf("alien creative missing V4.0: %+v", alienCreative)
	}
	alienStyle := studioPick(cat.Styles, scienceCommerceID)
	if alienStyle.Label != "外星人科普带货" || !strings.Contains(alienStyle.Guidance, "写实非人外星观察员") {
		t.Fatalf("alien style missing V4.0: %+v", alienStyle)
	}

	pAlien := VideoReplicationParameters{
		Workspace: "script", GenerateAudio: true, TargetSeconds: 45,
		Viral: &ViralPlanOptions{Mode: "studio", StudioFlow: true, StudioChoices: viralStudioChoices{Style: scienceCommerceID}},
	}
	openSys := svc.buildGolden3sOpeningSystemPrompt(pAlien)
	for _, want := range []string{"【外星人科普带货 · 抖音爆款黄金三秒专属规范（V4.0）】", "中文命名铁律", "物理急停", "观测日志"} {
		if !strings.Contains(openSys, want) {
			t.Fatalf("alien opening prompt missing %q", want)
		}
	}

	pOther := VideoReplicationParameters{
		Workspace: "script", GenerateAudio: true, TargetSeconds: 30,
		Viral: &ViralPlanOptions{Mode: "studio", StudioFlow: true, StudioChoices: viralStudioChoices{Style: "natural-1"}},
	}
	if strings.Contains(svc.buildGolden3sOpeningSystemPrompt(pOther), "外星人科普带货 · 抖音爆款黄金三秒专属规范") {
		t.Fatalf("alien opening rule leaked to unrelated style")
	}
}
