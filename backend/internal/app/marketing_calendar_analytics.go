package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"yingce/backend/internal/assets"
	"yingce/backend/internal/kernel"
	"yingce/backend/internal/model"
	"yingce/backend/internal/outbound"
	"yingce/backend/internal/repository"
)

type repositoryFilterAlias = repository.PublishTaskFilter

// ---------- 第十六部分：发布日历（如实区分平台已定时、在线设备排期与人工确认提醒） ----------

type MarketingCalendarEntry struct {
	TaskID               string     `json:"taskId"`
	TaskItemID           string     `json:"taskItemId"`
	Title                string     `json:"title"`
	AssetID              string     `json:"assetId"`
	AssetTitle           string     `json:"assetTitle"`
	CoverURL             string     `json:"coverUrl"`
	Platform             string     `json:"platform"`
	PlatformName         string     `json:"platformName"`
	AccountNickname      string     `json:"accountNickname,omitempty"`
	Status               string     `json:"status"`
	CalendarState        string     `json:"calendarState"` // pending | waiting_confirm | platform_scheduled | published | failed
	CalendarStateLabel   string     `json:"calendarStateLabel"`
	ScheduleNature       string     `json:"scheduleNature"` // official_auto | browser_pre_scheduled | preparation_reminder | immediate
	ScheduleRequirement  string     `json:"scheduleRequirement"`
	DisplayTime          time.Time  `json:"displayTime"`
	LocalDate            string     `json:"localDate"`
	LocalTime            string     `json:"localTime"`
	PublishedURL         string     `json:"publishedUrl,omitempty"`
	RequiresDeviceOnline bool       `json:"requiresDeviceOnline"`
	RequiresConfirmation bool       `json:"requiresConfirmation"`
	ScheduledAt          *time.Time `json:"scheduledAt,omitempty"`
}

type MarketingCalendarResponse struct {
	Timezone string                   `json:"timezone"`
	Start    string                   `json:"start"`
	End      string                   `json:"end"`
	Entries  []MarketingCalendarEntry `json:"entries"`
}

func (s *Service) GetMarketingCalendar(actorUserID, teamID, startStr, endStr, tzName string) (*MarketingCalendarResponse, error) {
	_, workspaceID, err := s.marketingScope(actorUserID, teamID)
	if err != nil {
		return nil, err
	}
	tzName = firstNonEmptyMarketing(tzName, "Asia/Shanghai")
	loc, locErr := time.LoadLocation(tzName)
	if locErr != nil {
		loc = time.FixedZone("CST", 8*3600)
		tzName = "Asia/Shanghai"
	}

	nowLocal := time.Now().In(loc)
	start := time.Date(nowLocal.Year(), nowLocal.Month(), 1, 0, 0, 0, 0, loc).AddDate(0, 0, -7)
	end := start.AddDate(0, 1, 21)
	if parsed, pErr := time.ParseInLocation("2006-01-02", strings.TrimSpace(startStr), loc); pErr == nil {
		start = parsed
	}
	if parsed, pErr := time.ParseInLocation("2006-01-02", strings.TrimSpace(endStr), loc); pErr == nil {
		end = parsed.Add(24*time.Hour - time.Second)
	}

	items, _, err := s.repo.ListCalendarTaskItems(actorUserID, workspaceID, start.UTC(), end.UTC())
	if err != nil {
		return nil, err
	}
	accounts, _ := s.repo.ListMarketingAccounts(actorUserID, workspaceID)
	accMap := make(map[string]model.MarketingAccount, len(accounts))
	for _, a := range accounts {
		accMap[a.ID] = a
	}

	entries := make([]MarketingCalendarEntry, 0, len(items))
	for _, it := range items {
		if it.Status == model.PublishStatusCancelled {
			continue
		}
		iv := s.toPublishTaskItemView(it, accMap)
		cap, _ := s.MarketingPlatformByID(it.Platform)

		anchor := it.CreatedAt
		if it.ScheduledAt != nil {
			anchor = *it.ScheduledAt
		}
		localAnchor := anchor.In(loc)

		calState := "pending"
		calLabel := "待发布"
		switch it.Status {
		case model.PublishStatusPublished:
			calState, calLabel = "published", "已发布"
		case model.PublishStatusFailed:
			calState, calLabel = "failed", "失败"
		case model.PublishStatusWaitingConfirm, model.PublishStatusUnknown:
			calState, calLabel = "waiting_confirm", "待确认"
		case model.PublishStatusSubmitted, model.PublishStatusProcessing:
			if it.ScheduledAt != nil && it.ScheduledAt.After(time.Now().UTC()) {
				calState, calLabel = "platform_scheduled", "平台已定时"
			} else {
				calState, calLabel = "pending", "处理中"
			}
		default:
			calState, calLabel = "pending", "待发布"
		}

		nature := "immediate"
		reqNote := "即时执行任务"
		needOnline := it.ExecutionMode == "browser_assisted"
		if it.ScheduledAt != nil {
			if it.ExecutionMode == "official_api" && cap.OfficialAPIConfigured && cap.SupportsScheduledPublish {
				nature = "official_auto"
				reqNote = "官方开放 API 自动定时发布"
				needOnline = false
			} else if cap.SupportsScheduledPublish {
				nature = "browser_pre_scheduled"
				reqNote = "需浏览器助手在线预填定时参数，并由您完成最终点击确认后交由平台托管定时"
			} else {
				nature = "preparation_reminder"
				reqNote = "该平台不支持网页后台自动定时，仅执行允许的素材准备步骤并发送排期提醒，需您到点人工确认发布"
			}
		}

		entries = append(entries, MarketingCalendarEntry{
			TaskID:               it.TaskID,
			TaskItemID:           it.ID,
			Title:                firstNonEmptyMarketing(iv.Snapshot.Title, it.AssetTitle, "视频发布任务"),
			AssetID:              it.AssetID,
			AssetTitle:           it.AssetTitle,
			CoverURL:             iv.CoverURL,
			Platform:             it.Platform,
			PlatformName:         iv.PlatformName,
			AccountNickname:      iv.AccountNickname,
			Status:               it.Status,
			CalendarState:        calState,
			CalendarStateLabel:   calLabel,
			ScheduleNature:       nature,
			ScheduleRequirement:  reqNote,
			DisplayTime:          localAnchor,
			LocalDate:            localAnchor.Format("2006-01-02"),
			LocalTime:            localAnchor.Format("15:04"),
			PublishedURL:         it.PublishedURL,
			RequiresDeviceOnline: needOnline,
			RequiresConfirmation: it.RequiresConfirmation,
			ScheduledAt:          it.ScheduledAt,
		})
	}

	return &MarketingCalendarResponse{
		Timezone: tzName,
		Start:    start.Format("2006-01-02"),
		End:      end.Format("2006-01-02"),
		Entries:  entries,
	}, nil
}

