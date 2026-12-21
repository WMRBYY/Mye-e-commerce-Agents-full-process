package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"yingce/backend/internal/model"
)

func setupGolden3sTestService(t *testing.T, handler http.HandlerFunc) (*Service, func(insight ViralInsight, seconds int, settings *ViralStoryCreativeSettings) *VideoReplicationProjectView) {
	t.Helper()
	svc, db, _, _ := creationTestService(t)
	t.Setenv("CANVAS_ALLOWED_PRIVATE_UPSTREAM_HOSTS", "127.0.0.1")
	t.Setenv("VOLC_WEB_SEARCH_API_KEY", "")
	t.Setenv("DOUYIN_STUDIO_AUTHORIZED_IDS", "")

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	if err := svc.repo.SaveSystemSetting(&model.SystemSetting{
		Key:       featureAvailabilitySettingKey,
		ValueJSON: `{"videoWorkbenchEnabled":true,"creditsEnabled":true,"ecommerceVideoEnabled":true}`,
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.CreditAccount{}).Where("user_id = ?", "user").Update("available_microcredits", 1000*CreditScale).Error; err != nil {
		t.Fatal(err)
	}
	profile := DefaultModelCapabilityConfigForModel(string(model.ChannelInterfaceChatCompletion), "planner")
	profile.Text.References.MaxImages = 2
	for _, row := range []any{
		&model.ModelChannel{ID: "g3s-channel", Scope: model.ChannelScopeSystem, Enabled: true, BaseURL: server.URL + "/v1", APIKey: "test"},
		&model.ChannelModel{
			ID:                   "g3s-planner",
			ChannelID:            "g3s-channel",
			ModelKey:             "planner",
			Capability:           "text",
			Protocol:             model.ChannelInterfaceChatCompletion,
			Enabled:              true,
			PriceConfigured:      true,
			CapabilityConfigJSON: mustEncodeModelCapabilityConfig(t, profile),
		},
		&model.SystemSetting{
			Key:       videoReplicationSettingKey,
			ValueJSON: `{"planning":{"channelModelId":"g3s-planner","channelId":"g3s-channel","modelKey":"planner"}}`,
		},
	} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}

	createProject := func(insight ViralInsight, seconds int, settings *ViralStoryCreativeSettings) *VideoReplicationProjectView {
		t.Helper()
		params := VideoReplicationParameters{
			Workspace:     "script",
			TargetSeconds: seconds,
			GenerateAudio: true,
			Viral: &ViralPlanOptions{
				Mode:             "studio",
				StudioFlow:       true,
				Stage:            "recognize",
				Count:            1,
				Language:         "中文",
				CreativeSettings: settings,
				StudioChoices:    viralStudioChoices{Creative: "retro-wuxia"},
			},
		}
		project, err := svc.CreateVideoReplicationProject("user", VideoReplicationProjectInput{Parameters: &params})
		if err != nil {
			t.Fatal(err)
		}
		analysisData, err := json.Marshal(VideoReplicationAnalysis{
			Viral: &ViralPlanAnalysis{
				Insight: insight,
				Materials: []ViralMaterialAnalysis{
					{ResourceID: "res_prod_1", Name: insight.Name, Description: firstNonEmpty(insight.Identity, insight.Name)},
				},
				StudioChoices:    &params.Viral.StudioChoices,
				CreativeSettings: settings,
				GenerationStatus: ViralGenerationStatusSettingsReady,
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := svc.repo.UpdateVideoReplicationProject("user", project.ID, map[string]any{
			"analysis_json": string(analysisData),
			"status":        model.VideoReplicationStatusAnalyzed,
		}); err != nil {
			t.Fatal(err)
		}
		loaded, err := svc.VideoReplicationProject("user", project.ID)
		if err != nil {
			t.Fatal(err)
		}
		return loaded
	}

	return svc, createProject
}

func writeChatJSON(t *testing.T, w http.ResponseWriter, payload any) {
	t.Helper()
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"choices": []any{
			map[string]any{
				"message": map[string]string{"content": string(encoded)},
			},
		},
	})
}

func TestGolden3sMultiCategoryAndDirections(t *testing.T) {
	ctx := context.Background()

	type scenario struct {
		name             string
		insight          ViralInsight
		seconds          int
		direction        string
		expectedRuleText string
		hookDialogue     string
		hookAction       string
		useAction        string
	}

	scenarios := []scenario{
		{
			name: "电动三轮车_男频爽剧",
			insight: ViralInsight{
				Name:          "蓝色电动载货三轮车",
				Category:      "电动三轮车",
				Identity:      "带开放式后货箱与一体式车座的电动载货三轮车",
				SellingPoints: []string{"宽大后货箱装货稳", "骑行省力起步平稳"},
				UsageSteps:    []string{"打开货箱尾板放入货物并锁紧", "坐上驾驶座握把平稳骑行"},
				Audience:      []string{"乡镇商户", "果园农户"},
			},
			seconds:          45,
			direction:        "male_power",
			expectedRuleText: "车轮接触地面；驾驶人合理跨坐/坐在驾驶座并手握车把",
			hookDialogue:     "你能运走，掌门归你！",
			hookAction:       "大师兄一脚踢翻面前粮袋，当众指向小师弟",
			useAction:        "小师弟打开蓝色电动载货三轮车尾板，将粮袋平稳装入车厢锁紧尾板，坐上驾驶座握把驶出院门",
		},
		{
			name: "宠物毛绒玩具_智能推荐",
			insight: ViralInsight{
				Name:          "发声耐咬小黄鸭毛绒玩具",
				Category:      "宠物毛绒玩具",
				Identity:      "内置发声气囊的宠物陪伴耐咬毛绒玩具",
				SellingPoints: []string{"按压轻响吸引宠物注意", "柔软耐咬陪伴独处"},
				UsageSteps:    []string{"手捏玩具发出声响放到客厅地毯", "狗狗凑近叼住抱玩互动"},
				Audience:      []string{"养宠青年"},
			},
			seconds:          30,
			direction:        "auto",
			expectedRuleText: "人物手持/抱握递出，或宠物走近嗅闻、扑抓、叼咬",
			hookDialogue:     "拆家的真凶根本不是狗！",
			hookAction:       "男生盯着手机客厅监控画面猛地站起身",
			useAction:        "女生拿出小黄鸭毛绒玩具轻捏一下放在地毯上，金毛犬立刻扑过来叼住玩具安静抱玩",
		},
		{
			name: "儿童益智玩具_家庭情感",
			insight: ViralInsight{
				Name:          "儿童磁力拼搭积木",
				Category:      "儿童益智玩具",
				Identity:      "适合学龄前儿童动手拼搭的圆角磁力片积木",
				SellingPoints: []string{"圆角磁吸易拼搭", "锻炼空间想象力"},
				UsageSteps:    []string{"在桌面将磁力片相互吸附拼成立体城堡"},
				Audience:      []string{"宝妈", "儿童家庭"},
			},
			seconds:          30,
			direction:        "family_emotion",
			expectedRuleText: "放置在桌面、地垫或拿在人物手中进行拼搭",
			hookDialogue:     "爸爸，你答应陪我搭完的！",
			hookAction:       "男孩抱着半截积木站在书房门口，眼眶微红",
			useAction:        "爸爸蹲在客厅桌前和孩子一起拿起磁力片，咔嗒吸附拼出完整的立体塔楼",
		},
		{
			name: "女性护肤品_女频爽剧",
			insight: ViralInsight{
				Name:          "沁润修护精华液",
				Category:      "女性护肤品",
				Identity:      "滴管式保湿舒缓日常护肤精华液",
				SellingPoints: []string{"清透水润易推开", "妆前保湿服帖"},
				UsageSteps:    []string{"拧开滴管取适量精华于掌心，轻拍涂抹于脸颊"},
				Audience:      []string{"都市职场女性"},
			},
			seconds:          30,
			direction:        "female_drama",
			expectedRuleText: "旋开瓶盖/按压泵头/挤出膏体/揭开膜布，涂抹或敷于手背、脸颊等对应部位",
			hookDialogue:     "熬了三天你还敢素颜见总裁？",
			hookAction:       "部门主管把会议资料重重拍在林薇工位上",
			useAction:        "林薇在化妆镜前拧开沁润修护精华液滴管，取两滴在指腹轻拍涂抹双颊，妆面服帖自然",
		},
		{
			name: "厨房用品_暧昧反转",
			insight: ViralInsight{
				Name:          "静音破壁厨房豆浆机",
				Category:      "厨房用品",
				Identity:      "带隔音罩的免滤热饮厨房豆浆机",
				SellingPoints: []string{"带隔音罩低噪搅打", "免滤细腻热饮直出"},
				UsageSteps:    []string{"倒入黄豆和清水盖紧隔音罩启动搅打，倒出热豆浆"},
				Audience:      []string{"年轻夫妻", "独居白领"},
			},
			seconds:          30,
			direction:        "flirty_twist",
			expectedRuleText: "平稳放置在灶台、料理台、餐桌或手握把手即可",
			hookDialogue:     "趁隔壁没醒，咱们速战速决！",
			hookAction:       "清晨微光里妻子把丈夫拉进厨房，压低声音指了指门外",
			useAction:        "丈夫笑着把黄豆和清水倒进料理台上的静音破壁厨房豆浆机，扣紧隔音罩按键启动，平稳倒出两杯热豆浆",
		},
		{
			name: "家居收纳用品_悬疑揭秘",
			insight: ViralInsight{
				Name:          "折叠真空压缩收纳箱",
				Category:      "家居收纳用品",
				Identity:      "带外置可视窗与按压排气阀的加厚衣物收纳箱",
				SellingPoints: []string{"按压排气节省衣柜空间", "透明视窗找衣一目了然"},
				UsageSteps:    []string{"将厚棉被叠放入内拉好密封条，双手按压顶部排气阀压缩放入衣柜"},
				Audience:      []string{"租房人群", "家庭主妇"},
			},
			seconds:          45,
			direction:        "suspense_mystery",
			expectedRuleText: "按商品真实开口与结构收纳、擦拭、按压或操作，展示操作前后的真实空间/状态变化",
			hookDialogue:     "十床冬被一夜蒸发藏哪了？",
			hookAction:       "婆婆推开卧室衣柜门，看着空出一大半的隔层满脸震惊",
			useAction:        "儿媳从容抱来最后一床厚棉被塞进折叠真空压缩收纳箱，拉紧封条按压排气阀压扁，稳稳推进衣柜隔层并透过透明视窗指给婆婆看",
		},
	}

	var openingCalls int32
	var storyCalls int32
	var lastReviewPrompt string

	svc, createProject := setupGolden3sTestService(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		input := string(body)

		switch {
		case strings.Contains(input, "请输出严格 JSON 对象，必须包含 3 个创意完全不同的候选方案"):
			atomic.AddInt32(&openingCalls, 1)
			for _, sc := range scenarios {
				if strings.Contains(input, sc.insight.Name) {
					writeChatJSON(t, w, map[string]any{
						"candidates": []map[string]any{
							{
								"id":                   "opening_v1_01",
								"title":                "破局赌约",
								"category":             sc.name,
								"hookType":             "高反差冲突",
								"firstFrame":           sc.hookAction,
								"action":               sc.hookAction,
								"dialogue":             sc.hookDialogue,
								"speaker":              "主角A",
								"durationSeconds":      3,
								"suspense":             "主角如何在不动声色间化解眼前的难题？",
								"storyDirection":       "前期矛盾升级，中段借助" + sc.insight.Name + "破局反转",
								"productEntry":         "中段作为解决核心阻碍的关键工具自然介入",
								"productEntryTiming":   "middle",
								"payoff":               "反派或质疑者亲眼见证结果后态度彻底反转",
								"characters":           []string{"主角A", "主角B"},
								"scoreBreakdown":       []int{24, 19, 14, 9, 9, 9, 9},
								"recommendationReason": "首帧事件强，预计完播率96%，悬念与商品功能因果紧密",
								"score":                93,
							},
							{
								"id":                   "opening_v1_02",
								"title":                "反常决定",
								"category":             "搞笑反差",
								"hookType":             "违反常识",
								"firstFrame":           "主角B把传统工具当场收进箱子锁上",
								"action":               "主角B当众宣布放弃老办法",
								"dialogue":             "今天谁再用老法子谁就输！",
								"speaker":              "主角B",
								"durationSeconds":      3,
								"suspense":             "不用传统办法到底靠什么完成任务？",
								"storyDirection":       "众人质疑之际亮出" + sc.insight.Name + "完成实操",
								"productEntry":         "通过真实使用动作直接打脸质疑",
								"productEntryTiming":   "middle",
								"payoff":               "众人争相体验",
								"characters":           []string{"主角A", "主角B"},
								"scoreBreakdown":       []int{22, 18, 13, 9, 9, 9, 8},
								"recommendationReason": "反常识切入，好奇心拉满",
								"score":                88,
							},
							{
								"id":                   "opening_v1_03",
								"title":                "限时危机",
								"category":             "极限挑战",
								"hookType":             "时间压力",
								"firstFrame":           "手机倒计时只剩最后十分钟放在桌角",
								"action":               "主角A推门冲进现场按住桌面",
								"dialogue":             "只剩十分钟，搞不定全白忙！",
								"speaker":              "主角A",
								"durationSeconds":      3,
								"suspense":             "十分钟内如何搞定原本半天的工作量？",
								"storyDirection":       "危急关头用" + sc.insight.Name + "高效解决",
								"productEntry":         "危机顶点作为救场神器登场",
								"productEntryTiming":   "late",
								"payoff":               "压哨完成并回收开场危机",
								"characters":           []string{"主角A", "主角B"},
								"scoreBreakdown":       []int{21, 18, 13, 9, 8, 9, 8},
								"recommendationReason": "紧迫感强",
								"score":                86,
							},
						},
						"recommendedId": "opening_v1_01",
					})
					return
				}
			}
			t.Fatalf("unmatched product in opening generation prompt")

		case strings.Contains(input, "用户已确认选中的黄金三秒开场"):
			atomic.AddInt32(&storyCalls, 1)
			for _, sc := range scenarios {
				if strings.Contains(input, sc.insight.Name) {
					mid1 := 8
					mid2 := 18
					mid3 := sc.seconds - 5
					if sc.seconds == 45 {
						mid1 = 10
						mid2 = 20
						mid3 = 36
					}
					writeChatJSON(t, w, map[string]any{
						"title": sc.insight.Name + "逆袭",
						"timingPlan": map[string]string{
							"trendInsights":      "前3秒纯戏剧冲突停滑，中段实操破局",
							"golden3sStrategy":   "直接切入冲突与核心台词，零商品铺垫",
							"productEntryWindow": fmt.Sprintf("%d–%d秒", mid1, mid2),
							"productEntryReason": "矛盾升级到顶点后由商品实操破局最自然",
						},
						"segments": []map[string]any{
							{
								"startSec":     0,
								"endSec":       3,
								"phase":        "黄金开场",
								"action":       "胶片颗粒感拉满，硬光打下浓重阴影。" + sc.hookAction,
								"dialogues":    []map[string]string{{"speaker": "主角A", "line": sc.hookDialogue}},
								"productState": "NOT_PRESENT",
							},
							{
								"startSec":     3,
								"endSec":       mid1,
								"phase":        "矛盾升级",
								"action":       "主角B上前一步迎上目光，现场气氛骤然紧绷",
								"dialogues":    []map[string]string{{"speaker": "主角B", "line": "一言为定，看好了！"}},
								"productState": "NOT_PRESENT",
							},
							{
								"startSec":     mid1,
								"endSec":       mid2,
								"phase":        "商品登场",
								"action":       "主角B亮出" + sc.insight.Name + "，众人目光瞬间聚焦",
								"dialogues":    []map[string]string{{"speaker": "主角A", "line": "你就靠这个？"}},
								"productState": "VISIBLE",
							},
							{
								"startSec":     mid2,
								"endSec":       mid3,
								"phase":        "实际操作",
								"action":       sc.useAction,
								"dialogues":    []map[string]string{{"speaker": "主角B", "line": "省心省力，一步到位。"}},
								"productState": "IN_USE",
							},
							{
								"startSec":     mid3,
								"endSec":       sc.seconds,
								"phase":        "结局回收",
								"action":       "难题圆满解决，主角A看着眼前的成果心服口服地竖起大拇指",
								"dialogues":    []map[string]string{{"speaker": "主角A", "line": "服了，这次算你赢！"}},
								"productState": "RESULT",
							},
						},
						"assets": []map[string]any{
							{"kind": "character", "name": "主角A", "description": "30岁左右成年角色，衣着利落神情鲜明"},
							{"kind": "character", "name": "主角B", "description": "28岁左右成年角色，动作干练沉稳"},
							{"kind": "scene", "name": "核心主场景", "description": "生活化真实空间，光线层次清晰"},
						},
					})
					return
				}
			}
			t.Fatalf("unmatched product in full story prompt")

		case strings.Contains(input, "独立剧情审核 Agent"):
			lastReviewPrompt = input
			writeChatJSON(t, w, map[string]any{
				"totalScore": 91,
				"summary":    "黄金三秒钩子明确，前期未出场段无误判，中段实操物理合理，悬念完整回收。",
				"issues": []map[string]any{
					{
						"segmentIdx": 1,
						"segment":    "3-8秒",
						"type":       "dialogue_polish",
						"severity":   "suggestion",
						"reason":     "反击台词还可更具个性",
						"suggestion": "保持简短口语即可",
					},
				},
			})

		default:
			t.Fatalf("unexpected LLM request: %s", input)
		}
	})

	// Child compliance guard: 儿童益智玩具 must strictly reject flirty_twist ("暧昧反转")!
	childProject := createProject(scenarios[2].insight, 30, &ViralStoryCreativeSettings{
		AttractionDirection: "flirty_twist",
	})
	if _, err := svc.GenerateViralOpenings(ctx, "user", childProject.ID, ViralOpeningGenerateInput{
		CreativeSettings: &ViralStoryCreativeSettings{AttractionDirection: "flirty_twist"},
	}); err == nil || !strings.Contains(err.Error(), "儿童") {
		t.Fatalf("expected child compliance rejection for flirty_twist, got: %v", err)
	}

	seenStories := map[string]bool{}
	for idx, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			beforeOpenings := atomic.LoadInt32(&openingCalls)
			beforeStories := atomic.LoadInt32(&storyCalls)

			settings := &ViralStoryCreativeSettings{
				AttractionDirection: sc.direction,
				OpeningIntensity:    "strong",
				ProductEntryMode:    "auto",
				MarketingIntensity:  "weak",
			}
			project := createProject(sc.insight, sc.seconds, settings)

			// Stage 2: Generate 3 Golden-3s openings in a SINGLE LLM call, without pre-generating full story.
			updated, err := svc.GenerateViralOpenings(ctx, "user", project.ID, ViralOpeningGenerateInput{
				CreativeSettings: settings,
			})
			if err != nil {
				t.Fatalf("GenerateViralOpenings failed: %v", err)
			}
			if got := atomic.LoadInt32(&openingCalls) - beforeOpenings; got != 1 {
				t.Fatalf("expected exactly 1 LLM call for 3 openings, got %d", got)
			}
			if got := atomic.LoadInt32(&storyCalls) - beforeStories; got != 0 {
				t.Fatalf("must NOT pre-generate full story during opening generation, got %d story calls", got)
			}
			v := updated.Analysis.Viral
			if len(v.OpeningCandidates) != 3 {
				t.Fatalf("expected 3 candidates, got %d", len(v.OpeningCandidates))
			}
			firstID := v.OpeningCandidates[0].ID
			if v.RecommendedOpeningID != firstID {
				t.Fatalf("expected recommendedId %q, got %q", firstID, v.RecommendedOpeningID)
			}
			if v.SelectedOpeningID != "" {
				t.Fatalf("AI recommended opening must NOT auto-select for user, got %q", v.SelectedOpeningID)
			}
			if v.StudioStory != nil {
				t.Fatalf("StudioStory must remain nil before user selects an opening")
			}
			// Verify fake completion-rate claims were stripped from recommendationReason!
			if strings.Contains(v.OpeningCandidates[0].RecommendationReason, "完播率") {
				t.Fatalf("fake platform metric not stripped: %q", v.OpeningCandidates[0].RecommendationReason)
			}

			// Attempting to generate full story BEFORE selecting an opening must fail cleanly.
			if _, err := svc.GenerateViralStoryFromOpening(ctx, "user", project.ID, ViralStoryGenerateInput{}); err == nil {
				t.Fatalf("expected error when generating full story without selecting an opening")
			}

			// User explicitly selects first candidate.
			selectedProj, err := svc.SelectViralOpening("user", project.ID, ViralOpeningSelectInput{OpeningID: firstID})
			if err != nil {
				t.Fatalf("SelectViralOpening failed: %v", err)
			}
			if selectedProj.Analysis.Viral.SelectedOpeningID != firstID || selectedProj.Analysis.Viral.GenerationStatus != ViralGenerationStatusOpeningSelected {
				t.Fatalf("unexpected selection state: %+v", selectedProj.Analysis.Viral)
			}

			// Stage 3: Generate full story from selected opening.
			withStory, err := svc.GenerateViralStoryFromOpening(ctx, "user", project.ID, ViralStoryGenerateInput{OpeningID: firstID})
			if err != nil {
				t.Fatalf("GenerateViralStoryFromOpening failed: %v", err)
			}
			story := withStory.Analysis.Viral.StudioStory
			if story == nil || len(story.Segments) != 5 {
				t.Fatalf("expected structured 5-segment story, got %+v", story)
			}
			// Verify verbatim first dialogue & core opening action inheritance.
			if len(story.Segments[0].Dialogues) == 0 || story.Segments[0].Dialogues[0].Line != sc.hookDialogue {
				t.Fatalf("first dialogue was altered: got %+v, want %q", story.Segments[0].Dialogues, sc.hookDialogue)
			}
			if !strings.Contains(story.Segments[0].Action, sc.hookAction) {
				t.Fatalf("opening action not preserved: got %q", story.Segments[0].Action)
			}
			// Verify camera/film-grain bloat was stripped from story writing phase!
			if strings.Contains(story.Segments[0].Action, "胶片颗粒感") || strings.Contains(story.Segments[0].Action, "硬光打下浓重阴影") {
				t.Fatalf("camera/film-grain bloat leaked into story action: %q", story.Segments[0].Action)
			}
			// Verify universal fact-based physical rules (no category hardcoding) were injected into review prompt and NOT_PRESENT passed cleanly.
			if !strings.Contains(lastReviewPrompt, "全品类商品结构与物理一致性约束") {
				t.Fatalf("review prompt missing universal product-fact physical rule for %s: %s", sc.name, lastReviewPrompt)
			}
			if story.Review == nil || !story.Review.Passed {
				t.Fatalf("expected review to pass (with non-blocking suggestion), got %+v", story.Review)
			}
			// Verify downstream character & scene assets were bound with visual prompts for Stage 3 ("生成资产").
			if len(story.Assets) != 3 || !strings.Contains(story.Assets[0].Prompt, "三视图") || !strings.Contains(story.Assets[2].Prompt, "空镜") {
				t.Fatalf("downstream assets not properly prepared: %+v", story.Assets)
			}
			// Verify distinct stories across products.
			if seenStories[story.Plot] {
				t.Fatalf("duplicate plot across product categories (#%d): %s", idx, story.Plot)
			}
			seenStories[story.Plot] = true
		})
	}
}

