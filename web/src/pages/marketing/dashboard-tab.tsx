import { AnimatePresence } from "motion/react";
import {
    ArrowUpRight,
    BarChart3,
    Download,
    Expand,
    Minimize2,
    Plus,
    RefreshCw,
    Sparkles,
    TrendingUp,
    Upload,
    X,
} from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import {
    MarketingAISpinner,
    MarketingDropdown,
    MarketingPillButton,
    MarketingPillTabs,
    MarketingPlatformInspectionBar,
    useMarketingElapsed,
    type MarketingDropdownOption,
    type MarketingInspectionItem,
} from "@/pages/marketing/marketing-ui";
import { PlatformBadgeIcon } from "@/pages/marketing/platform-icons";
import {
    getMarketingDashboardOverview,
    recordMarketingFollowerSnapshots,
    recordMarketingMetricsBatch,
    refreshMarketingDashboardWorks,
    type DashboardEpisodeCard,
    type DashboardFollowerDayPoint,
    type DashboardPlatformCard,
    type MarketingAccountView,
    type MarketingDashboardOverview,
    type MarketingPlatformCapabilities,
    type RecordMarketingFollowerInput,
} from "@/services/api/marketing";
import {
    collectCreatorMetricsWithExtension,
    MARKETING_EXTENSION_RECOMMENDED_VERSION,
    syncCreatorFollowersWithExtension,
    type ExtensionDetectedSnapshot,
} from "@/services/marketing-extension-bridge";

const PLATFORM_BRAND_COLORS: Record<string, string> = {
    bilibili: "var(--mb-p-bilibili)",
    douyin: "var(--mb-p-douyin)",
    xiaohongshu: "var(--mb-p-xiaohongshu)",
    "wechat-channels": "var(--mb-p-wechat-channels)",
    wechat_channels: "var(--mb-p-wechat-channels)",
    kuaishou: "var(--mb-p-kuaishou)",
    youtube: "var(--mb-p-youtube)",
    tiktok: "var(--mb-p-tiktok)",
    instagram: "var(--mb-p-instagram)",
    x: "var(--mb-p-x)",
};

const SHORT_PLAT_NAMES: Record<string, string> = {
    bilibili: "B站",
    douyin: "抖音",
    xiaohongshu: "小红书",
    "wechat-channels": "视频号",
    wechat_channels: "视频号",
    kuaishou: "快手",
    youtube: "YouTube",
    tiktok: "TikTok",
    instagram: "Instagram",
    x: "X",
};

const WEEKDAY_CN = ["日", "一", "二", "三", "四", "五", "六"];

function fmtNum(n: number | null | undefined): string {
    if (n == null || !Number.isFinite(n)) return "–";
    return Math.round(n).toLocaleString("en-US");
}

function fmtCompact(n: number | null | undefined): string {
    if (n == null || !Number.isFinite(n)) return "–";
    if (Math.abs(n) >= 100_000) return `${(n / 10_000).toFixed(1)} 万`;
    return fmtNum(n);
}

function fmtSigned(n: number | null | undefined): string {
    if (n == null || !Number.isFinite(n)) return "–";
    return `${n > 0 ? "+" : ""}${fmtNum(n)}`;
}

function pad2(n: number): string {
    return String(n).padStart(2, "0");
}

