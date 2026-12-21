import { Maximize2, Minimize2, Pause, Play, RotateCcw, Volume2, VolumeX } from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";

import { formatDurationSeconds } from "../components/video-work-helpers";

export type CompareAudioSource = "result" | "source" | "mute";

export function ReplicationComparePlayer({ sourceSrc, resultSrc, trimStartMs = 0, trimEndMs = 0 }: { sourceSrc: string; resultSrc: string; trimStartMs?: number; trimEndMs?: number }) {
    const containerRef = useRef<HTMLDivElement>(null);
    const sourceRef = useRef<HTMLVideoElement>(null);
    const resultRef = useRef<HTMLVideoElement>(null);

    const [playing, setPlaying] = useState(false);
    const [fraction, setFraction] = useState(0);
    const [audioSource, setAudioSource] = useState<CompareAudioSource>("result");
    const [sourceMeta, setSourceMeta] = useState({ ready: false, duration: 0 });
    const [resultMeta, setResultMeta] = useState({ ready: false, duration: 0 });
    const [isFullscreen, setIsFullscreen] = useState(false);

    const getSourceBounds = useCallback(
        (rawDuration: number) => {
            const start = Math.max(0, (trimStartMs || 0) / 1000);
            const end = trimEndMs && trimEndMs > trimStartMs ? Math.min(rawDuration || trimEndMs / 1000, trimEndMs / 1000) : rawDuration;
            return { start, end: Math.max(start + 0.05, end) };
        },
        [trimStartMs, trimEndMs],
    );

    // 严格保证两个视频绝不同时发声
    useEffect(() => {
        const srcEl = sourceRef.current;
        const resEl = resultRef.current;
        if (srcEl) srcEl.muted = audioSource !== "source";
        if (resEl) resEl.muted = audioSource !== "result";
    }, [audioSource, sourceSrc, resultSrc]);

    useEffect(() => {
        setPlaying(false);
        setFraction(0);
        setSourceMeta({ ready: false, duration: 0 });
        setResultMeta({ ready: false, duration: 0 });
    }, [sourceSrc, resultSrc]);

    useEffect(() => {
        const onFsChange = () => {
            setIsFullscreen(Boolean(document.fullscreenElement && document.fullscreenElement === containerRef.current));
        };
        document.addEventListener("fullscreenchange", onFsChange);
        return () => {
            document.removeEventListener("fullscreenchange", onFsChange);
            sourceRef.current?.pause();
            resultRef.current?.pause();
        };
    }, []);

    const seekFraction = useCallback(
        (next: number) => {
            const clamped = Math.max(0, Math.min(1, next));
            const srcEl = sourceRef.current;
            const resEl = resultRef.current;
            if (srcEl && Number.isFinite(srcEl.duration) && srcEl.duration > 0) {
                const { start, end } = getSourceBounds(srcEl.duration);
                srcEl.currentTime = start + (end - start) * clamped;
            }
            if (resEl && Number.isFinite(resEl.duration) && resEl.duration > 0) {
                resEl.currentTime = resEl.duration * clamped;
            }
            setFraction(clamped);
        },
        [getSourceBounds],
    );

    const pauseBoth = useCallback(() => {
        sourceRef.current?.pause();
        resultRef.current?.pause();
        setPlaying(false);
    }, []);

    const playBoth = useCallback(async () => {
        const srcEl = sourceRef.current;
        const resEl = resultRef.current;
        if (!srcEl || !resEl) return;
        if (fraction >= 0.995) {
            seekFraction(0);
        }
        srcEl.muted = audioSource !== "source";
        resEl.muted = audioSource !== "result";
        await Promise.allSettled([srcEl.play(), resEl.play()]);
        setPlaying(!resEl.paused || !srcEl.paused);
    }, [audioSource, fraction, seekFraction]);

    const togglePlay = useCallback(() => {
        if (playing) pauseBoth();
        else void playBoth();
    }, [pauseBoth, playBoth, playing]);

    const replayBoth = useCallback(() => {
        seekFraction(0);
        void playBoth();
    }, [playBoth, seekFraction]);

    const toggleFullscreen = useCallback(async () => {
        const box = containerRef.current;
        if (!box) return;
        try {
            if (document.fullscreenElement === box) await document.exitFullscreen();
            else await box.requestFullscreen();
        } catch {
            // 浏览器策略限制全屏时静默降级
        }
    }, []);

    const effectiveDuration = resultMeta.duration || (sourceMeta.duration ? getSourceBounds(sourceMeta.duration).end - getSourceBounds(sourceMeta.duration).start : 0);
    const currentSeconds = effectiveDuration * fraction;

    return (
        <div ref={containerRef} className="swb-compare-box" aria-label="原片与复刻成片同步对比播放器">
            <div className="swb-compare-videos" onClick={togglePlay}>
                <div className="swb-compare-pane">
                    <span className="swb-compare-label">原片</span>
                    {sourceSrc ? (
                        <video
                            ref={sourceRef}
                            src={sourceSrc}
                            muted={audioSource !== "source"}
                            playsInline
                            preload="metadata"
                            aria-label="原片对比视频"
                            onLoadedMetadata={(event) => {
                                const dur = Number.isFinite(event.currentTarget.duration) ? event.currentTarget.duration : 0;
                                setSourceMeta({ ready: true, duration: dur });
                                const { start } = getSourceBounds(dur);
                                if (start > 0) event.currentTarget.currentTime = start;
                            }}
                            onTimeUpdate={(event) => {
                                if (!resultMeta.duration && sourceMeta.duration > 0) {
                                    const { start, end } = getSourceBounds(sourceMeta.duration);
                                    const next = (event.currentTarget.currentTime - start) / Math.max(0.05, end - start);
                                    setFraction(Math.max(0, Math.min(1, next)));
                                }
                                if (sourceMeta.duration > 0) {
                                    const { end } = getSourceBounds(sourceMeta.duration);
                                    if (!event.currentTarget.paused && event.currentTarget.currentTime >= end) {
                                        event.currentTarget.pause();
                                    }
                                }
                            }}
                            onEnded={() => {
                                if (!resultMeta.ready) pauseBoth();
                            }}
                        />
                    ) : (
                        <div className="swb-empty-state">
                            <span>未找到原片预览资源</span>
                        </div>
                    )}
                </div>

                <div className="swb-compare-pane">
                    <span className="swb-compare-label is-result">复刻成片</span>
                    <video
                        ref={resultRef}
                        src={resultSrc}
                        muted={audioSource !== "result"}
                        playsInline
                        preload="metadata"
                        aria-label="复刻成片对比视频"
                        onLoadedMetadata={(event) => {
                            const dur = Number.isFinite(event.currentTarget.duration) ? event.currentTarget.duration : 0;
                            setResultMeta({ ready: true, duration: dur });
                        }}
                        onTimeUpdate={(event) => {
                            const dur = event.currentTarget.duration;
                            if (Number.isFinite(dur) && dur > 0) {
                                const next = Math.max(0, Math.min(1, event.currentTarget.currentTime / dur));
                                setFraction(next);
                                // 若两段时长有轻微差异且用户在播放，保持原片同步对齐
                                const srcEl = sourceRef.current;
                                if (srcEl && !event.currentTarget.paused && Number.isFinite(srcEl.duration) && srcEl.duration > 0) {
                                    const { start, end } = getSourceBounds(srcEl.duration);
                                    const targetSrcTime = start + (end - start) * next;
                                    if (Math.abs(srcEl.currentTime - targetSrcTime) > 0.45 && targetSrcTime < end) {
                                        srcEl.currentTime = targetSrcTime;
                                    }
                                }
                            }
                        }}
                        onEnded={() => {
                            setFraction(1);
                            pauseBoth();
                        }}
                    />
                </div>
            </div>

            <div className="swb-player-controls" onClick={(event) => event.stopPropagation()}>
                <button type="button" className="swb-icon-btn" style={{ color: "#f5f5f7" }} aria-label={playing ? "同步暂停" : "同步播放"} title={playing ? "同步暂停" : "同步播放"} onClick={togglePlay}>
                    {playing ? <Pause className="size-4" /> : <Play className="size-4" />}
                </button>

                <button type="button" className="swb-icon-btn" style={{ color: "#f5f5f7" }} aria-label="同步重新播放" title="同步重新播放" onClick={replayBoth}>
                    <RotateCcw className="size-3.5" />
                </button>

                <input
                    type="range"
                    className="swb-player-range"
                    aria-label="同步对比播放进度"
                    min={0}
                    max={1000}
                    value={Math.round(fraction * 1000)}
                    onChange={(event) => {
                        pauseBoth();
                        seekFraction(Number(event.target.value) / 1000);
                    }}
                />

                <span className="swb-player-time">
                    {formatDurationSeconds(Math.max(0, currentSeconds)) || "00:00"} / {formatDurationSeconds(effectiveDuration) || "00:00"}
                </span>

                <div
                    role="radiogroup"
                    aria-label="对比音频来源"
                    style={{
                        display: "inline-flex",
                        alignItems: "center",
                        flexShrink: 0,
                        whiteSpace: "nowrap",
                        gap: 2,
                        padding: 3,
                        borderRadius: 999,
                        border: "1px solid rgba(255,255,255,0.1)",
                        background: "rgba(255,255,255,0.06)",
                    }}
                >
                    {(
                        [
                            ["result", "成片音"],
                            ["source", "原片音"],
                            ["mute", "静音"],
                        ] as const
                    ).map(([key, label]) => {
                        const active = audioSource === key;
                        return (
                            <button
                                key={key}
                                type="button"
                                role="radio"
                                aria-checked={active}
                                onClick={() => setAudioSource(key)}
                                style={{
                                    display: "inline-flex",
                                    alignItems: "center",
                                    flexShrink: 0,
                                    whiteSpace: "nowrap",
                                    gap: 4,
                                    height: 24,
                                    padding: "0 10px",
                                    border: 0,
                                    borderRadius: 999,
                                    fontSize: 11.5,
                                    fontWeight: active ? 600 : 400,
                                    cursor: "pointer",
                                    background: active ? "rgba(197, 247, 106, 0.16)" : "transparent",
                                    color: active ? "#c5f76a" : "#a0a3ab",
                                    transition: "background 150ms ease, color 150ms ease",
                                }}
                            >
                                {key === "mute" ? <VolumeX className="size-3" /> : active ? <Volume2 className="size-3" /> : null}
                                <span>{label}</span>
                            </button>
                        );
                    })}
                </div>

                <button type="button" className="swb-icon-btn" style={{ color: "#f5f5f7" }} aria-label={isFullscreen ? "退出全屏对比" : "全屏对比"} title={isFullscreen ? "退出全屏对比" : "全屏对比"} onClick={() => void toggleFullscreen()}>
                    {isFullscreen ? <Minimize2 className="size-4" /> : <Maximize2 className="size-4" />}
                </button>
            </div>
        </div>
    );
}