// ---------- 第十七部分：真实运营数据管理与 AI 运营复盘助手（严禁假数据与 0 值冒充未采集） ----------

type RecordMarketingMetricInput struct {
	TaskID         string     `json:"taskId,omitempty"`
	TaskItemID     string     `json:"taskItemId,omitempty"`
	AssetID        string     `json:"assetId,omitempty"`
	AssetTitle     string     `json:"assetTitle,omitempty"`
	VideoSource    string     `json:"videoSource,omitempty"`
	ProductName    string     `json:"productName,omitempty"`
	CoverURL       string     `json:"coverUrl,omitempty"`
	Platform       string     `json:"platform"`
	AccountID      string     `json:"accountId,omitempty"`
	ExternalPostID string     `json:"externalPostId,omitempty"`
	PublishedURL   string     `json:"publishedUrl,omitempty"`
	PublishedAt    *time.Time `json:"publishedAt,omitempty"`
	MetricDate     string     `json:"metricDate,omitempty"`
	SourceType     string     `json:"sourceType"` // official_api | creator_assist | report_import | manual_entry
	Views          *int64     `json:"views"`
	Likes          *int64     `json:"likes"`
	Comments       *int64     `json:"comments"`
	Favorites      *int64     `json:"favorites"`
	Shares         *int64     `json:"shares"`
	FollowerDelta  *int64     `json:"followerDelta"`
}

type publishMetricExtra struct {
	CoverResourceID string `json:"coverResourceId,omitempty"`
	CoverURL        string `json:"coverUrl,omitempty"`
	SourceCoverURL  string `json:"sourceCoverUrl,omitempty"`
}

func parsePublishMetricExtra(raw string) publishMetricExtra {
	var out publishMetricExtra
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &out)
	}
	return out
}

func encodePublishMetricExtra(ex publishMetricExtra) string {
	if ex.CoverResourceID == "" && ex.CoverURL == "" && ex.SourceCoverURL == "" {
		return ""
	}
	raw, err := json.Marshal(ex)
	if err != nil {
		return ""
	}
	return string(raw)
}

func extractPublishMetricCoverURL(m model.PublishMetric) string {
	ex := parsePublishMetricExtra(m.ExtraJSON)
	if ex.CoverResourceID != "" {
		return assets.FileURL(ex.CoverResourceID)
	}
	if strings.TrimSpace(ex.CoverURL) != "" {
		return strings.TrimSpace(ex.CoverURL)
	}
	return strings.TrimSpace(ex.SourceCoverURL)
}

func platformCoverReferer(platform string) string {
	switch normalizeMarketingPlatformID(platform) {
	case "douyin":
		return "https://www.douyin.com/"
	case "bilibili":
		return "https://www.bilibili.com/"
	case "xiaohongshu":
		return "https://www.xiaohongshu.com/"
	case "kuaishou":
		return "https://www.kuaishou.com/"
	case "wechat_channels":
		return "https://channels.weixin.qq.com/"
	case "tiktok":
		return "https://www.tiktok.com/"
	case "instagram":
		return "https://www.instagram.com/"
	default:
		return ""
	}
}

// cacheMarketingExternalCover 将外部视频平台封面（可能防盗链或过期）下载并永久缓存为站内资源，失败时平滑降级保留原 URL。
func (s *Service) cacheMarketingExternalCover(ctx context.Context, userID, platform, rawCoverURL string) (string, string) {
	clean := strings.TrimSpace(rawCoverURL)
	if clean == "" {
		return "", ""
	}
	if strings.HasPrefix(clean, "//") {
		clean = "https:" + clean
	}
	if resID := extractCanonicalResourceID(clean); resID != "" {
		return resID, assets.FileURL(resID)
	}
	if strings.HasPrefix(clean, "data:image/") {
		resID, storedURL, err := s.persistMarketingCoverDataURL(userID, clean)
		if err == nil && resID != "" {
			return resID, firstNonEmptyMarketing(storedURL, assets.FileURL(resID))
		}
		return "", ""
	}
	if _, err := outbound.ValidateOutboundURL(clean); err != nil {
		return "", clean
	}
	if ctx == nil {
		ctx = context.Background()
	}
	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, clean, nil)
	if err != nil {
		return "", clean
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "image/avif,image/webp,image/apng,image/*,*/*;q=0.8")
	if ref := platformCoverReferer(platform); ref != "" {
		req.Header.Set("Referer", ref)
	}
	resp, err := outbound.OutboundHTTPClient(10 * time.Second).Do(req)
	if err != nil {
		return "", clean
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", clean
	}
	const maxCoverBytes = 8 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxCoverBytes+1))
	if err != nil || len(body) == 0 || len(body) > maxCoverBytes {
		return "", clean
	}
	mimeType := strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0])
	if !strings.HasPrefix(strings.ToLower(mimeType), "image/") {
		detected := http.DetectContentType(body)
		if strings.HasPrefix(detected, "image/") {
			mimeType = detected
		} else {
			return "", clean
		}
	}
	dataURL := "data:" + strings.ToLower(mimeType) + ";base64," + base64.StdEncoding.EncodeToString(body)
	resID, storedURL, err := s.persistMarketingCoverDataURL(userID, dataURL)
	if err != nil || resID == "" {
		return "", clean
	}
	return resID, firstNonEmptyMarketing(storedURL, assets.FileURL(resID))
}

