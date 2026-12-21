import { Button, Dropdown, Input } from "antd";
import { motion, useReducedMotion } from "motion/react";
import { AlertTriangle, CheckCircle2, CircleStop, Clapperboard, Download, Eye, Megaphone, MoreHorizontal, Pencil, Play, RefreshCw, ShieldAlert, Trash2, Upload } from "lucide-react";
import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { useNavigate } from "react-router";

import { AntTooltip as Tooltip } from "@/components/ui/base/tooltip/ant-tooltip";
import { openMarketingPublish } from "@/lib/marketing-navigation";
import { AppModal } from "@/components/ui/product/app-modal";
import { PublishVideoDialog } from "@/pages/ecommerce/video/publish-video-dialog";
import { ReplicationOutputReview } from "@/pages/ecommerce/video/replication-output-review";
import type { EcommerceVideoState } from "@/pages/ecommerce/video/use-ecommerce-video";
import { VideoGeneratingCard } from "@/pages/ecommerce/video/video-generating";
import { ShopOrb } from "@/pages/shop/shop-thinking";
import { resourceFileUrl } from "@/services/api/resources";
import type { VideoReplicationProject } from "@/services/api/video-replication";
import { downloadBrowserMedia, resolveBrowserMediaDownloadHref } from "@/services/browser-download";
import {
    canCancelVideoGeneration,
    formatDurationMs,
    formatDurationSeconds,
    isReplacement,
    isVideoGenerationStopped,
    isWorkDownloadable,
    resolveProjectAspect,
    resolveProjectOutput,
    resolveProjectReferenceVideo,
    resolveWorkCategory,
    resolveWorkFailureReason,
    resolveWorkStatus,
    SEGMENT_FAILURE_REASONS,
    WORK_CATEGORY_META,
    workKindLabel,
    type WorkCategoryKey,
    type WorkFilterKey,
    type WorkRatioFilterKey,
} from "../components/video-work-helpers";

function SegmentRetryModal({ failure, onRetry, onClose }: { failure: NonNullable<NonNullable<VideoReplicationProject["viralRecovery"]>["failure"]>; onRetry: (prompt: string) => Promise<void>; onClose: () => void }) {
    const [prompt, setPrompt] = useState(failure.prompt);
    const [submitting, setSubmitting] = useState(false);
    const [error, setError] = useState("");
    const needsEdit = failure.reason === "portrait" || failure.reason === "review" || failure.reason.endsWith("_review");

    const submit = async () => {
        if (submitting) return;
        setSubmitting(true);
        setError("");
        try {
            await onRetry(prompt.trim());
            onClose();
        } catch {
            setError("本段暂未开始生成，请稍后重试。");
        } finally {
            setSubmitting(false);
        }
    };

    return (
        <AppModal
            open
            title={`编辑并重试第 ${failure.number} 段`}
            onCancel={onClose}
            onOk={() => void submit()}
            okText="确认重试"
            cancelText="取消"
            confirmLoading={submitting}
            okButtonProps={{ disabled: !prompt.trim() || (needsEdit && prompt.trim() === failure.prompt.trim()) }}
        >
            <div style={{ display: "flex", flexDirection: "column", gap: 10 }}>
                <p style={{ margin: 0, fontSize: 13 }}>{SEGMENT_FAILURE_REASONS[failure.reason] || SEGMENT_FAILURE_REASONS.unknown}</p>
                <Input.TextArea value={prompt} autoSize={{ minRows: 4, maxRows: 8 }} disabled={submitting} onChange={(event) => setPrompt(event.target.value)} />
                {error ? (
                    <p role="alert" style={{ margin: 0, color: "#ef4444", fontSize: 12.5 }}>
                        {error}
                    </p>
                ) : null}
            </div>
        </AppModal>
    );
}

function LazyVideoPoster({ src, fallbackDuration, onOpen }: { src: string; fallbackDuration?: string; onOpen: () => void }) {
    const ref = useRef<HTMLButtonElement>(null);
    const [visible, setVisible] = useState(false);
    const [duration, setDuration] = useState(fallbackDuration || "");

    useEffect(() => {
        const node = ref.current;
        if (visible || !node) return;
        if (typeof IntersectionObserver === "undefined") {
            setVisible(true);
            return;
        }
        const observer = new IntersectionObserver(
            (entries) => {
                if (entries.some((entry) => entry.isIntersecting)) {
                    setVisible(true);
                    observer.disconnect();
                }
            },
            { rootMargin: "220px 0px" },
        );
        observer.observe(node);
        return () => observer.disconnect();
    }, [visible]);

    return (
        <button ref={ref} type="button" className="swb-work-poster-btn" aria-label="播放与查看详情" onClick={onOpen}>
            {visible ? (
                <video
                    src={`${src}#t=0.1`}
                    preload="metadata"
                    muted
                    playsInline
                    onLoadedMetadata={(event) => {
                        const d = formatDurationSeconds(event.currentTarget.duration);
                        if (d) setDuration(d);
                    }}
                />
            ) : null}
            <span className="swb-work-play-badge">
                <Play className="size-5" fill="currentColor" />
            </span>
            {duration ? <span className="swb-work-duration">{duration}</span> : null}
        </button>
    );
}

