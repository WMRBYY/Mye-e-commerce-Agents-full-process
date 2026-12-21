package handler

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"yingce/backend/internal/service"

	"github.com/gin-gonic/gin"
)

// applyExtensionCORS 仅对已带 Bearer 设备凭证或一次性配对接口允许来自浏览器扩展及可信创作者域的跨域请求。
func applyExtensionCORS() gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := strings.TrimSpace(c.GetHeader("Origin"))
		if origin != "" && (strings.HasPrefix(origin, "chrome-extension://") ||
			strings.HasPrefix(origin, "extension://") ||
			isAllowedCreatorMediaOrigin(origin)) {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Vary", "Origin")
			c.Header("Access-Control-Allow-Methods", "GET, HEAD, POST, OPTIONS")
			c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type, Range, X-Meiye-Extension-Version")
			c.Header("Access-Control-Expose-Headers", "Content-Length, Content-Range, Accept-Ranges, Content-Type, Content-Disposition")
		}
		if c.Request.Method == http.MethodOptions {
			c.Status(http.StatusNoContent)
			c.Abort()
			return
		}
		c.Next()
	}
}

func isAllowedCreatorMediaOrigin(origin string) bool {
	allowedSuffixes := []string{
		"://creator.douyin.com",
		"://creator.xiaohongshu.com",
		"://cp.kuaishou.com",
		"://channels.weixin.qq.com",
		"://member.bilibili.com",
		"://studio.youtube.com",
		"://www.youtube.com",
		"://www.tiktok.com",
		"://www.instagram.com",
		"://x.com",
		"://twitter.com",
		"://meiyeai.cn",
		"://www.meiyeai.cn",
		"://localhost:",
		"://127.0.0.1:",
	}
	lower := strings.ToLower(origin)
	for _, s := range allowedSuffixes {
		if strings.Contains(lower, s) {
			return true
		}
	}
	return false
}

func requestPublicBaseURL(c *gin.Context) string {
	scheme := "http"
	if c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	host := firstNonEmptyHeader(c.GetHeader("X-Forwarded-Host"), c.Request.Host)
	if host == "" {
		return ""
	}
	return scheme + "://" + host
}