type MarketingAnalyticsQuery struct {
	RangeDays int    // 7 | 30 | 0(custom)
	StartDate string
	EndDate   string
	Platform  string
}

type MarketingDimensionSummary struct {
	Key            string `json:"key"`
	Label          string `json:"label"`
	RecordCount    int    `json:"recordCount"`
	TotalViews     *int64 `json:"totalViews"`
	TotalLikes     *int64 `json:"totalLikes"`
	TotalComments  *int64 `json:"totalComments"`
	TotalFavorites *int64 `json:"totalFavorites"`
	TotalShares    *int64 `json:"totalShares"`
	FollowerDelta  *int64 `json:"followerDelta"`
}

type MarketingAnalyticsOverview struct {
	HasRealData        bool                        `json:"hasRealData"`
	RangeStart         string                      `json:"rangeStart"`
	RangeEnd           string                      `json:"rangeEnd"`
	TotalRecords       int                         `json:"totalRecords"`
	TotalViews         *int64                      `json:"totalViews"`
	TotalLikes         *int64                      `json:"totalLikes"`
	TotalComments      *int64                      `json:"totalComments"`
	TotalFavorites     *int64                      `json:"totalFavorites"`
	TotalShares        *int64                      `json:"totalShares"`
	TotalFollowerDelta *int64                      `json:"totalFollowerDelta"`
	ByPlatform         []MarketingDimensionSummary `json:"byPlatform"`
	ByVideo            []MarketingDimensionSummary `json:"byVideo"`
	ByProduct          []MarketingDimensionSummary `json:"byProduct"`
	BySourceType       []MarketingDimensionSummary `json:"byCreationSource"`
	ByPublishHour      []MarketingDimensionSummary `json:"byPublishTime"`
	Records            []model.PublishMetric       `json:"records"`
	EmptyStateGuide    string                      `json:"emptyStateGuide"`
}

func normalizeMetricURLKey(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" {
		return strings.TrimRight(strings.ToLower(trimmed), "/")
	}
	host := strings.ToLower(parsed.Host)
	host = strings.TrimPrefix(host, "www.")
	path := strings.TrimRight(parsed.Path, "/")
	q := url.Values{}
	if strings.Contains(host, "youtube.com") {
		if v := parsed.Query().Get("v"); v != "" {
			q.Set("v", v)
		}
	} else if strings.Contains(host, "bilibili.com") {
		if p := parsed.Query().Get("p"); p != "" && p != "1" {
			q.Set("p", p)
		}
	}
	out := host + path
	if enc := q.Encode(); enc != "" {
		out += "?" + enc
	}
	return out
}

var reMarketingWorkURL = regexp.MustCompile(`(?i)https?://[a-z0-9\-._~:/?#\[\]@!$&'()*+,;=%]+`)

func detectMarketingPlatformFromURL(raw string) (string, string) {
	clean := strings.TrimSpace(raw)
	if match := reMarketingWorkURL.FindString(clean); match != "" {
		clean = strings.TrimRight(match, ".,;!?)]}'\"")
	}
	if !strings.HasPrefix(strings.ToLower(clean), "http") {
		clean = "https://" + clean
	}
	u, err := url.Parse(clean)
	if err != nil || u.Hostname() == "" {
		return "", ""
	}
	host := strings.ToLower(u.Hostname())
	switch {
	case strings.Contains(host, "douyin.com"), strings.Contains(host, "iesdouyin.com"):
		return "douyin", clean
	case strings.Contains(host, "xiaohongshu.com"), strings.Contains(host, "xhslink.com"):
		return "xiaohongshu", clean
	case strings.Contains(host, "kuaishou.com"), strings.Contains(host, "chenzhongtech.com"):
		return "kuaishou", clean
	case strings.Contains(host, "channels.weixin.qq.com"):
		return "wechat_channels", clean
	case strings.Contains(host, "bilibili.com"), strings.Contains(host, "b23.tv"), strings.Contains(host, "bili2233.cn"):
		return "bilibili", clean
	case strings.Contains(host, "youtube.com"), strings.Contains(host, "youtu.be"):
		return "youtube", clean
	case strings.Contains(host, "tiktok.com"):
		return "tiktok", clean
	case strings.Contains(host, "instagram.com"):
		return "instagram", clean
	case host == "x.com", strings.HasSuffix(host, ".x.com"), strings.Contains(host, "twitter.com"):
		return "x", clean
	default:
		return "", clean
	}
}

