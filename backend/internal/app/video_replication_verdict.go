package app

import (
	"encoding/json"
	"fmt"
	"strings"

	"yingce/backend/internal/model"
)

func replacementRequired(videoType string, p VideoReplicationParameters) bool {
	return p.Viral == nil && p.ViralSource == "" && (p.ReplaceMode != "" || p.Dance || (videoReplicationWorkspace(p) == "video" && len(videoReplicationTargets(videoType)) > 0))
}

func replacementCheckName(t string) string { return videoReplicationTargetLabel(t) + "替换复核" }

// Playable generated videos remain deliverable even when advisory visual or
// voice review checks report deviations or are skipped. Only corrupt/unreadable
// output files block delivery.
func replacementFailure(videoType string, p VideoReplicationParameters, q *VideoReplicationQuality) string {
	if !replacementRequired(videoType, p) {
		return ""
	}
	if hasReplicationFileIntegrityFailure(q) {
		for _, c := range q.Checks {
			if c.Name == "视频文件有效性" && c.Status == "fail" {
				return firstNonEmpty(c.Detail, "成片文件不可用，请重新生成")
			}
		}
		return "成片文件不可用，请重新生成"
	}
	return ""
}

// Never rewrite or resubmit an old job while serving a history request.
// Historical quality_failed outputs whose video file is playable are unblocked
// for viewing and download without mutating archived database records.
func applyReplicationVerdict(project *model.VideoReplicationProject, p VideoReplicationParameters, o *VideoReplicationOutputView, latest bool) {
	if o.Status != "succeeded" && o.Status != "quality_failed" {
		return
	}
	if reason := replacementFailure(project.VideoType, p, o.Quality); reason != "" {
		if o.Status == "succeeded" {
			o.Archived = true
			o.Status = "quality_failed"
			o.Error = videoReplicationClipRunes(reason, 500)
		}
		if o.Quality != nil {
			o.Quality.Passed = false
		}
		if latest && project.Status == model.VideoReplicationStatusCompleted {
			project.Status = model.VideoReplicationStatusFailed
			project.Stage = videoReplicationClipRunes("成片质量检查未通过："+o.Error, 200)
			project.Error = o.Error
		}
		return
	}
	if o.ResourceID != "" {
		if o.Quality != nil {
			sanitizeReplicationQualityForDelivery(o.Quality)
		}
		if o.Status == "quality_failed" {
			o.Status = "succeeded"
			o.Error = ""
		}
		if latest && project.Status == model.VideoReplicationStatusFailed && (strings.HasPrefix(project.Stage, "成片质量检查未通过") || strings.Contains(project.Error, "替换复核") || strings.Contains(project.Error, "未能核实完整替换")) {
			project.Status = model.VideoReplicationStatusCompleted
			project.Stage = "完整视频已完成"
			project.Error = ""
		}
	}
}

// A preview is an intermediate, server-written checkpoint. Keep the actual
// composite separate from the raw task resource until the verdict is final.
// This also lets a restarted worker reapply a mask to the original input.
type replicationPendingPreview struct {
	ResourceID string `json:"previewResourceId"`
}

func replicationOutputView(output model.VideoReplicationOutput) VideoReplicationOutputView {
	item := VideoReplicationOutputView{VideoReplicationOutput: output}
	if output.Status == "inspecting" || output.Status == "checking" {
		var preview replicationPendingPreview
		if output.Status == "inspecting" && output.ResourceID != "" && json.Unmarshal([]byte(output.QualityJSON), &preview) == nil && preview.ResourceID != "" {
			item.ResourceID, item.PreviewReady = preview.ResourceID, true
		}
		return item
	}
	var quality VideoReplicationQuality
	if json.Unmarshal([]byte(output.QualityJSON), &quality) == nil {
		item.Quality = &quality
	}
	return item
}

// Each nine-character sheet describes the paired source and result in reading order.
// One missing sheet, an unassessable cell, or absence in every sample blocks delivery.
type replicationTargetReport struct {
	Target   string                         `json:"target"`
	Compared bool                           `json:"compared"`
	Sheets   []string                       `json:"sheets"`
	Issues   []videoReplicationProductIssue `json:"issues"`
}

type replicationReviewWindow struct {
	Start, End int64
	Count      int
	Reports    []replicationTargetReport
}

func replicationReviewWindows(duration int64, capacity int) []replicationReviewWindow {
	if duration <= 0 || capacity < 1 {
		return nil
	}
	// Bound total calls and memory, including for 120s videos on smaller vision channels.
	capacity = min(capacity, 4)
	total := min(4*capacity, max(1, int((duration+3999)/4000)))
	windows := (total + capacity - 1) / capacity
	out := make([]replicationReviewWindow, 0, windows)
	for i := 0; i < windows; i++ {
		a, b := total*i/windows, total*(i+1)/windows
		out = append(out, replicationReviewWindow{duration * int64(a) / int64(total), duration * int64(b) / int64(total), b - a, nil})
	}
	return out
}

func replacementChecks(targets []string, windows []replicationReviewWindow, duration int64) []VideoReplicationQualityCheck {
	var checks []VideoReplicationQualityCheck
	for _, target := range targets {
		result := videoReplicationProductReviewResult{Compared: true, Issues: []videoReplicationProductIssue{}}
		valid, seen, wrong := len(windows) > 0, false, false
		samples := 0
		var cursor int64
		for _, w := range windows {
			if w.Start != cursor || w.End <= w.Start || w.Count < 1 || len(w.Reports) != len(targets) {
				valid = false
			}
			cursor = w.End
			found := false
			for _, r := range w.Reports {
				if r.Target != target {
					continue
				}
				if found || !r.Compared || r.Issues == nil || len(r.Sheets) != w.Count {
					valid = false
				}
				found = true
				for _, s := range r.Sheets {
					samples += 9
					if len(s) != 9 || strings.Trim(s, "01X") != "" {
						valid = false
					}
					seen = seen || strings.Contains(s, "1")
					wrong = wrong || strings.Contains(s, "X")
				}
				for _, issue := range r.Issues {
					// Keep valid evidence even when another issue is corrupt.
					if issue.Start < float64(w.Start)/1000 || issue.End > float64(w.End)/1000+0.1 {
						valid = false
						continue
					}
					result.Issues = append(result.Issues, issue)
				}
			}
			if !found {
				valid = false
			}
		}
		check := videoReplicationProductReviewCheck(result, duration)
		check.Name = replacementCheckName(target)
		switch {
		case len(check.Issues) > 0:
			check.Status = "fail"
		case wrong:
			check.Status, check.Detail = "fail", "抽样画面中有残留、漏换或误换，请对照原片检查。"
		case valid && cursor == duration && seen && len(result.Issues) == 0:
			check.Status, check.Detail = "pass", fmt.Sprintf("已对照 %d 处抽样画面，未发现该目标漏换或误换。", samples)
		default:
			check.Status, check.Detail = "skipped", "未能核实全部抽样画面的替换效果，请对照原片检查。"
		}
		checks = append(checks, check)
	}
	return checks
}
