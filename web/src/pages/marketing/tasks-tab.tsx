import {
    Check,
    ChevronDown,
    ChevronRight,
    Copy,
    Edit3,
    ExternalLink,
    FileText,
    Filter,
    LayoutGrid,
    List,
    Plus,
    RefreshCw,
    RotateCcw,
    Search,
    ShieldCheck,
    Trash2,
    UserCheck,
    X,
    XCircle,
} from "lucide-react";
import { useCallback, useEffect, useMemo, useState } from "react";

import {
    MarketingDropdown,
    MarketingPillButton,
    MarketingPillTabs,
    MarketingStatusChip,
    type MarketingDropdownOption,
} from "@/pages/marketing/marketing-ui";
import { PlatformBadgeIcon, publishAggregateMeta, publishItemStatusMeta } from "@/pages/marketing/platform-icons";
import {
    cancelMarketingPublishTask,
    deleteMarketingDraft,
    getMarketingPublishTask,
    listMarketingDrafts,
    listMarketingPublishTasks,
    retryMarketingTaskItem,
    verifyMarketingTaskItem,
    type MarketingAccountView,
    type MarketingDraftView,
    type MarketingPlatformCapabilities,
    type PublishTaskItemView,
    type PublishTaskView,
} from "@/services/api/marketing";
import { triggerExtensionTaskSync } from "@/services/marketing-extension-bridge";

const TOP_STATUS_FILTERS = [
    { key: "ALL", label: "全部" },
    { key: "DRAFT", label: "草稿" },
    { key: "PENDING", label: "等待执行" },
    { key: "IN_PROGRESS", label: "发布中" },
    { key: "WAITING_CONFIRM", label: "等你点发布" },
    { key: "ALL_PUBLISHED", label: "已发布" },
    { key: "PARTIAL_SUCCESS", label: "部分失败" },
    { key: "ALL_FAILED", label: "异常" },
];