function VideoWorkCard({
    project,
    state,
    onOpenDetail,
    onEditProject,
}: {
    project: VideoReplicationProject;
    state: EcommerceVideoState;
    onOpenDetail: (project: VideoReplicationProject) => void;
    onEditProject: (project: VideoReplicationProject) => void;
}) {
    const navigate = useNavigate();
    const reduced = useReducedMotion();
    const status = resolveWorkStatus(project);
    const output = resolveProjectOutput(project);
    const referenceVideo = resolveProjectReferenceVideo(project);
    const { cssAspect, ratioText, isLandscape } = resolveProjectAspect(project);
    const workCategory = resolveWorkCategory(project);
    const categoryMeta = WORK_CATEGORY_META[workCategory];
    const isActive = status === "running" || status === "queued";
    const downloadable = isWorkDownloadable(project) && Boolean(output?.resourceId);
    const [downloading, setDownloading] = useState(false);
    const [publishing, setPublishing] = useState(false);
    const [reviewOpen, setReviewOpen] = useState(false);
    const [retryOpen, setRetryOpen] = useState(false);
    const [cancelOpen, setCancelOpen] = useState(false);
    const [canceling, setCanceling] = useState(false);
    const [quickRecovering, setQuickRecovering] = useState(false);

    const segmentFailure = status === "failed" ? project.viralRecovery?.failure : undefined;
    const canCancel = canCancelVideoGeneration(project);
    const creativeCheck = output?.quality?.creative;
    const videoFile = output
        ? {
              storageKey: `resource:${output.resourceId}`,
              fileName: `${(project.title || "视频作品").replace(/[\\/:*?"<>|]/g, "-")}.mp4`,
          }
        : null;

    const handleDownload = async () => {
        if (!downloadable || !videoFile || downloading) return;
        setDownloading(true);
        try {
            await downloadBrowserMedia(videoFile);
        } finally {
            setDownloading(false);
        }
    };

    const confirmCancel = async () => {
        if (canceling) return;
        setCanceling(true);
        try {
            await state.cancel(project);
            setCancelOpen(false);
        } finally {
            setCanceling(false);
        }
    };

    const handleQuickRecoverSegment = async () => {
        if (!segmentFailure || quickRecovering) return;
        setQuickRecovering(true);
        try {
            await state.retrySegment(project, segmentFailure.prompt);
        } finally {
            setQuickRecovering(false);
        }
    };

    return (
        <>
            <motion.article
                initial={reduced ? false : { opacity: 0, y: 6 }}
                animate={{ opacity: 1, y: 0 }}
                transition={{ duration: 0.16, ease: [0.22, 1, 0.36, 1] }}
                className="swb-work-card"
                data-status={status}
                data-landscape={isLandscape || undefined}
            >
                <div className="swb-work-media" style={{ aspectRatio: cssAspect }}>
                    {status === "done" && output?.resourceId ? (
                        <>
                            <LazyVideoPoster src={resourceFileUrl(output.resourceId)} fallbackDuration={formatDurationMs(output.durationMs)} onOpen={() => onOpenDetail(project)} />
                            {creativeCheck?.status === "deviated" ? (
                                <span
                                    className="swb-work-check-tag"
                                    data-status="deviated"
                                    style={{
                                        color: "var(--swb-warn)",
                                        borderColor: "color-mix(in srgb, var(--swb-warn) 45%, transparent)",
                                    }}
                                >
                                    <ShieldAlert className="size-3" />
                                    <span>{creativeCheck.hasCritical ? "商品/背景偏差" : "需核对修正"}</span>
                                </span>
                            ) : (
                                <span className="swb-work-check-tag" data-status="passed">
                                    <CheckCircle2 className="size-3" />
                                    <span>生成成功</span>
                                </span>
                            )}
                        </>
                    ) : isActive ? (
                        /* 图11：保留原版 ShopOrb + 三段流光生成动画 */
                        <div className="swb-work-orig-gen">
                            <VideoGeneratingCard project={project} />
                            {canCancel ? (
                                <Tooltip title="停止后续片段生成">
                                    <button type="button" className="swb-work-stop-btn" onClick={() => setCancelOpen(true)}>
                                        <CircleStop className="size-3.5" />
                                        <span>停止</span>
                                    </button>
                                </Tooltip>
                            ) : null}
                        </div>
                    ) : (
                        <div className="swb-work-failed" role="alert">
                            <AlertTriangle className="size-5" style={{ color: "var(--swb-danger)" }} />
                            <strong style={{ fontSize: 13.5, color: "var(--swb-text)" }}>{isVideoGenerationStopped(project) ? "已停止生成" : segmentFailure ? `第 ${segmentFailure.number} 段未完成` : "本次生成未完成"}</strong>
                            <p>{resolveWorkFailureReason(project)}</p>
                            <div className="swb-work-failed-actions">
                                {segmentFailure ? (
                                    <>
                                        {segmentFailure.reason === "upstream_result_missing" ? (
                                            <button type="button" className="swb-btn is-active" style={{ height: 30, fontSize: 12 }} disabled={quickRecovering} onClick={() => void handleQuickRecoverSegment()}>
                                                <RefreshCw className={quickRecovering ? "size-3.5 animate-spin" : "size-3.5"} />
                                                <span>{quickRecovering ? "正在找回…" : "找回并继续"}</span>
                                            </button>
                                        ) : null}
                                        <button
                                            type="button"
                                            className={segmentFailure.reason === "upstream_result_missing" ? "swb-btn" : "swb-btn is-active"}
                                            style={{ height: 30, fontSize: 12 }}
                                            disabled={quickRecovering}
                                            onClick={() => setRetryOpen(true)}
                                        >
                                            <RefreshCw className="size-3.5" />
                                            <span>编辑重试</span>
                                        </button>
                                    </>
                                ) : (
                                    <>
                                        <Tooltip title="使用原素材与提示词直接重新提交任务">
                                            <button type="button" className="swb-btn" style={{ height: 30, fontSize: 12 }} onClick={() => void state.regenerate(project)}>
                                                <RefreshCw className="size-3.5" />
                                                <span>再次生成</span>
                                            </button>
                                        </Tooltip>
                                        <Tooltip title="将原素材与提示词回填至上方输入框修改后生成">
                                            <button type="button" className="swb-btn" style={{ height: 30, fontSize: 12 }} onClick={() => onEditProject(project)}>
                                                <Pencil className="size-3.5" />
                                                <span>回填修改</span>
                                            </button>
                                        </Tooltip>
                                    </>
                                )}
                            </div>
                        </div>
                    )}
                </div>

                <footer className="swb-work-foot">
                    <div className="swb-work-title-group">
                        <Tooltip title="点击查看成片与完整创作参数">
                            <button type="button" className="swb-work-title-btn" onClick={() => onOpenDetail(project)}>
                                {project.title || workKindLabel(project)}
                            </button>
                        </Tooltip>
                        <div className="swb-work-meta-tags">
                            <span className="swb-work-cat-badge" data-cat={workCategory}>
                                {categoryMeta.label}
                            </span>
                            <span className="swb-work-ratio-badge" data-douyin={ratioText === "9:16" || undefined}>
                                {ratioText === "9:16" ? "9:16 竖屏" : ratioText}
                            </span>
                        </div>
                    </div>

                    <div className="swb-work-actions">
                        {status === "done" && output?.resourceId ? (
                            <Tooltip title="多平台发布（携带视频与商品脚本进入营销工作台）">
                                <button
                                    type="button"
                                    className="swb-icon-btn"
                                    aria-label="多平台发布"
                                    onClick={() => openMarketingPublish(navigate, [output.id ? `vr:${output.id}` : `res:${output.resourceId}`], { productName: project.title, prompt: project.prompt })}
                                >
                                    <Megaphone className="size-4" />
                                </button>
                            </Tooltip>
                        ) : null}
                        {downloadable && videoFile ? (
                            <Tooltip title="下载高清 MP4 成片">
                                <button type="button" className="swb-icon-btn" aria-label="下载视频" disabled={downloading} onMouseEnter={() => void resolveBrowserMediaDownloadHref(videoFile).catch(() => undefined)} onClick={() => void handleDownload()}>
                                    <Download className="size-4" />
                                </button>
                            </Tooltip>
                        ) : null}

                        <Dropdown
                            trigger={["click"]}
                            placement="bottomRight"
                            overlayStyle={{ zIndex: 1350 }}
                            menu={{
                                items: [
                                    { key: "detail", label: "查看详情", icon: <Eye className="size-3.5" /> },
                                    { key: "edit", label: "回填至输入框", icon: <Pencil className="size-3.5" /> },
                                    ...(segmentFailure
                                        ? [{ key: "retry-seg", label: `重试第 ${segmentFailure.number} 段`, icon: <RefreshCw className="size-3.5" /> }]
                                        : [{ key: "regenerate", label: "再次生成", icon: <RefreshCw className="size-3.5" />, disabled: isActive }]),
                                    ...(status === "done" && output
                                        ? [
                                              { key: "marketing-publish", label: "多平台发布", icon: <Megaphone className="size-3.5" /> },
                                              { key: "publish", label: "发布作品", icon: <Upload className="size-3.5" /> },
                                          ]
                                        : []),
                                    ...(output && (creativeCheck || isReplacement(project)) ? [{ key: "verify", label: "查看成片核对", icon: <CheckCircle2 className="size-3.5" /> }] : []),
                                    { type: "divider" as const },
                                    { key: "delete", label: "删除", icon: <Trash2 className="size-3.5" />, danger: true, disabled: isActive },
                                ],
                                onClick: ({ key }) => {
                                    if (key === "detail") onOpenDetail(project);
                                    else if (key === "edit") onEditProject(project);
                                    else if (key === "retry-seg") setRetryOpen(true);
                                    else if (key === "regenerate") void state.regenerate(project);
                                    else if (key === "marketing-publish" && output) openMarketingPublish(navigate, [output.id ? `vr:${output.id}` : `res:${output.resourceId}`], { productName: project.title, prompt: project.prompt });
                                    else if (key === "publish") setPublishing(true);
                                    else if (key === "verify") {
                                        if (isReplacement(project)) setReviewOpen(true);
                                        else onOpenDetail(project);
                                    } else if (key === "delete") state.remove(project);
                                },
                            }}
                        >
                            <button type="button" className="swb-icon-btn" aria-label="更多作品操作">
                                <MoreHorizontal className="size-4" />
                            </button>
                        </Dropdown>
                    </div>
                </footer>
            </motion.article>

            {retryOpen && segmentFailure ? <SegmentRetryModal failure={segmentFailure} onRetry={(prompt) => state.retrySegment(project, prompt)} onClose={() => setRetryOpen(false)} /> : null}

            {reviewOpen && output ? (
                <ReplicationOutputReview
                    key={output.resourceId}
                    project={project}
                    output={output}
                    onEditPart={async (part) => {
                        if (await state.edit(project, part)) setReviewOpen(false);
                    }}
                    onClose={() => setReviewOpen(false)}
                />
            ) : null}

            {publishing && output && status === "done" ? (
                <PublishVideoDialog
                    source={{
                        resourceId: output.resourceId,
                        title: project.title,
                        model: project.parameters.modelLabel || project.parameters.model,
                        prompt: project.prompt,
                        references: project.assets.filter((asset) => asset.category.endsWith("_image")).map((asset) => asset.resourceId),
                        referenceVideoId: referenceVideo?.resourceId,
                        referenceCategories: project.assets.filter((asset) => asset.category.endsWith("_image")).map((asset) => asset.category),
                        replaceMode: project.parameters.replaceMode,
                    }}
                    onClose={() => setPublishing(false)}
                />
            ) : null}

            {cancelOpen ? (
                <AppModal open title="停止本次视频生成？" onCancel={() => setCancelOpen(false)} footer={null} centered width={440}>
                    <div style={{ display: "flex", flexDirection: "column", gap: 12 }}>
                        <p style={{ margin: 0, fontSize: 13.5 }}>停止后续片段的自动提交，并尝试取消尚未执行的任务；已生成完成的片段会保留。</p>
                        <div style={{ display: "flex", justifyContent: "flex-end", gap: 8 }}>
                            <Button onClick={() => setCancelOpen(false)} disabled={canceling}>
                                继续生成
                            </Button>
                            <Button type="primary" danger loading={canceling} onClick={() => void confirmCancel()}>
                                确认停止
                            </Button>
                        </div>
                    </div>
                </AppModal>
            ) : null}
        </>
    );
}

