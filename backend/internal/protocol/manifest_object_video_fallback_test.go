package protocol

import (
	"context"
	"testing"
)

func TestManifestVideoAdapterExtractsObjectHTTPURLOnlyOnSucceeded(t *testing.T) {
	rawManifest := []byte(`{
		"apiVersion": "yingce.plugin/v2",
		"id": "newapi-video-generations-v1",
		"version": "2.0.3",
		"name": "NewAPI Video Generations Channel 2",
		"author": "Test",
		"documentation": "# Test",
		"contributes": {
			"providers": [{
				"id": "newapi-channel-2",
				"label": "NewAPI Video Generations Channel 2",
				"capabilities": ["video"],
				"scopes": ["canvas"],
				"create": {"method": "POST", "path": "/v1/video/generations"},
				"poll": {"method": "GET", "path": "/v1/video/generations/{{taskId}}"},
				"response": {
					"taskId": {"$coalesce": [{"$ref": "response.task_id"}, {"$ref": "response.id"}, {"$ref": "taskId"}]},
					"status": {"$coalesce": [{"$ref": "response.status"}, "pending"]},
					"videos": {"$coalesce": [{"$ref": "response.content_url"}, {"$ref": "response.video_url"}, {"$ref": "response.url"}]},
					"resultEphemeral": true
				}
			}]
		}
	}`)
	adapter, err := LoadManifest(rawManifest)
	if err != nil {
		t.Fatalf("LoadManifest: %v", err)
	}
	ctx := context.Background()

	// 1. Create / running with empty or type-name "object" must NOT extract a fake URL or mark succeeded.
	for _, body := range []string{
		`{"id":"bfbae39c69274b298da4477634e597c7","object":"","status":"RUNNING","task_id":"bfbae39c69274b298da4477634e597c7"}`,
		`{"id":"bfbae39c69274b298da4477634e597c7","object":"video.generation","status":"RUNNING"}`,
		`{"id":"bfbae39c69274b298da4477634e597c7","object":"video","status":"SUCCEEDED"}`,
	} {
		polled, err := adapter.ParsePoll(ctx, PollContext{TaskID: "bfbae39c69274b298da4477634e597c7"}, []byte(body))
		if err != nil {
			t.Fatalf("ParsePoll(%s) error: %v", body, err)
		}
		if polled.Result != nil {
			t.Fatalf("expected nil Result for non-URL object in %s, got %+v", body, polled.Result)
		}
	}

	// 2. Exact api.meaicc.com sd-2-c4 SUCCEEDED response where MP4 URL is placed in "object".
	wantURL := "https://minioapi.meaicc.com/public-images/2026/12/18/1797649587-ce6a773154e1-output.mp4"
	succeededBody := `{"id":"bfbae39c69274b298da4477634e597c7","object":"` + wantURL + `","status":"SUCCEEDED","seconds":0,"created_at":1797649411}`
	polled, err := adapter.ParsePoll(ctx, PollContext{TaskID: "bfbae39c69274b298da4477634e597c7"}, []byte(succeededBody))
	if err != nil {
		t.Fatalf("ParsePoll(succeededBody) error: %v", err)
	}
	if polled.Status != StatusSucceeded || polled.Result == nil || len(polled.Result.Videos) != 1 {
		t.Fatalf("expected 1 video on StatusSucceeded, got status=%s result=%+v", polled.Status, polled.Result)
	}
	if polled.Result.Videos[0].URL != wantURL || !polled.Result.Videos[0].Ephemeral {
		t.Fatalf("unexpected video reference: %+v", polled.Result.Videos[0])
	}
}
