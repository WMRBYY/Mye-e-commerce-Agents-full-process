package app

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"yingce/backend/internal/model"
)

// The segmentation worker is separate from generation. Only a successful, server-owned
// track bound to the source and trim range can authorize a precise replacement.
type VideoTargetPrompt struct {
	FrameMs int64 `json:"frameMs"`
	Point   *struct {
		X float64 `json:"x"`
		Y float64 `json:"y"`
	} `json:"point,omitempty"`
	Box *VideoReplicationRegion `json:"box,omitempty"`
}
type VideoTargetTrackingInput struct {
	ResourceID string              `json:"resourceId"`
	Kind       string              `json:"kind"`
	StartMs    int64               `json:"startMs"`
	EndMs      int64               `json:"endMs"`
	Prompts    []VideoTargetPrompt `json:"prompts"`
}
type VideoTargetFrame struct {
	FrameMs  int64                   `json:"frameMs"`
	Polygons [][][]float64           `json:"polygons"`
	Box      *VideoReplicationRegion `json:"box,omitempty"`
}
type VideoTargetTracking struct {
	VideoTargetTrackingInput
	ID                string             `json:"id"`
	Status            string             `json:"status"`
	Progress          int                `json:"progress"`
	Phase             string             `json:"phase,omitempty"`
	ProcessedFrames   int                `json:"processedFrames,omitempty"`
	TotalFrames       int                `json:"totalFrames,omitempty"`
	Error             string             `json:"error,omitempty"`
	FPS               float64            `json:"fps"`
	SourceDurationMs  int64              `json:"sourceDurationMs"`
	Frames            []VideoTargetFrame `json:"frames,omitempty"`
	MaskResourceID    string             `json:"maskResourceId,omitempty"`
	PreviewResourceID string             `json:"previewResourceId,omitempty"`
	CreatedAt         time.Time          `json:"createdAt"`
	UpdatedAt         time.Time          `json:"updatedAt"`
	OwnerProcess      string             `json:"ownerProcess"`
}

type activeUserTracking struct {
	id     string
	cancel context.CancelFunc
}

var (
	targetTrackingSlots   = make(chan struct{}, 1)
	targetTrackingProcess = newID()
	targetTrackingUserMu  sync.Mutex
	targetTrackingByUser  = map[string]activeUserTracking{}

	errTargetTrackingCancelled = errors.New("target tracking cancelled")
	errTargetSelectionNotFound = errors.New("target selection not found")

	targetTrackingStaleHeartbeat = 3 * time.Minute
	targetTrackingMaxLifetime    = 25 * time.Minute
)

func abs(value int64) int64 {
	if value < 0 {
		return -value
	}
	return value
}

func targetWorkerURL() string { return strings.TrimRight(os.Getenv("CANVAS_TARGET_TRACKING_URL"), "/") }

func cancelWorkerTracking(id string) {
	base := targetWorkerURL()
	if base == "" || id == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/cancel/"+id, nil)
	if err != nil {
		return
	}
	req.Header.Set("Authorization", "Bearer "+os.Getenv("CANVAS_TARGET_TRACKING_TOKEN"))
	resp, err := (&http.Client{Timeout: 2 * time.Second}).Do(req)
	if err == nil && resp != nil {
		resp.Body.Close()
	}
}

func supersedeUserTargetTracking(userID string) {
	targetTrackingUserMu.Lock()
	prev, ok := targetTrackingByUser[userID]
	targetTrackingUserMu.Unlock()
	if ok {
		prev.cancel()
		cancelWorkerTracking(prev.id)
	}
}