func firstNonEmptyHeader(vals ...string) string {
	for _, v := range vals {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return ""
}

// RegisterMarketingRoutes 注册个人工作台与团队工作空间共用的 /marketing 业务接口。
func RegisterMarketingRoutes(r *gin.RouterGroup, svc *service.Service) {
	mkt := r.Group("/marketing")

	// 1. 统一视频资产
	mkt.GET("/assets", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		limit, _ := parsePositiveQueryInt(c.Query("pageSize"), 100)
		var assetIDs []string
		if rawIDs := strings.TrimSpace(c.Query("ids")); rawIDs != "" {
			for _, part := range strings.Split(rawIDs, ",") {
				if clean := strings.TrimSpace(part); clean != "" {
					assetIDs = append(assetIDs, clean)
				}
			}
		}
		items, err := svc.ListMarketingAssets(user.ID, c.Param("teamId"), service.MarketingAssetQuery{
			SourceType: c.Query("sourceType"),
			Keyword:    c.Query("q"),
			AssetIDs:   assetIDs,
			Limit:      limit,
		})
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"assets": items})
	})

	// 2. 支持平台与真实接入能力目录
	mkt.GET("/platforms", func(c *gin.Context) {
		if _, err := currentUser(c, svc); err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"platforms": svc.MarketingPlatformCatalog()})
	})

	mkt.GET("/config", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		cfg, cfgErr := svc.GetMarketingPublicConfig(user.ID)
		if cfgErr != nil {
			failService(c, cfgErr)
			return
		}
		ok(c, cfg)
	})

	// 2b. 浏览器扩展安装包下载（供线上登录用户直接下载解压加载）
	mkt.GET("/extension-package", func(c *gin.Context) {
		serveMarketingAssistantExtensionZip(c, svc)
	})

	// 3. 关联平台账号管理
	mkt.GET("/accounts", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		items, err := svc.ListMarketingAccounts(user.ID, c.Param("teamId"))
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"accounts": items})
	})

	mkt.POST("/accounts/connect", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
		var req service.MarketingConnectAccountRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		account, oauthRedirect, err := svc.ConnectMarketingAccount(user.ID, c.Param("teamId"), req)
		if err != nil {
			failService(c, err)
			return
		}
		if oauthRedirect != nil {
			ok(c, oauthRedirect)
			return
		}
		ok(c, gin.H{"account": account})
	})

	mkt.POST("/accounts/:id/check", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
		var req service.MarketingAccountCheckReport
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		req.AccountID = c.Param("id")
		updated, err := svc.ReportMarketingAccountCheck(user.ID, c.Param("teamId"), req)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"account": updated})
	})

	mkt.DELETE("/accounts/:id", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		if err := svc.DeleteMarketingAccount(user.ID, c.Param("teamId"), c.Param("id")); err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"deleted": true})
	})

	// 4. 浏览器插件一次性设备配对与设备列表
	mkt.POST("/devices/pair", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		if !enforceRateLimit(c, "mkt-pair:"+user.ID, 15, time.Minute) {
			return
		}
		ticket, err := svc.CreateMarketingDevicePairing(user.ID, c.Param("teamId"))
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, ticket)
	})

	mkt.GET("/devices", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		devices, err := svc.ListMarketingDevices(user.ID, c.Param("teamId"))
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"devices": devices})
	})

	mkt.DELETE("/devices/:id", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		if err := svc.RevokeMarketingDevice(user.ID, c.Param("teamId"), c.Param("id")); err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"revoked": true})
	})

	// 5. AI 多平台文案生成与封面准备
	mkt.POST("/copywriting", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		if !enforceRateLimit(c, "mkt-copy:"+user.ID, 20, time.Minute) {
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 6<<20)
		var req service.MarketingCopywritingRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		res, err := svc.GenerateMarketingCopywriting(c.Request.Context(), user.ID, c.Param("teamId"), req)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, res)
	})

	mkt.POST("/copywriting/stream", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		if !enforceRateLimit(c, "mkt-copy:"+user.ID, 20, time.Minute) {
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 6<<20)
		var req service.MarketingCopywritingRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		c.Header("Content-Type", "text/event-stream; charset=utf-8")
		c.Header("Cache-Control", "no-cache, no-transform")
		c.Header("Connection", "keep-alive")
		c.Header("X-Accel-Buffering", "no")
		c.Status(http.StatusOK)

		writeEvent := func(event string, payload any) error {
			raw, mErr := json.Marshal(payload)
			if mErr != nil {
				return mErr
			}
			_, wErr := fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", event, string(raw))
			if flusher, okFlush := c.Writer.(http.Flusher); okFlush {
				flusher.Flush()
			}
			return wErr
		}

		if _, streamErr := svc.StreamMarketingCopywriting(c.Request.Context(), user.ID, c.Param("teamId"), req, writeEvent); streamErr != nil {
			_ = writeEvent("error", gin.H{"error": streamErr.Error()})
		}
	})

	mkt.POST("/covers", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 6<<20)
		var req service.MarketingCoverRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		res, err := svc.PrepareMarketingCover(c.Request.Context(), user.ID, c.Param("teamId"), req)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, res)
	})

	// 6. 发布草稿
	mkt.POST("/drafts", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 512<<10)
		var req service.MarketingDraftSaveRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		draft, err := svc.SaveMarketingDraft(user.ID, c.Param("teamId"), req)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"draft": draft})
	})

	mkt.GET("/drafts", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		drafts, err := svc.ListMarketingDrafts(user.ID, c.Param("teamId"))
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"drafts": drafts})
	})

	mkt.DELETE("/drafts/:id", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		if err := svc.DeleteMarketingDraft(user.ID, c.Param("teamId"), c.Param("id")); err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"deleted": true})
	})

	// 7. 发布任务、取消、单平台重试与人工核实
	mkt.POST("/tasks", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		if !enforceRateLimit(c, "mkt-task:"+user.ID, 30, time.Minute) {
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 512<<10)
		var req service.CreateMarketingPublishTaskRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		task, err := svc.CreateMarketingPublishTask(user.ID, c.Param("teamId"), req)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"task": task})
	})

	mkt.GET("/tasks", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		limit, _ := parsePositiveQueryInt(c.Query("pageSize"), 60)
		tasks, err := svc.ListMarketingPublishTasks(user.ID, c.Param("teamId"), service.PublishTaskQueryInput{
			Status:    c.Query("status"),
			Platform:  c.Query("platform"),
			AccountID: c.Query("accountId"),
			Keyword:   c.Query("q"),
			StartDate: c.Query("startDate"),
			EndDate:   c.Query("endDate"),
			Limit:     limit,
		})
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"tasks": tasks})
	})

	mkt.GET("/tasks/:id", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		task, err := svc.GetMarketingPublishTaskDetail(user.ID, c.Param("teamId"), c.Param("id"))
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"task": task})
	})

	mkt.POST("/tasks/:id/cancel", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		task, err := svc.CancelMarketingPublishTask(user.ID, c.Param("teamId"), c.Param("id"))
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"task": task})
	})

	mkt.POST("/task-items/:id/retry", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
		var req service.RetryMarketingTaskItemRequest
		_ = c.ShouldBindJSON(&req)
		item, err := svc.RetryMarketingPublishTaskItem(user.ID, c.Param("teamId"), c.Param("id"), req)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"item": item})
	})

	mkt.POST("/task-items/:id/verify", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
		var req service.VerifyTaskItemManualRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		item, err := svc.VerifyMarketingTaskItemManual(user.ID, c.Param("teamId"), c.Param("id"), req)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"item": item})
	})

	// 8. 发布日历与真实运营数据复盘
	mkt.GET("/calendar", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		res, err := svc.GetMarketingCalendar(user.ID, c.Param("teamId"), c.Query("start"), c.Query("end"), c.Query("timezone"))
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, res)
	})

	mkt.GET("/analytics", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		days, _ := strconv.Atoi(c.DefaultQuery("rangeDays", "7"))
		res, err := svc.GetMarketingAnalytics(user.ID, c.Param("teamId"), service.MarketingAnalyticsQuery{
			RangeDays: days,
			StartDate: c.Query("startDate"),
			EndDate:   c.Query("endDate"),
			Platform:  c.Query("platform"),
		})
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, res)
	})

	mkt.POST("/analytics/parse-link", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		if !enforceRateLimit(c, "mkt-parse-link:"+user.ID, 30, time.Minute) {
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
		var req service.ParseMarketingWorkLinkRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		res, err := svc.ParseMarketingWorkLink(c.Request.Context(), user.ID, c.Param("teamId"), req)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, res)
	})

	mkt.POST("/analytics/metrics", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 512<<10)
		var req struct {
			Metrics []service.RecordMarketingMetricInput `json:"metrics"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		saved, err := svc.RecordMarketingMetricsBatch(user.ID, c.Param("teamId"), req.Metrics)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"saved": len(saved), "metrics": saved})
	})

	mkt.DELETE("/analytics/metrics/:id", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		if err := svc.DeleteMarketingMetric(user.ID, c.Param("teamId"), c.Param("id")); err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"deleted": true})
	})

	mkt.POST("/analytics/ai-review", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		if !enforceRateLimit(c, "mkt-ai-review:"+user.ID, 12, time.Minute) {
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
		var req service.MarketingAIReviewRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		res, err := svc.GenerateMarketingAIReview(c.Request.Context(), user.ID, c.Param("teamId"), req)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, res)
	})

	// 10. 数据大屏（内容与粉丝监控看板）与粉丝每日快照录入
	mkt.GET("/dashboard", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		overview, err := svc.GetMarketingDashboardOverview(user.ID, c.Param("teamId"), c.Query("tz"))
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, overview)
	})

	mkt.POST("/dashboard/refresh-works", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		if !enforceRateLimit(c, "mkt-refresh-works:"+user.ID, 12, time.Minute) {
			return
		}
		res, err := svc.RefreshMarketingDashboardWorks(c.Request.Context(), user.ID, c.Param("teamId"))
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, res)
	})

	mkt.POST("/followers", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 512<<10)
		var req struct {
			Snapshots []service.RecordMarketingFollowerInput `json:"snapshots"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		saved, err := svc.RecordMarketingFollowerSnapshots(user.ID, c.Param("teamId"), req.Snapshots)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"saved": saved})
	})
}