func extractMarketingExternalIDFallback(platform, rawURL string) string {
	switch platform {
	case "douyin":
		if m := regexp.MustCompile(`(?:/video/|/note/|modal_id=|aweme_id=|vid=)(\d{8,})`).FindStringSubmatch(rawURL); len(m) > 1 {
			return m[1]
		}
	case "bilibili":
		if m := regexp.MustCompile(`(BV[0-9A-Za-z]{10}|av\d+)`).FindStringSubmatch(rawURL); len(m) > 1 {
			return m[1]
		}
	case "xiaohongshu":
		if m := regexp.MustCompile(`/(?:explore|discovery/item|item|notes?)/([0-9a-fA-F]{24})`).FindStringSubmatch(rawURL); len(m) > 1 {
			return m[1]
		}
	case "kuaishou":
		if m := regexp.MustCompile(`(?:/short-video/|/fw/photo/|photoId=)([0-9A-Za-z]{8,32})`).FindStringSubmatch(rawURL); len(m) > 1 {
			return m[1]
		}
	}
	return ""
}

type ParseMarketingWorkLinkRequest struct {
	URL      string `json:"url"`
	Platform string `json:"platform,omitempty"`
}

type ParseMarketingWorkLinkResponse struct {
	Recognized        bool       `json:"recognized"`
	Platform          string     `json:"platform"`
	PlatformName      string     `json:"platformName"`
	PublishedURL      string     `json:"publishedUrl"`
	ExternalPostID    string     `json:"externalPostId,omitempty"`
	Title             string     `json:"title,omitempty"`
	Author            string     `json:"author,omitempty"`
	ProductName       string     `json:"productName,omitempty"`
	CoverURL          string     `json:"coverUrl,omitempty"`
	PublishedAt       *time.Time `json:"publishedAt,omitempty"`
	Views             *int64     `json:"views"`
	Likes             *int64     `json:"likes"`
	Comments          *int64     `json:"comments"`
	Favorites         *int64     `json:"favorites"`
	Shares            *int64     `json:"shares"`
	MatchedTaskItemID string     `json:"matchedTaskItemId,omitempty"`
	MatchedAssetID    string     `json:"matchedAssetId,omitempty"`
	VideoSource       string     `json:"videoSource,omitempty"`
	Source            string     `json:"source"` // public_parser | workspace_match | fallback
	NeedsCreatorSync  bool       `json:"needsCreatorSync"`
	Notice            string     `json:"notice,omitempty"`
}

// ParseMarketingWorkLink 解析作品分享链接或文案，自动提取平台、标题、关联商品、发布时间与公开互动指标（不下载视频文件）。
func (s *Service) ParseMarketingWorkLink(ctx context.Context, actorUserID, teamID string, req ParseMarketingWorkLinkRequest) (*ParseMarketingWorkLinkResponse, error) {
	_, workspaceID, err := s.marketingScope(actorUserID, teamID)
	if err != nil {
		return nil, err
	}
	raw := strings.TrimSpace(req.URL)
	if raw == "" {
		return nil, BadAuthRequest("请先粘贴作品链接或分享文案")
	}

	resp := &ParseMarketingWorkLinkResponse{
		Platform: normalizeMarketingPlatformID(req.Platform),
		Source:   "fallback",
	}

	fallbackPlat, extractedURL := detectMarketingPlatformFromURL(raw)
	if fallbackPlat != "" {
		resp.Platform = fallbackPlat
	}
	if extractedURL != "" {
		resp.PublishedURL = extractedURL
	} else {
		resp.PublishedURL = raw
	}
	resp.ExternalPostID = extractMarketingExternalIDFallback(resp.Platform, resp.PublishedURL)

	var parseErr error
	parser := s.videoLinkParser()
	if link, idErr := parser.Identify(raw); idErr == nil && link != nil {
		if norm := normalizeMarketingPlatformID(link.Platform.Info().Key); norm != "" {
			resp.Platform = norm
		}
		resp.PublishedURL = link.URL.String()
		parseCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		if parsed, pErr := parser.Parse(parseCtx, link, nil); pErr == nil && parsed != nil {
			meta := parsed.Metadata()
			resp.Recognized = true
			resp.Source = "public_parser"
			if norm := normalizeMarketingPlatformID(meta.Platform); norm != "" {
				resp.Platform = norm
			}
			if meta.SourceURL != "" {
				resp.PublishedURL = meta.SourceURL
			}
			if meta.ID != "" {
				resp.ExternalPostID = meta.ID
			}
			resp.Title = strings.TrimSpace(meta.Title)
			resp.Author = strings.TrimSpace(meta.Author)
			resp.ProductName = strings.TrimSpace(meta.ProductName)
			resp.CoverURL = strings.TrimSpace(meta.CoverURL)
			resp.PublishedAt = meta.PublishedAt
			if meta.Stats != nil {
				resp.Views = meta.Stats.Views
				resp.Likes = meta.Stats.Likes
				resp.Comments = meta.Stats.Comments
				resp.Favorites = meta.Stats.Favorites
				resp.Shares = meta.Stats.Shares
			}
		} else {
			parseErr = pErr
		}
	} else {
		parseErr = idErr
	}

	if cap, ok := s.MarketingPlatformByID(resp.Platform); ok {
		resp.PlatformName = cap.Name
	} else if resp.Platform != "" {
		resp.PlatformName = resp.Platform
	}

	// 与工作空间已发布任务、视频资产及历史登记记录交叉匹配，自动补全标题/商品/来源
	if matched, mErr := s.repo.MatchPublishTaskItemForMetric(actorUserID, workspaceID, "", "", resp.Title, resp.Platform, resp.PublishedURL, resp.ExternalPostID); mErr == nil && matched != nil {
		resp.MatchedTaskItemID = matched.ID
		if resp.MatchedAssetID == "" {
			resp.MatchedAssetID = matched.AssetID
		}
		if resp.Title == "" {
			resp.Title = strings.TrimSpace(matched.AssetTitle)
		}
		if resp.VideoSource == "" {
			resp.VideoSource = matched.SourceType
		}
		if resp.PublishedURL == "" {
			resp.PublishedURL = matched.PublishedURL
		}
		if resp.ExternalPostID == "" {
			resp.ExternalPostID = matched.ExternalPostID
		}
		if !resp.Recognized {
			resp.Source = "workspace_match"
			resp.Recognized = true
		}
	}
	if prevMetric, pmErr := s.repo.FindLatestPublishMetricByURLOrPostID(actorUserID, workspaceID, resp.Platform, resp.PublishedURL, resp.ExternalPostID); pmErr == nil && prevMetric != nil {
		if resp.ProductName == "" && strings.TrimSpace(prevMetric.ProductName) != "" {
			resp.ProductName = strings.TrimSpace(prevMetric.ProductName)
		}
		if resp.Title == "" && strings.TrimSpace(prevMetric.AssetTitle) != "" {
			resp.Title = strings.TrimSpace(prevMetric.AssetTitle)
		}
		if resp.MatchedAssetID == "" {
			resp.MatchedAssetID = prevMetric.AssetID
		}
		if resp.VideoSource == "" {
			resp.VideoSource = prevMetric.VideoSource
		}
		if resp.CoverURL == "" {
			resp.CoverURL = extractPublishMetricCoverURL(*prevMetric)
		}
	}
	if resp.MatchedAssetID != "" && resp.ProductName == "" {
		if asset, aErr := s.ResolveMarketingAsset(actorUserID, teamID, resp.MatchedAssetID); aErr == nil && asset != nil {
			if strings.TrimSpace(asset.ProductInfo.Name) != "" {
				resp.ProductName = strings.TrimSpace(asset.ProductInfo.Name)
			}
			if resp.Title == "" && strings.TrimSpace(asset.Title) != "" {
				resp.Title = strings.TrimSpace(asset.Title)
			}
		}
	}

	if resp.Views == nil {
		resp.NeedsCreatorSync = true
	}

	switch {
	case resp.Source == "public_parser" && resp.Views == nil:
		resp.Notice = "已自动识别公开信息；该平台未对公开页返回播放量，如已连接浏览器助手将自动补采创作者后台真实数据。"
	case resp.Source == "public_parser":
		resp.Notice = "已自动识别作品标题与公开数据，请核对商品名称后保存。"
	case resp.Source == "workspace_match":
		resp.Notice = "已匹配站内发布任务与商品信息；如需实时播放/点赞数据，可通过浏览器助手一键补采或手动补充。"
	case parseErr != nil:
		resp.Notice = "未能直接读取该链接公开页（" + clampRunes(parseErr.Error(), 90) + "）；已识别平台，可由浏览器助手补采或手动填写。"
	default:
		resp.Notice = "已识别平台，请确认作品信息或连接浏览器助手自动补采。"
	}

	return resp, nil
}

