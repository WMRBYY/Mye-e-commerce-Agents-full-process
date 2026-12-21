package app

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"yingce/backend/internal/kernel"
	"yingce/backend/internal/model"
)

var dashboardCoverHydrateCooldown sync.Map

// ---------- 数据大屏：真实内容与粉丝监控看板（参考麦田 MIT 看板规则并适配 MeiyeAI 多租户架构） ----------

type FollowerHistoryDayInput struct {
	Day   string `json:"day"`
	Total *int64 `json:"total,omitempty"`
	Net   *int64 `json:"net,omitempty"`
	Gain  *int64 `json:"gain,omitempty"`
	Loss  *int64 `json:"loss,omitempty"`
}

type RecordMarketingFollowerInput struct {
	Platform       string                    `json:"platform"`
	AccountID      string                    `json:"accountId,omitempty"`
	SnapshotDay    string                    `json:"snapshotDay,omitempty"`
	TotalFollowers *int64                    `json:"totalFollowers,omitempty"`
	TodayNet       *int64                    `json:"todayNet,omitempty"`
	DailyGain      *int64                    `json:"dailyGain,omitempty"`
	DailyLoss      *int64                    `json:"dailyLoss,omitempty"`
	Source         string                    `json:"source,omitempty"`
	History        []FollowerHistoryDayInput `json:"history,omitempty"`
}

type DashboardSystemHealth struct {
	ServerReady         bool   `json:"serverReady"`
	StorageReady        bool   `json:"storageReady"`
	DevicesTotal        int    `json:"devicesTotal"`
	DevicesOnline       int    `json:"devicesOnline"`
	AccountsTotal       int    `json:"accountsTotal"`
	AccountsHealthy     int    `json:"accountsHealthy"`
	AccountsWarning     int    `json:"accountsWarning"`
	AccountsCheckedDay  bool   `json:"accountsCheckedDay"`
	AccountStatusLabel  string `json:"accountStatusLabel"`
	AccountStatusLevel  string `json:"accountStatusLevel"` // ok | warn | bad
}

type DashboardPlatformSeg struct {
	Platform     string  `json:"platform"`
	PlatformName string  `json:"platformName"`
	Value        int64   `json:"value"`
	SharePct     float64 `json:"sharePct"`
	ThreeDayGain *int64  `json:"threeDayGain,omitempty"`
}

type DashboardDailyViewBar struct {
	Day        string                 `json:"day"`
	State      string                 `json:"state"` // ok | before_publish | missing_data
	TotalViews *int64                 `json:"totalViews"`
	Segments   []DashboardPlatformSeg `json:"segments"`
}

type DashboardCumPoint struct {
	Hours float64 `json:"hours"`
	Views int64   `json:"views"`
}

type DashboardEpisodePlatformItem struct {
	TaskItemID    string `json:"taskItemId"`
	Platform      string `json:"platform"`
	PlatformName  string `json:"platformName"`
	Status        string `json:"status"`
	StatusLabel   string `json:"statusLabel"`
	StateTone     string `json:"stateTone"` // on | todo | bad | wait
	PublishedURL  string `json:"publishedUrl,omitempty"`
	Views         *int64 `json:"views"`
	Likes         *int64 `json:"likes"`
	Comments      *int64 `json:"comments"`
	Favorites     *int64 `json:"favorites"`
	Shares        *int64 `json:"shares"`
	Interactions  *int64 `json:"interactions"`
	StageDetail   string `json:"stageDetail,omitempty"`
}

type DashboardThreeDayDelta struct {
	Mode          string   `json:"mode"` // uncollected | first_day | delta
	ViewDelta     *int64   `json:"viewDelta,omitempty"`
	InterDelta    *int64   `json:"interDelta,omitempty"`
	RateDeltaPt   *float64 `json:"rateDeltaPt,omitempty"`
	SampledDays   int      `json:"sampledDays"`
}

type DashboardPreviousComparison struct {
	PrevTaskID      string   `json:"prevTaskId"`
	PrevTitle       string   `json:"prevTitle"`
	PrevShortName   string   `json:"prevShortName"`
	BenchmarkLabel  string   `json:"benchmarkLabel"` // 上一期同时段 | 上一期目前
	BenchmarkViews  int64    `json:"benchmarkViews"`
	CurrentRatioPct *float64 `json:"currentRatioPct,omitempty"`
}

type DashboardEpisodeCard struct {
	TaskID                 string                        `json:"taskId"`
	SequenceNumber         int                           `json:"sequenceNumber"`
	Title                  string                        `json:"title"`
	Subtitle               string                        `json:"subtitle,omitempty"`
	ShortName              string                        `json:"shortName"`
	CoverURL               string                        `json:"coverUrl,omitempty"`
	Eyebrow                string                        `json:"eyebrow"`
	Status                 string                        `json:"status"`
	StatusSummary          string                        `json:"statusSummary"`
	AnchorTime             time.Time                     `json:"anchorTime"`
	ScheduledAt            *time.Time                    `json:"scheduledAt,omitempty"`
	PublishedAt            *time.Time                    `json:"publishedAt,omitempty"`
	PublishedPlatformCount int                           `json:"publishedPlatformCount"`
	TotalPlatformCount     int                           `json:"totalPlatformCount"`
	HasCollectedViews      bool                          `json:"hasCollectedViews"`
	TotalViews             *int64                        `json:"totalViews"`
	TotalLikes             *int64                        `json:"totalLikes,omitempty"`
	TotalComments          *int64                        `json:"totalComments,omitempty"`
	TotalFavorites         *int64                        `json:"totalFavorites,omitempty"`
	TotalShares            *int64                        `json:"totalShares,omitempty"`
	TotalInteractions      *int64                        `json:"totalInteractions"`
	InteractionRatePct     *float64                      `json:"interactionRatePct"`
	LatestCollectedAt      *time.Time                    `json:"latestCollectedAt,omitempty"`
	ThreeDayDelta          DashboardThreeDayDelta        `json:"threeDayDelta"`
	PlatformComposition    []DashboardPlatformSeg        `json:"platformComposition"`
	Last3DaysBars          []DashboardDailyViewBar       `json:"last3DaysBars"`
	CumulativeCurve        []DashboardCumPoint           `json:"cumulativeCurve"`
	PrevCumulativeCurve    []DashboardCumPoint           `json:"prevCumulativeCurve,omitempty"`
	PreviousComparison     *DashboardPreviousComparison  `json:"previousComparison,omitempty"`
	Platforms              []DashboardEpisodePlatformItem `json:"platforms"`
}

type DashboardFollowerDayPoint struct {
	Day            string           `json:"day"`
	ReleaseMarker  string           `json:"releaseMarker,omitempty"`
	TotalFollowers *int64           `json:"totalFollowers"`
	NetDelta       *int64           `json:"netDelta"`
	ByPlatform     map[string]int64 `json:"byPlatform"`
	NetByPlatform  map[string]int64 `json:"netByPlatform"`
}

type DashboardFollowersPanel struct {
	TotalFollowers          *int64                      `json:"totalFollowers"`
	TodayNet                *int64                      `json:"todayNet"`
	WeekNet                 *int64                      `json:"weekNet"`
	MonthNet                *int64                      `json:"monthNet"`
	EnabledPlatformCount    int                         `json:"enabledPlatformCount"`
	RecordedPlatformCount   int                         `json:"recordedPlatformCount"`
	Composition             []DashboardPlatformSeg      `json:"composition"`
	Days30                  []DashboardFollowerDayPoint `json:"days30"`
	MissingHistoryPlatforms []string                    `json:"missingHistoryPlatforms"`
	HistoryCaption          string                      `json:"historyCaption"`
}

type DashboardRuleInsight struct {
	Kind string `json:"kind"` // gain | release_day | views | engagement | favorites
	Tag  string `json:"tag"`
	Tone string `json:"tone"` // green | blue | purple
	Text string `json:"text"`
}

type DashboardSparkPoint struct {
	Day   string `json:"day"`
	Total int64  `json:"total"`
}

type DashboardCardWorkRef struct {
	TaskID             string   `json:"taskId,omitempty"`
	ShortName          string   `json:"shortName"`
	Title              string   `json:"title"`
	Status             string   `json:"status,omitempty"`
	StatusLabel        string   `json:"statusLabel,omitempty"`
	Views              *int64   `json:"views"`
	InteractionRatePct *float64 `json:"interactionRatePct,omitempty"`
	PublishedURL       string   `json:"publishedUrl,omitempty"`
}

type DashboardPlatformCard struct {
	Platform        string                `json:"platform"`
	PlatformName    string                `json:"platformName"`
	FanUnit         string                `json:"fanUnit"`
	AccountNickname string                `json:"accountNickname,omitempty"`
	AccountStatus   string                `json:"accountStatus,omitempty"`
	TotalFollowers  *int64                `json:"totalFollowers"`
	TodayNet        *int64                `json:"todayNet"`
	WeekNet         *int64                `json:"weekNet"`
	Sparkline       []DashboardSparkPoint `json:"sparkline"`
	CurrentWork     *DashboardCardWorkRef `json:"currentWork,omitempty"`
	PreviousWork    *DashboardCardWorkRef `json:"previousWork,omitempty"`
}

type DashboardFeedEvent struct {
	ID           string    `json:"id"`
	Timestamp    time.Time `json:"timestamp"`
	LocalTime    string    `json:"localTime"`
	TaskShort    string    `json:"taskShort,omitempty"`
	Platform     string    `json:"platform,omitempty"`
	PlatformName string    `json:"platformName,omitempty"`
	ActionLabel  string    `json:"actionLabel"`
	ResultLabel  string    `json:"resultLabel"`
}

type DashboardSummaryStrip struct {
	PublishedTasks7d int    `json:"publishedTasks7d"`
	TotalViews7d     *int64 `json:"totalViews7d"`
	TotalInter7d     *int64 `json:"totalInter7d"`
	NetFollowers7d   *int64 `json:"netFollowers7d"`
}

type MarketingDashboardOverview struct {
	Timezone        string                  `json:"timezone"`
	ServerTime      time.Time               `json:"serverTime"`
	Health          DashboardSystemHealth   `json:"health"`
	HeroEpisodes    []DashboardEpisodeCard  `json:"heroEpisodes"`
	DefaultHeroIdx  int                     `json:"defaultHeroIdx"`
	Followers       DashboardFollowersPanel `json:"followers"`
	Insights        []DashboardRuleInsight  `json:"insights"`
	PlatformCards   []DashboardPlatformCard `json:"platformCards"`
	SummaryStrip    DashboardSummaryStrip   `json:"summaryStrip"`
	RecentFeed      []DashboardFeedEvent    `json:"recentFeed"`
}

var dashboardPlatformOrder = []string{
	"bilibili",
	"douyin",
	"xiaohongshu",
	"wechat_channels",
	"kuaishou",
	"youtube",
	"tiktok",
	"instagram",
	"x",
}

