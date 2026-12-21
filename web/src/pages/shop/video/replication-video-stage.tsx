import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { AlertCircle, CheckCircle2, CircleStop, ClipboardPaste, Columns2, FolderOpen, Link2, LoaderCircle, Maximize2, Megaphone, Pause, Play, Scissors, SquareDashedMousePointer, Trash2, Upload, Volume2, VolumeX } from "lucide-react";
import { memo, useCallback, useEffect, useRef, useState, type DragEvent } from "react";
import { useNavigate } from "react-router";

import { AntTooltip as Tooltip } from "@/components/ui/base/tooltip/ant-tooltip";
import { openMarketingPublish } from "@/lib/marketing-navigation";
import type { EcommerceVideoState } from "@/pages/ecommerce/video/use-ecommerce-video";
import { VideoGeneratingCard } from "@/pages/ecommerce/video/video-generating";
import { resourceFileUrl } from "@/services/api/resources";
import type { VideoReplicationProject } from "@/services/api/video-replication";
import { canCancelVideoGeneration, formatDurationMs, formatDurationSeconds, resolveProjectOutput, resolveProjectReferenceVideo, resolveWorkFailureReason, resolveWorkStageText, resolveWorkStatus, workKindLabel } from "../components/video-work-helpers";
import { ReplicationComparePlayer } from "./replication-compare-player";

export type ReplicationStageTab = "source" | "result" | "compare";

