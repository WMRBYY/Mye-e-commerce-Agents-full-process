package app

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
	"yingce/backend/internal/model"
	"yingce/backend/internal/outbound/outboundtest"
)

func setupViralSwitchFixture(t *testing.T, modelKey, channelID string, ops []string, durations []int, maxImages int, genAudio bool) (*Service, *gorm.DB, VideoReplicationParameters, *model.VideoReplicationProject, ViralScript) {
	t.Helper()
	s, db, params, images := newViralBillingFixture(t, "fixed_request", durations)
	_ = channelID
	profile := DefaultModelCapabilityConfigForModel(string(model.ChannelInterfaceMiniMaxVideo), modelKey)
	profile.Video.Operations = ops
	profile.Video.DefaultOperation = ops[0]
	profile.Video.Duration = VideoDurationConfig{Selection: "enum", Values: durations, Default: durations[0]}
	profile.Video.References.MaxImages = maxImages
	profile.Video.References.MaxAudios = 0
	profile.Video.Resolutions = []string{"480P"}
	profile.Video.DefaultResolution = "480P"
	profile.Video.Ratios = []string{"16:9", "9:16"}
	profile.Video.DefaultRatio = "9:16"
	profile.Video.GenerateAudio = VideoBooleanConfig{Supported: genAudio, Default: genAudio}
	cm := model.ChannelModel{
		ID:                   "switch-" + modelKey,
		ChannelID:            params.ChannelID,
		ModelKey:             modelKey,
		DisplayName:          modelKey,
		Capability:           "video",
		Protocol:             model.ChannelInterfaceMiniMaxVideo,
		Enabled:              true,
		CapabilityConfigJSON: mustEncodeModelCapabilityConfig(t, profile),
	}
	if err := db.Create(&cm).Error; err != nil {
		t.Fatal(err)
	}
	tier := model.ChannelModelPriceTier{
		ID:                    "tier-" + modelKey,
		ChannelModelID:        cm.ID,
		SelectorKey:           "{}",
		SelectorJSON:          "{}",
		BillingMode:           "fixed_request",
		UnitPriceMicrocredits: 5 * CreditScale,
		PriceConfigured:       true,
		Enabled:               true,
	}
	if err := db.Create(&tier).Error; err != nil {
		t.Fatal(err)
	}
	draftParams := params
	draftParams.TargetSeconds = 15
	draftParams.Viral = &ViralPlanOptions{Stage: "script", Confirmed: true}
	draft, err := s.CreateVideoReplicationProject("user", VideoReplicationProjectInput{Parameters: &draftParams})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddVideoReplicationAsset("user", draft.ID, VideoReplicationAssetInput{Category: images[0].Category, ResourceID: images[0].ResourceID, Name: "主商品保温杯"}); err != nil {
		t.Fatal(err)
	}
	assets, err := s.repo.VideoReplicationAssets("user", draft.ID)
	if err != nil {
		t.Fatal(err)
	}
	script := ViralScript{
		ID:    "switch-script",
		Title: "换模型测试脚本",
		Shots: []ViralScriptShot{
			{Start: 0, End: 8, Visual: "展示 @图片1 白色保温杯", Voiceover: "这款保温杯很轻便。"},
			{Start: 8, End: 15, Visual: "近景打开 @图片1 杯盖", Voiceover: "单手就能开盖喝水。"},
		},
	}
	inputs := &ViralScriptInputs{
		EcommerceAgentModelRef: EcommerceAgentModelRef{ModelKey: params.Model, ChannelID: params.ChannelID},
		ModelFamily:            "seedance",
		MediaDigest:            viralMediaDigest(assets, draftParams),
		Language:               "中文",
		GenerateAudio:          true,
	}
	analysis, _ := json.Marshal(VideoReplicationAnalysis{
		Viral: &ViralPlanAnalysis{
			ModelFamily: "seedance",
			Materials:   []ViralMaterialAnalysis{{ResourceID: images[0].ResourceID, Description: "【商品】白色哑光保温杯"}},
			Batches:     []ViralScriptBatch{{ID: "b1", Seconds: 15, Scripts: []ViralScript{script}, Inputs: inputs}},
		},
	})
	if err := db.Model(&model.VideoReplicationProject{}).Where("id = ?", draft.ID).Update("analysis_json", string(analysis)).Error; err != nil {
		t.Fatal(err)
	}
	stored, err := s.repo.VideoReplicationProject("user", draft.ID)
	if err != nil {
		t.Fatal(err)
	}
	return s, db, params, stored, script
}