func platformFanUnit(platformID string) string {
	switch platformID {
	case "youtube":
		return "订阅"
	case "wechat_channels", "wechat-channels":
		return "关注者"
	default:
		return "粉丝"
	}
}

func shortEpisodeNick(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "未命名作品"
	}
	for _, sep := range []string{"｜", "|", "——", " - "} {
		if idx := strings.Index(trimmed, sep); idx > 0 {
			trimmed = strings.TrimSpace(trimmed[:idx])
			break
		}
	}
	for _, punc := range []string{"，", ",", "？", "?", "！", "!", "：", ":", "。"} {
		if idx := strings.Index(trimmed, punc); idx > 0 {
			cand := strings.TrimSpace(trimmed[:idx])
			if utf8.RuneCountInString(cand) >= 3 {
				trimmed = cand
				break
			}
		}
	}
	runes := []rune(trimmed)
	if len(runes) > 14 {
		return string(runes[:14])
	}
	return trimmed
}

func splitEpisodeHeadline(raw string) (string, string) {
	trimmed := strings.TrimSpace(raw)
	for _, sep := range []string{"｜", "|"} {
		if idx := strings.Index(trimmed, sep); idx > 0 {
			left := strings.TrimSpace(trimmed[:idx])
			right := strings.TrimSpace(trimmed[idx+len(sep):])
			return left, right
		}
	}
	return trimmed, ""
}

// RecordMarketingFollowerSnapshots 保存用户手工登记、CSV 批量导入或插件回传的真实每日粉丝快照，
// 并在平台仅返回每日净增趋势（如 B 站近 30 天净增）时按当日实测总数向前推导历史每日总数。
func (s *Service) RecordMarketingFollowerSnapshots(actorUserID, teamID string, inputs []RecordMarketingFollowerInput) (int, error) {
	_, workspaceID, err := s.marketingScope(actorUserID, teamID)
	if err != nil {
		return 0, err
	}
	return s.saveFollowerSnapshotsForScope(actorUserID, workspaceID, inputs, "manual_entry")
}

func (s *Service) RecordMarketingFollowersFromDevice(device *model.MarketingDevice, inputs []RecordMarketingFollowerInput) (int, error) {
	if device == nil {
		return 0, Unauthorized("设备未授权")
	}
	return s.saveFollowerSnapshotsForScope(device.UserID, device.WorkspaceID, inputs, "extension_live")
}

func (s *Service) saveFollowerSnapshotsForScope(userID, workspaceID string, inputs []RecordMarketingFollowerInput, defaultSource string) (int, error) {
	if len(inputs) == 0 {
		return 0, BadAuthRequest("至少需要提供一条真实粉丝快照")
	}
	if len(inputs) > 400 {
		return 0, BadAuthRequest("单次同步粉丝快照条数超出上限")
	}
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = time.FixedZone("CST", 8*3600)
	}
	now := time.Now().UTC()
	todayStr := now.In(loc).Format("2006-01-02")
	saved := 0

	for _, in := range inputs {
		platID := normalizeMarketingPlatformID(in.Platform)
		if _, ok := s.MarketingPlatformByID(platID); !ok {
			return saved, BadAuthRequest("不支持的平台标识：" + in.Platform)
		}
		if in.TotalFollowers != nil && *in.TotalFollowers < 0 {
			return saved, BadAuthRequest("粉丝总数不能为负数")
		}
		day := strings.TrimSpace(in.SnapshotDay)
		if day == "" {
			day = todayStr
		}
		if _, pErr := time.Parse("2006-01-02", day); pErr != nil {
			return saved, BadAuthRequest("快照日期格式必须为 YYYY-MM-DD：" + day)
		}
		src := firstNonEmptyMarketing(strings.TrimSpace(in.Source), defaultSource)
		accID := strings.TrimSpace(in.AccountID)

		if in.TotalFollowers != nil || in.TodayNet != nil || in.DailyGain != nil || in.DailyLoss != nil {
			snap := &model.MarketingFollowerSnapshot{
				ID:             kernel.NewID(),
				UserID:         userID,
				WorkspaceID:    workspaceID,
				Platform:       platID,
				AccountID:      accID,
				SnapshotDay:    day,
				TotalFollowers: in.TotalFollowers,
				DailyNet:       in.TodayNet,
				DailyGain:      in.DailyGain,
				DailyLoss:      in.DailyLoss,
				Source:         src,
				CollectedAt:    now,
			}
			if err := s.repo.UpsertMarketingFollowerSnapshot(snap); err != nil {
				return saved, err
			}
			saved++
		}

		// 处理平台后台附带的历史趋势（支持直接给 total 或仅给每日 net 向前反推）
		if len(in.History) > 0 {
			hist := make([]FollowerHistoryDayInput, 0, len(in.History))
			for _, h := range in.History {
				hd := strings.TrimSpace(h.Day)
				if _, pErr := time.Parse("2006-01-02", hd); pErr == nil && hd < day {
					h.Day = hd
					hist = append(hist, h)
				}
			}
			sort.Slice(hist, func(i, j int) bool { return hist[i].Day > hist[j].Day })
			if len(hist) > 0 && hist[0].Total == nil && in.TotalFollowers != nil {
				todayDelta := int64(0)
				if in.TodayNet != nil {
					todayDelta = *in.TodayNet
				}
				running := *in.TotalFollowers - todayDelta
				for idx := range hist {
					val := running
					if val < 0 {
						val = 0
					}
					hist[idx].Total = &val
					if hist[idx].Net != nil {
						running -= *hist[idx].Net
					}
				}
			}
			for _, h := range hist {
				if h.Total == nil && h.Net == nil {
					continue
				}
				backSnap := &model.MarketingFollowerSnapshot{
					ID:             kernel.NewID(),
					UserID:         userID,
					WorkspaceID:    workspaceID,
					Platform:       platID,
					AccountID:      accID,
					SnapshotDay:    h.Day,
					TotalFollowers: h.Total,
					DailyNet:       h.Net,
					DailyGain:      h.Gain,
					DailyLoss:      h.Loss,
					Source:         "extension_backfill",
					CollectedAt:    now,
				}
				if err := s.repo.UpsertMarketingFollowerSnapshot(backSnap); err != nil {
					return saved, err
				}
				saved++
			}
		}
	}
	return saved, nil
}

