import { CheckCircle2, ChevronLeft, ChevronRight, Clapperboard, LoaderCircle, RotateCcw } from "lucide-react";
import { memo, useCallback, useEffect, useMemo, useRef, useState, type WheelEvent } from "react";

import { PassiveVideoPoster } from "@/components/passive-video-poster";
import { AntTooltip as Tooltip } from "@/components/ui/base/tooltip/ant-tooltip";
import { resourceFileUrl, resourceStorageKey } from "@/services/api/resources";
import type { VideoReplicationProject } from "@/services/api/video-replication";
import { formatDurationMs, resolveProjectOutput, resolveProjectPosterImage, resolveProjectReferenceVideo, resolveWorkStatus, workKindLabel } from "../components/video-work-helpers";

export const ReplicationVersionStrip = memo(function ReplicationVersionStrip({ projects, selectedProjectId, onSelectProject }: { projects: VideoReplicationProject[]; referenceResourceId?: string; selectedProjectId?: string; onSelectProject: (project: VideoReplicationProject) => void }) {
    const listRef = useRef<HTMLDivElement | null>(null);
    const scrollRafRef = useRef<number | null>(null);
    const [scrollState, setScrollState] = useState<{ canLeft: boolean; canRight: boolean }>({
        canLeft: false,
        canRight: false,
    });

    // 图9 & 图10：始终保留完整的「最近复刻」横向列表，点击任何卡片只切换选中态并回填素材参数，绝不坍缩成单条“历史版本 (1)”
    const items = useMemo(() => projects.filter((project) => !project.parameters.viralSource).slice(0, 32), [projects]);

    const measureScrollState = useCallback(() => {
        const el = listRef.current;
        if (!el) return;
        const maxScroll = Math.max(0, el.scrollWidth - el.clientWidth);
        const canLeft = el.scrollLeft > 2;
        const canRight = maxScroll - el.scrollLeft > 2;
        setScrollState((prev) => (prev.canLeft === canLeft && prev.canRight === canRight ? prev : { canLeft, canRight }));
    }, []);

    const syncScrollState = useCallback(() => {
        if (scrollRafRef.current !== null) return;
        if (typeof requestAnimationFrame !== "function") {
            measureScrollState();
            return;
        }
        scrollRafRef.current = requestAnimationFrame(() => {
            scrollRafRef.current = null;
            measureScrollState();
        });
    }, [measureScrollState]);

    useEffect(() => {
        measureScrollState();
        const el = listRef.current;
        if (!el) return;
        const observer = typeof ResizeObserver !== "undefined" ? new ResizeObserver(() => syncScrollState()) : null;
        observer?.observe(el);
        if (typeof window !== "undefined") {
            window.addEventListener("resize", syncScrollState);
        }
        return () => {
            observer?.disconnect();
            if (typeof window !== "undefined") {
                window.removeEventListener("resize", syncScrollState);
            }
            if (scrollRafRef.current !== null && typeof cancelAnimationFrame === "function") {
                cancelAnimationFrame(scrollRafRef.current);
                scrollRafRef.current = null;
            }
        };
    }, [items.length, measureScrollState, syncScrollState]);

    const handleSlide = useCallback(
        (direction: -1 | 1) => {
            const el = listRef.current;
            if (!el) return;
            const maxScroll = Math.max(0, el.scrollWidth - el.clientWidth);
            if (maxScroll <= 0) return;
            const step = Math.max(240, Math.round((el.clientWidth || 560) * 0.68));
            const nextLeft = Math.min(maxScroll, Math.max(0, el.scrollLeft + direction * step));
            const prefersReduced = typeof window !== "undefined" && window.matchMedia?.("(prefers-reduced-motion: reduce)").matches;
            if (typeof el.scrollTo === "function") {
                try {
                    el.scrollTo({ left: nextLeft, behavior: prefersReduced ? "auto" : "smooth" });
                } catch {
                    el.scrollLeft = nextLeft;
                }
            } else {
                el.scrollLeft = nextLeft;
            }
            syncScrollState();
        },
        [syncScrollState],
    );

    const handleWheel = useCallback(
        (event: WheelEvent<HTMLDivElement>) => {
            const el = listRef.current;
            if (!el || el.scrollWidth <= el.clientWidth + 2) return;
            if (Math.abs(event.deltaY) > Math.abs(event.deltaX) && event.deltaY !== 0) {
                el.scrollLeft += event.deltaY;
                syncScrollState();
            }
        },
        [syncScrollState],
    );

    if (!items.length) return null;

    return (
        <section className="swb-version-strip" aria-label="最近复刻">
            <span className="swb-version-label">最近复刻</span>
            <div className="swb-version-viewport" data-can-left={scrollState.canLeft || undefined} data-can-right={scrollState.canRight || undefined}>
                <button
                    type="button"
                    className="swb-version-nav is-prev"
                    aria-label="向左滑动"
                    title="向左滑动"
                    disabled={!scrollState.canLeft}
                    data-active={scrollState.canLeft || undefined}
                    onClick={() => handleSlide(-1)}
                >
                    <ChevronLeft className="swb-version-nav-icon" strokeWidth={2} />
                </button>

                <div ref={listRef} className="swb-version-list" role="list" onScroll={syncScrollState} onWheel={handleWheel}>
                    {items.map((project) => {
                        const status = resolveWorkStatus(project);
                        const output = resolveProjectOutput(project);
                        const refVideo = resolveProjectReferenceVideo(project);
                        const poster = resolveProjectPosterImage(project);
                        const duration = formatDurationMs(output?.durationMs || refVideo?.durationMs);
                        const isSelected = project.id === selectedProjectId;
                        const isActive = status === "running" || status === "queued";
                        const isFailed = status === "failed";
                        const title = project.title || workKindLabel(project);

                        const hoverTip = isFailed
                            ? "再次生成：点击恢复该次上传的图片、参考视频、提示词、音频模式与模型，确认后点击右下角即可重新生成"
                            : status === "done"
                              ? "生成成功：点击预览复刻成片，并同步回填该次图片、提示词与模型参数"
                              : "正在生成中：点击查看实时复刻进度";

                        return (
                            <Tooltip key={project.id} title={hoverTip} placement="top" mouseEnterDelay={0.25}>
                                <button
                                    type="button"
                                    role="listitem"
                                    className="swb-version-item"
                                    data-selected={isSelected || undefined}
                                    data-status={status}
                                    aria-pressed={isSelected}
                                    onClick={() => onSelectProject(project)}
                                >
                                    {isSelected ? <span className="swb-version-selected-ring" aria-hidden="true" /> : null}

                                    <span className="swb-version-thumb">
                                        {output?.resourceId ? (
                                            <PassiveVideoPoster
                                                src={resourceFileUrl(output.resourceId)}
                                                storageKey={resourceStorageKey(output.resourceId)}
                                                poster={project.coverResourceId ? resourceFileUrl(project.coverResourceId) : undefined}
                                                alt={title}
                                                className="size-full object-cover"
                                                fallback={<Clapperboard className="size-3.5" />}
                                            />
                                        ) : poster ? (
                                            <img src={poster} alt="" loading="lazy" />
                                        ) : refVideo?.resourceId ? (
                                            <PassiveVideoPoster
                                                src={resourceFileUrl(refVideo.resourceId)}
                                                storageKey={resourceStorageKey(refVideo.resourceId)}
                                                poster={poster || undefined}
                                                alt={title}
                                                className="size-full object-cover"
                                                fallback={<Clapperboard className="size-3.5" />}
                                            />
                                        ) : isActive ? (
                                            <LoaderCircle className="size-3.5 animate-spin" style={{ color: "var(--swb-accent)" }} />
                                        ) : (
                                            <Clapperboard className="size-3.5" />
                                        )}

                                        {isFailed ? (
                                            <span className="swb-version-retry-mask" aria-hidden="true">
                                                <RotateCcw className="size-3.5" />
                                            </span>
                                        ) : null}
                                    </span>

                                    <span className="swb-version-copy">
                                        <strong className="swb-version-title">{title}</strong>
                                        {status === "done" ? (
                                            <span className="swb-version-status is-done">
                                                <CheckCircle2 className="size-3" />
                                                <span>生成成功{duration ? ` · ${duration}` : ""}</span>
                                            </span>
                                        ) : isFailed ? (
                                            <>
                                                <span className="swb-version-status is-failed swb-version-default-sub">未完成</span>
                                                <span className="swb-version-status is-retry swb-version-hover-sub">
                                                    <RotateCcw className="size-3" />
                                                    <span>再次生成</span>
                                                </span>
                                            </>
                                        ) : (
                                            <span className="swb-version-status is-active">
                                                <LoaderCircle className="size-3 animate-spin" />
                                                <span>生成中</span>
                                            </span>
                                        )}
                                    </span>
                                </button>
                            </Tooltip>
                        );
                    })}
                </div>

                <button
                    type="button"
                    className="swb-version-nav is-next"
                    aria-label="向右滑动"
                    title="向右滑动"
                    disabled={!scrollState.canRight}
                    data-active={scrollState.canRight || undefined}
                    onClick={() => handleSlide(1)}
                >
                    <ChevronRight className="swb-version-nav-icon" strokeWidth={2} />
                </button>
            </div>
        </section>
    );
});
