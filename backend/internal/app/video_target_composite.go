package app

import (
	"context"
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"time"

	"yingce/backend/internal/model"
)

func buildTargetCompositeFilter(width, height int, fps float64) (int, int, string) {
	w, h := max(2, width/2*2), max(2, height/2*2)
	minDim := min(w, h)
	dilateRadius := max(3, min(14, minDim/80))
	featherSigma := math.Max(2.0, math.Min(10.0, float64(minDim)/110.0))
	fit := fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2", w, h, w, h)
	// Merge in full-resolution planar RGB (gbrp) so all three color planes receive the exact feathered alpha mask
	// (preventing gray->yuv420p U=128/V=128 50% full-frame chroma bleed) with adaptive silhouette dilation + Gaussian feathering.
	maskChain := fmt.Sprintf(
		"setpts=PTS-STARTPTS,%s,fps=%.6f,tpad=stop_mode=clone:stop_duration=0.6,format=gray,lut=y='if(gt(val,127),255,0)',boxblur=lr=%d:lp=1,lut=y='if(gt(val,24),255,0)',gblur=sigma=%.2f,format=gbrp",
		fit, fps, dilateRadius, featherSigma,
	)
	filter := fmt.Sprintf(
		"[0:v]setpts=PTS-STARTPTS,%s,fps=%.6f,tpad=stop_mode=clone:stop_duration=0.6,format=gbrp[base];"+
			"[1:v]setpts=PTS-STARTPTS,%s,fps=%.6f,tpad=stop_mode=clone:stop_duration=1.6,format=gbrp[edit];"+
			"[2:v]%s[mask];"+
			"[base][edit][mask]maskedmerge,format=yuv420p[out]",
		fit, fps, fit, fps, maskChain,
	)
	return w, h, filter
}

// Composite the generated subject through the real segmentation mask. A prompt
// alone cannot guarantee that unselected people and products remain unchanged.
func (s *Service) compositeVideoTarget(ctx context.Context, userID string, output model.VideoReplicationOutput) (string, error) {
	project, err := s.repo.VideoReplicationProject(userID, output.ProjectID)
	if err != nil {
		return "", err
	}
	params := videoReplicationParameters(project)
	track, err := s.requireVideoTargetTracking(project, params)
	if err != nil {
		return "", err
	}
	if track == nil {
		return output.ResourceID, nil
	}
	identity := "target-composite:" + output.ID + ":" + output.ResourceID + ":" + track.ID
	var result string
	err = s.withVideoReplicationResourceFileContext(ctx, userID, output.ResourceID, videoReplicationMaxVideoBytes*4, func(_ *model.Resource, generated string) error {
		probe, err := probeVideoReplicationFile(ctx, generated)
		if err != nil {
			return err
		}
		duration := track.EndMs - track.StartMs
		// Video models emit integer-second clips (often rounded up to the next second or discrete duration step);
		// allow natural tail extension (trimmed by -t) and up to 1.5s short tail (covered by tpad).
		if delta := probe.DurationMs - duration; delta < -1500 || delta > 6000 {
			return BadAuthRequest("生成视频与原片时长不一致，无法准确应用目标蒙版，请重新生成")
		}
		return s.withVideoReplicationResourceFileContext(ctx, userID, track.ResourceID, videoReplicationMaxVideoBytes, func(_ *model.Resource, source string) error {
			return s.withVideoReplicationResourceFileContext(ctx, userID, track.MaskResourceID, videoReplicationMaxVideoBytes, func(_ *model.Resource, mask string) error {
				bin, err := renderFfmpegBinary()
				if err != nil {
					return err
				}
				path := filepath.Join(filepath.Dir(generated), "precise-composite.mp4")
				w, h, filter := buildTargetCompositeFilter(probe.Width, probe.Height, track.FPS)
				args := []string{"-y", "-v", "error", "-ss", fmt.Sprintf("%.3f", float64(track.StartMs)/1000), "-i", source, "-i", generated, "-i", mask, "-filter_complex_threads", "1", "-filter_complex", filter, "-map", "[out]"}
				board := videoReplicationStoryboard(project)
				voiceAdapted := (board != nil && board.VoiceAdapted) || videoReplicationAdaptVoice(project.VideoType, params, project.Prompt)
				switch {
				case params.AudioMode == "mute":
					args = append(args, "-an")
				case params.AudioMode == "keep" && (!voiceAdapted || !probe.HasAudio):
					args = append(args, "-map", "0:a?")
				default:
					args = append(args, "-map", "1:a?")
				}
				args = append(args, "-t", fmt.Sprintf("%.3f", float64(duration)/1000), "-c:v", "libx264", "-preset", "fast", "-crf", "17", "-threads", "2", "-c:a", "aac", "-movflags", "+faststart", path)
				processCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
				defer cancel()
				if err = exec.CommandContext(processCtx, bin, args...).Run(); err != nil {
					return fmt.Errorf("目标蒙版合成失败: %w", err)
				}
				resource, err := s.saveVideoReplicationFile(userID, path, "精准替换.mp4", "video", w, h, duration, identity)
				if err != nil {
					return err
				}
				result = resource.ID
				return nil
			})
		})
	})
	return result, err
}