func (s *Service) GetMarketingDashboardOverview(actorUserID, teamID, tzName string) (*MarketingDashboardOverview, error) {
	_, workspaceID, err := s.marketingScope(actorUserID, teamID)
	if err != nil {
		return nil, err
	}
	tzName = firstNonEmptyMarketing(strings.TrimSpace(tzName), "Asia/Shanghai")
	loc, locErr := time.LoadLocation(tzName)
	if locErr != nil {
		loc = time.FixedZone("CST", 8*3600)
		tzName = "Asia/Shanghai"
	}

	nowUTC := time.Now().UTC()
	nowLocal := nowUTC.In(loc)
	todayStr := nowLocal.Format("2006-01-02")

	// 1. 系统与连接健康状态灯
	devices, _ := s.repo.ListMarketingDevices(actorUserID, workspaceID)
	activeDevices := 0
	onlineDevices := 0
	for _, d := range devices {
		if d.Status == "revoked" || d.RevokedAt != nil {
			continue
		}
		activeDevices++
		if d.LastSeenAt != nil && nowUTC.Sub(*d.LastSeenAt) <= 15*time.Minute {
			onlineDevices++
		}
	}
	accounts, _ := s.repo.ListMarketingAccounts(actorUserID, workspaceID)
	accMap := make(map[string]model.MarketingAccount, len(accounts))
	accByPlat := make(map[string]model.MarketingAccount)
	healthyAcc, warnAcc := 0, 0
	checkedToday := false
	for _, a := range accounts {
		accMap[a.ID] = a
		if _, exists := accByPlat[a.Platform]; !exists {
			accByPlat[a.Platform] = a
		}
		if a.LastCheckedAt != nil && a.LastCheckedAt.In(loc).Format("2006-01-02") == todayStr {
			checkedToday = true
		}
		switch a.Status {
		case model.MarketingAccountAuthorized, model.MarketingAccountLinked:
			healthyAcc++
		case model.MarketingAccountNotLoggedIn, model.MarketingAccountTokenExpired, model.MarketingAccountDeviceOffline, model.MarketingAccountNeedsReconfirm:
			warnAcc++
		}
	}
	accLevel, accLabel := "warn", "平台账号 尚未关联"
	if len(accounts) > 0 {
		if warnAcc > 0 {
			accLevel = "bad"
			accLabel = fmt.Sprintf("平台登录 %d 个待检查", warnAcc)
		} else if checkedToday {
			accLevel = "ok"
			accLabel = "平台登录 今日已检"
		} else {
			accLevel = "ok"
			accLabel = fmt.Sprintf("平台账号 %d 个已关联", healthyAcc)
		}
	}
	health := DashboardSystemHealth{
		ServerReady:        true,
		StorageReady:       true,
		DevicesTotal:       activeDevices,
		DevicesOnline:      onlineDevices,
		AccountsTotal:      len(accounts),
		AccountsHealthy:    healthyAcc,
		AccountsWarning:    warnAcc,
		AccountsCheckedDay: checkedToday,
		AccountStatusLabel: accLabel,
		AccountStatusLevel: accLevel,
	}

	// 2. 加载发布主任务、子任务与作品每日指标快照
	tasks, itemsMap, err := s.repo.ListPublishTasks(actorUserID, workspaceID, repositoryFilterAlias{Limit: 50})
	if err != nil {
		return nil, err
	}
	// 过滤已取消或纯空任务，按时间正序分配「第 N 期」序号
	validTasks := make([]model.PublishTask, 0, len(tasks))
	for _, t := range tasks {
		if t.Status == model.PublishAggregateCancelled {
			continue
		}
		validTasks = append(validTasks, t)
	}
	sort.Slice(validTasks, func(i, j int) bool {
		return taskAnchorUTC(validTasks[i], itemsMap[validTasks[i].ID]).Before(taskAnchorUTC(validTasks[j], itemsMap[validTasks[j].ID]))
	})
	taskSeq := make(map[string]int, len(validTasks))
	taskIDs := make([]string, 0, len(validTasks))
	taskShortByID := make(map[string]string, len(validTasks))
	for idx, t := range validTasks {
		taskSeq[t.ID] = idx + 1
		taskIDs = append(taskIDs, t.ID)
		taskShortByID[t.ID] = shortEpisodeNick(t.Title)
	}

	taskMetricsList, _ := s.repo.ListMetricsByTaskIDs(actorUserID, workspaceID, taskIDs)
	// 同时加载无 taskId 绑定的手工/CSV 作品指标（支持还没走发布流但已导入运营报表的真实作品展示）
	recentMetrics35d, _ := s.repo.ListPublishMetrics(
		actorUserID,
		workspaceID,
		"",
		nowLocal.AddDate(0, 0, -35).Format("2006-01-02"),
		todayStr,
		600,
	)

	metricsByTask := make(map[string][]model.PublishMetric)
	seenMetricID := make(map[string]bool)
	for _, m := range taskMetricsList {
		if m.TaskID != "" {
			metricsByTask[m.TaskID] = append(metricsByTask[m.TaskID], m)
			seenMetricID[m.ID] = true
		}
	}
	// 对尚未显式绑定 TaskID 的手工/CSV 指标，若 URL/作品ID/标题或资产 ID 与已有发布计划精确匹配，也归入对应期次展示
	for _, m := range recentMetrics35d {
		if seenMetricID[m.ID] || m.TaskID != "" {
			continue
		}
		mTitle := strings.TrimSpace(m.AssetTitle)
		mURLKey := normalizeMetricURLKey(m.PublishedURL)
		mExtID := strings.TrimSpace(m.ExternalPostID)
		for idx := len(validTasks) - 1; idx >= 0; idx-- {
			vt := validTasks[idx]
			matched := mTitle != "" && strings.EqualFold(mTitle, strings.TrimSpace(vt.Title))
			if !matched {
				for _, it := range itemsMap[vt.ID] {
					if (mExtID != "" && it.Platform == m.Platform && (it.ExternalPostID == mExtID || strings.Contains(it.PublishedURL, mExtID))) ||
						(mURLKey != "" && it.Platform == m.Platform && it.PublishedURL != "" && normalizeMetricURLKey(it.PublishedURL) == mURLKey) ||
						(m.AssetID != "" && it.AssetID == m.AssetID && it.Platform == m.Platform) ||
						(mTitle != "" && strings.EqualFold(mTitle, strings.TrimSpace(it.AssetTitle)) && it.Platform == m.Platform) {
						matched = true
						break
					}
				}
			}
			if matched {
				metricsByTask[vt.ID] = append(metricsByTask[vt.ID], m)
				break
			}
		}
	}

	last3Days := []string{
		nowLocal.AddDate(0, 0, -2).Format("2006-01-02"),
		nowLocal.AddDate(0, 0, -1).Format("2006-01-02"),
		todayStr,
	}

	// 构建每一期 Episode 详情（倒序：最新在前）
	allEpisodes := make([]DashboardEpisodeCard, 0, len(validTasks))
	for i := len(validTasks) - 1; i >= 0; i-- {
		t := validTasks[i]
		ep := s.buildDashboardEpisodeCard(t, taskSeq[t.ID], itemsMap[t.ID], metricsByTask[t.ID], accMap, loc, nowUTC, last3Days)
		allEpisodes = append(allEpisodes, ep)
	}
	// 若用户尚未创建发布任务，但已经在数据复盘登记过真实作品数据，按资产标题聚合生成真实作品卡（不丢弃真实录入记录）
	if len(allEpisodes) == 0 && len(recentMetrics35d) > 0 {
		allEpisodes = s.buildStandaloneMetricEpisodes(recentMetrics35d, loc, last3Days)
	}

	// 计算每一期的「上一期对比基准」（同龄口径优先，否则上期目前）
	for i := range allEpisodes {
		var prev *DashboardEpisodeCard
		for j := i + 1; j < len(allEpisodes); j++ {
			if allEpisodes[j].HasCollectedViews && allEpisodes[j].TotalViews != nil && *allEpisodes[j].TotalViews > 0 {
				prev = &allEpisodes[j]
				break
			}
		}
		if prev != nil {
			allEpisodes[i].PrevCumulativeCurve = prev.CumulativeCurve
			benchViews := *prev.TotalViews
			benchLabel := "上一期目前"
			elapsedHours := nowUTC.Sub(allEpisodes[i].AnchorTime.UTC()).Hours()
			if elapsedHours > 0 && len(prev.CumulativeCurve) > 0 {
				var sameAge *int64
				for _, pt := range prev.CumulativeCurve {
					if pt.Hours <= elapsedHours {
						v := pt.Views
						sameAge = &v
					}
				}
				if sameAge != nil && *sameAge > 0 {
					benchViews = *sameAge
					benchLabel = "上一期同时段"
				}
			}
			var ratio *float64
			if allEpisodes[i].HasCollectedViews && allEpisodes[i].TotalViews != nil && benchViews > 0 {
				r := float64(*allEpisodes[i].TotalViews) / float64(benchViews) * 100.0
				ratio = &r
			}
			allEpisodes[i].PreviousComparison = &DashboardPreviousComparison{
				PrevTaskID:      prev.TaskID,
				PrevTitle:       prev.Title,
				PrevShortName:   prev.ShortName,
				BenchmarkLabel:  benchLabel,
				BenchmarkViews:  benchViews,
				CurrentRatioPct: ratio,
			}
		}
	}

	// 挑选大卡轮播列表：未全部发完的任务 + 48 小时内刚发布的任务，若为空则取最近 3 期
	heroList := make([]DashboardEpisodeCard, 0, 5)
	for _, ep := range allEpisodes {
		hasOpen := ep.PublishedPlatformCount < ep.TotalPlatformCount
		recent48h := !ep.AnchorTime.After(nowLocal) && nowLocal.Sub(ep.AnchorTime) <= 48*time.Hour
		if hasOpen || recent48h {
			heroList = append(heroList, ep)
		}
	}
	if len(heroList) == 0 {
		for idx := 0; idx < len(allEpisodes) && idx < 4; idx++ {
			heroList = append(heroList, allEpisodes[idx])
		}
	}
	// 按发布时间从早到晚排轮播标签（与麦田「昨天 18:00 · 明天 18:00 · 11/18 18:00」一致），默认停在最近已发的一期
	sort.Slice(heroList, func(i, j int) bool {
		return heroList[i].AnchorTime.Before(heroList[j].AnchorTime)
	})
	defaultIdx := 0
	for idx, ep := range heroList {
		if !ep.AnchorTime.After(nowLocal) {
			defaultIdx = idx
		}
	}

	// 发布日锚点字典（用于在 30 天涨粉柱状图/趋势图上标注虚线与期名）
	releaseMarkers := make(map[string]string)
	for _, ep := range allEpisodes {
		if !ep.AnchorTime.After(nowLocal.Add(24 * time.Hour)) {
			d := ep.AnchorTime.In(loc).Format("2006-01-02")
			if _, exists := releaseMarkers[d]; !exists {
				releaseMarkers[d] = ep.ShortName
			}
		}
	}

	// 3. 粉丝 30 天引擎（严格区分真实快照与无历史，绝不用 0 冒充涨粉）
	start35Str := nowLocal.AddDate(0, 0, -34).Format("2006-01-02")
	followerRows, _ := s.repo.ListMarketingFollowerSnapshots(actorUserID, workspaceID, "", start35Str, todayStr)
	followersPanel, perPlatFollowers := s.buildFollowersPanel(followerRows, releaseMarkers, nowLocal)

	// 4. 按规则自动计算数据分析结论（有据才写，算不出不硬编）
	var curEp, refEp *DashboardEpisodeCard
	if len(heroList) > 0 {
		curEp = &heroList[defaultIdx]
	}
	for i := range allEpisodes {
		if allEpisodes[i].HasCollectedViews && allEpisodes[i].TotalViews != nil && *allEpisodes[i].TotalViews >= 20 {
			refEp = &allEpisodes[i]
			break
		}
	}
	if refEp == nil && curEp != nil && curEp.HasCollectedViews {
		refEp = curEp
	}
	insights := s.computeRuleBasedInsights(refEp, perPlatFollowers, nowLocal)

	// 5. 底部各平台粉丝与作品对比卡片
	var prevEpForCards *DashboardEpisodeCard
	if curEp != nil {
		for i := range allEpisodes {
			if allEpisodes[i].TaskID != curEp.TaskID && allEpisodes[i].HasCollectedViews {
				prevEpForCards = &allEpisodes[i]
				break
			}
		}
	}
	platformCards := s.buildPlatformCards(perPlatFollowers, accByPlat, curEp, prevEpForCards, refEp, nowLocal)

	// 6. 近 7 天汇总条与最近实时动态流
	summaryStrip := s.build7DaySummaryStrip(allEpisodes, recentMetrics35d, followersPanel.WeekNet, nowLocal)
	rawLogs, _ := s.repo.ListRecentPublishLogsForScope(actorUserID, workspaceID, 12)
	recentFeed := make([]DashboardFeedEvent, 0, len(rawLogs))
	for _, lg := range rawLogs {
		pName := ""
		if cap, ok := s.MarketingPlatformByID(lg.Platform); ok {
			pName = cap.Name
		}
		recentFeed = append(recentFeed, DashboardFeedEvent{
			ID:           lg.ID,
			Timestamp:    lg.CreatedAt,
			LocalTime:    lg.CreatedAt.In(loc).Format("15:04"),
			TaskShort:    taskShortByID[lg.TaskID],
			Platform:     lg.Platform,
			PlatformName: pName,
			ActionLabel:  humanizeLogAction(lg.Action),
			ResultLabel:  firstNonEmptyMarketing(strings.TrimSpace(lg.Message), lg.ToStatus),
		})
	}

	s.scheduleMissingCoverHydration(actorUserID, teamID, workspaceID, heroList)

	return &MarketingDashboardOverview{
		Timezone:       tzName,
		ServerTime:     nowUTC,
		Health:         health,
		HeroEpisodes:   heroList,
		DefaultHeroIdx: defaultIdx,
		Followers:      followersPanel,
		Insights:       insights,
		PlatformCards:  platformCards,
		SummaryStrip:   summaryStrip,
		RecentFeed:     recentFeed,
	}, nil
}

type MarketingWorkRefreshItem struct {
	Platform       string     `json:"platform"`
	ExternalPostID string     `json:"externalPostId,omitempty"`
	PublishedURL   string     `json:"publishedUrl"`
	Title          string     `json:"title,omitempty"`
	CoverURL       string     `json:"coverUrl,omitempty"`
	CoverUpdated   bool       `json:"coverUpdated"`
	Likes          *int64     `json:"likes,omitempty"`
	Comments       *int64     `json:"comments,omitempty"`
	Favorites      *int64     `json:"favorites,omitempty"`
	Shares         *int64     `json:"shares,omitempty"`
	Views          *int64     `json:"views,omitempty"`
	CollectedAt    *time.Time `json:"collectedAt,omitempty"`
	Status         string     `json:"status"` // ok | skipped | failed
	Reason         string     `json:"reason,omitempty"`
}

type MarketingWorkRefreshResult struct {
	RefreshedCount int                        `json:"refreshedCount"`
	CoversUpdated  int                        `json:"coversUpdated"`
	Items          []MarketingWorkRefreshItem `json:"items"`
}