func (s *Service) DeleteMarketingMetric(actorUserID, teamID, metricID string) error {
	_, workspaceID, err := s.marketingScope(actorUserID, teamID)
	if err != nil {
		return err
	}
	cleanID := strings.TrimSpace(metricID)
	if cleanID == "" {
		return BadAuthRequest("缺少数据记录 ID")
	}
	deleted, err := s.repo.DeletePublishMetric(actorUserID, workspaceID, cleanID)
	if err != nil {
		return err
	}
	if !deleted {
		return NotFound("运营数据记录不存在或已删除")
	}
	return nil
}

func (s *Service) RecordMarketingMetricsBatch(actorUserID, teamID string, inputs []RecordMarketingMetricInput) ([]model.PublishMetric, error) {
	_, workspaceID, err := s.marketingScope(actorUserID, teamID)
	if err != nil {
		return nil, err
	}
	return s.saveMarketingMetricsInternal(actorUserID, teamID, workspaceID, inputs)
}

func (s *Service) RecordMarketingMetricsFromDevice(device *model.MarketingDevice, inputs []RecordMarketingMetricInput) ([]model.PublishMetric, error) {
	for i := range inputs {
		if inputs[i].SourceType == "" {
			inputs[i].SourceType = "creator_assist"
		}
	}
	return s.saveMarketingMetricsInternal(device.UserID, "", device.WorkspaceID, inputs)
}