const ManagedSinglePlayer = memo(function ManagedSinglePlayer({
    src,
    ariaLabel,
    intrinsicWidth,
    intrinsicHeight,
    onLoadedMeta,
    overlay,
}: {
    src: string;
    ariaLabel: string;
    intrinsicWidth?: number;
    intrinsicHeight?: number;
    onLoadedMeta?: (meta: { durationMs: number; width: number; height: number }) => void;
    overlay?: React.ReactNode;
}) {
    const boxRef = useRef<HTMLDivElement>(null);
    const viewportRef = useRef<HTMLDivElement>(null);
    const videoRef = useRef<HTMLVideoElement>(null);
    const lastTimeRef = useRef(0);
    const [playing, setPlaying] = useState(false);
    const [muted, setMuted] = useState(false);
    const [currentTime, setCurrentTime] = useState(0);
    const [duration, setDuration] = useState(0);
    const [dims, setDims] = useState({ width: intrinsicWidth || 0, height: intrinsicHeight || 0 });
    const [vpSize, setVpSize] = useState({ width: 0, height: 0 });

    useEffect(() => {
        setPlaying(false);
        lastTimeRef.current = 0;
        setCurrentTime(0);
        setDuration(0);
        if (!intrinsicWidth || !intrinsicHeight) {
            setDims({ width: 0, height: 0 });
        }
    }, [src, intrinsicWidth, intrinsicHeight]);

    useEffect(() => {
        if (intrinsicWidth && intrinsicHeight) {
            setDims({ width: intrinsicWidth, height: intrinsicHeight });
        }
    }, [intrinsicWidth, intrinsicHeight]);

    useEffect(() => {
        const el = viewportRef.current;
        if (!el) return;
        const measure = () => {
            const rect = el.getBoundingClientRect();
            const w = Math.round(rect.width || el.clientWidth || 0);
            const h = Math.round(rect.height || el.clientHeight || 0);
            setVpSize((prev) => (prev.width === w && prev.height === h ? prev : { width: w, height: h }));
        };
        measure();
        if (typeof ResizeObserver === "undefined") return;
        const ro = new ResizeObserver(measure);
        ro.observe(el);
        return () => ro.disconnect();
    }, [src]);

    useEffect(() => {
        return () => {
            videoRef.current?.pause();
        };
    }, []);

    const togglePlay = useCallback(() => {
        const el = videoRef.current;
        if (!el) return;
        if (el.paused) {
            void el.play();
        } else {
            el.pause();
        }
    }, []);

    const toggleMute = useCallback(() => {
        const el = videoRef.current;
        if (!el) return;
        el.muted = !el.muted;
        setMuted(el.muted);
    }, []);

    const requestFs = useCallback(async () => {
        const el = boxRef.current;
        if (!el) return;
        try {
            if (document.fullscreenElement === el) await document.exitFullscreen();
            else await el.requestFullscreen();
        } catch {
            // 浏览器限制时忽略
        }
    }, []);

    const fittedFrameStyle: React.CSSProperties = (() => {
        if (vpSize.width > 0 && vpSize.height > 0 && dims.width > 0 && dims.height > 0) {
            const aspect = dims.width / dims.height;
            const fitH = Math.min(vpSize.height, vpSize.width / aspect);
            const fitW = fitH * aspect;
            return {
                width: `${Math.max(1, Math.round(fitW))}px`,
                height: `${Math.max(1, Math.round(fitH))}px`,
            };
        }
        return { width: "100%", height: "100%" };
    })();

    return (
        <div ref={boxRef} className="swb-player-box">
            <div ref={viewportRef} className="swb-player-viewport" onClick={togglePlay} style={{ cursor: "pointer" }}>
                <div className="swb-player-frame" style={fittedFrameStyle}>
                    <video
                        ref={videoRef}
                        src={src}
                        muted={muted}
                        playsInline
                        preload="metadata"
                        aria-label={ariaLabel}
                        onPlay={() => setPlaying(true)}
                        onPause={() => setPlaying(false)}
                        onEnded={() => setPlaying(false)}
                        onTimeUpdate={(event) => {
                            const next = event.currentTarget.currentTime;
                            if (Math.round(next * 10) === Math.round(lastTimeRef.current * 10)) return;
                            lastTimeRef.current = next;
                            setCurrentTime(next);
                        }}
                        onLoadedMetadata={(event) => {
                            const v = event.currentTarget;
                            const dur = Number.isFinite(v.duration) ? v.duration : 0;
                            setDuration(dur);
                            if (v.videoWidth && v.videoHeight) {
                                setDims({ width: v.videoWidth, height: v.videoHeight });
                            }
                            onLoadedMeta?.({
                                durationMs: Math.round(dur * 1000),
                                width: v.videoWidth,
                                height: v.videoHeight,
                            });
                        }}
                    />
                    {overlay}
                </div>
            </div>

            <div className="swb-player-controls" onClick={(event) => event.stopPropagation()}>
                <Tooltip title={playing ? "暂停播放" : "开始播放"}>
                    <button type="button" className="swb-icon-btn" style={{ color: "#f5f5f7" }} aria-label={playing ? "暂停" : "播放"} onClick={togglePlay}>
                        {playing ? <Pause className="size-4" /> : <Play className="size-4" />}
                    </button>
                </Tooltip>

                <input
                    type="range"
                    className="swb-player-range"
                    aria-label="播放进度"
                    min={0}
                    max={Math.max(1, Math.round(duration * 100))}
                    value={Math.min(Math.max(1, Math.round(duration * 100)), Math.round(currentTime * 100))}
                    onChange={(event) => {
                        const next = Number(event.target.value) / 100;
                        if (videoRef.current) videoRef.current.currentTime = next;
                        setCurrentTime(next);
                    }}
                />

                <span className="swb-player-time">
                    {formatDurationSeconds(currentTime) || "00:00"} / {formatDurationSeconds(duration) || "00:00"}
                </span>

                <Tooltip title={muted ? "开启声音" : "静音播放"}>
                    <button type="button" className="swb-icon-btn" style={{ color: "#f5f5f7" }} aria-label={muted ? "取消静音" : "静音"} onClick={toggleMute}>
                        {muted ? <VolumeX className="size-4" /> : <Volume2 className="size-4" />}
                    </button>
                </Tooltip>

                <Tooltip title="全屏沉浸查看">
                    <button type="button" className="swb-icon-btn" style={{ color: "#f5f5f7" }} aria-label="全屏播放" onClick={() => void requestFs()}>
                        <Maximize2 className="size-4" />
                    </button>
                </Tooltip>
            </div>
        </div>
    );
});