func TestViralModelSwitchToImageToVideoAndTextToVideo(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	t.Run("image_to_video", func(t *testing.T) {
		s, db, params, draft, script := setupViralSwitchFixture(t, "i2v-only-model", "channel", []string{"image_to_video"}, []int{8}, 1, true)
		input := ViralGenerateInput{
			AutoFit: true, ScriptID: script.ID, Model: "i2v-only-model", ChannelID: params.ChannelID,
			Ratio: "9:16", Resolution: "480P",
		}
		prep, err := s.PrepareViralVideo("user", draft.ID, input)
		if err != nil {
			t.Fatalf("prepare failed: %v", err)
		}
		if prep.ExecutionMode != "image_to_video" || !prep.TailFrameContinuation || !prep.UsesFFmpegCompose {
			t.Fatalf("unexpected i2v prep: %+v", prep)
		}
		if len(prep.Segments) != 2 {
			t.Fatalf("expected 2 segments of 8s, got %d", len(prep.Segments))
		}
		for _, seg := range prep.Segments {
			if strings.Contains(seg.Prompt, "@图片") {
				t.Fatalf("dangling @图片 token leaked in i2v prompt: %s", seg.Prompt)
			}
		}
		input.IdempotencyKey = "i2v-switch-gen"
		created, err := s.GenerateViralVideo("user", draft.ID, input, "")
		if err != nil || created.Status == model.VideoReplicationStatusFailed {
			t.Fatalf("generate i2v failed: %+v err=%v", created, err)
		}
		var task model.Task
		if err := db.First(&task, "type = ?", "canvas_video").Error; err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(task.InputJSON, "first_frame") {
			t.Fatalf("expected first_frame role in task input: %s", task.InputJSON)
		}
	})

	t.Run("text_to_video", func(t *testing.T) {
		s, _, params, draft, script := setupViralSwitchFixture(t, "t2v-only-model", "channel", []string{"text_to_video"}, []int{15}, 0, true)
		input := ViralGenerateInput{
			AutoFit: true, ScriptID: script.ID, Model: "t2v-only-model", ChannelID: params.ChannelID,
			Ratio: "9:16", Resolution: "480P",
		}
		prep, err := s.PrepareViralVideo("user", draft.ID, input)
		if err != nil {
			t.Fatalf("prepare failed: %v", err)
		}
		if prep.ExecutionMode != "text_to_video" || prep.TailFrameContinuation || prep.ReferenceCounts["images"] != 0 {
			t.Fatalf("unexpected t2v prep: %+v", prep)
		}
		for _, seg := range prep.Segments {
			if strings.Contains(seg.Prompt, "@图片") {
				t.Fatalf("dangling @图片 token leaked in t2v prompt: %s", seg.Prompt)
			}
		}
		input.IdempotencyKey = "t2v-switch-gen"
		created, err := s.GenerateViralVideo("user", draft.ID, input, "")
		if err != nil || created.Status == model.VideoReplicationStatusFailed {
			t.Fatalf("generate t2v failed: %+v err=%v", created, err)
		}
	})
}