func (s *Service) saveMarketingMetricsInternal(userID, teamID, workspaceID string, inputs []RecordMarketingMetricInput) ([]model.PublishMetric, error) {
	if len(inputs) == 0 {
		return nil, BadAuthRequest("未提供运营数据记录")
	}
	now := time.Now().UTC()
	today := now.In(time.FixedZone("CST", 8*3600)).Format("2006-01-02")
	saved := make([]model.PublishMetric, 0, len(inputs))

	for _, in := range inputs {
		plat := normalizeMarketingPlatformID(in.Platform)
		if _, ok := s.MarketingPlatformByID(plat); !ok {
			return nil, BadAuthRequest("不支持的平台标识：" + in.Platform)
		}
		src := strings.TrimSpace(in.SourceType)
		if src != "official_api" && src != "creator_assist" && src != "report_import" && src != "manual_entry" {
			src = "manual_entry"
		}
		mDate := strings.TrimSpace(in.MetricDate)
		if mDate == "" {
			mDate = today
		}

		taskID := strings.TrimSpace(in.TaskID)
		itemID := strings.TrimSpace(in.TaskItemID)
		assetID := strings.TrimSpace(in.AssetID)
		assetTitle := strings.TrimSpace(in.AssetTitle)
		videoSource := strings.TrimSpace(in.VideoSource)
		productName := strings.TrimSpace(in.ProductName)
		pubURL := strings.TrimSpace(in.PublishedURL)
		extPostID := strings.TrimSpace(in.ExternalPostID)
		pubAt := in.PublishedAt

		if itemID != "" {
			if item, findErr := s.repo.PublishTaskItemForScope(userID, workspaceID, itemID); findErr == nil && item != nil {
				taskID = item.TaskID
				if assetID == "" {
					assetID = item.AssetID
				}
				if assetTitle == "" {
					assetTitle = item.AssetTitle
				}
				if videoSource == "" {
					videoSource = item.SourceType
				}
				if pubURL == "" {
					pubURL = item.PublishedURL
				}
				if extPostID == "" {
					extPostID = item.ExternalPostID
				}
				if pubAt == nil {
					pubAt = item.FinishedAt
				}
			}
		} else if matched, mErr := s.repo.MatchPublishTaskItemForMetric(userID, workspaceID, taskID, assetID, assetTitle, plat, pubURL, extPostID); mErr == nil && matched != nil {
			itemID = matched.ID
			taskID = matched.TaskID
			if assetID == "" {
				assetID = matched.AssetID
			}
			if assetTitle == "" {
				assetTitle = matched.AssetTitle
			}
			if videoSource == "" {
				videoSource = matched.SourceType
			}
			if pubURL == "" {
				pubURL = matched.PublishedURL
			}
			if extPostID == "" {
				extPostID = matched.ExternalPostID
			}
			if pubAt == nil {
				pubAt = matched.FinishedAt
			}
		}

		extraJSON := ""
		var ex publishMetricExtra
		if prevMetric, pmErr := s.repo.FindLatestPublishMetricByURLOrPostID(userID, workspaceID, plat, pubURL, extPostID); pmErr == nil && prevMetric != nil {
			ex = parsePublishMetricExtra(prevMetric.ExtraJSON)
		}
		if rawCover := strings.TrimSpace(in.CoverURL); rawCover != "" {
			if ex.CoverResourceID == "" || extractCanonicalResourceID(rawCover) != "" {
				covResID, covURL := s.cacheMarketingExternalCover(context.Background(), userID, plat, rawCover)
				if covResID != "" {
					ex.CoverResourceID = covResID
					ex.CoverURL = covURL
				} else if covURL != "" {
					ex.CoverURL = covURL
				}
				if !strings.HasPrefix(rawCover, "data:") && extractCanonicalResourceID(rawCover) == "" {
					ex.SourceCoverURL = rawCover
				}
			}
		} else if ex.CoverResourceID == "" && ex.CoverURL == "" && assetID != "" {
			if asset, aErr := s.ResolveMarketingAsset(userID, teamID, assetID); aErr == nil && asset != nil {
				if productName == "" {
					productName = strings.TrimSpace(asset.ProductInfo.Name)
				}
				if asset.CoverResourceID != "" {
					ex.CoverResourceID = asset.CoverResourceID
					ex.CoverURL = firstNonEmptyMarketing(asset.CoverURL, assets.FileURL(asset.CoverResourceID))
				} else if asset.CoverURL != "" {
					ex.CoverURL = asset.CoverURL
				}
			}
		}
		if productName == "" && assetID != "" {
			if asset, aErr := s.ResolveMarketingAsset(userID, teamID, assetID); aErr == nil && asset != nil {
				productName = strings.TrimSpace(asset.ProductInfo.Name)
			}
		}
		extraJSON = encodePublishMetricExtra(ex)

		row := model.PublishMetric{
			ID:             kernel.NewID(),
			UserID:         userID,
			WorkspaceID:    workspaceID,
			TaskID:         taskID,
			TaskItemID:     itemID,
			AssetID:        assetID,
			AssetTitle:     clampRunes(firstNonEmptyMarketing(assetTitle, "已发布作品"), 220),
			SourceType:     src,
			VideoSource:    videoSource,
			ProductName:    clampRunes(productName, 180),
			Platform:       plat,
			AccountID:      strings.TrimSpace(in.AccountID),
			ExternalPostID: extPostID,
			PublishedURL:   pubURL,
			PublishedAt:    pubAt,
			MetricDate:     mDate,
			Views:          in.Views,
			Likes:          in.Likes,
			Comments:       in.Comments,
			Favorites:      in.Favorites,
			Shares:         in.Shares,
			FollowerDelta:  in.FollowerDelta,
			ExtraJSON:      extraJSON,
			CollectedAt:    now,
			CreatedAt:      now,
			UpdatedAt:      now,
		}
		if err := s.repo.UpsertPublishMetric(&row); err != nil {
			return nil, err
		}
		saved = append(saved, row)
	}
	return saved, nil
}

