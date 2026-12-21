package handler

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"yingce/backend/internal/auth"
	"yingce/backend/internal/database"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
	"yingce/backend/internal/service"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestMarketingHTTPFullPipelineAndPermissionIsolation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })

	if err := db.AutoMigrate(database.Models()...); err != nil {
		t.Fatal(err)
	}

	dataDir := t.TempDir()
	svc := service.New(repository.New(db), dataDir)

	// 创建两个独立用户 Alice 与 Mallory
	for _, u := range []struct {
		id, sess, tok string
	}{
		{"alice", "sess-alice", "tok-alice"},
		{"mallory", "sess-mallory", "tok-mallory"},
	} {
		if err := db.Create(&model.User{ID: u.id, Username: u.id, DisplayName: strings.ToUpper(u.id), Role: model.UserRoleUser, Status: model.UserStatusActive}).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&model.AuthSession{ID: u.sess, UserID: u.id, TokenHash: auth.HashToken(u.tok), ExpiresAt: time.Now().Add(2 * time.Hour)}).Error; err != nil {
			t.Fatal(err)
		}
	}

	// 写入真实本地 MP4 测试资源归属 Alice
	videoID := "a11ce000000000000000000000000001"
	videoBytes := []byte("00000018ftypmp4200000000mp42isom-meiye-real-stream-video-payload")
	objectKey := "alice/video/" + videoID + ".mp4"
	fullPath := filepath.Join(dataDir, "resources", filepath.FromSlash(objectKey))
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fullPath, videoBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.Resource{
		ID:         videoID,
		UserID:     "alice",
		Kind:       "video",
		Status:     model.ResourceStatusReady,
		Provider:   "local",
		ObjectKey:  objectKey,
		MimeType:   "video/mp4",
		Size:       int64(len(videoBytes)),
		Width:      1080,
		Height:     1920,
		DurationMs: 15000,
	}).Error; err != nil {
		t.Fatal(err)
	}

	router := gin.New()
	ConfigureRuntime(svc)
	api := router.Group("/api")
	RegisterMarketingRoutes(api, svc)
	RegisterAdminMarketingRoutes(api, svc)
	RegisterMarketingDevicePublicRoutes(api, svc)

	aliceCookie := &http.Cookie{Name: service.SessionCookieName, Value: "sess-alice.tok-alice"}
	malloryCookie := &http.Cookie{Name: service.SessionCookieName, Value: "sess-mallory.tok-mallory"}

	doAuthedJSON := func(cookie *http.Cookie, method, path string, body any) *httptest.ResponseRecorder {
		var reader *bytes.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			reader = bytes.NewReader(raw)
		} else {
			reader = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, path, reader)
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	// 1. 未登录访问拒绝
	unauthRec := doAuthedJSON(nil, http.MethodGet, "/api/marketing/assets", nil)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without session, got %d", unauthRec.Code)
	}

	// 2. Alice 读取资产，Mallory 无法看到 Alice 的视频
	aliceAssetsRec := doAuthedJSON(aliceCookie, http.MethodGet, "/api/marketing/assets", nil)
	if aliceAssetsRec.Code != http.StatusOK || !strings.Contains(aliceAssetsRec.Body.String(), videoID) {
		t.Fatalf("alice should see her video asset: code=%d body=%s", aliceAssetsRec.Code, aliceAssetsRec.Body.String())
	}
	malloryAssetsRec := doAuthedJSON(malloryCookie, http.MethodGet, "/api/marketing/assets", nil)
	if strings.Contains(malloryAssetsRec.Body.String(), videoID) {
		t.Fatalf("mallory must NOT see alice's video asset: %s", malloryAssetsRec.Body.String())
	}

	// 3. Alice 创建一次性配对凭证 -> Chrome 插件跨域确认配对
	pairRec := doAuthedJSON(aliceCookie, http.MethodPost, "/api/marketing/devices/pair", map[string]any{})
	if pairRec.Code != http.StatusOK {
		t.Fatalf("pair failed: %d %s", pairRec.Code, pairRec.Body.String())
	}
	var pairEnv struct {
		Data struct {
			PairingCode string `json:"pairingCode"`
		} `json:"data"`
	}
	_ = json.Unmarshal(pairRec.Body.Bytes(), &pairEnv)

	confirmBody, _ := json.Marshal(map[string]any{
		"pairingCode":      pairEnv.Data.PairingCode,
		"deviceName":       "Alice Chrome",
		"browserType":      "Google Chrome",
		"extensionVersion": "0.1.0",
	})
	confirmReq := httptest.NewRequest(http.MethodPost, "/api/marketing/devices/confirm", bytes.NewReader(confirmBody))
	confirmReq.Header.Set("Content-Type", "application/json")
	confirmReq.Header.Set("Origin", "chrome-extension://meiyemarketingext")
	confirmRec := httptest.NewRecorder()
	router.ServeHTTP(confirmRec, confirmReq)
	if confirmRec.Code != http.StatusOK {
		t.Fatalf("device confirm failed: %d %s", confirmRec.Code, confirmRec.Body.String())
	}
	if confirmRec.Header().Get("Access-Control-Allow-Origin") != "chrome-extension://meiyemarketingext" {
		t.Fatalf("expected extension CORS header, got %q", confirmRec.Header().Get("Access-Control-Allow-Origin"))
	}
	var confirmEnv struct {
		Data struct {
			DeviceID    string `json:"deviceId"`
			DeviceToken string `json:"deviceToken"`
		} `json:"data"`
	}
	_ = json.Unmarshal(confirmRec.Body.Bytes(), &confirmEnv)

	// 4. Alice 创建真实发布任务（抖音 + 小红书双平台）
	createTaskRec := doAuthedJSON(aliceCookie, http.MethodPost, "/api/marketing/tasks", map[string]any{
		"title":          "早秋新品多平台分发",
		"idempotencyKey": "http-e2e-idem-1",
		"publishMode":    "immediate",
		"userConfirmed":  true,
		"items": []map[string]any{
			{
				"assetId":     "res:" + videoID,
				"platform":    "douyin",
				"title":       "早秋桑蚕丝衬衫穿搭实拍",
				"description": "垂顺亲肤不易皱",
				"hashtags":    []string{"早秋穿搭", "通勤衬衫"},
			},
			{
				"assetId":     "res:" + videoID,
				"platform":    "xiaohongshu",
				"title":       "早秋高质感桑蚕丝衬衫分享",
				"description": "通勤单穿叠穿都很显气质",
				"hashtags":    []string{"OOTD"},
			},
		},
	})
	if createTaskRec.Code != http.StatusOK {
		t.Fatalf("create task failed: %d %s", createTaskRec.Code, createTaskRec.Body.String())
	}
	var createEnv struct {
		Data struct {
			Task struct {
				ID string `json:"id"`
			} `json:"task"`
		} `json:"data"`
	}
	_ = json.Unmarshal(createTaskRec.Body.Bytes(), &createEnv)

	// Mallory 尝试读取或取消 Alice 的任务必须被拦截
	malloryDetail := doAuthedJSON(malloryCookie, http.MethodGet, "/api/marketing/tasks/"+createEnv.Data.Task.ID, nil)
	if malloryDetail.Code != http.StatusNotFound && malloryDetail.Code != http.StatusForbidden {
		t.Fatalf("mallory must not access alice's task: got %d", malloryDetail.Code)
	}

	// 5. 插件持 Bearer mkd_... 领取任务并通过 Range 流式拉取签名云端视频
	claimReq := httptest.NewRequest(http.MethodPost, "/api/marketing/device/tasks/claim", bytes.NewReader([]byte(`{"limit":5}`)))
	claimReq.Host = "localhost:8080"
	claimReq.Header.Set("Authorization", "Bearer "+confirmEnv.Data.DeviceToken)
	claimReq.Header.Set("Content-Type", "application/json")
	claimReq.Header.Set("X-Meiye-Extension-Version", "0.1.0")
	claimRec := httptest.NewRecorder()
	router.ServeHTTP(claimRec, claimReq)
	if claimRec.Code != http.StatusOK {
		t.Fatalf("device claim failed: %d %s", claimRec.Code, claimRec.Body.String())
	}
	var claimEnv struct {
		Data struct {
			Tasks []struct {
				TaskItemID     string `json:"taskItemId"`
				Platform       string `json:"platform"`
				VideoReference struct {
					SignedURL string `json:"signedUrl"`
				} `json:"videoReference"`
			} `json:"tasks"`
		} `json:"data"`
	}
	_ = json.Unmarshal(claimRec.Body.Bytes(), &claimEnv)
	if len(claimEnv.Data.Tasks) != 2 {
		t.Fatalf("expected 2 claimed tasks, got %d", len(claimEnv.Data.Tasks))
	}

	mediaPath := strings.TrimPrefix(claimEnv.Data.Tasks[0].VideoReference.SignedURL, "http://localhost:8080")
	rangeReq := httptest.NewRequest(http.MethodGet, mediaPath, nil)
	rangeReq.Header.Set("Origin", "https://creator.douyin.com")
	rangeReq.Header.Set("Range", "bytes=0-15")
	rangeRec := httptest.NewRecorder()
	router.ServeHTTP(rangeRec, rangeReq)
	if rangeRec.Code != http.StatusPartialContent || rangeRec.Body.Len() != 16 {
		t.Fatalf("expected 206 Partial Content (16 bytes), got code=%d len=%d", rangeRec.Code, rangeRec.Body.Len())
	}
	if rangeRec.Header().Get("Access-Control-Allow-Origin") != "https://creator.douyin.com" {
		t.Fatalf("expected creator CORS header on signed media stream")
	}

	// 6. 插件按真实状态机回传 UPLOADING -> FILLING -> WAITING_CONFIRM -> PUBLISHED（固定选择 douyin 子任务）
	firstItemID := claimEnv.Data.Tasks[0].TaskItemID
	for _, tk := range claimEnv.Data.Tasks {
		if tk.Platform == "douyin" {
			firstItemID = tk.TaskItemID
			break
		}
	}
	for seq, step := range []map[string]any{
		{"status": "UPLOADING", "progress": 45, "stageDetail": "流式上传视频中"},
		{"status": "FILLING", "progress": 80, "stageDetail": "填充标题与话题"},
		{"status": "WAITING_CONFIRM", "progress": 90, "stageDetail": "等待创作者确认点击发布"},
		{"status": "PUBLISHED", "progress": 100, "stageDetail": "创作者已确认发布", "publishedUrl": "https://www.douyin.com/video/745000123456"},
	} {
		step["callbackSeq"] = seq + 1
		rawStep, _ := json.Marshal(step)
		cbReq := httptest.NewRequest(http.MethodPost, "/api/marketing/device/tasks/"+firstItemID+"/status", bytes.NewReader(rawStep))
		cbReq.Header.Set("Authorization", "Bearer "+confirmEnv.Data.DeviceToken)
		cbReq.Header.Set("Content-Type", "application/json")
		cbRec := httptest.NewRecorder()
		router.ServeHTTP(cbRec, cbReq)
		if cbRec.Code != http.StatusOK {
			t.Fatalf("status callback %v failed: %d %s", step["status"], cbRec.Code, cbRec.Body.String())
		}
	}

	detailRec := doAuthedJSON(aliceCookie, http.MethodGet, "/api/marketing/tasks/"+createEnv.Data.Task.ID, nil)
	if !strings.Contains(detailRec.Body.String(), "https://www.douyin.com/video/745000123456") {
		t.Fatalf("expected publishedUrl persisted in task detail: %s", detailRec.Body.String())
	}

	// 7. 管理后台「营销工作台」权限边界与配置读写校验
	forbidAdminRec := doAuthedJSON(aliceCookie, http.MethodGet, "/api/admin/marketing-workbench", nil)
	if forbidAdminRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-admin accessing /api/admin/marketing-workbench, got %d", forbidAdminRec.Code)
	}

	if err := db.Create(&model.User{ID: "admin1", Username: "admin1", DisplayName: "ADMIN", Role: model.UserRoleAdmin, Status: model.UserStatusActive}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.AuthSession{ID: "sess-admin1", UserID: "admin1", TokenHash: auth.HashToken("tok-admin1"), ExpiresAt: time.Now().Add(2 * time.Hour)}).Error; err != nil {
		t.Fatal(err)
	}
	adminCookie := &http.Cookie{Name: service.SessionCookieName, Value: "sess-admin1.tok-admin1"}

	getAdminRec := doAuthedJSON(adminCookie, http.MethodGet, "/api/admin/marketing-workbench", nil)
	if getAdminRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for admin GET /api/admin/marketing-workbench, got %d: %s", getAdminRec.Code, getAdminRec.Body.String())
	}

	pubCfgRec := doAuthedJSON(aliceCookie, http.MethodGet, "/api/marketing/config", nil)
	if pubCfgRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for GET /api/marketing/config, got %d: %s", pubCfgRec.Code, pubCfgRec.Body.String())
	}

	// 8. 扩展自动更新元数据、公开下载包与心跳更新提示校验
	latestReq := httptest.NewRequest(http.MethodGet, "/api/marketing/extension/latest", nil)
	latestReq.Header.Set("Origin", "chrome-extension://testext")
	latestRec := httptest.NewRecorder()
	router.ServeHTTP(latestRec, latestReq)
	if latestRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for GET /api/marketing/extension/latest, got %d: %s", latestRec.Code, latestRec.Body.String())
	}
	if latestRec.Header().Get("Access-Control-Allow-Origin") != "chrome-extension://testext" {
		t.Fatalf("expected extension CORS header on /extension/latest")
	}
	var latestEnv struct {
		Code int `json:"code"`
		Data struct {
			LatestVersion   string   `json:"latestVersion"`
			PackageFileName string   `json:"packageFileName"`
			PackageSha256   string   `json:"packageSha256"`
			Highlights      []string `json:"highlights"`
			DownloadURL     string   `json:"downloadUrl"`
		} `json:"data"`
	}
	if err := json.Unmarshal(latestRec.Body.Bytes(), &latestEnv); err != nil {
		t.Fatal(err)
	}
	if latestEnv.Data.LatestVersion != "0.3.1" || latestEnv.Data.PackageSha256 == "" || len(latestEnv.Data.Highlights) == 0 {
		t.Fatalf("unexpected /extension/latest payload: %s", latestRec.Body.String())
	}

	dlReq := httptest.NewRequest(http.MethodGet, "/api/marketing/extension/download", nil)
	dlRec := httptest.NewRecorder()
	router.ServeHTTP(dlRec, dlReq)
	if dlRec.Code != http.StatusOK || dlRec.Header().Get("Content-Type") != "application/zip" {
		t.Fatalf("expected 200 application/zip on /extension/download, got code=%d ct=%s", dlRec.Code, dlRec.Header().Get("Content-Type"))
	}
	if !strings.Contains(dlRec.Header().Get("Content-Disposition"), "meiye-marketing-assistant-v0.3.1.zip") {
		t.Fatalf("expected v0.3.1 filename in Content-Disposition, got %s", dlRec.Header().Get("Content-Disposition"))
	}
	zipBytes := dlRec.Body.Bytes()
	if len(zipBytes) < 4 || string(zipBytes[:4]) != "PK\x03\x04" {
		t.Fatalf("downloaded payload missing ZIP magic bytes")
	}
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		t.Fatalf("downloaded zip failed archive/zip validation: %v", err)
	}
	var foundManifest, foundUpdateChecker bool
	for _, f := range zr.File {
		if f.Name == "meiye-marketing-assistant/manifest.json" {
			foundManifest = true
		}
		if f.Name == "meiye-marketing-assistant/services/update-checker.js" {
			foundUpdateChecker = true
		}
	}
	if !foundManifest || !foundUpdateChecker {
		t.Fatalf("embedded zip missing required entries: manifest=%v updateChecker=%v", foundManifest, foundUpdateChecker)
	}

	for _, tc := range []struct {
		ver  string
		want bool
	}{
		{"0.1.0", true},
		{"0.2.0", true},
		{"0.3.0", true},
		{"0.3.1", false},
	} {
		pingReq := httptest.NewRequest(http.MethodGet, "/api/marketing/device/ping", nil)
		pingReq.Header.Set("Authorization", "Bearer "+confirmEnv.Data.DeviceToken)
		pingReq.Header.Set("X-Meiye-Extension-Version", tc.ver)
		pingRec := httptest.NewRecorder()
		router.ServeHTTP(pingRec, pingReq)
		if pingRec.Code != http.StatusOK {
			t.Fatalf("ping failed for v%s: %d %s", tc.ver, pingRec.Code, pingRec.Body.String())
		}
		var pingEnv struct {
			Data struct {
				LatestExtensionVersion string `json:"latestExtensionVersion"`
				UpdateAvailable        bool   `json:"updateAvailable"`
			} `json:"data"`
		}
		if err := json.Unmarshal(pingRec.Body.Bytes(), &pingEnv); err != nil {
			t.Fatal(err)
		}
		if pingEnv.Data.LatestExtensionVersion != "0.3.1" || pingEnv.Data.UpdateAvailable != tc.want {
			t.Fatalf("ping v%s: got latest=%s updateAvailable=%v, want %v", tc.ver, pingEnv.Data.LatestExtensionVersion, pingEnv.Data.UpdateAvailable, tc.want)
		}
	}

	// 9. 大屏封面持久化、非空指标合并保留与实时刷新端点校验
	unauthRefresh := httptest.NewRequest(http.MethodPost, "/api/marketing/dashboard/refresh-works", bytes.NewReader([]byte("{}")))
	unauthRefreshRec := httptest.NewRecorder()
	router.ServeHTTP(unauthRefreshRec, unauthRefresh)
	if unauthRefreshRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated POST /dashboard/refresh-works, got %d", unauthRefreshRec.Code)
	}

	// 首次保存带播放量与站内封面的作品数据
	metricViews := int64(12677)
	metricLikes := int64(144)
	metricComments := int64(76)
	metricFavs := int64(4)
	metricShares := int64(13)
	coverImgURL := "/api/resources/" + videoID + "/file"
	saveMetricRec := doAuthedJSON(aliceCookie, http.MethodPost, "/api/marketing/analytics/metrics", map[string]any{
		"metrics": []map[string]any{
			{
				"platform":       "douyin",
				"assetTitle":     "软萌躲猫猫小象测试",
				"externalPostId": "745000123456",
				"publishedUrl":   "https://www.douyin.com/video/745000123456",
				"coverUrl":       coverImgURL,
				"sourceType":     "creator_assist",
				"views":          metricViews,
				"likes":          metricLikes,
				"comments":       metricComments,
				"favorites":      metricFavs,
				"shares":         metricShares,
			},
		},
	})
	if saveMetricRec.Code != http.StatusOK {
		t.Fatalf("save metric failed: %d %s", saveMetricRec.Code, saveMetricRec.Body.String())
	}

	// 二次更新模拟公开页刷新：views=nil 且 coverUrl=""，应保留原播放量与原封面并更新赞/评
	updateMetricRec := doAuthedJSON(aliceCookie, http.MethodPost, "/api/marketing/analytics/metrics", map[string]any{
		"metrics": []map[string]any{
			{
				"platform":       "douyin",
				"assetTitle":     "软萌躲猫猫小象测试",
				"externalPostId": "745000123456",
				"publishedUrl":   "https://www.douyin.com/video/745000123456",
				"sourceType":     "creator_assist",
				"views":          nil,
				"likes":          155,
				"comments":       80,
				"favorites":      nil,
				"shares":         nil,
			},
		},
	})
	if updateMetricRec.Code != http.StatusOK {
		t.Fatalf("update metric failed: %d %s", updateMetricRec.Code, updateMetricRec.Body.String())
	}

	dashRec := doAuthedJSON(aliceCookie, http.MethodGet, "/api/marketing/dashboard", nil)
	if dashRec.Code != http.StatusOK {
		t.Fatalf("dashboard failed: %d %s", dashRec.Code, dashRec.Body.String())
	}
	var dashEnv struct {
		Data struct {
			HeroEpisodes []struct {
				CoverURL          string `json:"coverUrl"`
				TotalViews        *int64 `json:"totalViews"`
				TotalLikes        *int64 `json:"totalLikes"`
				TotalComments     *int64 `json:"totalComments"`
				TotalFavorites    *int64 `json:"totalFavorites"`
				TotalShares       *int64 `json:"totalShares"`
				LatestCollectedAt string `json:"latestCollectedAt"`
			} `json:"heroEpisodes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(dashRec.Body.Bytes(), &dashEnv); err != nil {
		t.Fatal(err)
	}
	if len(dashEnv.Data.HeroEpisodes) == 0 {
		t.Fatalf("expected hero episode in dashboard")
	}
	ep := dashEnv.Data.HeroEpisodes[0]
	if ep.CoverURL == "" || !strings.HasPrefix(ep.CoverURL, coverImgURL) {
		t.Fatalf("expected hero coverUrl starting with %s, got %q", coverImgURL, ep.CoverURL)
	}
	if ep.TotalViews == nil || *ep.TotalViews != 12677 {
		t.Fatalf("expected preserved views=12677, got %v", ep.TotalViews)
	}
	if ep.TotalLikes == nil || *ep.TotalLikes != 155 || ep.TotalComments == nil || *ep.TotalComments != 80 {
		t.Fatalf("expected updated likes=155 comments=80, got likes=%v comments=%v", ep.TotalLikes, ep.TotalComments)
	}
	if ep.TotalFavorites == nil || *ep.TotalFavorites != 4 || ep.TotalShares == nil || *ep.TotalShares != 13 {
		t.Fatalf("expected preserved favorites=4 shares=13, got fav=%v shares=%v", ep.TotalFavorites, ep.TotalShares)
	}
	if ep.LatestCollectedAt == "" {
		t.Fatalf("expected non-empty latestCollectedAt")
	}
}