func (s *Service) scheduleMissingCoverHydration(actorUserID, teamID, workspaceID string, episodes []DashboardEpisodeCard) {
	needsHydrate := false
	for _, ep := range episodes {
		if strings.TrimSpace(ep.CoverURL) != "" {
			continue
		}
		for _, p := range ep.Platforms {
			if strings.TrimSpace(p.PublishedURL) != "" {
				needsHydrate = true
				break
			}
		}
		if needsHydrate {
			break
		}
	}
	if !needsHydrate {
		return
	}
	key := actorUserID + "|" + workspaceID
	now := time.Now()
	if prev, ok := dashboardCoverHydrateCooldown.Load(key); ok {
		if last, isTime := prev.(time.Time); isTime && now.Sub(last) < 5*time.Minute {
			return
		}
	}
	dashboardCoverHydrateCooldown.Store(key, now)
	go func() {
		bgCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, _ = s.RefreshMarketingDashboardWorks(bgCtx, actorUserID, teamID)
	}()
}

// RefreshMarketingDashboardWorks 实时拉取大屏最近作品的公开详情、封面与互动指标（赞/评/藏/转），永久缓存封面并保留已有播放量。
func (s *Service) RefreshMarketingDashboardWorks(ctx context.Context, actorUserID, teamID string) (*MarketingWorkRefreshResult, error) {
	_, workspaceID, err := s.marketingScope(actorUserID, teamID)
	if err != nil {
		return nil, err
	}
	cst := time.FixedZone("CST", 8*3600)
	nowLocal := time.Now().In(cst)
	todayStr := nowLocal.Format("2006-01-02")
	startStr := nowLocal.AddDate(0, 0, -60).Format("2006-01-02")

	type targetWork struct {
		platform       string
		publishedURL   string
		externalPostID string
		taskID         string
		taskItemID     string
		assetID        string
		assetTitle     string
		productName    string
		videoSource    string
		hasCachedCover bool
	}

	seen := make(map[string]bool)
	targets := make([]targetWork, 0, 6)
	addTarget := func(t targetWork) {
		if len(targets) >= 6 || strings.TrimSpace(t.publishedURL) == "" {
			return
		}
		key := t.platform + "|" + firstNonEmptyMarketing(t.externalPostID, normalizeMetricURLKey(t.publishedURL))
		if seen[key] {
			return
		}
		seen[key] = true
		targets = append(targets, t)
	}

	metrics, _ := s.repo.ListPublishMetrics(actorUserID, workspaceID, "", startStr, todayStr, 120)
	for _, m := range metrics {
		ex := parsePublishMetricExtra(m.ExtraJSON)
		addTarget(targetWork{
			platform:       m.Platform,
			publishedURL:   strings.TrimSpace(m.PublishedURL),
			externalPostID: strings.TrimSpace(m.ExternalPostID),
			taskID:         m.TaskID,
			taskItemID:     m.TaskItemID,
			assetID:        m.AssetID,
			assetTitle:     m.AssetTitle,
			productName:    m.ProductName,
			videoSource:    m.VideoSource,
			hasCachedCover: ex.CoverResourceID != "",
		})
	}
	if len(targets) < 6 {
		tasks, itemsMap, _ := s.repo.ListPublishTasks(actorUserID, workspaceID, repositoryFilterAlias{Limit: 20})
		for _, tk := range tasks {
			for _, it := range itemsMap[tk.ID] {
				if it.Status == model.PublishStatusPublished && strings.TrimSpace(it.PublishedURL) != "" {
					addTarget(targetWork{
						platform:       it.Platform,
						publishedURL:   strings.TrimSpace(it.PublishedURL),
						externalPostID: strings.TrimSpace(it.ExternalPostID),
						taskID:         it.TaskID,
						taskItemID:     it.ID,
						assetID:        it.AssetID,
						assetTitle:     it.AssetTitle,
						videoSource:    it.SourceType,
						hasCachedCover: it.CoverResourceID != "",
					})
				}
			}
		}
	}

	result := &MarketingWorkRefreshResult{Items: make([]MarketingWorkRefreshItem, 0, len(targets))}
	if len(targets) == 0 {
		return result, nil
	}

	if ctx == nil {
		ctx = context.Background()
	}
	totalCtx, totalCancel := context.WithTimeout(ctx, 25*time.Second)
	defer totalCancel()
	parser := s.videoLinkParser()

	for _, t := range targets {
		item := MarketingWorkRefreshItem{
			Platform:       t.platform,
			ExternalPostID: t.externalPostID,
			PublishedURL:   t.publishedURL,
			Title:          t.assetTitle,
			Status:         "skipped",
		}
		if totalCtx.Err() != nil {
			item.Reason = "本轮刷新超时"
			result.Items = append(result.Items, item)
			continue
		}
		link, idErr := parser.Identify(t.publishedURL)
		if idErr != nil || link == nil {
			item.Reason = "暂不支持自动解析该作品链接"
			result.Items = append(result.Items, item)
			continue
		}
		parseCtx, cancel := context.WithTimeout(totalCtx, 12*time.Second)
		parsed, pErr := parser.Parse(parseCtx, link, nil)
		cancel()
		if pErr != nil || parsed == nil {
			item.Status = "failed"
			if pErr != nil {
				item.Reason = clampRunes(pErr.Error(), 90)
			} else {
				item.Reason = "未返回作品详情"
			}
			result.Items = append(result.Items, item)
			continue
		}
		meta := parsed.Metadata()
		in := RecordMarketingMetricInput{
			TaskID:         t.taskID,
			TaskItemID:     t.taskItemID,
			AssetID:        t.assetID,
			AssetTitle:     firstNonEmptyMarketing(strings.TrimSpace(meta.Title), t.assetTitle),
			VideoSource:    t.videoSource,
			ProductName:    firstNonEmptyMarketing(strings.TrimSpace(meta.ProductName), t.productName),
			CoverURL:       strings.TrimSpace(meta.CoverURL),
			Platform:       t.platform,
			ExternalPostID: firstNonEmptyMarketing(strings.TrimSpace(meta.ID), t.externalPostID),
			PublishedURL:   firstNonEmptyMarketing(strings.TrimSpace(meta.SourceURL), t.publishedURL),
			PublishedAt:    meta.PublishedAt,
			MetricDate:     todayStr,
			SourceType:     "creator_assist",
		}
		if meta.Stats != nil {
			in.Views = meta.Stats.Views
			in.Likes = meta.Stats.Likes
			in.Comments = meta.Stats.Comments
			in.Favorites = meta.Stats.Favorites
			in.Shares = meta.Stats.Shares
		}
		savedRows, sErr := s.saveMarketingMetricsInternal(actorUserID, teamID, workspaceID, []RecordMarketingMetricInput{in})
		if sErr != nil || len(savedRows) == 0 {
			item.Status = "failed"
			if sErr != nil {
				item.Reason = clampRunes(sErr.Error(), 90)
			}
			result.Items = append(result.Items, item)
			continue
		}
		row := savedRows[0]
		covURL := extractPublishMetricCoverURL(row)
		item.Status = "ok"
		item.Title = row.AssetTitle
		item.ExternalPostID = row.ExternalPostID
		item.PublishedURL = row.PublishedURL
		item.CoverURL = covURL
		item.CoverUpdated = covURL != "" && !t.hasCachedCover
		item.Views = row.Views
		item.Likes = row.Likes
		item.Comments = row.Comments
		item.Favorites = row.Favorites
		item.Shares = row.Shares
		collected := row.CollectedAt
		item.CollectedAt = &collected
		result.RefreshedCount++
		if item.CoverUpdated {
			result.CoversUpdated++
		}
		result.Items = append(result.Items, item)
	}
	return result, nil
}

func taskAnchorUTC(task model.PublishTask, items []model.PublishTaskItem) time.Time {
	var earliestMain *time.Time
	var earliestAny *time.Time
	for _, it := range items {
		if it.Status == model.PublishStatusCancelled {
			continue
		}
		if it.Status == model.PublishStatusPublished && it.FinishedAt != nil {
			t := it.FinishedAt.UTC()
			if earliestAny == nil || t.Before(*earliestAny) {
				earliestAny = &t
			}
			if it.Platform != "wechat_channels" && (earliestMain == nil || t.Before(*earliestMain)) {
				earliestMain = &t
			}
		}
	}
	if earliestMain != nil {
		return *earliestMain
	}
	if earliestAny != nil {
		return *earliestAny
	}
	if task.ScheduledAt != nil {
		return task.ScheduledAt.UTC()
	}
	return task.CreatedAt.UTC()
}