export function MarketingTasksTab({
    platforms,
    accounts,
    focusTaskId,
    initialFilterAccountId,
    initialFilterPlatform,
    onEditRepublish,
    onNewPublish,
    onLoadDraft,
}: {
    platforms: MarketingPlatformCapabilities[];
    accounts: MarketingAccountView[];
    focusTaskId?: string;
    initialFilterAccountId?: string;
    initialFilterPlatform?: string;
    onEditRepublish: (item: PublishTaskItemView) => void;
    onNewPublish: () => void;
    onLoadDraft?: (draftId: string) => void;
}) {
    const [layoutMode, setLayoutMode] = useState<"list" | "wall">("list");
    const [topStatus, setTopStatus] = useState<string>("ALL");
    const [platformFilter, setPlatformFilter] = useState<string>(initialFilterPlatform || "");
    const [accountFilter, setAccountFilter] = useState<string>(initialFilterAccountId || "");
    const [startDate, setStartDate] = useState<string>("");
    const [endDate, setEndDate] = useState<string>("");
    const [keyword, setKeyword] = useState<string>("");

    const [tasks, setTasks] = useState<PublishTaskView[]>([]);
    const [drafts, setDrafts] = useState<MarketingDraftView[]>([]);
    const [expandedIds, setExpandedIds] = useState<Set<string>>(new Set(focusTaskId ? [focusTaskId] : []));
    const [loading, setLoading] = useState(false);
    const [busyAction, setBusyAction] = useState<string>("");
    const [copiedId, setCopiedId] = useState<string>("");
    const [banner, setBanner] = useState<{ tone: "ok" | "err"; text: string } | null>(null);

    const [logTask, setLogTask] = useState<PublishTaskView | null>(null);
    const [verifyTarget, setVerifyTarget] = useState<PublishTaskItemView | null>(null);
    const [verifyOutcome, setVerifyOutcome] = useState<"published" | "failed">("published");
    const [verifyUrl, setVerifyUrl] = useState("");
    const [verifyPostId, setVerifyPostId] = useState("");
    const [verifyNote, setVerifyNote] = useState("");

    const [unknownRetryTarget, setUnknownRetryTarget] = useState<PublishTaskItemView | null>(null);
    const [unknownConfirmedSafe, setUnknownConfirmedSafe] = useState(false);

    const loadRecords = useCallback(
        async (silent = false) => {
            if (!silent) setLoading(true);
            try {
                const [taskList, draftList] = await Promise.all([
                    listMarketingPublishTasks({
                        platform: platformFilter || undefined,
                        accountId: accountFilter || undefined,
                        q: keyword.trim() || undefined,
                        startDate: startDate || undefined,
                        endDate: endDate || undefined,
                        pageSize: 80,
                    }),
                    topStatus === "DRAFT" || topStatus === "ALL" ? listMarketingDrafts() : Promise.resolve([]),
                ]);
                setTasks(taskList);
                setDrafts(draftList);
                if (focusTaskId) {
                    setExpandedIds((prev) => new Set([...prev, focusTaskId]));
                } else if (taskList[0] && expandedIds.size === 0) {
                    setExpandedIds(new Set([taskList[0].id]));
                }
            } catch (err) {
                if (!silent) {
                    setBanner({ tone: "err", text: err instanceof Error ? err.message : "读取发布档案失败" });
                }
            } finally {
                if (!silent) setLoading(false);
            }
        },
        [platformFilter, accountFilter, keyword, startDate, endDate, topStatus, focusTaskId],
    );

    useEffect(() => {
        void loadRecords();
    }, [loadRecords]);

    useEffect(() => {
        const hasActive = tasks.some(
            (t) => t.status === "PENDING" || t.status === "IN_PROGRESS" || t.status === "WAITING_CONFIRM",
        );
        if (!hasActive) return;
        const timer = window.setInterval(() => {
            void loadRecords(true);
        }, 4000);
        return () => window.clearInterval(timer);
    }, [tasks, loadRecords]);

    const visibleTasks = useMemo(() => {
        if (topStatus === "ALL") return tasks;
        if (topStatus === "DRAFT") return tasks.filter((t) => t.status === "DRAFT");
        if (topStatus === "PENDING") return tasks.filter((t) => t.status === "PENDING" || t.status === "SCHEDULED");
        return tasks.filter((t) => t.status === topStatus);
    }, [tasks, topStatus]);

    const toggleExpand = (taskId: string) => {
        setExpandedIds((prev) => {
            const next = new Set(prev);
            if (next.has(taskId)) next.delete(taskId);
            else next.add(taskId);
            return next;
        });
    };

    const handleOpenLogs = async (taskId: string) => {
        setBusyAction(`logs:${taskId}`);
        try {
            const detail = await getMarketingPublishTask(taskId);
            setLogTask(detail);
        } catch (err) {
            setBanner({ tone: "err", text: err instanceof Error ? err.message : "加载任务过程记录失败" });
        } finally {
            setBusyAction("");
        }
    };

    const handleCancelTask = async (taskId: string) => {
        setBusyAction(`cancel:${taskId}`);
        setBanner(null);
        try {
            await cancelMarketingPublishTask(taskId);
            setBanner({ tone: "ok", text: "已取消该期下尚未提交执行的子任务（已完成或已提交的平台不受影响）。" });
            await loadRecords();
        } catch (err) {
            setBanner({ tone: "err", text: err instanceof Error ? err.message : "取消任务失败" });
        } finally {
            setBusyAction("");
        }
    };

    const handleRetryItem = async (item: PublishTaskItemView, confirmedSafe = false) => {
        if (item.status === "UNKNOWN" && !confirmedSafe) {
            setUnknownRetryTarget(item);
            setUnknownConfirmedSafe(false);
            return;
        }
        setBusyAction(`retry:${item.id}`);
        setBanner(null);
        try {
            await retryMarketingTaskItem(item.id, confirmedSafe);
            setUnknownRetryTarget(null);
            void triggerExtensionTaskSync();
            setBanner({ tone: "ok", text: `已将 ${item.platformName} 子任务重新加入待执行队列（不会重复提交其他已成功平台）。` });
            await loadRecords();
        } catch (err) {
            setBanner({ tone: "err", text: err instanceof Error ? err.message : "重试子任务失败" });
        } finally {
            setBusyAction("");
        }
    };

    const handleVerifySubmit = async () => {
        if (!verifyTarget) return;
        setBusyAction(`verify:${verifyTarget.id}`);
        setBanner(null);
        try {
            await verifyMarketingTaskItem(verifyTarget.id, {
                outcome: verifyOutcome,
                publishedUrl: verifyUrl.trim() || undefined,
                externalPostId: verifyPostId.trim() || undefined,
                note: verifyNote.trim() || undefined,
            });
            setVerifyTarget(null);
            setVerifyUrl("");
            setVerifyPostId("");
            setVerifyNote("");
            setBanner({ tone: "ok", text: "已登记真实发布核实结果。" });
            await loadRecords();
        } catch (err) {
            setBanner({ tone: "err", text: err instanceof Error ? err.message : "提交核实结果失败" });
        } finally {
            setBusyAction("");
        }
    };

    const copyLink = async (id: string, url: string) => {
        try {
            await navigator.clipboard.writeText(url);
            setCopiedId(id);
            window.setTimeout(() => setCopiedId(""), 1800);
        } catch {
            // ignore
        }
    };

    const platformOptions: MarketingDropdownOption[] = useMemo(
        () => [
            { value: "", label: "全部平台", textLabel: "全部平台" },
            ...platforms.map((p) => ({
                value: p.id,
                label: p.name,
                textLabel: p.name,
                icon: <PlatformBadgeIcon platform={p.id} size={17} />,
            })),
        ],
        [platforms],
    );

    const accountOptions: MarketingDropdownOption[] = useMemo(
        () => [
            { value: "", label: "全部关联账号", textLabel: "全部关联账号" },
            ...accounts.map((a) => ({
                value: a.id,
                label: `${a.platformName} · ${a.nickname}`,
                textLabel: `${a.platformName} · ${a.nickname}`,
                icon: <PlatformBadgeIcon platform={a.platform} size={17} />,
            })),
        ],
        [accounts],
    );

    return (
        <div className="flex flex-col gap-5">
            {/* 麦田 vArchive 档案页标题栏 */}
            <div className="mkt-page-head">
                <div>
                    <h1 className="mkt-page-h1">档案</h1>
                    <p className="mkt-page-lead">
                        每一期发了什么、发到哪、当时发的文案快照与过程记录。国内平台填好后停在「等你点发布」。
                    </p>
                </div>

                <div className="flex flex-wrap items-center gap-2">
                    <MarketingPillTabs
                        id="mkt-archive-layout"
                        size="sm"
                        ariaLabel="档案布局切换"
                        value={layoutMode}
                        onChange={setLayoutMode}
                        items={[
                            { key: "list", label: "明细列表", icon: <List className="size-3" /> },
                            { key: "wall", label: "海报墙", icon: <LayoutGrid className="size-3" /> },
                        ]}
                    />

                    <MarketingPillButton variant="subtle" size="sm" disabled={loading} onClick={() => void loadRecords()}>
                        <RefreshCw className={`size-3.5 ${loading ? "animate-spin" : ""}`} />
                        刷新进度
                    </MarketingPillButton>

                    <MarketingPillButton variant="primary" size="sm" onClick={onNewPublish}>
                        <Plus className="size-3.5" />
                        新建发布
                    </MarketingPillButton>
                </div>
            </div>

            {/* 筛选面板（全部使用电商弹簧胶囊与浮层下拉框，0 原生 select） */}
            <div className="mkt-panel flex flex-col gap-3.5">
                <div className="flex flex-wrap items-center justify-between gap-2">
                    <MarketingPillTabs
                        id="mkt-tasks-status"
                        size="sm"
                        tone="accent"
                        ariaLabel="任务状态筛选"
                        value={topStatus}
                        onChange={setTopStatus}
                        items={TOP_STATUS_FILTERS}
                    />
                </div>

                <div className="flex flex-wrap items-center gap-2.5">
                    <div className="relative min-w-[220px] flex-1">
                        <Search className="pointer-events-none absolute left-3.5 top-1/2 size-4 -translate-y-1/2 text-[var(--mkt-muted)]" />
                        <input
                            type="text"
                            className="mkt-input"
                            style={{ height: 35, borderRadius: 999, paddingLeft: 36, fontSize: 12.5 }}
                            placeholder="搜索期数标题或视频名称…"
                            value={keyword}
                            onChange={(e) => setKeyword(e.target.value)}
                        />
                    </div>

                    <MarketingDropdown
                        tone={platformFilter ? "accent" : "default"}
                        prefixIcon={<Filter className="size-3.5" />}
                        value={platformFilter}
                        options={platformOptions}
                        onChange={setPlatformFilter}
                        ariaLabel="按平台筛选"
                    />

                    <MarketingDropdown
                        tone={accountFilter ? "accent" : "default"}
                        prefixIcon={<UserCheck className="size-3.5" />}
                        value={accountFilter}
                        options={accountOptions}
                        onChange={setAccountFilter}
                        ariaLabel="按账号筛选"
                    />

                    <div className="flex items-center gap-1.5">
                        <input
                            type="date"
                            className="mkt-input"
                            style={{ height: 35, borderRadius: 999, padding: "0 12px", fontSize: 12, width: 138 }}
                            value={startDate}
                            onChange={(e) => setStartDate(e.target.value)}
                            aria-label="开始日期"
                        />
                        <input
                            type="date"
                            className="mkt-input"
                            style={{ height: 35, borderRadius: 999, padding: "0 12px", fontSize: 12, width: 138 }}
                            value={endDate}
                            onChange={(e) => setEndDate(e.target.value)}
                            aria-label="结束日期"
                        />
                    </div>
                </div>

                {banner ? (
                    <div
                        className="mkt-subcard text-xs"
                        style={{
                            borderColor: banner.tone === "ok" ? "var(--mkt-accent)" : "color-mix(in srgb, var(--mb-crit) 42%, transparent)",
                            color: banner.tone === "ok" ? "var(--mkt-accent-text)" : "var(--mb-crit)",
                        }}
                    >
                        {banner.text}
                    </div>
                ) : null}

                {/* 草稿区 */}
                {topStatus === "DRAFT" ? (
                    drafts.length > 0 ? (
                        <div className="flex flex-col gap-2">
                            <strong className="text-xs text-[var(--mkt-muted)]">已保存多平台发布草稿（{drafts.length}）</strong>
                            {drafts.map((d) => (
                                <div key={d.id} className="mkt-subcard flex flex-wrap items-center justify-between gap-3">
                                    <div>
                                        <strong className="text-sm">{d.name}</strong>
                                        <div className="mt-1 flex flex-wrap items-center gap-2.5 text-xs text-[var(--mkt-muted)]">
                                            <span>视频数：{d.assetIds.length}</span>
                                            <span>目标平台：{d.selectedPlatforms.join(" / ") || "未选"}</span>
                                            <span>更新于 {new Date(d.updatedAt).toLocaleString("zh-CN")}</span>
                                        </div>
                                    </div>
                                    <div className="flex items-center gap-2">
                                        <MarketingPillButton
                                            variant="accent"
                                            size="sm"
                                            onClick={() => (onLoadDraft ? onLoadDraft(d.id) : onNewPublish())}
                                        >
                                            <Edit3 className="size-3.5" />
                                            载入继续编辑
                                        </MarketingPillButton>
                                        <MarketingPillButton
                                            variant="ghost"
                                            size="sm"
                                            disabled={busyAction === `draft:${d.id}`}
                                            onClick={async () => {
                                                setBusyAction(`draft:${d.id}`);
                                                try {
                                                    await deleteMarketingDraft(d.id);
                                                    setDrafts((prev) => prev.filter((x) => x.id !== d.id));
                                                    setBanner({ tone: "ok", text: `已删除草稿「${d.name}」。` });
                                                } catch (err) {
                                                    setBanner({ tone: "err", text: err instanceof Error ? err.message : "删除草稿失败" });
                                                } finally {
                                                    setBusyAction("");
                                                }
                                            }}
                                        >
                                            <Trash2 className="size-3.5" />
                                            删除
                                        </MarketingPillButton>
                                    </div>
                                </div>
                            ))}
                        </div>
                    ) : (
                        <div className="mkt-subcard py-8 text-center text-xs text-[var(--mkt-muted)]">
                            当前还没有已保存的发布草稿，您可以在「发布」页编辑文案后点击左下角「保存草稿」。
                        </div>
                    )
                ) : null}
            </div>

            {/* 主体内容：海报墙 或 单期展开明细列表 */}
            {topStatus === "DRAFT" ? null : loading ? (
                <div className="mkt-panel py-14 text-center text-sm text-[var(--mkt-muted)]">正在读取发布档案记录…</div>
            ) : visibleTasks.length === 0 ? (
                <div className="mkt-panel py-14 text-center">
                    <p className="m-0 text-sm font-medium text-[var(--mkt-text-2)]">还没有登记的发布期数</p>
                    <p className="mt-1 text-xs text-[var(--mkt-muted)]">在发布页创建多平台分发后，每一期的封面、文案快照与链接都会归档到这里。</p>
                    <MarketingPillButton variant="primary" size="sm" className="mt-4" onClick={onNewPublish}>
                        <Plus className="size-4" />
                        创建第一期多平台发布
                    </MarketingPillButton>
                </div>
            ) : layoutMode === "wall" ? (
                /* 麦田 vArchive 同款海报墙 + 电商卡片右上角毛玻璃悬浮按钮 */
                <div className="mkt-wall">
                    {visibleTasks.map((task, idx) => {
                        const aggMeta = publishAggregateMeta(task.status);
                        const uniquePlatforms = Array.from(new Set(task.items.map((it) => it.platform)));
                        const seqNum = visibleTasks.length - idx;
                        return (
                            <article
                                key={task.id}
                                className="mkt-poster"
                                onClick={() => {
                                    setExpandedIds(new Set([task.id]));
                                    setLayoutMode("list");
                                }}
                            >
                                <div className="mkt-poster-cover">
                                    {task.coverUrl ? (
                                        <img src={task.coverUrl} alt={task.title} />
                                    ) : (
                                        <span className="px-4 text-center text-xs font-medium text-white/70">{task.title}</span>
                                    )}
                                    <div className="mkt-poster-floats" onClick={(e) => e.stopPropagation()}>
                                        <button
                                            type="button"
                                            className="mkt-stage-float-btn"
                                            onClick={() => void handleOpenLogs(task.id)}
                                        >
                                            <FileText className="size-3" />
                                            过程记录
                                        </button>
                                    </div>
                                </div>
                                <div className="mkt-poster-body">
                                    <div className="mkt-poster-meta">
                                        <span>
                                            第 {seqNum} 期 · {new Date(task.scheduledAt || task.createdAt).toLocaleDateString("zh-CN")}
                                        </span>
                                        <span className="inline-flex items-center gap-1">
                                            {uniquePlatforms.slice(0, 5).map((p) => (
                                                <PlatformBadgeIcon key={p} platform={p} size={15} />
                                            ))}
                                        </span>
                                    </div>
                                    <h3 className="mkt-poster-title">{task.title}</h3>
                                    <div className="mt-auto flex flex-wrap items-center gap-1.5 pt-2">
                                        <MarketingStatusChip tone={aggMeta.tone} label={task.aggregateLabel || aggMeta.label} />
                                        <span className="mkt-gpill">
                                            {task.publishedCount}/{task.items.length} 已发布
                                        </span>
                                    </div>
                                </div>
                            </article>
                        );
                    })}
                </div>
            ) : (
                /* 麦田 episode.jpg 同款单期展开卡片 + 各平台表格 + 当时发的文案快照 */
                <div className="flex flex-col gap-3.5">
                    {visibleTasks.map((task, idx) => {
                        const expanded = expandedIds.has(task.id);
                        const aggMeta = publishAggregateMeta(task.status);
                        const uniquePlatforms = Array.from(new Set(task.items.map((it) => it.platform)));
                        const hasCancellable = task.items.some((it) =>
                            ["DRAFT", "PENDING", "SCHEDULED", "WAITING_DEVICE", "WAITING_LOGIN", "PREPARING", "WAITING_CONFIRM"].includes(it.status),
                        );
                        const waitingItems = task.items.filter((it) => it.status === "WAITING_CONFIRM" || it.status === "WAITING_LOGIN");
                        const seqNum = visibleTasks.length - idx;

                        return (
                            <section key={task.id} className="mkt-panel" style={{ padding: 0, overflow: "hidden" }}>
                                {/* 期数主卡片头 */}
                                <div
                                    className="flex cursor-pointer flex-wrap items-center justify-between gap-4 px-5 py-4 transition-colors hover:bg-[var(--mkt-soft)]"
                                    onClick={() => toggleExpand(task.id)}
                                >
                                    <div className="flex min-w-[260px] items-center gap-3.5">
                                        <span className="text-[var(--mkt-muted)]">
                                            {expanded ? <ChevronDown className="size-4" /> : <ChevronRight className="size-4" />}
                                        </span>
                                        <div className="flex h-14 w-20 shrink-0 items-center justify-center overflow-hidden rounded-xl border border-[var(--mkt-border)] bg-[#0a0b0d]">
                                            {task.coverUrl ? (
                                                <img src={task.coverUrl} alt="" className="h-full w-full object-cover" />
                                            ) : (
                                                <span className="text-[11px] font-semibold text-white/60">第 {seqNum} 期</span>
                                            )}
                                        </div>
                                        <div>
                                            <div className="flex flex-wrap items-center gap-2">
                                                <span className="text-xs font-bold text-[var(--mkt-accent-strong)]">第 {seqNum} 期</span>
                                                <strong className="text-[15px]">{task.title}</strong>
                                                <MarketingStatusChip
                                                    tone={aggMeta.tone}
                                                    label={task.aggregateLabel || aggMeta.label}
                                                />
                                            </div>
                                            <div className="mt-1.5 flex flex-wrap items-center gap-2.5 text-xs text-[var(--mkt-muted)]">
                                                <span className="inline-flex items-center gap-1">
                                                    {uniquePlatforms.map((p) => (
                                                        <PlatformBadgeIcon key={p} platform={p} size={18} />
                                                    ))}
                                                </span>
                                                <span>
                                                    {task.publishMode === "scheduled" && task.scheduledAt
                                                        ? `定时：${new Date(task.scheduledAt).toLocaleString("zh-CN")}`
                                                        : `创建：${new Date(task.createdAt).toLocaleString("zh-CN")}`}
                                                </span>
                                                <span>
                                                    已发 {task.publishedCount}/{task.items.length} 家
                                                </span>
                                            </div>
                                        </div>
                                    </div>

                                    <div className="flex flex-wrap items-center gap-2" onClick={(e) => e.stopPropagation()}>
                                        {task.waitingConfirmCount > 0 ? (
                                            <span className="mkt-gpill">
                                                <b style={{ color: "var(--mb-warn)" }}>{task.waitingConfirmCount} 家等你点发布</b>
                                            </span>
                                        ) : null}

                                        <MarketingPillButton
                                            variant="subtle"
                                            size="sm"
                                            disabled={busyAction === `logs:${task.id}`}
                                            onClick={() => void handleOpenLogs(task.id)}
                                        >
                                            <FileText className="size-3.5" />
                                            过程记录
                                        </MarketingPillButton>

                                        {hasCancellable ? (
                                            <MarketingPillButton
                                                variant="subtle"
                                                size="sm"
                                                disabled={busyAction === `cancel:${task.id}`}
                                                onClick={() => void handleCancelTask(task.id)}
                                            >
                                                <XCircle className="size-3.5" />
                                                取消未执行
                                            </MarketingPillButton>
                                        ) : null}
                                    </div>
                                </div>

                                {/* 展开：麦田单期页同款「等你点发布」醒目条 + 各平台状态表 + 当时发的文案快照 */}
                                {expanded ? (
                                    <div className="flex flex-col gap-4 border-t border-[var(--mkt-border)] bg-[var(--mkt-panel-2)] px-5 py-4">
                                        {waitingItems.length > 0 ? (
                                            <div className="rounded-2xl border border-[color-mix(in_srgb,var(--mb-warn)_30%,transparent)] bg-[var(--mkt-panel)] p-3.5">
                                                <div className="mb-2 text-xs font-semibold text-[var(--mb-warn)]">
                                                    等你点发布（助手已完成上传填表，请核对后在创作者后台点击发布并登记）
                                                </div>
                                                <div className="flex flex-col">
                                                    {waitingItems.map((item) => (
                                                        <div key={`wait-${item.id}`} className="mkt-prow justify-between">
                                                            <div className="flex items-center gap-2.5">
                                                                <PlatformBadgeIcon platform={item.platform} size={22} />
                                                                <strong className="text-sm">{item.platformName}</strong>
                                                                <span className="text-xs text-[var(--mkt-muted)]">
                                                                    {item.stageDetail || "已填好文案与封面，等待人工点击发布"}
                                                                </span>
                                                            </div>
                                                            <div className="flex items-center gap-2">
                                                                <a
                                                                    href={item.creatorUploadUrl}
                                                                    target="_blank"
                                                                    rel="noreferrer"
                                                                    className="mkt-pill-btn is-subtle is-sm"
                                                                >
                                                                    <ExternalLink className="size-3.5" />
                                                                    打开上传页
                                                                </a>
                                                                <MarketingPillButton
                                                                    variant="accent"
                                                                    size="sm"
                                                                    onClick={() => {
                                                                        setVerifyTarget(item);
                                                                        setVerifyOutcome("published");
                                                                        setVerifyUrl(item.publishedUrl || "");
                                                                    }}
                                                                >
                                                                    <ShieldCheck className="size-3.5" />
                                                                    我已发布
                                                                </MarketingPillButton>
                                                            </div>
                                                        </div>
                                                    ))}
                                                </div>
                                            </div>
                                        ) : null}

                                        {/* 各平台明细表（麦田 episode.jpg 风格） */}
                                        <div className="rounded-2xl border border-[var(--mkt-border)] bg-[var(--mkt-panel)] px-4 py-2">
                                            <div className="mkt-table-wrap">
                                                <table className="mkt-table">
                                                    <thead>
                                                        <tr>
                                                            <th>平台</th>
                                                            <th>账号</th>
                                                            <th>状态</th>
                                                            <th>阶段 / 说明</th>
                                                            <th className="is-num">操作</th>
                                                        </tr>
                                                    </thead>
                                                    <tbody>
                                                        {task.items.map((item) => {
                                                            const stMeta = publishItemStatusMeta(item.status);
                                                            const canRetry = ["FAILED", "CANCELLED", "WAITING_LOGIN", "UNKNOWN"].includes(item.status);
                                                            const needsVerify =
                                                                item.status === "WAITING_CONFIRM" ||
                                                                item.status === "UNKNOWN" ||
                                                                item.status === "SUBMITTED";
                                                            return (
                                                                <tr key={item.id}>
                                                                    <td>
                                                                        <div className="inline-flex items-center gap-2.5 font-semibold">
                                                                            <PlatformBadgeIcon platform={item.platform} size={22} />
                                                                            <span>{item.platformName}</span>
                                                                        </div>
                                                                    </td>
                                                                    <td className="text-xs text-[var(--mkt-text-2)]">
                                                                        {item.accountNickname || item.snapshot?.accountNickname || "当前浏览器登录号"}
                                                                    </td>
                                                                    <td>
                                                                        <MarketingStatusChip tone={stMeta.tone} label={stMeta.label} />
                                                                    </td>
                                                                    <td className="max-w-[300px] truncate text-xs text-[var(--mkt-text-2)]">
                                                                        {item.errorMessage ? (
                                                                            <span className="text-[var(--mb-crit)]">
                                                                                {item.errorCode ? `[${item.errorCode}] ` : ""}
                                                                                {item.errorMessage}
                                                                            </span>
                                                                        ) : (
                                                                            item.stageDetail || item.assetTitle
                                                                        )}
                                                                    </td>
                                                                    <td className="is-num">
                                                                        <div className="inline-flex flex-wrap items-center justify-end gap-1.5">
                                                                            {item.publishedUrl ? (
                                                                                <>
                                                                                    <a
                                                                                        href={item.publishedUrl}
                                                                                        target="_blank"
                                                                                        rel="noreferrer"
                                                                                        className="mkt-pill-btn is-accent is-sm"
                                                                                    >
                                                                                        打开 ↗
                                                                                    </a>
                                                                                    <MarketingPillButton
                                                                                        variant="subtle"
                                                                                        size="sm"
                                                                                        onClick={() => void copyLink(item.id, item.publishedUrl!)}
                                                                                    >
                                                                                        {copiedId === item.id ? (
                                                                                            <Check className="size-3.5" />
                                                                                        ) : (
                                                                                            <Copy className="size-3.5" />
                                                                                        )}
                                                                                        {copiedId === item.id ? "已复制" : "复制链接"}
                                                                                    </MarketingPillButton>
                                                                                </>
                                                                            ) : null}

                                                                            {needsVerify ? (
                                                                                <MarketingPillButton
                                                                                    variant="accent"
                                                                                    size="sm"
                                                                                    onClick={() => {
                                                                                        setVerifyTarget(item);
                                                                                        setVerifyOutcome("published");
                                                                                        setVerifyUrl(item.publishedUrl || "");
                                                                                    }}
                                                                                >
                                                                                    <ShieldCheck className="size-3.5" />
                                                                                    核实
                                                                                </MarketingPillButton>
                                                                            ) : null}

                                                                            {canRetry ? (
                                                                                <MarketingPillButton
                                                                                    variant="subtle"
                                                                                    size="sm"
                                                                                    disabled={busyAction === `retry:${item.id}`}
                                                                                    onClick={() => void handleRetryItem(item)}
                                                                                >
                                                                                    <RotateCcw className="size-3.5" />
                                                                                    重试
                                                                                </MarketingPillButton>
                                                                            ) : null}

                                                                            <MarketingPillButton
                                                                                variant="subtle"
                                                                                size="sm"
                                                                                onClick={() => onEditRepublish(item)}
                                                                            >
                                                                                <Edit3 className="size-3.5" />
                                                                                重编发布
                                                                            </MarketingPillButton>
                                                                        </div>
                                                                    </td>
                                                                </tr>
                                                            );
                                                        })}
                                                    </tbody>
                                                </table>
                                            </div>
                                        </div>

                                        {/* 麦田单期页同款：当时发的文案快照折叠栏 */}
                                        {task.items.some((it) => it.snapshot?.title || it.snapshot?.description) ? (
                                            <div className="rounded-2xl border border-[var(--mkt-border)] bg-[var(--mkt-panel)] px-4 py-2">
                                                <div className="py-2 text-xs font-semibold text-[var(--mkt-muted)]">当时发的文案快照</div>
                                                {task.items.map((it) => {
                                                    if (!it.snapshot?.title && !it.snapshot?.description) return null;
                                                    return (
                                                        <details
                                                            key={`snap-${it.id}`}
                                                            className="border-t border-[var(--mkt-border)] py-2.5 text-xs"
                                                        >
                                                            <summary className="flex cursor-pointer list-none items-center gap-2.5">
                                                                <PlatformBadgeIcon platform={it.platform} size={20} />
                                                                <strong className="w-20 shrink-0">{it.platformName}</strong>
                                                                <span className="min-w-0 flex-1 truncate text-[var(--mkt-text-2)]">
                                                                    {it.snapshot.title || it.snapshot.description}
                                                                </span>
                                                                <span className="text-[var(--mkt-muted)]">展开</span>
                                                            </summary>
                                                            <div className="mt-2.5 rounded-xl bg-[var(--mkt-panel-2)] p-3 leading-relaxed text-[var(--mkt-text-2)]">
                                                                {it.snapshot.title ? (
                                                                    <div className="mb-1 font-semibold text-[var(--mkt-text)]">
                                                                        {it.snapshot.title}
                                                                    </div>
                                                                ) : null}
                                                                {it.snapshot.description ? (
                                                                    <div className="whitespace-pre-wrap">{it.snapshot.description}</div>
                                                                ) : null}
                                                                {it.snapshot.hashtags?.length ? (
                                                                    <div className="mt-2 text-[var(--mkt-accent-text)]">
                                                                        {it.snapshot.hashtags.map((h) => `#${h.replace(/^#/, "")}`).join("  ")}
                                                                    </div>
                                                                ) : null}
                                                            </div>
                                                        </details>
                                                    );
                                                })}
                                            </div>
                                        ) : null}
                                    </div>
                                ) : null}
                            </section>
                        );
                    })}
                </div>
            )}

            {/* 人工确认 / UNKNOWN 状态核实弹窗 */}
            {verifyTarget ? (
                <div className="mkt-modal-backdrop" role="dialog" aria-modal="true" aria-label="核实平台真实发布结果">
                    <div className="mkt-modal" style={{ maxWidth: 540 }}>
                        <div className="mkt-modal-head">
                            <h3>核实 {verifyTarget.platformName} 真实发布结果</h3>
                            <MarketingPillButton variant="ghost" size="sm" onClick={() => setVerifyTarget(null)}>
                                <X className="size-4" />
                            </MarketingPillButton>
                        </div>
                        <div className="mkt-modal-body flex flex-col gap-3.5">
                            <p className="m-0 text-xs text-[var(--mkt-text-2)]">
                                上传完成或填写完成不等于发布成功。请确认您已在{" "}
                                <a
                                    href={verifyTarget.creatorManageUrl || verifyTarget.creatorUploadUrl}
                                    target="_blank"
                                    rel="noreferrer"
                                    className="font-semibold text-[var(--mkt-accent-text)] underline"
                                >
                                    {verifyTarget.platformName} 创作者后台
                                </a>{" "}
                                完成最终提交或看到已发布作品后再登记状态：
                            </p>
                            <MarketingPillTabs
                                id="mkt-verify-outcome"
                                size="sm"
                                tone="accent"
                                value={verifyOutcome}
                                onChange={setVerifyOutcome}
                                items={[
                                    { key: "published", label: "确认已在平台成功发布" },
                                    { key: "failed", label: "确认未发布 / 发布失败" },
                                ]}
                            />
                            {verifyOutcome === "published" ? (
                                <>
                                    <div>
                                        <label className="mb-1 block text-xs text-[var(--mkt-text-2)]">
                                            平台作品链接（选填，便于回访与流量关联）
                                        </label>
                                        <input
                                            type="url"
                                            className="mkt-input"
                                            placeholder="https://..."
                                            value={verifyUrl}
                                            onChange={(e) => setVerifyUrl(e.target.value)}
                                        />
                                    </div>
                                    <div>
                                        <label className="mb-1 block text-xs text-[var(--mkt-text-2)]">平台作品 ID（选填）</label>
                                        <input
                                            type="text"
                                            className="mkt-input"
                                            placeholder="作品编号"
                                            value={verifyPostId}
                                            onChange={(e) => setVerifyPostId(e.target.value)}
                                        />
                                    </div>
                                </>
                            ) : (
                                <div>
                                    <label className="mb-1 block text-xs text-[var(--mkt-text-2)]">失败原因备注</label>
                                    <input
                                        type="text"
                                        className="mkt-input"
                                        placeholder="例如：平台提示封面需重新裁剪"
                                        value={verifyNote}
                                        onChange={(e) => setVerifyNote(e.target.value)}
                                    />
                                </div>
                            )}
                        </div>
                        <div className="mkt-modal-foot">
                            <MarketingPillButton variant="subtle" onClick={() => setVerifyTarget(null)}>
                                取消
                            </MarketingPillButton>
                            <MarketingPillButton variant="primary" size="sm" onClick={() => void handleVerifySubmit()}>
                                保存核实结果
                            </MarketingPillButton>
                        </div>
                    </div>
                </div>
            ) : null}

            {/* UNKNOWN 防重复发帖确认弹窗 */}
            {unknownRetryTarget ? (
                <div className="mkt-modal-backdrop" role="dialog" aria-modal="true" aria-label="重试前防重复发布核实">
                    <div className="mkt-modal" style={{ maxWidth: 500 }}>
                        <div className="mkt-modal-head">
                            <h3>防止重复发帖安全确认</h3>
                            <MarketingPillButton variant="ghost" size="sm" onClick={() => setUnknownRetryTarget(null)}>
                                <X className="size-4" />
                            </MarketingPillButton>
                        </div>
                        <div className="mkt-modal-body flex flex-col gap-3 text-xs">
                            <p className="m-0 text-[var(--mkt-text-2)]">
                                该 {unknownRetryTarget.platformName} 子任务处于 <code>UNKNOWN（结果待核实）</code> 状态，意味着视频可能已经上传但回传结果时连接中断。直接重试有可能导致同一视频重复发布！
                            </p>
                            <a
                                href={unknownRetryTarget.creatorManageUrl || unknownRetryTarget.creatorUploadUrl}
                                target="_blank"
                                rel="noreferrer"
                                className="mkt-pill-btn is-subtle is-sm w-fit"
                            >
                                <ExternalLink className="size-3.5" />
                                打开 {unknownRetryTarget.platformName} 作品管理核实
                            </a>
                            <label className="mt-1 flex items-center gap-2 font-medium text-[var(--mkt-text)]">
                                <input
                                    type="checkbox"
                                    checked={unknownConfirmedSafe}
                                    onChange={(e) => setUnknownConfirmedSafe(e.target.checked)}
                                    className="accent-[var(--mkt-accent)]"
                                />
                                我已核实该平台后台未产生此视频作品，确认重新执行上传
                            </label>
                        </div>
                        <div className="mkt-modal-foot">
                            <MarketingPillButton variant="subtle" onClick={() => setUnknownRetryTarget(null)}>
                                取消
                            </MarketingPillButton>
                            <MarketingPillButton
                                variant="primary"
                                size="sm"
                                disabled={!unknownConfirmedSafe}
                                onClick={() => void handleRetryItem(unknownRetryTarget, true)}
                            >
                                确认安全重试
                            </MarketingPillButton>
                        </div>
                    </div>
                </div>
            ) : null}

            {/* 过程审计日志弹窗 */}
            {logTask ? (
                <div className="mkt-modal-backdrop" role="dialog" aria-modal="true" aria-label="发布任务过程记录">
                    <div className="mkt-modal" style={{ maxWidth: 680 }}>
                        <div className="mkt-modal-head">
                            <h3>过程记录 · {logTask.title}</h3>
                            <MarketingPillButton variant="ghost" size="sm" onClick={() => setLogTask(null)}>
                                <X className="size-4" />
                            </MarketingPillButton>
                        </div>
                        <div className="mkt-modal-body flex flex-col gap-2 text-xs">
                            {!logTask.logs?.length ? (
                                <div className="py-8 text-center text-[var(--mkt-muted)]">暂无过程记录</div>
                            ) : (
                                logTask.logs.map((log) => (
                                    <div key={log.id} className="mkt-subcard flex flex-col gap-1">
                                        <div className="flex flex-wrap items-center justify-between gap-2">
                                            <div className="flex items-center gap-2">
                                                {log.platform ? <PlatformBadgeIcon platform={log.platform} size={16} /> : null}
                                                <strong className="text-[var(--mkt-text)]">{log.action}</strong>
                                                {log.fromStatus || log.toStatus ? (
                                                    <span className="text-[var(--mkt-muted)]">
                                                        {log.fromStatus || "INIT"} → {log.toStatus}
                                                    </span>
                                                ) : null}
                                            </div>
                                            <span className="text-[11px] text-[var(--mkt-muted)]">
                                                {new Date(log.createdAt).toLocaleString("zh-CN")} · {log.actorType}
                                            </span>
                                        </div>
                                        <div className="text-[var(--mkt-text-2)]">{log.message}</div>
                                    </div>
                                ))
                            )}
                        </div>
                        <div className="mkt-modal-foot">
                            <MarketingPillButton variant="subtle" onClick={() => setLogTask(null)}>
                                关闭
                            </MarketingPillButton>
                        </div>
                    </div>
                </div>
            ) : null}
        </div>
    );
}