export const ReplicationVideoStage = memo(function ReplicationVideoStage({
    state,
    activeProject,
    stageTab,
    onStageTabChange,
    onOpenVideoLibrary,
    onOpenTrim,
    onOpenRegionLock,
}: {
    state: EcommerceVideoState;
    activeProject: VideoReplicationProject | null;
    stageTab: ReplicationStageTab;
    onStageTabChange: (tab: ReplicationStageTab) => void;
    onOpenVideoLibrary: () => void;
    onOpenTrim: () => void;
    onOpenRegionLock: () => void;
}) {
    const navigate = useNavigate();
    const reduced = useReducedMotion();
    const fileInputRef = useRef<HTMLInputElement>(null);
    const [dragOver, setDragOver] = useState(false);
    const [cancelingId, setCancelingId] = useState("");

    const activeStatus = activeProject ? resolveWorkStatus(activeProject) : null;
    const activeOutput = activeProject ? resolveProjectOutput(activeProject) : undefined;
    const activeRefAsset = activeProject ? resolveProjectReferenceVideo(activeProject) : undefined;
    const activeCompleted = Boolean(activeProject && activeStatus === "done" && activeOutput?.resourceId);
    const activeRunning = Boolean(activeProject && (activeStatus === "running" || activeStatus === "queued"));
    const activeFailed = Boolean(activeProject && activeStatus === "failed");

    const overLimit = Boolean(state.video && Math.floor(state.video.durationMs / 1000) > state.maxReferenceSeconds && !state.trim);
    const lockMode = state.kindConfig.lock;
    const validRegions = lockMode && state.video && state.regions?.boxes?.length && state.regions.resourceId === state.video.resourceId && state.regions.kind === lockMode ? state.regions : null;

    const handleDrop = (event: DragEvent<HTMLDivElement>) => {
        event.preventDefault();
        setDragOver(false);
        const file = [...(event.dataTransfer?.files || [])].find((item) => item.type === "video/mp4" || item.type === "video/quicktime" || /\.(mp4|mov)$/i.test(item.name));
        if (file) void state.addVideoFile(file);
    };

    const handleCancelProject = async (project: VideoReplicationProject) => {
        if (cancelingId) return;
        setCancelingId(project.id);
        try {
            await state.cancel(project);
        } finally {
            setCancelingId("");
        }
    };

    const compareSourceSrc = activeRefAsset?.resourceId ? resourceFileUrl(activeRefAsset.resourceId) : state.video?.previewUrl || "";

    const sourceDurationBadge = state.video ? (state.trim ? `已选片段 ${formatDurationMs(state.trim.endMs - state.trim.startMs)}` : formatDurationMs(state.video.durationMs)) : "";

    // 只在任务正在生成中或已成功出片时展示多视图 Tab；失败记录回填后直接展示原始参考视频与顶部轻量提示（避免图10空黑报错屏）
    const showStageTabs = Boolean(activeProject && (activeCompleted || activeRunning));

    return (
        <section className="swb-rep-panel" aria-label="参考视频与复刻预览">
            <input
                ref={fileInputRef}
                type="file"
                hidden
                accept="video/mp4,video/quicktime,.mp4,.mov"
                onChange={(event) => {
                    const file = event.target.files?.[0];
                    if (file) void state.addVideoFile(file);
                    event.target.value = "";
                }}
            />

            <header className="swb-stage-head">
                {showStageTabs ? (
                    <div className="swb-stage-tabs" role="tablist" aria-label="视频预览视图切换">
                        {(
                            [
                                { key: "source" as const, label: "原始视频", tip: "查看当前复刻使用的原片与框选区域" },
                                {
                                    key: "result" as const,
                                    label: activeCompleted ? "复刻结果" : "生成进度",
                                    tip: activeCompleted ? "查看本次生成的复刻成片" : "查看实时视频生成阶段",
                                },
                                ...(activeCompleted ? [{ key: "compare" as const, label: "前后对比", tip: "原片与复刻成片同屏同步播放对比" }] : []),
                            ] as const
                        ).map((tab) => {
                            const selected = stageTab === tab.key;
                            return (
                                <Tooltip key={tab.key} title={tab.tip} mouseEnterDelay={0.35}>
                                    <button type="button" role="tab" aria-selected={selected} onClick={() => onStageTabChange(tab.key)}>
                                        {selected ? <motion.span layoutId="rep-stage-tab-pill" className="swb-stage-tab-pill" transition={reduced ? { duration: 0 } : { type: "spring", stiffness: 520, damping: 36 }} /> : null}
                                        <span className="swb-stage-tab-label">{tab.label}</span>
                                    </button>
                                </Tooltip>
                            );
                        })}
                    </div>
                ) : (
                    <strong style={{ fontSize: 14, fontWeight: 600, color: "var(--swb-text)" }}>参考视频</strong>
                )}

                <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
                    {stageTab === "source" && sourceDurationBadge ? <span style={{ fontSize: 12, color: "var(--swb-muted)", fontVariantNumeric: "tabular-nums" }}>{sourceDurationBadge}</span> : null}
                    {activeCompleted && activeOutput && stageTab !== "source" ? (
                        <>
                            <span className="swb-status-pill" data-status="done">
                                <CheckCircle2 className="size-3" />
                                <span>生成成功</span>
                            </span>
                            <button
                                type="button"
                                className="swb-btn"
                                style={{
                                    height: 28,
                                    padding: "0 10px",
                                    fontSize: 12,
                                    background: "var(--swb-accent-soft)",
                                    borderColor: "color-mix(in srgb, var(--swb-accent) 40%, transparent)",
                                    color: "var(--swb-accent)",
                                }}
                                onClick={() =>
                                    openMarketingPublish(
                                        navigate,
                                        [activeOutput.id ? `vr:${activeOutput.id}` : `res:${activeOutput.resourceId}`],
                                        { productName: activeProject?.title, prompt: activeProject?.prompt },
                                    )
                                }
                            >
                                <Megaphone className="size-3.5" />
                                <span>多平台发布</span>
                            </button>
                        </>
                    ) : activeRunning && stageTab !== "source" && activeProject ? (
                        <span className="swb-status-pill" data-status={activeStatus || undefined}>
                            {resolveWorkStageText(activeProject)}
                        </span>
                    ) : null}
                </div>
            </header>

            <div className="swb-stage-body">
                {/* 图9 & 图10：点击未完成记录时，顶部优雅提示已恢复全部素材与提示词，下方直接显示参考视频，不锁死在空黑页 */}
                <AnimatePresence initial={false}>
                    {activeFailed && activeProject ? (
                        <motion.div
                            key={`restored-${activeProject.id}`}
                            className="swb-restored-banner"
                            role="status"
                            initial={reduced ? false : { opacity: 0, y: -6 }}
                            animate={{ opacity: 1, y: 0 }}
                            exit={reduced ? { opacity: 0 } : { opacity: 0, y: -6 }}
                            transition={{ duration: 0.18 }}
                        >
                            <AlertCircle className="size-4" style={{ color: "var(--swb-accent)", flexShrink: 0 }} />
                            <div className="swb-restored-banner-copy">
                                <strong>已恢复该次上传的素材、提示词与模型参数</strong>
                                <span>{resolveWorkFailureReason(activeProject)} · 可直接调整右侧内容或点击右下角「再次生成」</span>
                            </div>
                        </motion.div>
                    ) : null}
                </AnimatePresence>

                <AnimatePresence mode="wait" initial={false}>
                    {stageTab === "compare" && activeCompleted && activeOutput ? (
                        <motion.div
                            key={`compare-${activeOutput.resourceId}`}
                            className="swb-stage-anim-box"
                            initial={reduced ? false : { opacity: 0, scale: 0.99 }}
                            animate={{ opacity: 1, scale: 1 }}
                            exit={reduced ? { opacity: 0 } : { opacity: 0 }}
                            transition={{ duration: 0.1 }}
                        >
                            <ReplicationComparePlayer sourceSrc={compareSourceSrc} resultSrc={resourceFileUrl(activeOutput.resourceId)} trimStartMs={activeProject?.parameters.trimStartMs} trimEndMs={activeProject?.parameters.trimEndMs} />
                        </motion.div>
                    ) : stageTab === "result" && activeProject && (activeCompleted || activeRunning) ? (
                        activeCompleted && activeOutput ? (
                            <motion.div
                                key={`result-${activeOutput.resourceId}`}
                                className="swb-stage-anim-box"
                                initial={reduced ? false : { opacity: 0, scale: 0.99 }}
                                animate={{ opacity: 1, scale: 1 }}
                                exit={reduced ? { opacity: 0 } : { opacity: 0 }}
                                transition={{ duration: 0.1 }}
                            >
                                <ManagedSinglePlayer src={resourceFileUrl(activeOutput.resourceId)} ariaLabel={`${activeProject.title || workKindLabel(activeProject)} 复刻成片`} />
                                <div className="swb-stage-toolbar">
                                    <span style={{ fontSize: 12.5, color: "var(--swb-text-2)" }}>{activeProject.title || workKindLabel(activeProject)}</span>
                                    <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
                                        <Tooltip title="并排同步播放原片与复刻成片，直观核对细节">
                                            <button type="button" className="swb-btn is-ghost" style={{ height: 32, fontSize: 12.5 }} onClick={() => onStageTabChange("compare")}>
                                                <Columns2 className="size-3.5" />
                                                <span>前后同屏对比</span>
                                            </button>
                                        </Tooltip>
                                        <Tooltip title="携带当前复刻成片与商品信息进入营销工作台，一键分发至抖音、小红书等多平台">
                                            <button
                                                type="button"
                                                className="swb-btn"
                                                style={{
                                                    height: 32,
                                                    fontSize: 12.5,
                                                    background: "var(--swb-accent-soft)",
                                                    borderColor: "color-mix(in srgb, var(--swb-accent) 42%, transparent)",
                                                    color: "var(--swb-accent)",
                                                    fontWeight: 600,
                                                }}
                                                onClick={() =>
                                                    openMarketingPublish(
                                                        navigate,
                                                        [activeOutput.id ? `vr:${activeOutput.id}` : `res:${activeOutput.resourceId}`],
                                                        { productName: activeProject.title, prompt: activeProject.prompt },
                                                    )
                                                }
                                            >
                                                <Megaphone className="size-3.5" />
                                                <span>多平台发布</span>
                                            </button>
                                        </Tooltip>
                                    </div>
                                </div>
                            </motion.div>
                        ) : (
                            /* 图11：生成动画保持原版 VideoGeneratingCard（ShopOrb + 三段流光进度） */
                            <motion.div key={`running-${activeProject.id}`} className="swb-stage-anim-box" initial={reduced ? false : { opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }} transition={{ duration: 0.1 }}>
                                <div className="swb-player-box swb-rep-orig-gen">
                                    <VideoGeneratingCard project={activeProject} />
                                </div>
                                <div className="swb-stage-toolbar">
                                    <button type="button" className="swb-btn is-ghost" style={{ height: 32, fontSize: 12.5 }} onClick={() => onStageTabChange("source")}>
                                        <span>查看原始参考视频</span>
                                    </button>
                                    {canCancelVideoGeneration(activeProject) ? (
                                        <button type="button" className="swb-btn" style={{ height: 32, fontSize: 12.5 }} disabled={cancelingId === activeProject.id} onClick={() => void handleCancelProject(activeProject)}>
                                            <CircleStop className="size-3.5" />
                                            <span>{cancelingId === activeProject.id ? "停止中…" : "停止生成"}</span>
                                        </button>
                                    ) : null}
                                </div>
                            </motion.div>
                        )
                    ) : state.video ? (
                        <motion.div
                            key={`source-${state.video.resourceId || state.video.previewUrl}`}
                            className="swb-stage-anim-box"
                            initial={reduced ? false : { opacity: 0, scale: 0.99 }}
                            animate={{ opacity: 1, scale: 1 }}
                            exit={reduced ? { opacity: 0 } : { opacity: 0 }}
                            transition={{ duration: 0.1 }}
                        >
                            <ManagedSinglePlayer
                                src={state.video.previewUrl}
                                ariaLabel={state.video.name || "参考视频播放器"}
                                intrinsicWidth={state.video.width}
                                intrinsicHeight={state.video.height}
                                onLoadedMeta={(meta) => state.setVideoMeta(meta, state.video?.previewUrl)}
                                overlay={
                                    <>
                                        {validRegions ? (
                                            <div className="swb-region-overlay" aria-label="已框选目标位置">
                                                {validRegions.boxes.map((box, index) => (
                                                    <span
                                                        key={index}
                                                        className="swb-region-rect"
                                                        style={{
                                                            left: `${box.x * 100}%`,
                                                            top: `${box.y * 100}%`,
                                                            width: `${box.w * 100}%`,
                                                            height: `${box.h * 100}%`,
                                                        }}
                                                    />
                                                ))}
                                            </div>
                                        ) : null}
                                        {state.video.uploading ? (
                                            <div
                                                style={{
                                                    position: "absolute",
                                                    inset: 0,
                                                    display: "flex",
                                                    flexDirection: "column",
                                                    alignItems: "center",
                                                    justifyContent: "center",
                                                    gap: 8,
                                                    background: "rgba(10, 11, 14, 0.72)",
                                                    color: "#f5f5f7",
                                                    fontSize: 13,
                                                }}
                                            >
                                                <LoaderCircle className="size-6 animate-spin" style={{ color: "#c5f76a" }} />
                                                <span>正在上传参考视频 {Math.round((state.video.progress || 0) * 100)}%</span>
                                            </div>
                                        ) : null}
                                    </>
                                }
                            />

                            <div className="swb-stage-toolbar">
                                <div style={{ display: "flex", alignItems: "center", gap: 8, flexWrap: "wrap" }}>
                                    <Tooltip title="截取参考视频中需要复刻的核心片段">
                                        <button
                                            type="button"
                                            className="swb-btn"
                                            style={{
                                                height: 32,
                                                fontSize: 12.5,
                                                borderColor: overLimit ? "var(--swb-warn)" : undefined,
                                                color: overLimit ? "var(--swb-warn)" : undefined,
                                            }}
                                            disabled={Boolean(state.video.uploading)}
                                            onClick={onOpenTrim}
                                        >
                                            <Scissors className="size-3.5" />
                                            <span>{state.trim ? "重新裁剪" : "裁剪片段"}</span>
                                        </button>
                                    </Tooltip>

                                    {lockMode ? (
                                        <Tooltip title={`在视频画面上框选要精准替换的${lockMode === "product" ? "商品" : "人物"}，系统将自动全片追踪`}>
                                            <button
                                                type="button"
                                                className="swb-btn"
                                                data-active={Boolean(validRegions?.trackingId) || undefined}
                                                style={{
                                                    height: 32,
                                                    fontSize: 12.5,
                                                    borderColor: validRegions?.trackingId ? "color-mix(in srgb, var(--swb-accent) 45%, transparent)" : undefined,
                                                    background: validRegions?.trackingId ? "var(--swb-accent-soft)" : undefined,
                                                    color: validRegions?.trackingId ? "var(--swb-accent)" : undefined,
                                                }}
                                                disabled={!state.video.resourceId || Boolean(state.video.uploading)}
                                                onClick={onOpenRegionLock}
                                            >
                                                <SquareDashedMousePointer className="size-3.5" />
                                                <span>{validRegions?.trackingId ? `已框选 ${validRegions.boxes.length} 个${lockMode === "product" ? "商品" : "人物"}` : lockMode === "product" ? "框选商品" : "框选人物"}</span>
                                            </button>
                                        </Tooltip>
                                    ) : null}
                                </div>

                                <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
                                    <Tooltip title="从本地重新选择一段新的参考视频">
                                        <button type="button" className="swb-btn is-ghost" style={{ height: 32, fontSize: 12.5 }} onClick={() => fileInputRef.current?.click()}>
                                            <Upload className="size-3.5" />
                                            <span>更换视频</span>
                                        </button>
                                    </Tooltip>
                                    <Tooltip title="从个人素材库或过往成片中选用参考视频">
                                        <button type="button" className="swb-btn is-ghost" style={{ height: 32, fontSize: 12.5 }} onClick={onOpenVideoLibrary}>
                                            <FolderOpen className="size-3.5" />
                                            <span>素材库</span>
                                        </button>
                                    </Tooltip>
                                    <Tooltip title="移除当前参考视频">
                                        <button type="button" className="swb-icon-btn" aria-label="删除参考视频" onClick={() => state.removeVideo()}>
                                            <Trash2 className="size-4" />
                                        </button>
                                    </Tooltip>
                                </div>
                            </div>
                        </motion.div>
                    ) : (
                        <motion.div
                            key="dropzone-empty"
                            className="swb-video-dropzone"
                            data-drag={dragOver || undefined}
                            data-material-paste="video"
                            initial={reduced ? false : { opacity: 0, y: 6 }}
                            animate={{ opacity: 1, y: 0 }}
                            exit={reduced ? { opacity: 0 } : { opacity: 0 }}
                            transition={{ duration: 0.1 }}
                            onDragOver={(event) => {
                                event.preventDefault();
                                setDragOver(true);
                            }}
                            onDragLeave={() => setDragOver(false)}
                            onDrop={handleDrop}
                        >
                            <span className="swb-video-dropzone-icon">
                                <Upload className="size-6" strokeWidth={1.8} />
                            </span>

                            <div>
                                <h3>第 1 步：上传对标参考视频</h3>
                                <p>
                                    支持拖拽视频文件或 Ctrl+V 直接粘贴 · MP4 / MOV · 4–{state.maxReferenceSeconds} 秒 · 最大 {state.publicConfig?.maxVideoMB || 200}MB
                                </p>
                            </div>

                            <div className="swb-video-drop-actions">
                                <Tooltip title="从电脑选择 MP4 或 MOV 格式的对标视频">
                                    <motion.button
                                        type="button"
                                        className="swb-btn"
                                        whileHover={reduced ? undefined : { y: -1 }}
                                        whileTap={reduced ? undefined : { scale: 0.98 }}
                                        style={{
                                            height: 38,
                                            background: "var(--swb-accent-soft)",
                                            borderColor: "color-mix(in srgb, var(--swb-accent) 40%, transparent)",
                                            color: "var(--swb-accent)",
                                            fontWeight: 600,
                                        }}
                                        onClick={() => fileInputRef.current?.click()}
                                    >
                                        <Upload className="size-4" />
                                        <span>选择本地视频</span>
                                    </motion.button>
                                </Tooltip>

                                <Tooltip title="从已上传的云端素材库或历史作品中选择视频">
                                    <motion.button type="button" className="swb-btn" whileHover={reduced ? undefined : { y: -1 }} whileTap={reduced ? undefined : { scale: 0.98 }} style={{ height: 38 }} onClick={onOpenVideoLibrary}>
                                        <FolderOpen className="size-4" />
                                        <span>从素材库选择</span>
                                    </motion.button>
                                </Tooltip>
                            </div>

                            <div className="swb-link-bar" aria-label="粘贴视频链接解析">
                                <Link2 className="size-3.5" style={{ color: "var(--swb-muted)", flexShrink: 0 }} />
                                <input
                                    type="text"
                                    value={state.linkText}
                                    disabled={state.linkBusy}
                                    placeholder="粘贴抖音 / 小红书 / 快手分享链接一键提取原片"
                                    onChange={(event) => state.setLinkText(event.target.value)}
                                    onKeyDown={(event) => {
                                        if (event.key === "Enter") {
                                            event.preventDefault();
                                            void state.parseLink();
                                        }
                                    }}
                                />
                                {state.linkText.trim() ? (
                                    <button type="button" className="swb-btn" style={{ height: 30, padding: "0 10px", fontSize: 12 }} disabled={state.linkBusy} onClick={() => void state.parseLink()}>
                                        {state.linkBusy ? <LoaderCircle className="size-3.5 animate-spin" /> : null}
                                        <span>{state.linkBusy ? "解析中" : "解析链接"}</span>
                                    </button>
                                ) : (
                                    <Tooltip title="自动读取剪贴板中的短视频分享链接并解析无水印原片">
                                        <button type="button" className="swb-btn is-ghost" style={{ height: 30, padding: "0 10px", fontSize: 12 }} disabled={state.linkBusy} onClick={() => void state.pasteLink()}>
                                            <ClipboardPaste className="size-3.5" />
                                            <span>一键粘贴</span>
                                        </button>
                                    </Tooltip>
                                )}
                            </div>

                            {state.linkBusy && state.linkProgress ? (
                                <div
                                    style={{
                                        display: "inline-flex",
                                        alignItems: "center",
                                        gap: 6,
                                        fontSize: 12.5,
                                        color: "var(--swb-accent)",
                                    }}
                                    role="status"
                                >
                                    <LoaderCircle className="size-3.5 animate-spin" />
                                    <span>
                                        {state.linkProgress.platformLabel ? `${state.linkProgress.platformLabel} · ` : ""}
                                        {state.linkProgress.message || "正在解析视频链接…"}
                                    </span>
                                </div>
                            ) : null}

                            {state.linkError ? (
                                <div
                                    style={{
                                        display: "inline-flex",
                                        alignItems: "center",
                                        gap: 8,
                                        fontSize: 12.5,
                                        color: "var(--swb-danger)",
                                    }}
                                    role="alert"
                                >
                                    <span>{state.linkError.message}</span>
                                    {state.linkError.retryable ? (
                                        <button type="button" className="swb-btn" style={{ height: 26, padding: "0 8px", fontSize: 11.5 }} onClick={() => void state.parseLink()}>
                                            重试
                                        </button>
                                    ) : null}
                                </div>
                            ) : null}
                        </motion.div>
                    )}
                </AnimatePresence>
            </div>
        </section>
    );
});