func (s *Service) buildDashboardEpisodeCard(
	task model.PublishTask,
	seq int,
	items []model.PublishTaskItem,
	metrics []model.PublishMetric,
	accMap map[string]model.MarketingAccount,
	loc *time.Location,
	nowUTC time.Time,
	last3Days []string,
) DashboardEpisodeCard {
	anchorUTC := taskAnchorUTC(task, items)
	anchorLocal := anchorUTC.In(loc)
	var publishedAt *time.Time
	pubCount, schedCount, todoCount, badCount, planCount, activeTotal := 0, 0, 0, 0, 0, 0
	coverURL := ""

	// 按平台聚合每个子任务最新一条真实指标，以及按天聚合每日播放/互动
	latestMetricByItem := make(map[string]model.PublishMetric)
	latestMetricByPlat := make(map[string]model.PublishMetric)
	dayPlatMetrics := make(map[string]map[string]model.PublishMetric)
	for _, m := range metrics {
		if m.TaskItemID != "" {
			prev, ok := latestMetricByItem[m.TaskItemID]
			if !ok || m.MetricDate > prev.MetricDate || (m.MetricDate == prev.MetricDate && m.CollectedAt.After(prev.CollectedAt)) {
				latestMetricByItem[m.TaskItemID] = m
			}
		}
		prevP, okP := latestMetricByPlat[m.Platform]
		if !okP || m.MetricDate > prevP.MetricDate || (m.MetricDate == prevP.MetricDate && m.CollectedAt.After(prevP.CollectedAt)) {
			latestMetricByPlat[m.Platform] = m
		}
		if dayPlatMetrics[m.MetricDate] == nil {
			dayPlatMetrics[m.MetricDate] = make(map[string]model.PublishMetric)
		}
		dayPlatMetrics[m.MetricDate][m.Platform] = m
	}

	platItems := make([]DashboardEpisodePlatformItem, 0, len(items))
	var sumViews, sumInter, sumLikes, sumComments, sumFavorites, sumShares int64
	hasViews, hasInter, hasLikes, hasComments, hasFavorites, hasShares := false, false, false, false, false, false
	var latestCollected *time.Time

	for _, it := range items {
		if it.Status == model.PublishStatusCancelled {
			continue
		}
		activeTotal++
		iv := s.toPublishTaskItemView(it, accMap)
		if coverURL == "" && iv.CoverURL != "" {
			coverURL = iv.CoverURL
		}
		tone := "wait"
		switch it.Status {
		case model.PublishStatusPublished:
			pubCount++
			tone = "on"
			if it.FinishedAt != nil && (publishedAt == nil || it.FinishedAt.Before(*publishedAt)) {
				t := *it.FinishedAt
				publishedAt = &t
			}
		case model.PublishStatusScheduled, model.PublishStatusSubmitted, model.PublishStatusProcessing:
			schedCount++
			tone = "wait"
		case model.PublishStatusWaitingConfirm, model.PublishStatusFilling, model.PublishStatusUploading, model.PublishStatusUnknown:
			todoCount++
			tone = "todo"
		case model.PublishStatusFailed, model.PublishStatusWaitingLogin:
			badCount++
			tone = "bad"
		default:
			planCount++
			tone = "wait"
		}

		m, hasM := latestMetricByItem[it.ID]
		if !hasM {
			m, hasM = latestMetricByPlat[it.Platform]
		}
		var vPtr, lPtr, cPtr, fPtr, sPtr, interPtr *int64
		if hasM {
			if coverURL == "" {
				coverURL = extractPublishMetricCoverURL(m)
			}
			if latestCollected == nil || m.CollectedAt.After(*latestCollected) {
				tc := m.CollectedAt
				latestCollected = &tc
			}
			vPtr, lPtr, cPtr, fPtr, sPtr = m.Views, m.Likes, m.Comments, m.Favorites, m.Shares
			if m.Views != nil {
				sumViews += *m.Views
				hasViews = true
			}
			if m.Likes != nil {
				sumLikes += *m.Likes
				hasLikes = true
			}
			if m.Comments != nil {
				sumComments += *m.Comments
				hasComments = true
			}
			if m.Favorites != nil {
				sumFavorites += *m.Favorites
				hasFavorites = true
			}
			if m.Shares != nil {
				sumShares += *m.Shares
				hasShares = true
			}
			if m.Likes != nil || m.Comments != nil || m.Favorites != nil || m.Shares != nil {
				ivVal := valOrZero(m.Likes) + valOrZero(m.Comments) + valOrZero(m.Favorites) + valOrZero(m.Shares)
				interPtr = &ivVal
				sumInter += ivVal
				hasInter = true
			}
		}

		platItems = append(platItems, DashboardEpisodePlatformItem{
			TaskItemID:   it.ID,
			Platform:     it.Platform,
			PlatformName: iv.PlatformName,
			Status:       it.Status,
			StatusLabel:  publishStatusLabelCN(it.Status),
			StateTone:    tone,
			PublishedURL: it.PublishedURL,
			Views:        vPtr,
			Likes:        lPtr,
			Comments:     cPtr,
			Favorites:    fPtr,
			Shares:       sPtr,
			Interactions: interPtr,
			StageDetail:  firstNonEmptyMarketing(it.ErrorMessage, it.StageDetail),
		})
	}

	statusSummary := "全部已发布"
	if badCount > 0 {
		statusSummary = fmt.Sprintf("%d 个平台需处理", badCount)
	} else if todoCount > 0 {
		statusSummary = fmt.Sprintf("%d 个平台等你点发布", todoCount)
	} else if planCount == activeTotal && activeTotal > 0 {
		statusSummary = fmt.Sprintf("%d 个平台等待执行", planCount)
	} else if planCount > 0 {
		statusSummary = fmt.Sprintf("%d 已发布 · %d 待执行", pubCount, planCount)
	} else if schedCount > 0 {
		statusSummary = fmt.Sprintf("%d 已发布 · %d 定时/处理中", pubCount, schedCount)
	}

	eyebrow := "最新发布"
	if planCount > 0 && pubCount == 0 && schedCount == 0 && todoCount == 0 && badCount == 0 {
		eyebrow = "分发计划"
	} else if badCount > 0 || todoCount > 0 {
		eyebrow = "发布中"
	} else if anchorUTC.After(nowUTC) {
		eyebrow = "即将发布"
	} else if nowUTC.Sub(anchorUTC) < 48*time.Hour {
		eyebrow = "刚发布"
	}

	var totalViewsPtr, totalInterPtr *int64
	var ratePtr *float64
	if hasViews {
		totalViewsPtr = &sumViews
		if hasInter {
			totalInterPtr = &sumInter
		} else {
			zero := int64(0)
			totalInterPtr = &zero
		}
		if sumViews > 0 && totalInterPtr != nil {
			r := float64(*totalInterPtr) / float64(sumViews) * 100.0
			ratePtr = &r
		}
	}

	// 计算最近 3 天可用快照净增（仅 1 天快照时如实标记 first_day，绝不声称增长）
	sampled3d := make([]string, 0, 3)
	for _, d := range last3Days {
		if len(dayPlatMetrics[d]) > 0 {
			sampled3d = append(sampled3d, d)
		}
	}
	delta := DashboardThreeDayDelta{Mode: "uncollected", SampledDays: len(sampled3d)}
	if len(sampled3d) == 1 {
		delta.Mode = "first_day"
	} else if len(sampled3d) >= 2 {
		dFirst, dLast := sampled3d[0], sampled3d[len(sampled3d)-1]
		v0, i0 := sumDayMetrics(dayPlatMetrics[dFirst])
		v1, i1 := sumDayMetrics(dayPlatMetrics[dLast])
		vd := v1 - v0
		id := i1 - i0
		delta.Mode = "delta"
		delta.ViewDelta = &vd
		delta.InterDelta = &id
		if v0 > 0 && v1 > 0 {
			rd := (float64(i1)/float64(v1) - float64(i0)/float64(v0)) * 100.0
			delta.RateDeltaPt = &rd
		}
	}

	// 平台播放构成条
	comp := make([]DashboardPlatformSeg, 0, len(platItems))
	if hasViews && sumViews > 0 {
		for _, pi := range platItems {
			if pi.Views != nil && *pi.Views > 0 {
				var g3 *int64
				if len(sampled3d) >= 2 {
					m0, ok0 := dayPlatMetrics[sampled3d[0]][pi.Platform]
					m1, ok1 := dayPlatMetrics[sampled3d[len(sampled3d)-1]][pi.Platform]
					if ok0 && ok1 && m0.Views != nil && m1.Views != nil {
						diff := *m1.Views - *m0.Views
						g3 = &diff
					}
				}
				comp = append(comp, DashboardPlatformSeg{
					Platform:     pi.Platform,
					PlatformName: pi.PlatformName,
					Value:        *pi.Views,
					SharePct:     float64(*pi.Views) / float64(sumViews) * 100.0,
					ThreeDayGain: g3,
				})
			}
		}
		sort.Slice(comp, func(i, j int) bool { return comp[i].Value > comp[j].Value })
	}

	// 最近 3 天每日堆叠柱（区分发布前与缺数据）
	bars := make([]DashboardDailyViewBar, 0, len(last3Days))
	pubDayStr := anchorLocal.Format("2006-01-02")
	for _, d := range last3Days {
		pm := dayPlatMetrics[d]
		if len(pm) == 0 {
			st := "missing_data"
			if d < pubDayStr {
				st = "before_publish"
			}
			bars = append(bars, DashboardDailyViewBar{Day: d, State: st})
			continue
		}
		vTot, _ := sumDayMetrics(pm)
		segs := make([]DashboardPlatformSeg, 0, len(pm))
		for _, pID := range dashboardPlatformOrder {
			if row, ok := pm[pID]; ok && row.Views != nil && *row.Views > 0 {
				pName := pID
				if cap, okCap := s.MarketingPlatformByID(pID); okCap {
					pName = cap.Name
				}
				segs = append(segs, DashboardPlatformSeg{
					Platform:     pID,
					PlatformName: pName,
					Value:        *row.Views,
					SharePct:     float64(*row.Views) / math.Max(1, float64(vTot)) * 100.0,
				})
			}
		}
		bars = append(bars, DashboardDailyViewBar{
			Day:        d,
			State:      "ok",
			TotalViews: &vTot,
			Segments:   segs,
		})
	}

	// 发布后累计播放采样曲线
	cumPts := buildCumulativeCurve(metrics, anchorUTC)
	headTitle, subTitle := splitEpisodeHeadline(task.Title)

	var likesPtr, commentsPtr, favoritesPtr, sharesPtr *int64
	if hasLikes {
		likesPtr = &sumLikes
	}
	if hasComments {
		commentsPtr = &sumComments
	}
	if hasFavorites {
		favoritesPtr = &sumFavorites
	}
	if hasShares {
		sharesPtr = &sumShares
	}

	return DashboardEpisodeCard{
		TaskID:                 task.ID,
		SequenceNumber:         seq,
		Title:                  firstNonEmptyMarketing(headTitle, "未命名发布计划"),
		Subtitle:               subTitle,
		ShortName:              shortEpisodeNick(task.Title),
		CoverURL:               coverURL,
		Eyebrow:                eyebrow,
		Status:                 task.Status,
		StatusSummary:          statusSummary,
		AnchorTime:             anchorLocal,
		ScheduledAt:            task.ScheduledAt,
		PublishedAt:            publishedAt,
		PublishedPlatformCount: pubCount,
		TotalPlatformCount:     activeTotal,
		HasCollectedViews:      hasViews,
		TotalViews:             totalViewsPtr,
		TotalLikes:             likesPtr,
		TotalComments:          commentsPtr,
		TotalFavorites:         favoritesPtr,
		TotalShares:            sharesPtr,
		TotalInteractions:      totalInterPtr,
		InteractionRatePct:     ratePtr,
		LatestCollectedAt:      latestCollected,
		ThreeDayDelta:          delta,
		PlatformComposition:    comp,
		Last3DaysBars:          bars,
		CumulativeCurve:        cumPts,
		Platforms:              platItems,
	}
}

