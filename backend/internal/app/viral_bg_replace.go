package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"yingce/backend/internal/model"
)

// realClipBgReplaceSlots bounds concurrent background-replacement jobs so
// CPU-side SAM 2.1 + FFmpeg compositing cannot starve live API/worker memory.
var realClipBgReplaceSlots = make(chan struct{}, 1)

// bgReplaceEngineHooks allow deterministic unit testing of the dual-engine
// orchestration and strict no-raw-background fallback without paid network calls.
type bgReplaceEngineHooks struct {
	briaReplace   func(ctx context.Context, userID, clipResID, bgResID, outDir string, targetW, targetH int, durationMs int64) (string, error)
	samComposite  func(ctx context.Context, userID, clipPath, bgPath, outDir string, fgBox *VideoReplicationRegion, targetW, targetH int, durationMs int64) (string, error)
	verifyReplace func(ctx context.Context, userID, origClipPath, bgPath, replacedClipPath string, excludedEnvs []string) (bool, string, error)
	genBgPlate    func(ctx context.Context, userID, sceneDesc, ratio string) (string, error)
	fallbackAI    func(project *model.VideoReplicationProject, plan *VideoReplicationPlan, material *viralMaterial, t viralTarget, key, traceID string) (bool, string, error)
}

var testBgReplaceHooks *bgReplaceEngineHooks

// findReusableRefOpClip looks up a reusable ReferenceOperationClip matching refClipID.
func findReusableRefOpClip(facts *ProductFactProfile, refClipID string) (ReferenceOperationClip, bool) {
	if facts == nil || strings.TrimSpace(refClipID) == "" {
		return ReferenceOperationClip{}, false
	}
	for _, clip := range facts.ReferenceOpClips {
		if clip.ID == refClipID && clip.Reusable && clip.EndSec-clip.StartSec >= 0.8 {
			return clip, true
		}
	}
	return ReferenceOperationClip{}, false
}

// resolveSceneImageResource returns a user-uploaded or generated 【场景】 asset matching sceneName if available.
func resolveSceneImageResource(sceneName string, materials []ViralMaterialAnalysis, assets []model.VideoReplicationAsset) string {
	sceneName = strings.TrimSpace(sceneName)
	if sceneName == "" {
		return ""
	}
	for _, m := range materials {
		if strings.HasPrefix(m.Description, "【场景】") && strings.Contains(m.Description, sceneName) {
			return m.ResourceID
		}
	}
	for _, a := range assets {
		if a.Category == model.VideoReplicationAssetBackgroundImage && strings.Contains(a.Name, sceneName) {
			return a.ResourceID
		}
	}
	return ""
}

// buildViralHybridShots enriches generated VideoReplicationShot entries with hybrid
// productionMode, sceneName, allowRefVideo, chainFromPrev (same-scene only!), and
// real-operation clip metadata derived from script.Shots and ProductFactProfile.
func buildViralHybridShots(
	script ViralScript,
	inputs *ViralScriptInputs,
	segments []ViralGenerateSegment,
	shots []VideoReplicationShot,
	refVideos []model.VideoReplicationAsset,
	materials []ViralMaterialAnalysis,
	assets []model.VideoReplicationAsset,
) []VideoReplicationShot {
	if len(shots) == 0 {
		return shots
	}
	var facts *ProductFactProfile
	if inputs != nil {
		facts = inputs.ProductFacts
	}
	primaryRefVideo := ""
	if len(refVideos) > 0 {
		primaryRefVideo = refVideos[0].ResourceID
	}
	prevScene := ""
	for i := range shots {
		if i >= len(segments) {
			break
		}
		seg := segments[i]
		var spanShots []ViralScriptShot
		for _, sh := range script.Shots {
			if sh.End > float64(seg.Start) && sh.Start < float64(seg.End) {
				spanShots = append(spanShots, sh)
			}
		}
		sceneName := ""
		mode := ProductionModeAIOriginal
		var matchedClip *ReferenceOperationClip
		hasProduct := false
		for _, sh := range spanShots {
			if sceneName == "" && strings.TrimSpace(sh.SceneName) != "" {
				sceneName = strings.TrimSpace(sh.SceneName)
			}
			if viralShotMentionsPrimaryProduct(sh) || sh.OperationSpec != nil {
				hasProduct = true
			}
			if sh.ProductionMode == ProductionModeRealClipBgReplace && matchedClip == nil && primaryRefVideo != "" {
				if clip, ok := findReusableRefOpClip(facts, sh.RefClipID); ok {
					cp := clip
					matchedClip = &cp
				}
			}
			if sh.ProductionMode == ProductionModeReferenceDriven && mode == ProductionModeAIOriginal {
				mode = ProductionModeReferenceDriven
			}
		}
		// Only authorize a dedicated real_clip_bg_replace segment when the segment
		// itself is tightly aligned to a real operation clip (never replacing a 15s
		// multi-scene drama segment with a 3s clip!).
		segDur := float64(max(1, seg.End-seg.Start))
		if matchedClip != nil {
			clipDur := matchedClip.EndSec - matchedClip.StartSec
			if clipDur >= segDur*0.55 && len(spanShots) <= 2 && primaryRefVideo != "" {
				mode = ProductionModeRealClipBgReplace
				shots[i].RefClipID = matchedClip.ID
				shots[i].RefVideoResourceID = primaryRefVideo
				shots[i].RefClipStartMs = int64(math.Round(matchedClip.StartSec * 1000))
				shots[i].RefClipEndMs = int64(math.Round(matchedClip.EndSec * 1000))
				shots[i].RefForegroundBox = matchedClip.ForegroundBox
			} else {
				// Clip is shorter than this multi-shot AI segment; guide with clean product refs instead.
				mode = ProductionModeReferenceDriven
			}
		} else if mode == ProductionModeAIOriginal && hasProduct {
			mode = ProductionModeReferenceDriven
		}
		shots[i].ProductionMode = mode
		shots[i].SceneName = sceneName
		shots[i].TargetSceneDesc = sceneName
		if sceneName != "" {
			shots[i].TargetSceneImageID = resolveSceneImageResource(sceneName, materials, assets)
		}
		// Critical anti-background-leak rule:
		// NEVER pass raw reference_video to ai_original segments!
		// Even for reference_driven, only allow when the clip explicitly needs motion guidance
		// and does not risk overriding a brand new scene.
		shots[i].AllowRefVideo = mode == ProductionModeReferenceDriven && primaryRefVideo != "" && matchedClip != nil
		// Critical cross-scene tail-frame rule:
		// Only chain tail_frame from previous segment when BOTH segments share the same story scene!
		if i > 0 {
			if sceneName != "" && prevScene != "" {
				shots[i].ChainFromPrev = sceneName == prevScene
			} else if sceneName == "" && prevScene == "" {
				shots[i].ChainFromPrev = true
			} else {
				shots[i].ChainFromPrev = false
			}
		}
		prevScene = sceneName
	}
	return shots
}