func TestViralModelSwitchToSilentModelDegradesToMuteAndTTS(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	t.Run("mute_without_tts", func(t *testing.T) {
		s, _, params, draft, script := setupViralSwitchFixture(t, "silent-model", "channel", []string{"reference_to_video"}, []int{15}, 3, false)
		input := ViralGenerateInput{
			AutoFit: true, ScriptID: script.ID, Model: "silent-model", ChannelID: params.ChannelID,
			Ratio: "9:16", Resolution: "480P",
		}
		prep, err := s.PrepareViralVideo("user", draft.ID, input)
		if err != nil {
			t.Fatalf("silent model without TTS should degrade cleanly, got error: %v", err)
		}
		if prep.AudioDelivery != videoReplicationAudioMute || prep.GenerateAudio {
			t.Fatalf("expected mute degradation, got %+v", prep)
		}
	})

	t.Run("tts_voiceover_when_tts_configured", func(t *testing.T) {
		s, db, params, draft, script := setupViralSwitchFixture(t, "silent-tts-model", "channel", []string{"reference_to_video"}, []int{15}, 3, false)
		ttsCM := model.ChannelModel{
			ID: "tts-cm", ChannelID: params.ChannelID, ModelKey: "tts-1", DisplayName: "TTS 1",
			Capability: "audio", Protocol: model.ChannelInterfaceOpenAIAudio, Enabled: true,
		}
		if err := db.Create(&ttsCM).Error; err != nil {
			t.Fatal(err)
		}
		ttsTier := model.ChannelModelPriceTier{
			ID: "tts-tier", ChannelModelID: ttsCM.ID, SelectorKey: "{}", SelectorJSON: "{}",
			BillingMode: "fixed_request", UnitPriceMicrocredits: 2 * CreditScale, PriceConfigured: true, Enabled: true,
		}
		if err := db.Create(&ttsTier).Error; err != nil {
			t.Fatal(err)
		}
		setting := VideoReplicationSetting{
			TTS: &VideoReplicationTTSSetting{
				Model:  EcommerceAgentModelRef{ChannelModelID: ttsCM.ID, ChannelID: params.ChannelID, ModelKey: "tts-1"},
				Voices: []VideoReplicationVoiceOption{{Key: "alloy", Name: "标准女声"}},
				Format: "mp3",
			},
		}
		rawSetting, _ := json.Marshal(setting)
		if err := s.repo.SaveSystemSetting(&model.SystemSetting{Key: videoReplicationSettingKey, ValueJSON: string(rawSetting)}); err != nil {
			t.Fatal(err)
		}
		input := ViralGenerateInput{
			AutoFit: true, ScriptID: script.ID, Model: "silent-tts-model", ChannelID: params.ChannelID,
			Ratio: "9:16", Resolution: "480P",
		}
		prep, err := s.PrepareViralVideo("user", draft.ID, input)
		if err != nil {
			t.Fatalf("silent model with TTS configured failed: %v", err)
		}
		if prep.AudioDelivery != videoReplicationAudioTTS || !prep.UsesFFmpegCompose || prep.GenerateAudio {
			t.Fatalf("expected tts_voiceover + FFmpeg compose, got %+v", prep)
		}
		input.IdempotencyKey = "silent-tts-gen"
		created, err := s.GenerateViralVideo("user", draft.ID, input, "")
		if err != nil || created.Status == model.VideoReplicationStatusFailed {
			t.Fatalf("generate with TTS failed: %+v err=%v", created, err)
		}
		var voiceRuns int64
		if err := db.Model(&model.VideoReplicationShotRun{}).Where("project_id = ? AND kind = ?", created.ID, "voice").Count(&voiceRuns).Error; err != nil {
			t.Fatal(err)
		}
		if voiceRuns < 1 {
			t.Fatalf("expected at least 1 voice run created for silent model with TTS, got %d", voiceRuns)
		}
	})
}