func (s *Service) buildStandaloneMetricEpisodes(metrics []model.PublishMetric, loc *time.Location, last3Days []string) []DashboardEpisodeCard {
	grouped := make(map[string][]model.PublishMetric)
	order := []string{}
	for _, m := range metrics {
		key := firstNonEmptyMarketing(m.AssetID, m.ExternalPostID, normalizeMetricURLKey(m.PublishedURL), m.AssetTitle, m.ProductName, m.Platform)
		if _, ok := grouped[key]; !ok {
			order = append(order, key)
		}
		grouped[key] = append(grouped[key], m)
	}
	cards := make([]DashboardEpisodeCard, 0, len(order))
	for idx, key := range order {
		rows := grouped[key]
		title := firstNonEmptyMarketing(rows[0].AssetTitle, rows[0].ProductName, "已登记作品")
		anchor := rows[0].CollectedAt.In(loc)
		if rows[0].PublishedAt != nil {
			anchor = rows[0].PublishedAt.In(loc)
		}
		byPlat := make(map[string]model.PublishMetric)
		dayPlatMetrics := make(map[string]map[string]model.PublishMetric)
		for _, r := range rows {
			prev, ok := byPlat[r.Platform]
			if !ok || r.MetricDate > prev.MetricDate || (r.MetricDate == prev.MetricDate && r.CollectedAt.After(prev.CollectedAt)) {
				byPlat[r.Platform] = r
			}
			if dayPlatMetrics[r.MetricDate] == nil {
				dayPlatMetrics[r.MetricDate] = make(map[string]model.PublishMetric)
			}
			prevD, okD := dayPlatMetrics[r.MetricDate][r.Platform]
			if !okD || r.CollectedAt.After(prevD.CollectedAt) {
				dayPlatMetrics[r.MetricDate][r.Platform] = r
			}
		}
		sampled3d := make([]string, 0, 3)
		for _, d := range last3Days {
			if len(dayPlatMetrics[d]) > 0 {
				sampled3d = append(sampled3d, d)
			}
		}
		delta := DashboardThreeDayDelta{Mode: "first_day", SampledDays: len(sampled3d)}
		if len(sampled3d) == 0 {
			delta.Mode = "uncollected"
		} else if len(sampled3d) >= 2 {
			dFirst, dLast := sampled3d[0], sampled3d[len(sampled3d)-1]
			v0, i0 := sumDayMetrics(dayPlatMetrics[dFirst])
			v1, i1 := sumDayMetrics(dayPlatMetrics[dLast])
			vd := v1 - v0
			id := i1 - i0
			delta.Mode = "delta"
			delta.ViewDelta = &vd
			delta.InterDelta = &id
			if v0 > 0 && v1 > 0 {
				rd := (float64(i1)/float64(v1) - float64(i0)/float64(v0)) * 100.0
				delta.RateDeltaPt = &rd
			}
		}
		var vSum, iSum, lSum, cSum, fSum, sSum int64
		hasV, hasL, hasC, hasF, hasS := false, false, false, false, false
		coverURL := ""
		var latestCollected *time.Time
		pItems := make([]DashboardEpisodePlatformItem, 0, len(byPlat))
		comp := make([]DashboardPlatformSeg, 0, len(byPlat))
		for _, pID := range dashboardPlatformOrder {
			m, ok := byPlat[pID]
			if !ok {
				continue
			}
			if coverURL == "" {
				coverURL = extractPublishMetricCoverURL(m)
			}
			if latestCollected == nil || m.CollectedAt.After(*latestCollected) {
				tc := m.CollectedAt
				latestCollected = &tc
			}
			pName := pID
			if cap, okCap := s.MarketingPlatformByID(pID); okCap {
				pName = cap.Name
			}
			var interPtr *int64
			if m.Views != nil {
				vSum += *m.Views
				hasV = true
			}
			if m.Likes != nil {
				lSum += *m.Likes
				hasL = true
			}
			if m.Comments != nil {
				cSum += *m.Comments
				hasC = true
			}
			if m.Favorites != nil {
				fSum += *m.Favorites
				hasF = true
			}
			if m.Shares != nil {
				sSum += *m.Shares
				hasS = true
			}
			if m.Likes != nil || m.Comments != nil || m.Favorites != nil || m.Shares != nil {
				iv := valOrZero(m.Likes) + valOrZero(m.Comments) + valOrZero(m.Favorites) + valOrZero(m.Shares)
				interPtr = &iv
				iSum += iv
			}
			pItems = append(pItems, DashboardEpisodePlatformItem{
				Platform:     pID,
				PlatformName: pName,
				Status:       model.PublishStatusPublished,
				StatusLabel:  "已采集",
				StateTone:    "on",
				PublishedURL: m.PublishedURL,
				Views:        m.Views,
				Likes:        m.Likes,
				Comments:     m.Comments,
				Favorites:    m.Favorites,
				Shares:       m.Shares,
				Interactions: interPtr,
			})
		}
		var vPtr, iPtr, lPtr, cPtr, fPtr, sPtr *int64
		var rPtr *float64
		if hasL {
			lPtr = &lSum
		}
		if hasC {
			cPtr = &cSum
		}
		if hasF {
			fPtr = &fSum
		}
		if hasS {
			sPtr = &sSum
		}
		if hasV {
			vPtr = &vSum
			iPtr = &iSum
			if vSum > 0 {
				r := float64(iSum) / float64(vSum) * 100.0
				rPtr = &r
			}
			for _, pi := range pItems {
				if pi.Views != nil && *pi.Views > 0 {
					comp = append(comp, DashboardPlatformSeg{
						Platform:     pi.Platform,
						PlatformName: pi.PlatformName,
						Value:        *pi.Views,
						SharePct:     float64(*pi.Views) / float64(vSum) * 100.0,
					})
				}
			}
			sort.Slice(comp, func(i, j int) bool { return comp[i].Value > comp[j].Value })
		}
		cards = append(cards, DashboardEpisodeCard{
			TaskID:                 "metric-group-" + key,
			SequenceNumber:         len(order) - idx,
			Title:                  title,
			ShortName:              shortEpisodeNick(title),
			CoverURL:               coverURL,
			Eyebrow:                "已采集作品",
			Status:                 model.PublishAggregateAllPublished,
			StatusSummary:          fmt.Sprintf("%d 个平台已登记数据", len(pItems)),
			AnchorTime:             anchor,
			PublishedPlatformCount: len(pItems),
			TotalPlatformCount:     len(pItems),
			HasCollectedViews:      hasV,
			TotalViews:             vPtr,
			TotalLikes:             lPtr,
			TotalComments:          cPtr,
			TotalFavorites:         fPtr,
			TotalShares:            sPtr,
			TotalInteractions:      iPtr,
			InteractionRatePct:     rPtr,
			LatestCollectedAt:      latestCollected,
			ThreeDayDelta:          delta,
			PlatformComposition:    comp,
			Last3DaysBars:          []DashboardDailyViewBar{},
			Platforms:              pItems,
		})
	}
	return cards
}

func sumDayMetrics(pm map[string]model.PublishMetric) (int64, int64) {
	var v, inter int64
	for _, m := range pm {
		v += valOrZero(m.Views)
		inter += valOrZero(m.Likes) + valOrZero(m.Comments) + valOrZero(m.Favorites) + valOrZero(m.Shares)
	}
	return v, inter
}

func valOrZero(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

func buildCumulativeCurve(metrics []model.PublishMetric, anchorUTC time.Time) []DashboardCumPoint {
	if len(metrics) == 0 {
		return nil
	}
	sorted := append([]model.PublishMetric(nil), metrics...)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].CollectedAt.Before(sorted[j].CollectedAt)
	})
	latestByPlat := make(map[string]int64)
	pts := make([]DashboardCumPoint, 0, len(sorted))
	for _, m := range sorted {
		if m.Views == nil {
			continue
		}
		latestByPlat[m.Platform] = *m.Views
		var sum int64
		for _, v := range latestByPlat {
			sum += v
		}
		h := math.Max(0, m.CollectedAt.UTC().Sub(anchorUTC).Hours())
		if len(pts) > 0 && math.Abs(pts[len(pts)-1].Hours-h) < 0.05 {
			pts[len(pts)-1].Views = sum
		} else {
			pts = append(pts, DashboardCumPoint{Hours: math.Round(h*10) / 10, Views: sum})
		}
	}
	return pts
}

type perPlatformFollowerMap map[string]map[string]model.MarketingFollowerSnapshot

func (s *Service) buildFollowersPanel(
	rows []model.MarketingFollowerSnapshot,
	releaseMarkers map[string]string,
	nowLocal time.Time,
) (DashboardFollowersPanel, perPlatformFollowerMap) {
	// 按 (platform, day) 聚合多账号（若同平台关联多个不同 accountId，同日求和；同 accountId 已由唯一索引保证单行）
	byPlatAccDay := make(map[string]map[string]map[string]model.MarketingFollowerSnapshot)
	for _, r := range rows {
		if byPlatAccDay[r.Platform] == nil {
			byPlatAccDay[r.Platform] = make(map[string]map[string]model.MarketingFollowerSnapshot)
		}
		if byPlatAccDay[r.Platform][r.SnapshotDay] == nil {
			byPlatAccDay[r.Platform][r.SnapshotDay] = make(map[string]model.MarketingFollowerSnapshot)
		}
		byPlatAccDay[r.Platform][r.SnapshotDay][r.AccountID] = r
	}

	perPlat := make(perPlatformFollowerMap)
	for plat, dayMap := range byPlatAccDay {
		perPlat[plat] = make(map[string]model.MarketingFollowerSnapshot, len(dayMap))
		for day, accSnaps := range dayMap {
			var sumTotal, sumNet int64
			hasTotal, hasNet := false, false
			for _, sn := range accSnaps {
				if sn.TotalFollowers != nil {
					sumTotal += *sn.TotalFollowers
					hasTotal = true
				}
				if sn.DailyNet != nil {
					sumNet += *sn.DailyNet
					hasNet = true
				}
			}
			agg := model.MarketingFollowerSnapshot{Platform: plat, SnapshotDay: day}
			if hasTotal {
				agg.TotalFollowers = &sumTotal
			}
			if hasNet {
				agg.DailyNet = &sumNet
			}
			perPlat[plat][day] = agg
		}
	}

	todayStr := nowLocal.Format("2006-01-02")
	recordedCount := 0
	var grandTotal int64
	hasAnyTotal := false
	comp := make([]DashboardPlatformSeg, 0, len(dashboardPlatformOrder))
	missingHistory := make([]string, 0)
	coveredHistory := make([]string, 0)

	var sum1, sum7, sum30 int64
	has1, has7, has30 := false, false, false

	for _, pID := range dashboardPlatformOrder {
		cap, _ := s.MarketingPlatformByID(pID)
		pName := firstNonEmptyMarketing(cap.Name, pID)
		latestTot := latestFollowerTotal(perPlat[pID])
		if latestTot != nil {
			recordedCount++
			hasAnyTotal = true
			grandTotal += *latestTot
			comp = append(comp, DashboardPlatformSeg{
				Platform:     pID,
				PlatformName: pName,
				Value:        *latestTot,
			})
			if g1 := followerGainDays(perPlat[pID], todayStr, nowLocal.AddDate(0, 0, -1).Format("2006-01-02")); g1 != nil {
				sum1 += *g1
				has1 = true
			} else {
				missingHistory = append(missingHistory, pName)
			}
			if g7 := followerGainDays(perPlat[pID], todayStr, nowLocal.AddDate(0, 0, -7).Format("2006-01-02")); g7 != nil {
				sum7 += *g7
				has7 = true
				coveredHistory = append(coveredHistory, pName)
			}
			if g30 := followerMonthGain(perPlat[pID], todayStr, nowLocal); g30 != nil {
				sum30 += *g30
				has30 = true
			}
		}
	}

	sort.Slice(comp, func(i, j int) bool { return comp[i].Value > comp[j].Value })
	if grandTotal > 0 {
		for idx := range comp {
			comp[idx].SharePct = float64(comp[idx].Value) / float64(grandTotal) * 100.0
		}
	}

	// 构建近 30 天序列（同时输出每日各平台累计值与每日各平台净增，支持前端一键切换「每日净增堆叠柱状图」与「累计堆叠走势图」）
	days30 := make([]DashboardFollowerDayPoint, 0, 30)
	carryTotal := make(map[string]*int64)
	// 先预热 -30 天基准以便第 1 根柱子能算出真实净增
	dayMinus30 := nowLocal.AddDate(0, 0, -30).Format("2006-01-02")
	for _, pID := range dashboardPlatformOrder {
		if sn, ok := perPlat[pID][dayMinus30]; ok && sn.TotalFollowers != nil {
			v := *sn.TotalFollowers
			carryTotal[pID] = &v
		}
	}

	for offset := 29; offset >= 0; offset-- {
		d := nowLocal.AddDate(0, 0, -offset).Format("2006-01-02")
		prevD := nowLocal.AddDate(0, 0, -offset-1).Format("2006-01-02")
		byP := make(map[string]int64)
		netByP := make(map[string]int64)
		var dayTot, dayNet int64
		hasDayTot, hasDayNet := false, false

		for _, pID := range dashboardPlatformOrder {
			if sn, ok := perPlat[pID][d]; ok && sn.TotalFollowers != nil {
				v := *sn.TotalFollowers
				carryTotal[pID] = &v
			}
			if carryTotal[pID] != nil {
				byP[pID] = *carryTotal[pID]
				dayTot += *carryTotal[pID]
				hasDayTot = true
			}
			if net := followerNetOnDay(perPlat[pID], d, prevD); net != nil {
				netByP[pID] = *net
				dayNet += *net
				hasDayNet = true
			}
		}

		pt := DashboardFollowerDayPoint{
			Day:           d,
			ReleaseMarker: releaseMarkers[d],
			ByPlatform:    byP,
			NetByPlatform: netByP,
		}
		if hasDayTot {
			pt.TotalFollowers = &dayTot
		}
		if hasDayNet {
			pt.NetDelta = &dayNet
		}
		days30 = append(days30, pt)
	}

	var totPtr, g1Ptr, g7Ptr, g30Ptr *int64
	if hasAnyTotal {
		totPtr = &grandTotal
	}
	if has1 {
		g1Ptr = &sum1
	}
	if has7 {
		g7Ptr = &sum7
	}
	if has30 {
		g30Ptr = &sum30
	}

	caption := "尚未同步平台粉丝快照；连接浏览器助手一键同步或手动登记后展示真实趋势"
	if recordedCount > 0 {
		if len(missingHistory) > 0 {
			if len(coveredHistory) > 0 {
				caption = fmt.Sprintf("%s 后台暂无前日对比快照（从首次采集日起累计）；当前涨跌统计覆盖 %s", strings.Join(missingHistory, "、"), strings.Join(coveredHistory, "、"))
			} else {
				caption = fmt.Sprintf("已记录 %d 个平台今日基准粉丝数，次日采集后自动计算每日净增", recordedCount)
			}
		} else {
			caption = fmt.Sprintf("已记录全部 %d 个活跃平台连续粉丝快照", recordedCount)
		}
	}

	return DashboardFollowersPanel{
		TotalFollowers:          totPtr,
		TodayNet:                g1Ptr,
		WeekNet:                 g7Ptr,
		MonthNet:                g30Ptr,
		EnabledPlatformCount:    len(dashboardPlatformOrder),
		RecordedPlatformCount:   recordedCount,
		Composition:             comp,
		Days30:                  days30,
		MissingHistoryPlatforms: missingHistory,
		HistoryCaption:          caption,
	}, perPlat
}