export function VideoWorksSection({
    state,
    directPendingStage,
    headerLeft,
    onOpenDetail,
    onEditProject,
}: {
    state: EcommerceVideoState;
    directPendingStage?: string;
    directPendingImage?: string;
    headerLeft?: ReactNode;
    onSwitchToTemplates?: () => void;
    onOpenDetail: (project: VideoReplicationProject) => void;
    onEditProject: (project: VideoReplicationProject) => void;
}) {
    const navigate = useNavigate();
    const reduced = useReducedMotion();
    const [filter, setFilter] = useState<WorkFilterKey>("all");
    const [categoryFilter, setCategoryFilter] = useState<WorkCategoryKey>("all");
    const [ratioFilter, setRatioFilter] = useState<WorkRatioFilterKey>("all");

    const counts = useMemo(() => {
        const map: Record<WorkFilterKey, number> = { all: state.projects.length, queued: 0, running: 0, done: 0, failed: 0 };
        for (const proj of state.projects) {
            map[resolveWorkStatus(proj)] += 1;
        }
        return map;
    }, [state.projects]);

    const categoryCounts = useMemo(() => {
        const map: Record<WorkCategoryKey, number> = { all: state.projects.length, "alien-science": 0, drama: 0, "pain-test": 0, "seed-spoken": 0, other: 0 };
        for (const proj of state.projects) {
            map[resolveWorkCategory(proj)] += 1;
        }
        return map;
    }, [state.projects]);

    const visibleProjects = useMemo(
        () =>
            state.projects.filter((proj) => {
                if (filter !== "all" && resolveWorkStatus(proj) !== filter) return false;
                if (categoryFilter !== "all" && resolveWorkCategory(proj) !== categoryFilter) return false;
                if (ratioFilter !== "all" && resolveProjectAspect(proj).ratioText !== ratioFilter) return false;
                return true;
            }),
        [state.projects, filter, categoryFilter, ratioFilter],
    );

    const hasExtraFilter = filter !== "all" || categoryFilter !== "all" || ratioFilter !== "all";

    const categoryTabs: ReadonlyArray<{ key: WorkCategoryKey; label: string; count: number; tip: string }> = [
        { key: "all", label: "全部分类", count: categoryCounts.all, tip: "显示全部带货与创作分类的作品" },
        { key: "alien-science", label: WORK_CATEGORY_META["alien-science"].label, count: categoryCounts["alien-science"], tip: WORK_CATEGORY_META["alien-science"].tip },
        { key: "drama", label: WORK_CATEGORY_META.drama.label, count: categoryCounts.drama, tip: WORK_CATEGORY_META.drama.tip },
        { key: "pain-test", label: WORK_CATEGORY_META["pain-test"].label, count: categoryCounts["pain-test"], tip: WORK_CATEGORY_META["pain-test"].tip },
        { key: "seed-spoken", label: WORK_CATEGORY_META["seed-spoken"].label, count: categoryCounts["seed-spoken"], tip: WORK_CATEGORY_META["seed-spoken"].tip },
        ...(categoryCounts.other > 0 ? [{ key: "other" as const, label: WORK_CATEGORY_META.other.label, count: categoryCounts.other, tip: WORK_CATEGORY_META.other.tip }] : []),
    ];

    const ratioTabs: ReadonlyArray<{ key: WorkRatioFilterKey; label: string }> = [
        { key: "all", label: "全部画幅" },
        { key: "9:16", label: "9:16 抖音竖屏" },
        { key: "16:9", label: "16:9 横屏" },
    ];

    const filterTabs: ReadonlyArray<{ key: WorkFilterKey; label: string; count: number; tip: string }> = [
        { key: "all", label: "全部", count: counts.all, tip: "查看所有生成的视频作品" },
        { key: "queued", label: "排队中", count: counts.queued, tip: "筛选正在准备排队的任务" },
        { key: "running", label: "生成中", count: counts.running, tip: "筛选正在渲染出片的任务" },
        { key: "done", label: "生成成功", count: counts.done, tip: "筛选已成功生成的成片" },
        { key: "failed", label: "未完成", count: counts.failed, tip: "筛选未完成的任务，可回填或重试" },
    ];

    return (
        <section className="swb-works-section" aria-label="生成作品">
            <div className="swb-section-head">
                <div className="swb-section-head-left">{headerLeft || <h2 className="swb-section-title">生成作品</h2>}</div>

                <div className="swb-status-filters" role="tablist" aria-label="任务状态筛选">
                    {filterTabs.map((tab) => {
                        const active = filter === tab.key;
                        return (
                            <Tooltip key={tab.key} title={tab.tip} mouseEnterDelay={0.35}>
                                <button type="button" role="tab" aria-selected={active} className="swb-filter-pill-btn" data-active={active || undefined} onClick={() => setFilter(tab.key)}>
                                    {active ? <motion.span layoutId="works-status-filter-pill" className="swb-filter-pill-bg" transition={reduced ? { duration: 0 } : { type: "spring", stiffness: 520, damping: 36 }} /> : null}
                                    <span className="swb-filter-pill-text">
                                        {tab.label}
                                        {tab.key !== "all" && tab.count > 0 ? ` (${tab.count})` : ""}
                                    </span>
                                </button>
                            </Tooltip>
                        );
                    })}
                </div>
            </div>

            {state.projects.length > 0 ? (
                <div className="swb-works-subfilters">
                    <div className="swb-works-cat-list" role="tablist" aria-label="作品带货分类">
                        {categoryTabs.map((tab) => {
                            const active = categoryFilter === tab.key;
                            return (
                                <Tooltip key={tab.key} title={tab.tip} mouseEnterDelay={0.35}>
                                    <button type="button" role="tab" aria-selected={active} className="swb-cat-pill" data-active={active || undefined} onClick={() => setCategoryFilter(tab.key)}>
                                        {tab.label}
                                        {tab.key !== "all" ? ` ${tab.count}` : ""}
                                    </button>
                                </Tooltip>
                            );
                        })}
                    </div>
                    <div className="swb-works-ratio-list" role="tablist" aria-label="画幅比例筛选">
                        {ratioTabs.map((tab) => {
                            const active = ratioFilter === tab.key;
                            return (
                                <button key={tab.key} type="button" role="tab" aria-selected={active} className="swb-cat-pill is-ratio" data-active={active || undefined} onClick={() => setRatioFilter(tab.key)}>
                                    {tab.label}
                                </button>
                            );
                        })}
                    </div>
                </div>
            ) : null}

            {state.loadingProjects && !state.projects.length && !directPendingStage ? (
                <div className="swb-empty-state" role="status">
                    <strong>正在读取作品记录…</strong>
                </div>
            ) : visibleProjects.length > 0 || (directPendingStage && (filter === "all" || filter === "running" || filter === "queued")) ? (
                <div className="swb-works-grid">
                    {directPendingStage && (filter === "all" || filter === "running" || filter === "queued") ? (
                        <article className="swb-work-card" data-status="running">
                            <div className="swb-work-media" style={{ aspectRatio: state.ratio ? state.ratio.replace(":", " / ") : "9 / 16" }}>
                                <div className="ecv-gen" data-step={0} aria-busy="true">
                                    <span className="ecv-gen-surface" aria-hidden="true">
                                        <i />
                                        <i />
                                        <i />
                                    </span>
                                    <span className="ecv-gen-body">
                                        <ShopOrb size={44} />
                                        <span className="ecv-gen-reel" aria-hidden="true">
                                            <span />
                                            <span />
                                            <span />
                                        </span>
                                        <span className="ecv-gen-title" role="status">
                                            {directPendingStage}
                                        </span>
                                        <span className="ecv-gen-hint">正在分析商品素材并提交生成队列</span>
                                    </span>
                                </div>
                            </div>
                            <footer className="swb-work-foot">
                                <span className="swb-work-title-btn">新视频任务创建中…</span>
                            </footer>
                        </article>
                    ) : null}

                    {visibleProjects.map((project) => (
                        <VideoWorkCard key={project.parameters.submissionId || project.id} project={project} state={state} onOpenDetail={onOpenDetail} onEditProject={onEditProject} />
                    ))}
                </div>
            ) : (
                <div className="swb-empty-state" role="status">
                    <Clapperboard className="size-7" />
                    <strong>{!hasExtraFilter ? "还没有生成的视频作品" : "当前筛选条件下没有作品"}</strong>
                    <span>{!hasExtraFilter ? "在上方输入框上传商品图并输入构想，生成的视频将实时呈现在这里" : "可以重置分类、画幅或状态筛选查看全部作品"}</span>
                    {hasExtraFilter ? (
                        <button
                            type="button"
                            className="swb-btn"
                            style={{ marginTop: 6, height: 30, fontSize: 12 }}
                            onClick={() => {
                                setFilter("all");
                                setCategoryFilter("all");
                                setRatioFilter("all");
                            }}
                        >
                            清除筛选
                        </button>
                    ) : null}
                </div>
            )}
        </section>
    );
}
