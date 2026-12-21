package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"image/jpeg"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"yingce/backend/internal/database"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	_ "modernc.org/sqlite"
)

func setupMarketingTestService(t *testing.T) (*Service, *gorm.DB, string) {
	t.Helper()
	t.Setenv("AI_MODE", "mock")
	t.Setenv("MEIYE_MARKETING_TICKET_SECRET", "unit-test-marketing-secret-key-20261218")
	db, err := gorm.Open(sqlite.Dialector{DriverName: "sqlite", DSN: "file:" + newID() + "?mode=memory&cache=shared"}, &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(database.Models()...); err != nil {
		t.Fatal(err)
	}
	if err := database.MigrateMarketingSchema(db); err != nil {
		t.Fatal(err)
	}
	dataDir := t.TempDir()
	for _, u := range []model.User{
		{ID: "user-alice", Username: "alice", DisplayName: "Alice 电商运营", Status: model.UserStatusActive},
		{ID: "user-bob", Username: "bob", DisplayName: "Bob 独立卖家", Status: model.UserStatusActive},
	} {
		if err := db.Create(&u).Error; err != nil {
			t.Fatal(err)
		}
	}
	svc := &Service{
		repo:          repository.New(db),
		dataDir:       dataDir,
		activeCancels: make(map[string]context.CancelFunc),
	}
	return svc, db, dataDir
}

func seedMarketingTestVideoResource(t *testing.T, db *gorm.DB, dataDir, ownerKey, resID string, content []byte) model.Resource {
	t.Helper()
	objKey := filepath.ToSlash(filepath.Join("users", ownerKey, "video", resID+".mp4"))
	fullPath := filepath.Join(dataDir, "resources", filepath.FromSlash(objKey))
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fullPath, content, 0o644); err != nil {
		t.Fatal(err)
	}
	res := model.Resource{
		ID:         resID,
		UserID:     ownerKey,
		Kind:       "video",
		Status:     model.ResourceStatusReady,
		Provider:   "local",
		ObjectKey:  objKey,
		MimeType:   "video/mp4",
		Size:       int64(len(content)),
		Width:      1080,
		Height:     1920,
		DurationMs: 18500,
		CreatedAt:  time.Now().UTC(),
		UpdatedAt:  time.Now().UTC(),
	}
	if err := db.Create(&res).Error; err != nil {
		t.Fatal(err)
	}
	return res
}

