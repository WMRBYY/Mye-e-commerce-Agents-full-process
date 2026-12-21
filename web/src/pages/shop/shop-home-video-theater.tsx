import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import {
    ArrowLeft,
    Clapperboard,
    Copy,
    FastForward,
    Heart,
    Maximize2,
    Minimize2,
    Pause,
    Play,
    Rewind,
    Sparkles,
    Volume2,
    VolumeX,
} from "lucide-react";
import {
    useCallback,
    useEffect,
    useRef,
    useState,
    type MouseEvent,
    type PointerEvent as ReactPointerEvent,
    type WheelEvent,
} from "react";
import { createPortal } from "react-dom";

import { BrandLogoFrame } from "@/components/brand/brand-logo";
import { useAppearanceStore } from "@/stores/use-appearance-store";

import {
    showcaseAssetUrl,
    type HomeShowcaseVideo,
} from "./shop-home-showcase-data";

function formatTime(sec: number): string {
    if (!Number.isFinite(sec) || sec < 0) return "00:00";
    const s = Math.floor(sec);
    const m = Math.floor(s / 60);
    const r = s % 60;
    return `${String(m).padStart(2, "0")}:${String(r).padStart(2, "0")}`;
}

type HudState = {
    id: number;
    icon: "play" | "pause" | "rewind" | "forward" | "mute" | "unmute";
    label?: string;
} | null;

export type ShopHomeVideoTheaterProps = {
    videos: HomeShowcaseVideo[];
    activeIndex: number;
    likedIds: ReadonlySet<string>;
    onClose: () => void;
    onSelectIndex: (nextIndex: number) => void;
    onToggleLike: (id: string) => void;
    onCopyPrompt: (video: HomeShowcaseVideo) => void;
    onCreateWithFormat: (video: HomeShowcaseVideo) => void;
};

