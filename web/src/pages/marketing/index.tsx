import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { Plus } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useLocation, useNavigate, useParams, useSearchParams } from "react-router";

import type { MarketingQuickPublishContext } from "@/lib/marketing-navigation";
import { workspacePath } from "@/lib/workspace-routes";
import { MarketingAccountsTab } from "@/pages/marketing/accounts-tab";
import { MarketingAnalyticsTab } from "@/pages/marketing/analytics-tab";
import { MarketingCalendarTab } from "@/pages/marketing/calendar-tab";
import { MarketingDashboardTab } from "@/pages/marketing/dashboard-tab";
import { ExtensionPairingModal } from "@/pages/marketing/extension-pairing-modal";
import {
    MarketingBrandLogo,
    MarketingFloatingDock,
    MarketingPillButton,
    MarketingPillTabs,
} from "@/pages/marketing/marketing-ui";
import { MarketingPublishTab } from "@/pages/marketing/publish-tab";
import { MarketingTasksTab } from "@/pages/marketing/tasks-tab";
import {
    getMarketingExtensionLatest,
    listMarketingAccounts,
    listMarketingDevices,
    listMarketingPlatforms,
    type MarketingAccountView,
    type MarketingDeviceView,
    type MarketingExtensionReleaseInfo,
    type MarketingPlatformCapabilities,
    type PublishTaskItemView,
} from "@/services/api/marketing";
import {
    evaluateExtensionConnection,
    isExtensionVersionCompatible,
    MARKETING_EXTENSION_RECOMMENDED_VERSION,
    type ExtensionDetectedSnapshot,
} from "@/services/marketing-extension-bridge";
import "./marketing-workbench.css";

export type MarketingTabKey = "dashboard" | "publish" | "analytics" | "calendar" | "tasks" | "accounts";

const WEEKDAY_CN = ["日", "一", "二", "三", "四", "五", "六"];

function pad2(n: number): string {
    return String(n).padStart(2, "0");
}

/* 对标麦田开源 (mdldm-maitian) 顶栏胶囊导航：大屏 / 发布 / 流量 / 日历 / 档案 / 系统 */
const NAV_ITEMS: { key: MarketingTabKey; label: string; title: string }[] = [
    { key: "dashboard", label: "大屏", title: "内容与粉丝实时监控大屏" },
    { key: "publish", label: "发布", title: "AI 多平台视频与文案分发" },
    { key: "analytics", label: "流量", title: "跨平台播放互动明细与 AI 复盘" },
    { key: "calendar", label: "日历", title: "多平台内容排期日历" },
    { key: "tasks", label: "档案", title: "已发布期数海报档案与状态核实" },
    { key: "accounts", label: "系统", title: "运行状态体检、浏览器助手与平台账号关联" },
];

function resolveActiveTab(rawTab: string | undefined, hasPublishIntent: boolean): MarketingTabKey {
    const clean = (rawTab || "").toLowerCase();
    if (clean === "publish") return "publish";
    if (clean === "dashboard" || clean === "board") return "dashboard";
    if (clean === "analytics" || clean === "traffic") return "analytics";
    if (clean === "calendar") return "calendar";
    if (clean === "tasks" || clean === "archive") return "tasks";
    if (clean === "accounts" || clean === "system") return "accounts";
    if (clean === "settings") return hasPublishIntent ? "publish" : "dashboard";
    return hasPublishIntent ? "publish" : "dashboard";
}

