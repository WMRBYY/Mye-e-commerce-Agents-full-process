package app

import (
	"strings"
	"testing"
)

func TestStudioCommerceV3CatalogAndNoBoilerplate(t *testing.T) {
	svc := &Service{}
	cat, err := svc.StudioCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.Creatives) != 186 || len(cat.Hooks) != 40 || len(cat.Styles) != 113 || len(cat.Skills) != 33 {
		t.Fatalf("unexpected catalog counts: creatives=%d hooks=%d styles=%d skills=%d", len(cat.Creatives), len(cat.Hooks), len(cat.Styles), len(cat.Skills))
	}
	for _, id := range []string{
		"douyin-hardcore-test", "factory-source-direct", "product-pov-talk",
		"immersive-asmr-sell", "anti-pitfall-spoken", "micro-world-real-sell",
	} {
		e := studioPick(cat.Creatives, id)
		if e.ID == "" || len([]rune(e.Guidance)) < 100 {
			t.Fatalf("missing or shallow new commerce creative %q: %+v", id, e)
		}
	}
	for _, e := range cat.Creatives {
		if strings.Contains(e.Guidance, "组织广告内容。") {
			t.Fatalf("boilerplate guidance survived on creative %s", e.ID)
		}
	}
	for _, id := range []string{
		"audience-callout", "pain-first-frame", "reverse-dissuade", "science-stop",
		"factory-craft-hook", "red-black-compare", "value-anchor-shock", "social-banter-hook",
	} {
		h := studioPick(cat.Hooks, id)
		if h.ID == "" || h.Guidance == h.Note || len([]rune(h.Guidance)) < 50 {
			t.Fatalf("missing or weak new hook %q: %+v", id, h)
		}
	}
	for _, h := range cat.Hooks {
		if h.Guidance == h.Note {
			t.Fatalf("hook %s still duplicates note as guidance", h.ID)
		}
	}
	for _, id := range []string{
		"iphone-ugc-raw", "factory-docu-real", "warm-home-sunlit", "pov-handheld-real",
		"clean-white-studio", "appetizing-warm-macro", "luxury-champagne-gold", "warm-cinema-film",
		"dark-lab-test", "red-black-split-real", "dopamine-vivid-pop", "felt-miniature-hybrid",
	} {
		st := studioPick(cat.Styles, id)
		if st.ID == "" || len([]rune(st.Guidance)) < 50 {
			t.Fatalf("missing or weak new style %q: %+v", id, st)
		}
	}
	for _, st := range cat.Styles {
		if strings.HasPrefix(st.ID, "green-film-") {
			if !strings.Contains(st.Guidance, "保持") && !strings.Contains(st.Guidance, "原色") && !strings.Contains(st.Guidance, "以实物为准") {
				t.Fatalf("green-film style %s missing product preservation clause: %s", st.ID, st.Guidance)
			}
		}
	}
}

func TestStudioCommerceV3UniversalFidelityAndStylizedConsistency(t *testing.T) {
	svc := &Service{}
	cat, err := svc.StudioCatalog()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []viralStudioChoices{
		{Style: "youth-9"},
		{Style: "eastern-6"},
		{Style: "felt-miniature-hybrid"},
		{Template: "micro-world-real-sell"},
		{Template: "mini-world"},
	} {
		p := VideoReplicationParameters{
			Workspace: "script", GenerateAudio: true, TargetSeconds: 30,
			Viral: &ViralPlanOptions{Mode: "studio", StudioFlow: true, StudioChoices: c},
		}
		b := cat.binding(p)
		if !strings.Contains(b.Visual, "【真实商品材质与原色隔离锁】") {
			t.Fatalf("missing universal product fidelity lock for %+v: %s", c, b.Visual)
		}
		assets := []viralStudioStoryAsset{{Kind: "character", Name: "主角", Description: "主角造型"}}
		b.bind(assets)
		ensureStudioCharacterStyleConsistency(p, assets)
		if strings.Contains(assets[0].Description, studioLiveActionCharacterLock) {
			t.Fatalf("stylized choice %+v erroneously received live-action lock: %s", c, assets[0].Description)
		}
		realism := viralRealismInstructionsForParams(&ViralScriptInputs{}, p)
		if strings.Contains(realism, "皮肤保留真实纹理") || !strings.Contains(realism, "@图片1真实商品本体仍严格保持原材质") {
			t.Fatalf("stylized choice %+v got contradictory realism instructions: %s", c, realism)
		}
	}
}

func TestStudioCommerceV3BindNoTrailingTruncation(t *testing.T) {
	svc := &Service{}
	cat, err := svc.StudioCatalog()
	if err != nil {
		t.Fatal(err)
	}
	p := VideoReplicationParameters{
		Workspace: "script", GenerateAudio: true, TargetSeconds: 30,
		Viral: &ViralPlanOptions{
			Mode: "studio", StudioFlow: true,
			StudioChoices: viralStudioChoices{Template: "time-crossing", Creative: "retro-wuxia", Style: "natural-7"},
		},
	}
	b := cat.binding(p)
	assets := []viralStudioStoryAsset{{
		Kind: "character", Name: "掌柜",
		Description: strings.Repeat("详细角色设定描述", 60),
	}}
	b.bind(assets)
	ensureStudioCharacterStyleConsistency(p, assets)
	if !strings.Contains(assets[0].Description, studioLiveActionCharacterLock) {
		t.Fatalf("missing live action lock on non-stylized crossing/wuxia: %s", assets[0].Description)
	}
	if !strings.Contains(assets[0].Description, "禁止混搭，古装与古建只用于古代") {
		t.Fatalf("trailing crossing constraint was truncated: %s", assets[0].Description)
	}
}

