import { Button, Slider } from "antd";
import {
    AlertCircle,
    Check,
    ChevronLeft,
    ChevronRight,
    Crosshair,
    MousePointer2,
    Pause,
    Play,
    RefreshCw,
    RotateCcw,
    Scan,
    Sparkles,
    X,
} from "lucide-react";
import { useCallback, useEffect, useId, useMemo, useRef, useState, type PointerEvent } from "react";
import { AppModal } from "@/components/ui/product/app-modal";
import { ApiError, http } from "@/services/api/request";
import type { VideoReplicationRegion } from "@/services/api/video-replication";
import {
    buildTrackingCoverageSegments,
    getTargetTracking,
    resolveLiveTargetFrame,
    startTargetTracking,
    type TargetPrompt,
    type TargetTracking,
} from "@/services/api/video-target-tracking";
import type { VideoRegions, VideoTrim } from "./use-ecommerce-video";
import type { LockKind } from "./video-kinds";
import "./video-target-modal.css";

const clock = (ms: number) => {
    const safe = Math.max(0, ms);
    return `${String(Math.floor(safe / 60000)).padStart(2, "0")}:${((safe % 60000) / 1000).toFixed(2).padStart(5, "0")}`;
};

const elapsedClock = (sec: number) => {
    const safe = Math.max(0, Math.floor(sec));
    return `${String(Math.floor(safe / 60)).padStart(2, "0")}:${String(safe % 60).padStart(2, "0")}`;
};

type Meta = { width: number; height: number; durationMs: number; fps: number; available: boolean };

type VideoFrameCallbackHandle = number;
type VideoWithRVFC = HTMLVideoElement & {
    requestVideoFrameCallback?: (cb: (now: number, metadata: { mediaTime: number }) => void) => VideoFrameCallbackHandle;
    cancelVideoFrameCallback?: (handle: VideoFrameCallbackHandle) => void;
};

const PIPELINE_STAGES = [
    { key: "extract", label: "提取画面" },
    { key: "segment", label: "轮廓分割" },
    { key: "track", label: "全片跟踪" },
    { key: "save", label: "生成蒙版" },
] as const;

function resolvePipelineStage(phase?: string): number {
    if (!phase || phase === "preparing" || phase === "extracting") return 0;
    if (phase === "loading" || phase === "segmenting") return 1;
    if (phase === "tracking") return 2;
    if (phase === "saving") return 3;
    return 1;
}

function buildCornerBrackets(x: number, y: number, w: number, h: number): string {
    const arm = Math.max(14, Math.min(32, Math.min(w, h) * 0.22));
    const r = x + w;
    const b = y + h;
    return [
        `M ${x} ${y + arm} L ${x} ${y} L ${x + arm} ${y}`,
        `M ${r - arm} ${y} L ${r} ${y} L ${r} ${y + arm}`,
        `M ${r} ${b - arm} L ${r} ${b} L ${r - arm} ${b}`,
        `M ${x + arm} ${b} L ${x} ${b} L ${x} ${b - arm}`,
    ].join(" ");
}

function buildMidTicks(x: number, y: number, w: number, h: number): string {
    if (w < 60 || h < 60) return "";
    const cx = x + w / 2;
    const cy = y + h / 2;
    const len = 7;
    return [
        `M ${cx} ${y} L ${cx} ${y + len}`,
        `M ${cx} ${y + h} L ${cx} ${y + h - len}`,
        `M ${x} ${cy} L ${x + len} ${cy}`,
        `M ${x + w} ${cy} L ${x + w - len} ${cy}`,
    ].join(" ");
}