func latestFollowerTotal(dayMap map[string]model.MarketingFollowerSnapshot) *int64 {
	if len(dayMap) == 0 {
		return nil
	}
	latestDay := ""
	var latestVal *int64
	for d, sn := range dayMap {
		if sn.TotalFollowers != nil && d >= latestDay {
			latestDay = d
			v := *sn.TotalFollowers
			latestVal = &v
		}
	}
	return latestVal
}

func followerGainDays(dayMap map[string]model.MarketingFollowerSnapshot, todayStr, baseDayStr string) *int64 {
	if len(dayMap) == 0 {
		return nil
	}
	tSnap, okT := dayMap[todayStr]
	if !okT || tSnap.TotalFollowers == nil {
		// 若今日尚未重新采集，允许使用最近一天已采集值与 1/7/30 天前比较（单日为最新实测日）
		latestDay := ""
		for d, sn := range dayMap {
			if sn.TotalFollowers != nil && d > latestDay {
				latestDay = d
				tSnap = sn
			}
		}
		if latestDay == "" || latestDay <= baseDayStr {
			return nil
		}
	}
	if bSnap, okB := dayMap[baseDayStr]; okB && bSnap.TotalFollowers != nil {
		diff := *tSnap.TotalFollowers - *bSnap.TotalFollowers
		return &diff
	}
	return nil
}

// followerMonthGain 计算近 30 天真实粉丝净增：优先对比 today 与 today-30；
// 当平台创作者后台或 CSV 提供近 30 个自然日（today-29..today）时，若首日包含 DailyNet 则反推 30 日完整净增，否则计算该 30 日序列跨度差值。
func followerMonthGain(dayMap map[string]model.MarketingFollowerSnapshot, todayStr string, nowLocal time.Time) *int64 {
	d30 := nowLocal.AddDate(0, 0, -30).Format("2006-01-02")
	if g := followerGainDays(dayMap, todayStr, d30); g != nil {
		return g
	}
	d29 := nowLocal.AddDate(0, 0, -29).Format("2006-01-02")
	bSnap, okB := dayMap[d29]
	if !okB || bSnap.TotalFollowers == nil {
		return nil
	}
	tSnap, okT := dayMap[todayStr]
	if !okT || tSnap.TotalFollowers == nil {
		latestDay := ""
		for d, sn := range dayMap {
			if sn.TotalFollowers != nil && d > latestDay {
				latestDay = d
				tSnap = sn
			}
		}
		if latestDay == "" || latestDay <= d29 {
			return nil
		}
	}
	baseVal := *bSnap.TotalFollowers
	if bSnap.DailyNet != nil {
		baseVal -= *bSnap.DailyNet
	}
	diff := *tSnap.TotalFollowers - baseVal
	return &diff
}

func followerNetOnDay(dayMap map[string]model.MarketingFollowerSnapshot, day, prevDay string) *int64 {
	if len(dayMap) == 0 {
		return nil
	}
	sn, ok := dayMap[day]
	if !ok {
		return nil
	}
	if sn.DailyNet != nil {
		v := *sn.DailyNet
		return &v
	}
	if sn.TotalFollowers != nil {
		if prev, okP := dayMap[prevDay]; okP && prev.TotalFollowers != nil {
			diff := *sn.TotalFollowers - *prev.TotalFollowers
			return &diff
		}
	}
	return nil
}

func (s *Service) computeRuleBasedInsights(
	ref *DashboardEpisodeCard,
	perPlat perPlatformFollowerMap,
	nowLocal time.Time,
) []DashboardRuleInsight {
	todayStr := nowLocal.Format("2006-01-02")
	day7Ago := nowLocal.AddDate(0, 0, -7).Format("2006-01-02")
	insights := make([]DashboardRuleInsight, 0, 5)

	// 规则 1：近 7 天涨粉主力
	type platGain struct {
		id   string
		name string
		gain int64
	}
	gains7 := make([]platGain, 0)
	var totalGain7 int64
	for _, pID := range dashboardPlatformOrder {
		if g := followerGainDays(perPlat[pID], todayStr, day7Ago); g != nil {
			cap, _ := s.MarketingPlatformByID(pID)
			gains7 = append(gains7, platGain{id: pID, name: firstNonEmptyMarketing(cap.Name, pID), gain: *g})
			totalGain7 += *g
		}
	}
	sort.Slice(gains7, func(i, j int) bool { return gains7[i].gain > gains7[j].gain })
	if len(gains7) > 0 && gains7[0].gain > 0 {
		names := make([]string, 0, len(gains7))
		for _, g := range gains7 {
			names = append(names, g.name)
		}
		txt := fmt.Sprintf("近 7 天涨粉最多的是 %s %+d", gains7[0].name, gains7[0].gain)
		if len(gains7) > 1 && totalGain7 > 0 {
			share := float64(gains7[0].gain) / float64(totalGain7) * 100.0
			txt += fmt.Sprintf("，占 %s 合计 %+d 的 %.0f%%。", strings.Join(names, "、"), totalGain7, share)
		} else {
			txt += "。"
		}
		insights = append(insights, DashboardRuleInsight{Kind: "gain", Tag: "涨粉", Tone: "green", Text: txt})
	}

	// 规则 2：发布日涨粉归因对比此前 7 天日均
	if ref != nil {
		pubDay, pErr := time.Parse("2006-01-02", ref.AnchorTime.Format("2006-01-02"))
		if pErr == nil {
			d0 := pubDay.Format("2006-01-02")
			prevD0 := pubDay.AddDate(0, 0, -1).Format("2006-01-02")
			activePlats := []string{}
			activeNames := []string{}
			var onDaySum int64
			for _, pID := range dashboardPlatformOrder {
				if net := followerNetOnDay(perPlat[pID], d0, prevD0); net != nil {
					activePlats = append(activePlats, pID)
					cap, _ := s.MarketingPlatformByID(pID)
					activeNames = append(activeNames, firstNonEmptyMarketing(cap.Name, pID))
					onDaySum += *net
				}
			}
			if len(activePlats) > 0 {
				var baseDays []int64
				for back := 1; back <= 7; back++ {
					db := pubDay.AddDate(0, 0, -back).Format("2006-01-02")
					dbPrev := pubDay.AddDate(0, 0, -back-1).Format("2006-01-02")
					var daySum int64
					allHave := true
					for _, pID := range activePlats {
						n := followerNetOnDay(perPlat[pID], db, dbPrev)
						if n == nil {
							allHave = false
							break
						}
						daySum += *n
					}
					if allHave {
						baseDays = append(baseDays, daySum)
					}
				}
				if len(baseDays) > 0 {
					var bTotal int64
					for _, v := range baseDays {
						bTotal += v
					}
					avg := float64(bTotal) / float64(len(baseDays))
					if avg > 0 {
						var tail string
						if float64(onDaySum) >= avg {
							tail = fmt.Sprintf("是此前 %d 天日均（%.0f）的 %.1f 倍。", len(baseDays), avg, float64(onDaySum)/avg)
						} else {
							dropPct := (1.0 - float64(onDaySum)/avg) * 100.0
							tail = fmt.Sprintf("比此前 %d 天日均（%.0f）少 %.0f%%，发布当天暂未带来额外涨粉峰值。", len(baseDays), avg, math.Max(0, dropPct))
						}
						insights = append(insights, DashboardRuleInsight{
							Kind: "release_day",
							Tag:  "发布日",
							Tone: "green",
							Text: fmt.Sprintf("「%s」发布当天，%s 一共涨了 %d 粉，%s", ref.ShortName, strings.Join(activeNames, "、"), onDaySum, tail),
						})
					}
				}
			}
		}

		// 规则 3、4、5：播放集中度、跨平台互动率倍数、干货收藏率
		type workRow struct {
			name  string
			views int64
			inter int64
			favs  *int64
			rate  float64
			favR  float64
		}
		validRows := make([]workRow, 0)
		for _, pi := range ref.Platforms {
			if pi.Views != nil && *pi.Views >= 50 {
				inter := valOrZero(pi.Interactions)
				favR := 0.0
				if pi.Favorites != nil && *pi.Views > 0 {
					favR = float64(*pi.Favorites) / float64(*pi.Views)
				}
				validRows = append(validRows, workRow{
					name:  pi.PlatformName,
					views: *pi.Views,
					inter: inter,
					favs:  pi.Favorites,
					rate:  float64(inter) / float64(*pi.Views),
					favR:  favR,
				})
			}
		}
		if len(validRows) > 0 && ref.TotalViews != nil && *ref.TotalViews > 0 {
			byViews := append([]workRow(nil), validRows...)
			sort.Slice(byViews, func(i, j int) bool { return byViews[i].views > byViews[j].views })
			top := byViews[0]
			share := float64(top.views) / float64(*ref.TotalViews) * 100.0
			insights = append(insights, DashboardRuleInsight{
				Kind: "views",
				Tag:  "播放",
				Tone: "blue",
				Text: fmt.Sprintf("「%s」%.0f%% 的播放来自 %s（%s / %s）。", ref.ShortName, share, top.name, formatCommaInt(top.views), formatCommaInt(*ref.TotalViews)),
			})
		}
		if len(validRows) >= 2 {
			byRate := append([]workRow(nil), validRows...)
			sort.Slice(byRate, func(i, j int) bool { return byRate[i].rate > byRate[j].rate })
			best, worst := byRate[0], byRate[len(byRate)-1]
			if best.rate > 0 {
				mult := best.rate / math.Max(worst.rate, 0.0001)
				insights = append(insights, DashboardRuleInsight{
					Kind: "engagement",
					Tag:  "互动",
					Tone: "blue",
					Text: fmt.Sprintf("互动率最高的是 %s %.1f%%，最低的是 %s %.1f%%，相差 %.0f 倍。", best.name, best.rate*100.0, worst.name, worst.rate*100.0, math.Max(1, mult)),
				})
			}
		}
		byFav := make([]workRow, 0)
		for _, r := range validRows {
			if r.favs != nil && r.favR > 0 {
				byFav = append(byFav, r)
			}
		}
		if len(byFav) > 0 {
			sort.Slice(byFav, func(i, j int) bool { return byFav[i].favR > byFav[j].favR })
			topF := byFav[0]
			insights = append(insights, DashboardRuleInsight{
				Kind: "favorites",
				Tag:  "收藏",
				Tone: "purple",
				Text: fmt.Sprintf("%s 每 100 次播放有 %.1f 个收藏，是本期种草沉淀率最高的平台。", topF.name, topF.favR*100.0),
			})
		}
	}

	return insights
}