export default function MarketingWorkbenchPage() {
    const params = useParams<{ tab?: string }>();
    const [searchParams] = useSearchParams();
    const location = useLocation();
    const navigate = useNavigate();
    const reduced = useReducedMotion();
    const pageScrollRef = useRef<HTMLDivElement | null>(null);

    const initialAssetIds = useMemo(() => {
        const raw = searchParams.get("assets") || searchParams.get("assetId") || "";
        return raw
            .split(",")
            .map((s) => s.trim())
            .filter(Boolean);
    }, [searchParams]);

    const initialScheduledDate = searchParams.get("date") || undefined;
    const quickContext = (location.state as { marketingContext?: MarketingQuickPublishContext } | null)?.marketingContext;

    const [republishSeed, setRepublishSeed] = useState<{
        assetId: string;
        platform: string;
        accountId?: string;
        title: string;
        description: string;
        hashtags: string[];
        coverResourceId?: string;
        coverUrl?: string;
    } | null>(null);

    const hasPublishIntent = Boolean(
        initialAssetIds.length > 0 || initialScheduledDate || quickContext || republishSeed,
    );
    const rawTab = (params.tab || "").toLowerCase();
    const activeTab: MarketingTabKey = resolveActiveTab(params.tab, hasPublishIntent);

    const [platforms, setPlatforms] = useState<MarketingPlatformCapabilities[]>([]);
    const [accounts, setAccounts] = useState<MarketingAccountView[]>([]);
    const [devices, setDevices] = useState<MarketingDeviceView[]>([]);
    const [latestExtRelease, setLatestExtRelease] = useState<MarketingExtensionReleaseInfo | null>(null);
    const [extensionSnapshot, setExtensionSnapshot] = useState<ExtensionDetectedSnapshot>({
        state: "not_installed",
        label: "检测中…",
        detail: "正在检测 MeiyeAI 营销助手连接状态…",
        pong: null,
        matchedDevice: null,
    });

    const [extModalOpen, setExtModalOpen] = useState(rawTab === "settings");
    const [addAccountPlatform, setAddAccountPlatform] = useState<string | undefined>(undefined);
    const [focusTaskId, setFocusTaskId] = useState<string | undefined>(undefined);
    const [pendingDraftId, setPendingDraftId] = useState<string | undefined>(undefined);
    const [taskFilterAccount, setTaskFilterAccount] = useState<string | undefined>(undefined);
    const [taskFilterPlatform, setTaskFilterPlatform] = useState<string | undefined>(undefined);
    const [publishResetCounter, setPublishResetCounter] = useState(0);
    const [nowClock, setNowClock] = useState(() => new Date());

    useEffect(() => {
        if (rawTab === "settings") {
            setExtModalOpen(true);
        }
    }, [rawTab]);

    useEffect(() => {
        const timer = window.setInterval(() => setNowClock(new Date()), 1000);
        return () => window.clearInterval(timer);
    }, []);

    const refreshAllMetadata = useCallback(async () => {
        try {
            const [platList, accList, devList, releaseInfo] = await Promise.all([
                listMarketingPlatforms(),
                listMarketingAccounts(),
                listMarketingDevices(),
                getMarketingExtensionLatest().catch(() => null),
            ]);
            setPlatforms(platList);
            setAccounts(accList);
            setDevices(devList);
            if (releaseInfo) setLatestExtRelease(releaseInfo);
            const snap = await evaluateExtensionConnection(devList);
            setExtensionSnapshot(snap);
        } catch {
            const snap = await evaluateExtensionConnection([]);
            setExtensionSnapshot(snap);
        }
    }, []);

    useEffect(() => {
        void refreshAllMetadata();
    }, [refreshAllMetadata]);

    useEffect(() => {
        const onFocus = () => {
            void (async () => {
                try {
                    const devList = await listMarketingDevices();
                    setDevices(devList);
                    setExtensionSnapshot(await evaluateExtensionConnection(devList));
                } catch {
                    // ignore
                }
            })();
        };
        window.addEventListener("focus", onFocus);
        return () => window.removeEventListener("focus", onFocus);
    }, []);

    const switchTab = (nextTab: MarketingTabKey, query?: string) => {
        const target = workspacePath(`/marketing/${nextTab}`) + (query ? `?${query}` : "");
        navigate(target);
        pageScrollRef.current?.scrollTo({ top: 0, behavior: "smooth" });
    };

    const startFreshPublish = () => {
        setRepublishSeed(null);
        setPendingDraftId(undefined);
        setPublishResetCounter((c) => c + 1);
        navigate(workspacePath("/marketing/publish"));
        pageScrollRef.current?.scrollTo({ top: 0, behavior: "smooth" });
    };

    const handleEditRepublish = (item: PublishTaskItemView) => {
        setRepublishSeed({
            assetId: item.assetId,
            platform: item.platform,
            accountId: item.accountId,
            title: item.snapshot?.title || "",
            description: item.snapshot?.description || "",
            hashtags: item.snapshot?.hashtags || [],
            coverResourceId: item.coverResourceId || item.snapshot?.coverResourceId,
            coverUrl: item.coverUrl || item.snapshot?.coverUrl,
        });
        switchTab("publish");
    };

    const latestExtVersion = latestExtRelease?.latestVersion || MARKETING_EXTENSION_RECOMMENDED_VERSION;
    const hasExtensionUpdate = Boolean(
        extensionSnapshot.pong?.extensionVersion &&
            !isExtensionVersionCompatible(extensionSnapshot.pong.extensionVersion, latestExtVersion),
    );
    const extLightLevel: "ok" | "warn" | "bad" =
        extensionSnapshot.state === "connected"
            ? hasExtensionUpdate
                ? "warn"
                : "ok"
            : extensionSnapshot.state === "installed_unpaired" || extensionSnapshot.state === "not_installed"
              ? "warn"
              : "bad";

    const healthyAccountCount = useMemo(
        () => accounts.filter((a) => a.effectiveStatus === "linked" || a.effectiveStatus === "authorized").length,
        [accounts],
    );
    const badAccountCount = useMemo(
        () =>
            accounts.filter(
                (a) =>
                    a.effectiveStatus === "token_expired" ||
                    a.effectiveStatus === "needs_reconfirm" ||
                    a.effectiveStatus === "not_logged_in",
            ).length,
        [accounts],
    );
    const accountLightLevel: "ok" | "warn" | "bad" =
        badAccountCount > 0 ? "bad" : healthyAccountCount > 0 ? "ok" : "warn";
    const accountLightText =
        badAccountCount > 0
            ? `平台登录 ${badAccountCount} 个待核验`
            : healthyAccountCount > 0
              ? `平台登录 ${healthyAccountCount} 个正常`
              : "平台登录 待关联";

    return (
        <div ref={pageScrollRef} className="mkt-page ms-scope">
            <div className="mkt-bgfx" aria-hidden="true" />

            <div className="mkt-container">
                {/* 麦田 v7 同款单层胶囊顶栏 × MeiyeAI 电商模式 Logo 与绿主色 */}
                <header className="mkt-topbar">
                    <MarketingBrandLogo onClick={() => switchTab("dashboard")} />
                    <span className="mkt-top-tag">内容分发与粉丝监控</span>

                    <MarketingPillTabs
                        id="mkt-main-nav"
                        ariaLabel="营销工作台功能导航"
                        items={NAV_ITEMS}
                        value={activeTab}
                        onChange={(k) => switchTab(k)}
                    />

                    <div className="mkt-lights">
                        <span className="mkt-light" data-level="ok">
                            <span className="mkt-light-dot" />
                            <span>发布服务 运行中</span>
                        </span>

                        <button
                            type="button"
                            className="mkt-light"
                            data-level={extLightLevel}
                            title={extensionSnapshot.detail}
                            onClick={() => setExtModalOpen(true)}
                        >
                            <span className="mkt-light-dot" />
                            <span>{hasExtensionUpdate ? `营销助手 有新版本 v${latestExtVersion}` : `营销助手 ${extensionSnapshot.label}`}</span>
                        </button>

                        <button
                            type="button"
                            className="mkt-light"
                            data-level={accountLightLevel}
                            title="点击查看与核验各平台发布账号"
                            onClick={() => switchTab("accounts")}
                        >
                            <span className="mkt-light-dot" />
                            <span>{accountLightText}</span>
                        </button>

                        <MarketingPillButton
                            variant="primary"
                            size="sm"
                            onClick={startFreshPublish}
                            title="新建一期多平台视频与文案分发计划"
                        >
                            <Plus className="size-3.5" strokeWidth={2.5} />
                            新建发布
                        </MarketingPillButton>
                    </div>

                    <div className="mkt-clock" aria-label="当前时间">
                        <small>
                            {nowClock.getMonth() + 1}/{nowClock.getDate()} 周{WEEKDAY_CN[nowClock.getDay()]}
                        </small>
                        <span>
                            {pad2(nowClock.getHours())}:{pad2(nowClock.getMinutes())}
                        </span>
                    </div>
                </header>

                {/* 主体功能区（带电商模式平滑入场过渡） */}
                <AnimatePresence mode="wait">
                    <motion.main
                        key={activeTab}
                        className="mkt-main"
                        initial={reduced ? false : { opacity: 0, y: 6 }}
                        animate={{ opacity: 1, y: 0 }}
                        exit={reduced ? { opacity: 0 } : { opacity: 0, y: -4 }}
                        transition={{ duration: 0.22, ease: [0.22, 1, 0.36, 1] }}
                    >
                        {activeTab === "publish" ? (
                            <MarketingPublishTab
                                key={publishResetCounter}
                                platforms={platforms}
                                accounts={accounts}
                                extensionSnapshot={extensionSnapshot}
                                initialAssetIds={initialAssetIds}
                                initialScheduledDate={initialScheduledDate}
                                initialDraftId={pendingDraftId}
                                onInitialDraftConsumed={() => setPendingDraftId(undefined)}
                                quickContext={quickContext}
                                republishSeed={republishSeed}
                                onOpenAccountsTab={(plat) => {
                                    setAddAccountPlatform(plat);
                                    switchTab("accounts");
                                }}
                                onTaskCreated={(taskId) => {
                                    setFocusTaskId(taskId);
                                    switchTab("tasks");
                                }}
                            />
                        ) : null}

                        {activeTab === "dashboard" ? (
                            <MarketingDashboardTab
                                platforms={platforms}
                                accounts={accounts}
                                extensionSnapshot={extensionSnapshot}
                                onNewPublish={startFreshPublish}
                                onOpenTaskDetail={(taskId) => {
                                    setFocusTaskId(taskId);
                                    switchTab("tasks");
                                }}
                                onOpenAnalytics={() => switchTab("analytics")}
                                onOpenExtensionModal={() => setExtModalOpen(true)}
                            />
                        ) : null}

                        {activeTab === "accounts" ? (
                            <MarketingAccountsTab
                                platforms={platforms}
                                accounts={accounts}
                                devices={devices}
                                extensionSnapshot={extensionSnapshot}
                                initialAddPlatform={addAccountPlatform}
                                onRefresh={refreshAllMetadata}
                                onOpenExtensionModal={() => setExtModalOpen(true)}
                                onViewTasksForAccount={(accountId, platform) => {
                                    setTaskFilterAccount(accountId);
                                    setTaskFilterPlatform(platform);
                                    switchTab("tasks");
                                }}
                            />
                        ) : null}

                        {activeTab === "tasks" ? (
                            <MarketingTasksTab
                                platforms={platforms}
                                accounts={accounts}
                                focusTaskId={focusTaskId}
                                initialFilterAccountId={taskFilterAccount}
                                initialFilterPlatform={taskFilterPlatform}
                                onEditRepublish={handleEditRepublish}
                                onNewPublish={startFreshPublish}
                                onLoadDraft={(draftId) => {
                                    setRepublishSeed(null);
                                    setPendingDraftId(draftId);
                                    switchTab("publish");
                                }}
                            />
                        ) : null}

                        {activeTab === "calendar" ? (
                            <MarketingCalendarTab
                                onCreateForDate={(ymd) => switchTab("publish", `date=${encodeURIComponent(ymd)}`)}
                                onJumpToTask={(taskId) => {
                                    setFocusTaskId(taskId);
                                    switchTab("tasks");
                                }}
                            />
                        ) : null}

                        {activeTab === "analytics" ? (
                            <MarketingAnalyticsTab platforms={platforms} extensionSnapshot={extensionSnapshot} />
                        ) : null}
                    </motion.main>
                </AnimatePresence>
            </div>

            {/* 电商模式特色右下角悬浮快捷按钮组 */}
            <MarketingFloatingDock
                showNewPublish={activeTab !== "publish"}
                scrollContainerRef={pageScrollRef}
                onNewPublish={startFreshPublish}
            />

            <ExtensionPairingModal
                open={extModalOpen}
                onClose={() => {
                    setExtModalOpen(false);
                    if (rawTab === "settings") {
                        navigate(workspacePath("/marketing/dashboard"), { replace: true });
                    }
                }}
                snapshot={extensionSnapshot}
                devices={devices}
                latestRelease={latestExtRelease}
                onRefresh={refreshAllMetadata}
            />
        </div>
    );
}