export function VideoTargetModal({
    open,
    kind,
    src,
    resourceId,
    trim,
    value,
    onMeta,
    onCancel,
    onApply,
}: {
    open: boolean;
    kind: LockKind;
    src: string;
    resourceId?: string;
    trim: VideoTrim | null;
    value: VideoRegions | null;
    onMeta?: (meta: { width: number; height: number; durationMs: number }) => void;
    onCancel: () => void;
    onApply: (value: VideoRegions | null) => void;
}) {
    const uid = useId().replace(/:/g, "");
    const gradFillId = `vt-mask-fill-${uid}`;
    const glowFilterId = `vt-emerald-glow-${uid}`;
    const bracketGradId = `vt-bracket-grad-${uid}`;

    const video = useRef<VideoWithRVFC>(null);
    const stageWrapRef = useRef<HTMLDivElement>(null);
    const playSeqRef = useRef(0);
    const origin = useRef<{ x: number; y: number } | null>(null);
    const request = useRef<AbortController | null>(null);
    const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
    const pendingReloadSeekRef = useRef<number | null>(null);

    const [meta, setMeta] = useState<Meta | null>(null);
    const [naturalAspect, setNaturalAspect] = useState<number | null>(null);
    const [wrapSize, setWrapSize] = useState<{ w: number; h: number } | null>(null);
    const [track, setTrack] = useState<TargetTracking | null>(null);
    const [time, setTime] = useState(0);
    const [playing, setPlaying] = useState(false);
    const [buffering, setBuffering] = useState(false);
    const [busy, setBusy] = useState(false);
    const [trackError, setTrackError] = useState("");
    const [playbackError, setPlaybackError] = useState("");
    const [draft, setDraft] = useState<VideoReplicationRegion | null>(null);
    const [pulse, setPulse] = useState<{ x: number; y: number } | null>(null);
    const [lastPrompt, setLastPrompt] = useState<TargetPrompt | null>(null);
    const [pollInterrupted, setPollInterrupted] = useState(false);
    const [elapsedSec, setElapsedSec] = useState(0);

    const label = kind === "product" ? "商品" : "人物";
    const start = trim?.startMs || 0;
    const end = trim?.endMs || meta?.durationMs || 0;
    const valueTrackingId = value?.trackingId;
    const valueResourceId = value?.resourceId;
    const valueKind = value?.kind;
    const valueStartMs = value?.startMs;
    const valueEndMs = value?.endMs;
    const trimEndMs = trim?.endMs;

    const { frame: activeFrame, livePreview } = useMemo(() => resolveLiveTargetFrame(track, time), [track, time]);
    const coverageSegments = useMemo(() => buildTrackingCoverageSegments(track, start, end), [track, start, end]);

    const stopRequest = useCallback(() => {
        request.current?.abort();
        request.current = null;
        if (timer.current) {
            clearTimeout(timer.current);
            timer.current = null;
        }
    }, []);

    const safePlay = useCallback(async () => {
        const el = video.current;
        if (!el) return;
        const seq = ++playSeqRef.current;
        el.muted = true;
        setPlaybackError("");
        try {
            const result = el.play();
            if (result && typeof result.then === "function") {
                await result;
            }
        } catch (err) {
            if (playSeqRef.current !== seq) return;
            const errName = (err as { name?: string } | null)?.name;
            if (errName === "AbortError") return;
            setPlaying(false);
            setBuffering(false);
            setPlaybackError("当前画面暂时无法播放，可点击重新加载播放");
        }
    }, []);

    const cancelTracking = useCallback(() => {
        stopRequest();
        setBusy(false);
        setPulse(null);
        setPollInterrupted(false);
    }, [stopRequest]);

    const reloadVideo = useCallback(() => {
        const el = video.current;
        if (!el) return;
        const resumeAt = Math.max(start, Math.min(Math.max(start, end - 1), time));
        pendingReloadSeekRef.current = resumeAt / 1000;
        setPlaybackError("");
        setBuffering(true);
        if (typeof el.load === "function") {
            el.load();
        } else {
            el.currentTime = resumeAt / 1000;
            void safePlay();
        }
    }, [start, end, time, safePlay]);

    // Track modal lifecycle and restore saved selection without wiping state on unrelated parent re-renders.
    useEffect(() => {
        if (!open || !resourceId) return;
        const controller = new AbortController();
        setTrack(null);
        setMeta(null);
        setNaturalAspect(null);
        setTrackError("");
        setPlaybackError("");
        setBuffering(false);
        setBusy(false);
        setDraft(null);
        setPulse(null);
        setLastPrompt(null);
        setPollInterrupted(false);
        setElapsedSec(0);
        setPlaying(false);
        setTime(start);
        pendingReloadSeekRef.current = null;
        void http
            .get<Meta>(`/video-replication/target-tracking/source/${encodeURIComponent(resourceId)}`, { signal: controller.signal })
            .then((result) => {
                if (controller.signal.aborted) return;
                setMeta(result);
                if (!result.available) setTrackError("目标识别服务尚未启用，暂时无法完成全片跟踪。");
            })
            .catch((err) => {
                if (!controller.signal.aborted) setTrackError(err instanceof Error ? err.message : "无法读取视频信息");
            });
        if (
            valueTrackingId &&
            valueResourceId === resourceId &&
            valueKind === kind &&
            valueStartMs !== undefined &&
            valueEndMs !== undefined &&
            Math.abs(valueStartMs - start) <= 20 &&
            (!trimEndMs || Math.abs(valueEndMs - trimEndMs) <= 20)
        ) {
            void getTargetTracking(valueTrackingId, controller.signal)
                .then((result) => {
                    if (controller.signal.aborted) return;
                    setTrack(result);
                    if (result.status === "succeeded") {
                        setTrackError("");
                    } else if (result.status === "failed" && result.error) {
                        setTrackError(result.error);
                    }
                })
                .catch((err) => {
                    if (!controller.signal.aborted) setTrackError(err instanceof Error ? err.message : "无法恢复选区，请重新选择");
                });
        }
        return () => {
            controller.abort();
            stopRequest();
            playSeqRef.current++;
            video.current?.pause();
        };
    }, [open, resourceId, kind, start, trimEndMs, valueTrackingId, valueResourceId, valueKind, valueStartMs, valueEndMs, stopRequest]);

    // Measure stage wrapper for pixel-accurate video/overlay box sizing.
    useEffect(() => {
        if (!open) return;
        const el = stageWrapRef.current;
        if (!el || typeof ResizeObserver === "undefined") return;
        const update = () => {
            const rect = el.getBoundingClientRect();
            if (rect.width > 0 && rect.height > 0) {
                setWrapSize({ w: rect.width, h: rect.height });
            }
        };
        update();
        const observer = new ResizeObserver(update);
        observer.observe(el);
        return () => observer.disconnect();
    }, [open]);

    // Elapsed timer while tracking job is running.
    useEffect(() => {
        if (!busy) {
            setElapsedSec(0);
            return;
        }
        const startedAt = Date.now();
        setElapsedSec(0);
        const interval = setInterval(() => {
            setElapsedSec(Math.floor((Date.now() - startedAt) / 1000));
        }, 1000);
        return () => clearInterval(interval);
    }, [busy]);

    // Real-time frame sync via requestVideoFrameCallback with rAF fallback.
    useEffect(() => {
        if (!open || !playing) return;
        const element = video.current;
        if (!element) return;
        let cancelled = false;
        let rafId = 0;
        let rvfcId: VideoFrameCallbackHandle | null = null;

        const handleFrame = (ms: number) => {
            if (cancelled) return;
            if (end > start && ms >= end - 12) {
                playSeqRef.current++;
                element.pause();
                element.currentTime = start / 1000;
                setTime(start);
                setPlaying(false);
                return false;
            }
            setTime(Math.max(start, ms));
            return true;
        };

        if (typeof element.requestVideoFrameCallback === "function") {
            const onFrame = (_now: number, metadata: { mediaTime: number }) => {
                if (cancelled) return;
                const keepGoing = handleFrame(metadata.mediaTime * 1000);
                if (keepGoing && !cancelled && typeof element.requestVideoFrameCallback === "function") {
                    rvfcId = element.requestVideoFrameCallback(onFrame);
                }
            };
            rvfcId = element.requestVideoFrameCallback(onFrame);
            return () => {
                cancelled = true;
                if (rvfcId !== null && typeof element.cancelVideoFrameCallback === "function") {
                    element.cancelVideoFrameCallback(rvfcId);
                }
            };
        }

        const tick = () => {
            if (cancelled) return;
            const keepGoing = handleFrame(element.currentTime * 1000);
            if (keepGoing && !cancelled) {
                rafId = requestAnimationFrame(tick);
            }
        };
        rafId = requestAnimationFrame(tick);
        return () => {
            cancelled = true;
            cancelAnimationFrame(rafId);
        };
    }, [open, playing, start, end]);

    const seek = useCallback(
        (ms: number) => {
            const el = video.current;
            if (!el) return;
            const stepMs = 1000 / (meta?.fps || 30);
            const upper = Math.max(start, end - stepMs);
            const next = Math.max(start, Math.min(upper, ms));
            playSeqRef.current++;
            el.pause();
            el.currentTime = next / 1000;
            setTime(next);
        },
        [start, end, meta?.fps],
    );

    const play = useCallback(() => {
        const el = video.current;
        if (!el) return;
        if (el.paused) {
            if (end > start && el.currentTime * 1000 >= end - 40) {
                el.currentTime = start / 1000;
                setTime(start);
            }
            void safePlay();
        } else {
            playSeqRef.current++;
            el.pause();
        }
    }, [start, end, safePlay]);

    const replayFromStart = useCallback(() => {
        const el = video.current;
        if (!el) return;
        el.currentTime = start / 1000;
        setTime(start);
        setPlaybackError("");
        void safePlay();
    }, [start, safePlay]);

    const run = async (prompt: TargetPrompt) => {
        if (!resourceId || !meta?.available) return;
        stopRequest();
        const controller = new AbortController();
        request.current = controller;
        const prompts = [...(track?.prompts || []).filter((item) => Math.abs(item.frameMs - prompt.frameMs) > 1000 / (meta.fps || 30)), prompt].slice(-8);
        setLastPrompt(prompt);
        setPollInterrupted(false);
        setBusy(true);
        setTrackError("");
        setTrack(null);

        const poll = async (id: string) => {
            try {
                const result = await getTargetTracking(id, controller.signal);
                if (controller.signal.aborted) return;
                setTrack(result);
                if (result.frames?.some((item) => item.box)) setPulse(null);
                setPollInterrupted(false);
                if (result.status === "running") {
                    timer.current = setTimeout(() => void poll(id), 900);
                } else {
                    setBusy(false);
                    setPulse(null);
                    if (result.status === "succeeded") {
                        setTrackError("");
                    } else if (result.status === "failed") {
                        setTrackError(result.error || "目标跟踪未完成，请换一帧重新选择");
                    }
                }
            } catch (err) {
                if (!controller.signal.aborted) {
                    if (err instanceof ApiError && err.status && err.status >= 400 && err.status < 500 && err.status !== 429) {
                        setBusy(false);
                        setPulse(null);
                        setTrackError(err.message);
                        return;
                    }
                    setPollInterrupted(true);
                    timer.current = setTimeout(() => void poll(id), 3000);
                }
            }
        };

        try {
            const result = await startTargetTracking({ resourceId, kind, startMs: start, endMs: end, prompts }, controller.signal);
            if (controller.signal.aborted) return;
            setTrack(result);
            void poll(result.id);
        } catch (err) {
            if (!controller.signal.aborted) {
                setBusy(false);
                setPulse(null);
                setTrackError(err instanceof Error ? err.message : "目标识别未完成，请重试");
            }
        }
    };

    const point = (event: PointerEvent<HTMLDivElement>) => {
        const rect = event.currentTarget.getBoundingClientRect();
        return {
            x: Math.max(0, Math.min(1, (event.clientX - rect.left) / Math.max(1, rect.width))),
            y: Math.max(0, Math.min(1, (event.clientY - rect.top) / Math.max(1, rect.height))),
        };
    };

    const finish = () => {
        if (track?.status !== "succeeded") return;
        const anchor = track.frames?.find((item) => item.box);
        if (!anchor?.box) return;
        onApply({
            frameMs: anchor.frameMs,
            boxes: [anchor.box],
            trackingId: track.id,
            resourceId,
            kind,
            startMs: start,
            endMs: end,
            previewResourceId: track.previewResourceId,
        });
    };

    const videoAspect = naturalAspect || (meta && meta.width > 0 && meta.height > 0 ? meta.width / meta.height : 9 / 16);
    const stageStyle = useMemo(() => {
        if (wrapSize && wrapSize.w > 0 && wrapSize.h > 0) {
            let w = wrapSize.w;
            let h = w / videoAspect;
            if (h > wrapSize.h) {
                h = wrapSize.h;
                w = h * videoAspect;
            }
            return { width: `${Math.round(w)}px`, height: `${Math.round(h)}px` };
        }
        return {
            aspectRatio: videoAspect,
            width: `min(100%, calc((100dvh - 230px) * ${videoAspect}))`,
        };
    }, [wrapSize, videoAspect]);

    const vbH = 1000;
    const vbW = Math.max(300, Math.round(1000 * videoAspect));

    const progress = Math.max(0, Math.min(100, track?.progress || 0));
    const fps = track?.fps || meta?.fps || 30;
    const frameStepMs = 1000 / fps;
    const missingFrames = useMemo(() => track?.frames?.filter((item) => !item.box) || [], [track?.frames]);
    const totalFrameCount = track?.frames?.length || track?.totalFrames || Math.max(0, Math.round(((end - start) * fps) / 1000));
    const currentFrameIndex = Math.max(1, Math.min(Math.max(1, totalFrameCount), Math.round(((time - start) * fps) / 1000) + 1));
    const hasSucceeded = track?.status === "succeeded";
    const showErrorCard = !busy && Boolean(trackError) && !hasSucceeded;
    const pipelineIdx = resolvePipelineStage(track?.phase);
    const phase =
        ({
            preparing: "正在准备视频",
            extracting: "正在读取视频画面",
            loading: "正在加载识别引擎",
            segmenting: `正在识别${label}轮廓`,
            tracking: `正在逐帧跟踪${label}`,
            saving: "正在生成全片蒙版",
        } as Record<string, string>)[track?.phase || ""] || `正在识别并跟踪${label}`;

    const headerBadge = busy
        ? { tone: "running", text: "实时追踪中" }
        : hasSucceeded
          ? { tone: "ready", text: "全片已锁定" }
          : showErrorCard
            ? { tone: "error", text: "需要重试" }
            : { tone: "idle", text: "等待选区" };

    const hudBox = activeFrame?.box;
    const hudLeft = hudBox ? Math.max(3, Math.min(76, hudBox.x * 100)) : 0;
    const hudTop = hudBox ? Math.max(3, Math.min(88, hudBox.y * 100 - 6.5)) : 0;

    return (
        <AppModal
            open={open}
            onCancel={onCancel}
            centered
            flush
            footer={null}
            title={null}
            closable={false}
            width="calc(100vw - 32px)"
            className="vt-modal"
            destroyOnHidden
        >
            <div
                className="vt-editor"
                onKeyDown={(event) => {
                    if ((event.target as HTMLElement).closest("input, textarea, select, [role=slider]")) return;
                    if (event.code === "Space" && !(event.target as HTMLElement).closest("button")) {
                        event.preventDefault();
                        play();
                    }
                    if ((event.key === "ArrowLeft" || event.key === "ArrowRight") && meta?.fps) {
                        event.preventDefault();
                        seek(time + (event.key === "ArrowLeft" ? -1 : 1) * (event.shiftKey ? 1000 : 1000 / meta.fps));
                    }
                }}
            >
                <header className="vt-header">
                    <div className="vt-header-title">
                        <span className="vt-header-icon" aria-hidden="true">
                            <Scan size={16} />
                        </span>
                        <strong>选定要替换的{label}</strong>
                        <span className="vt-header-badge" data-tone={headerBadge.tone}>
                            <i aria-hidden="true" />
                            {headerBadge.text}
                        </span>
                    </div>
                    <button type="button" className="vt-close-btn" aria-label="关闭框选" onClick={onCancel}>
                        <X size={16} />
                    </button>
                </header>

                <div className="vt-body">
                    <section className="vt-preview">
                        <div className="vt-stage-wrap" ref={stageWrapRef}>
                            <div
                                className="vt-stage"
                                role="group"
                                aria-label={`点击或框选${label}`}
                                tabIndex={0}
                                data-busy={busy ? "true" : "false"}
                                data-locked={activeFrame?.box ? "true" : "false"}
                                style={stageStyle}
                                onPointerDown={(event) => {
                                    if (busy || !meta?.available || event.button !== 0) return;
                                    event.preventDefault();
                                    playSeqRef.current++;
                                    video.current?.pause();
                                    origin.current = point(event);
                                    event.currentTarget.setPointerCapture(event.pointerId);
                                }}
                                onPointerMove={(event) => {
                                    if (!origin.current) return;
                                    const p = point(event);
                                    const o = origin.current;
                                    setDraft({
                                        x: Math.min(p.x, o.x),
                                        y: Math.min(p.y, o.y),
                                        w: Math.abs(p.x - o.x),
                                        h: Math.abs(p.y - o.y),
                                    });
                                }}
                                onPointerCancel={() => {
                                    origin.current = null;
                                    setDraft(null);
                                }}
                                onPointerUp={(event) => {
                                    const o = origin.current;
                                    origin.current = null;
                                    if (!o) return;
                                    event.currentTarget.releasePointerCapture(event.pointerId);
                                    const p = point(event);
                                    const selection = {
                                        x: Math.min(p.x, o.x),
                                        y: Math.min(p.y, o.y),
                                        w: Math.abs(p.x - o.x),
                                        h: Math.abs(p.y - o.y),
                                    };
                                    const rawMs = Math.round((video.current?.currentTime || 0) * 1000);
                                    const at = Math.max(start, Math.min(Math.max(start, end - 1), rawMs));
                                    setPulse(o);
                                    if (selection.w >= 0.02 && selection.h >= 0.02) void run({ frameMs: at, box: selection });
                                    else void run({ frameMs: at, point: o });
                                    setDraft(null);
                                }}
                            >
                                <video
                                    ref={video}
                                    src={src}
                                    muted
                                    playsInline
                                    preload="auto"
                                    onLoadedMetadata={(event) => {
                                        const el = event.currentTarget;
                                        if (el.videoWidth > 0 && el.videoHeight > 0) {
                                            setNaturalAspect(el.videoWidth / el.videoHeight);
                                        }
                                        const targetSec = pendingReloadSeekRef.current ?? start / 1000;
                                        el.currentTime = targetSec;
                                        setPlaybackError("");
                                        onMeta?.({
                                            width: el.videoWidth,
                                            height: el.videoHeight,
                                            durationMs: Math.round(el.duration * 1000),
                                        });
                                        if (pendingReloadSeekRef.current !== null) {
                                            pendingReloadSeekRef.current = null;
                                            void safePlay();
                                        }
                                    }}
                                    onSeeked={(event) => {
                                        setTime(event.currentTarget.currentTime * 1000);
                                        setBuffering(false);
                                    }}
                                    onPlay={() => {
                                        setPlaying(true);
                                        setPlaybackError("");
                                    }}
                                    onPlaying={() => {
                                        setPlaying(true);
                                        setBuffering(false);
                                        setPlaybackError("");
                                    }}
                                    onPause={() => {
                                        setPlaying(false);
                                        setBuffering(false);
                                    }}
                                    onEnded={() => {
                                        setPlaying(false);
                                        setBuffering(false);
                                        if (end > start) setTime(Math.max(start, end - 1));
                                    }}
                                    onWaiting={() => setBuffering(true)}
                                    onCanPlay={() => {
                                        setBuffering(false);
                                        setPlaybackError("");
                                    }}
                                    onError={() => {
                                        setPlaying(false);
                                        setBuffering(false);
                                        setPlaybackError("视频流加载异常，请点击重新加载播放");
                                    }}
                                />

                                <svg className="vt-mask" viewBox={`0 0 ${vbW} ${vbH}`} preserveAspectRatio="none" aria-hidden="true">
                                    <defs>
                                        <linearGradient id={gradFillId} x1="0%" y1="0%" x2="100%" y2="100%">
                                            <stop offset="0%" stopColor="rgba(16, 185, 129, 0.24)" />
                                            <stop offset="100%" stopColor="rgba(52, 211, 153, 0.08)" />
                                        </linearGradient>
                                        <linearGradient id={bracketGradId} x1="0%" y1="0%" x2="100%" y2="100%">
                                            <stop offset="0%" stopColor="#6ee7b7" />
                                            <stop offset="55%" stopColor="#34d399" />
                                            <stop offset="100%" stopColor="#38bdf8" />
                                        </linearGradient>
                                        <filter id={glowFilterId} x="-15%" y="-15%" width="130%" height="130%">
                                            <feGaussianBlur stdDeviation="4" result="blur" />
                                            <feMerge>
                                                <feMergeNode in="blur" />
                                                <feMergeNode in="SourceGraphic" />
                                            </feMerge>
                                        </filter>
                                    </defs>

                                    {activeFrame?.polygons.map((polygon, i) => {
                                        const pts = polygon.map(([x, y]) => `${(x * vbW).toFixed(1)},${(y * vbH).toFixed(1)}`).join(" ");
                                        return (
                                            <g key={i} className={livePreview ? "vt-contour-group is-preview" : "vt-contour-group"}>
                                                <polygon className="vt-contour-glow" points={pts} filter={`url(#${glowFilterId})`} />
                                                <polygon className="vt-contour-main" points={pts} fill={`url(#${gradFillId})`} />
                                                <polygon className="vt-contour-flow" points={pts} />
                                            </g>
                                        );
                                    })}

                                    {activeFrame?.box ? (() => {
                                        const bx = activeFrame.box.x * vbW;
                                        const by = activeFrame.box.y * vbH;
                                        const bw = activeFrame.box.w * vbW;
                                        const bh = activeFrame.box.h * vbH;
                                        const ticks = buildMidTicks(bx, by, bw, bh);
                                        return (
                                            <g className={livePreview ? "vt-lock-group is-preview" : "vt-lock-group"}>
                                                <rect className="vt-target-box" x={bx} y={by} width={bw} height={bh} rx={4} />
                                                <path
                                                    className="vt-corner-bracket"
                                                    d={buildCornerBrackets(bx, by, bw, bh)}
                                                    stroke={`url(#${bracketGradId})`}
                                                />
                                                {ticks ? <path className="vt-box-tick" d={ticks} /> : null}
                                            </g>
                                        );
                                    })() : null}

                                    {draft ? (() => {
                                        const dx = draft.x * vbW;
                                        const dy = draft.y * vbH;
                                        const dw = draft.w * vbW;
                                        const dh = draft.h * vbH;
                                        return (
                                            <g className="vt-draft-group">
                                                <rect className="vt-box" x={dx} y={dy} width={dw} height={dh} rx={4} />
                                                <path className="vt-corner-bracket is-draft" d={buildCornerBrackets(dx, dy, dw, dh)} />
                                            </g>
                                        );
                                    })() : null}
                                </svg>

                                {activeFrame?.box ? (
                                    <span
                                        className={livePreview ? "vt-lock-hud is-preview" : "vt-lock-hud"}
                                        style={{ left: `${hudLeft}%`, top: `${hudTop}%` }}
                                        aria-hidden="true"
                                    >
                                        <i />
                                        {livePreview ? "实时预览" : `${label}锁定 · LIVE`}
                                    </span>
                                ) : null}

                                {busy ? (
                                    <div className="vt-scan-overlay" aria-hidden="true">
                                        <div className="vt-scan-beam" />
                                        <span className="vt-viewfinder" />
                                        <div className="vt-stage-running-pill">
                                            <i />
                                            <span>{phase}</span>
                                            <b>{progress}%</b>
                                            {track?.totalFrames ? (
                                                <small>
                                                    {track.processedFrames || 0}/{track.totalFrames} 帧
                                                </small>
                                            ) : null}
                                            <small className="vt-pill-time">{elapsedClock(elapsedSec)}</small>
                                        </div>
                                    </div>
                                ) : null}

                                {!track && !busy && !trackError ? (
                                    <span className="vt-hint">
                                        <span className="vt-hint-reticle" aria-hidden="true">
                                            <Crosshair size={18} />
                                        </span>
                                        <strong>点一下{label}</strong>
                                        <small>也可以直接拖动框选完整轮廓</small>
                                    </span>
                                ) : null}

                                {pulse ? (
                                    <span className="vt-pulse" style={{ left: `${pulse.x * 100}%`, top: `${pulse.y * 100}%` }} aria-hidden="true">
                                        <i />
                                        <b />
                                    </span>
                                ) : null}

                                {buffering && !playbackError ? (
                                    <span className="vt-buffering-pill" role="status">
                                        <i />
                                        正在缓冲画面…
                                    </span>
                                ) : null}

                                {track ? (
                                    <span
                                        className="vt-frame-status"
                                        data-tone={activeFrame?.box ? (livePreview ? "preview" : "detected") : activeFrame ? "missing" : "pending"}
                                    >
                                        <i aria-hidden="true" />
                                        {activeFrame?.box
                                            ? livePreview
                                                ? `实时预览：已锁定${label}`
                                                : `已识别${label}`
                                            : activeFrame
                                              ? `此帧未识别到${label}，可暂停补选`
                                              : busy
                                                ? "等待当前画面结果…"
                                                : "此画面没有跟踪结果"}
                                        <small>F{String(currentFrameIndex).padStart(3, "0")}</small>
                                    </span>
                                ) : null}

                                {playbackError ? (
                                    <div className="vt-playback-banner" role="alert">
                                        <AlertCircle size={14} aria-hidden="true" />
                                        <span>{playbackError}</span>
                                        <button type="button" className="vt-playback-reload" onClick={reloadVideo}>
                                            <RefreshCw size={12} />
                                            重新加载播放
                                        </button>
                                    </div>
                                ) : null}
                            </div>
                        </div>

                        <div className="vt-timeline">
                            <div className="vt-transport">
                                <button
                                    type="button"
                                    className="vt-btn-play"
                                    aria-label={playing ? "暂停视频" : "播放视频"}
                                    onClick={play}
                                    disabled={!meta}
                                >
                                    {playing ? <Pause size={16} /> : <Play size={16} />}
                                </button>
                                <button
                                    type="button"
                                    className="vt-btn-step"
                                    aria-label="上一帧"
                                    onClick={() => seek(time - frameStepMs)}
                                    disabled={!meta}
                                >
                                    <ChevronLeft size={15} />
                                </button>
                                <button
                                    type="button"
                                    className="vt-btn-step"
                                    aria-label="下一帧"
                                    onClick={() => seek(time + frameStepMs)}
                                    disabled={!meta}
                                >
                                    <ChevronRight size={15} />
                                </button>
                            </div>

                            <div className="vt-scrubber">
                                <div className="vt-coverage-track" data-running={busy ? "true" : "false"} aria-hidden="true">
                                    {coverageSegments.map((seg, idx) => (
                                        <span
                                            key={idx}
                                            className={seg.detected ? "vt-coverage-seg is-hit" : "vt-coverage-seg is-miss"}
                                            style={{ left: `${seg.startPct}%`, width: `${Math.max(0.4, seg.widthPct)}%` }}
                                        />
                                    ))}
                                </div>
                                <Slider
                                    ariaLabelForHandle="视频进度"
                                    min={start}
                                    max={Math.max(start + 1, end - 1)}
                                    step={meta?.fps ? 1000 / meta.fps : 1}
                                    value={time}
                                    onChange={seek}
                                    disabled={!meta}
                                    tooltip={{ formatter: (val) => clock((val || start) - start) }}
                                />
                            </div>

                            <div className="vt-timecode">
                                <span>
                                    {clock(time - start)} / {clock(end - start)}
                                </span>
                                <small className="vt-frame-chip">
                                    F {String(currentFrameIndex).padStart(3, "0")}
                                    {totalFrameCount > 0 ? `/${totalFrameCount}` : ""}
                                </small>
                            </div>

                            <small className="vt-shortcuts">
                                <kbd>空格</kbd> 播放 <kbd>←</kbd>
                                <kbd>→</kbd> 逐帧 <kbd>Shift</kbd> 跳 1 秒
                            </small>
                        </div>
                    </section>

                    <aside className="vt-sidebar">
                        <ol className="vt-steps">
                            <li data-complete="true">
                                <span className="vt-step-node">
                                    <Check size={13} />
                                </span>
                                <span>参考视频已上传</span>
                            </li>
                            <li data-active={(!track || busy) && !hasSucceeded ? "true" : "false"} data-complete={hasSucceeded ? "true" : undefined}>
                                <span className="vt-step-node">
                                    {hasSucceeded ? <Check size={13} /> : <MousePointer2 size={13} />}
                                </span>
                                <span>点选{label}，识别完整轮廓</span>
                            </li>
                            <li data-active={hasSucceeded ? "true" : "false"}>
                                <span className="vt-step-node">
                                    <Scan size={13} />
                                </span>
                                <span>检查全片，完成框选</span>
                            </li>
                        </ol>

                        <p className="vt-side-tip">点选不准确时，直接框住完整{label}；也可换一帧补选同一个目标。</p>

                        {busy ? (
                            <div role="status" className="vt-status vt-running-card">
                                <div className="vt-running-ambient" aria-hidden="true" />
                                <div className="vt-running-head">
                                    <span className="vt-orbital" aria-hidden="true">
                                        <i className="vt-orbital-outer" />
                                        <i className="vt-orbital-inner" />
                                        <Sparkles size={13} />
                                    </span>
                                    <div className="vt-running-meta">
                                        <strong>{phase}</strong>
                                        <small>已耗时 {elapsedClock(elapsedSec)}</small>
                                    </div>
                                    <span className="vt-running-pct">{progress}%</span>
                                </div>

                                <div className="vt-progress-track" aria-hidden="true">
                                    <div className="vt-progress-fill" style={{ width: `${Math.max(4, progress)}%` }}>
                                        <i />
                                    </div>
                                </div>

                                <div className="vt-pipeline" aria-label="跟踪阶段">
                                    {PIPELINE_STAGES.map((stage, idx) => (
                                        <span
                                            key={stage.key}
                                            className="vt-pipe-step"
                                            data-state={idx < pipelineIdx ? "done" : idx === pipelineIdx ? "active" : "todo"}
                                        >
                                            <i aria-hidden="true" />
                                            {stage.label}
                                        </span>
                                    ))}
                                </div>

                                <div className="vt-running-foot">
                                    <span>{track?.totalFrames ? `已处理 ${track.processedFrames || 0} / ${track.totalFrames} 帧` : "正在准备全片跟踪…"}</span>
                                    {pollInterrupted ? <span className="vt-reconnect-pill">连接波动，正在自动重连…</span> : null}
                                    <span>可拖动时间轴实时预览已处理画面。</span>
                                </div>

                                <button type="button" className="vt-btn-ghost" onClick={cancelTracking}>
                                    <X size={13} />
                                    取消跟踪
                                </button>
                            </div>
                        ) : null}

                        {showErrorCard ? (
                            <div role="alert" className="vt-error">
                                <div className="vt-error-head">
                                    <span className="vt-error-icon" aria-hidden="true">
                                        <AlertCircle size={15} />
                                    </span>
                                    <strong>未完成{label}跟踪</strong>
                                </div>
                                <p>{trackError}</p>
                                {lastPrompt ? (
                                    <button type="button" className="vt-btn-secondary" onClick={() => void run(lastPrompt)}>
                                        <RotateCcw size={14} />
                                        重试跟踪
                                    </button>
                                ) : null}
                            </div>
                        ) : null}

                        {!busy && hasSucceeded ? (
                            <div role="status" className="vt-status vt-complete-card">
                                <div className="vt-complete-head">
                                    <span className="vt-complete-icon" aria-hidden="true">
                                        <Check size={15} />
                                    </span>
                                    <strong>全片跟踪已完成</strong>
                                </div>

                                <div className="vt-metrics">
                                    <div className="vt-metric">
                                        <small>已检测帧数</small>
                                        <b>{track.frames?.length || 0}</b>
                                    </div>
                                    <div className={missingFrames.length ? "vt-metric is-warn" : "vt-metric is-ok"}>
                                        <small>未识别帧数</small>
                                        <b>{missingFrames.length}</b>
                                    </div>
                                </div>

                                <div className={activeFrame?.polygons.length ? "vt-current-chip is-hit" : "vt-current-chip is-miss"}>
                                    <i aria-hidden="true" />
                                    {activeFrame?.polygons.length ? `当前画面已识别${label}` : "当前画面没有识别到目标"}
                                </div>

                                {missingFrames.length ? (
                                    <button
                                        type="button"
                                        className="vt-btn-secondary is-warn"
                                        onClick={() =>
                                            seek((missingFrames.find((item) => item.frameMs > time + 1000 / (meta?.fps || 24)) || missingFrames[0]).frameMs)
                                        }
                                    >
                                        <AlertCircle size={14} />
                                        检查未识别画面
                                    </button>
                                ) : null}

                                <span className="vt-complete-tip">播放检查绿色范围；目标出现却没有绿框时，暂停并框住完整{label}补选。</span>

                                <div className="vt-complete-actions">
                                    <button type="button" className="vt-btn-secondary" onClick={replayFromStart}>
                                        <Play size={14} />
                                        从头检查全片
                                    </button>
                                    <button
                                        type="button"
                                        className="vt-btn-ghost"
                                        onClick={() => {
                                            setTrack(null);
                                            setTrackError("");
                                            setPulse(null);
                                        }}
                                    >
                                        <RotateCcw size={14} />
                                        重新选择
                                    </button>
                                </div>
                            </div>
                        ) : null}

                        {!busy && !showErrorCard && !hasSucceeded ? (
                            <div className="vt-guide-card">
                                <span className="vt-guide-icon" aria-hidden="true">
                                    <Crosshair size={16} />
                                </span>
                                <strong>点击或框选{label}</strong>
                                <span>系统将自动识别完整轮廓，并在整段视频中逐帧实时追踪。</span>
                            </div>
                        ) : null}

                        <footer>
                            <span className="vt-footer-hint">
                                {hasSucceeded ? "检查目标每次出场后，确认选区" : busy ? "完成全片跟踪后可确认" : `先在画面中框住完整${label}`}
                            </span>
                            <Button
                                type="primary"
                                block
                                className="vt-btn-primary"
                                disabled={busy || !hasSucceeded || !track?.frames?.some((item) => item.box)}
                                onClick={finish}
                            >
                                {busy ? "正在实时跟踪…" : `确认${label}选区`}
                            </Button>
                        </footer>
                    </aside>
                </div>
            </div>
        </AppModal>
    );
}