func (s *Service) buildPlatformCards(
	perPlat perPlatformFollowerMap,
	accByPlat map[string]model.MarketingAccount,
	curEp, prevEp, refEp *DashboardEpisodeCard,
	nowLocal time.Time,
) []DashboardPlatformCard {
	todayStr := nowLocal.Format("2006-01-02")
	day1Ago := nowLocal.AddDate(0, 0, -1).Format("2006-01-02")
	day7Ago := nowLocal.AddDate(0, 0, -7).Format("2006-01-02")
	start30 := nowLocal.AddDate(0, 0, -29).Format("2006-01-02")

	// 优先展示已有粉丝记录、已有账号关联或本期任务涉及的平台；若全部未接入，展示前 7 个核心主流平台卡片（保持大屏整齐网格）
	activeSet := make(map[string]bool)
	for _, pID := range dashboardPlatformOrder {
		if latestFollowerTotal(perPlat[pID]) != nil {
			activeSet[pID] = true
		}
		if _, hasAcc := accByPlat[pID]; hasAcc {
			activeSet[pID] = true
		}
	}
	if curEp != nil {
		for _, pi := range curEp.Platforms {
			activeSet[pi.Platform] = true
		}
	}
	if prevEp != nil {
		for _, pi := range prevEp.Platforms {
			activeSet[pi.Platform] = true
		}
	}

	selectedOrder := make([]string, 0, len(dashboardPlatformOrder))
	for _, pID := range dashboardPlatformOrder {
		if activeSet[pID] {
			selectedOrder = append(selectedOrder, pID)
		}
	}
	if len(selectedOrder) < 6 {
		for _, pID := range []string{"bilibili", "douyin", "xiaohongshu", "wechat_channels", "youtube", "x"} {
			if !mktContainsString(selectedOrder, pID) {
				selectedOrder = append(selectedOrder, pID)
			}
			if len(selectedOrder) >= 6 {
				break
			}
		}
	}

	compareRef := prevEp
	if compareRef == nil && refEp != nil && (curEp == nil || refEp.TaskID != curEp.TaskID) {
		compareRef = refEp
	}

	cards := make([]DashboardPlatformCard, 0, len(selectedOrder))
	for _, pID := range selectedOrder {
		cap, _ := s.MarketingPlatformByID(pID)
		pName := firstNonEmptyMarketing(cap.Name, pID)
		acc := accByPlat[pID]

		spark := make([]DashboardSparkPoint, 0, 30)
		for d, sn := range perPlat[pID] {
			if d >= start30 && sn.TotalFollowers != nil {
				spark = append(spark, DashboardSparkPoint{Day: d, Total: *sn.TotalFollowers})
			}
		}
		sort.Slice(spark, func(i, j int) bool { return spark[i].Day < spark[j].Day })

		var curRef *DashboardCardWorkRef
		if curEp != nil {
			curRef = &DashboardCardWorkRef{TaskID: curEp.TaskID, ShortName: curEp.ShortName, Title: curEp.Title}
			for _, pi := range curEp.Platforms {
				if pi.Platform == pID {
					curRef.Status = pi.Status
					curRef.StatusLabel = pi.StatusLabel
					curRef.Views = pi.Views
					curRef.PublishedURL = pi.PublishedURL
					break
				}
			}
		}

		var prevRef *DashboardCardWorkRef
		if compareRef != nil {
			prevRef = &DashboardCardWorkRef{TaskID: compareRef.TaskID, ShortName: compareRef.ShortName, Title: compareRef.Title}
			for _, pi := range compareRef.Platforms {
				if pi.Platform == pID {
					prevRef.Status = pi.Status
					prevRef.StatusLabel = pi.StatusLabel
					prevRef.Views = pi.Views
					prevRef.PublishedURL = pi.PublishedURL
					if pi.Views != nil && *pi.Views >= 50 && pi.Interactions != nil {
						r := float64(*pi.Interactions) / float64(*pi.Views) * 100.0
						prevRef.InteractionRatePct = &r
					}
					break
				}
			}
		}

		cards = append(cards, DashboardPlatformCard{
			Platform:        pID,
			PlatformName:    pName,
			FanUnit:         platformFanUnit(pID),
			AccountNickname: acc.Nickname,
			AccountStatus:   acc.Status,
			TotalFollowers:  latestFollowerTotal(perPlat[pID]),
			TodayNet:        followerGainDays(perPlat[pID], todayStr, day1Ago),
			WeekNet:         followerGainDays(perPlat[pID], todayStr, day7Ago),
			Sparkline:       spark,
			CurrentWork:     curRef,
			PreviousWork:    prevRef,
		})
	}
	return cards
}

func (s *Service) build7DaySummaryStrip(
	episodes []DashboardEpisodeCard,
	metrics []model.PublishMetric,
	netFollowers7d *int64,
	nowLocal time.Time,
) DashboardSummaryStrip {
	cutoff := nowLocal.AddDate(0, 0, -7)
	cutoffDay := cutoff.Format("2006-01-02")
	pubTasks := 0
	for _, ep := range episodes {
		if !ep.AnchorTime.Before(cutoff) && ep.PublishedPlatformCount > 0 {
			pubTasks++
		}
	}
	// 取近 7 天各作品×平台最新快照汇总
	latest := make(map[string]model.PublishMetric)
	for _, m := range metrics {
		if m.MetricDate < cutoffDay {
			continue
		}
		key := firstNonEmptyMarketing(m.TaskItemID, m.AssetID+"|"+m.Platform+"|"+m.AssetTitle)
		if prev, ok := latest[key]; !ok || m.MetricDate >= prev.MetricDate {
			latest[key] = m
		}
	}
	var vSum, iSum int64
	hasV, hasI := false, false
	for _, m := range latest {
		if m.Views != nil {
			vSum += *m.Views
			hasV = true
		}
		if m.Likes != nil || m.Comments != nil || m.Favorites != nil || m.Shares != nil {
			iSum += valOrZero(m.Likes) + valOrZero(m.Comments) + valOrZero(m.Favorites) + valOrZero(m.Shares)
			hasI = true
		}
	}
	var vPtr, iPtr *int64
	if hasV {
		vPtr = &vSum
	}
	if hasI {
		iPtr = &iSum
	}
	return DashboardSummaryStrip{
		PublishedTasks7d: pubTasks,
		TotalViews7d:     vPtr,
		TotalInter7d:     iPtr,
		NetFollowers7d:   netFollowers7d,
	}
}

func publishStatusLabelCN(st string) string {
	switch st {
	case model.PublishStatusPublished:
		return "已发布"
	case model.PublishStatusScheduled:
		return "已排期"
	case model.PublishStatusWaitingDevice:
		return "待连接助手"
	case model.PublishStatusWaitingLogin:
		return "待登录平台"
	case model.PublishStatusPreparing:
		return "准备素材"
	case model.PublishStatusUploading:
		return "上传视频中"
	case model.PublishStatusFilling:
		return "填写内容中"
	case model.PublishStatusWaitingConfirm:
		return "待人工确认"
	case model.PublishStatusSubmitted, model.PublishStatusProcessing:
		return "平台审核中"
	case model.PublishStatusFailed:
		return "发布失败"
	case model.PublishStatusCancelled:
		return "已取消"
	case model.PublishStatusUnknown:
		return "待核实"
	default:
		return "等待执行"
	}
}

func humanizeLogAction(act string) string {
	switch act {
	case "create_task":
		return "创建分发任务"
	case "claim":
		return "助手领取任务"
	case "status_callback":
		return "回传执行进度"
	case "retry":
		return "单平台重试"
	case "verify":
		return "人工核实结果"
	case "cancel":
		return "取消子任务"
	default:
		return act
	}
}

func formatCommaInt(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	raw := fmt.Sprintf("%d", n)
	var out []byte
	for i := 0; i < len(raw); i++ {
		if i > 0 && (len(raw)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, raw[i])
	}
	if neg {
		return "-" + string(out)
	}
	return string(out)
}

func mktContainsString(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}