func (s *Service) GetMarketingAnalytics(actorUserID, teamID string, q MarketingAnalyticsQuery) (*MarketingAnalyticsOverview, error) {
	_, workspaceID, err := s.marketingScope(actorUserID, teamID)
	if err != nil {
		return nil, err
	}
	cst := time.FixedZone("CST", 8*3600)
	now := time.Now().In(cst)
	endStr := strings.TrimSpace(q.EndDate)
	if endStr == "" {
		endStr = now.Format("2006-01-02")
	}
	startStr := strings.TrimSpace(q.StartDate)
	if startStr == "" {
		days := q.RangeDays
		if days <= 0 {
			days = 7
		}
		startStr = now.AddDate(0, 0, -(days - 1)).Format("2006-01-02")
	}
	plat := normalizeMarketingPlatformID(q.Platform)

	rows, err := s.repo.ListPublishMetrics(actorUserID, workspaceID, plat, startStr, endStr, 500)
	if err != nil {
		return nil, err
	}

	// 按作品（TaskItemID 或 Platform+ExternalPostID/归一化URL/AssetTitle）取区间内最新一条快照汇总，避免同一作品多日重复累加
	latestByPost := make(map[string]model.PublishMetric)
	for _, r := range rows {
		key := r.TaskItemID
		if key == "" {
			ident := firstNonEmptyMarketing(r.ExternalPostID, normalizeMetricURLKey(r.PublishedURL), strings.TrimSpace(r.AssetTitle))
			if ident != "" {
				key = r.Platform + "|" + ident
			} else {
				key = r.Platform + "|" + r.ID
			}
		}
		if prev, exists := latestByPost[key]; !exists || r.MetricDate > prev.MetricDate || (r.MetricDate == prev.MetricDate && r.CollectedAt.After(prev.CollectedAt)) {
			latestByPost[key] = r
		}
	}

	deduped := make([]model.PublishMetric, 0, len(latestByPost))
	for _, r := range latestByPost {
		deduped = append(deduped, r)
	}
	sort.Slice(deduped, func(i, j int) bool {
		return deduped[i].CollectedAt.After(deduped[j].CollectedAt)
	})

	overview := &MarketingAnalyticsOverview{
		HasRealData:     len(deduped) > 0,
		RangeStart:      startStr,
		RangeEnd:        endStr,
		TotalRecords:    len(deduped),
		ByPlatform:      []MarketingDimensionSummary{},
		ByVideo:         []MarketingDimensionSummary{},
		ByProduct:       []MarketingDimensionSummary{},
		BySourceType:    []MarketingDimensionSummary{},
		ByPublishHour:   []MarketingDimensionSummary{},
		Records:         rows,
		EmptyStateGuide: "当前时间范围内暂无已授权同步的真实运营数据。您可以通过以下真实方式接入：1) 使用 MeiyeAI 营销助手在已登录创作者后台读取本人作品数据；2) 导入平台创作者中心导出的 CSV 运营报表；3) 手动录入已发布作品数据；4) 配置平台官方开放 API 授权。",
	}
	if len(deduped) == 0 {
		return overview, nil
	}

	type accBucket struct {
		key, label string
		count      int
		views      *int64
		likes      *int64
		comments   *int64
		favorites  *int64
		shares     *int64
		followers  *int64
	}
	addNullable := func(dst **int64, src *int64) {
		if src == nil {
			return
		}
		if *dst == nil {
			v := *src
			*dst = &v
		} else {
			v := **dst + *src
			*dst = &v
		}
	}
	accumulate := func(m map[string]*accBucket, key, label string, row model.PublishMetric) {
		if key == "" {
			return
		}
		b, ok := m[key]
		if !ok {
			b = &accBucket{key: key, label: label}
			m[key] = b
		}
		b.count++
		addNullable(&b.views, row.Views)
		addNullable(&b.likes, row.Likes)
		addNullable(&b.comments, row.Comments)
		addNullable(&b.favorites, row.Favorites)
		addNullable(&b.shares, row.Shares)
		addNullable(&b.followers, row.FollowerDelta)
	}
	toSortedList := func(m map[string]*accBucket) []MarketingDimensionSummary {
		list := make([]MarketingDimensionSummary, 0, len(m))
		for _, b := range m {
			list = append(list, MarketingDimensionSummary{
				Key:            b.key,
				Label:          b.label,
				RecordCount:    b.count,
				TotalViews:     b.views,
				TotalLikes:     b.likes,
				TotalComments:  b.comments,
				TotalFavorites: b.favorites,
				TotalShares:    b.shares,
				FollowerDelta:  b.followers,
			})
		}
		sort.Slice(list, func(i, j int) bool {
			vi := int64(-1)
			vj := int64(-1)
			if list[i].TotalViews != nil {
				vi = *list[i].TotalViews
			}
			if list[j].TotalViews != nil {
				vj = *list[j].TotalViews
			}
			return vi > vj
		})
		return list
	}

	platBuckets := map[string]*accBucket{}
	videoBuckets := map[string]*accBucket{}
	prodBuckets := map[string]*accBucket{}
	srcBuckets := map[string]*accBucket{}
	hourBuckets := map[string]*accBucket{}

	for _, r := range deduped {
		addNullable(&overview.TotalViews, r.Views)
		addNullable(&overview.TotalLikes, r.Likes)
		addNullable(&overview.TotalComments, r.Comments)
		addNullable(&overview.TotalFavorites, r.Favorites)
		addNullable(&overview.TotalShares, r.Shares)
		addNullable(&overview.TotalFollowerDelta, r.FollowerDelta)

		cap, _ := s.MarketingPlatformByID(r.Platform)
		accumulate(platBuckets, r.Platform, firstNonEmptyMarketing(cap.Name, r.Platform), r)

		vKey := firstNonEmptyMarketing(r.AssetID, r.AssetTitle)
		accumulate(videoBuckets, vKey, firstNonEmptyMarketing(r.AssetTitle, vKey), r)

		if r.ProductName != "" {
			accumulate(prodBuckets, r.ProductName, r.ProductName, r)
		}
		srcKey := firstNonEmptyMarketing(r.VideoSource, "unspecified")
		accumulate(srcBuckets, srcKey, marketingSourceLabel(srcKey), r)

		if r.PublishedAt != nil {
			h := r.PublishedAt.In(cst).Hour()
			slot := fmt.Sprintf("%02d:00-%02d:59", (h/3)*3, (h/3)*3+2)
			accumulate(hourBuckets, slot, slot, r)
		}
	}

	overview.ByPlatform = toSortedList(platBuckets)
	overview.ByVideo = toSortedList(videoBuckets)
	overview.ByProduct = toSortedList(prodBuckets)
	overview.BySourceType = toSortedList(srcBuckets)
	overview.ByPublishHour = toSortedList(hourBuckets)
	return overview, nil
}

