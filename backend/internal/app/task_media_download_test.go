package app

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestTaskMediaVideoContentRetriesOnlyOriginalChannel(t *testing.T) {
	t.Setenv("CANVAS_ALLOWED_PRIVATE_UPSTREAM_HOSTS", "127.0.0.1")
	s, _ := newMediaRecoveryTestService(t)
	const path = "/v1/videos/task-1/content"
	var hits atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.RequestURI != path || r.Header.Get("Authorization") != "Bearer fixture" {
			t.Error("unexpected channel request")
		}
		if hits.Add(1) > 1 {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "video/mp4")
		_, _ = w.Write([]byte("video"))
	}))
	defer origin.Close()
	node := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.Header.Get("Authorization") != "" || r.Header.Get("X-Channel") != "" {
			t.Error("unexpected request or credential sent to external host")
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer node.Close()
	config := providerConfig{BaseURL: origin.URL, InterfaceType: "newapi-channel-2", APIKey: "fixture", Headers: []OutboundHeader{{Name: "X-Channel", Value: "private"}}}
	ctx := context.Background()
	name, mime, err := s.downloadCheckpointMedia(ctx, config, node.URL+path, "video", "task-1")
	if err != nil || mime != "video/mp4" || hits.Load() != 1 {
		t.Fatalf("download: %q, %v, hits=%d", mime, err, hits.Load())
	}
	if data, err := os.ReadFile(s.mediaTempPath(name)); err != nil || string(data) != "video" {
		t.Fatalf("staged video: %q, %v", data, err)
	}
	for _, p := range []string{path + "?signature=test", "/v1/videos/other/content", "/file.mp4"} {
		if _, _, err := s.downloadCheckpointMedia(ctx, config, node.URL+p, "video", "task-1"); err == nil || hits.Load() != 1 {
			t.Fatalf("unexpected fallback for %s", p)
		}
	}
	_, _, err = s.downloadCheckpointMedia(ctx, config, node.URL+path, "video", "task-1")
	if err == nil || mediaDownloadExpired(err) || hits.Load() != 2 {
		t.Fatalf("missing channel endpoint must preserve checkpoint: %v", err)
	}
}

func withMediaDownloadTimeouts(t *testing.T, maxDuration, stall time.Duration) {
	t.Helper()
	previousMax, previousStall := mediaDownloadMaxDuration, mediaDownloadStallTimeout
	mediaDownloadMaxDuration, mediaDownloadStallTimeout = maxDuration, stall
	t.Cleanup(func() { mediaDownloadMaxDuration, mediaDownloadStallTimeout = previousMax, previousStall })
}

// 慢速结果服务器：总耗时远超停滞阈值，但每段之间都有进度，必须完整下载而不是被总时限截断。
func TestDownloadTaskMediaFinishesSlowButSteadyUpstream(t *testing.T) {
	t.Setenv("CANVAS_ALLOWED_PRIVATE_UPSTREAM_HOSTS", "127.0.0.1")
	withMediaDownloadTimeouts(t, 10*time.Second, 300*time.Millisecond)
	s, _ := newMediaRecoveryTestService(t)
	picture := mediaTestPNG(t)
	padded := append(append([]byte{}, picture...), bytes.Repeat([]byte{0}, 4096)...)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.WriteHeader(http.StatusOK)
		flusher := w.(http.Flusher)
		for start := 0; start < len(padded); start += 512 {
			end := min(start+512, len(padded))
			_, _ = w.Write(padded[start:end])
			flusher.Flush()
			time.Sleep(100 * time.Millisecond)
		}
	}))
	defer server.Close()

	started := time.Now()
	name, mimeType, err := s.downloadTaskMedia(context.Background(), providerConfig{}, server.URL+"/result.png", "image")
	if err != nil {
		t.Fatalf("slow but steady download failed: %v", err)
	}
	if elapsed := time.Since(started); elapsed < 3*mediaDownloadStallTimeout {
		t.Fatalf("fixture finished too fast to prove the stall guard resets: %s", elapsed)
	}
	if mimeType != "image/png" {
		t.Fatalf("mime=%s", mimeType)
	}
	data, err := os.ReadFile(s.mediaTempPath(name))
	if err != nil || !bytes.Equal(data, padded) {
		t.Fatalf("staged file mismatch: %v len=%d want=%d", err, len(data), len(padded))
	}
}

// 上游发出响应头和部分内容后不再传输：按停滞放弃，错误可重试，且不必等满总时限。
func TestDownloadTaskMediaStopsStalledUpstreamAsRetryable(t *testing.T) {
	t.Setenv("CANVAS_ALLOWED_PRIVATE_UPSTREAM_HOSTS", "127.0.0.1")
	withMediaDownloadTimeouts(t, 10*time.Second, 200*time.Millisecond)
	s, _ := newMediaRecoveryTestService(t)
	picture := mediaTestPNG(t)
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Content-Length", "4096")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(picture[:8])
		w.(http.Flusher).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer server.Close()
	defer close(release)

	started := time.Now()
	_, _, err := s.downloadTaskMedia(context.Background(), providerConfig{}, server.URL+"/result.png", "image")
	if !errors.Is(err, errMediaDownloadStalled) {
		t.Fatalf("err=%v, want stalled", err)
	}
	if !retryableMediaRecovery(err) {
		t.Fatal("a stalled download must be retried, not treated as a permanent failure")
	}
	if elapsed := time.Since(started); elapsed > 3*time.Second {
		t.Fatalf("stalled download waited for the total deadline: %s", elapsed)
	}
	entries, err := os.ReadDir(filepath.Join(s.dataDir, "media-staging"))
	if err != nil || len(entries) != 0 {
		t.Fatalf("partial staging file left behind: %d %v", len(entries), err)
	}
}

// 任务租约失效、服务停止等外部取消不能被说成上游卡住。
func TestDownloadTaskMediaKeepsExternalCancellation(t *testing.T) {
	t.Setenv("CANVAS_ALLOWED_PRIVATE_UPSTREAM_HOSTS", "127.0.0.1")
	withMediaDownloadTimeouts(t, 10*time.Second, 5*time.Second)
	s, _ := newMediaRecoveryTestService(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	_, _, err := s.downloadTaskMedia(ctx, providerConfig{}, server.URL+"/result.png", "image")
	if err == nil || errors.Is(err, errMediaDownloadStalled) {
		t.Fatalf("err=%v, want the caller's cancellation", err)
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v, want context.Canceled", err)
	}
}

func TestMediaDownloadLogErrorIsRedacted(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{errMediaDownloadStalled, "结果下载长时间没有进度"},
		{context.DeadlineExceeded, "结果下载超时"},
		{errors.New(`Get "http://example.test/result.png?token=secret": connection reset`), "结果下载失败"},
	} {
		if got := mediaDownloadLogError(tc.err).Error(); got != tc.want {
			t.Fatalf("%v => %s, want %s", tc.err, got, tc.want)
		}
	}
}