// buildViralHybridSegments partitions script.Shots around any standalone
// real_clip_bg_replace shots when surrounding AI spans fit the model's allowed
// durations cleanly. When partitioning cannot match allowed durations, it falls
// back gracefully to the existing AI segments enriched via buildViralHybridShots.
func buildViralHybridSegments(
	script ViralScript,
	inputs *ViralScriptInputs,
	allowed []int,
	target int,
	fallbackSegments []ViralGenerateSegment,
	refVideos []model.VideoReplicationAsset,
	materials []ViralMaterialAnalysis,
	assets []model.VideoReplicationAsset,
) ([]ViralGenerateSegment, []VideoReplicationShot) {
	if len(refVideos) == 0 || inputs == nil || inputs.ProductFacts == nil || len(inputs.ProductFacts.ReferenceOpClips) == 0 {
		shots := make([]VideoReplicationShot, len(fallbackSegments))
		start := 0
		for i, seg := range fallbackSegments {
			end := min(start+seg.Seconds, target)
			shots[i] = VideoReplicationShot{ID: fmt.Sprintf("seg-%d", i+1), Index: i, DurationSec: seg.Seconds, Title: fmt.Sprintf("片段 %d", i+1), Prompt: seg.Prompt}
			start = end
		}
		return fallbackSegments, buildViralHybridShots(script, inputs, fallbackSegments, shots, refVideos, materials, assets)
	}
	// Check if there are any reusable real_clip_bg_replace script shots.
	type rawSpan struct {
		start, end int
		real       bool
		clip       ReferenceOperationClip
		scene      string
	}
	var spans []rawSpan
	hasReal := false
	for _, sh := range script.Shots {
		sInt := int(math.Floor(sh.Start))
		eInt := int(math.Ceil(sh.End))
		if eInt <= sInt {
			continue
		}
		if sh.ProductionMode == ProductionModeRealClipBgReplace {
			if clip, ok := findReusableRefOpClip(inputs.ProductFacts, sh.RefClipID); ok {
				hasReal = true
				spans = append(spans, rawSpan{start: sInt, end: eInt, real: true, clip: clip, scene: strings.TrimSpace(sh.SceneName)})
				continue
			}
		}
		if len(spans) > 0 && !spans[len(spans)-1].real && spans[len(spans)-1].end == sInt {
			spans[len(spans)-1].end = eInt
		} else {
			spans = append(spans, rawSpan{start: sInt, end: eInt, real: false, scene: strings.TrimSpace(sh.SceneName)})
		}
	}
	if !hasReal || len(spans) == 0 {
		shots := make([]VideoReplicationShot, len(fallbackSegments))
		for i, seg := range fallbackSegments {
			shots[i] = VideoReplicationShot{ID: fmt.Sprintf("seg-%d", i+1), Index: i, DurationSec: seg.Seconds, Title: fmt.Sprintf("片段 %d", i+1), Prompt: seg.Prompt}
		}
		return fallbackSegments, buildViralHybridShots(script, inputs, fallbackSegments, shots, refVideos, materials, assets)
	}
	var outSegs []ViralGenerateSegment
	var outShots []VideoReplicationShot
	cursor := 0
	for _, sp := range spans {
		if sp.start > cursor {
			cursor = sp.start
		}
		dur := sp.end - sp.start
		if dur <= 0 {
			continue
		}
		if sp.real {
			id := fmt.Sprintf("seg-%d", len(outSegs)+1)
			segPrompt := viralFittedScriptPrompt(script, inputs, sp.start, sp.end)
			outSegs = append(outSegs, ViralGenerateSegment{Seconds: dur, Start: sp.start, End: sp.end, Prompt: segPrompt})
			shot := VideoReplicationShot{
				ID: id, Index: len(outShots), DurationSec: dur, Title: fmt.Sprintf("片段 %d（实拍换背景）", len(outShots)+1),
				Prompt: segPrompt, ProductionMode: ProductionModeRealClipBgReplace,
				SceneName: sp.scene, TargetSceneDesc: sp.scene, RefClipID: sp.clip.ID,
				RefVideoResourceID: refVideos[0].ResourceID,
				RefClipStartMs:     int64(math.Round(sp.clip.StartSec * 1000)),
				RefClipEndMs:       int64(math.Round(sp.clip.EndSec * 1000)),
				RefForegroundBox:   sp.clip.ForegroundBox,
				TargetSceneImageID: resolveSceneImageResource(sp.scene, materials, assets),
				AllowRefVideo:      false,
				ChainFromPrev:      false,
			}
			outShots = append(outShots, shot)
			cursor = sp.end
			continue
		}
		subDurs := viralGenerationSegmentsWithDialogue(dur, allowed, nil)
		if len(subDurs) == 0 {
			// Cannot partition surrounding AI span with model's allowed durations -> fall back cleanly to original segments.
			shots := make([]VideoReplicationShot, len(fallbackSegments))
			for i, seg := range fallbackSegments {
				shots[i] = VideoReplicationShot{ID: fmt.Sprintf("seg-%d", i+1), Index: i, DurationSec: seg.Seconds, Title: fmt.Sprintf("片段 %d", i+1), Prompt: seg.Prompt}
			}
			return fallbackSegments, buildViralHybridShots(script, inputs, fallbackSegments, shots, refVideos, materials, assets)
		}
		subStart := sp.start
		for _, d := range subDurs {
			subEnd := min(subStart+d, sp.end)
			id := fmt.Sprintf("seg-%d", len(outSegs)+1)
			segPrompt := viralFittedScriptPrompt(script, inputs, subStart, subEnd)
			outSegs = append(outSegs, ViralGenerateSegment{Seconds: d, Start: subStart, End: subEnd, Prompt: segPrompt})
			outShots = append(outShots, VideoReplicationShot{ID: id, Index: len(outShots), DurationSec: d, Title: fmt.Sprintf("片段 %d", len(outShots)+1), Prompt: segPrompt})
			subStart = subEnd
		}
		cursor = sp.end
	}
	if cursor < target || len(outSegs) == 0 {
		shots := make([]VideoReplicationShot, len(fallbackSegments))
		for i, seg := range fallbackSegments {
			shots[i] = VideoReplicationShot{ID: fmt.Sprintf("seg-%d", i+1), Index: i, DurationSec: seg.Seconds, Title: fmt.Sprintf("片段 %d", i+1), Prompt: seg.Prompt}
		}
		return fallbackSegments, buildViralHybridShots(script, inputs, fallbackSegments, shots, refVideos, materials, assets)
	}
	return outSegs, buildViralHybridShots(script, inputs, outSegs, outShots, refVideos, materials, assets)
}