// RegisterMarketingDevicePublicRoutes 注册供浏览器插件直接访问的配对确认、任务领取、状态回传与签名素材流接口。
// 只挂在根 /api 下，使用限权 Bearer mkd_... 设备凭证或 HMAC 短时签名校验。
func RegisterMarketingDevicePublicRoutes(api *gin.RouterGroup, svc *service.Service) {
	extGroup := api.Group("/marketing")
	extGroup.Use(applyExtensionCORS())

	extGroup.GET("/extension/latest", func(c *gin.Context) {
		if !enforceRateLimit(c, "mkt-ext-latest:"+c.ClientIP(), 60, time.Minute) {
			return
		}
		c.Header("Cache-Control", "public, max-age=60")
		ok(c, buildMarketingExtensionReleaseInfo())
	})

	extGroup.GET("/extension/download", func(c *gin.Context) {
		if !enforceRateLimit(c, "mkt-ext-dl:"+c.ClientIP(), 20, time.Minute) {
			return
		}
		serveMarketingAssistantExtensionZipPublic(c)
	})

	extGroup.POST("/devices/confirm", func(c *gin.Context) {
		if !enforceRateLimit(c, "mkt-dev-confirm:"+c.ClientIP(), 20, time.Minute) {
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
		var req service.MarketingDeviceConfirmRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		res, err := svc.ConfirmMarketingDevicePairing(req)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, res)
	})

	devGroup := extGroup.Group("/device")

	devGroup.GET("/ping", func(c *gin.Context) {
		clientVersion := c.GetHeader("X-Meiye-Extension-Version")
		device, err := svc.AuthenticateMarketingDevice(c.GetHeader("Authorization"), clientVersion)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{
			"deviceId":               device.ID,
			"deviceName":             device.DeviceName,
			"workspaceId":            device.WorkspaceID,
			"userId":                 device.UserID,
			"serverTime":             time.Now().UTC(),
			"minExtensionVersion":    service.MarketingExtensionMinVersion,
			"latestExtensionVersion": service.MarketingExtensionCurrentVersion,
			"updateAvailable":        service.IsMarketingExtensionUpdateAvailable(clientVersion),
			"extensionDownloadUrl":   "/api/marketing/extension/download",
			"extensionReleaseNotes":  service.MarketingExtensionReleaseHighlights,
		})
	})

	devGroup.POST("/tasks/claim", func(c *gin.Context) {
		device, err := svc.AuthenticateMarketingDevice(c.GetHeader("Authorization"), c.GetHeader("X-Meiye-Extension-Version"))
		if err != nil {
			failService(c, err)
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
		var req struct {
			Limit int `json:"limit"`
		}
		_ = c.ShouldBindJSON(&req)
		items, err := svc.ClaimMarketingDeviceTasks(device, req.Limit, requestPublicBaseURL(c))
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"tasks": items})
	})

	devGroup.POST("/tasks/:id/status", func(c *gin.Context) {
		device, err := svc.AuthenticateMarketingDevice(c.GetHeader("Authorization"), c.GetHeader("X-Meiye-Extension-Version"))
		if err != nil {
			failService(c, err)
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
		var req service.DeviceTaskStatusCallbackRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		item, err := svc.ReportMarketingDeviceTaskStatus(device, c.Param("id"), req)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"item": item})
	})

	devGroup.POST("/metrics", func(c *gin.Context) {
		device, err := svc.AuthenticateMarketingDevice(c.GetHeader("Authorization"), c.GetHeader("X-Meiye-Extension-Version"))
		if err != nil {
			failService(c, err)
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 256<<10)
		var req struct {
			Metrics []service.RecordMarketingMetricInput `json:"metrics"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		saved, err := svc.RecordMarketingMetricsFromDevice(device, req.Metrics)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"saved": len(saved)})
	})

	devGroup.POST("/followers", func(c *gin.Context) {
		device, err := svc.AuthenticateMarketingDevice(c.GetHeader("Authorization"), c.GetHeader("X-Meiye-Extension-Version"))
		if err != nil {
			failService(c, err)
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 512<<10)
		var req struct {
			Snapshots []service.RecordMarketingFollowerInput `json:"snapshots"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		saved, err := svc.RecordMarketingFollowersFromDevice(device, req.Snapshots)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"saved": saved})
	})

	// 短时 HMAC 签名云端媒体直传流（支持 Range 分片与真实 MIME，零 Base64 内存膨胀）
	handleMediaStream := func(c *gin.Context) {
		stream, fileName, err := svc.OpenMarketingMediaByTicket(c.Param("ticket"), c.GetHeader("Range"))
		if err != nil {
			failService(c, err)
			return
		}
		defer stream.Body.Close()
		mimeType := "application/octet-stream"
		if stream.Resource != nil && stream.Resource.MimeType != "" {
			mimeType = stream.Resource.MimeType
		}
		c.Header("Cache-Control", "private, no-store")
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Accept-Ranges", "bytes")
		c.Header("Content-Disposition", `inline; filename="`+fileName+`"`)
		if stream.ContentRange != "" {
			c.Header("Content-Range", stream.ContentRange)
		}
		if seeker, ok := stream.Body.(io.ReadSeeker); ok && stream.Resource != nil {
			c.Header("Content-Type", mimeType)
			http.ServeContent(c.Writer, c.Request, fileName, stream.Resource.UpdatedAt, seeker)
			return
		}
		if c.Request.Method == http.MethodHead {
			c.Header("Content-Type", mimeType)
			if stream.ContentLength >= 0 {
				c.Header("Content-Length", strconv.FormatInt(stream.ContentLength, 10))
			}
			c.Status(stream.StatusCode)
			return
		}
		c.DataFromReader(stream.StatusCode, stream.ContentLength, mimeType, stream.Body, nil)
	}
	devGroup.GET("/media/:ticket", handleMediaStream)
	devGroup.HEAD("/media/:ticket", handleMediaStream)
}

// RegisterAdminMarketingRoutes 注册管理后台「营销工作台」配置与连通性测试接口。
func RegisterAdminMarketingRoutes(r *gin.RouterGroup, svc *service.Service) {
	r.GET("/admin/marketing-workbench", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		status, err := svc.GetAdminMarketingWorkbenchStatus(user)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, status)
	})

	r.PUT("/admin/marketing-workbench", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 128<<10)
		var req service.MarketingWorkbenchSetting
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		status, err := svc.UpdateAdminMarketingWorkbenchSetting(user, req)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, status)
	})

	r.POST("/admin/marketing-workbench/test", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		if !enforceRateLimit(c, "mkt-admin-test:"+user.ID, 12, time.Minute) {
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 128<<10)
		var req service.MarketingWorkbenchTestRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		res, err := svc.TestAdminMarketingWorkbenchModel(c.Request.Context(), user, req)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, res)
	})
}