func TestViralModelSwitchRelaxesStudioDurationAndReservesTailSlot(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	s, db, params, draft, script := setupViralSwitchFixture(t, "discrete-8s-model", "channel", []string{"reference_to_video"}, []int{8}, 3, true)
	// Add a second protected image to verify tail slot reservation (max 3 images, 2 segments -> 2 images kept, 1 slot reserved).
	if err := db.Create(&model.Resource{ID: "extra-person", UserID: "user", Kind: "image", MimeType: "image/png", Status: model.ResourceStatusReady}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddVideoReplicationAsset("user", draft.ID, VideoReplicationAssetInput{Category: model.VideoReplicationAssetViralReference, ResourceID: "extra-person", Name: "主播"}); err != nil {
		t.Fatal(err)
	}
	assets, _ := s.repo.VideoReplicationAssets("user", draft.ID)
	draftParams := videoReplicationParameters(draft)
	draftParams.Viral.StudioFlow = true
	draftParams.Viral.StudioStoryID = "story-1"
	pJSON, _ := json.Marshal(draftParams)
	_ = db.Model(&model.VideoReplicationProject{}).Where("id = ?", draft.ID).Update("parameters_json", string(pJSON)).Error
	story := &viralStudioStory{ID: "story-1", Seconds: 15, GenerateAudio: true}
	inputs := &ViralScriptInputs{
		EcommerceAgentModelRef: EcommerceAgentModelRef{ModelKey: params.Model, ChannelID: params.ChannelID},
		ModelFamily:            "seedance",
		StudioStoryID:          "story-1",
		MediaDigest:            viralMediaDigest(assets, draftParams),
		Language:               "中文",
		GenerateAudio:          true,
	}
	analysis, _ := json.Marshal(VideoReplicationAnalysis{
		Viral: &ViralPlanAnalysis{
			ModelFamily: "seedance",
			StudioStory: story,
			Materials: []ViralMaterialAnalysis{
				{ResourceID: "viral-billing-product", Description: "【商品】白色保温杯"},
				{ResourceID: "extra-person", Description: "【人物】女主播"},
			},
			Batches: []ViralScriptBatch{{ID: "b1", Seconds: 15, Scripts: []ViralScript{script}, Inputs: inputs}},
		},
	})
	_ = db.Model(&model.VideoReplicationProject{}).Where("id = ?", draft.ID).Update("analysis_json", string(analysis)).Error

	input := ViralGenerateInput{
		AutoFit: true, ScriptID: script.ID, Model: "discrete-8s-model", ChannelID: params.ChannelID,
		Ratio: "9:16", Resolution: "480P",
	}
	prep, err := s.PrepareViralVideo("user", draft.ID, input)
	if err != nil {
		t.Fatalf("studio model switch failed: %v", err)
	}
	if !prep.UsesFFmpegCompose || !prep.TailFrameContinuation || len(prep.Segments) != 2 || prep.ReferenceCounts["tail"] != 1 {
		t.Fatalf("expected 2 segments with tail slot reserved and FFmpeg compose: %+v", prep)
	}
}

func TestViralStudioStoryMatchesIgnoresGenerateAudioToggle(t *testing.T) {
	story := &viralStudioStory{ID: "s1", Seconds: 15, GenerateAudio: true, DisplayOnly: false}
	p := VideoReplicationParameters{
		TargetSeconds: 15,
		GenerateAudio: false,
		Viral:         &ViralPlanOptions{StudioStoryID: "s1", DisplayOnly: false},
	}
	if !viralStudioStoryMatches(story, p) {
		t.Fatal("viralStudioStoryMatches must not invalidate a story when target model disables generateAudio")
	}
}

func TestViralSegmentRetryWithModelOverride(t *testing.T) {
	s, db, params, _ := newViralBillingFixture(t, "fixed_request", []int{8})
	outboundtest.PublicDNS(t, "models.example.com")
	profile := DefaultModelCapabilityConfigForModel(string(model.ChannelInterfaceMiniMaxVideo), "alt-model")
	profile.Video.Operations = []string{"text_to_video"}
	profile.Video.DefaultOperation = "text_to_video"
	profile.Video.Duration = VideoDurationConfig{Selection: "enum", Values: []int{10}, Default: 10}
	profile.Video.References.MaxImages = 0
	profile.Video.Resolutions = []string{"480P"}
	profile.Video.DefaultResolution = "480P"
	profile.Video.GenerateAudio = VideoBooleanConfig{Supported: true, Default: true}
	alt := model.ChannelModel{
		ID: "alt-cm", ChannelID: params.ChannelID, ModelKey: "alt-model", DisplayName: "Alt Model",
		Capability: "video", Protocol: model.ChannelInterfaceMiniMaxVideo, Enabled: true,
		CapabilityConfigJSON: mustEncodeModelCapabilityConfig(t, profile),
	}
	if err := db.Create(&alt).Error; err != nil {
		t.Fatal(err)
	}
	tier := model.ChannelModelPriceTier{
		ID: "alt-tier", ChannelModelID: alt.ID, SelectorKey: "{}", SelectorJSON: "{}",
		BillingMode: "fixed_request", UnitPriceMicrocredits: 5 * CreditScale, PriceConfigured: true, Enabled: true,
	}
	if err := db.Create(&tier).Error; err != nil {
		t.Fatal(err)
	}
	sb := VideoReplicationStoryboard{Shots: []VideoReplicationShot{
		{ID: "seg-1", Index: 0, DurationSec: 8, Prompt: "第一段"},
		{ID: "seg-2", Index: 1, DurationSec: 8, Prompt: "第二段"},
	}}
	sbJSON, _ := json.Marshal(sb)
	params.ViralSource = "parent"
	params.ReferenceMode = "reference"
	pJSON, _ := json.Marshal(params)
	now := time.Now()
	plan := VideoReplicationPlan{Strategy: VideoReplicationStrategySegmented, Continuity: viralContinuityIndependent, TargetSeconds: 16, TaskCount: 2, UsesFFmpegCompose: true, StoryboardRevision: 1, ConfirmedAt: now, Segments: []VideoReplicationPlanSegment{{ShotID: "seg-1", Seconds: 8}, {ShotID: "seg-2", Seconds: 8}}}
	proj := &model.VideoReplicationProject{
		ID: newID(), UserID: "user", Title: "跨模型单段重试", Status: model.VideoReplicationStatusCompleted,
		ParametersJSON: string(pJSON), StoryboardJSON: string(sbJSON), StoryboardRevision: 1, PlanConfirmedAt: &now,
	}
	plan.MediaDigest = videoReplicationMediaDigest(nil)
	plan.Digest = videoReplicationDigest(proj)
	planJSON, _ := json.Marshal(plan)
	proj.PlanJSON = string(planJSON)
	if err := s.repo.CreateVideoReplicationProject(proj); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.VideoReplicationOutput{ID: "out-1", ProjectID: proj.ID, UserID: "user", IdempotencyKey: "k1", Status: "succeeded", ResourceID: "viral-billing-product"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.VideoReplicationShotRun{ID: "run-1", ProjectID: proj.ID, UserID: "user", ShotID: "seg-1", IdempotencyKey: "k-run-1", Version: 1, Status: model.VideoReplicationRunSucceeded, Selected: true, OutputResourceID: "viral-billing-product"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.VideoReplicationShotRun{ID: "run-2", ProjectID: proj.ID, UserID: "user", ShotID: "seg-2", IdempotencyKey: "k-run-2", Version: 1, Status: model.VideoReplicationRunSucceeded, Selected: true, OutputResourceID: "viral-billing-product"}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.retryViralSegment(proj, ViralSegmentRetry{
		ShotID: "seg-2", AttemptID: "alt-seg2-1", Prompt: "用备选模型重做第二段", AllowCompleted: true,
		Model: "alt-model", ChannelID: params.ChannelID,
	}); err != nil {
		t.Fatalf("segment model override retry failed: %v", err)
	}
	var run1 model.VideoReplicationShotRun
	if err := db.First(&run1, "id = ?", "run-1").Error; err != nil || !run1.Selected {
		t.Fatalf("unrelated segment 1 was deselected: %+v %v", run1, err)
	}
	var newRun model.VideoReplicationShotRun
	if err := db.Where("project_id = ? AND shot_id = ? AND id <> ?", proj.ID, "seg-2", "run-2").First(&newRun).Error; err != nil {
		t.Fatalf("expected new shot run for seg-2: %v", err)
	}
	if !strings.Contains(newRun.ParametersJSON, `"model":"alt-model"`) || !strings.Contains(newRun.ParametersJSON, `"seconds":10`) {
		t.Fatalf("new run did not use override model and adapted duration: %s", newRun.ParametersJSON)
	}
}

func TestStitchViralVideosCreatesNormalizedTimelineTask(t *testing.T) {
	s, db, _, _ := creationTestService(t)
	for _, r := range []model.Resource{
		{ID: "clip-a", UserID: "user", Kind: "video", MimeType: "video/mp4", Status: model.ResourceStatusReady, Width: 720, Height: 1280, DurationMs: 5000},
		{ID: "clip-b", UserID: "user", Kind: "video", MimeType: "video/mp4", Status: model.ResourceStatusReady, Width: 1080, Height: 1920, DurationMs: 6000},
	} {
		if err := db.Create(&r).Error; err != nil {
			t.Fatal(err)
		}
	}
	task, err := s.StitchViralVideos("user", VideoStitchInput{
		Clips:      []VideoStitchClipInput{{ResourceID: "clip-a"}, {ResourceID: "clip-b"}},
		Ratio:      "9:16",
		Resolution: "720p",
		Transition: "fade",
	})
	if err != nil {
		t.Fatalf("stitch failed: %v", err)
	}
	if task == nil || task.Type != model.TaskTypeTimelineRender {
		t.Fatalf("expected timeline render task, got %+v", task)
	}
	var storedTask model.Task
	if err := db.First(&storedTask, "id = ?", task.ID).Error; err != nil {
		t.Fatal(err)
	}
	var input timelineRenderInput
	if err := json.Unmarshal([]byte(storedTask.InputJSON), &input); err != nil {
		t.Fatal(err)
	}
	if input.Timeline.DurationMs != 11000 || len(input.Timeline.Clips) != 2 || input.Timeline.Clips[1].StartMs != 5000 {
		t.Fatalf("unexpected stitch timeline: %+v", input.Timeline)
	}
	plan := buildRenderPlan(input.Timeline)
	plan.Segments[0].Source = &renderSource{ResourceID: "clip-a", Path: "a.mp4", HasAudio: true, Width: 720, Height: 1280}
	plan.Segments[1].Source = &renderSource{ResourceID: "clip-b", Path: "b.mp4", HasAudio: false, Width: 1080, Height: 1920}
	args := buildRenderFFmpegArgs(plan, "out.mp4")
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "anullsrc") || !strings.Contains(joined, "afade=") {
		t.Fatalf("expected anullsrc and afade normalization for mixed audio/silent clips: %s", joined)
	}
}