export function ShopHomeVideoTheater({
    videos,
    activeIndex,
    likedIds,
    onClose,
    onSelectIndex,
    onToggleLike,
    onCopyPrompt,
    onCreateWithFormat,
}: ShopHomeVideoTheaterProps) {
    const reduced = useReducedMotion();
    const brand = useAppearanceStore((state) => state.appearance.brandName) || "MeiyeAI";

    const rootRef = useRef<HTMLDivElement>(null);
    const videoRef = useRef<HTMLVideoElement>(null);
    const scrubRef = useRef<HTMLDivElement>(null);
    const stripRef = useRef<HTMLDivElement>(null);
    const idleTimerRef = useRef<number>(0);
    const wheelLockRef = useRef(0);
    const pendingRestoreRef = useRef<{ time: number; playing: boolean; muted: boolean; volume: number } | null>(null);

    const [playing, setPlaying] = useState(true);
    const [muted, setMuted] = useState(false);
    const [needsUnmutePrompt, setNeedsUnmutePrompt] = useState(false);
    const [volume, setVolume] = useState(0.85);
    const [currentTime, setCurrentTime] = useState(0);
    const [duration, setDuration] = useState(0);
    const [bufferedEnd, setBufferedEnd] = useState(0);
    const [quality, setQuality] = useState<"1080P" | "720P">("1080P");
    const [resMenuOpen, setResMenuOpen] = useState(false);
    const [isFullscreen, setIsFullscreen] = useState(false);
    const [chromeVisible, setChromeVisible] = useState(true);
    const [dragging, setDragging] = useState(false);
    const [hoverRatio, setHoverRatio] = useState<number | null>(null);
    const [hud, setHud] = useState<HudState>(null);
    const hudCounterRef = useRef(0);

    const open = activeIndex >= 0 && activeIndex < videos.length;
    const video = open ? videos[activeIndex] : null;
    const liked = video ? likedIds.has(video.id) : false;

    const activeSource = video
        ? video.sources.find((s) => s.label === quality) || video.sources[0]
        : null;

    const triggerHud = useCallback((icon: NonNullable<HudState>["icon"], label?: string) => {
        hudCounterRef.current += 1;
        const id = hudCounterRef.current;
        setHud({ id, icon, label });
        window.setTimeout(() => {
            setHud((cur) => (cur?.id === id ? null : cur));
        }, 620);
    }, []);

    const revealChrome = useCallback(() => {
        setChromeVisible(true);
        window.clearTimeout(idleTimerRef.current);
        idleTimerRef.current = window.setTimeout(() => {
            if (videoRef.current && !videoRef.current.paused && !resMenuOpen && !dragging) {
                setChromeVisible(false);
            }
        }, 3200);
    }, [resMenuOpen, dragging]);

    // 切换剧集时重置进度、平滑滚动缩略图条并尝试自动播放
    useEffect(() => {
        if (!open || !video) return;
        setCurrentTime(0);
        setDuration(video.durationSec);
        setBufferedEnd(0);
        setResMenuOpen(false);
        setChromeVisible(true);

        const strip = stripRef.current;
        const activeBtn = strip?.querySelector<HTMLElement>(`[data-index="${activeIndex}"]`);
        activeBtn?.scrollIntoView({ behavior: reduced ? "auto" : "smooth", inline: "center", block: "nearest" });
    }, [open, activeIndex, video, reduced]);

    // 自动播放（浏览器拦截有声自动播放时自动静音起播，绝不卡住）
    useEffect(() => {
        if (!open || !videoRef.current || !activeSource) return;
        const el = videoRef.current;
        el.volume = volume;
        el.muted = muted;

        const restore = pendingRestoreRef.current;
        if (restore) {
            const onReady = () => {
                el.currentTime = Math.min(restore.time, el.duration || restore.time);
                el.volume = restore.volume;
                el.muted = restore.muted;
                pendingRestoreRef.current = null;
                if (restore.playing) {
                    void el.play().catch(() => undefined);
                }
            };
            el.addEventListener("loadedmetadata", onReady, { once: true });
            return () => el.removeEventListener("loadedmetadata", onReady);
        }

        const attemptPlay = async () => {
            try {
                await el.play();
                setPlaying(true);
                setNeedsUnmutePrompt(false);
            } catch {
                el.muted = true;
                setMuted(true);
                setNeedsUnmutePrompt(true);
                try {
                    await el.play();
                    setPlaying(true);
                } catch {
                    setPlaying(false);
                }
            }
        };
        void attemptPlay();
        revealChrome();
    }, [open, activeIndex, activeSource?.path]); // eslint-disable-line react-hooks/exhaustive-deps

    // 锁住背景滚动 & 监听 Fullscreen 变化
    useEffect(() => {
        if (!open) return;
        const prevOverflow = document.body.style.overflow;
        document.body.style.overflow = "hidden";
        const onFsChange = () => {
            setIsFullscreen(Boolean(document.fullscreenElement));
        };
        document.addEventListener("fullscreenchange", onFsChange);
        return () => {
            document.body.style.overflow = prevOverflow;
            document.removeEventListener("fullscreenchange", onFsChange);
            window.clearTimeout(idleTimerRef.current);
        };
    }, [open]);

    const togglePlay = useCallback(() => {
        const el = videoRef.current;
        if (!el) return;
        if (el.paused) {
            void el.play().catch(() => undefined);
            triggerHud("play");
        } else {
            el.pause();
            triggerHud("pause");
        }
        revealChrome();
    }, [triggerHud, revealChrome]);

    const seekBy = useCallback((deltaSec: number) => {
        const el = videoRef.current;
        if (!el) return;
        const max = Number.isFinite(el.duration) && el.duration > 0 ? el.duration : duration;
        el.currentTime = Math.max(0, Math.min(max, el.currentTime + deltaSec));
        setCurrentTime(el.currentTime);
        triggerHud(deltaSec < 0 ? "rewind" : "forward", deltaSec < 0 ? `${deltaSec}s` : `+${deltaSec}s`);
        revealChrome();
    }, [duration, triggerHud, revealChrome]);

    const toggleMute = useCallback(() => {
        const el = videoRef.current;
        if (!el) return;
        const nextMuted = !el.muted;
        el.muted = nextMuted;
        setMuted(nextMuted);
        if (!nextMuted && el.volume === 0) {
            el.volume = 0.7;
            setVolume(0.7);
        }
        if (!nextMuted) setNeedsUnmutePrompt(false);
        triggerHud(nextMuted ? "mute" : "unmute");
        revealChrome();
    }, [triggerHud, revealChrome]);

    const toggleFullscreen = useCallback(() => {
        if (!rootRef.current) return;
        if (document.fullscreenElement) {
            void document.exitFullscreen().catch(() => undefined);
        } else {
            void rootRef.current.requestFullscreen?.().catch(() => undefined);
        }
        revealChrome();
    }, [revealChrome]);

    const switchVideo = useCallback(
        (delta: number) => {
            if (!videos.length) return;
            const next = (activeIndex + delta + videos.length) % videos.length;
            if (next !== activeIndex) onSelectIndex(next);
        },
        [activeIndex, videos.length, onSelectIndex],
    );

    const switchQuality = (next: "1080P" | "720P") => {
        setResMenuOpen(false);
        if (next === quality || !videoRef.current) return;
        const el = videoRef.current;
        pendingRestoreRef.current = {
            time: el.currentTime,
            playing: !el.paused,
            muted: el.muted,
            volume: el.volume,
        };
        setQuality(next);
        revealChrome();
    };

    // 键盘全控制：Space/K 播放暂停、←/→ 快退快进、↑/↓ 切换视频、M 静音、F 全屏、Esc 退出
    useEffect(() => {
        if (!open) return;
        const onKey = (event: KeyboardEvent) => {
            const target = event.target as HTMLElement | null;
            if (target && (target.tagName === "INPUT" || target.tagName === "TEXTAREA")) return;

            if (event.key === "Escape") {
                if (resMenuOpen) {
                    setResMenuOpen(false);
                    return;
                }
                if (!document.fullscreenElement) {
                    event.preventDefault();
                    onClose();
                }
            } else if (event.key === " " || event.key === "k" || event.key === "K") {
                event.preventDefault();
                togglePlay();
            } else if (event.key === "ArrowLeft") {
                event.preventDefault();
                seekBy(-5);
            } else if (event.key === "ArrowRight") {
                event.preventDefault();
                seekBy(5);
            } else if (event.key === "ArrowUp" || event.key === "PageUp") {
                event.preventDefault();
                switchVideo(-1);
            } else if (event.key === "ArrowDown" || event.key === "PageDown") {
                event.preventDefault();
                switchVideo(1);
            } else if (event.key === "m" || event.key === "M") {
                event.preventDefault();
                toggleMute();
            } else if (event.key === "f" || event.key === "F") {
                event.preventDefault();
                toggleFullscreen();
            }
        };
        document.addEventListener("keydown", onKey);
        return () => document.removeEventListener("keydown", onKey);
    }, [open, resMenuOpen, onClose, togglePlay, seekBy, switchVideo, toggleMute, toggleFullscreen]);

    // 滚轮切换视频（顶部缩略图条横向滚动除外）
    const onStageWheel = (event: WheelEvent<HTMLDivElement>) => {
        if ((event.target as HTMLElement).closest(".sh-theater-strip")) return;
        const now = Date.now();
        if (now - wheelLockRef.current < 480) return;
        if (Math.abs(event.deltaY) < 28) return;
        wheelLockRef.current = now;
        switchVideo(event.deltaY > 0 ? 1 : -1);
    };

    // 进度条拖拽 / 点击定位
    const ratioFromClientX = (clientX: number) => {
        const rect = scrubRef.current?.getBoundingClientRect();
        if (!rect || rect.width <= 0) return 0;
        return Math.max(0, Math.min(1, (clientX - rect.left) / rect.width));
    };

    const onScrubPointerDown = (event: ReactPointerEvent<HTMLDivElement>) => {
        event.stopPropagation();
        event.currentTarget.setPointerCapture(event.pointerId);
        setDragging(true);
        const ratio = ratioFromClientX(event.clientX);
        setHoverRatio(ratio);
        const max = duration || videoRef.current?.duration || 0;
        const t = ratio * max;
        if (videoRef.current && max > 0) videoRef.current.currentTime = t;
        setCurrentTime(t);
        revealChrome();
    };

    const onScrubPointerMove = (event: ReactPointerEvent<HTMLDivElement>) => {
        const ratio = ratioFromClientX(event.clientX);
        setHoverRatio(ratio);
        if (!dragging) return;
        const max = duration || videoRef.current?.duration || 0;
        const t = ratio * max;
        if (videoRef.current && max > 0) videoRef.current.currentTime = t;
        setCurrentTime(t);
    };

    const onScrubPointerUp = (event: ReactPointerEvent<HTMLDivElement>) => {
        if (dragging) {
            event.currentTarget.releasePointerCapture(event.pointerId);
            setDragging(false);
        }
    };

    const onStageClick = (event: MouseEvent<HTMLDivElement>) => {
        if (event.target !== event.currentTarget && !(event.target as HTMLElement).classList.contains("sh-theater-video")) {
            return;
        }
        setResMenuOpen(false);
        togglePlay();
    };

    if (typeof document === "undefined") return null;

    const progressPct = duration > 0 ? Math.max(0, Math.min(100, (currentTime / duration) * 100)) : 0;
    const bufferedPct = duration > 0 ? Math.max(0, Math.min(100, (bufferedEnd / duration) * 100)) : 0;

    return createPortal(
        <AnimatePresence>
            {video && activeSource ? (
                <motion.div
                    key="sh-theater-root"
                    ref={rootRef}
                    className="sh-theater"
                    data-chrome={chromeVisible || !playing ? "visible" : "hidden"}
                    role="dialog"
                    aria-modal="true"
                    aria-label={video.title}
                    initial={reduced ? false : { opacity: 0, scale: 0.985 }}
                    animate={{ opacity: 1, scale: 1 }}
                    exit={reduced ? { opacity: 0 } : { opacity: 0, scale: 0.985 }}
                    transition={{ duration: 0.24, ease: [0.22, 1, 0.36, 1] }}
                    onPointerMove={revealChrome}
                    onWheel={onStageWheel}
                >
                    {/* 全屏视频背景舞台 */}
                    <div className="sh-theater-stage" onClick={onStageClick}>
                        <AnimatePresence mode="wait" initial={false}>
                            <motion.div
                                key={video.id}
                                className="sh-theater-video-wrap"
                                initial={reduced ? false : { opacity: 0, scale: 1.02 }}
                                animate={{ opacity: 1, scale: 1 }}
                                exit={reduced ? { opacity: 0 } : { opacity: 0, scale: 0.985 }}
                                transition={{ duration: 0.28, ease: [0.22, 1, 0.36, 1] }}
                            >
                                <video
                                    ref={videoRef}
                                    className="sh-theater-video"
                                    src={showcaseAssetUrl(activeSource.path)}
                                    poster={showcaseAssetUrl(video.posterPath)}
                                    playsInline
                                    loop
                                    preload="auto"
                                    onPlay={() => setPlaying(true)}
                                    onPause={() => {
                                        setPlaying(false);
                                        setChromeVisible(true);
                                    }}
                                    onLoadedMetadata={(e) => {
                                        const d = e.currentTarget.duration;
                                        if (Number.isFinite(d) && d > 0) setDuration(d);
                                    }}
                                    onTimeUpdate={(e) => {
                                        if (dragging) return;
                                        const el = e.currentTarget;
                                        setCurrentTime(el.currentTime);
                                        if (el.buffered.length > 0) {
                                            setBufferedEnd(el.buffered.end(el.buffered.length - 1));
                                        }
                                    }}
                                />
                            </motion.div>
                        </AnimatePresence>
                    </div>

                    <div className="sh-theater-vignette" aria-hidden />

                    {/* 自动播放被浏览器策略静音时的一键开启声音提示 */}
                    <AnimatePresence>
                        {needsUnmutePrompt && muted ? (
                            <motion.button
                                key="unmute-pill"
                                type="button"
                                className="sh-theater-unmute-pill"
                                initial={{ opacity: 0, y: -10 }}
                                animate={{ opacity: 1, y: 0 }}
                                exit={{ opacity: 0, y: -8 }}
                                onClick={toggleMute}
                            >
                                <Volume2 className="size-4" />
                                <span>已静音自动播放 · 点击开启声音</span>
                            </motion.button>
                        ) : null}
                    </AnimatePresence>

                    {/* 居中动画 HUD */}
                    <AnimatePresence>
                        {hud ? (
                            <motion.div
                                key={hud.id}
                                className="sh-theater-hud"
                                initial={{ opacity: 0, scale: 0.78 }}
                                animate={{ opacity: 1, scale: 1 }}
                                exit={{ opacity: 0, scale: 1.18 }}
                                transition={{ duration: 0.24, ease: [0.22, 1, 0.36, 1] }}
                            >
                                {hud.icon === "play" ? <Play className="size-7" fill="currentColor" /> : null}
                                {hud.icon === "pause" ? <Pause className="size-7" fill="currentColor" /> : null}
                                {hud.icon === "rewind" ? <Rewind className="size-6" /> : null}
                                {hud.icon === "forward" ? <FastForward className="size-6" /> : null}
                                {hud.icon === "mute" ? <VolumeX className="size-6" /> : null}
                                {hud.icon === "unmute" ? <Volume2 className="size-6" /> : null}
                                {hud.label ? <span>{hud.label}</span> : null}
                            </motion.div>
                        ) : null}
                    </AnimatePresence>

                    {/* 顶部栏：返回 + 作品切换缩略图条（还原图4） */}
                    <header className="sh-theater-top">
                        <button
                            type="button"
                            className="sh-theater-back"
                            onClick={onClose}
                            aria-label="返回"
                            title="关闭 (Esc)"
                        >
                            <ArrowLeft className="size-4" />
                        </button>

                        <div className="sh-theater-strip-wrap">
                            <div
                                ref={stripRef}
                                className="sh-theater-strip"
                                aria-label="切换视频"
                                onWheel={(e) => {
                                    if (stripRef.current && Math.abs(e.deltaY) > 0) {
                                        stripRef.current.scrollLeft += e.deltaY;
                                    }
                                }}
                            >
                                {videos.map((item, index) => {
                                    const active = index === activeIndex;
                                    return (
                                        <button
                                            key={item.id}
                                            type="button"
                                            data-index={index}
                                            data-active={active || undefined}
                                            className="sh-theater-thumb"
                                            onClick={() => onSelectIndex(index)}
                                            aria-label={`切换到 ${item.title}`}
                                        >
                                            <img src={showcaseAssetUrl(item.posterPath)} alt="" loading="lazy" />
                                            <span className="sh-theater-thumb-shade">
                                                <strong>{item.title}</strong>
                                                <small>{item.categoryLabel} · {item.durationText}</small>
                                            </span>
                                        </button>
                                    );
                                })}
                            </div>
                        </div>
                    </header>

                    {/* 底部作品名 + 进度条 + 控制栏（还原图4） */}
                    <footer className="sh-theater-bottom">
                        <div className="sh-theater-meta-row">
                            <AnimatePresence mode="wait" initial={false}>
                                <motion.div
                                    key={video.id}
                                    className="sh-theater-meta"
                                    initial={reduced ? false : { opacity: 0, y: 10 }}
                                    animate={{ opacity: 1, y: 0 }}
                                    exit={reduced ? { opacity: 0 } : { opacity: 0, y: -6 }}
                                    transition={{ duration: 0.24 }}
                                >
                                    <span className="sh-theater-badge">
                                        <Clapperboard className="size-3.5 text-lime-400" />
                                        <span>{video.badge}</span>
                                    </span>
                                    <div className="sh-theater-title-line">
                                        <h2>{video.title}</h2>
                                        <span>内容由 AI 生成</span>
                                    </div>
                                    <div className="sh-theater-author-row">
                                        <span className="sh-theater-brand-pill">
                                            <span className="sh-theater-brand-avatar">
                                                <BrandLogoFrame
                                                    className="grid place-items-center"
                                                    logoClassName="size-4 object-contain"
                                                    fallback={<Sparkles className="size-3 text-lime-400" />}
                                                />
                                            </span>
                                            <span>{brand}</span>
                                        </span>
                                        <button
                                            type="button"
                                            className="sh-theater-create-btn"
                                            onClick={() => onCreateWithFormat(video)}
                                        >
                                            <Sparkles className="size-3" />
                                            <span>用「{video.categoryLabel}」创作</span>
                                        </button>
                                    </div>
                                </motion.div>
                            </AnimatePresence>

                            <div className="sh-theater-social">
                                <button
                                    type="button"
                                    className="sh-modal-pill-btn"
                                    data-active={liked || undefined}
                                    onClick={() => onToggleLike(video.id)}
                                    aria-pressed={liked}
                                >
                                    <Heart className="size-3.5" fill={liked ? "currentColor" : "none"} />
                                    <span>{video.likes + (liked ? 1 : 0)}</span>
                                </button>
                                <button
                                    type="button"
                                    className="sh-modal-pill-btn"
                                    onClick={() => onCopyPrompt(video)}
                                    title="复制分镜提示词"
                                >
                                    <Copy className="size-3.5" />
                                    <span>复制脚本</span>
                                </button>
                            </div>
                        </div>

                        {/* 全宽可拖拽进度条 */}
                        <div
                            ref={scrubRef}
                            className="sh-theater-scrub"
                            data-dragging={dragging || undefined}
                            role="slider"
                            aria-label="播放进度"
                            aria-valuemin={0}
                            aria-valuemax={Math.round(duration)}
                            aria-valuenow={Math.round(currentTime)}
                            onPointerDown={onScrubPointerDown}
                            onPointerMove={onScrubPointerMove}
                            onPointerUp={onScrubPointerUp}
                            onPointerLeave={() => {
                                if (!dragging) setHoverRatio(null);
                            }}
                        >
                            {hoverRatio !== null ? (
                                <span
                                    className="sh-theater-scrub-tip"
                                    style={{ left: `${hoverRatio * 100}%` }}
                                >
                                    {formatTime(hoverRatio * duration)}
                                </span>
                            ) : null}
                            <div className="sh-theater-scrub-track">
                                <div className="sh-theater-scrub-buf" style={{ width: `${bufferedPct}%` }} />
                                <div className="sh-theater-scrub-fill" style={{ width: `${progressPct}%` }} />
                            </div>
                            <span className="sh-theater-scrub-thumb" style={{ left: `${progressPct}%` }} />
                        </div>

                        {/* 底部控制栏：左播放+时长，右音量+分辨率+全屏 */}
                        <div className="sh-theater-controls">
                            <div className="sh-theater-ctrl-left">
                                <button
                                    type="button"
                                    className="sh-theater-ctrl-btn"
                                    onClick={togglePlay}
                                    aria-label={playing ? "暂停" : "播放"}
                                    title="播放 / 暂停 (Space)"
                                >
                                    {playing ? (
                                        <Pause className="size-4" fill="currentColor" />
                                    ) : (
                                        <Play className="size-4" fill="currentColor" />
                                    )}
                                </button>
                                <span className="sh-theater-time">
                                    {formatTime(currentTime)} <em>/ {formatTime(duration)}</em>
                                </span>
                                <span className="sh-theater-hint-keys">
                                    Space 暂停 · ←/→ 快进 · ↑/↓ 切换 · M 静音
                                </span>
                            </div>

                            <div className="sh-theater-ctrl-right">
                                <div className="sh-theater-vol-group">
                                    <button
                                        type="button"
                                        className="sh-theater-ctrl-btn"
                                        onClick={toggleMute}
                                        aria-label={muted || volume === 0 ? "取消静音" : "静音"}
                                        title="静音 (M)"
                                    >
                                        {muted || volume === 0 ? (
                                            <VolumeX className="size-4" />
                                        ) : (
                                            <Volume2 className="size-4" />
                                        )}
                                    </button>
                                    <input
                                        type="range"
                                        className="sh-theater-vol-slider"
                                        min={0}
                                        max={1}
                                        step={0.05}
                                        value={muted ? 0 : volume}
                                        aria-label="音量"
                                        onChange={(e) => {
                                            const v = Number(e.target.value);
                                            setVolume(v);
                                            const nextMuted = v === 0;
                                            setMuted(nextMuted);
                                            if (videoRef.current) {
                                                videoRef.current.volume = v;
                                                videoRef.current.muted = nextMuted;
                                            }
                                            if (!nextMuted) setNeedsUnmutePrompt(false);
                                        }}
                                    />
                                </div>

                                <div className="sh-theater-res-wrap">
                                    <button
                                        type="button"
                                        className="sh-theater-res-btn"
                                        onClick={(e) => {
                                            e.stopPropagation();
                                            setResMenuOpen((v) => !v);
                                        }}
                                    >
                                        {quality}
                                    </button>
                                    <AnimatePresence>
                                        {resMenuOpen ? (
                                            <motion.div
                                                className="sh-theater-res-menu"
                                                initial={{ opacity: 0, y: 6, scale: 0.96 }}
                                                animate={{ opacity: 1, y: 0, scale: 1 }}
                                                exit={{ opacity: 0, y: 4, scale: 0.96 }}
                                                transition={{ duration: 0.14 }}
                                            >
                                                {video.sources.map((src) => (
                                                    <button
                                                        key={src.label}
                                                        type="button"
                                                        data-active={quality === src.label || undefined}
                                                        onClick={() => switchQuality(src.label)}
                                                    >
                                                        <span>{src.label}</span>
                                                        <small>{src.label === "1080P" ? "高清" : "流畅"}</small>
                                                    </button>
                                                ))}
                                            </motion.div>
                                        ) : null}
                                    </AnimatePresence>
                                </div>

                                <button
                                    type="button"
                                    className="sh-theater-ctrl-btn"
                                    onClick={toggleFullscreen}
                                    aria-label={isFullscreen ? "退出全屏" : "全屏播放"}
                                    title="全屏 (F)"
                                >
                                    {isFullscreen ? (
                                        <Minimize2 className="size-4" />
                                    ) : (
                                        <Maximize2 className="size-4" />
                                    )}
                                </button>
                            </div>
                        </div>
                    </footer>
                </motion.div>
            ) : null}
        </AnimatePresence>,
        document.body,
    );
}