func TestGolden3sRewriteEditCustomHistoryAndStoryLifecycle(t *testing.T) {
	ctx := context.Background()
	var batchCounter int32
	var lastPrompt string

	svc, createProject := setupGolden3sTestService(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		input := string(body)
		lastPrompt = input

		switch {
		case strings.Contains(input, "请输出严格 JSON 对象，必须包含 3 个创意完全不同的候选方案"):
			n := atomic.AddInt32(&batchCounter, 1)
			writeChatJSON(t, w, map[string]any{
				"candidates": []map[string]any{
					{
						"id":                   fmt.Sprintf("b%d_op1", n),
						"title":                fmt.Sprintf("第%d批方案一", n),
						"category":             "男频爽剧",
						"hookType":             "赌约逆袭",
						"firstFrame":           fmt.Sprintf("第%d批大师兄踢开麻袋", n),
						"action":               fmt.Sprintf("第%d批大师兄当众指着小师弟立下赌约", n),
						"dialogue":             fmt.Sprintf("第%d次赌约，运走掌门归你！", n),
						"speaker":              "大师兄",
						"durationSeconds":      3,
						"suspense":             "没马如何运粮？",
						"storyDirection":       "亮出电动三轮车破局",
						"productEntry":         "作为关键运输工具登场",
						"productEntryTiming":   "middle",
						"payoff":               "师父抢走三轮车",
						"characters":           []string{"大师兄", "小师弟", "师父"},
						"recommendationReason": "冲突直接",
						"score":                92,
					},
					{
						"id":                   fmt.Sprintf("b%d_op2", n),
						"title":                fmt.Sprintf("第%d批方案二", n),
						"category":             "暧昧反转",
						"hookType":             "双关误会",
						"firstFrame":           "老板娘拉住准备离开的送货员",
						"action":               "老板娘压低声音叮嘱今晚任务",
						"dialogue":             "今晚还得再来三趟，别让旁人看见！",
						"speaker":              "老板娘",
						"durationSeconds":      3,
						"suspense":             "两人深夜到底在秘密运什么？",
						"storyDirection":       "后院大门打开揭晓三轮车加急送货",
						"productEntry":         "揭晓误会真相的送货工具",
						"productEntryTiming":   "middle",
						"payoff":               "众人恍然大悟",
						"characters":           []string{"老板娘", "送货员"},
						"recommendationReason": "反差感强",
						"score":                89,
					},
					{
						"id":                   fmt.Sprintf("b%d_op3", n),
						"title":                fmt.Sprintf("第%d批方案三", n),
						"category":             "搞笑反差",
						"hookType":             "古今反差",
						"firstFrame":           "徒弟慌张冲进大殿按住师父茶杯",
						"action":               "徒弟气喘吁吁汇报山门奇景",
						"dialogue":             "师父不好了，隔壁门派的马没长腿！",
						"speaker":              "徒弟",
						"durationSeconds":      3,
						"suspense":             "没长腿的马到底是什么？",
						"storyDirection":       "众人出山门围观蓝色电动三轮车",
						"productEntry":         "古人眼中的神奇坐骑",
						"productEntryTiming":   "middle",
						"payoff":               "师父试骑后不肯下车",
						"characters":           []string{"师父", "徒弟"},
						"recommendationReason": "脑洞有趣",
						"score":                87,
					},
				},
				"recommendedId": fmt.Sprintf("b%d_op1", n),
			})

		case strings.Contains(input, "被淘汰需彻底更换的原方案"):
			writeChatJSON(t, w, map[string]any{
				"id":                   "rewritten_op2",
				"title":                "单独重写后的仓库秘约",
				"category":             "悬疑揭秘",
				"hookType":             "秘密揭露",
				"firstFrame":           "掌柜一把锁上账房木门",
				"action":               "掌柜将一串铜钥匙拍在伙计手心",
				"dialogue":             "后院那件宝贝天亮前别露底！",
				"speaker":              "掌柜",
				"durationSeconds":      3,
				"suspense":             "后院到底藏了什么宝贝？",
				"storyDirection":       "揭晓蓝色电动三轮车连夜运货救场",
				"productEntry":         "后院揭晓的秘密运货神器",
				"productEntryTiming":   "middle",
				"payoff":               "按时交货逆转局面",
				"characters":           []string{"掌柜", "伙计"},
				"recommendationReason": "悬念钩子更紧",
				"score":                90,
			})

		case strings.Contains(input, "自定义开场补全硬性规则"):
			writeChatJSON(t, w, map[string]any{
				"id":                   "custom_1",
				"title":                "仓库夜运",
				"category":             "暧昧反转",
				"hookType":             "情境误会",
				"firstFrame":           "漂亮老板娘突然把男主拉进仓库",
				"action":               "漂亮老板娘突然把男主拉进仓库并关上半扇门",
				"dialogue":             "今晚必须把这批货全部弄走！",
				"speaker":              "老板娘",
				"durationSeconds":      3,
				"suspense":             "为什么必须今晚偷偷运走整仓货物？",
				"storyDirection":       "原来是赶早市大单，用电动三轮车一趟拉完",
				"productEntry":         "拉开仓库门帘亮出蓝色电动三轮车装货",
				"productEntryTiming":   "middle",
				"payoff":               "早市大卖老板娘兑现奖金",
				"characters":           []string{"老板娘", "男主"},
				"recommendationReason": "保留用户自定义核心动作与台词并补齐回收逻辑",
				"score":                91,
			})

		case strings.Contains(input, "用户已确认选中的黄金三秒开场"):
			line := "今晚必须把这批货全部弄走！"
			if strings.Contains(input, "我改过的首句：三袋粮算什么！") {
				line = "我改过的首句：三袋粮算什么！"
			}
			title := "掌门之位"
			if strings.Contains(input, "加强冲突") {
				title = "掌门之位·冲突升级版"
			}
			writeChatJSON(t, w, map[string]any{
				"title": title,
				"segments": []map[string]any{
					{
						"startSec":     0,
						"endSec":       3,
						"phase":        "黄金开场",
						"action":       "漂亮老板娘突然把男主拉进仓库并关上半扇门",
						"dialogues":    []map[string]string{{"speaker": "老板娘", "line": line}},
						"productState": "NOT_PRESENT",
					},
					{
						"startSec":     3,
						"endSec":       15,
						"phase":        "矛盾放大",
						"action":       "男主看着堆成小山的货箱皱眉，时间紧迫",
						"dialogues":    []map[string]string{{"speaker": "男主", "line": "这么多货靠推车得跑到天亮？"}},
						"productState": "NOT_PRESENT",
					},
					{
						"startSec":     15,
						"endSec":       30,
						"phase":        "商品实操破局",
						"action":       "老板娘掀开防尘布露出蓝色电动载货三轮车，男主打开尾板把货箱整齐装入车厢锁紧，坐上车座平稳驶出仓库",
						"dialogues":    []map[string]string{{"speaker": "老板娘", "line": "有它在，一趟就够！"}},
						"productState": "IN_USE",
					},
					{
						"startSec":     30,
						"endSec":       45,
						"phase":        "结局反转回收",
						"action":       "货物准时送达早市摊位，隔壁摊主看呆，老板娘把奖金红包塞给男主",
						"dialogues":    []map[string]string{{"speaker": "男主", "line": "早说有这神器，再来两仓也不怕！"}},
						"productState": "RESULT",
					},
				},
				"assets": []map[string]any{
					{"kind": "character", "name": "老板娘", "description": "30岁干练女店主"},
					{"kind": "character", "name": "男主", "description": "28岁青年"},
					{"kind": "scene", "name": "仓库", "description": "堆放货箱的整洁仓库"},
				},
			})

		case strings.Contains(input, "独立剧情审核 Agent"):
			writeChatJSON(t, w, map[string]any{
				"totalScore": 92,
				"summary":    "通过",
				"issues":     []any{},
			})
		default:
			t.Fatalf("unexpected prompt: %s", input)
		}
	})

	insight := ViralInsight{
		Name:          "蓝色电动载货三轮车",
		Category:      "电动三轮车",
		Identity:      "带开放式后货箱的电动载货三轮车",
		SellingPoints: []string{"宽大后货箱装货稳", "起步平稳省力"},
		UsageSteps:    []string{"打开尾板装货锁紧，坐上驾驶座骑行"},
	}
	project := createProject(insight, 45, &ViralStoryCreativeSettings{AttractionDirection: "auto"})

	// 1. Generate Batch 1
	p1, err := svc.GenerateViralOpenings(ctx, "user", project.ID, ViralOpeningGenerateInput{})
	if err != nil {
		t.Fatal(err)
	}
	batch1ID1 := p1.Analysis.Viral.OpeningCandidates[0].ID
	batch1ID2 := p1.Analysis.Viral.OpeningCandidates[1].ID
	if _, err := svc.SelectViralOpening("user", project.ID, ViralOpeningSelectInput{OpeningID: batch1ID2}); err != nil {
		t.Fatal(err)
	}

	// 2. Single-card rewrite on selected candidate 2 -> keeps candidates 1 & 3 untouched, clears selection!
	p2, err := svc.RewriteViralOpeningCandidate(ctx, "user", project.ID, batch1ID2, ViralOpeningRewriteInput{})
	if err != nil {
		t.Fatal(err)
	}
	v2 := p2.Analysis.Viral
	if v2.OpeningCandidates[0].Title != "第1批方案一" || v2.OpeningCandidates[2].Title != "第1批方案三" {
		t.Fatalf("sibling candidates were unexpectedly mutated: %+v", v2.OpeningCandidates)
	}
	if v2.OpeningCandidates[1].Title != "单独重写后的仓库秘约" {
		t.Fatalf("target candidate was not rewritten: %+v", v2.OpeningCandidates[1])
	}
	if v2.SelectedOpeningID != "" {
		t.Fatalf("rewriting the selected candidate must require user re-confirmation, got selected=%q", v2.SelectedOpeningID)
	}

	// 3. Refresh whole batch ("换一批开场") -> archives Batch 1 in OpeningHistory and passes exclusion hooks!
	p3, err := svc.GenerateViralOpenings(ctx, "user", project.ID, ViralOpeningGenerateInput{Refresh: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(lastPrompt, "第1批方案一") {
		t.Fatalf("refresh prompt did not exclude previous batch hooks")
	}
	if len(p3.Analysis.Viral.OpeningHistory) < 2 {
		t.Fatalf("expected archived batches in OpeningHistory, got %d", len(p3.Analysis.Viral.OpeningHistory))
	}
	historyView, err := svc.ViralOpeningHistory("user", project.ID)
	if err != nil || len(historyView.History) < 2 {
		t.Fatalf("ViralOpeningHistory mismatch: %v, len=%d", err, len(historyView.History))
	}

	// User can still re-select a candidate from OpeningHistory!
	if _, err := svc.SelectViralOpening("user", project.ID, ViralOpeningSelectInput{OpeningID: batch1ID1, Version: 1}); err != nil {
		t.Fatalf("expected selecting historical opening %s to succeed: %v", batch1ID1, err)
	}

	// 4. Custom opening ("自定义开场") + inline Edit ("编辑开场")
	p4, err := svc.CreateCustomViralOpening(ctx, "user", project.ID, ViralOpeningCustomInput{
		Prompt:   "漂亮老板娘突然把男主拉进仓库，神秘叮嘱今晚必须把这批货全部弄走",
		Action:   "漂亮老板娘突然把男主拉进仓库",
		Dialogue: "今晚必须把这批货全部弄走！",
		Speaker:  "老板娘",
	})
	if err != nil {
		t.Fatal(err)
	}
	customID := p4.Analysis.Viral.SelectedOpeningID
	if customID == "" {
		t.Fatal("custom opening should be selected")
	}
	p5, err := svc.UpdateViralOpeningCandidate("user", project.ID, customID, ViralOpeningEditInput{
		Title:          "仓库夜运改",
		Action:         "漂亮老板娘突然把男主拉进仓库并关上半扇门",
		Dialogue:       "我改过的首句：三袋粮算什么！",
		Speaker:        "老板娘",
		StoryDirection: "亮出三轮车轻松拉完",
	})
	if err != nil {
		t.Fatal(err)
	}
	if p5.Analysis.Viral.SelectedOpeningSnapshot.Dialogue != "我改过的首句：三袋粮算什么！" {
		t.Fatalf("edited dialogue did not sync to SelectedOpeningSnapshot: %+v", p5.Analysis.Viral.SelectedOpeningSnapshot)
	}

	// 5. Generate full story -> inherits edited dialogue verbatim; then Optimize -> increments ScriptVersion; then Confirm.
	p6, err := svc.GenerateViralStoryFromOpening(ctx, "user", project.ID, ViralStoryGenerateInput{})
	if err != nil {
		t.Fatal(err)
	}
	if p6.Analysis.Viral.StudioStory.Segments[0].Dialogues[0].Line != "我改过的首句：三袋粮算什么！" {
		t.Fatalf("edited opening dialogue not inherited in full story: %+v", p6.Analysis.Viral.StudioStory.Segments[0])
	}
	v1Num := p6.Analysis.Viral.ScriptVersion

	p7, err := svc.OptimizeViralStory(ctx, "user", project.ID, ViralStoryOptimizeInput{Action: "strengthen_conflict"})
	if err != nil {
		t.Fatal(err)
	}
	if p7.Analysis.Viral.ScriptVersion <= v1Num || p7.Analysis.Viral.StudioStory.Title != "掌门之位·冲突升级版" {
		t.Fatalf("OptimizeViralStory did not produce updated version: %+v", p7.Analysis.Viral)
	}
	if len(p7.Analysis.Viral.StoryVersions) == 0 {
		t.Fatalf("previous story version should be preserved in StoryVersions for recovery")
	}

	p8, err := svc.ConfirmViralStory("user", project.ID, p7.Analysis.Viral.StudioStory.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p8.Analysis.Viral.GenerationStatus != ViralGenerationStatusScriptConfirmed {
		t.Fatalf("expected SCRIPT_CONFIRMED, got %q", p8.Analysis.Viral.GenerationStatus)
	}
}

func TestStoryReviewFabricatedSpecsAndBoundedAutoRepair(t *testing.T) {
	ctx := context.Background()
	var repairCalls int32
	var forcePersistentError atomic.Bool

	svc, createProject := setupGolden3sTestService(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		input := string(body)

		switch {
		case strings.Contains(input, "用户已确认选中的黄金三秒开场"):
			writeChatJSON(t, w, map[string]any{
				"title": "搬山卸岭",
				"segments": []map[string]any{
					{
						"startSec":     0,
						"endSec":       3,
						"phase":        "黄金开场",
						"action":       "大师兄一脚踢翻粮袋，指向小师弟",
						"dialogues":    []map[string]string{{"speaker": "大师兄", "line": "你能运走，掌门归你！"}},
						"productState": "NOT_PRESENT",
					},
					{
						"startSec":     3,
						"endSec":       15,
						"phase":        "锁死马厩",
						"action":       "大师兄命人锁上马厩大门，众弟子哄笑",
						"dialogues":    []map[string]string{{"speaker": "小师弟", "line": "谁说我要用马？"}},
						"productState": "NOT_PRESENT",
					},
					{
						"startSec":     15,
						"endSec":       22,
						"phase":        "商品登场",
						"action":       "后院木门推开，蓝色电动载货三轮车平稳停在青石地面上",
						"dialogues":    []map[string]string{{"speaker": "大师兄", "line": "这是何方坐骑？"}},
						"productState": "VISIBLE",
					},
					{
						"startSec":     22,
						"endSec":       35,
						"phase":        "商品使用",
						"action":       "小师弟把麻袋随手一抛，拍着车把吹嘘这车能拉四百斤的重担",
						"dialogues":    []map[string]string{{"speaker": "小师弟", "line": "四百斤的重担它眉头都不皱一下！"}},
						"productState": "IN_USE",
					},
					{
						"startSec":     35,
						"endSec":       45,
						"phase":        "结局回收",
						"action":       "师父坐上驾驶座握住车把骑出院门，把掌门令牌丢给小师弟",
						"dialogues":    []map[string]string{{"speaker": "师父", "line": "掌门你当，坐骑归我！"}},
						"productState": "RESULT",
					},
				},
				"assets": []map[string]any{
					{"kind": "character", "name": "大师兄", "description": "武馆大师兄"},
					{"kind": "character", "name": "小师弟", "description": "机灵小师弟"},
					{"kind": "character", "name": "师父", "description": "白须师父"},
					{"kind": "scene", "name": "武馆后院", "description": "青石板武馆院落"},
				},
			})

		case strings.Contains(input, "短剧局部精修编导"):
			attempt := atomic.AddInt32(&repairCalls, 1)
			if forcePersistentError.Load() {
				writeChatJSON(t, w, map[string]any{
					"patchedSegments": []map[string]any{
						{
							"segmentIdx":   3,
							"phase":        "商品使用",
							"action":       fmt.Sprintf("第%d次仍保留未证实的四百斤载重", attempt),
							"dialogues":    []map[string]string{{"speaker": "小师弟", "line": "四百斤照样拉！"}},
							"productState": "IN_USE",
						},
					},
				})
				return
			}
			// Valid local repair for index 3 (22-35s) ONLY!
			writeChatJSON(t, w, map[string]any{
				"patchedSegments": []map[string]any{
					{
						"segmentIdx":   3,
						"phase":        "商品使用",
						"action":       "小师弟打开车厢尾板，将几袋粮草稳稳搬进后货箱并锁好尾板，坐上车座握把平稳驶出院门",
						"dialogues":    []map[string]string{{"speaker": "小师弟", "line": "装稳锁好，咱们走着！"}},
						"productState": "IN_USE",
					},
				},
			})

		case strings.Contains(input, "独立剧情审核 Agent"):
			if strings.Contains(input, "随手一抛") || strings.Contains(input, "四百斤") {
				writeChatJSON(t, w, map[string]any{
					"totalScore": 68,
					"summary":    "22-35秒存在编造载重参数且货物未明确放入车厢",
					"issues": []map[string]any{
						{
							"segmentIdx": 3,
							"segment":    "22-35秒",
							"type":       "physical_interaction",
							"severity":   "error",
							"reason":     "货物未明确放入车厢且台词编造了未证实的四百斤载重数据",
							"suggestion": "删除四百斤参数，补充打开尾板将粮袋放入车厢锁紧的真实动作",
						},
					},
				})
				return
			}
			writeChatJSON(t, w, map[string]any{
				"totalScore": 92,
				"summary":    "局部修复后物理交互与商品事实均准确无误",
				"issues":     []any{},
			})
		}
	})

	insight := ViralInsight{
		Name:          "蓝色电动载货三轮车",
		Category:      "电动三轮车",
		Identity:      "带开放式后货箱的电动载货三轮车",
		SellingPoints: []string{"开放式后货箱装货方便", "骑行起步平稳"},
		UsageSteps:    []string{"打开尾板将货物放入后货箱锁紧，坐上驾驶座握把骑行"},
	}
	opening := &ViralOpeningCandidate{
		ID:                 "op_wuxia",
		Title:              "谁才配当掌门",
		Category:           "男频爽剧",
		HookType:           "赌约逆袭",
		FirstFrame:         "大师兄一脚踢翻粮袋",
		Action:             "大师兄一脚踢翻粮袋，指向小师弟",
		Dialogue:           "你能运走，掌门归你！",
		Speaker:            "大师兄",
		DurationSeconds:    3,
		Suspense:           "没马怎么运粮？",
		StoryDirection:     "用电动三轮车运粮完成赌约",
		ProductEntry:       "中段破局工具",
		ProductEntryTiming: "middle",
		Payoff:             "师父骑走三轮车",
		Characters:         []string{"大师兄", "小师弟", "师父"},
	}

	// Case 1: Auto-repair succeeds on attempt 1, repairing ONLY 22-35s while keeping 0-3s & 3-15s untouched.
	proj1 := createProject(insight, 45, &ViralStoryCreativeSettings{AttractionDirection: "male_power"})
	_ = svc.repo.UpdateVideoReplicationProject("user", proj1.ID, map[string]any{
		"analysis_json": mustJSONString(t, VideoReplicationAnalysis{
			Viral: &ViralPlanAnalysis{
				Insight:                 insight,
				OpeningCandidates:       []ViralOpeningCandidate{*opening},
				SelectedOpeningID:       opening.ID,
				SelectedOpeningSnapshot: opening,
				GenerationStatus:        ViralGenerationStatusOpeningSelected,
			},
		}),
	})

	res1, err := svc.GenerateViralStoryFromOpening(ctx, "user", proj1.ID, ViralStoryGenerateInput{OpeningID: opening.ID})
	if err != nil {
		t.Fatalf("GenerateViralStoryFromOpening with auto-repair failed: %v", err)
	}
	if atomic.LoadInt32(&repairCalls) != 1 {
		t.Fatalf("expected exactly 1 local repair call, got %d", atomic.LoadInt32(&repairCalls))
	}
	st1 := res1.Analysis.Viral.StudioStory
	if !st1.Review.Passed || st1.Review.AutoRepairCount != 1 {
		t.Fatalf("expected Passed=true with AutoRepairCount=1, got %+v", st1.Review)
	}
	if strings.Contains(st1.Plot, "四百斤") {
		t.Fatalf("fabricated parameter should have been removed by local repair: %s", st1.Plot)
	}
	if st1.Segments[0].Dialogues[0].Line != "你能运走，掌门归你！" || st1.Segments[1].Action != "大师兄命人锁上马厩大门，众弟子哄笑" {
		t.Fatalf("local repair must NOT rewrite unaffected segments: %+v", st1.Segments[:2])
	}

	// Case 2: Persistent failure stops strictly at max 2 repair attempts, preserves draft & structured errors, blocks ConfirmViralStory, and allows explicit local repair!
	atomic.StoreInt32(&repairCalls, 0)
	forcePersistentError.Store(true)
	proj2 := createProject(insight, 45, &ViralStoryCreativeSettings{AttractionDirection: "male_power"})
	_ = svc.repo.UpdateVideoReplicationProject("user", proj2.ID, map[string]any{
		"analysis_json": mustJSONString(t, VideoReplicationAnalysis{
			Viral: &ViralPlanAnalysis{
				Insight:                 insight,
				OpeningCandidates:       []ViralOpeningCandidate{*opening},
				SelectedOpeningID:       opening.ID,
				SelectedOpeningSnapshot: opening,
				GenerationStatus:        ViralGenerationStatusOpeningSelected,
			},
		}),
	})

	res2, err := svc.GenerateViralStoryFromOpening(ctx, "user", proj2.ID, ViralStoryGenerateInput{OpeningID: opening.ID})
	if err != nil {
		t.Fatalf("persistent review failure should return project with structured review issues instead of dropping draft: %v", err)
	}
	if got := atomic.LoadInt32(&repairCalls); got != maxStoryAutoRepairs {
		t.Fatalf("auto-repair must stop strictly at %d attempts, got %d", maxStoryAutoRepairs, got)
	}
	st2 := res2.Analysis.Viral.StudioStory
	if st2 == nil || st2.Review == nil || st2.Review.Passed {
		t.Fatalf("expected preserved story with Review.Passed=false, got %+v", st2)
	}
	if res2.Analysis.Viral.GenerationStatus != ViralGenerationStatusFailed {
		t.Fatalf("expected GenerationStatus=FAILED on unrecovered review blocker, got %q", res2.Analysis.Viral.GenerationStatus)
	}

	// Verify drama prop weight ("三十斤石头") does NOT false-positive, while heavy load claim ("四百斤的重担") DOES trigger!
	if got := detectFabricatedSpecs("反派镖师把矿石砸在地上：“这三十斤石头，你能扛到山顶？”", ""); got != "" {
		t.Fatalf("drama prop weight must not be misjudged as fabricated product spec, got %q", got)
	}
	if got := detectFabricatedSpecs("小师弟拍着车把说四百斤的重担它眉头都不皱", ""); got == "" {
		t.Fatalf("expected unverified heavy load claim 四百斤 to be detected")
	}

	// Verify duplicate tail segments (32-40s & 40-45s copy-paste) are automatically deduplicated & merged!
	dupSegs := normalizeAndRepairStorySegments([]ViralStorySegment{
		{StartSec: 0, EndSec: 3, Phase: "黄金开场", Action: "镖师一脚踢开木箱", Dialogues: []ViralStoryDialogue{{Speaker: "镖师", Line: "这三十斤石头，你能扛到山顶？"}}, ProductState: ProductStateNotPresent},
		{StartSec: 3, EndSec: 32, Phase: "实操破局", Action: "青年把矿石装进三轮车后货箱拧把冲上山顶", ProductState: ProductStateInUse},
		{StartSec: 32, EndSec: 40, Phase: "结局回收", Action: "青年拍了拍车座靠背对着山下淡然一笑，再次拧动把手车辆轻松下坡，一体式管状车架展现出极强的稳定性，驶向下一个目的地。", Dialogues: []ViralStoryDialogue{{Speaker: "少侠", Line: "靠力气不如靠机器。"}}, ProductState: ProductStateInUse},
		{StartSec: 40, EndSec: 45, Phase: "尾声", Action: "青年自信地拍了拍车把握把对着山下淡然一笑，再次拧动把手车辆轻松下坡，一体式管状车架展现出极强的稳定性，驶向下一个目的地。", ProductState: ProductStateInUse},
	}, 45, nil, true)
	if len(dupSegs) != 3 || dupSegs[2].StartSec != 32 || dupSegs[2].EndSec != 45 {
		t.Fatalf("expected duplicate tail segment 40-45s to merge into 32-45s, got %+v", dupSegs)
	}

	// Now allow repair to succeed and invoke explicit RepairViralStorySegments endpoint!
	forcePersistentError.Store(false)
	repairedProj, err := svc.RepairViralStorySegments(ctx, "user", proj2.ID, ViralStoryRepairInput{})
	if err != nil {
		t.Fatalf("RepairViralStorySegments failed: %v", err)
	}
	if !repairedProj.Analysis.Viral.StudioStory.Review.Passed || repairedProj.Analysis.Viral.GenerationStatus != ViralGenerationStatusScriptReady {
		t.Fatalf("expected explicit segment repair to transition story to SCRIPT_READY: %+v", repairedProj.Analysis.Viral)
	}

	// Also verify ConfirmViralStory strictly blocks content_compliance errors while allowing user override on non-compliance warnings!
	compStory := *repairedProj.Analysis.Viral.StudioStory
	compStory.Review = &ViralStoryReviewResult{
		Passed: false,
		Issues: []ViralStoryReviewIssue{{Segment: "00-03秒", SegmentIdx: 0, Type: "content_compliance", Severity: "error", Reason: "违规内容"}},
	}
	_ = svc.repo.UpdateVideoReplicationProject("user", proj2.ID, map[string]any{
		"analysis_json": mustJSONString(t, VideoReplicationAnalysis{
			Viral: &ViralPlanAnalysis{
				Insight:     insight,
				StudioStory: &compStory,
			},
		}),
	})
	if _, err := svc.ConfirmViralStory("user", proj2.ID, compStory.ID); err == nil {
		t.Fatalf("ConfirmViralStory must block content_compliance errors")
	}

	// Non-compliance craft warnings MUST allow explicit user ConfirmViralStory override and auto-deduplicate repeated tail segments!
	craftWarnStory := compStory
	craftWarnStory.Seconds = 45
	craftWarnStory.Segments = []ViralStorySegment{
		{StartSec: 0, EndSec: 3, Phase: "黄金开场", Action: "镖师踢开铁箱", Dialogues: []ViralStoryDialogue{{Speaker: "镖师", Line: "这三十斤石头，你能扛到山顶？"}}, ProductState: ProductStateNotPresent},
		{StartSec: 3, EndSec: 32, Phase: "实操破局", Action: "青年把矿石装进三轮车后货箱拧把冲上山顶", ProductState: ProductStateInUse},
		{StartSec: 32, EndSec: 40, Phase: "结局回收", Action: "青年拍了拍车座靠背对着山下淡然一笑，再次拧动把手车辆轻松下坡，一体式管状车架展现出极强的稳定性，驶向下一个目的地。", Dialogues: []ViralStoryDialogue{{Speaker: "少侠", Line: "靠力气不如靠机器。"}}, ProductState: ProductStateInUse},
		{StartSec: 40, EndSec: 45, Phase: "尾声", Action: "青年自信地拍了拍车把握把对着山下淡然一笑，再次拧动把手车辆轻松下坡，一体式管状车架展现出极强的稳定性，驶向下一个目的地。", ProductState: ProductStateInUse},
	}
	craftWarnStory.Review = &ViralStoryReviewResult{
		Passed: false,
		Issues: []ViralStoryReviewIssue{{Segment: "40-45秒", SegmentIdx: 3, Type: "story_completeness", Severity: "error", Reason: "尾段动作与前段重复"}},
	}
	_ = svc.repo.UpdateVideoReplicationProject("user", proj2.ID, map[string]any{
		"analysis_json": mustJSONString(t, VideoReplicationAnalysis{
			Viral: &ViralPlanAnalysis{
				Insight:     insight,
				StudioStory: &craftWarnStory,
			},
		}),
	})
	confirmedOverride, err := svc.ConfirmViralStory("user", proj2.ID, craftWarnStory.ID)
	if err != nil {
		t.Fatalf("ConfirmViralStory should allow user override on non-compliance craft warnings, got: %v", err)
	}
	if !confirmedOverride.Analysis.Viral.StudioStory.Review.Passed || len(confirmedOverride.Analysis.Viral.StudioStory.Segments) != 3 {
		t.Fatalf("expected ConfirmViralStory override to mark Review.Passed=true and deduplicate tail to 3 segments, got %+v", confirmedOverride.Analysis.Viral.StudioStory)
	}
}

func TestStoryboardPlanningContextInheritsConfirmedGolden3s(t *testing.T) {
	ctx := context.Background()
	var capturedStoryboardPrompt string

	svc, createProject := setupGolden3sTestService(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		input := string(body)
		if strings.Contains(input, "【首镜锁定与精细分镜切分】") {
			capturedStoryboardPrompt = input
		}
		// Return valid storyboard JSON so we inspect the exact upstream storyboard prompt sent by planViralScripts!
		writeChatJSON(t, w, map[string]any{
			"title": "掌门之位",
			"hook":  "大师兄踢翻粮袋立赌约，蓝色电动三轮车破局",
			"director": map[string]string{
				"tone":            "武侠喜剧反差",
				"pacing":          "0-3秒直接执行赌约冲突，8秒后蓝色电动三轮车登场",
				"hookFirstFrame":  "大师兄一脚踢翻粮袋",
				"hookBy3s":        "大师兄指着小师弟立下掌门赌约",
				"hookProductLink": "无马运粮悬念引出8秒后@图片1蓝色电动三轮车登场",
				"hookPayoff":      "小师弟一趟运完粮草，师父抢走三轮车",
				"propPolicy":      "粮袋置于地面与车厢内，车轮接触地面",
				"openingStyle":    "事件中间切入高利益赌约",
				"editStyle":       "1.5-3秒高频快切",
			},
			"textDesign": map[string]string{
				"font":    "sans-bold",
				"primary": "#FFFFFF",
				"accent":  "#3B82F6",
				"layout":  "底部居中避开人物与车身",
				"reason":  "清晰醒目",
			},
			"overview":      []string{"画面要求：古风武馆青石院落", "整体风格关键词：武侠反差", "语言与口音：中文自然口语"},
			"sceneLighting": []string{"场景：武馆后院（@图片3）", "画面占比：人物与车辆主体突出", "布光方案：自然日光"},
			"alignment":     []string{},
			"forbidden":     []string{"禁止生成屏幕乱码文字"},
			"productClarity": map[string]string{
				"identity": "蓝色电动载货三轮车",
				"usage":    "打开后货箱尾板装入粮袋锁紧后骑行运货",
				"proof":    "宽大后货箱稳妥装载粮袋平稳驶出院门",
			},
			"shots": []map[string]any{
				{
					"start":           0,
					"end":             1.5,
					"evidence":        "开场冲突（@图片2 @图片3）",
					"framing":         "中近景",
					"camera":          "固定快切",
					"visual":          "@图片3 武馆院中，@图片2 大师兄一脚踢翻地面粮袋",
					"performance":     "踢翻粮袋→冷笑逼视→抬手指向对面",
					"transition":      "顺接大师兄指人手势切反打",
					"delivery":        "对着小师弟挑衅冷喝，重音在掌门归你",
					"voiceover":       "你能运走，",
					"sound":           "麻袋砸地闷响",
					"overlay":         "",
					"overlayPosition": "top",
				},
				{
					"start":           1.5,
					"end":             3,
					"evidence":        "赌约成立（@图片2 @图片3）",
					"framing":         "近景",
					"camera":          "轻微急推",
					"visual":          "@图片3 院落内，@图片2 大师兄上前一步指着小师弟立下赌约",
					"performance":     "逼近半步→扬起下巴→定格挑衅",
					"transition":      "切后院木门推开",
					"delivery":        "短促有力收尾",
					"voiceover":       "掌门归你！",
					"sound":           "衣袂风声",
					"overlay":         "",
					"overlayPosition": "top",
				},
				{
					"start":           3,
					"end":             15,
					"evidence":        "装货骑行实操（@图片1 @图片2 @图片3）",
					"framing":         "全景切中景",
					"camera":          "平稳跟拍",
					"visual":          "@图片3 后院门开，小师弟打开 @图片1 蓝色电动载货三轮车尾板装入粮袋锁好，跨坐车座握把平稳驶出，@图片2 大师兄瞪眼追看",
					"performance":     "推门亮车→搬粮入厢锁扣→握把起步",
					"transition":      "车尾驶出院门自然收束",
					"delivery":        "从容淡定",
					"voiceover":       "不吃草的坐骑，一趟搞定！",
					"sound":           "尾板锁扣咔哒声与平稳行驶声",
					"overlay":         "",
					"overlayPosition": "top",
				},
			},
		})
	})

	insight := ViralInsight{
		Name:          "蓝色电动载货三轮车",
		Category:      "电动三轮车",
		Identity:      "电动载货三轮车",
		SellingPoints: []string{"宽大后货箱装货稳"},
		UsageSteps:    []string{"打开尾板装货锁紧后骑行"},
	}
	settings := &ViralStoryCreativeSettings{
		AttractionDirection: "male_power",
		OpeningIntensity:    "strong",
		ProductEntryMode:    "auto",
		MarketingIntensity:  "weak",
	}
	proj := createProject(insight, 15, settings)
	story := &viralStudioStory{
		ID:            "story_g3s",
		Title:         "掌门之位",
		Opening:       "大师兄一脚踢翻粮袋 大师兄：“你能运走，掌门归你！”",
		Plot:          "0–3秒｜黄金开场\n大师兄一脚踢翻粮袋。\n大师兄：“你能运走，掌门归你！”\n\n3–15秒｜实操反转\n小师弟把粮袋装进蓝色电动载货三轮车后货箱锁紧骑走。",
		Seconds:       15,
		Choices:       viralStudioChoices{Creative: "retro-wuxia"},
		Language:      "中文",
		GenerateAudio: true,
		SelectedOpening: &ViralOpeningCandidate{
			ID:              "op_1",
			Title:           "谁才配当掌门",
			Category:        "男频爽剧",
			HookType:        "赌约逆袭",
			FirstFrame:      "大师兄一脚踢翻粮袋",
			Action:          "大师兄指着小师弟当众立下赌约",
			Dialogue:        "你能运走，掌门归你！",
			Speaker:         "大师兄",
			DurationSeconds: 3,
			Suspense:        "没马如何运走粮草",
		},
		CreativeSettings: settings,
		Segments: []ViralStorySegment{
			{
				StartSec:     0,
				EndSec:       3,
				Phase:        "黄金开场",
				Action:       "大师兄一脚踢翻粮袋，指着小师弟当众立下赌约",
				Dialogues:    []ViralStoryDialogue{{Speaker: "大师兄", Line: "你能运走，掌门归你！"}},
				ProductState: ProductStateNotPresent,
			},
			{
				StartSec:     3,
				EndSec:       15,
				Phase:        "实操反转",
				Action:       "小师弟把粮袋装进蓝色电动载货三轮车后货箱锁紧骑走",
				Dialogues:    []ViralStoryDialogue{{Speaker: "小师弟", Line: "不吃草的坐骑，一趟搞定！"}},
				ProductState: ProductStateInUse,
			},
		},
		Review: &ViralStoryReviewResult{Passed: true, TotalScore: 93},
		Assets: []viralStudioStoryAsset{
			{ID: "char1", Kind: "character", Name: "大师兄", Description: "大师兄", Prompt: "三视图"},
			{ID: "scene1", Kind: "scene", Name: "武馆后院", Description: "青石院落", Prompt: "空镜"},
		},
	}

	p := proj.Parameters
	p.TargetSeconds = 15
	p.Viral.Stage = "script"
	p.Viral.StudioStoryID = story.ID
	p.Viral.Subtitles = false
	p.Viral.TextOverlays = false
	p.Viral.StudioAssets = []viralStudioAssetSelection{
		{ID: "char1", ImageID: "res_char1"},
		{ID: "scene1", ImageID: "res_scene1"},
	}
	analysis := &VideoReplicationAnalysis{
		Viral: &ViralPlanAnalysis{
			Insight:          insight,
			CreativeSettings: settings,
			StudioStory:      story,
			ScriptSegments:   story.Segments,
			ScriptReview:     story.Review,
			GenerationStatus: ViralGenerationStatusScriptConfirmed,
		},
	}
	rawProj := &model.VideoReplicationProject{ID: proj.ID, UserID: "user"}
	assets := []model.VideoReplicationAsset{
		{Category: model.VideoReplicationAssetProductImage, ResourceID: "res_prod1"},
		{Category: model.VideoReplicationAssetViralReference, ResourceID: "res_char1"},
		{Category: model.VideoReplicationAssetViralReference, ResourceID: "res_scene1"},
	}
	_, _ = svc.planViralScripts(ctx, "user", rawProj, p, assets, analysis, func(string, int) {})
	if !strings.Contains(capturedStoryboardPrompt, "用户已确认黄金三秒（首镜硬约束") ||
		!strings.Contains(capturedStoryboardPrompt, "你能运走，掌门归你！") ||
		!strings.Contains(capturedStoryboardPrompt, "大师兄一脚踢翻粮袋") ||
		!strings.Contains(capturedStoryboardPrompt, "结构化时间段与商品状态") {
		t.Fatalf("storyboard planner did not receive confirmed Golden-3s lock and structured segments: %s", capturedStoryboardPrompt)
	}
}

func mustJSONString(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
