package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"yingce/backend/internal/service"

	"github.com/gin-gonic/gin"
)

func TestRetiredMarketingRoutesStayOutOfChannelProxy(t *testing.T) {
	router := gin.New()
	svc := &service.Service{}
	RegisterCanvasAPI(router.Group("/api"), svc)
	router.NoRoute(SystemProxyNoRouteHandler(svc))
	for _, path := range []string{"/api/marketing/agent-setting", "/api/marketing/audio/quote", "/api/marketing/video/compose", "/api/studio/unknown", "/api/canvas-transfers/unknown"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(method, path, nil))
			if w.Code != http.StatusNotFound {
				t.Fatalf("%s %s returned %d, want 404", method, path, w.Code)
			}
		}
	}
}

func TestVideoReplicationTemplateRouteRemoved(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	svc := &service.Service{}
	RegisterCanvasAPI(router.Group("/api"), svc)
	router.NoRoute(SystemProxyNoRouteHandler(svc))

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/video-replication/template-remix", nil))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("retired endpoint returned %d, want 404", recorder.Code)
	}

	for _, route := range router.Routes() {
		if route.Method == http.MethodPost && route.Path == "/api/video-replication/projects" {
			return
		}
	}
	t.Fatal("video replication project creation route is missing")
}

func TestGolden3sAndStructuredStoryRoutesRegistered(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	svc := &service.Service{}
	RegisterCanvasAPI(router.Group("/api"), svc)

	registered := map[string]bool{}
	for _, r := range router.Routes() {
		registered[r.Method+" "+r.Path] = true
	}

	required := []string{
		"POST /api/video-replication/projects/:id/viral-openings/generate",
		"POST /api/video-replication/projects/:id/viral-openings/custom",
		"POST /api/video-replication/projects/:id/viral-openings/select",
		"GET /api/video-replication/projects/:id/viral-openings/history",
		"POST /api/video-replication/projects/:id/viral-openings/:openingId/rewrite",
		"PUT /api/video-replication/projects/:id/viral-openings/:openingId",
		"POST /api/video-replication/projects/:id/viral-stories/generate",
		"POST /api/video-replication/projects/:id/viral-stories/optimize",
		"POST /api/video-replication/projects/:id/viral-stories/review",
		"POST /api/video-replication/projects/:id/viral-stories/repair",
		"POST /api/video-replication/projects/:id/viral-stories/:storyId/confirm",
		"PUT /api/video-replication/projects/:id/viral-stories/:storyId",
	}
	for _, want := range required {
		if !registered[want] {
			t.Fatalf("expected Golden-3s / Story route %q to be registered", want)
		}
	}
}