func (s *Service) VideoTargetSource(ctx context.Context, userID, id string) (map[string]any, error) {
	if err := s.requireVideoReplication(); err != nil {
		return nil, err
	}
	var probe videoReplicationProbe
	setting, err := s.videoReplicationSetting()
	if err != nil {
		return nil, err
	}
	err = s.withVideoReplicationResourceFileContext(ctx, userID, id, int64(setting.maxVideoMB())<<20, func(resource *model.Resource, path string) error {
		if resource == nil || resource.Kind != "video" {
			return BadAuthRequest("请选择参考视频")
		}
		var err error
		probe, err = probeVideoReplicationFile(ctx, path)
		return err
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"width": probe.Width, "height": probe.Height, "durationMs": probe.DurationMs, "fps": probe.FPS, "available": targetWorkerURL() != ""}, nil
}

func validateTargetTracking(input VideoTargetTrackingInput) error {
	if input.ResourceID == "" || (input.Kind != "product" && input.Kind != "person") {
		return BadAuthRequest("目标类型或参考视频无效")
	}
	if input.StartMs < 0 || input.EndMs <= input.StartMs || input.EndMs-input.StartMs > videoReplicationMaxDurationMs+600 || input.EndMs > videoReplicationMaxSourceMs {
		return BadAuthRequest("请选择不超过 120 秒的视频区间")
	}
	if len(input.Prompts) == 0 || len(input.Prompts) > 8 {
		return BadAuthRequest("请选择 1–8 个定位画面")
	}
	unit := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0 && v <= 1 }
	for _, p := range input.Prompts {
		if p.FrameMs < input.StartMs || p.FrameMs >= input.EndMs || (p.Point == nil) == (p.Box == nil) {
			return BadAuthRequest("定位画面或选区无效")
		}
		if p.Point != nil && (!unit(p.Point.X) || !unit(p.Point.Y)) {
			return BadAuthRequest("点击坐标无效")
		}
		if b := p.Box; b != nil && (!unit(b.X) || !unit(b.Y) || !unit(b.W) || !unit(b.H) || b.W < .02 || b.H < .02 || b.X+b.W > 1.001 || b.Y+b.H > 1.001) {
			return BadAuthRequest("请框住完整目标")
		}
	}
	return nil
}