func TestStudioCommerceV3NoDuplicateScienceSkillInjection(t *testing.T) {
	svc := &Service{}
	cat, err := svc.StudioCatalog()
	if err != nil {
		t.Fatal(err)
	}
	ctx, err := cat.analysisContext(viralStudioChoices{
		Template: "alien-science-commerce",
		Style:    "science-commerce",
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(ctx, "技能 [science-commerce]"); n != 1 {
		t.Fatalf("expected science-commerce SKILL.md injected exactly once, got %d:\n%s", n, ctx)
	}
}

func TestStudioCommerceV3HookSlotRoutingAndSaveCaps(t *testing.T) {
	svc := &Service{}
	cat, err := svc.StudioCatalog()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		hookID string
		slot   string
	}{
		{"unbox-sound", "sound"},
		{"reverse-dissuade", "perf"},
		{"red-black-compare", "perf"},
		{"pain-first-frame", "camera"},
	}
	for _, tc := range cases {
		p := VideoReplicationParameters{
			Workspace: "script", GenerateAudio: true, TargetSeconds: 30,
			Viral: &ViralPlanOptions{Mode: "studio", StudioFlow: true, StudioChoices: viralStudioChoices{Hook: tc.hookID}},
		}
		b := cat.binding(p)
		script := ViralScript{Shots: []ViralScriptShot{
			{Start: 0, End: 2, Visual: "开场", Camera: "特写", Performance: "角色反应", Sound: "环境音"},
			{Start: 2, End: 5, Visual: "承接", Camera: "中景", Performance: "操作", Sound: "操作音"},
			{Start: 15, End: 30, Visual: "后段", Camera: "全景", Performance: "定格", Sound: "收尾"},
		}}
		b.applyScript(&script)
		// Normalize simulating SaveViralScript
		norm, err := normalizeViralScript(script, 30, false)
		if err != nil {
			t.Fatal(err)
		}
		h := studioPick(cat.Hooks, tc.hookID)
		switch tc.slot {
		case "sound":
			if !strings.Contains(norm.Shots[0].Sound, h.Label) || !strings.Contains(norm.Shots[1].Sound, h.Label) {
				t.Fatalf("expected audio hook in Sound of first 2 shots (<3s): %+v", norm.Shots[:2])
			}
		case "perf":
			if !strings.Contains(norm.Shots[0].Performance, h.Label) || !strings.Contains(norm.Shots[1].Performance, h.Label) {
				t.Fatalf("expected spoken/script hook in Performance of first 2 shots (<3s): %+v", norm.Shots[:2])
			}
		case "camera":
			if !strings.Contains(norm.Shots[0].Camera, h.Label) || !strings.Contains(norm.Shots[1].Camera, h.Label) {
				t.Fatalf("expected visual hook in Camera of first 2 shots (<3s): %+v", norm.Shots[:2])
			}
		}
		if strings.Contains(norm.Shots[2].Camera+norm.Shots[2].Performance+norm.Shots[2].Sound, h.Label) {
			t.Fatalf("hook %s leaked past opening segment", tc.hookID)
		}
	}
}

func TestStudioCommerceV3BlueprintSkillTranslationPrecedenceAndOpeningPrompt(t *testing.T) {
	svc := &Service{}
	p := VideoReplicationParameters{
		Workspace: "script", GenerateAudio: true, TargetSeconds: 30,
		Viral: &ViralPlanOptions{
			Mode: "studio", StudioFlow: true,
			StudioChoices: viralStudioChoices{
				Template: "douyin-hardcore-test",
				Creative: "immersive-asmr-sell",
				Skill:    "sales-script",
				Hook:     "red-black-compare",
			},
			CreativeSettings: &ViralStoryCreativeSettings{ProductEntryMode: "mid"},
			Insight:          &ViralInsight{Name: "防水冲锋衣", Category: "服装"},
		},
	}
	bp := svc.buildStudioLockedBlueprint(p)
	for _, want := range []string{
		"【主模板优先级】",
		"【Hook与中后段露品调和】",
		"仅转化为可见画面动作，严禁把表格/报告/清单拍进画面",
		"剪裁", // studioProductFocus for non-science template
	} {
		if !strings.Contains(bp.Summary, want) {
			t.Fatalf("blueprint missing %q:\n%s", want, bp.Summary)
		}
	}
	openSys := svc.buildGolden3sOpeningSystemPrompt(p)
	if !strings.Contains(openSys, "【非短剧带货模板专属适配覆盖") {
		t.Fatalf("expected non-drama opening override for hardcore test mode")
	}

	drama := VideoReplicationParameters{
		Workspace: "script", GenerateAudio: true, TargetSeconds: 30,
		Viral: &ViralPlanOptions{
			Mode: "studio", StudioFlow: true,
			StudioChoices: viralStudioChoices{Template: "ceo-drama"},
		},
	}
	if strings.Contains(svc.buildGolden3sOpeningSystemPrompt(drama), "【非短剧带货模板专属适配覆盖") {
		t.Fatalf("drama template should keep standard drama opening prompt")
	}
}