func (s *Service) submitRealClipBgReplaceTarget(
	project *model.VideoReplicationProject,
	plan *VideoReplicationPlan,
	material *viralMaterial,
	t viralTarget,
	key, traceID string,
) (bool, string, error) {
	userID, projectID := project.UserID, project.ID
	runParams, _ := json.Marshal(videoReplicationRunParameters{
		Seconds: t.seconds, Ratio: material.params.Ratio, Resolution: material.params.Resolution,
		Model: "real_clip_bg_replace", ModelLabel: "实拍操作换背景", VideoType: "viral",
		Strategy: plan.Strategy, RetryPrompt: t.retryPrompt,
	})
	run := &model.VideoReplicationShotRun{
		ID: newID(), ProjectID: projectID, UserID: userID, ShotID: t.shotID,
		IdempotencyKey: key + ":" + t.shotID, Status: model.VideoReplicationRunRunning,
		Prompt: t.prompt, ParametersJSON: string(runParams),
	}
	created, err := s.repo.ReserveVideoReplicationRun(run)
	if err != nil || !created {
		return false, "", err
	}
	projCopy := *project
	planCopy := *plan
	matCopy := *material
	targetCopy := t
	runID := run.ID
	go func() {
		select {
		case realClipBgReplaceSlots <- struct{}{}:
			defer func() { <-realClipBgReplaceSlots }()
		case <-time.After(6 * time.Minute):
			s.handleBgReplaceFailureOrFallback(&projCopy, &planCopy, &matCopy, targetCopy, runID, key, traceID, fmt.Errorf("背景替换队列繁忙"))
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
		defer cancel()
		resID, err := s.executeRealClipBgReplace(ctx, &projCopy, &matCopy, targetCopy.storyboardShot, runID)
		if err != nil {
			slog.Warn("real clip bg replace failed, enforcing strict no-raw-bg fallback", "projectId", projectID, "shotId", targetCopy.shotID, "error", err)
			s.handleBgReplaceFailureOrFallback(&projCopy, &planCopy, &matCopy, targetCopy, runID, key, traceID, err)
			return
		}
		_ = s.repo.UpdateVideoReplicationRun(runID, map[string]any{
			"status":             model.VideoReplicationRunSucceeded,
			"output_resource_id": resID,
			"selected":           true,
			"error":              "",
		})
		select {
		case s.videoReplicationSyncWake <- struct{}{}:
		default:
		}
	}()
	return true, "", nil
}

// handleBgReplaceFailureOrFallback enforces the strict rule: NEVER use the raw
// unreplaced reference background! Instead cleanly fall back this shot to
// reference_driven AI generation without attaching the raw reference video.
func (s *Service) handleBgReplaceFailureOrFallback(
	project *model.VideoReplicationProject,
	plan *VideoReplicationPlan,
	material *viralMaterial,
	t viralTarget,
	failedRunID, key, traceID string,
	cause error,
) {
	_ = s.repo.UpdateVideoReplicationRun(failedRunID, map[string]any{
		"status": model.VideoReplicationRunFailed,
		"error":  clipText("实拍换背景未通过，已禁止使用原背景并尝试切换参考驱动重拍："+cause.Error(), 400),
	})
	fallbackTarget := t
	fallbackTarget.storyboardShot.ProductionMode = ProductionModeReferenceDriven
	fallbackTarget.storyboardShot.AllowRefVideo = false
	fallbackTarget.allowRefVideo = false
	fallbackTarget.chainFromPrev = false
	fallbackTarget.tail = nil
	if testBgReplaceHooks != nil && testBgReplaceHooks.fallbackAI != nil {
		_, _, _ = testBgReplaceHooks.fallbackAI(project, plan, material, fallbackTarget, key+"-aifb", traceID)
		return
	}
	_, failure, err := s.submitViralTarget(project, plan, material, fallbackTarget, key+"-aifb", traceID)
	if err != nil || failure != "" {
		slog.Warn("real clip bg replace AI fallback submit failed", "projectId", project.ID, "shotId", t.shotID, "failure", failure, "error", err)
	}
}

func (s *Service) executeRealClipBgReplace(ctx context.Context, project *model.VideoReplicationProject, material *viralMaterial, shot VideoReplicationShot, runID string) (string, error) {
	userID := project.UserID
	params := material.params
	targetW, targetH := videoReplicationCanvasSize(params.Ratio, params.Resolution)
	var excludedEnvs []string
	if params.ViralReviewPlan != nil && params.ViralReviewPlan.Inputs != nil && params.ViralReviewPlan.Inputs.ProductFacts != nil {
		excludedEnvs = params.ViralReviewPlan.Inputs.ProductFacts.ExcludedRawEnvs
	}
	workDir, err := os.MkdirTemp("", "yingce-bg-replace-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(workDir)

	var clipPath, clipResID string
	var clipDurMs int64
	err = s.withVideoReplicationResourceFileContext(ctx, userID, shot.RefVideoResourceID, videoReplicationMaxVideoBytes, func(_ *model.Resource, srcPath string) error {
		bin, e := renderFfmpegBinary()
		if e != nil {
			return e
		}
		startMs := max(int64(0), shot.RefClipStartMs)
		endMs := shot.RefClipEndMs
		if endMs <= startMs {
			return fmt.Errorf("实拍操作片段时间范围无效")
		}
		trimmed, e := trimVideoReplicationFile(ctx, bin, srcPath, startMs, endMs)
		if e != nil {
			return fmt.Errorf("截取实拍操作片段失败: %w", e)
		}
		probe, e := probeVideoReplicationFile(ctx, trimmed)
		if e != nil {
			return e
		}
		clipDurMs = probe.DurationMs
		// Normalize resolution/aspect ratio & strip original audio speech (retain subtle mechanical foley only if present).
		normPath := filepath.Join(workDir, "op-norm.mp4")
		vf := fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d", targetW, targetH, targetW, targetH)
		args := []string{"-y", "-v", "error", "-i", trimmed, "-vf", vf, "-c:v", "libx264", "-preset", "fast", "-crf", "18", "-pix_fmt", "yuv420p", "-an", normPath}
		if runErr := exec.CommandContext(ctx, bin, args...).Run(); runErr != nil {
			return fmt.Errorf("归一化实拍片段失败: %w", runErr)
		}
		clipPath = normPath
		saved, e := s.saveVideoReplicationFile(userID, normPath, "实拍操作源片段.mp4", "video", targetW, targetH, clipDurMs, "bgrep-src:"+runID)
		if e != nil {
			return e
		}
		clipResID = saved.ID
		return nil
	})
	if err != nil {
		return "", err
	}

	// Step B: Resolve or auto-generate a clean story background plate (zero product, zero hands).
	bgResID := shot.TargetSceneImageID
	if bgResID == "" {
		sceneDesc := firstNonEmpty(strings.TrimSpace(shot.TargetSceneDesc), strings.TrimSpace(shot.SceneName), "简洁自然现代室内桌面环境")
		if testBgReplaceHooks != nil && testBgReplaceHooks.genBgPlate != nil {
			bgResID, err = testBgReplaceHooks.genBgPlate(ctx, userID, sceneDesc, params.Ratio)
		} else {
			bgResID, err = s.generateStoryBackgroundPlate(ctx, userID, project.ID, sceneDesc, params.Ratio, excludedEnvs, runID)
		}
		if err != nil || bgResID == "" {
			return "", fmt.Errorf("生成目标场景底图失败: %v", err)
		}
	}
	var bgPath string
	err = s.withVideoReplicationResourceFileContext(ctx, userID, bgResID, 32<<20, func(_ *model.Resource, p string) error {
		dst := filepath.Join(workDir, "bg-plate.png")
		data, rErr := os.ReadFile(p)
		if rErr != nil {
			return rErr
		}
		if wErr := os.WriteFile(dst, data, 0600); wErr != nil {
			return wErr
		}
		bgPath = dst
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("读取目标场景底图失败: %w", err)
	}

	// Helper to verify replaced clip before accepting it.
	verify := func(replacedPath string) (bool, string) {
		if testBgReplaceHooks != nil && testBgReplaceHooks.verifyReplace != nil {
			ok, reason, vErr := testBgReplaceHooks.verifyReplace(ctx, userID, clipPath, bgPath, replacedPath, excludedEnvs)
			if vErr != nil {
				return false, vErr.Error()
			}
			return ok, reason
		}
		ok, reason, vErr := s.verifyBackgroundReplacedClip(ctx, userID, project.ID, clipPath, bgPath, replacedPath, excludedEnvs)
		if vErr != nil {
			return false, vErr.Error()
		}
		return ok, reason
	}

	// Step C Engine 1: Bria Official /v2/video/edit/replace_background
	var engineErrors []string
	var replacedPath string
	if testBgReplaceHooks != nil && testBgReplaceHooks.briaReplace != nil {
		if outPath, bErr := testBgReplaceHooks.briaReplace(ctx, userID, clipResID, bgResID, workDir, targetW, targetH, clipDurMs); bErr == nil && outPath != "" {
			if ok, reason := verify(outPath); ok {
				replacedPath = outPath
			} else {
				engineErrors = append(engineErrors, "Bria审核未通过："+reason)
			}
		} else if bErr != nil {
			engineErrors = append(engineErrors, "Bria失败："+bErr.Error())
		}
	} else if outPath, bErr := s.runBriaVideoReplaceBackground(ctx, userID, clipResID, bgResID, workDir); bErr == nil && outPath != "" {
		if ok, reason := verify(outPath); ok {
			replacedPath = outPath
		} else {
			engineErrors = append(engineErrors, "Bria审核未通过："+reason)
		}
	} else if bErr != nil {
		engineErrors = append(engineErrors, "Bria不可用："+bErr.Error())
	}

	// Step C Engine 2: Local SAM 2.1 + FFmpeg harmonized foreground/background compositor
	if replacedPath == "" {
		if testBgReplaceHooks != nil && testBgReplaceHooks.samComposite != nil {
			if outPath, sErr := testBgReplaceHooks.samComposite(ctx, userID, clipPath, bgPath, workDir, shot.RefForegroundBox, targetW, targetH, clipDurMs); sErr == nil && outPath != "" {
				if ok, reason := verify(outPath); ok {
					replacedPath = outPath
				} else {
					engineErrors = append(engineErrors, "SAM+FFmpeg审核未通过："+reason)
				}
			} else if sErr != nil {
				engineErrors = append(engineErrors, "SAM+FFmpeg失败："+sErr.Error())
			}
		} else if outPath, sErr := s.runSAMFFmpegBgReplace(ctx, userID, project.ID, clipPath, clipResID, bgPath, workDir, shot.RefForegroundBox, targetW, targetH, clipDurMs); sErr == nil && outPath != "" {
			if ok, reason := verify(outPath); ok {
				replacedPath = outPath
			} else {
				engineErrors = append(engineErrors, "SAM+FFmpeg审核未通过："+reason)
			}
		} else if sErr != nil {
			engineErrors = append(engineErrors, "SAM+FFmpeg不可用："+sErr.Error())
		}
	}

	if replacedPath == "" {
		return "", fmt.Errorf("双引擎背景替换均未通过（%s）", strings.Join(engineErrors, "；"))
	}

	// Fit duration cleanly to shot.DurationSec using FFmpeg (no abrupt truncation before action finishes).
	bin, err := renderFfmpegBinary()
	if err != nil {
		return "", err
	}
	finalPath := filepath.Join(workDir, "final-replaced.mp4")
	targetDurSec := float64(max(1, shot.DurationSec))
	fitArgs := []string{"-y", "-v", "error", "-i", replacedPath, "-vf", fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,tpad=stop_mode=clone:stop_duration=2", targetW, targetH, targetW, targetH), "-t", fmt.Sprintf("%.3f", targetDurSec), "-c:v", "libx264", "-preset", "fast", "-crf", "17", "-pix_fmt", "yuv420p", "-an", "-movflags", "+faststart", finalPath}
	if err := exec.CommandContext(ctx, bin, fitArgs...).Run(); err != nil {
		return "", fmt.Errorf("封装实拍换背景片段失败: %w", err)
	}
	saved, err := s.saveVideoReplicationFile(userID, finalPath, "实拍换背景片段.mp4", "video", targetW, targetH, int64(math.Round(targetDurSec*1000)), "bgrep-out:"+runID)
	if err != nil {
		return "", err
	}
	return saved.ID, nil
}

func (s *Service) findEnabledBriaVideoReplaceBgConfig() (providerConfig, bool) {
	if s.repo == nil || strings.TrimSpace(os.Getenv("CANVAS_PUBLIC_BASE_URL")) == "" {
		return providerConfig{}, false
	}
	items, err := s.repo.EnabledChannelModelsByCapability("video")
	if err != nil {
		return providerConfig{}, false
	}
	for _, item := range items {
		if string(item.Protocol) != "bria-v2-video-edit-replace-background" && string(item.Protocol) != "bria-video-replace-background" {
			continue
		}
		cfg, err := s.resolveProviderConfig(providerConfig{
			ChannelID:     item.ChannelID,
			Model:         firstNonEmpty(item.ProviderModelKey, item.ModelKey),
			InterfaceType: string(item.Protocol),
		}, nil)
		if err != nil {
			continue
		}
		return cfg, true
	}
	return providerConfig{}, false
}

func (s *Service) runBriaVideoReplaceBackground(ctx context.Context, userID, clipResID, bgResID, workDir string) (string, error) {
	cfg, ok := s.findEnabledBriaVideoReplaceBgConfig()
	if !ok {
		return "", fmt.Errorf("未配置可用的 Bria 视频换背景渠道或公网地址")
	}
	clipRes, err := s.repo.ResourceForUser(userID, clipResID)
	if err != nil {
		return "", err
	}
	bgRes, err := s.repo.ResourceForUser(userID, bgResID)
	if err != nil {
		return "", err
	}
	clipURL, err := s.providerResourceURL(clipRes, time.Time{})
	if err != nil {
		return "", err
	}
	bgURL, err := s.providerResourceURL(bgRes, time.Time{})
	if err != nil {
		return "", err
	}
	res, err := runVideoTask(withProtocolRegistry(ctx, s.protocolRegistry()), canvasGenerationInput{
		Mode:            "video",
		Config:          cfg,
		Prompt:          "",
		ReferenceImages: []providerMedia{{URL: bgURL, MimeType: bgRes.MimeType}},
		ReferenceVideos: []providerMedia{{URL: clipURL, MimeType: clipRes.MimeType}},
	})
	if err != nil {
		return "", err
	}
	videoMap, _ := res["video"].(map[string]any)
	dURL := stringValue(videoMap["dataUrl"])
	if dURL == "" {
		return "", fmt.Errorf("Bria 未返回替换后的视频数据")
	}
	comma := strings.IndexByte(dURL, ',')
	if comma < 0 {
		return "", fmt.Errorf("Bria 返回的视频编码无效")
	}
	raw, err := base64.StdEncoding.DecodeString(dURL[comma+1:])
	if err != nil || len(raw) < 1024 {
		return "", fmt.Errorf("解码 Bria 视频失败")
	}
	outPath := filepath.Join(workDir, "bria-replaced.mp4")
	if err := os.WriteFile(outPath, raw, 0600); err != nil {
		return "", err
	}
	return outPath, nil
}

func (s *Service) generateStoryBackgroundPlate(ctx context.Context, userID, projectID, sceneDesc, ratio string, excludedEnvs []string, runID string) (string, error) {
	items, err := s.repo.EnabledChannelModelsByCapability("image")
	if err != nil || len(items) == 0 {
		return "", fmt.Errorf("无可用生图渠道用于生成目标场景底图")
	}
	var chosen model.ChannelModel
	for _, item := range items {
		if strings.HasPrefix(string(item.Protocol), "bria-") {
			continue
		}
		chosen = item
		if strings.Contains(strings.ToLower(item.ModelKey), "gpt-image") || strings.Contains(strings.ToLower(item.ModelKey), "nano-banana") {
			break
		}
	}
	if chosen.ID == "" {
		return "", fmt.Errorf("未找到支持场景底图生成的图片模型")
	}
	cfg, err := s.resolveProviderConfig(providerConfig{
		ChannelID:     chosen.ChannelID,
		Model:         firstNonEmpty(chosen.ProviderModelKey, chosen.ModelKey),
		InterfaceType: string(chosen.Protocol),
		Size:          firstNonEmpty(ratio, "9:16"),
	}, nil)
	if err != nil {
		return "", err
	}
	prompt := fmt.Sprintf("写实摄影空镜背景图，场景：%s。自然柔和环境光，前景留出干净承载平面（用于放置商品与手部实拍前景），浅景深微虚化，画面中严禁出现任何商品、玩具、人手、人物、Logo 或文字。", sceneDesc)
	if len(excludedEnvs) > 0 {
		prompt += " 严禁出现：" + strings.Join(excludedEnvs[:min(6, len(excludedEnvs))], "、") + "。"
	}
	res, err := runImageTask(withProtocolRegistry(ctx, s.protocolRegistry()), canvasGenerationInput{
		Mode:   "image",
		Config: cfg,
		Prompt: prompt,
	})
	if err != nil {
		return "", err
	}
	images, _ := res["images"].([]map[string]any)
	var dURL string
	if len(images) > 0 {
		dURL = stringValue(images[0]["dataUrl"])
	} else if rawList, ok := res["images"].([]any); ok && len(rawList) > 0 {
		if first, ok := rawList[0].(map[string]any); ok {
			dURL = stringValue(first["dataUrl"])
		}
	}
	comma := strings.IndexByte(dURL, ',')
	if comma < 0 {
		return "", fmt.Errorf("场景底图返回为空")
	}
	rawBytes, err := base64.StdEncoding.DecodeString(dURL[comma+1:])
	if err != nil || len(rawBytes) < 1024 {
		return "", fmt.Errorf("场景底图解码失败")
	}
	tmp, err := os.CreateTemp("", "yingce-bg-plate-*.png")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(rawBytes); err != nil {
		tmp.Close()
		return "", err
	}
	tmp.Close()
	saved, err := s.saveVideoReplicationFile(userID, tmpName, "换背景目标场景底图.png", "image", 0, 0, 0, "bgrep-plate:"+runID)
	if err != nil {
		return "", err
	}
	return saved.ID, nil
}

// buildHarmonizedBgCompositeFilter composites a masked real-operation foreground
// onto a clean story background plate with gentle lighting harmonization and a
// grounded soft contact shadow beneath the subject — keeping real product structure,
// color, hand contact, and motion trajectory 100% faithful.
func buildHarmonizedBgCompositeFilter(width, height int, fps float64) string {
	w, h := max(2, width/2*2), max(2, height/2*2)
	minDim := min(w, h)
	featherSigma := math.Max(1.4, math.Min(4.5, float64(minDim)/260.0))
	shadowOffset := max(4, min(14, h/90))
	fit := fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d", w, h, w, h)
	return fmt.Sprintf(
		"[0:v]setpts=PTS-STARTPTS,%s,fps=%.6f,format=gbrp[fg];"+
			"[1:v]%s,fps=%.6f,format=gbrp[bg0];"+
			"[2:v]setpts=PTS-STARTPTS,%s,fps=%.6f,format=gray,lut=y='if(gt(val,127),255,0)',gblur=sigma=%.2f,format=gray[alpha];"+
			"[alpha]split=2[alpha_fg][alpha_sh];"+
			"[alpha_sh]pad=iw:ih+%d:0:0:black,crop=iw:ih:0:%d,gblur=sigma=8,lut=y='val*0.26'[shadow_mask];"+
			"[bg0]split=2[bg_base][bg_dark0];"+
			"[bg_dark0]eq=brightness=-0.35:saturation=0.85,format=gbrp[bg_dark];"+
			"[bg_base][bg_dark][shadow_mask]maskedmerge,format=gbrp[bg_shadowed];"+
			"[bg_shadowed][fg][alpha_fg]maskedmerge,format=yuv420p[out]",
		fit, fps, fit, fps, fit, fps, featherSigma, shadowOffset, shadowOffset,
	)
}

func (s *Service) runSAMFFmpegBgReplace(
	ctx context.Context,
	userID, projectID, clipPath, clipResID, bgPath, workDir string,
	fgBox *VideoReplicationRegion,
	targetW, targetH int,
	clipDurMs int64,
) (string, error) {
	if targetWorkerURL() == "" {
		return "", fmt.Errorf("SAM 2.1 目标分割服务未启用")
	}
	if fgBox == nil {
		fgBox = &VideoReplicationRegion{X: 0.12, Y: 0.12, W: 0.76, H: 0.76}
	}
	probe, err := probeVideoReplicationFile(ctx, clipPath)
	if err != nil {
		return "", err
	}
	track := &VideoTargetTracking{
		VideoTargetTrackingInput: VideoTargetTrackingInput{
			ResourceID: clipResID,
			Kind:       "product",
			StartMs:    0,
			EndMs:      max(int64(1000), probe.DurationMs),
			Prompts:    []VideoTargetPrompt{{FrameMs: max(int64(0), probe.DurationMs/2), Box: fgBox}},
		},
		ID:           "bgrep-" + newID(),
		Status:       "running",
		Phase:        "preparing",
		Progress:     1,
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
		OwnerProcess: targetTrackingProcess,
	}
	if err := s.computeTargetTracking(ctx, userID, track); err != nil {
		return "", fmt.Errorf("SAM 2.1 前景分割失败: %w", err)
	}
	if track.MaskResourceID == "" {
		return "", fmt.Errorf("SAM 2.1 未返回有效前景蒙版")
	}
	var outPath string
	err = s.withVideoReplicationResourceFileContext(ctx, userID, track.MaskResourceID, videoReplicationMaxVideoBytes, func(_ *model.Resource, maskPath string) error {
		bin, e := renderFfmpegBinary()
		if e != nil {
			return e
		}
		outPath = filepath.Join(workDir, "sam-composited.mp4")
		fps := probe.FPS
		if fps <= 0 || fps > 60 {
			fps = 24
		}
		filter := buildHarmonizedBgCompositeFilter(targetW, targetH, fps)
		args := []string{
			"-y", "-v", "error",
			"-i", clipPath,
			"-loop", "1", "-i", bgPath,
			"-i", maskPath,
			"-filter_complex_threads", "1", "-filter_complex", filter,
			"-map", "[out]", "-an",
			"-t", fmt.Sprintf("%.3f", float64(max(int64(500), clipDurMs))/1000),
			"-c:v", "libx264", "-preset", "fast", "-crf", "17", "-threads", "2", "-movflags", "+faststart",
			outPath,
		}
		var stderr bytes.Buffer
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Stderr = &stderr
		if runErr := cmd.Run(); runErr != nil {
			return fmt.Errorf("FFmpeg 合成换背景失败: %s", videoReplicationClipRunes(stderr.String(), 200))
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return outPath, nil
}

func (s *Service) verifyBackgroundReplacedClip(ctx context.Context, userID, projectID, origClipPath, bgPath, replacedClipPath string, excludedEnvs []string) (bool, string, error) {
	cfg, err := s.videoReplicationTextConfig(userID, true)
	if err != nil || validateVideoReplicationVisionProtocol(cfg) != nil {
		return false, "无可用视觉审查模型核验换背景结果", nil
	}
	bin, err := renderFfmpegBinary()
	if err != nil {
		return false, err.Error(), nil
	}
	probe, err := probeVideoReplicationFile(ctx, replacedClipPath)
	if err != nil {
		return false, err.Error(), nil
	}
	dir, err := os.MkdirTemp("", "yingce-bg-verify-")
	if err != nil {
		return false, err.Error(), nil
	}
	defer os.RemoveAll(dir)
	extractDataURL := func(videoPath string, atMs int64, name string) (string, error) {
		out := filepath.Join(dir, name+".jpg")
		if e := extractVideoReplicationFrame(ctx, bin, videoPath, atMs, out); e != nil {
			return "", e
		}
		raw, e := os.ReadFile(out)
		if e != nil {
			return "", e
		}
		return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(raw), nil
	}
	origMid, err := extractDataURL(origClipPath, probe.DurationMs/2, "orig")
	if err != nil {
		return false, err.Error(), nil
	}
	bgRaw, err := os.ReadFile(bgPath)
	if err != nil {
		return false, err.Error(), nil
	}
	bgURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(bgRaw)
	repStart, err := extractDataURL(replacedClipPath, 150, "rep-start")
	if err != nil {
		return false, err.Error(), nil
	}
	repMid, err := extractDataURL(replacedClipPath, probe.DurationMs/2, "rep-mid")
	if err != nil {
		return false, err.Error(), nil
	}
	repEnd, err := extractDataURL(replacedClipPath, max(200, probe.DurationMs-200), "rep-end")
	if err != nil {
		return false, err.Error(), nil
	}
	var verdict struct {
		BackgroundReplaced bool   `json:"backgroundReplaced"`
		ProductIntact      bool   `json:"productIntact"`
		ResidualRawEnv     string `json:"residualRawEnv"`
		Reason             string `json:"reason"`
	}
	system := "你是背景替换质检员。第1张是原实拍帧（包含应被移除的原背景），第2张是目标新场景底图，第3/4/5张是替换后的首/中/尾帧。严格判断原背景是否已完全移除且商品结构/颜色/手部操作保持完整。只输出 JSON。"
	prompt := fmt.Sprintf("需排除的原环境关键词：%s。输出：{\"backgroundReplaced\":true/false,\"productIntact\":true/false,\"residualRawEnv\":\"若残留写具体物体，无残留留空\",\"reason\":\"简短结论\"}", strings.Join(excludedEnvs, "、"))
	cfg.TextThinkingLevel, cfg.TextOutputTokens = ThinkingLevelOff, 512
	if err := s.videoReplicationChatJSON(ctx, cfg, "bg_replace_verify", projectID, system, prompt, []string{origMid, bgURL, repStart, repMid, repEnd}, nil, &verdict); err != nil {
		return false, err.Error(), nil
	}
	if !verdict.BackgroundReplaced || !verdict.ProductIntact || strings.TrimSpace(verdict.ResidualRawEnv) != "" {
		return false, firstNonEmpty(verdict.ResidualRawEnv, verdict.Reason, "背景替换不完整或前景损坏"), nil
	}
	return true, "ok", nil
}