func (s *Service) targetTrackingPath(userID, id string) (string, error) {
	if userID == "" || !videoReplicationKeyPattern.MatchString(id) {
		return "", BadAuthRequest("目标跟踪标识无效")
	}
	sum := sha256.Sum256([]byte(userID))
	return filepath.Join(s.dataDir, "target-tracking", hex.EncodeToString(sum[:]), id+".json"), nil
}
func (s *Service) saveTargetTracking(userID string, track *VideoTargetTracking) error {
	path, err := s.targetTrackingPath(userID, track.ID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	raw, err := json.Marshal(track)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".track-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err = tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

func isTargetTrackingStale(track *VideoTargetTracking, now time.Time) bool {
	if track == nil || track.Status != "running" {
		return false
	}
	lastActive := track.UpdatedAt
	if lastActive.IsZero() {
		lastActive = track.CreatedAt
	}
	if !lastActive.IsZero() && now.Sub(lastActive) > targetTrackingStaleHeartbeat {
		return true
	}
	return !track.CreatedAt.IsZero() && now.Sub(track.CreatedAt) > targetTrackingMaxLifetime
}

func (s *Service) VideoTargetTracking(userID, id string) (*VideoTargetTracking, error) {
	if err := s.requireVideoReplication(); err != nil {
		return nil, err
	}
	path, err := s.targetTrackingPath(userID, id)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, BadAuthRequest("目标跟踪不存在，请重新选择")
	}
	var track VideoTargetTracking
	if err = json.Unmarshal(raw, &track); err != nil {
		return nil, err
	}
	if _, err = s.repo.ResourceForUser(userID, track.ResourceID); err != nil {
		return nil, BadAuthRequest("参考视频已不可用，请重新上传")
	}
	if isTargetTrackingStale(&track, time.Now()) {
		track.Status = "failed"
		track.Error = "跟踪任务已中断，请重新选择目标"
	}
	return &track, nil
}

func (s *Service) StartVideoTargetTracking(userID string, input VideoTargetTrackingInput) (*VideoTargetTracking, error) {
	if err := s.requireVideoReplication(); err != nil {
		return nil, err
	}
	if err := validateTargetTracking(input); err != nil {
		return nil, err
	}
	if targetWorkerURL() == "" {
		return nil, BadAuthRequest("目标识别服务尚未启用，暂时无法完成全片跟踪")
	}
	resource, err := s.repo.ResourceForUser(userID, input.ResourceID)
	if err != nil || resource == nil || resource.Kind != "video" || resource.Status != model.ResourceStatusReady {
		return nil, BadAuthRequest("参考视频不可用，请重新上传")
	}
	if err := s.videoReplicationKindDisabled(VideoReplicationParameters{ReplaceMode: map[string]string{"product": "precise-product", "person": "precise-person"}[input.Kind]}); err != nil {
		return nil, err
	}
	setting, err := s.videoReplicationSetting()
	if err != nil {
		return nil, err
	}
	if resource.Size > int64(setting.maxVideoMB())<<20 {
		return nil, BadAuthRequest(fmt.Sprintf("参考视频不能超过 %d MB", setting.maxVideoMB()))
	}
	supersedeUserTargetTracking(userID)
	select {
	case targetTrackingSlots <- struct{}{}:
	case <-time.After(18 * time.Second):
		return nil, BadAuthRequest("目标识别正在处理其他视频，请稍后重试")
	}
	now := time.Now()
	track := &VideoTargetTracking{
		VideoTargetTrackingInput: input,
		ID:                       newID(),
		Status:                   "running",
		Phase:                    "preparing",
		Progress:                 1,
		CreatedAt:                now,
		UpdatedAt:                now,
		OwnerProcess:             targetTrackingProcess,
	}
	if err := s.saveTargetTracking(userID, track); err != nil {
		<-targetTrackingSlots
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	targetTrackingUserMu.Lock()
	targetTrackingByUser[userID] = activeUserTracking{id: track.ID, cancel: cancel}
	targetTrackingUserMu.Unlock()

	copy := *track
	go func() {
		defer func() {
			cancel()
			targetTrackingUserMu.Lock()
			if cur, ok := targetTrackingByUser[userID]; ok && cur.id == copy.ID {
				delete(targetTrackingByUser, userID)
			}
			targetTrackingUserMu.Unlock()
			<-targetTrackingSlots
		}()
		err := s.computeTargetTracking(ctx, userID, &copy)
		copy.UpdatedAt = time.Now()
		if err != nil {
			slog.Error("video target tracking failed", "tracking_id", copy.ID, "error", err)
			copy.Status = "failed"
			copy.Phase = ""
			switch {
			case errors.Is(err, context.Canceled), errors.Is(err, errTargetTrackingCancelled):
				copy.Error = "已切换为新的目标选区"
			case errors.Is(err, errTargetSelectionNotFound):
				copy.Error = "当前点击位置未识别到清晰目标轮廓，请直接拖动方框框住完整目标"
			default:
				copy.Error = "全片跟踪未完成，定位信息已保留。可以重试跟踪，或换一帧框住完整目标。"
			}
		} else {
			copy.Status = "succeeded"
			copy.Phase = ""
			copy.Progress = 100
		}
		if err := s.saveTargetTracking(userID, &copy); err != nil {
			slog.Error("video target tracking persistence failed", "tracking_id", copy.ID, "error", err)
		}
	}()
	return track, nil
}

func (s *Service) computeTargetTracking(ctx context.Context, userID string, track *VideoTargetTracking) error {
	return s.withVideoReplicationResourceFileContext(ctx, userID, track.ResourceID, videoReplicationMaxVideoBytes, func(_ *model.Resource, path string) error {
		probe, err := probeVideoReplicationFile(ctx, path)
		if err != nil {
			return err
		}
		if track.EndMs > probe.DurationMs+600 || probe.FPS <= 0 || probe.FPS > 120 {
			return BadAuthRequest("视频时长或帧率不支持")
		}
		track.EndMs = min(track.EndMs, probe.DurationMs)
		if track.EndMs <= track.StartMs {
			return BadAuthRequest("视频有效区间过短")
		}
		for i := range track.Prompts {
			if track.Prompts[i].FrameMs >= track.EndMs {
				track.Prompts[i].FrameMs = max(track.StartMs, track.EndMs-1)
			}
		}
		track.SourceDurationMs = probe.DurationMs
		track.FPS = probe.FPS
		track.Phase = "preparing"
		track.Progress = 5
		track.UpdatedAt = time.Now()
		if err = s.saveTargetTracking(userID, track); err != nil {
			return err
		}
		// Build multipart on disk: never hold the uploaded video in backend memory.
		body, err := os.CreateTemp(filepath.Dir(path), "track-upload-*")
		if err != nil {
			return err
		}
		defer body.Close()
		defer os.Remove(body.Name())
		writer := multipart.NewWriter(body)
		part, err := writer.CreateFormFile("video", "source.mp4")
		if err != nil {
			return err
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		_, err = io.Copy(part, file)
		file.Close()
		if err != nil {
			return err
		}
		workerPayload := struct {
			VideoTargetTrackingInput
			FPS float64 `json:"fps"`
		}{
			VideoTargetTrackingInput: track.VideoTargetTrackingInput,
			FPS:                      probe.FPS,
		}
		input, _ := json.Marshal(workerPayload)
		if err = writer.WriteField("input", string(input)); err != nil {
			return err
		}
		if err = writer.Close(); err != nil {
			return err
		}
		if _, err = body.Seek(0, io.SeekStart); err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetWorkerURL()+"/track", body)
		if err != nil {
			return err
		}
		token := os.Getenv("CANVAS_TARGET_TRACKING_TOKEN")
		req.Header.Set("Content-Type", writer.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("X-Tracking-Id", track.ID)

		var progressMu sync.Mutex
		stopProgress := make(chan struct{})
		var progressWG sync.WaitGroup
		progressWG.Add(1)
		go func() {
			defer progressWG.Done()
			ticker := time.NewTicker(1200 * time.Millisecond)
			defer ticker.Stop()
			pollClient := &http.Client{Timeout: 3 * time.Second}
			progressURL := targetWorkerURL() + "/progress/" + track.ID
			for {
				select {
				case <-stopProgress:
					return
				case <-ctx.Done():
					return
				case <-ticker.C:
					var snap *struct {
						Phase           string             `json:"phase"`
						Progress        int                `json:"progress"`
						ProcessedFrames int                `json:"processedFrames"`
						TotalFrames     int                `json:"totalFrames"`
						Frames          []VideoTargetFrame `json:"frames"`
					}
					pReq, pErr := http.NewRequestWithContext(ctx, http.MethodGet, progressURL, nil)
					if pErr == nil {
						pReq.Header.Set("Authorization", "Bearer "+token)
						if pResp, doErr := pollClient.Do(pReq); doErr == nil {
							if pResp.StatusCode == http.StatusOK {
								var parsed struct {
									Phase           string             `json:"phase"`
									Progress        int                `json:"progress"`
									ProcessedFrames int                `json:"processedFrames"`
									TotalFrames     int                `json:"totalFrames"`
									Frames          []VideoTargetFrame `json:"frames"`
								}
								if json.NewDecoder(io.LimitReader(pResp.Body, 8<<20)).Decode(&parsed) == nil {
									snap = &parsed
								}
							}
							pResp.Body.Close()
						}
					}
					progressMu.Lock()
					select {
					case <-stopProgress:
						progressMu.Unlock()
						return
					default:
					}
					track.UpdatedAt = time.Now()
					if snap != nil {
						if snap.Phase != "" {
							track.Phase = snap.Phase
						}
						if snap.Progress > track.Progress && snap.Progress < 100 {
							track.Progress = snap.Progress
						}
						if snap.TotalFrames > 0 {
							track.TotalFrames = snap.TotalFrames
						}
						if snap.ProcessedFrames >= track.ProcessedFrames {
							track.ProcessedFrames = snap.ProcessedFrames
						}
						if len(snap.Frames) > 0 {
							track.Frames = snap.Frames
						}
					}
					_ = s.saveTargetTracking(userID, track)
					progressMu.Unlock()
				}
			}
		}()
		stopPoller := func() {
			progressMu.Lock()
			select {
			case <-stopProgress:
			default:
				close(stopProgress)
			}
			progressMu.Unlock()
			progressWG.Wait()
		}
		defer stopPoller()

		client := &http.Client{Timeout: 20 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		response, err := client.Do(req)
		stopPoller()
		if err != nil {
			if ctx.Err() != nil {
				cancelWorkerTracking(track.ID)
				return ctx.Err()
			}
			return err
		}
		defer response.Body.Close()
		switch response.StatusCode {
		case http.StatusOK:
		case 499:
			return errTargetTrackingCancelled
		case http.StatusUnprocessableEntity:
			return errTargetSelectionNotFound
		default:
			return fmt.Errorf("target worker status %d", response.StatusCode)
		}
		raw, err := io.ReadAll(io.LimitReader(response.Body, 96<<20))
		if err != nil {
			return err
		}
		if len(raw) >= 96<<20 {
			return fmt.Errorf("target result exceeds limit")
		}
		archive, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			return err
		}
		found := map[string]string{}
		for _, entry := range archive.File {
			if entry.Name != "result.json" && entry.Name != "mask.mp4" && entry.Name != "preview.jpg" {
				continue
			}
			if entry.UncompressedSize64 > 48<<20 {
				return fmt.Errorf("target entry too large")
			}
			reader, err := entry.Open()
			if err != nil {
				return err
			}
			target := filepath.Join(filepath.Dir(path), "tracking-"+entry.Name)
			out, err := os.Create(target)
			if err != nil {
				reader.Close()
				return err
			}
			_, copyErr := io.Copy(out, io.LimitReader(reader, 48<<20))
			closeErr := out.Close()
			reader.Close()
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
			found[entry.Name] = target
		}
		if len(found) != 3 {
			return fmt.Errorf("incomplete target result")
		}
		result, err := os.ReadFile(found["result.json"])
		if err != nil {
			return err
		}
		var decoded struct {
			FPS    float64            `json:"fps"`
			Frames []VideoTargetFrame `json:"frames"`
		}
		if err = json.Unmarshal(result, &decoded); err != nil {
			return err
		}
		if err = validateTargetFrames(decoded.Frames, decoded.FPS, track.StartMs, track.EndMs); err != nil {
			return err
		}
		if math.Abs(decoded.FPS-probe.FPS) > .25 {
			return fmt.Errorf("target frame rate differs from source")
		}
		track.FPS = decoded.FPS
		track.Frames = decoded.Frames
		track.ProcessedFrames = len(decoded.Frames)
		track.TotalFrames = len(decoded.Frames)
		mask, err := s.saveVideoReplicationFile(userID, found["mask.mp4"], "目标跟踪蒙版.mp4", "video", 0, 0, track.EndMs-track.StartMs, "target-mask:"+track.ID)
		if err != nil {
			return err
		}
		preview, err := s.saveVideoReplicationFile(userID, found["preview.jpg"], "目标选区.jpg", "image", 0, 0, 0, "target-preview:"+track.ID)
		if err != nil {
			return err
		}
		track.MaskResourceID = mask.ID
		track.PreviewResourceID = preview.ID
		return nil
	})
}
func validateTargetFrames(frames []VideoTargetFrame, fps float64, start, end int64) error {
	if math.IsNaN(fps) || math.IsInf(fps, 0) || fps <= 0 || fps > 120 || len(frames) == 0 || len(frames) > 14401 {
		return fmt.Errorf("invalid target frames")
	}
	visible := false
	last := start - 1
	for i, f := range frames {
		if f.FrameMs <= last || f.FrameMs < start || f.FrameMs >= end+int64(1000/fps)+1 {
			return fmt.Errorf("invalid frame time")
		}
		expected := start + int64(math.Round(float64(i)*1000/fps))
		if abs(f.FrameMs-expected) > 2 {
			return fmt.Errorf("missing or misaligned target frame")
		}
		last = f.FrameMs
		if len(f.Polygons) > 32 {
			return fmt.Errorf("too many contours")
		}
		if (len(f.Polygons) > 0) != (f.Box != nil) {
			return fmt.Errorf("target bounds and contours disagree")
		}
		for _, poly := range f.Polygons {
			if len(poly) < 3 || len(poly) > 512 {
				return fmt.Errorf("invalid contour")
			}
			for _, p := range poly {
				if len(p) != 2 {
					return fmt.Errorf("invalid point")
				}
				for _, v := range p {
					if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 1 {
						return fmt.Errorf("invalid coordinate")
					}
				}
			}
			visible = true
		}
		if f.Box != nil {
			b := f.Box
			if math.IsNaN(b.X+b.Y+b.W+b.H) || math.IsInf(b.X+b.Y+b.W+b.H, 0) || b.X < 0 || b.Y < 0 || b.W <= 0 || b.H <= 0 || b.X+b.W > 1.001 || b.Y+b.H > 1.001 {
				return fmt.Errorf("invalid bounds")
			}
		}
	}
	if !visible || frames[0].FrameMs != start || math.Abs(float64(len(frames))*1000/fps-float64(end-start)) > 1000/fps+2 {
		return fmt.Errorf("incomplete tracking coverage")
	}
	return nil
}

// bestTargetTrackingAnchor selects the clearest positioning frame for downstream vision analysis and reference locking,
// preferring user-prompted frames over arbitrary early frames where the object may only be partially visible.
func bestTargetTrackingAnchor(track *VideoTargetTracking) (int64, *VideoReplicationRegion) {
	if track == nil || len(track.Frames) == 0 {
		return 0, nil
	}
	tol := int64(60)
	if track.FPS > 0 {
		tol = max(int64(20), int64(math.Ceil(1000/track.FPS))+4)
	}
	for i := len(track.Prompts) - 1; i >= 0; i-- {
		targetMs := track.Prompts[i].FrameMs
		var best *VideoTargetFrame
		bestDiff := tol + 1
		for idx := range track.Frames {
			f := &track.Frames[idx]
			if f.Box == nil || f.Box.W <= 0 || f.Box.H <= 0 {
				continue
			}
			if diff := abs(f.FrameMs - targetMs); diff <= tol && diff < bestDiff {
				best = f
				bestDiff = diff
			}
		}
		if best != nil {
			box := *best.Box
			return best.FrameMs, &box
		}
	}
	var visible []*VideoTargetFrame
	var areas []float64
	for idx := range track.Frames {
		f := &track.Frames[idx]
		if f.Box != nil && f.Box.W > 0 && f.Box.H > 0 {
			visible = append(visible, f)
			areas = append(areas, f.Box.W*f.Box.H)
		}
	}
	if len(visible) == 0 {
		return 0, nil
	}
	sort.Float64s(areas)
	threshold := areas[(len(areas)*3)/4] * 0.75
	midIdx := len(visible) / 2
	best := visible[0]
	bestDist := len(visible) + 1
	for i, f := range visible {
		if f.Box.W*f.Box.H >= threshold {
			d := i - midIdx
			if d < 0 {
				d = -d
			}
			if d < bestDist {
				bestDist = d
				best = f
			}
		}
	}
	box := *best.Box
	return best.FrameMs, &box
}

func (s *Service) requireVideoTargetTracking(project *model.VideoReplicationProject, params VideoReplicationParameters) (*VideoTargetTracking, error) {
	if params.ReplaceMode != "precise-product" && params.ReplaceMode != "precise-person" {
		return nil, nil
	}
	track, err := s.VideoTargetTracking(project.UserID, params.TargetTrackingID)
	if err != nil {
		return nil, err
	}
	wantKind := "product"
	if params.ReplaceMode == "precise-person" {
		wantKind = "person"
	}
	wantEnd := params.TrimEndMs
	if wantEnd == 0 {
		wantEnd = track.SourceDurationMs
	}
	if track.Status != "succeeded" || track.Kind != wantKind || track.MaskResourceID == "" || track.StartMs != params.TrimStartMs || wantEnd <= 0 || abs(track.EndMs-wantEnd) > 600 {
		return nil, BadAuthRequest("目标跟踪与当前视频范围不一致，请重新框选")
	}
	assets, err := s.repo.VideoReplicationAssets(project.UserID, project.ID)
	if err != nil {
		return nil, err
	}
	videoID := ""
	for _, asset := range assets {
		if asset.Category == model.VideoReplicationAssetReferenceVideo {
			if videoID == "" || asset.IsPrimary {
				videoID = asset.ResourceID
			}
		}
	}
	if videoID != track.ResourceID {
		return nil, BadAuthRequest("参考视频已更换，请重新框选")
	}
	if !videoReplicationEditMode(params) {
		return nil, BadAuthRequest("精准替换需要支持参考视频的模型")
	}
	if _, err = s.repo.ResourceForUser(project.UserID, track.MaskResourceID); err != nil {
		return nil, BadAuthRequest("目标蒙版不可用，请重新框选")
	}
	return track, nil
}
