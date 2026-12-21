package app

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"yingce/backend/internal/model"
	"yingce/backend/internal/platform"
)

func TestNewAPIObjectVideoAndBinaryOctetStreamRecovery(t *testing.T) {
	allowLoopbackProviderTest(t)
	t.Setenv("REDIS_URL", "")
	t.Setenv("CANVAS_OFFICIAL_PLUGIN_DIR", t.TempDir())

	mp4Bytes := []byte("\x00\x00\x00 ftypisom\x00\x00\x02\x00isomiso2avc1mp41\x00\x00\x00\x08free\x00p\xbf\xa5mdat\x00\x00\x02\xaf")
	if got := normalizedMediaMimeType("binary/octet-stream", mp4Bytes); got != "video/mp4" {
		t.Fatalf("normalizedMediaMimeType(binary/octet-stream) = %q, want video/mp4", got)
	}
	// Also test non-mp41 ISO BMFF ftyp brand (e.g. ftypqt) fallback
	qtBytes := []byte("\x00\x00\x00\x14ftypqt  \x00\x00\x02\x00qt  ")
	if got := normalizedMediaMimeType("binary/octet-stream", qtBytes); got != "video/mp4" {
		t.Fatalf("normalizedMediaMimeType(ftypqt) = %q, want video/mp4", got)
	}
	if reason := viralSegmentFailureReason("第 1 段生成失败：声明式协议已完成但没有返回结果"); reason != "upstream_result_missing" {
		t.Fatalf("viralSegmentFailureReason = %q, want upstream_result_missing", reason)
	}

	svc, db := newMediaRecoveryTestService(t)
	var err error
	svc.coordinator, err = platform.NewCoordinator("sqlite")
	if err != nil {
		t.Fatal(err)
	}
	svc.pluginRuntime, err = newPluginRuntime(svc.dataDir)
	if err != nil {
		t.Fatal(err)
	}

	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/video/generations/bfbae39c69274b298da4477634e597c7":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"bfbae39c69274b298da4477634e597c7","object":"` + server.URL + `/public-images/output.mp4","status":"SUCCEEDED","seconds":0}`))
		case "/public-images/output.mp4":
			// Simulate minioapi.meaicc.com returning Content-Type: binary/octet-stream!
			w.Header().Set("Content-Type", "binary/octet-stream")
			_, _ = w.Write(mp4Bytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	admin := &model.User{ID: "admin", Role: model.UserRoleAdmin}
	userID := testGroupUserID(svc)
	channel := model.ModelChannel{
		ID:      "CHANNEL_000052",
		Scope:   model.ChannelScopeSystem,
		Enabled: true,
		Name:    "NewAPI Test",
		BaseURL: server.URL,
		APIKey:  "test-key",
	}
	if err := db.Create(&channel).Error; err != nil {
		t.Fatal(err)
	}
	manifest := []byte(`{
		"apiVersion":"yingce.plugin/v2",
		"id":"newapi-video-generations-v1",
		"version":"2.0.3",
		"name":"NewAPI Video Generations Channel 2",
		"author":"Test",
		"documentation":"# Video",
		"contributes":{"providers":[{
			"id":"newapi-channel-2",
			"label":"NewAPI Video",
			"capabilities":["video"],
			"scopes":["admin.system-channel","canvas"],
			"create":{"method":"POST","path":"/v1/video/generations"},
			"poll":{"method":"GET","path":"/v1/video/generations/{{taskId}}"},
			"response":{
				"taskIdPaths":["id"],
				"statusPaths":["status"],
				"videos":{"$ref":"response.video_url"},
				"resultEphemeral":true
			}
		}]}
	}`)
	installed, err := svc.InstallPlugin(testPluginPackage(t, manifest), "newapi-video-generations-v1.yingce-plugin")
	if err != nil {
		t.Fatal(err)
	}
	sku, err := svc.SaveAdminChannelModel(admin, channel.ID, "", ChannelModelRequest{
		ModelKey:         "sd-2-c4",
		Protocol:         "newapi-channel-2",
		ProtocolRelease:  installed.SHA256,
		Capability:       "video",
		CapabilityConfig: DefaultModelCapabilityConfigForModel("newapi-channel-2", "video"),
		PriceTiers:       []ChannelModelPriceTierRequest{{BillingMode: "fixed_request", PriceConfigured: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	task, err := svc.CreateTask(userID, CreateTaskRequest{
		Type:   "canvas_video",
		Prompt: "大师兄踢翻铁箱",
		Input:  map[string]any{"mode": "video", "config": map[string]any{"channelId": channel.ID, "model": sku.ModelKey}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Model(task).Updates(map[string]any{
		"status":              model.TaskStatusFailed,
		"provider_request_id": "bfbae39c69274b298da4477634e597c7",
		"error":               "声明式协议已完成但没有返回结果",
	}).Error; err != nil {
		t.Fatal(err)
	}

	res, err := svc.QueryFailedVideoTask(t.Context(), userID, task.ID)
	if err != nil {
		t.Fatalf("QueryFailedVideoTask failed: %v", err)
	}
	if !res.Recovered || res.Task.Status != model.TaskStatusSucceeded {
		t.Fatalf("expected task recovery to succeed with video/mp4 resource, got %+v", res)
	}
	stored, err := svc.repo.Task(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if dramaTaskResource(stored) == "" {
		t.Fatalf("expected persisted video resourceId in task ResultJSON, got %s", stored.ResultJSON)
	}
}