function formatLocalYMD(d: Date): string {
    return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`;
}

function niceAxisMax(val: number): number {
    const safe = Math.max(val, 10);
    const pow = 10 ** Math.floor(Math.log10(safe));
    const m = safe / pow;
    const step = m <= 1 ? 1 : m <= 1.5 ? 1.5 : m <= 2 ? 2 : m <= 3 ? 3 : m <= 4 ? 4 : m <= 5 ? 5 : m <= 7.5 ? 7.5 : 10;
    return Math.ceil(step * pow);
}

function formatCarouselTabLabel(anchorIso: string, now: Date): string {
    const dt = new Date(anchorIso);
    if (Number.isNaN(dt.getTime())) return "待定";
    const startToday = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime();
    const startTarget = new Date(dt.getFullYear(), dt.getMonth(), dt.getDate()).getTime();
    const diffDays = Math.round((startTarget - startToday) / 86_400_000);
    const dayPrefix =
        diffDays === 0 ? "今天" : diffDays === -1 ? "昨天" : diffDays === 1 ? "明天" : `${dt.getMonth() + 1}/${dt.getDate()}`;
    return `${dayPrefix} ${pad2(dt.getHours())}:${pad2(dt.getMinutes())}`;
}

function formatElapsedOrCountdown(anchorIso: string, now: Date): string {
    const dt = new Date(anchorIso);
    if (Number.isNaN(dt.getTime())) return "";
    const stamp = `${dt.getMonth() + 1}/${dt.getDate()} ${pad2(dt.getHours())}:${pad2(dt.getMinutes())}`;
    const diffSec = Math.round((dt.getTime() - now.getTime()) / 1000);
    if (diffSec > 0) {
        if (diffSec > 86_400) {
            return `定时 ${stamp}，还有 ${Math.floor(diffSec / 86_400)} 天 ${Math.floor((diffSec % 86_400) / 3600)} 小时`;
        }
        return `定时 ${stamp}，还有 ${Math.floor(diffSec / 3600)}:${pad2(Math.floor((diffSec % 3600) / 60))}:${pad2(diffSec % 60)}`;
    }
    const elapsed = -diffSec;
    if (elapsed < 3600) return `${stamp} 发布，已发 ${Math.max(1, Math.floor(elapsed / 60))} 分钟`;
    if (elapsed < 172_800) return `${stamp} 发布，已发 ${Math.floor(elapsed / 3600)} 小时`;
    return `${stamp} 发布，已发 ${Math.floor(elapsed / 86_400)} 天`;
}

export function MarketingDashboardTab({
    platforms,
    accounts = [],
    extensionSnapshot,
    onNewPublish,
    onOpenTaskDetail,
    onOpenAnalytics,
    onOpenExtensionModal,
}: {
    platforms: MarketingPlatformCapabilities[];
    accounts?: MarketingAccountView[];
    extensionSnapshot: ExtensionDetectedSnapshot;
    onNewPublish: () => void;
    onOpenTaskDetail: (taskId: string) => void;
    onOpenAnalytics: () => void;
    onOpenExtensionModal: () => void;
}) {
    const boardRef = useRef<HTMLDivElement | null>(null);
    const [overview, setOverview] = useState<MarketingDashboardOverview | null>(null);
    const [loading, setLoading] = useState(true);
    const [worksSyncing, setWorksSyncing] = useState(false);
    const [brokenCovers, setBrokenCovers] = useState<Record<string, boolean>>({});
    const autoHydratedRef = useRef(false);
    const [syncBusy, setSyncBusy] = useState(false);
    const [syncScope, setSyncScope] = useState<"smart" | "domestic_bg" | "open_only">("smart");
    const [inspectionItems, setInspectionItems] = useState<MarketingInspectionItem[]>([]);
    const [syncCompletedCount, setSyncCompletedCount] = useState(0);
    const [needsExtUpgrade, setNeedsExtUpgrade] = useState(false);
    const syncElapsed = useMarketingElapsed(syncBusy);
    const [banner, setBanner] = useState<{ tone: "ok" | "err"; text: string } | null>(null);

    const [heroIdx, setHeroIdx] = useState(0);
    const [heroHover, setHeroHover] = useState(false);
    const [chartMode, setChartMode] = useState<"net_bars" | "cum_area">("net_bars");
    const [hoverDayIdx, setHoverDayIdx] = useState<number | null>(null);
    const [isFullscreen, setIsFullscreen] = useState(false);
    const [nowClock, setNowClock] = useState(() => new Date());

    // 手动登记 / CSV 批量导入粉丝快照弹窗
    const [entryModalOpen, setEntryModalOpen] = useState(false);
    const [entryPlatform, setEntryPlatform] = useState("douyin");
    const [entryDay, setEntryDay] = useState(() => formatLocalYMD(new Date()));
    const [entryTotal, setEntryTotal] = useState("");
    const [entryNet, setEntryNet] = useState("");
    const [csvText, setCsvText] = useState("");
    const [savingEntry, setSavingEntry] = useState(false);

    const tz = useMemo(() => Intl.DateTimeFormat().resolvedOptions().timeZone || "Asia/Shanghai", []);

    const loadOverview = useCallback(
        async (silent = false) => {
            if (!silent) setLoading(true);
            try {
                const res = await getMarketingDashboardOverview(tz);
                setOverview(res);
                if (!silent) {
                    setHeroIdx(res.defaultHeroIdx || 0);
                }
            } catch (err) {
                if (!silent) {
                    setBanner({ tone: "err", text: err instanceof Error ? err.message : "加载数据大屏失败" });
                }
            } finally {
                if (!silent) setLoading(false);
            }
        },
        [tz],
    );

    useEffect(() => {
        void loadOverview(false);
    }, [loadOverview]);

    const handleLiveRefreshWorks = useCallback(
        async (silent = false) => {
            if (worksSyncing) return;
            setWorksSyncing(true);
            try {
                const srvRes = await refreshMarketingDashboardWorks().catch(() => null);
                let extUpdated = 0;

                if (extensionSnapshot.state === "connected" && overview?.heroEpisodes?.length) {
                    const targets: { platform: string; publishedUrl: string; title: string }[] = [];
                    for (const ep of overview.heroEpisodes) {
                        for (const p of ep.platforms) {
                            if (p.publishedUrl && targets.length < 3) {
                                targets.push({ platform: p.platform, publishedUrl: p.publishedUrl, title: ep.title });
                            }
                        }
                    }
                    const batch: Parameters<typeof recordMarketingMetricsBatch>[0] = [];
                    for (const t of targets) {
                        const extRes = await collectCreatorMetricsWithExtension(t.platform, {
                            publishedUrl: t.publishedUrl,
                            title: t.title,
                            openTempTab: true,
                        }).catch(() => null);
                        if (extRes?.ok) {
                            batch.push({
                                platform: t.platform,
                                assetTitle: extRes.title || t.title,
                                productName: extRes.productName || undefined,
                                coverUrl: extRes.coverUrl || undefined,
                                externalPostId: extRes.externalPostId || undefined,
                                publishedUrl: extRes.publishedUrl || t.publishedUrl,
                                sourceType: "creator_assist",
                                views: extRes.views ?? null,
                                likes: extRes.likes ?? null,
                                comments: extRes.comments ?? null,
                                favorites: extRes.favorites ?? null,
                                shares: extRes.shares ?? null,
                                followerDelta: null,
                            });
                        }
                    }
                    if (batch.length > 0) {
                        await recordMarketingMetricsBatch(batch).catch(() => undefined);
                        extUpdated = batch.length;
                    }
                }

                await loadOverview(true);
                if (!silent) {
                    const total = Math.max(srvRes?.refreshedCount || 0, extUpdated);
                    if (total > 0) {
                        setBanner({
                            tone: "ok",
                            text: `已实时更新 ${total} 条作品数据${srvRes?.coversUpdated ? `，并永久缓存 ${srvRes.coversUpdated} 张视频封面` : ""}。`,
                        });
                    } else {
                        setBanner({
                            tone: "ok",
                            text: "已刷新大屏最新快照。",
                        });
                    }
                }
            } catch (err) {
                if (!silent) {
                    setBanner({ tone: "err", text: err instanceof Error ? err.message : "实时刷新作品数据失败" });
                }
            } finally {
                setWorksSyncing(false);
            }
        },
        [worksSyncing, extensionSnapshot.state, overview?.heroEpisodes, loadOverview],
    );

    useEffect(() => {
        if (!overview || autoHydratedRef.current) return;
        const hero = overview.heroEpisodes || [];
        if (hero.length === 0) return;
        const needsRefresh = hero.some((ep) => {
            const hasUrl = ep.platforms.some((p) => Boolean(p.publishedUrl));
            if (!hasUrl) return false;
            if (!ep.coverUrl) return true;
            if (!ep.latestCollectedAt) return true;
            return Date.now() - new Date(ep.latestCollectedAt).getTime() > 3 * 60_000;
        });
        if (needsRefresh) {
            autoHydratedRef.current = true;
            void handleLiveRefreshWorks(true);
        }
    }, [overview, handleLiveRefreshWorks]);

    useEffect(() => {
        const liveWorkTimer = window.setInterval(() => {
            if (!document.hidden && (overview?.heroEpisodes?.length || 0) > 0) {
                void handleLiveRefreshWorks(true);
            }
        }, 5 * 60_000);
        return () => window.clearInterval(liveWorkTimer);
    }, [overview?.heroEpisodes?.length, handleLiveRefreshWorks]);

    useEffect(() => {
        const clockTimer = window.setInterval(() => setNowClock(new Date()), 1000);
        const refreshTimer = window.setInterval(() => {
            if (!document.hidden) {
                void loadOverview(true);
            }
        }, 60_000);
        return () => {
            window.clearInterval(clockTimer);
            window.clearInterval(refreshTimer);
        };
    }, [loadOverview]);

    // 多期作品轮播（鼠标悬停暂停）
    useEffect(() => {
        const count = overview?.heroEpisodes.length || 0;
        if (count <= 1 || heroHover) return;
        const timer = window.setInterval(() => {
            setHeroIdx((prev) => (prev + 1) % count);
        }, 9000);
        return () => window.clearInterval(timer);
    }, [overview?.heroEpisodes.length, heroHover]);

    useEffect(() => {
        const onFsChange = () => setIsFullscreen(Boolean(document.fullscreenElement));
        document.addEventListener("fullscreenchange", onFsChange);
        return () => document.removeEventListener("fullscreenchange", onFsChange);
    }, []);

    const toggleFullscreen = async () => {
        try {
            if (document.fullscreenElement) {
                await document.exitFullscreen();
            } else if (boardRef.current?.requestFullscreen) {
                await boardRef.current.requestFullscreen();
            }
        } catch {
            // ignore fullscreen restriction
        }
    };

    const handleExtensionFollowerSync = async (overrideScope?: "smart" | "domestic_bg" | "open_only") => {
        if (extensionSnapshot.state !== "connected") {
            onOpenExtensionModal();
            return;
        }
        const effectiveScope = overrideScope || syncScope;
        const linkedPlatforms = new Set(
            accounts.map((a) => String(a.platform || "").replace(/_/g, "-").toLowerCase()),
        );

        const baseTargets = [
            { key: "douyin", dashId: "douyin", label: "抖音" },
            { key: "xiaohongshu", dashId: "xiaohongshu", label: "小红书" },
            { key: "bilibili", dashId: "bilibili", label: "B站" },
            { key: "wechat_channels", dashId: "wechat-channels", label: "视频号" },
            { key: "kuaishou", dashId: "kuaishou", label: "快手" },
        ];
        for (const extra of [
            { key: "youtube", dashId: "youtube", label: "YouTube" },
            { key: "instagram", dashId: "instagram", label: "Instagram" },
            { key: "x", dashId: "x", label: "X" },
        ]) {
            if (linkedPlatforms.has(extra.dashId)) {
                baseTargets.push(extra);
            }
        }

        // 已关联账号平台排在最前优先同步
        baseTargets.sort((a, b) => Number(linkedPlatforms.has(b.dashId)) - Number(linkedPlatforms.has(a.dashId)));

        setSyncBusy(true);
        setBanner(null);
        setNeedsExtUpgrade(false);
        setSyncCompletedCount(0);
        setInspectionItems(
            baseTargets.map((t) => ({
                key: t.dashId,
                platform: t.dashId,
                label: t.label,
                state: "pending",
            })),
        );

        let totalCollected = 0;
        let totalSaved = 0;
        let checkedIdx = 0;

        const updateItem = (dashId: string, patch: Partial<MarketingInspectionItem>) => {
            setInspectionItems((prev) =>
                prev.map((it) => (it.key === dashId ? { ...it, ...patch } : it)),
            );
        };

        try {
            for (const target of baseTargets) {
                const shouldOpenTemp =
                    effectiveScope === "domestic_bg"
                        ? true
                        : effectiveScope === "open_only"
                          ? false
                          : linkedPlatforms.has(target.dashId) || linkedPlatforms.size === 0;

                updateItem(target.dashId, {
                    state: "running",
                    detail: shouldOpenTemp ? "静默读取…" : "检测标签页…",
                });

                const res = await syncCreatorFollowersWithExtension({
                    platforms: [target.key],
                    openTempTab: shouldOpenTemp,
                    skipCapabilityCheck: checkedIdx > 0,
                });
                checkedIdx += 1;

                if (res.needsExtensionUpdate) {
                    setNeedsExtUpgrade(true);
                    setInspectionItems([]);
                    setBanner({
                        tone: "err",
                        text:
                            res.error ||
                            `当前浏览器加载的营销助手版本较旧，请下载新版 v${MARKETING_EXTENSION_RECOMMENDED_VERSION} 扩展解压覆盖并点击插件右上角「重载插件」按钮。`,
                    });
                    return;
                }

                if (res.ok && (res.collectedCount || 0) > 0) {
                    totalCollected += res.collectedCount || 1;
                    totalSaved += res.savedCount || 1;
                    const fanTotal = res.snapshots?.[0]?.totalFollowers;
                    const fanLabel =
                        typeof fanTotal === "number"
                            ? `${fanTotal.toLocaleString("zh-CN")} 粉`
                            : "已同步";
                    updateItem(target.dashId, { state: "ok", detail: fanLabel });
                } else {
                    const skipInfo = res.skipped?.[0];
                    if (skipInfo?.notOpen) {
                        updateItem(target.dashId, { state: "skip", detail: "未打开页面" });
                    } else {
                        updateItem(target.dashId, { state: "warn", detail: "未登录" });
                    }
                }
                setSyncCompletedCount(checkedIdx);
            }

            if (totalCollected > 0) {
                setBanner({
                    tone: "ok",
                    text: `已完成极速巡检：成功同步 ${totalCollected} 个已登录平台真实粉丝快照（入库 ${totalSaved} 条）。`,
                });
                await loadOverview(true);
            } else {
                setBanner({
                    tone: "err",
                    text:
                        effectiveScope === "open_only"
                            ? "未在当前已打开的标签页检测到创作者后台，可切换右侧同步范围至「极速智能巡检」或「国内5平台静默巡检」。"
                            : "巡检完成，暂未检测到已登录的创作者后台粉丝数据，请先在浏览器登录任一创作者后台或使用「登记粉丝 / 导入 CSV」。",
                });
            }
        } finally {
            setSyncBusy(false);
        }
    };

    const handleSaveManualSnapshot = async () => {
        const snapshots: RecordMarketingFollowerInput[] = [];
        if (csvText.trim()) {
            const lines = csvText
                .split(/\r?\n/)
                .map((l) => l.trim())
                .filter((l) => l && !l.startsWith("#") && !l.startsWith("日期") && !/^date/i.test(l));
            for (const line of lines) {
                const cols = line.split(/[,\t]/).map((c) => c.trim());
                if (cols.length < 3) continue;
                const [day, platRaw, totRaw, netRaw] = cols;
                const tot = Number.parseInt(totRaw.replace(/,/g, ""), 10);
                const net = netRaw ? Number.parseInt(netRaw.replace(/,/g, ""), 10) : undefined;
                if (!/^\d{4}-\d{2}-\d{2}$/.test(day) || Number.isNaN(tot)) continue;
                const pMap: Record<string, string> = {
                    抖音: "douyin",
                    小红书: "xiaohongshu",
                    B站: "bilibili",
                    哔哩哔哩: "bilibili",
                    视频号: "wechat-channels",
                    微信视频号: "wechat-channels",
                    快手: "kuaishou",
                };
                snapshots.push({
                    snapshotDay: day,
                    platform: pMap[platRaw] || platRaw.toLowerCase(),
                    totalFollowers: tot,
                    todayNet: net !== undefined && !Number.isNaN(net) ? net : undefined,
                    source: "csv_import",
                });
            }
        } else {
            const tot = Number.parseInt(entryTotal.replace(/,/g, "").trim(), 10);
            if (Number.isNaN(tot) || tot < 0) {
                setBanner({ tone: "err", text: "请输入有效的非负粉丝总数" });
                return;
            }
            const netParsed = entryNet.trim() ? Number.parseInt(entryNet.replace(/,/g, "").trim(), 10) : undefined;
            snapshots.push({
                platform: entryPlatform,
                snapshotDay: entryDay,
                totalFollowers: tot,
                todayNet: netParsed !== undefined && !Number.isNaN(netParsed) ? netParsed : undefined,
                source: "manual_entry",
            });
        }

        if (snapshots.length === 0) {
            setBanner({ tone: "err", text: "未解析到有效的粉丝快照记录，请检查格式（YYYY-MM-DD,平台,粉丝总数）" });
            return;
        }

        setSavingEntry(true);
        try {
            const res = await recordMarketingFollowerSnapshots(snapshots);
            setBanner({ tone: "ok", text: `已保存 ${res.saved} 条真实粉丝快照数据。` });
            setEntryTotal("");
            setEntryNet("");
            setCsvText("");
            setEntryModalOpen(false);
            await loadOverview(true);
        } catch (err) {
            setBanner({ tone: "err", text: err instanceof Error ? err.message : "保存粉丝快照失败" });
        } finally {
            setSavingEntry(false);
        }
    };

    const heroList = overview?.heroEpisodes || [];
    const safeHeroIdx = heroList.length > 0 ? Math.min(heroIdx, heroList.length - 1) : 0;
    const currentHero: DashboardEpisodeCard | null = heroList[safeHeroIdx] || null;

    const platformOptions: MarketingDropdownOption[] = useMemo(() => {
        const list = platforms.length
            ? platforms
            : [
                  { id: "bilibili", name: "哔哩哔哩" },
                  { id: "douyin", name: "抖音" },
                  { id: "xiaohongshu", name: "小红书" },
                  { id: "wechat-channels", name: "微信视频号" },
                  { id: "kuaishou", name: "快手" },
                  { id: "youtube", name: "YouTube" },
                  { id: "x", name: "X" },
              ];
        return list.map((p) => ({
            value: p.id,
            label: p.name,
            textLabel: p.name,
            icon: <PlatformBadgeIcon platform={p.id} size={18} />,
        }));
    }, [platforms]);

    const fanComp = overview?.followers.composition || [];
    const fanCompSum = useMemo(() => fanComp.reduce((acc, c) => acc + (c.value || 0), 0), [fanComp]);

    return (
        <div ref={boardRef} className={`mkt-board ${isFullscreen ? "is-kiosk" : ""}`}>
            {/* 紧凑胶囊操作条（全屏看板模式下右侧补显示实时时钟） */}
            <div className="mkt-board-toolbar flex flex-wrap items-center justify-between gap-2">
                <div className="flex flex-wrap items-center gap-2">
                    <MarketingPillButton
                        variant="accent"
                        size="sm"
                        loading={syncBusy}
                        disabled={syncBusy}
                        onClick={() => void handleExtensionFollowerSync()}
                        title="通过已关联的 MeiyeAI 营销助手从已登录创作者后台极速读取真实粉丝与趋势快照"
                    >
                        {syncBusy ? <MarketingAISpinner size={13} /> : <RefreshCw className="size-3.5" />}
                        {syncBusy
                            ? `巡检同步中 ${syncElapsed.label}`
                            : extensionSnapshot.state === "connected"
                              ? "助手同步粉丝"
                              : "连接助手同步粉丝"}
                    </MarketingPillButton>

                    <MarketingDropdown
                        compact
                        value={syncScope}
                        disabled={syncBusy}
                        options={[
                            {
                                value: "smart",
                                label: "极速智能巡检（优先已关联账号）",
                                textLabel: "极速智能巡检",
                                description: "已关联平台自动静默读取，其余平台秒读已打开标签页",
                            },
                            {
                                value: "domestic_bg",
                                label: "国内 5 大平台后台静默全巡检",
                                textLabel: "5平台静默巡检",
                                description: "后台自动静默巡检抖音/小红书/B站/视频号/快手已登录号",
                            },
                            {
                                value: "open_only",
                                label: "仅读取当前已打开标签页 (<1s)",
                                textLabel: "仅已打开标签页",
                                description: "不新开任何后台标签页，毫秒级读取当前打开的创作者页",
                            },
                        ]}
                        onChange={(v) => setSyncScope(v as "smart" | "domestic_bg" | "open_only")}
                        ariaLabel="选择粉丝同步巡检范围"
                    />

                    <MarketingPillButton variant="subtle" size="sm" onClick={() => setEntryModalOpen(true)}>
                        <Plus className="size-3.5" />
                        登记粉丝 / 导入 CSV
                    </MarketingPillButton>
                </div>

                <div className="flex flex-wrap items-center gap-2">
                    <MarketingPillButton
                        variant="subtle"
                        size="sm"
                        disabled={loading || worksSyncing}
                        onClick={() => void handleLiveRefreshWorks(false)}
                    >
                        <RefreshCw className={`size-3.5 ${loading || worksSyncing ? "animate-spin" : ""}`} />
                        {worksSyncing ? "同步作品中…" : "刷新大屏"}
                    </MarketingPillButton>

                    <MarketingPillButton variant="subtle" size="sm" onClick={() => void toggleFullscreen()}>
                        {isFullscreen ? <Minimize2 className="size-3.5" /> : <Expand className="size-3.5" />}
                        {isFullscreen ? "退出全屏" : "全屏大屏"}
                    </MarketingPillButton>

                    {isFullscreen ? (
                        <div className="mkt-clock ml-2" aria-label="全屏时间">
                            <small>
                                {nowClock.getMonth() + 1}/{nowClock.getDate()} 周{WEEKDAY_CN[nowClock.getDay()]}
                            </small>
                            <span>
                                {pad2(nowClock.getHours())}:{pad2(nowClock.getMinutes())}
                            </span>
                        </div>
                    ) : null}
                </div>
            </div>

            <AnimatePresence>
                {inspectionItems.length > 0 ? (
                    <MarketingPlatformInspectionBar
                        title={syncBusy ? "浏览器营销助手正在逐平台巡检创作者粉丝数据…" : "最近一次跨平台粉丝巡检结果"}
                        elapsedLabel={syncBusy ? syncElapsed.label : undefined}
                        completedCount={syncCompletedCount}
                        totalCount={inspectionItems.length}
                        items={inspectionItems}
                        onDismiss={!syncBusy ? () => setInspectionItems([]) : undefined}
                    />
                ) : null}
            </AnimatePresence>

            {banner ? (
                <div
                    className="mkt-subcard flex flex-wrap items-center justify-between gap-3 text-xs"
                    style={{
                        borderColor: banner.tone === "ok" ? "var(--mkt-accent)" : "color-mix(in srgb, var(--mb-crit) 40%, transparent)",
                        color: banner.tone === "ok" ? "var(--mkt-accent-text)" : "var(--mb-crit)",
                    }}
                >
                    <span>{banner.text}</span>
                    <div className="flex items-center gap-2">
                        {needsExtUpgrade ? (
                            <a
                                href="/api/marketing/extension/download"
                                download={`meiye-marketing-assistant-v${MARKETING_EXTENSION_RECOMMENDED_VERSION}.zip`}
                                className="mkt-btn mkt-btn-accent-outline"
                                style={{ height: 28, padding: "0 10px", fontSize: 11.5, textDecoration: "none" }}
                            >
                                <Download className="size-3" />
                                下载 v{MARKETING_EXTENSION_RECOMMENDED_VERSION} 升级包 (.zip)
                            </a>
                        ) : null}
                        <button type="button" className="text-xs opacity-75 hover:opacity-100" onClick={() => setBanner(null)}>
                            关闭
                        </button>
                    </div>
                </div>
            ) : null}

            {/* 第一排：麦田 v7 同款三栏 (1.55fr 最新作品大卡 | 1.05fr 粉丝与30天趋势 | 0.85fr 规则数据分析) */}
            <div className="mkt-board-r1">
                {/* 1. 左侧：最新作品轮播大卡 */}
                <section
                    className="mkt-board-card mkt-hero-card"
                    onMouseEnter={() => setHeroHover(true)}
                    onMouseLeave={() => setHeroHover(false)}
                    aria-label="最新作品发布与流量监控"
                >
                    {currentHero ? (
                        <>
                            {currentHero.coverUrl && !brokenCovers[currentHero.coverUrl] ? (
                                <div className="mkt-hero-amb" style={{ backgroundImage: `url("${currentHero.coverUrl}")` }} />
                            ) : null}

                            {/* 麦田 v7 悬浮呼吸 3D 海报舞台 */}
                            <div className="mkt-hero-stage">
                                <div className="mkt-hero-float">
                                    <div
                                        className="mkt-hero-poster-wrap cursor-pointer"
                                        onClick={() => {
                                            if (!currentHero.taskId.startsWith("metric-group-")) {
                                                onOpenTaskDetail(currentHero.taskId);
                                            }
                                        }}
                                        title="点击查看该期档案明细"
                                    >
                                        <i className="mkt-hero-edge" aria-hidden="true" />
                                        <span className="mkt-hero-tag-ep">第 {currentHero.sequenceNumber} 期</span>
                                        <div className="mkt-hero-poster">
                                            {currentHero.coverUrl && !brokenCovers[currentHero.coverUrl] ? (
                                                <img
                                                    src={currentHero.coverUrl}
                                                    alt={currentHero.title}
                                                    referrerPolicy="no-referrer"
                                                    onError={() =>
                                                        setBrokenCovers((prev) => ({
                                                            ...prev,
                                                            [currentHero.coverUrl!]: true,
                                                        }))
                                                    }
                                                />
                                            ) : (
                                                <>
                                                    <div className="mt-6 text-base font-bold leading-snug tracking-tight text-[var(--mkt-text)] line-clamp-4">
                                                        {currentHero.title}
                                                    </div>
                                                    <div className="text-[11px] leading-snug text-[var(--mkt-muted)] line-clamp-2">
                                                        {currentHero.subtitle || currentHero.eyebrow}
                                                    </div>
                                                </>
                                            )}
                                            <i className="mkt-hero-glare" aria-hidden="true" />
                                        </div>
                                        <span className="mkt-hero-tag-pub">
                                            <span
                                                className="inline-block size-2 rounded-full"
                                                style={{
                                                    background:
                                                        currentHero.publishedPlatformCount === currentHero.totalPlatformCount &&
                                                        currentHero.totalPlatformCount > 0
                                                            ? "#30d158"
                                                            : "#ff9f0a",
                                                }}
                                            />
                                            {currentHero.publishedPlatformCount}/{currentHero.totalPlatformCount} 平台已发布
                                        </span>
                                    </div>
                                </div>
                            </div>

                            {/* 右侧作品详情与播放构成 */}
                            <div className="mkt-hero-info">
                                {heroList.length > 1 ? (
                                    <div className="mkt-ctabs">
                                        {heroList.map((ep, idx) => {
                                            const allDone =
                                                ep.totalPlatformCount > 0 && ep.publishedPlatformCount === ep.totalPlatformCount;
                                            const hasWarn = ep.platforms.some((p) => p.stateTone === "bad" || p.stateTone === "todo");
                                            const isActive = idx === safeHeroIdx;
                                            return (
                                                <button
                                                    key={ep.taskId}
                                                    type="button"
                                                    className="mkt-ctab"
                                                    data-active={isActive}
                                                    onClick={() => setHeroIdx(idx)}
                                                    title={ep.title}
                                                >
                                                    <span
                                                        className="inline-block size-1.5 rounded-full"
                                                        style={{
                                                            background: allDone ? "#30d158" : hasWarn ? "#ff9f0a" : "var(--mkt-accent)",
                                                        }}
                                                    />
                                                    <span>{formatCarouselTabLabel(ep.anchorTime, nowClock)}</span>
                                                    {isActive ? <i className="mkt-ctab-bar" aria-hidden="true" /> : null}
                                                </button>
                                            );
                                        })}
                                    </div>
                                ) : null}

                                <span className="mkt-hero-eyebrow">{currentHero.eyebrow}</span>

                                <h2 className="m-0 truncate text-[22px] font-bold tracking-tight text-[var(--mkt-text)]" title={currentHero.title}>
                                    {currentHero.title}
                                </h2>
                                {currentHero.subtitle ? (
                                    <p className="m-0 truncate text-xs text-[var(--mkt-text-2)]">{currentHero.subtitle}</p>
                                ) : null}

                                <div className="inline-flex w-fit max-w-full items-center gap-1.5 truncate rounded-full bg-[var(--mkt-soft)] px-3 py-1 text-xs">
                                    <span>{formatElapsedOrCountdown(currentHero.anchorTime, nowClock)}</span>
                                    <span className="text-[var(--mkt-muted)]">· {currentHero.statusSummary}</span>
                                </div>

                                {/* 各平台播放数或状态徽章 */}
                                <div className="mkt-hero-plat-grid">
                                    {currentHero.platforms.map((p) => {
                                        const labelVal =
                                            p.views != null
                                                ? fmtNum(p.views)
                                                : p.status === "PUBLISHED"
                                                  ? "已发布"
                                                  : p.statusLabel;
                                        const inner = (
                                            <>
                                                <PlatformBadgeIcon platform={p.platform} size={18} />
                                                <span className="font-semibold">
                                                    {SHORT_PLAT_NAMES[p.platform] || p.platformName}
                                                </span>
                                                <span className="mkt-hero-plat-val">{labelVal}</span>
                                            </>
                                        );
                                        return p.publishedUrl ? (
                                            <a
                                                key={p.taskItemId || p.platform}
                                                href={p.publishedUrl}
                                                target="_blank"
                                                rel="noopener noreferrer"
                                                className="mkt-hero-plat-chip"
                                                data-tone={p.stateTone}
                                                title={`${p.platformName}：${p.statusLabel}（点击打开平台作品页）`}
                                            >
                                                {inner}
                                            </a>
                                        ) : (
                                            <div
                                                key={p.taskItemId || p.platform}
                                                className="mkt-hero-plat-chip"
                                                data-tone={p.stateTone}
                                                title={`${p.platformName}：${p.statusLabel}${p.stageDetail ? ` — ${p.stageDetail}` : ""}`}
                                            >
                                                {inner}
                                            </div>
                                        );
                                    })}
                                </div>

                                {/* 核心三项指标（全平台播放 / 互动 / 互动率）与真实三日变化 */}
                                <div className="mkt-hero-kpis">
                                    <div>
                                        <div className="text-xs text-[var(--mkt-text-2)]">全平台播放</div>
                                        <div className="mkt-hero-kpi-val">
                                            {currentHero.hasCollectedViews ? fmtNum(currentHero.totalViews) : "–"}
                                        </div>
                                        <DeltaSubTag
                                            mode={currentHero.threeDayDelta.mode}
                                            delta={currentHero.threeDayDelta.viewDelta}
                                            suffix="3天净增"
                                        />
                                    </div>
                                    <div>
                                        <div className="text-xs text-[var(--mkt-text-2)]" title="点赞 + 评论 + 收藏 + 分享">
                                            互动 (赞评藏转)
                                        </div>
                                        <div className="mkt-hero-kpi-val">
                                            {currentHero.hasCollectedViews ? fmtNum(currentHero.totalInteractions) : "–"}
                                        </div>
                                        <DeltaSubTag
                                            mode={currentHero.threeDayDelta.mode}
                                            delta={currentHero.threeDayDelta.interDelta}
                                            suffix="3天净增"
                                        />
                                    </div>
                                    <div>
                                        <div className="text-xs text-[var(--mkt-text-2)]">互动率</div>
                                        <div className="mkt-hero-kpi-val">
                                            {currentHero.interactionRatePct != null
                                                ? `${currentHero.interactionRatePct.toFixed(1)}%`
                                                : "–"}
                                        </div>
                                        {currentHero.threeDayDelta.mode === "delta" &&
                                        currentHero.threeDayDelta.rateDeltaPt != null ? (
                                            <div className="mt-0.5 text-[11px] text-[var(--mkt-muted)]">
                                                <span
                                                    style={{
                                                        color:
                                                            currentHero.threeDayDelta.rateDeltaPt >= 0
                                                                ? "var(--mb-good)"
                                                                : "var(--mb-crit)",
                                                        fontWeight: 600,
                                                    }}
                                                >
                                                    {currentHero.threeDayDelta.rateDeltaPt >= 0 ? "▲" : "▼"}{" "}
                                                    {Math.abs(currentHero.threeDayDelta.rateDeltaPt).toFixed(1)}pt
                                                </span>{" "}
                                                3天变化
                                            </div>
                                        ) : (
                                            <div className="mt-0.5 text-[11px] text-[var(--mkt-muted)]">
                                                {currentHero.hasCollectedViews ? "首日采样基准" : "待同步作品数据"}
                                            </div>
                                        )}
                                    </div>
                                </div>

                                {currentHero.totalLikes != null ||
                                currentHero.totalComments != null ||
                                currentHero.totalFavorites != null ||
                                currentHero.totalShares != null ||
                                currentHero.latestCollectedAt ? (
                                    <div className="mt-1 flex flex-wrap items-center justify-between gap-2 text-[11px] text-[var(--mkt-muted)]">
                                        <div className="flex flex-wrap items-center gap-2.5">
                                            {currentHero.totalLikes != null ? <span>赞 <b className="text-[var(--mkt-text)]">{fmtNum(currentHero.totalLikes)}</b></span> : null}
                                            {currentHero.totalComments != null ? <span>评 <b className="text-[var(--mkt-text)]">{fmtNum(currentHero.totalComments)}</b></span> : null}
                                            {currentHero.totalFavorites != null ? <span>藏 <b className="text-[var(--mkt-text)]">{fmtNum(currentHero.totalFavorites)}</b></span> : null}
                                            {currentHero.totalShares != null ? <span>转 <b className="text-[var(--mkt-text)]">{fmtNum(currentHero.totalShares)}</b></span> : null}
                                        </div>
                                        <div className="flex items-center gap-2">
                                            {currentHero.latestCollectedAt ? (
                                                <span>
                                                    更新于 {pad2(new Date(currentHero.latestCollectedAt).getHours())}:{pad2(new Date(currentHero.latestCollectedAt).getMinutes())}
                                                </span>
                                            ) : null}
                                            <button
                                                type="button"
                                                disabled={worksSyncing}
                                                onClick={() => void handleLiveRefreshWorks(false)}
                                                className="inline-flex items-center gap-1 rounded-full border border-[var(--mkt-border)] bg-[var(--mkt-soft)] px-2 py-0.5 text-[10.5px] font-medium text-[var(--mkt-text-2)] transition hover:border-[var(--mkt-accent)] hover:text-[var(--mkt-accent-text)] disabled:opacity-50"
                                            >
                                                <RefreshCw className={`size-2.5 ${worksSyncing ? "animate-spin" : ""}`} />
                                                {worksSyncing ? "同步中…" : "实时更新"}
                                            </button>
                                        </div>
                                    </div>
                                ) : null}

                                {/* 平台播放占比条 + 上一期同口径对比条（电商绿进度） */}
                                {currentHero.platformComposition.length > 0 ? (
                                    <div className="mt-1 flex flex-col gap-1.5">
                                        <div className="flex h-2 w-full gap-0.5 overflow-hidden rounded-full bg-[var(--mkt-soft)]">
                                            {currentHero.platformComposition.map((seg) => (
                                                <div
                                                    key={seg.platform}
                                                    style={{
                                                        flex: `${Math.max(1, seg.value)} 1 0`,
                                                        background: PLATFORM_BRAND_COLORS[seg.platform] || "var(--mkt-accent)",
                                                    }}
                                                    title={`${seg.platformName} ${fmtNum(seg.value)}（${seg.sharePct.toFixed(1)}%）`}
                                                />
                                            ))}
                                        </div>
                                        <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] text-[var(--mkt-muted)]">
                                            <span>
                                                主力：{currentHero.platformComposition[0].platformName}{" "}
                                                <b className="text-[var(--mkt-text)]">
                                                    {currentHero.platformComposition[0].sharePct.toFixed(0)}%
                                                </b>
                                                {currentHero.platformComposition.length > 1
                                                    ? ` · +${currentHero.platformComposition.length - 1} 个平台`
                                                    : ""}
                                            </span>
                                            {currentHero.previousComparison ? (
                                                <span>
                                                    {currentHero.previousComparison.benchmarkLabel}「
                                                    {currentHero.previousComparison.prevShortName}」{" "}
                                                    <b className="text-[var(--mkt-text)]">
                                                        {fmtNum(currentHero.previousComparison.benchmarkViews)}
                                                    </b>
                                                    {currentHero.previousComparison.currentRatioPct != null
                                                        ? ` · 本期 ${currentHero.previousComparison.currentRatioPct.toFixed(0)}%`
                                                        : ""}
                                                </span>
                                            ) : null}
                                        </div>
                                    </div>
                                ) : currentHero.previousComparison ? (
                                    <div className="mt-1 flex flex-col gap-1.5 text-xs text-[var(--mkt-muted)]">
                                        <div>
                                            上一期「{currentHero.previousComparison.prevShortName}」目前{" "}
                                            <b className="text-[var(--mkt-text)]">
                                                {fmtNum(currentHero.previousComparison.benchmarkViews)}
                                            </b>{" "}
                                            播放 · 本期采集后自动对比
                                        </div>
                                        <div className="h-1.5 w-full overflow-hidden rounded-full bg-[var(--mkt-soft)]">
                                            <div
                                                className="h-full rounded-full"
                                                style={{
                                                    width: `${Math.min(100, currentHero.previousComparison.currentRatioPct || 12)}%`,
                                                    background: "var(--mkt-accent)",
                                                }}
                                            />
                                        </div>
                                    </div>
                                ) : null}
                            </div>
                        </>
                    ) : (
                        <div className="flex w-full flex-col items-center justify-center gap-3.5 p-8 text-center">
                            <div className="grid size-12 place-items-center rounded-2xl bg-[var(--mkt-accent-soft)] text-[var(--mkt-accent-text)]">
                                <Sparkles className="size-6" />
                            </div>
                            <div>
                                <strong className="text-base">还没有登记的发布期数</strong>
                                <p className="mt-1 max-w-sm text-xs leading-relaxed text-[var(--mkt-muted)]">
                                    从站内任意已完成电商视频发起多平台分发，或在「流量」页录入作品指标后，此处将实时轮播展示最新一期在各平台的播放与互动构成。
                                </p>
                            </div>
                            <MarketingPillButton variant="primary" size="sm" onClick={onNewPublish}>
                                <Plus className="size-4" />
                                新建多平台发布
                            </MarketingPillButton>
                        </div>
                    )}
                </section>

                {/* 2. 中间：粉丝总量、平台构成条与近 30 天趋势图 */}
                <section className="mkt-board-card" aria-label="全平台粉丝总量与近30天趋势">
                    <div className="flex items-baseline justify-between gap-2">
                        <h3 className="m-0 text-[15px] font-semibold">粉丝</h3>
                        <span className="text-xs text-[var(--mkt-muted)]">
                            {overview?.followers.recordedPlatformCount
                                ? `${overview.followers.recordedPlatformCount} 个平台合计`
                                : "跨平台真实粉丝合计"}
                        </span>
                    </div>

                    <div className="mt-2 flex flex-wrap items-end justify-between gap-2">
                        <div className="text-[46px] font-bold leading-none tracking-tight text-[var(--mkt-text)]">
                            {overview?.followers.totalFollowers != null ? fmtNum(overview.followers.totalFollowers) : "–"}
                        </div>
                        <div className="flex flex-wrap items-center gap-1.5 pb-1">
                            {overview?.followers.todayNet != null ? (
                                <span className="mkt-gpill">
                                    今日 <b data-neg={overview.followers.todayNet < 0}>{fmtSigned(overview.followers.todayNet)}</b>
                                </span>
                            ) : null}
                            {overview?.followers.weekNet != null ? (
                                <span className="mkt-gpill">
                                    近 7 天 <b data-neg={overview.followers.weekNet < 0}>{fmtSigned(overview.followers.weekNet)}</b>
                                </span>
                            ) : null}
                            {overview?.followers.monthNet != null ? (
                                <span className="mkt-gpill">
                                    近 30 天{" "}
                                    <b data-neg={overview.followers.monthNet < 0}>{fmtSigned(overview.followers.monthNet)}</b>
                                </span>
                            ) : null}
                        </div>
                    </div>

                    {/* 麦田 v7 分平台粉丝构成彩条与图例 */}
                    {fanComp.length > 0 ? (
                        <div className="mkt-fans-comp">
                            <div className="mkt-comp-bar">
                                {fanComp
                                    .filter((c) => c.value > 0)
                                    .map((seg) => (
                                        <i
                                            key={seg.platform}
                                            style={{
                                                flex: `${seg.value} 1 0`,
                                                background: PLATFORM_BRAND_COLORS[seg.platform] || "var(--mkt-accent)",
                                            }}
                                            title={`${seg.platformName} ${fmtNum(seg.value)} · 占 ${fanCompSum ? ((seg.value / fanCompSum) * 100).toFixed(1) : 0}%`}
                                        />
                                    ))}
                            </div>
                            <div className="mkt-comp-legend">
                                {fanComp.slice(0, 6).map((seg) => (
                                    <span key={seg.platform} className="mkt-comp-legend-item">
                                        <i
                                            className="mkt-comp-legend-dot"
                                            style={{ background: PLATFORM_BRAND_COLORS[seg.platform] || "var(--mkt-accent)" }}
                                        />
                                        <span>{SHORT_PLAT_NAMES[seg.platform] || seg.platformName}</span>
                                        <b className="font-semibold text-[var(--mkt-text)]">{fmtCompact(seg.value)}</b>
                                    </span>
                                ))}
                            </div>
                        </div>
                    ) : null}

                    {/* 电商弹簧胶囊切换：每日净增 vs 累计堆叠走势 */}
                    <div className="mt-2.5 flex flex-wrap items-center justify-between gap-2">
                        <MarketingPillTabs
                            id="mkt-fans-chart-mode"
                            size="sm"
                            ariaLabel="粉丝趋势图模式"
                            value={chartMode}
                            onChange={setChartMode}
                            items={[
                                {
                                    key: "net_bars",
                                    label: "每日净增 · 近 30 天",
                                    icon: <BarChart3 className="size-3" />,
                                },
                                {
                                    key: "cum_area",
                                    label: "累计堆叠走势",
                                    icon: <TrendingUp className="size-3" />,
                                },
                            ]}
                        />
                    </div>

                    <div className="relative mt-2 flex flex-1 min-h-[168px] items-center">
                        <Followers30DayChart
                            days={overview?.followers.days30 || []}
                            hasAnyRecord={(overview?.followers.recordedPlatformCount || 0) > 0}
                            mode={chartMode}
                            hoverIdx={hoverDayIdx}
                            onHoverIdx={setHoverDayIdx}
                            onOpenEntry={() => setEntryModalOpen(true)}
                        />
                    </div>

                    <div className="mt-1.5 truncate text-[11.5px] text-[var(--mkt-muted)]" title={overview?.followers.historyCaption}>
                        {overview?.followers.historyCaption || "读取中…"}
                    </div>
                </section>

                {/* 3. 右侧：按规则自动计算的数据分析面板 */}
                <section className="mkt-board-card" aria-label="规则自动归因数据分析">
                    <div className="mb-3 flex items-baseline justify-between gap-2">
                        <h3 className="m-0 text-[15px] font-semibold">数据分析</h3>
                        <span className="text-xs text-[var(--mkt-muted)]">按规则自动算，每天更新</span>
                    </div>

                    {overview && overview.insights.length > 0 ? (
                        <div className="mkt-insight-list flex-1">
                            {overview.insights.slice(0, 5).map((item, idx) => (
                                <div key={`${item.kind}-${idx}`} className="mkt-insight-row">
                                    <span className="mkt-insight-tag" data-tone={item.tone}>
                                        {item.tag}
                                    </span>
                                    <div className="text-[var(--mkt-text)]">{item.text}</div>
                                </div>
                            ))}
                        </div>
                    ) : (
                        <div className="flex flex-1 flex-col items-center justify-center rounded-2xl border border-dashed border-[var(--mkt-border)] p-5 text-center">
                            <p className="m-0 text-xs leading-relaxed text-[var(--mkt-muted)]">
                                同步或登记至少 2 天的平台粉丝快照或跨平台作品播放数据后，自动计算「涨粉主力」「发布日拉新」「播放集中度」与「跨平台互动率对比」。
                            </p>
                            <div className="mt-3 flex flex-wrap justify-center gap-2">
                                <MarketingPillButton variant="accent" size="sm" onClick={() => setEntryModalOpen(true)}>
                                    登记粉丝快照
                                </MarketingPillButton>
                                <MarketingPillButton variant="subtle" size="sm" onClick={onOpenAnalytics}>
                                    录入作品流量
                                </MarketingPillButton>
                            </div>
                        </div>
                    )}
                </section>
            </div>

            {/* 第二排：各平台粉丝卡片 + 30 天面积火花线 + 本期 vs 上期作品对比 */}
            <section className="mkt-board-r2" aria-label="分平台粉丝与作品表现矩阵">
                <div className="mkt-board-pgrid">
                    {(overview?.platformCards || []).map((card) => (
                        <PlatformMonitorCard key={card.platform} card={card} />
                    ))}
                </div>
            </section>

            {/* 第三排：底部近 7 天分发汇总与实时动态长条 */}
            <section className="mkt-board-strip" aria-label="近7天汇总与最近动态">
                <span className="font-semibold text-[var(--mkt-text)]">电商内容分发 · 近 7 天</span>
                <span>
                    已发布期数<b>{fmtNum(overview?.summaryStrip.publishedTasks7d ?? 0)}</b>
                </span>
                <span>
                    累计播放<b>{fmtNum(overview?.summaryStrip.totalViews7d)}</b>
                </span>
                <span>
                    总互动<b>{fmtNum(overview?.summaryStrip.totalInter7d)}</b>
                </span>
                <span>
                    7日净增粉丝
                    <b
                        style={{
                            color:
                                overview?.summaryStrip.netFollowers7d != null && overview.summaryStrip.netFollowers7d > 0
                                    ? "var(--mb-good)"
                                    : undefined,
                        }}
                    >
                        {fmtSigned(overview?.summaryStrip.netFollowers7d)}
                    </b>
                </span>

                <span className="min-w-0 flex-1 truncate text-right text-xs text-[var(--mkt-muted)]">
                    {overview?.recentFeed && overview.recentFeed.length > 0 ? (
                        <>
                            最近动态：{overview.recentFeed[0].localTime}{" "}
                            {overview.recentFeed[0].taskShort ? `「${overview.recentFeed[0].taskShort}」` : ""}
                            {overview.recentFeed[0].platformName ? `${overview.recentFeed[0].platformName} ` : ""}
                            {overview.recentFeed[0].actionLabel}
                            {overview.recentFeed[0].resultLabel ? ` · ${overview.recentFeed[0].resultLabel}` : ""}
                        </>
                    ) : (
                        "暂无近期分发动态"
                    )}
                </span>

                <MarketingPillButton variant="accent" size="sm" onClick={onOpenAnalytics}>
                    流量与 AI 复盘
                    <ArrowUpRight className="size-3.5" />
                </MarketingPillButton>
            </section>

            {/* 手动登记 / CSV 导入真实粉丝快照弹窗（使用电商特色 MarketingDropdown） */}
            {entryModalOpen ? (
                <div className="mkt-modal-backdrop" role="dialog" aria-modal="true" aria-label="登记或导入真实粉丝快照">
                    <div className="mkt-modal" style={{ maxWidth: 560 }}>
                        <div className="mkt-modal-head">
                            <h3>登记 / 批量导入平台真实粉丝快照</h3>
                            <MarketingPillButton
                                variant="ghost"
                                size="sm"
                                onClick={() => setEntryModalOpen(false)}
                                aria-label="关闭"
                            >
                                <X className="size-4" />
                            </MarketingPillButton>
                        </div>
                        <div className="mkt-modal-body flex flex-col gap-4">
                            <p className="m-0 text-xs leading-relaxed text-[var(--mkt-text-2)]">
                                除使用「MeiyeAI 营销助手」从已登录创作者后台一键读取外，您也可以手工登记各平台某日真实粉丝总数，或直接粘贴导出的历史粉丝 CSV（系统只依据真实快照计算今日 / 7日 / 30日涨跌）。
                            </p>

                            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                                <div>
                                    <label className="mb-1 block text-xs text-[var(--mkt-muted)]">目标平台</label>
                                    <MarketingDropdown
                                        fullWidth
                                        value={entryPlatform}
                                        options={platformOptions}
                                        onChange={setEntryPlatform}
                                        ariaLabel="选择粉丝快照平台"
                                    />
                                </div>
                                <div>
                                    <label className="mb-1 block text-xs text-[var(--mkt-muted)]">快照日期</label>
                                    <input
                                        type="date"
                                        className="mkt-input"
                                        value={entryDay}
                                        onChange={(e) => setEntryDay(e.target.value)}
                                    />
                                </div>
                                <div>
                                    <label className="mb-1 block text-xs text-[var(--mkt-muted)]">当日粉丝/订阅总数</label>
                                    <input
                                        type="number"
                                        min={0}
                                        className="mkt-input"
                                        placeholder="如 16136"
                                        value={entryTotal}
                                        onChange={(e) => setEntryTotal(e.target.value)}
                                    />
                                </div>
                                <div>
                                    <label className="mb-1 block text-xs text-[var(--mkt-muted)]">当日净增粉丝（可选）</label>
                                    <input
                                        type="number"
                                        className="mkt-input"
                                        placeholder="如 39 或 -5（留空自动按前日差值算）"
                                        value={entryNet}
                                        onChange={(e) => setEntryNet(e.target.value)}
                                    />
                                </div>
                            </div>

                            <div className="border-t border-[var(--mkt-border)] pt-3">
                                <div className="mb-1.5 flex items-center justify-between">
                                    <label className="text-xs font-medium text-[var(--mkt-text-2)]">
                                        或批量粘贴多日 CSV（填写此项时优先批量导入）
                                    </label>
                                    <span className="text-[11px] text-[var(--mkt-muted)]">格式：YYYY-MM-DD,平台,粉丝总数,当日净增</span>
                                </div>
                                <textarea
                                    rows={4}
                                    className="mkt-textarea font-mono text-xs"
                                    placeholder={"2026-12-11,xiaohongshu,19219,32\n2026-12-17,xiaohongshu,19435,38\n2026-12-18,xiaohongshu,19475,40"}
                                    value={csvText}
                                    onChange={(e) => setCsvText(e.target.value)}
                                />
                            </div>
                        </div>
                        <div className="mkt-modal-foot">
                            <MarketingPillButton variant="subtle" onClick={() => setEntryModalOpen(false)}>
                                取消
                            </MarketingPillButton>
                            <MarketingPillButton
                                variant="primary"
                                size="sm"
                                disabled={savingEntry}
                                onClick={() => void handleSaveManualSnapshot()}
                            >
                                <Upload className="size-4" />
                                {savingEntry ? "正在保存…" : "保存真实快照"}
                            </MarketingPillButton>
                        </div>
                    </div>
                </div>
            ) : null}
        </div>
    );
}

function DeltaSubTag({
    mode,
    delta,
    suffix,
}: {
    mode: "uncollected" | "first_day" | "delta";
    delta?: number | null;
    suffix: string;
}) {
    if (mode === "uncollected") {
        return <div className="mt-0.5 text-[11px] text-[var(--mkt-muted)]">还没采到播放</div>;
    }
    if (mode === "first_day" || delta == null) {
        return <div className="mt-0.5 text-[11px] text-[var(--mkt-muted)]">首日 · 刚开测</div>;
    }
    const toneColor = delta > 0 ? "var(--mb-good)" : delta < 0 ? "var(--mb-crit)" : "var(--mkt-muted)";
    const arrow = delta > 0 ? "▲" : delta < 0 ? "▼" : "·";
    return (
        <div className="mt-0.5 text-[11px] text-[var(--mkt-muted)]">
            <span style={{ color: toneColor, fontWeight: 600 }}>
                {arrow} {fmtNum(Math.abs(delta))}
            </span>{" "}
            {suffix}
        </div>
    );
}

function Followers30DayChart({
    days,
    hasAnyRecord,
    mode,
    hoverIdx,
    onHoverIdx,
    onOpenEntry,
}: {
    days: DashboardFollowerDayPoint[];
    hasAnyRecord: boolean;
    mode: "net_bars" | "cum_area";
    hoverIdx: number | null;
    onHoverIdx: (idx: number | null) => void;
    onOpenEntry: () => void;
}) {
    if (!hasAnyRecord || days.length === 0) {
        return (
            <div className="flex h-full min-h-[168px] flex-col items-center justify-center gap-2.5 rounded-2xl border border-dashed border-[var(--mkt-border)] p-4 text-center">
                <span className="text-xs text-[var(--mkt-muted)]">还没有粉丝历史记录</span>
                <MarketingPillButton variant="accent" size="sm" onClick={onOpenEntry}>
                    + 登记首条真实粉丝快照
                </MarketingPillButton>
            </div>
        );
    }

    const W = 520;
    const H = 182;
    const L = 44;
    const R = 14;
    const T = 22;
    const B = 22;
    const pw = W - L - R;
    const ph = H - T - B;
    const n = days.length;
    const band = pw / Math.max(1, n);

    const activePlatforms = [
        "bilibili",
        "douyin",
        "xiaohongshu",
        "wechat-channels",
        "wechat_channels",
        "kuaishou",
        "youtube",
        "tiktok",
        "instagram",
        "x",
    ].filter((p) =>
        days.some((d) =>
            mode === "net_bars" ? (d.netByPlatform?.[p] || 0) > 0 : (d.byPlatform?.[p] || 0) > 0,
        ),
    );

    const hasAnyPositiveNet = days.some((d) =>
        Object.values(d.netByPlatform || {}).some((v) => v > 0),
    );
    const effectiveMode = mode === "net_bars" && !hasAnyPositiveNet ? "cum_area" : mode;

    const releaseLabels: { idx: number; x: number; text: string }[] = [];
    let lastLabelX = -999;
    days.forEach((d, i) => {
        if (!d.releaseMarker) return;
        const x = L + i * band + band * 0.5;
        if (x - lastLabelX >= 92) {
            releaseLabels.push({ idx: i, x, text: d.releaseMarker });
            lastLabelX = x;
        } else {
            releaseLabels.push({ idx: i, x, text: "" });
        }
    });

    const hoveredDay = hoverIdx != null && days[hoverIdx] ? days[hoverIdx] : null;

    if (effectiveMode === "net_bars") {
        const dayPosSums = days.map((d) =>
            activePlatforms.reduce((sum, p) => sum + Math.max(0, d.netByPlatform?.[p] || 0), 0),
        );
        const maxVal = niceAxisMax(Math.max(10, ...dayPosSums));
        const yPos = (v: number) => T + ph - (v / maxVal) * ph;

        return (
            <div className="relative h-full w-full" onMouseLeave={() => onHoverIdx(null)}>
                <svg viewBox={`0 0 ${W} ${H}`} className="h-full w-full overflow-visible">
                    {[0, Math.round(maxVal / 2), maxVal].map((tick) => (
                        <g key={tick}>
                            <line
                                x1={L}
                                x2={W - R}
                                y1={yPos(tick)}
                                y2={yPos(tick)}
                                stroke="var(--mkt-border)"
                                strokeWidth="1"
                            />
                            <text x={L - 6} y={yPos(tick) + 3.5} textAnchor="end" fontSize="10" fill="var(--mkt-muted)">
                                {tick > 0 ? `+${fmtNum(tick)}` : "0"}
                            </text>
                        </g>
                    ))}

                    {/* 发布日垂直虚线与标题：改为电商模式青柠绿主色！ */}
                    {releaseLabels.map((mk) => (
                        <g key={`mk-${mk.idx}`}>
                            <line
                                x1={mk.x}
                                x2={mk.x}
                                y1={T - 5}
                                y2={T + ph}
                                stroke="var(--mkt-accent-strong)"
                                strokeOpacity="0.55"
                                strokeDasharray="3 3"
                            />
                            {mk.text ? (
                                <text
                                    x={mk.x}
                                    y={T - 8}
                                    textAnchor={mk.idx > n - 5 ? "end" : mk.idx < 4 ? "start" : "middle"}
                                    fontSize="10"
                                    fontWeight="650"
                                    fill="var(--mkt-accent-strong)"
                                >
                                    {mk.text.length > 10 ? `${mk.text.slice(0, 9)}…` : mk.text}
                                </text>
                            ) : null}
                        </g>
                    ))}

                    {days.map((d, i) => {
                        const xCenter = L + i * band + band * 0.5;
                        const barW = Math.max(4, Math.min(10, band * 0.58));
                        let acc = 0;
                        return (
                            <g key={d.day}>
                                {activePlatforms.map((p) => {
                                    const val = Math.max(0, d.netByPlatform?.[p] || 0);
                                    if (val <= 0) return null;
                                    const yBottom = yPos(acc);
                                    acc += val;
                                    const yTop = yPos(acc);
                                    return (
                                        <rect
                                            key={p}
                                            x={xCenter - barW / 2}
                                            y={yTop}
                                            width={barW}
                                            height={Math.max(1.5, yBottom - yTop)}
                                            rx={2}
                                            fill={PLATFORM_BRAND_COLORS[p] || "var(--mkt-accent)"}
                                        />
                                    );
                                })}
                                <rect
                                    x={L + i * band}
                                    y={T}
                                    width={band}
                                    height={ph}
                                    fill="transparent"
                                    onMouseEnter={() => onHoverIdx(i)}
                                />
                            </g>
                        );
                    })}

                    {days.map((d, i) => {
                        if ((i % 5 === 0 && n - 1 - i > 3) || i === n - 1) {
                            return (
                                <text
                                    key={`xl-${d.day}`}
                                    x={L + i * band + band * 0.5}
                                    y={H - 5}
                                    textAnchor={i === n - 1 ? "end" : "middle"}
                                    fontSize="10"
                                    fill="var(--mkt-muted)"
                                >
                                    {d.day.slice(5)}
                                </text>
                            );
                        }
                        return null;
                    })}
                </svg>

                {hoveredDay ? <FollowerChartTooltip point={hoveredDay} /> : null}
            </div>
        );
    }

    const cumPlats = [
        "bilibili",
        "douyin",
        "xiaohongshu",
        "wechat-channels",
        "wechat_channels",
        "kuaishou",
        "youtube",
        "tiktok",
        "instagram",
        "x",
    ].filter((p) => days.some((d) => (d.byPlatform?.[p] || 0) > 0));
    const dayTotals = days.map((d) => d.totalFollowers || 0);
    const maxTot = niceAxisMax(Math.max(10, ...dayTotals));
    const xAt = (i: number) => L + (n < 2 ? pw / 2 : (i / (n - 1)) * pw);
    const yAt = (v: number) => T + ph - (v / maxTot) * ph;

    const accArr = days.map(() => 0);
    const layers = cumPlats.map((p) => {
        const coords = days.map((d, i) => {
            const base = accArr[i];
            accArr[i] += d.byPlatform?.[p] || 0;
            return { x: xAt(i), yTop: yAt(accArr[i]), yBase: yAt(base) };
        });
        const topPath = coords.map((c, idx) => `${idx === 0 ? "M" : "L"}${c.x.toFixed(1)},${c.yTop.toFixed(1)}`).join(" ");
        const bottomPath = [...coords]
            .reverse()
            .map((c) => `L${c.x.toFixed(1)},${c.yBase.toFixed(1)}`)
            .join(" ");
        return { p, d: `${topPath} ${bottomPath} Z` };
    });

    const totalLine = days.map((d, i) => `${xAt(i).toFixed(1)},${yAt(d.totalFollowers || 0).toFixed(1)}`).join(" ");

    return (
        <div className="relative h-full w-full" onMouseLeave={() => onHoverIdx(null)}>
            <svg viewBox={`0 0 ${W} ${H}`} className="h-full w-full overflow-visible">
                {[0, Math.round(maxTot / 2), maxTot].map((tick) => (
                    <g key={tick}>
                        <line x1={L} x2={W - R} y1={yAt(tick)} y2={yAt(tick)} stroke="var(--mkt-border)" strokeWidth="1" />
                        <text x={L - 6} y={yAt(tick) + 3.5} textAnchor="end" fontSize="10" fill="var(--mkt-muted)">
                            {fmtCompact(tick)}
                        </text>
                    </g>
                ))}

                {layers.map((ly) => (
                    <path
                        key={ly.p}
                        d={ly.d}
                        fill={PLATFORM_BRAND_COLORS[ly.p] || "var(--mkt-accent)"}
                        fillOpacity="0.45"
                    />
                ))}

                <polyline
                    points={totalLine}
                    fill="none"
                    stroke="var(--mkt-text)"
                    strokeWidth="1.6"
                    strokeOpacity="0.65"
                />

                {hoverIdx != null && days[hoverIdx] ? (
                    <g pointerEvents="none">
                        <line
                            x1={xAt(hoverIdx)}
                            x2={xAt(hoverIdx)}
                            y1={T}
                            y2={T + ph}
                            stroke="var(--mkt-accent-strong)"
                            strokeOpacity="0.65"
                            strokeWidth="1.2"
                            strokeDasharray="3 3"
                        />
                        {days[hoverIdx].totalFollowers != null ? (
                            <circle
                                cx={xAt(hoverIdx)}
                                cy={yAt(days[hoverIdx].totalFollowers || 0)}
                                r="4"
                                fill="var(--mkt-accent-strong)"
                                stroke="var(--mkt-panel)"
                                strokeWidth="1.8"
                            />
                        ) : null}
                    </g>
                ) : null}

                {days.map((d, i) => {
                    const prevX = i === 0 ? L : (xAt(i - 1) + xAt(i)) / 2;
                    const nextX = i === n - 1 ? W - R : (xAt(i) + xAt(i + 1)) / 2;
                    return (
                        <rect
                            key={d.day}
                            x={prevX}
                            y={T}
                            width={Math.max(1, nextX - prevX)}
                            height={ph}
                            fill="transparent"
                            onMouseEnter={() => onHoverIdx(i)}
                        />
                    );
                })}

                {days.map((d, i) => {
                    if ((i % 5 === 0 && n - 1 - i > 3) || i === n - 1) {
                        return (
                            <text
                                key={`xl-${d.day}`}
                                x={xAt(i)}
                                y={H - 5}
                                textAnchor={i === n - 1 ? "end" : "middle"}
                                fontSize="10"
                                fill="var(--mkt-muted)"
                            >
                                {d.day.slice(5)}
                            </text>
                        );
                    }
                    return null;
                })}
            </svg>

            {hoveredDay ? <FollowerChartTooltip point={hoveredDay} /> : null}
        </div>
    );
}

function FollowerChartTooltip({ point }: { point: DashboardFollowerDayPoint }) {
    const entries = Object.entries(point.byPlatform || {}).sort((a, b) => b[1] - a[1]);
    return (
        <div
            className="pointer-events-none absolute right-2 top-1 z-10 rounded-2xl border border-[var(--mkt-border-strong)] bg-[var(--mkt-panel)] px-3 py-2 text-[11px] shadow-lg"
            style={{ maxWidth: 230 }}
        >
            <div className="font-semibold text-[var(--mkt-text)]">
                {point.day}
                {point.releaseMarker ? ` · 「${point.releaseMarker}」发布` : ""}
            </div>
            <div className="mt-1 space-y-0.5 text-[var(--mkt-text-2)]">
                {entries.length === 0 && point.totalFollowers == null ? (
                    <div className="text-[var(--mkt-muted)]">当日暂无采集记录</div>
                ) : (
                    entries.map(([p, tot]) => {
                        const net = point.netByPlatform?.[p];
                        return (
                            <div key={p} className="flex items-center justify-between gap-3">
                                <span>{SHORT_PLAT_NAMES[p] || p}</span>
                                <span>
                                    {fmtNum(tot)}
                                    {net != null ? ` (${fmtSigned(net)})` : ""}
                                </span>
                            </div>
                        );
                    })
                )}
                {point.totalFollowers != null ? (
                    <div className="mt-1 flex items-center justify-between border-t border-[var(--mkt-border)] pt-1 font-semibold text-[var(--mkt-text)]">
                        <span>合计</span>
                        <span>
                            {fmtNum(point.totalFollowers)}
                            {point.netDelta != null ? ` (${fmtSigned(point.netDelta)})` : ""}
                        </span>
                    </div>
                ) : null}
            </div>
        </div>
    );
}

function PlatformMonitorCard({ card }: { card: DashboardPlatformCard }) {
    const brandColor = PLATFORM_BRAND_COLORS[card.platform] || "var(--mkt-accent)";
    const pts = card.sparkline || [];

    let sparkSvg: React.ReactNode = null;
    if (pts.length >= 2) {
        const vals = pts.map((p) => p.total);
        const lo = Math.min(...vals);
        const hi = Math.max(...vals);
        const W = 200;
        const H = 36;
        const coords = vals
            .map((v, idx) => {
                const x = (idx / (vals.length - 1)) * W;
                const y = H - 3 - (hi === lo ? 0.5 : (v - lo) / (hi - lo)) * (H - 8);
                return `${x.toFixed(1)},${y.toFixed(1)}`;
            })
            .join(" ");
        const gradId = `mkt-sp-${card.platform}`;
        sparkSvg = (
            <svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="none" className="h-full w-full overflow-visible">
                <defs>
                    <linearGradient id={gradId} x1="0" y1="0" x2="0" y2="1">
                        <stop offset="0" stopColor={brandColor} stopOpacity="0.24" />
                        <stop offset="1" stopColor={brandColor} stopOpacity="0" />
                    </linearGradient>
                </defs>
                <polygon points={`0,${H} ${coords} ${W},${H}`} fill={`url(#${gradId})`} />
                <polyline
                    points={coords}
                    fill="none"
                    stroke={brandColor}
                    strokeWidth="2"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                    vectorEffect="non-scaling-stroke"
                />
            </svg>
        );
    }

    return (
        <div className="mkt-pcard">
            <div className="mkt-pcard-glow" style={{ background: brandColor }} />
            <div className="relative flex items-center gap-2">
                <PlatformBadgeIcon platform={card.platform} size={25} />
                <strong className="truncate text-[13px] font-semibold">
                    {SHORT_PLAT_NAMES[card.platform] || card.platformName}
                </strong>
                <span className="ml-auto text-[11px] text-[var(--mkt-muted)]">{card.fanUnit}</span>
            </div>

            <div className="mkt-pcard-val">{fmtCompact(card.totalFollowers)}</div>

            <div className="mt-1.5 flex flex-wrap gap-1.5">
                {card.todayNet != null ? (
                    <span className="mkt-gpill">
                        今日 <b data-neg={card.todayNet < 0}>{fmtSigned(card.todayNet)}</b>
                    </span>
                ) : null}
                {card.weekNet != null ? (
                    <span className="mkt-gpill">
                        7 天 <b data-neg={card.weekNet < 0}>{fmtSigned(card.weekNet)}</b>
                    </span>
                ) : null}
                {card.todayNet == null && card.weekNet == null ? (
                    <span className="mkt-gpill">
                        {card.totalFollowers != null ? "今天开始记录" : "待同步粉丝"}
                    </span>
                ) : null}
            </div>

            <div className="mkt-pcard-spark">{sparkSvg}</div>

            <div className="mkt-pcard-foot">
                <div className="min-w-0">
                    <span className="block truncate" title={card.currentWork?.title}>
                        {card.currentWork?.shortName || "本期"}
                    </span>
                    <b>
                        {card.currentWork?.views != null
                            ? fmtNum(card.currentWork.views)
                            : card.currentWork?.statusLabel || "–"}
                    </b>
                </div>
                <div className="min-w-0">
                    <span className="block truncate" title={card.previousWork?.title}>
                        {card.previousWork?.shortName || "上期"}
                    </span>
                    <b>{card.previousWork?.views != null ? fmtNum(card.previousWork.views) : "–"}</b>
                    {card.previousWork?.interactionRatePct != null ? (
                        <span className="block text-[10.5px] text-[var(--mkt-muted)]">
                            互动率 {card.previousWork.interactionRatePct.toFixed(1)}%
                        </span>
                    ) : null}
                </div>
            </div>
        </div>
    );
}