func TestMarketingUnifiedVideoAssetsAndIsolation(t *testing.T) {
	svc, db, dataDir := setupMarketingTestService(t)

	// Alice 的视频复刻作品（含商品卖点与分镜剧本）+ AI短剧成片
	seedMarketingTestVideoResource(t, db, dataDir, "user-alice", "res-alice-rep", []byte("fake-mp4-alice-rep"))
	seedMarketingTestVideoResource(t, db, dataDir, "user-alice", "res-alice-drama", []byte("fake-mp4-alice-drama"))
	// Bob 的普通视频生成作品
	seedMarketingTestVideoResource(t, db, dataDir, "user-bob", "res-bob-vid", []byte("fake-mp4-bob"))

	if err := db.Create(&model.VideoReplicationProject{
		ID:             "vrp-alice-1",
		UserID:         "user-alice",
		Title:          "氨基酸洁面慕斯种草视频",
		VideoType:      "product",
		Prompt:         "清晨浴室自然光展示洁面慕斯绵密泡沫",
		Status:         model.VideoReplicationStatusCompleted,
		AnalysisJSON:   `{"product":{"name":"山茶花氨基酸洁面慕斯","material":"绵密微米泡泡泵头","targetAudience":"敏感肌与通勤人群","sellingPoints":["一按出泡","温和净澈不紧绷"]}}`,
		StoryboardJSON: `{"summary":"前3秒出泡特写，中段上脸清洁，结尾清爽水润展示","shots":[{"description":"特写按压泵头涌出绵密泡沫","dialogue":"早八人洗脸真的省太多时间了"}]}`,
		CreatedAt:      time.Now().UTC(),
		UpdatedAt:      time.Now().UTC(),
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.VideoReplicationOutput{
		ID:             "vro-alice-1",
		ProjectID:      "vrp-alice-1",
		UserID:         "user-alice",
		IdempotencyKey: "idem-vro-1",
		Mode:           "native",
		Status:         "succeeded",
		ResourceID:     "res-alice-rep",
		DurationMs:     18500,
		CreatedAt:      time.Now().UTC(),
		UpdatedAt:      time.Now().UTC(),
	}).Error; err != nil {
		t.Fatal(err)
	}

	if err := db.Create(&model.Project{
		ID:     "proj-drama-1",
		UserID: "user-alice",
		Name:   "外婆的第十八次返场",
		Status: model.ProjectStatusActive,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.DramaEpisode{
		ID:              "ep-alice-1",
		ProjectID:       "proj-drama-1",
		Number:          1,
		Title:           "热汤面开场",
		Synopsis:        "深夜面馆一碗热汤面引出温情重逢",
		Hook:            "第18次推开门时，锅里的汤还在沸腾",
		FinalResourceID: "res-alice-drama",
		DurationMs:      45000,
		UpdatedAt:       time.Now().UTC(),
	}).Error; err != nil {
		t.Fatal(err)
	}

	aliceAssets, err := svc.ListMarketingAssets("user-alice", "", MarketingAssetQuery{})
	if err != nil {
		t.Fatalf("ListMarketingAssets alice failed: %v", err)
	}
	if len(aliceAssets) != 2 {
		t.Fatalf("expected 2 assets for alice, got %d", len(aliceAssets))
	}

	// 验证通过 projectId 快捷别名可直接解析出携带商品卖点与剧本的资产
	resolved, err := svc.ResolveMarketingAsset("user-alice", "", "vrp-alice-1")
	if err != nil {
		t.Fatalf("ResolveMarketingAsset by projectId failed: %v", err)
	}
	if resolved.ProductInfo.Name != "山茶花氨基酸洁面慕斯" || len(resolved.ProductInfo.SellingPoints) != 2 {
		t.Fatalf("unexpected productInfo: %+v", resolved.ProductInfo)
	}
	if resolved.Script.Summary == "" || len(resolved.Script.Shots) == 0 {
		t.Fatalf("expected script info extracted, got %+v", resolved.Script)
	}

	// 验证严格跨用户隔离：Bob 无法读取或发布 Alice 的任何视频
	if _, err := svc.ResolveMarketingAsset("user-bob", "", resolved.AssetID); err == nil {
		t.Fatalf("expected cross-user asset resolution to be forbidden")
	}
}

func TestMarketingDevicePairingMediaStreamAndTaskLifecycle(t *testing.T) {
	svc, db, dataDir := setupMarketingTestService(t)
	videoPayload := []byte("0123456789-real-cloud-mp4-stream-bytes-for-extension")
	seedMarketingTestVideoResource(t, db, dataDir, "user-alice", "res-stream-1", videoPayload)

	// 1. 一次性设备配对与防重放
	ticket, err := svc.CreateMarketingDevicePairing("user-alice", "")
	if err != nil {
		t.Fatalf("CreateMarketingDevicePairing failed: %v", err)
	}
	dev1, err := svc.ConfirmMarketingDevicePairing(MarketingDeviceConfirmRequest{
		PairingCode:      ticket.PairingCode,
		DeviceName:       "Alice Chrome 工作机",
		BrowserType:      "Chrome",
		ExtensionVersion: "0.1.0",
		ExtensionOrigin:  "chrome-extension://abcdefghijklmnopqrstuvwxyzabcdef",
	})
	if err != nil {
		t.Fatalf("ConfirmMarketingDevicePairing failed: %v", err)
	}
	// 第二次重放同一配对码必须拒绝
	if _, err := svc.ConfirmMarketingDevicePairing(MarketingDeviceConfirmRequest{
		PairingCode:      ticket.PairingCode,
		DeviceName:       "Replay Attacker",
		BrowserType:      "Chrome",
		ExtensionVersion: "0.1.0",
	}); err == nil {
		t.Fatalf("expected second use of one-time pairing code to fail")
	}

	// 再配对第二台设备验证并发认领互斥
	ticket2, _ := svc.CreateMarketingDevicePairing("user-alice", "")
	dev2, err := svc.ConfirmMarketingDevicePairing(MarketingDeviceConfirmRequest{
		PairingCode:      ticket2.PairingCode,
		DeviceName:       "Alice Edge 备用机",
		BrowserType:      "Edge",
		ExtensionVersion: "0.1.0",
	})
	if err != nil {
		t.Fatalf("second device pair failed: %v", err)
	}

	// 2. AI 多平台文案生成 + 锁定字段保护
	copyRes, err := svc.GenerateMarketingCopywriting(context.Background(), "user-alice", "", MarketingCopywritingRequest{
		AssetID:       "res:res-stream-1",
		Platforms:     []string{"douyin", "xiaohongshu", "wechat_channels", "youtube"},
		ProductName:   "便携挂耳咖啡礼盒",
		SellingPoints: []string{"中深烘焙坚果香", "独立氮气保鲜"},
		ExistingContent: map[string]MarketingExistingPlatformCopy{
			"xiaohongshu": {
				Title:        "我手动锁定的小红书专属标题",
				Description:  "原描述",
				LockedFields: []string{"title"},
			},
		},
	})
	if err != nil {
		t.Fatalf("GenerateMarketingCopywriting failed: %v", err)
	}
	if len(copyRes.Items) != 4 || copyRes.VisionAnalyzed {
		t.Fatalf("unexpected copywriting response: %+v", copyRes)
	}
	for _, it := range copyRes.Items {
		if it.Platform == "xiaohongshu" && it.Title != "我手动锁定的小红书专属标题" {
			t.Fatalf("locked title was overwritten: %s", it.Title)
		}
	}

	// 3. 关联账号并校验同一设备同平台多账号防发错拦截
	accView, _, err := svc.ConnectMarketingAccount("user-alice", "", MarketingConnectAccountRequest{
		Platform:          "douyin",
		ConnectionType:    model.MarketingConnectionBrowserAssisted,
		AccountIdentifier: "dy_brand_01",
		Nickname:          "美业官方旗舰号",
		DeviceID:          dev1.DeviceID,
		VerifiedLoggedIn:  true,
	})
	if err != nil {
		t.Fatalf("ConnectMarketingAccount failed: %v", err)
	}
	if _, _, err := svc.ConnectMarketingAccount("user-alice", "", MarketingConnectAccountRequest{
		Platform:          "douyin",
		ConnectionType:    model.MarketingConnectionBrowserAssisted,
		AccountIdentifier: "dy_brand_02",
		Nickname:          "第二个抖音号",
		DeviceID:          dev1.DeviceID,
	}); err == nil {
		t.Fatalf("expected same-browser-profile second account on same platform to be blocked with guidance")
	}

	// 4. 未经用户确认弹窗禁止创建任务；确认后幂等创建多平台独立子任务
	if _, err := svc.CreateMarketingPublishTask("user-alice", "", CreateMarketingPublishTaskRequest{
		IdempotencyKey: "pub-idem-001",
		UserConfirmed:  false,
		Items: []CreateMarketingTaskItemInput{
			{AssetID: "res:res-stream-1", Platform: "douyin", AccountID: accView.ID, Title: "挂耳咖啡日常冲泡", Description: "三步冲出一杯坚果风味手冲"},
		},
	}); err == nil {
		t.Fatalf("expected unconfirmed publish task creation to be rejected")
	}

	taskReq := CreateMarketingPublishTaskRequest{
		IdempotencyKey: "pub-idem-001",
		PublishMode:    "immediate",
		UserConfirmed:  true,
		Items: []CreateMarketingTaskItemInput{
			{AssetID: "res:res-stream-1", Platform: "douyin", AccountID: accView.ID, Title: "挂耳咖啡日常冲泡", Description: "三步冲出一杯坚果风味手冲", Hashtags: []string{"挂耳咖啡", "早八日常"}},
			{AssetID: "res:res-stream-1", Platform: "xiaohongshu", Title: "办公室三分钟手冲挂耳分享", Description: "独立氮气锁鲜包装，撕开就能闻到香气", Hashtags: []string{"咖啡日常", "好物分享"}},
		},
	}
	createdTask, err := svc.CreateMarketingPublishTask("user-alice", "", taskReq)
	if err != nil {
		t.Fatalf("CreateMarketingPublishTask failed: %v", err)
	}
	dupTask, err := svc.CreateMarketingPublishTask("user-alice", "", taskReq)
	if err != nil || dupTask.ID != createdTask.ID {
		t.Fatalf("expected idempotent task creation to return same task ID")
	}

	// 5. 插件认领任务 + 短时签名云端视频流读取 + 另一台设备并发防抢单
	authDev1, err := svc.AuthenticateMarketingDevice("Bearer "+dev1.DeviceToken, "0.1.0")
	if err != nil {
		t.Fatalf("AuthenticateMarketingDevice dev1 failed: %v", err)
	}
	claimed1, err := svc.ClaimMarketingDeviceTasks(authDev1, 5, "https://meiyeai.cn")
	if err != nil || len(claimed1) != 2 {
		t.Fatalf("expected dev1 to claim 2 items, got %d (err=%v)", len(claimed1), err)
	}

	authDev2, _ := svc.AuthenticateMarketingDevice("Bearer "+dev2.DeviceToken, "0.1.0")
	claimed2, err := svc.ClaimMarketingDeviceTasks(authDev2, 5, "https://meiyeai.cn")
	if err != nil || len(claimed2) != 0 {
		t.Fatalf("expected dev2 to claim 0 items while dev1 holds active lease, got %d", len(claimed2))
	}

	// 验证签名媒体票据可真实读取完整视频字节，且篡改签名立刻拒绝
	ticketPart := strings.TrimPrefix(claimed1[0].VideoReference.SignedURL, "https://meiyeai.cn/api/marketing/device/media/")
	stream, _, err := svc.OpenMarketingMediaByTicket(ticketPart, "")
	if err != nil {
		t.Fatalf("OpenMarketingMediaByTicket failed: %v", err)
	}
	gotBytes, _ := io.ReadAll(stream.Body)
	stream.Body.Close()
	if string(gotBytes) != string(videoPayload) {
		t.Fatalf("streamed video bytes mismatch: got %q", string(gotBytes))
	}
	if _, _, err := svc.OpenMarketingMediaByTicket(ticketPart+"tamper", ""); err == nil {
		t.Fatalf("expected tampered media ticket to fail verification")
	}

	// 6. 状态回传门禁：无作品链接回传 PUBLISHED 必须降级为 UNKNOWN，且 UNKNOWN 未经人工确认禁止盲目重试！
	dyItemID := claimed1[0].TaskItemID
	xhsItemID := claimed1[1].TaskItemID

	_, err = svc.ReportMarketingDeviceTaskStatus(authDev1, dyItemID, DeviceTaskStatusCallbackRequest{
		Status:      model.PublishStatusWaitingConfirm,
		Progress:    95,
		StageDetail: "抖音视频与封面已填好，等待创作者点击发布",
		CallbackSeq: 1,
	})
	if err != nil {
		t.Fatalf("Report WAITING_CONFIRM failed: %v", err)
	}

	// 尝试无链接伪报 PUBLISHED -> 自动转为 UNKNOWN
	reportedUnknown, err := svc.ReportMarketingDeviceTaskStatus(authDev1, dyItemID, DeviceTaskStatusCallbackRequest{
		Status:      model.PublishStatusPublished,
		Progress:    100,
		CallbackSeq: 2,
	})
	if err != nil {
		t.Fatalf("Report unverified PUBLISHED failed: %v", err)
	}
	if reportedUnknown.Status != model.PublishStatusUnknown {
		t.Fatalf("expected unverified PUBLISHED without URL to become UNKNOWN, got %s", reportedUnknown.Status)
	}

	// 未勾选核实确认时禁止重试 UNKNOWN 子任务，防止重复发帖
	if _, err := svc.RetryMarketingPublishTaskItem("user-alice", "", dyItemID, RetryMarketingTaskItemRequest{ConfirmedNotPublishedOnPlatform: false}); err == nil {
		t.Fatalf("expected retry on UNKNOWN without platform check confirmation to fail")
	}

	// 用户核实并回填真实链接 -> PUBLISHED；小红书标记 FAILED -> 主任务聚合为 PARTIAL_SUCCESS
	if _, err := svc.VerifyMarketingTaskItemManual("user-alice", "", dyItemID, VerifyTaskItemManualRequest{
		Outcome:      "published",
		PublishedURL: "https://www.douyin.com/video/7430001122334455",
	}); err != nil {
		t.Fatalf("VerifyMarketingTaskItemManual failed: %v", err)
	}
	if _, err := svc.ReportMarketingDeviceTaskStatus(authDev1, xhsItemID, DeviceTaskStatusCallbackRequest{
		Status:       model.PublishStatusFailed,
		ErrorCode:    "UPLOAD_INTERRUPTED",
		ErrorMessage: "小红书上传标签页被用户关闭",
		CallbackSeq:  1,
	}); err != nil {
		t.Fatalf("Report FAILED on xhs failed: %v", err)
	}

	detail, err := svc.GetMarketingPublishTaskDetail("user-alice", "", createdTask.ID)
	if err != nil {
		t.Fatalf("GetMarketingPublishTaskDetail failed: %v", err)
	}
	if detail.Status != model.PublishAggregatePartialSuccess {
		t.Fatalf("expected aggregate PARTIAL_SUCCESS, got %s", detail.Status)
	}

	// 7. 运营数据空值真实性与 AI 复盘无数据保护
	if _, err := svc.GenerateMarketingAIReview(context.Background(), "user-alice", "", MarketingAIReviewRequest{RangeDays: 7}); err == nil {
		t.Fatalf("expected AI review to refuse when no real metrics exist")
	}
	views := int64(12850)
	likes := int64(640)
	savedMetrics, err := svc.RecordMarketingMetricsBatch("user-alice", "", []RecordMarketingMetricInput{
		{
			TaskItemID:  dyItemID,
			Platform:    "douyin",
			ProductName: "便携挂耳咖啡礼盒",
			SourceType:  "creator_assist",
			Views:       &views,
			Likes:       &likes,
			// Comments / Favorites / Shares 故意保持 nil（未采集），验证绝不被写成 0！
		},
	})
	if err != nil || len(savedMetrics) != 1 {
		t.Fatalf("RecordMarketingMetricsBatch failed: %v", err)
	}
	if savedMetrics[0].Comments != nil || savedMetrics[0].Favorites != nil || savedMetrics[0].Shares != nil {
		t.Fatalf("expected uncollected metric fields to remain nil, got %+v", savedMetrics[0])
	}
	analytics, err := svc.GetMarketingAnalytics("user-alice", "", MarketingAnalyticsQuery{RangeDays: 30})
	if err != nil || !analytics.HasRealData || analytics.TotalComments != nil {
		t.Fatalf("expected analytics TotalComments to remain nil when uncollected, got %+v", analytics)
	}
	review, err := svc.GenerateMarketingAIReview(context.Background(), "user-alice", "", MarketingAIReviewRequest{RangeDays: 30})
	if err != nil || review.BasedOnRecords != 1 {
		t.Fatalf("GenerateMarketingAIReview with real data failed: %v", err)
	}
}

func TestMarketingDashboardOverviewHonestyBackfillAndInsights(t *testing.T) {
	svc, db, dataDir := setupMarketingTestService(t)
	seedMarketingTestVideoResource(t, db, dataDir, "user-alice", "res-dash-v1", []byte("dash-mp4"))

	// 1. 初始无任何粉丝与发布记录时：总粉丝必须为 nil，绝不虚构任何涨粉与结论
	emptyDash, err := svc.GetMarketingDashboardOverview("user-alice", "", "Asia/Shanghai")
	if err != nil {
		t.Fatalf("GetMarketingDashboardOverview empty failed: %v", err)
	}
	if emptyDash.Followers.TotalFollowers != nil || emptyDash.Followers.TodayNet != nil || len(emptyDash.Insights) != 0 {
		t.Fatalf("expected strictly empty followers & insights without fake defaults, got %+v", emptyDash.Followers)
	}

	// 2. 单日首次登记抖音粉丝：有总数，但因无前日快照，TodayNet / WeekNet 必须保持 nil（不伪装为 +0）
	loc, _ := time.LoadLocation("Asia/Shanghai")
	nowLocal := time.Now().In(loc)
	todayStr := nowLocal.Format("2006-01-02")
	dyTotal := int64(12863)
	if _, err := svc.RecordMarketingFollowerSnapshots("user-alice", "", []RecordMarketingFollowerInput{
		{Platform: "douyin", SnapshotDay: todayStr, TotalFollowers: &dyTotal},
	}); err != nil {
		t.Fatalf("RecordMarketingFollowerSnapshots single day failed: %v", err)
	}
	singleDash, err := svc.GetMarketingDashboardOverview("user-alice", "", "Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	if singleDash.Followers.TotalFollowers == nil || *singleDash.Followers.TotalFollowers != 12863 {
		t.Fatalf("expected total 12863, got %+v", singleDash.Followers.TotalFollowers)
	}
	if singleDash.Followers.TodayNet != nil || singleDash.Followers.WeekNet != nil {
		t.Fatalf("expected TodayNet/WeekNet nil on single snapshot day, got today=%v week=%v", singleDash.Followers.TodayNet, singleDash.Followers.WeekNet)
	}

	// 3. 测试 B 站「当日实测总数 + 仅每日净增历史」向前反推（对齐麦田 saveFollowers 算法）与小红书 7 日实测涨粉
	biliTotal := int64(16136)
	biliTodayNet := int64(39)
	biliHist := make([]FollowerHistoryDayInput, 0, 8)
	for back := 1; back <= 7; back++ {
		net := int64(25)
		biliHist = append(biliHist, FollowerHistoryDayInput{
			Day: nowLocal.AddDate(0, 0, -back).Format("2006-01-02"),
			Net: &net,
		})
	}
	xhsTotal := int64(19475)
	xhs7Ago := int64(19219) // 7日涨粉 +256
	xhs1Ago := int64(19435) // 今日涨粉 +40
	if _, err := svc.RecordMarketingFollowerSnapshots("user-alice", "", []RecordMarketingFollowerInput{
		{Platform: "bilibili", SnapshotDay: todayStr, TotalFollowers: &biliTotal, TodayNet: &biliTodayNet, History: biliHist},
		{Platform: "xiaohongshu", SnapshotDay: todayStr, TotalFollowers: &xhsTotal},
		{Platform: "xiaohongshu", SnapshotDay: nowLocal.AddDate(0, 0, -1).Format("2006-01-02"), TotalFollowers: &xhs1Ago},
		{Platform: "xiaohongshu", SnapshotDay: nowLocal.AddDate(0, 0, -7).Format("2006-01-02"), TotalFollowers: &xhs7Ago},
	}); err != nil {
		t.Fatalf("RecordMarketingFollowerSnapshots backfill failed: %v", err)
	}

	// 4. 创建跨平台发布任务并录入抖音 + 小红书 + YouTube 真实作品数据，验证大屏首卡、规则归因结论与跨用户隔离
	task, err := svc.CreateMarketingPublishTask("user-alice", "", CreateMarketingPublishTaskRequest{
		Title:          "10 个 Bot 组成的编辑部｜口播稿从 2 小时到 20 分钟",
		IdempotencyKey: "dash-idem-001",
		PublishMode:    "immediate",
		UserConfirmed:  true,
		Items: []CreateMarketingTaskItemInput{
			{AssetID: "res:res-dash-v1", Platform: "douyin", Title: "10个Bot组成的编辑部", Description: "口播提效实录"},
			{AssetID: "res:res-dash-v1", Platform: "xiaohongshu", Title: "10个Bot组成的编辑部", Description: "口播提效实录"},
			{AssetID: "res:res-dash-v1", Platform: "youtube", Title: "10 AI Bots Editorial Room", Description: "Workflow breakdown"},
		},
	})
	if err != nil {
		t.Fatalf("CreateMarketingPublishTask failed: %v", err)
	}
	var dyID, xhsID, ytID string
	for _, it := range task.Items {
		switch it.Platform {
		case "douyin":
			dyID = it.ID
		case "xiaohongshu":
			xhsID = it.ID
		case "youtube":
			ytID = it.ID
		}
	}
	vDy, lDy, vXhs, lXhs, fXhs, vYt, lYt := int64(2245), int64(70), int64(1177), int64(90), int64(52), int64(202), int64(3)
	if _, err := svc.RecordMarketingMetricsBatch("user-alice", "", []RecordMarketingMetricInput{
		{TaskItemID: dyID, Platform: "douyin", SourceType: "creator_assist", Views: &vDy, Likes: &lDy},
		{TaskItemID: xhsID, Platform: "xiaohongshu", SourceType: "creator_assist", Views: &vXhs, Likes: &lXhs, Favorites: &fXhs},
		{TaskItemID: ytID, Platform: "youtube", SourceType: "creator_assist", Views: &vYt, Likes: &lYt},
	}); err != nil {
		t.Fatalf("RecordMarketingMetricsBatch failed: %v", err)
	}

	fullDash, err := svc.GetMarketingDashboardOverview("user-alice", "", "Asia/Shanghai")
	if err != nil {
		t.Fatalf("GetMarketingDashboardOverview full failed: %v", err)
	}
	// 总粉丝 = 12863 + 16136 + 19475 = 48474
	if fullDash.Followers.TotalFollowers == nil || *fullDash.Followers.TotalFollowers != 48474 {
		t.Fatalf("expected combined followers 48474, got %+v", fullDash.Followers.TotalFollowers)
	}
	// 今日涨粉 = B站 +39 + 小红书 +40 = +79（抖音无昨日快照不参与虚构加减）
	if fullDash.Followers.TodayNet == nil || *fullDash.Followers.TodayNet != 79 {
		t.Fatalf("expected TodayNet +79, got %+v", fullDash.Followers.TodayNet)
	}
	// 首页大卡只有单日采样，ThreeDayDelta.Mode 应为 first_day
	if len(fullDash.HeroEpisodes) != 1 || fullDash.HeroEpisodes[0].ThreeDayDelta.Mode != "first_day" {
		t.Fatalf("expected hero episode with first_day delta mode, got %+v", fullDash.HeroEpisodes)
	}
	if fullDash.HeroEpisodes[0].Subtitle != "口播稿从 2 小时到 20 分钟" {
		t.Fatalf("expected split subtitle, got %q", fullDash.HeroEpisodes[0].Subtitle)
	}
	// 规则结论应包含 涨粉(小红书 +256)、播放(抖音最高)、互动(小红书最高 vs YouTube最低)、收藏(小红书)
	tags := make(map[string]bool)
	for _, ins := range fullDash.Insights {
		tags[ins.Tag] = true
	}
	for _, expectedTag := range []string{"涨粉", "播放", "互动", "收藏"} {
		if !tags[expectedTag] {
			t.Fatalf("expected rule insight tag %q in %+v", expectedTag, fullDash.Insights)
		}
	}

	// Bob 跨用户隔离校验
	bobDash, err := svc.GetMarketingDashboardOverview("user-bob", "", "Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	if bobDash.Followers.TotalFollowers != nil || len(bobDash.HeroEpisodes) != 0 {
		t.Fatalf("expected user-bob isolated from user-alice dashboard data")
	}

	// 5. 回归验证：微信视频号 (wechat-channels / wechat_channels) 30 日快照聚合、MonthNet 计算，以及无 TaskItemID 的多条手工指标同日写入
	wxTotal := int64(4601)
	wx29Ago := int64(4310)
	wx29Net := int64(9)
	if _, err := svc.RecordMarketingFollowerSnapshots("user-alice", "", []RecordMarketingFollowerInput{
		{Platform: "wechat-channels", SnapshotDay: todayStr, TotalFollowers: &wxTotal},
		{Platform: "wechat_channels", SnapshotDay: nowLocal.AddDate(0, 0, -29).Format("2006-01-02"), TotalFollowers: &wx29Ago, TodayNet: &wx29Net},
	}); err != nil {
		t.Fatalf("wechat-channels snapshot failed: %v", err)
	}
	vManual1, vManual2 := int64(609), int64(464)
	if _, err := svc.RecordMarketingMetricsBatch("user-alice", "", []RecordMarketingMetricInput{
		{Platform: "bilibili", AssetTitle: "手工独立作品A", SourceType: "manual_entry", Views: &vManual1},
		{Platform: "wechat-channels", AssetTitle: "手工独立作品B", SourceType: "manual_entry", Views: &vManual2},
	}); err != nil {
		t.Fatalf("multiple manual metrics without taskItemId on same day failed: %v", err)
	}
	wxDash, err := svc.GetMarketingDashboardOverview("user-alice", "", "Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	// 总粉丝 = 48474 + 4601 = 53075，近 30 天涨粉 = 4601 - (4310 - 9) = +300
	if wxDash.Followers.TotalFollowers == nil || *wxDash.Followers.TotalFollowers != 53075 {
		t.Fatalf("expected combined followers with wechat_channels = 53075, got %+v", wxDash.Followers.TotalFollowers)
	}
	if wxDash.Followers.MonthNet == nil || *wxDash.Followers.MonthNet != 300 {
		t.Fatalf("expected MonthNet +300 across 30-day series, got %+v", wxDash.Followers.MonthNet)
	}
}

func TestMarketingAdminWorkbenchSettingsAndAICoverGenerate(t *testing.T) {
	svc, db, dataDir := setupMarketingTestService(t)
	admin := &model.User{ID: "user-admin", Username: "admin", DisplayName: "Site Admin", Role: model.UserRoleAdmin, Status: model.UserStatusActive}
	normal := &model.User{ID: "user-alice", Username: "alice", Role: model.UserRoleUser, Status: model.UserStatusActive}
	if err := db.Create(admin).Error; err != nil {
		t.Fatal(err)
	}

	// 1. 普通用户访问管理后台配置必须拒绝
	if _, err := svc.GetAdminMarketingWorkbenchStatus(normal); err == nil {
		t.Fatalf("expected non-admin rejected from GetAdminMarketingWorkbenchStatus")
	}

	// 2. 管理员读取默认状态
	initialStatus, err := svc.GetAdminMarketingWorkbenchStatus(admin)
	if err != nil {
		t.Fatalf("GetAdminMarketingWorkbenchStatus failed: %v", err)
	}
	if !initialStatus.Setting.Enabled || len(initialStatus.Platforms) < 9 {
		t.Fatalf("unexpected initial status: %+v", initialStatus)
	}

	// 3. SSRF 防护：禁止将自定义 API 指向本机私网地址
	badSetting := initialStatus.Setting
	badSetting.Text.Source = MarketingModelSourceCustom
	badSetting.Text.CustomAPI = MarketingCustomAPIConfig{
		Protocol: "chat-completion",
		BaseURL:  "http://127.0.0.1:11434/v1",
		APIKey:   "sk-secret-local",
		Model:    "qwen",
	}
	if _, err := svc.UpdateAdminMarketingWorkbenchSetting(admin, badSetting); err == nil {
		t.Fatalf("expected SSRF private URL rejected in custom text API")
	}

	// 4. 保存自定义文本 API 与自定义图片大模型 API，校验落库 AES-GCM 加密与回显脱敏
	validSetting := initialStatus.Setting
	validSetting.DisabledPlatforms = []string{"x"}
	validSetting.Text.Source = MarketingModelSourceCustom
	validSetting.Text.SystemPromptAppend = "所有标题保持克制、客观呈现产品工艺。"
	validSetting.Text.CustomAPI = MarketingCustomAPIConfig{
		Protocol:       "chat-completion",
		BaseURL:        "https://api.openai.com/v1",
		APIKey:         "sk-proj-textSecret1234567890",
		Model:          "gpt-4.1-mini",
		SupportsVision: true,
	}
	validSetting.Cover.Source = MarketingModelSourceCustom
	validSetting.Cover.StylePrompt = "纯净高级商业摄影棚背景"
	validSetting.Cover.UseReferenceImage = true
	validSetting.Cover.CustomAPI = MarketingCustomAPIConfig{
		Protocol: "openai-image",
		BaseURL:  "https://api.openai.com/v1",
		APIKey:   "sk-proj-imageSecret9876543210",
		Model:    "gpt-image-1",
	}

	savedStatus, err := svc.UpdateAdminMarketingWorkbenchSetting(admin, validSetting)
	if err != nil {
		t.Fatalf("UpdateAdminMarketingWorkbenchSetting failed: %v", err)
	}
	if savedStatus.Setting.Text.CustomAPI.APIKey != "" || !savedStatus.Setting.Text.CustomAPI.HasAPIKey {
		t.Fatalf("expected sanitized text API key with hasApiKey=true, got %+v", savedStatus.Setting.Text.CustomAPI)
	}
	if savedStatus.Setting.Cover.CustomAPI.APIKey != "" || !savedStatus.Setting.Cover.CustomAPI.HasAPIKey {
		t.Fatalf("expected sanitized cover API key with hasApiKey=true, got %+v", savedStatus.Setting.Cover.CustomAPI)
	}

	// 验证数据库中绝无明文密钥
	var rawRow model.SystemSetting
	if err := db.Where("key = ?", marketingWorkbenchSettingKey).First(&rawRow).Error; err != nil {
		t.Fatal(err)
	}
	if strings.Contains(rawRow.ValueJSON, "textSecret1234567890") || strings.Contains(rawRow.ValueJSON, "imageSecret9876543210") {
		t.Fatalf("plaintext API key leaked in database: %s", rawRow.ValueJSON)
	}

	// 再次保存且不传 APIKey 时应自动保留原加密密钥
	resaveReq := savedStatus.Setting
	resaveReq.Cover.StylePrompt = "暖调生活场景光影"
	resavedStatus, err := svc.UpdateAdminMarketingWorkbenchSetting(admin, resaveReq)
	if err != nil {
		t.Fatalf("resave without re-entering API key failed: %v", err)
	}
	if !resavedStatus.Setting.Text.CustomAPI.HasAPIKey || !resavedStatus.Setting.Cover.CustomAPI.HasAPIKey {
		t.Fatalf("expected existing encrypted keys preserved on partial update")
	}

	// 验证前台平台目录已按 DisabledPlatforms 隐藏 x
	visiblePlats := svc.MarketingPlatformCatalog()
	for _, p := range visiblePlats {
		if p.ID == "x" {
			t.Fatalf("expected platform 'x' filtered out by DisabledPlatforms")
		}
	}

	// 5. 切回 channel_model（测试桩 mock 环境）验证 AI 封面生图落库链路
	mockSetting := resavedStatus.Setting
	mockSetting.Text.Source = MarketingModelSourceChannel
	mockSetting.Cover.Source = MarketingModelSourceChannel
	if _, err := svc.UpdateAdminMarketingWorkbenchSetting(admin, mockSetting); err != nil {
		t.Fatal(err)
	}

	seedMarketingTestVideoResource(t, db, dataDir, "user-alice", "res-cover-video-1", []byte("fake-mp4-data"))
	coverResp, err := svc.PrepareMarketingCover(context.Background(), "user-alice", "", MarketingCoverRequest{
		AssetID:   "res:res-cover-video-1",
		Mode:      "ai_generate",
		Platform:  "xiaohongshu",
		TitleHint: "真丝通勤衬衫",
	})
	if err != nil {
		t.Fatalf("PrepareMarketingCover(ai_generate) failed: %v", err)
	}
	if coverResp.Mode != "ai_generate" || coverResp.CoverResourceID == "" || coverResp.CoverURL == "" || coverResp.CoverTitle == "" {
		t.Fatalf("unexpected ai_generate cover response: %+v", coverResp)
	}
}

func TestMarketingAdminSkipsBriaNonGenerativeImageModels(t *testing.T) {
	svc, db, _ := setupMarketingTestService(t)
	admin := &model.User{ID: "user-admin-bria", Username: "admin_bria", DisplayName: "Site Admin", Role: model.UserRoleAdmin, Status: model.UserStatusActive}
	if err := db.Create(admin).Error; err != nil {
		t.Fatal(err)
	}

	briaCh := model.ModelChannel{
		ID:         "ch-bria-edit",
		UserID:     admin.ID,
		Scope:      model.ChannelScopeSystem,
		Enabled:    true,
		Name:       "Bria Canvas Tools",
		BaseURL:    "https://engine.prod.bria-api.com",
		APIKey:     "test-bria-token",
		APIFormat:  "bria",
		ModelsJSON: `[]`,
	}
	if err := db.Create(&briaCh).Error; err != nil {
		t.Fatal(err)
	}
	briaCap := mustEncodeModelCapabilityConfig(t, DefaultModelCapabilityConfigForModel("bria-v2-image-edit-erase-foreground", "/v2/image/edit/erase_foreground"))
	briaModel := model.ChannelModel{
		ID:                   "cm-bria-erase",
		ChannelID:            briaCh.ID,
		ModelKey:             "/v2/image/edit/erase_foreground",
		DisplayName:          "Erase Foreground",
		Capability:           "image",
		Protocol:             "bria-v2-image-edit-erase-foreground",
		CapabilityConfigJSON: briaCap,
		Enabled:              true,
		PriceConfigured:      true,
	}
	if err := db.Create(&briaModel).Error; err != nil {
		t.Fatal(err)
	}

	st1, err := svc.GetAdminMarketingWorkbenchStatus(admin)
	if err != nil {
		t.Fatalf("GetAdminMarketingWorkbenchStatus failed: %v", err)
	}
	if st1.Readiness.CoverImageReady || strings.Contains(st1.Readiness.CoverDetail, "erase_foreground") {
		t.Fatalf("expected Bria non-generative tool excluded from cover readiness, got %+v", st1.Readiness)
	}

	badCover := st1.Setting
	badCover.Cover.Source = MarketingModelSourceChannel
	badCover.Cover.Model = EcommerceAgentModelRef{ChannelModelID: briaModel.ID}
	if _, err := svc.UpdateAdminMarketingWorkbenchSetting(admin, badCover); err == nil {
		t.Fatalf("expected Bria non-generative channel model rejected as cover image generator")
	}

	genCh := model.ModelChannel{
		ID:         "ch-openai-img",
		UserID:     admin.ID,
		Scope:      model.ChannelScopeSystem,
		Enabled:    true,
		Name:       "OpenAI Image",
		BaseURL:    "https://api.openai.com/v1",
		APIKey:     "sk-test-image-key",
		APIFormat:  "openai",
		ModelsJSON: `["gpt-image-1"]`,
	}
	if err := db.Create(&genCh).Error; err != nil {
		t.Fatal(err)
	}
	genCap := mustEncodeModelCapabilityConfig(t, DefaultModelCapabilityConfigForModel(string(model.ChannelInterfaceOpenAIImage), "gpt-image-1"))
	genModel := model.ChannelModel{
		ID:                   "cm-gpt-image-1",
		ChannelID:            genCh.ID,
		ModelKey:             "gpt-image-1",
		DisplayName:          "GPT Image 1",
		Capability:           "image",
		Protocol:             model.ChannelInterfaceOpenAIImage,
		CapabilityConfigJSON: genCap,
		Enabled:              true,
		PriceConfigured:      true,
	}
	if err := db.Create(&genModel).Error; err != nil {
		t.Fatal(err)
	}

	st2, err := svc.GetAdminMarketingWorkbenchStatus(admin)
	if err != nil {
		t.Fatalf("GetAdminMarketingWorkbenchStatus after adding generative image model failed: %v", err)
	}
	if !st2.Readiness.CoverImageReady || st2.Readiness.CoverEffectiveModel != "gpt-image-1" {
		t.Fatalf("expected generative image model gpt-image-1 selected for cover readiness, got %+v", st2.Readiness)
	}
}

func TestMarketingVideoVisionStreamDraftsAndImageParamNormalization(t *testing.T) {
	t.Setenv("ECOMMERCE_AI_MODE", "mock")
	svc, db, storageRoot := setupMarketingTestService(t)

	if !isAutoPlaceholderVideoTitle("上传视频 12-18 05:52") || !isAutoPlaceholderVideoTitle("视频素材 05-01 09:30") {
		t.Fatalf("expected auto upload filename to be detected as placeholder")
	}
	if isAutoPlaceholderVideoTitle("职场女生告别格子间短片") {
		t.Fatalf("expected real video title not to be detected as placeholder")
	}

	seedMarketingTestVideoResource(t, db, storageRoot, "user-alice", "res-upload-1", []byte("mock-video-bytes"))

	// 1. SSE 流式多平台文案生成（带多模态视觉理解事件）
	var gotVisionReady, gotDone bool
	var streamedPlatforms []string
	streamRes, err := svc.StreamMarketingCopywriting(context.Background(), "user-alice", "", MarketingCopywritingRequest{
		AssetID:        "res:res-upload-1",
		Platforms:      []string{"douyin", "xiaohongshu", "bilibili"},
		AnalyzeVisuals: true,
	}, func(event string, data any) error {
		switch event {
		case "vision_ready":
			gotVisionReady = true
		case "platform_item":
			if m, ok := data.(map[string]any); ok {
				if item, okItem := m["item"].(MarketingPlatformGeneratedCopy); okItem {
					streamedPlatforms = append(streamedPlatforms, item.Platform)
				}
			}
		case "done":
			gotDone = true
		}
		return nil
	})
	if err != nil {
		t.Fatalf("StreamMarketingCopywriting failed: %v", err)
	}
	if !gotVisionReady || !gotDone || len(streamedPlatforms) != 3 || !streamRes.VisionAnalyzed || streamRes.VisualSummary == "" {
		t.Fatalf("unexpected stream copywriting result: visionReady=%v done=%v items=%d res=%+v", gotVisionReady, gotDone, len(streamedPlatforms), streamRes)
	}
	for _, item := range streamRes.Items {
		if strings.Contains(item.Title, "上传视频 ") {
			t.Fatalf("placeholder upload filename leaked into generated title: %q", item.Title)
		}
	}

	// 2. 双比例 (16:9 / 3:4) AI 封面生成
	cover16x9, err := svc.PrepareMarketingCover(context.Background(), "user-alice", "", MarketingCoverRequest{
		AssetID:   "res:res-upload-1",
		Mode:      "ai_generate",
		Platform:  "bilibili",
		Ratio:     "16:9",
		TitleHint: "上传视频 12-18 05:52",
	})
	if err != nil {
		t.Fatalf("PrepareMarketingCover 16:9 failed: %v", err)
	}
	if cover16x9.Ratio != "16:9" || strings.Contains(cover16x9.CoverTitle, "上传视频") {
		t.Fatalf("unexpected 16:9 cover result: %+v", cover16x9)
	}

	// 3. 草稿保存与删除及跨用户越权隔离
	draft, err := svc.SaveMarketingDraft("user-alice", "", MarketingDraftSaveRequest{
		Name:              "双比例草稿测试",
		AssetIDs:          []string{"res:res-upload-1"},
		SelectedPlatforms: []string{"douyin", "bilibili"},
	})
	if err != nil {
		t.Fatalf("SaveMarketingDraft failed: %v", err)
	}
	if err := svc.DeleteMarketingDraft("user-bob", "", draft.ID); err == nil {
		t.Fatalf("expected cross-user draft deletion to fail")
	}
	if err := svc.DeleteMarketingDraft("user-alice", "", draft.ID); err != nil {
		t.Fatalf("DeleteMarketingDraft owner failed: %v", err)
	}
	draftsAfter, err := svc.ListMarketingDrafts("user-alice", "")
	if err != nil || len(draftsAfter) != 0 {
		t.Fatalf("expected 0 drafts after deletion, got %d (err=%v)", len(draftsAfter), err)
	}

	// 4. 图片大模型参数大小写归一与横竖比例不被默认 1:1 覆盖
	fullCap := DefaultModelCapabilityConfigForModel(string(model.ChannelInterfaceOpenAIImage), "gpt-image-2")
	profile := fullCap.Image
	profile.Size.Values = []string{"auto", "1:1", "16:9", "9:16", "4:3", "3:4"}
	profile.Quality.Supported = true
	profile.Quality.Values = []string{"auto", "low", "medium", "high"}
	profile.Quality.Default = "auto"
	profile.Resolution.Supported = true
	profile.Resolution.Values = []string{"1k", "2k", "4k"}
	profile.Resolution.Default = "1k"
	profile.Parameters = nil
	if adapter, ok := svc.protocolRegistry().Resolve(string(model.ChannelInterfaceOpenAIImage)); ok && adapter != nil {
		meta := adapter.Metadata()
		_ = resolveImageCapabilityParameters(profile, meta.ImageParameters, "gpt-image-2", meta.Create)
	}

	genInput, err := prepareMarketingImageGenerationInput(
		providerConfig{
			InterfaceType:    string(model.ChannelInterfaceOpenAIImage),
			Model:            "gpt-image-2",
			CapabilityConfig: &ModelCapabilityConfig{Image: profile},
		},
		"test cover prompt",
		"16:9",
		"hd",
		"4K",
		nil,
	)
	if err != nil {
		t.Fatalf("prepareMarketingImageGenerationInput failed: %v", err)
	}
	if pixelSizeOrientation(genInput.Config.Size) != "landscape" {
		t.Fatalf("expected landscape 16:9 outbound size preserved (not overwritten by default 1:1), got %q", genInput.Config.Size)
	}
	if genInput.Config.Quality != "high" {
		t.Fatalf("expected Quality 'hd' mapped to 'high', got %q", genInput.Config.Quality)
	}
	if genInput.Config.ImageResolution != "4k" {
		t.Fatalf("expected ImageResolution '4K' normalized to '4k', got %q", genInput.Config.ImageResolution)
	}

	genPortrait, err := prepareMarketingImageGenerationInput(
		providerConfig{
			InterfaceType:    string(model.ChannelInterfaceOpenAIImage),
			Model:            "gpt-image-2",
			CapabilityConfig: &ModelCapabilityConfig{Image: profile},
		},
		"test portrait cover prompt",
		"3:4",
		"hd",
		"4K",
		nil,
	)
	if err != nil || pixelSizeOrientation(genPortrait.Config.Size) != "portrait" {
		t.Fatalf("expected portrait 3:4 outbound size preserved, got %q (err=%v)", genPortrait.Config.Size, err)
	}
}

func TestMarketingParseLinkDedupUpsertAndDelete(t *testing.T) {
	svc, db, dataDir := setupMarketingTestService(t)
	seedMarketingTestVideoResource(t, db, dataDir, "user-alice", "res-link-v1", []byte("mp4-bytes"))

	// 创建一条已发布抖音任务（用于验证 URL / externalPostID 交叉匹配）
	task, err := svc.CreateMarketingPublishTask("user-alice", "", CreateMarketingPublishTaskRequest{
		Title:          "躲猫猫大象发布",
		IdempotencyKey: "idem-parse-link-1",
		PublishMode:    "immediate",
		UserConfirmed:  true,
		Items: []CreateMarketingTaskItemInput{
			{
				AssetID:     "res:res-link-v1",
				Platform:    "douyin",
				Title:       "躲猫猫大象",
				Description: "宝宝早教好物",
			},
		},
	})
	if err != nil || len(task.Items) != 1 {
		t.Fatalf("CreateMarketingPublishTask failed: %v", err)
	}
	dyItemID := task.Items[0].ID
	if _, err := svc.VerifyMarketingTaskItemManual("user-alice", "", dyItemID, VerifyTaskItemManualRequest{
		Outcome:        "published",
		PublishedURL:   "https://www.douyin.com/video/7455667788990011",
		ExternalPostID: "7455667788990011",
	}); err != nil {
		t.Fatalf("VerifyMarketingTaskItemManual failed: %v", err)
	}

	// 1. ParseMarketingWorkLink 支持完整分享文案，优雅降级且能命中站内已发布任务
	parsed, err := svc.ParseMarketingWorkLink(context.Background(), "user-alice", "", ParseMarketingWorkLinkRequest{
		URL: "7.43 复制打开抖音，看看作品 https://www.douyin.com/video/7455667788990011?from_tab_name=main",
	})
	if err != nil {
		t.Fatalf("ParseMarketingWorkLink failed: %v", err)
	}
	if parsed.Platform != "douyin" || parsed.ExternalPostID != "7455667788990011" {
		t.Fatalf("expected douyin + externalPostID extracted, got %+v", parsed)
	}
	if parsed.MatchedTaskItemID != dyItemID {
		t.Fatalf("expected matchedTaskItemId=%s, got %+v", dyItemID, parsed)
	}

	// 2. 独立 URL 作品同日重复保存应覆盖更新，且保留之前填写的 ProductName；跨日多条快照汇总绝不重复累加
	today := time.Now().In(time.FixedZone("CST", 8*3600)).Format("2006-01-02")
	yesterday := time.Now().In(time.FixedZone("CST", 8*3600)).AddDate(0, 0, -1).Format("2006-01-02")
	v1, v2, l1, l2 := int64(1000), int64(2600), int64(30), int64(85)
	if _, err := svc.RecordMarketingMetricsBatch("user-alice", "", []RecordMarketingMetricInput{
		{
			Platform:     "xiaohongshu",
			AssetTitle:   "真丝衬衫实拍",
			ProductName:  "重磅真丝衬衫",
			PublishedURL: "https://www.xiaohongshu.com/explore/68ab2dd1000000001c0045d0",
			MetricDate:   yesterday,
			SourceType:   "manual_entry",
			Views:        &v1,
			Likes:        &l1,
		},
		{
			Platform:     "xiaohongshu",
			AssetTitle:   "真丝衬衫实拍",
			ProductName:  "重磅真丝衬衫",
			PublishedURL: "https://www.xiaohongshu.com/explore/68ab2dd1000000001c0045d0",
			MetricDate:   today,
			SourceType:   "manual_entry",
			Views:        &v1,
			Likes:        &l1,
		},
	}); err != nil {
		t.Fatalf("RecordMarketingMetricsBatch failed: %v", err)
	}
	// 同日再次更新同一 URL（ProductName 留空），应原地更新而非新建重复行，并保留原 ProductName
	savedUpdated, err := svc.RecordMarketingMetricsBatch("user-alice", "", []RecordMarketingMetricInput{
		{
			Platform:     "xiaohongshu",
			AssetTitle:   "真丝衬衫实拍",
			PublishedURL: "https://www.xiaohongshu.com/explore/68ab2dd1000000001c0045d0",
			MetricDate:   today,
			SourceType:   "manual_entry",
			Views:        &v2,
			Likes:        &l2,
		},
	})
	if err != nil || len(savedUpdated) != 1 {
		t.Fatalf("RecordMarketingMetricsBatch update failed: %v", err)
	}
	if savedUpdated[0].ProductName != "重磅真丝衬衫" {
		t.Fatalf("expected existing ProductName preserved on upsert, got %q", savedUpdated[0].ProductName)
	}

	overview, err := svc.GetMarketingAnalytics("user-alice", "", MarketingAnalyticsQuery{RangeDays: 7, Platform: "xiaohongshu"})
	if err != nil {
		t.Fatalf("GetMarketingAnalytics failed: %v", err)
	}
	if overview.TotalRecords != 1 {
		t.Fatalf("expected deduplicated TotalRecords=1 across 2 days, got %d", overview.TotalRecords)
	}
	if overview.TotalViews == nil || *overview.TotalViews != 2600 {
		t.Fatalf("expected latest snapshot TotalViews=2600 (not 3600), got %v", overview.TotalViews)
	}

	// 3. 删除记录 API 校验（跨用户隔离 + 正常删除）
	if err := svc.DeleteMarketingMetric("user-bob", "", savedUpdated[0].ID); err == nil {
		t.Fatalf("expected cross-user DeleteMarketingMetric to fail")
	}
	if err := svc.DeleteMarketingMetric("user-alice", "", savedUpdated[0].ID); err != nil {
		t.Fatalf("DeleteMarketingMetric failed: %v", err)
	}
}

func TestMarketingPrepareCoverFrameExtractsNonBlackFromRealMP4(t *testing.T) {
	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed in test environment")
	}
	svc, db, dataDir := setupMarketingTestService(t)
	tmpDir := t.TempDir()
	mp4Path := filepath.Join(tmpDir, "black_then_color.mp4")

	// Generate a 2.4s MP4: first 0.9s pure black, remaining 1.5s bright green/cyan testsrc.
	cmd := exec.Command(
		ffmpegPath,
		"-y", "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "color=c=black:s=320x240:d=0.9:r=15",
		"-f", "lavfi", "-i", "color=c=0x88ff44:s=320x240:d=1.5:r=15",
		"-filter_complex", "[0:v][1:v]concat=n=2:v=1:a=0[v]",
		"-map", "[v]",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-movflags", "+faststart",
		mp4Path,
	)
	if out, runErr := cmd.CombinedOutput(); runErr != nil {
		t.Fatalf("ffmpeg generate fixture failed: %v %s", runErr, string(out))
	}
	mp4Bytes, err := os.ReadFile(mp4Path)
	if err != nil {
		t.Fatal(err)
	}
	res := seedMarketingTestVideoResource(t, db, dataDir, "user-alice", "res-alice-mp4-nonblack", mp4Bytes)
	db.Model(&model.Resource{}).Where("id = ?", res.ID).Update("duration_ms", 2400)

	// Timestamp 0 should auto-skip the black intro and return a bright non-black JPEG cover.
	resp, err := svc.PrepareMarketingCover(context.Background(), "user-alice", "", MarketingCoverRequest{
		AssetID:      "res:" + res.ID,
		Mode:         "frame",
		TimestampSec: 0,
	})
	if err != nil {
		t.Fatalf("PrepareMarketingCover(mode=frame) failed: %v", err)
	}
	if resp.CoverResourceID == "" || resp.CoverURL == "" {
		t.Fatalf("expected persisted cover resource & url, got %+v", resp)
	}
	// Verify the stored cover image is valid JPEG and NOT mostly black.
	coverRes, err := svc.repo.ResourceForUser("user-alice", resp.CoverResourceID)
	if err != nil {
		t.Fatalf("cover resource lookup failed: %v", err)
	}
	coverPath := svc.resourceObjectPath(coverRes.ObjectKey)
	coverBytes, err := os.ReadFile(coverPath)
	if err != nil {
		t.Fatalf("read cover file failed: %v", err)
	}
	if _, err := jpeg.DecodeConfig(bytes.NewReader(coverBytes)); err != nil {
		t.Fatalf("expected valid jpeg cover, decode error: %v", err)
	}
	if isJPEGFrameMostlyBlack(coverBytes) {
		t.Fatalf("expected extracted cover frame to skip black intro and be non-black")
	}

	// Verify data URL extraction helper directly at explicit non-zero timestamp.
	dataURL, err := svc.extractVideoFrameAsDataURL(context.Background(), "user-alice", res.ID, 1.4)
	if err != nil {
		t.Fatalf("extractVideoFrameAsDataURL(1.4s) failed: %v", err)
	}
	if !strings.HasPrefix(dataURL, "data:image/jpeg;base64,") {
		t.Fatalf("expected jpeg data URL, got prefix %.40s", dataURL)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(dataURL, "data:image/jpeg;base64,"))
	if err != nil || isJPEGFrameMostlyBlack(raw) {
		t.Fatalf("expected valid non-black frame at 1.4s (err=%v, len=%d)", err, len(raw))
	}
}

func TestMarketingCoverHighCTRPersonProductMatching(t *testing.T) {
	svc, db, dataDir := setupMarketingTestService(t)
	seedMarketingTestVideoResource(t, db, dataDir, "user-alice", "res-alice-ctr-vid", []byte("fake-mp4-ctr"))

	// Seed a real product image reference for Alice
	prodObjKey := filepath.ToSlash(filepath.Join("users", "user-alice", "image", "res-alice-prod-img.png"))
	prodPath := filepath.Join(dataDir, "resources", filepath.FromSlash(prodObjKey))
	if err := os.MkdirAll(filepath.Dir(prodPath), 0o755); err != nil {
		t.Fatal(err)
	}
	mockPNG, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(buildMockMarketingCoverPNGDataURL(), "data:image/png;base64,"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(prodPath, mockPNG, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.Resource{
		ID:        "res-alice-prod-img",
		UserID:    "user-alice",
		Kind:      "image",
		Status:    model.ResourceStatusReady,
		Provider:  "local",
		ObjectKey: prodObjKey,
		MimeType:  "image/png",
		Size:      int64(len(mockPNG)),
		Width:     512,
		Height:    512,
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}).Error; err != nil {
		t.Fatal(err)
	}

	if err := db.Create(&model.VideoReplicationProject{
		ID:           "vrp-alice-ctr",
		UserID:       "user-alice",
		Title:        "安抚大象玩偶实拍",
		VideoType:    "product",
		Status:       model.VideoReplicationStatusCompleted,
		AnalysisJSON: `{"product":{"name":"软萌安抚大象玩偶","material":"有机棉长毛绒","targetAudience":"宝妈与新生儿家庭","sellingPoints":["亲肤可啃咬","柔软安抚"]}}`,
		CreatedAt:    time.Now().UTC(),
		UpdatedAt:    time.Now().UTC(),
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.VideoReplicationAsset{
		ID:         "vra-alice-ctr-1",
		ProjectID:  "vrp-alice-ctr",
		UserID:     "user-alice",
		Category:   model.VideoReplicationAssetProductImage,
		Name:       "elephant.png",
		ResourceID: "res-alice-prod-img",
		CreatedAt:  time.Now().UTC(),
		UpdatedAt:  time.Now().UTC(),
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.VideoReplicationOutput{
		ID:             "vro-alice-ctr",
		ProjectID:      "vrp-alice-ctr",
		UserID:         "user-alice",
		IdempotencyKey: "idem-vro-ctr",
		Mode:           "native",
		Status:         "succeeded",
		ResourceID:     "res-alice-ctr-vid",
		DurationMs:     12000,
		CreatedAt:      time.Now().UTC(),
		UpdatedAt:      time.Now().UTC(),
	}).Error; err != nil {
		t.Fatal(err)
	}

	// Verify product ref image loader returns the seeded image.
	asset, err := svc.ResolveMarketingAsset("user-alice", "", "vr:vro-alice-ctr")
	if err != nil {
		t.Fatalf("ResolveMarketingAsset failed: %v", err)
	}
	prodRefs := svc.loadMarketingProductRefImages("user-alice", asset, 1)
	if len(prodRefs) != 1 || !strings.HasPrefix(prodRefs[0], "data:image/png;base64,") {
		t.Fatalf("expected 1 product ref data URL, got %d", len(prodRefs))
	}

	// Verify ai_generate returns high-CTR metadata (CoverTitle, CoverSubTag, SubjectMatchSummary, CoverPrompt).
	resp, err := svc.PrepareMarketingCover(context.Background(), "user-alice", "", MarketingCoverRequest{
		AssetID:        "vr:vro-alice-ctr",
		Mode:           "ai_generate",
		Platform:       "douyin",
		Ratio:          "3:4",
		ProductName:    "软萌安抚大象玩偶",
		SellingPoints:  []string{"亲肤可啃咬", "柔软安抚"},
		Material:       "有机棉长毛绒",
		TargetAudience: "宝妈与新生儿家庭",
		Tone:           "治愈温暖",
		CoverStyle:     "high_ctr",
	})
	if err != nil {
		t.Fatalf("PrepareMarketingCover(mode=ai_generate) failed: %v", err)
	}
	if resp.CoverResourceID == "" || resp.CoverURL == "" {
		t.Fatalf("expected persisted cover, got %+v", resp)
	}
	if strings.TrimSpace(resp.CoverTitle) == "" {
		t.Fatalf("expected non-empty CoverTitle, got %+v", resp)
	}
	if strings.TrimSpace(resp.CoverSubTag) == "" {
		t.Fatalf("expected non-empty CoverSubTag, got %+v", resp)
	}
	if strings.TrimSpace(resp.SubjectMatchSummary) == "" {
		t.Fatalf("expected non-empty SubjectMatchSummary, got %+v", resp)
	}
	if !strings.Contains(resp.CoverPrompt, "85mm") && !strings.Contains(resp.CoverPrompt, "黄金") {
		t.Fatalf("expected high-CTR commercial photography direction in CoverPrompt, got %q", resp.CoverPrompt)
	}
}