func marketingSourceLabel(src string) string {
	switch src {
	case "video_replication":
		return "视频复刻"
	case "video_creation":
		return "视频创作"
	case "lingxi_hub":
		return "灵犀中枢"
	case "viral_video":
		return "爆款视频生成"
	case "video_generation":
		return "普通视频生成"
	case "canvas_video":
		return "无限画布视频"
	case "drama_final":
		return "AI短剧成片"
	case "timeline_render":
		return "时间线渲染视频"
	case "works_library":
		return "历史作品"
	case "local_upload":
		return "本地上传"
	default:
		return "站内视频作品"
	}
}

type MarketingAIReviewRequest struct {
	Action      string `json:"action"` // performance_review | next_suggestions | replan_from_top | same_product_plan
	RangeDays   int    `json:"rangeDays"`
	StartDate   string `json:"startDate,omitempty"`
	EndDate     string `json:"endDate,omitempty"`
	Platform    string `json:"platform,omitempty"`
	ProductName string `json:"productName,omitempty"`
}

type MarketingAIReviewResponse struct {
	Action          string   `json:"action"`
	Summary         string   `json:"summary"`
	Highlights      []string `json:"highlights"`
	Recommendations []string `json:"recommendations"`
	NextVideoBrief  string   `json:"nextVideoBrief,omitempty"`
	BasedOnRecords  int      `json:"basedOnRecords"`
	ModelUsed       string   `json:"modelUsed"`
}

// GenerateMarketingAIReview 仅依据当前工作空间已采集的真实运营数据进行 AI 复盘与下期视频策划。
func (s *Service) GenerateMarketingAIReview(ctx context.Context, actorUserID, teamID string, req MarketingAIReviewRequest) (*MarketingAIReviewResponse, error) {
	overview, err := s.GetMarketingAnalytics(actorUserID, teamID, MarketingAnalyticsQuery{
		RangeDays: req.RangeDays,
		StartDate: req.StartDate,
		EndDate:   req.EndDate,
		Platform:  req.Platform,
	})
	if err != nil {
		return nil, err
	}
	if !overview.HasRealData || overview.TotalRecords == 0 {
		return nil, BadAuthRequest("当前所选时间范围内没有任何真实运营数据，AI 复盘助手拒绝使用虚拟数据生成报告。请先同步或导入真实作品数据后再试。")
	}

	cfg, modelName, cfgErr := s.resolveMarketingTextConfig(actorUserID, false)
	if cfgErr != nil {
		return nil, cfgErr
	}

	dataJSON, _ := json.Marshal(map[string]any{
		"rangeStart":     overview.RangeStart,
		"rangeEnd":       overview.RangeEnd,
		"totalRecords":   overview.TotalRecords,
		"totalViews":     overview.TotalViews,
		"totalLikes":     overview.TotalLikes,
		"totalComments":  overview.TotalComments,
		"totalFavorites": overview.TotalFavorites,
		"totalShares":    overview.TotalShares,
		"byPlatform":     overview.ByPlatform,
		"byVideo":        overview.ByVideo,
		"byProduct":      overview.ByProduct,
		"byCreation":     overview.BySourceType,
		"byPublishTime":  overview.ByPublishHour,
	})

	action := firstNonEmptyMarketing(req.Action, "performance_review")
	if cfg.Mode == "mock" {
		return &MarketingAIReviewResponse{
			Action:          action,
			Summary:         fmt.Sprintf("基于 %s 至 %s 期间 %d 条真实已采集作品记录完成复盘分析（未采集字段已按空值排除，不计入均值）。", overview.RangeStart, overview.RangeEnd, overview.TotalRecords),
			Highlights:      []string{fmt.Sprintf("有效分析作品样本 %d 条", overview.TotalRecords), "已按平台、视频来源与发布时段完成真实对比"},
			Recommendations: []string{"优先复用互动率最高的视频创作方式制作同系列续集", "针对表现领先的平台保持当前发布时间窗口"},
			NextVideoBrief:  "建议直接进入「视频创作 / 灵犀中枢」，沿用本期点击与互动最优作品的前 3 秒场景切入结构，聚焦单一核心卖点制作 15-25 秒竖屏新片。",
			BasedOnRecords:  overview.TotalRecords,
			ModelUsed:       modelName,
		}, nil
	}

	sys := `你是 MeiyeAI 资深电商短视频数据复盘与内容策划专家。
只能严格依据输入 JSON 中的真实运营数据（null 代表该平台未采集该指标，绝不能把 null 当作 0 批评）进行分析。
输出严格 JSON：
{
  "summary": "整体表现核心结论（100-200字，引用真实数字）",
  "highlights": ["关键发现1", "关键发现2", "关键发现3"],
  "recommendations": ["可执行优化动作1", "可执行优化动作2", "可执行优化动作3"],
  "nextVideoBrief": "可直接用于 MeiyeAI 视频创作/灵犀中枢的下一支视频拍摄与脚本方案（含开场钩子、核心画面、时长建议）"
}`
	usr := fmt.Sprintf("操作目标：%s\n指定商品（可选）：%s\n真实运营数据汇总 JSON：\n%s", action, req.ProductName, string(dataJSON))
	var parsed MarketingAIReviewResponse
	if err := s.ecommerceChatJSON(ctx, cfg, "marketing-ai-review", sys, usr, nil, &parsed); err != nil {
		return nil, ecommerceErr("UPSTREAM_ERROR", "AI 运营复盘生成失败："+err.Error())
	}
	parsed.Action = action
	parsed.BasedOnRecords = overview.TotalRecords
	parsed.ModelUsed = modelName
	return &parsed, nil
}
