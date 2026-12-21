import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { AlertTriangle, Check, Clapperboard, Download, Eye, LoaderCircle, MoreHorizontal, PanelLeftClose, PanelLeftOpen, PencilLine, Pin, PinOff, Play, RotateCcw, Trash2, Upload, X } from "lucide-react";
import { memo, useCallback, useEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";

import { PassiveVideoPoster } from "@/components/passive-video-poster";
import { AntTooltip as Tooltip } from "@/components/ui/base/tooltip/ant-tooltip";
import { PublishVideoDialog } from "@/pages/ecommerce/video/publish-video-dialog";
import type { EcommerceVideoState } from "@/pages/ecommerce/video/use-ecommerce-video";
import { resourceFileUrl, resourceStorageKey } from "@/services/api/resources";
import type { VideoReplicationProject } from "@/services/api/video-replication";
import { downloadBrowserMedia } from "@/services/browser-download";
import { useUserStore } from "@/stores/use-user-store";
import { formatDurationMs, formatSpentCredits, formatWorkTime, isWorkDownloadable, resolveProjectOutput, resolveProjectPosterImage, resolveProjectReferenceVideo, resolveWorkStageText, resolveWorkStatus, workKindLabel } from "./video-work-helpers";

type SidebarFilter = "all" | "active" | "done" | "failed";

function readPinnedIds(storageKey: string): string[] {
    try {
        const raw = window.localStorage.getItem(storageKey);
        if (!raw) return [];
        const parsed = JSON.parse(raw);
        return Array.isArray(parsed) ? parsed.filter((id): id is string => typeof id === "string") : [];
    } catch {
        return [];
    }
}

function writePinnedIds(storageKey: string, ids: string[]) {
    try {
        window.localStorage.setItem(storageKey, JSON.stringify(ids));
    } catch {
        /* ignore storage quota block */
    }
}

function readCollapsed(storageKey: string): boolean {
    try {
        if (typeof window !== "undefined" && window.innerWidth < 1180) return true;
        return window.localStorage.getItem(storageKey) === "1";
    } catch {
        return false;
    }
}

export const VideoHistorySidebar = memo(function VideoHistorySidebar({
    workspace,
    title = "作品记录",
    state,
    selectedId,
    onSelect,
    onInspect,
    onLoadConfig,
}: {
    workspace: "script" | "video";
    title?: string;
    state: Pick<EcommerceVideoState, "projects" | "loadingProjects" | "rename" | "remove">;
    selectedId?: string;
    onSelect: (project: VideoReplicationProject) => void;
    onInspect: (project: VideoReplicationProject) => void;
    onLoadConfig: (project: VideoReplicationProject) => void;
}) {
    const reduced = useReducedMotion();
    const userId = useUserStore((s) => s.user?.id || "guest");
    const pinStorageKey = `meiye.shop.pinnedProjects:${userId}:${workspace}`;
    const collapseStorageKey = `meiye.shop.historyRailCollapsed:${userId}:${workspace}`;

    const [collapsed, setCollapsed] = useState<boolean>(() => readCollapsed(collapseStorageKey));
    const [filter, setFilter] = useState<SidebarFilter>("all");
    const [pinnedIds, setPinnedIds] = useState<string[]>(() => readPinnedIds(pinStorageKey));
    const [menuState, setMenuState] = useState<{ projectId: string; top: number; left: number } | null>(null);
    const [renamingId, setRenamingId] = useState<string>("");
    const [renameDraft, setRenameDraft] = useState<string>("");
    const [renameBusy, setRenameBusy] = useState(false);
    const [downloadingId, setDownloadingId] = useState("");
    const [publishingProject, setPublishingProject] = useState<VideoReplicationProject | null>(null);

    const menuRef = useRef<HTMLDivElement | null>(null);
    const renameInputRef = useRef<HTMLInputElement | null>(null);

    useEffect(() => {
        setPinnedIds(readPinnedIds(pinStorageKey));
    }, [pinStorageKey]);

    const toggleCollapse = useCallback(
        (next: boolean) => {
            setCollapsed(next);
            setMenuState(null);
            try {
                window.localStorage.setItem(collapseStorageKey, next ? "1" : "0");
            } catch {
                /* ignore */
            }
        },
        [collapseStorageKey],
    );

    const togglePin = useCallback(
        (projectId: string) => {
            setPinnedIds((prev) => {
                const exists = prev.includes(projectId);
                const next = exists ? prev.filter((id) => id !== projectId) : [projectId, ...prev];
                writePinnedIds(pinStorageKey, next);
                return next;
            });
        },
        [pinStorageKey],
    );

    // Close floating menu on outside click, scroll, resize, or Escape
    useEffect(() => {
        if (!menuState) return;
        const onPointerDown = (event: MouseEvent) => {
            const target = event.target as Node | null;
            if (menuRef.current && target && menuRef.current.contains(target)) return;
            setMenuState(null);
        };
        const onKeyDown = (event: KeyboardEvent) => {
            if (event.key === "Escape") setMenuState(null);
        };
        const onDismiss = () => setMenuState(null);
        document.addEventListener("mousedown", onPointerDown);
        document.addEventListener("keydown", onKeyDown);
        window.addEventListener("resize", onDismiss);
        window.addEventListener("scroll", onDismiss, true);
        return () => {
            document.removeEventListener("mousedown", onPointerDown);
            document.removeEventListener("keydown", onKeyDown);
            window.removeEventListener("resize", onDismiss);
            window.removeEventListener("scroll", onDismiss, true);
        };
    }, [menuState]);

    useEffect(() => {
        if (renamingId) {
            const schedule = typeof requestAnimationFrame === "function" ? requestAnimationFrame : (cb: () => void) => window.setTimeout(cb, 0);
            schedule(() => {
                renameInputRef.current?.focus();
                renameInputRef.current?.select();
            });
        }
    }, [renamingId]);

    const counts = useMemo(() => {
        const summary: Record<SidebarFilter, number> = {
            all: state.projects.length,
            active: 0,
            done: 0,
            failed: 0,
        };
        for (const proj of state.projects) {
            const st = resolveWorkStatus(proj);
            if (st === "running" || st === "queued") summary.active += 1;
            else if (st === "done") summary.done += 1;
            else summary.failed += 1;
        }
        return summary;
    }, [state.projects]);

    const sortedProjects = useMemo(() => {
        const pinOrder = new Map(pinnedIds.map((id, idx) => [id, idx]));
        const filtered = state.projects.filter((proj) => {
            if (filter === "all") return true;
            const st = resolveWorkStatus(proj);
            if (filter === "active") return st === "running" || st === "queued";
            return st === filter;
        });
        return [...filtered].sort((a, b) => {
            const pa = pinOrder.get(a.id);
            const pb = pinOrder.get(b.id);
            if (pa !== undefined && pb !== undefined) return pa - pb;
            if (pa !== undefined) return -1;
            if (pb !== undefined) return 1;
            return 0;
        });
    }, [state.projects, filter, pinnedIds]);

    const handleDownload = async (project: VideoReplicationProject) => {
        const output = resolveProjectOutput(project);
        if (!output || !isWorkDownloadable(project) || downloadingId) return;
        setDownloadingId(project.id);
        try {
            await downloadBrowserMedia({
                storageKey: `resource:${output.resourceId}`,
                fileName: `${(project.title || workKindLabel(project) || "视频作品").replace(/[\\/:*?"<>|]/g, "-")}.mp4`,
            });
        } finally {
            setDownloadingId("");
        }
    };

    const startRename = (project: VideoReplicationProject) => {
        setMenuState(null);
        setRenamingId(project.id);
        setRenameDraft(project.title || workKindLabel(project));
    };

    const submitRename = async (project: VideoReplicationProject) => {
        if (renameBusy) return;
        const cleaned = renameDraft.trim();
        if (!cleaned || cleaned === (project.title || workKindLabel(project))) {
            setRenamingId("");
            return;
        }
        setRenameBusy(true);
        try {
            await state.rename(project, cleaned);
        } finally {
            setRenameBusy(false);
            setRenamingId("");
        }
    };

    const openMenu = (event: React.MouseEvent<HTMLButtonElement>, projectId: string) => {
        event.stopPropagation();
        const rect = event.currentTarget.getBoundingClientRect();
        const menuWidth = 184;
        const menuHeight = 236;
        const left = Math.min(window.innerWidth - menuWidth - 12, Math.max(12, rect.right - menuWidth + 10));
        const top = rect.bottom + menuHeight > window.innerHeight - 12 ? Math.max(12, rect.top - menuHeight - 6) : rect.bottom + 6;
        setMenuState((prev) => (prev?.projectId === projectId ? null : { projectId, top, left }));
    };

    const activeMenuProject = menuState ? state.projects.find((item) => item.id === menuState.projectId) || null : null;
    const publishOutput = publishingProject ? resolveProjectOutput(publishingProject) : undefined;
    const publishRefVideo = publishingProject ? resolveProjectReferenceVideo(publishingProject) : undefined;

    if (collapsed) {
        return (
            <aside className="swb-hrail is-collapsed" aria-label={title}>
                <Tooltip title={`展开${title}（共 ${counts.all} 条）`} placement="right">
                    <motion.button type="button" className="swb-hrail-expand-btn" aria-label={`展开${title}`} whileHover={reduced ? undefined : { scale: 1.04 }} whileTap={reduced ? undefined : { scale: 0.96 }} onClick={() => toggleCollapse(false)}>
                        <PanelLeftOpen className="size-4" />
                        <span className="swb-hrail-expand-count">{counts.all}</span>
                    </motion.button>
                </Tooltip>
            </aside>
        );
    }

    return (
        <>
            <motion.aside className="swb-hrail" aria-label={title} initial={reduced ? false : { opacity: 0, x: -12 }} animate={{ opacity: 1, x: 0 }} transition={{ duration: 0.22, ease: [0.22, 1, 0.36, 1] }}>
                <header className="swb-hrail-head">
                    <div className="swb-hrail-title">
                        <h2>{title}</h2>
                        <span className="swb-hrail-badge">{counts.all}</span>
                    </div>
                    <Tooltip title={`收起${title}栏，拓宽主创作视野`} placement="right">
                        <button type="button" className="swb-icon-btn" aria-label={`收起${title}`} onClick={() => toggleCollapse(true)}>
                            <PanelLeftClose className="size-4" />
                        </button>
                    </Tooltip>
                </header>

                <div className="swb-hrail-filters" role="tablist" aria-label={`${title}状态筛选`}>
                    {(
                        [
                            ["all", "全部", `查看全部 ${counts.all} 条${title}`],
                            ["active", "进行中", "筛选正在排队或生成中的任务"],
                            ["done", "已完成", "筛选已成功出片的视频记录"],
                            ["failed", "未完成", "筛选未完成的记录，点击可载入原素材重新生成"],
                        ] as const
                    ).map(([key, label, tip]) => {
                        const active = filter === key;
                        const count = counts[key];
                        return (
                            <Tooltip key={key} title={tip} mouseEnterDelay={0.35}>
                                <button type="button" role="tab" aria-selected={active} className="swb-hrail-filter" data-active={active || undefined} onClick={() => setFilter(key)}>
                                    {active ? <motion.span layoutId={`hrail-filter-${workspace}`} className="swb-hrail-filter-pill" transition={reduced ? { duration: 0 } : { type: "spring", stiffness: 520, damping: 36 }} /> : null}
                                    <span className="swb-hrail-filter-text">
                                        {label}
                                        {key !== "all" && count > 0 ? ` ${count}` : ""}
                                    </span>
                                </button>
                            </Tooltip>
                        );
                    })}
                </div>

                <div className="swb-hrail-list">
                    {state.loadingProjects && state.projects.length === 0 ? (
                        <div className="swb-hrail-empty" role="status">
                            <LoaderCircle className="size-5 animate-spin" style={{ color: "var(--swb-accent)" }} />
                            <span>正在同步{title}…</span>
                        </div>
                    ) : sortedProjects.length > 0 ? (
                        sortedProjects.map((project) => {
                            const status = resolveWorkStatus(project);
                            const output = resolveProjectOutput(project);
                            const poster = resolveProjectPosterImage(project);
                            const refVideo = resolveProjectReferenceVideo(project);
                            const downloadable = isWorkDownloadable(project) && Boolean(output?.resourceId);
                            const isActive = status === "running" || status === "queued";
                            const isSelected = selectedId === project.id;
                            const isPinned = pinnedIds.includes(project.id);
                            const isRenaming = renamingId === project.id;
                            const durationText = formatDurationMs(output?.durationMs || refVideo?.durationMs);
                            const spent = formatSpentCredits(project.spentCredits);
                            const displayTitle = project.title || workKindLabel(project);
                            const cardTip =
                                status === "failed"
                                    ? "再次生成：点击立即恢复当时上传的素材、提示词与模型参数"
                                    : status === "done"
                                      ? workspace === "video"
                                          ? "点击预览复刻成片，并同步恢复该次素材与参数"
                                          : "点击查看成片详情与完整创作脚本"
                                      : "点击查看当前任务生成进度";

                            return (
                                <div
                                    key={project.id}
                                    className="swb-hrail-card"
                                    data-selected={isSelected || undefined}
                                    data-pinned={isPinned || undefined}
                                    data-status={status}
                                    onClick={() => {
                                        if (!isRenaming) onSelect(project);
                                    }}
                                >
                                    <Tooltip title={cardTip} placement="right" mouseEnterDelay={0.4}>
                                        <button
                                            type="button"
                                            className="swb-hrail-thumb"
                                            aria-label={`选择 ${displayTitle}`}
                                            onClick={(e) => {
                                                e.stopPropagation();
                                                onSelect(project);
                                            }}
                                        >
                                            {output?.resourceId ? (
                                                <>
                                                    <PassiveVideoPoster
                                                        src={resourceFileUrl(output.resourceId)}
                                                        storageKey={resourceStorageKey(output.resourceId)}
                                                        poster={project.coverResourceId ? resourceFileUrl(project.coverResourceId) : undefined}
                                                        alt={displayTitle}
                                                        className="size-full object-cover"
                                                        fallback={<Clapperboard className="size-3.5" />}
                                                    />
                                                    <span className="swb-hrail-thumb-overlay">
                                                        <Play className="size-3.5" fill="currentColor" />
                                                    </span>
                                                </>
                                            ) : poster ? (
                                                <>
                                                    <img src={poster} alt="" loading="lazy" style={isActive ? { filter: "brightness(0.48)" } : undefined} />
                                                    <span className="swb-hrail-thumb-overlay">
                                                        {isActive ? <LoaderCircle className="size-4 animate-spin" style={{ color: "var(--swb-accent)" }} /> : status === "failed" ? <RotateCcw className="size-3.5" /> : <Clapperboard className="size-3.5" />}
                                                    </span>
                                                </>
                                            ) : refVideo?.resourceId ? (
                                                <>
                                                    <PassiveVideoPoster
                                                        src={resourceFileUrl(refVideo.resourceId)}
                                                        storageKey={resourceStorageKey(refVideo.resourceId)}
                                                        poster={poster || undefined}
                                                        alt={displayTitle}
                                                        className="size-full object-cover"
                                                        fallback={<Clapperboard className="size-3.5" />}
                                                    />
                                                    <span className="swb-hrail-thumb-overlay">{isActive ? <LoaderCircle className="size-4 animate-spin" style={{ color: "var(--swb-accent)" }} /> : <RotateCcw className="size-3.5" />}</span>
                                                </>
                                            ) : isActive ? (
                                                <LoaderCircle className="size-4 animate-spin" style={{ color: "var(--swb-accent)" }} />
                                            ) : status === "failed" ? (
                                                <AlertTriangle className="size-4" style={{ color: "var(--swb-text-muted)" }} />
                                            ) : (
                                                <Clapperboard className="size-4" />
                                            )}
                                            {durationText ? <span className="swb-hrail-duration">{durationText}</span> : null}
                                        </button>
                                    </Tooltip>

                                    <div className="swb-hrail-body">
                                        {isRenaming ? (
                                            <div className="swb-hrail-rename" onClick={(e) => e.stopPropagation()}>
                                                <input
                                                    ref={renameInputRef}
                                                    type="text"
                                                    value={renameDraft}
                                                    maxLength={60}
                                                    aria-label="重命名作品"
                                                    disabled={renameBusy}
                                                    onChange={(e) => setRenameDraft(e.target.value)}
                                                    onKeyDown={(e) => {
                                                        if (e.key === "Enter") {
                                                            e.preventDefault();
                                                            void submitRename(project);
                                                        } else if (e.key === "Escape") {
                                                            e.preventDefault();
                                                            setRenamingId("");
                                                        }
                                                    }}
                                                />
                                                <button type="button" className="swb-hrail-rename-btn is-confirm" aria-label="确认重命名" disabled={renameBusy} onClick={() => void submitRename(project)}>
                                                    <Check className="size-3.5" />
                                                </button>
                                                <button type="button" className="swb-hrail-rename-btn" aria-label="取消重命名" disabled={renameBusy} onClick={() => setRenamingId("")}>
                                                    <X className="size-3.5" />
                                                </button>
                                            </div>
                                        ) : (
                                            <div className="swb-hrail-title-row">
                                                {isPinned ? <Pin className="size-3 swb-hrail-pin-icon" aria-label="已置顶" /> : null}
                                                <strong title={displayTitle}>{displayTitle}</strong>
                                            </div>
                                        )}

                                        <div className="swb-hrail-meta">
                                            {(() => {
                                                const isDeviated = status === "done" && output?.quality?.creative?.status === "deviated";
                                                return (
                                                    <span className="swb-hrail-status" data-status={isDeviated ? "deviated" : status}>
                                                        <span className="swb-hrail-status-dot" />
                                                        {isDeviated ? "需核对修正" : status === "done" ? "生成成功" : resolveWorkStageText(project)}
                                                    </span>
                                                );
                                            })()}
                                        </div>

                                        {status === "failed" ? (
                                            <span className="swb-hrail-retry-hint">点击恢复素材再次生成</span>
                                        ) : (
                                            <span className="swb-hrail-spent">{[formatWorkTime(project.updatedAt || project.createdAt), spent].filter(Boolean).join(" · ")}</span>
                                        )}
                                    </div>

                                    {!isRenaming ? (
                                        <div className="swb-hrail-actions" onClick={(e) => e.stopPropagation()}>
                                            {downloadable ? (
                                                <Tooltip title="下载高清成片 MP4">
                                                    <button type="button" className="swb-icon-btn is-sm" aria-label="下载视频" disabled={downloadingId === project.id} onClick={() => void handleDownload(project)}>
                                                        <Download className="size-3.5" />
                                                    </button>
                                                </Tooltip>
                                            ) : null}

                                            <Tooltip title="更多管理：置顶、重命名、载入配置、删除">
                                                <button type="button" className="swb-icon-btn is-sm" aria-label="更多操作" aria-expanded={menuState?.projectId === project.id} onClick={(e) => openMenu(e, project.id)}>
                                                    <MoreHorizontal className="size-3.5" />
                                                </button>
                                            </Tooltip>
                                        </div>
                                    ) : null}
                                </div>
                            );
                        })
                    ) : (
                        <div className="swb-hrail-empty" role="status">
                            <Clapperboard className="size-6" />
                            <strong>{filter === "all" ? `暂无${title}` : "暂无符合条件的记录"}</strong>
                            <small>生成后的视频与配置会自动保存在这里</small>
                        </div>
                    )}
                </div>
            </motion.aside>

            {typeof document !== "undefined"
                ? createPortal(
                      <AnimatePresence>
                          {menuState && activeMenuProject ? (
                              <motion.div
                                  ref={menuRef}
                                  role="menu"
                                  aria-label="记录管理菜单"
                                  className="swb-floating-menu swb-scope"
                                  style={{ top: menuState.top, left: menuState.left }}
                                  initial={reduced ? { opacity: 0 } : { opacity: 0, scale: 0.94, y: -4 }}
                                  animate={{ opacity: 1, scale: 1, y: 0 }}
                                  exit={reduced ? { opacity: 0 } : { opacity: 0, scale: 0.95, y: -4 }}
                                  transition={{ duration: 0.15, ease: [0.22, 1, 0.36, 1] }}
                              >
                                  <button
                                      type="button"
                                      role="menuitem"
                                      className="swb-floating-menu-item"
                                      onClick={() => {
                                          togglePin(activeMenuProject.id);
                                          setMenuState(null);
                                      }}
                                  >
                                      {pinnedIds.includes(activeMenuProject.id) ? (
                                          <>
                                              <PinOff className="size-3.5" />
                                              <span>取消置顶</span>
                                          </>
                                      ) : (
                                          <>
                                              <Pin className="size-3.5" />
                                              <span>置顶记录</span>
                                          </>
                                      )}
                                  </button>

                                  <button type="button" role="menuitem" className="swb-floating-menu-item" onClick={() => startRename(activeMenuProject)}>
                                      <PencilLine className="size-3.5" />
                                      <span>重命名</span>
                                  </button>

                                  <button
                                      type="button"
                                      role="menuitem"
                                      className="swb-floating-menu-item"
                                      onClick={() => {
                                          onLoadConfig(activeMenuProject);
                                          setMenuState(null);
                                      }}
                                  >
                                      <RotateCcw className="size-3.5" />
                                      <span>载入素材与提示词</span>
                                  </button>

                                  {resolveProjectOutput(activeMenuProject)?.resourceId ? (
                                      <button
                                          type="button"
                                          role="menuitem"
                                          className="swb-floating-menu-item"
                                          onClick={() => {
                                              onInspect(activeMenuProject);
                                              setMenuState(null);
                                          }}
                                      >
                                          <Eye className="size-3.5" />
                                          <span>查看成片详情</span>
                                      </button>
                                  ) : null}

                                  {isWorkDownloadable(activeMenuProject) ? (
                                      <button
                                          type="button"
                                          role="menuitem"
                                          className="swb-floating-menu-item"
                                          onClick={() => {
                                              void handleDownload(activeMenuProject);
                                              setMenuState(null);
                                          }}
                                      >
                                          <Download className="size-3.5" />
                                          <span>下载视频</span>
                                      </button>
                                  ) : null}

                                  {resolveWorkStatus(activeMenuProject) === "done" && resolveProjectOutput(activeMenuProject) ? (
                                      <button
                                          type="button"
                                          role="menuitem"
                                          className="swb-floating-menu-item"
                                          onClick={() => {
                                              setPublishingProject(activeMenuProject);
                                              setMenuState(null);
                                          }}
                                      >
                                          <Upload className="size-3.5" />
                                          <span>发布到作品集</span>
                                      </button>
                                  ) : null}

                                  <div className="swb-floating-menu-sep" role="separator" />

                                  <button
                                      type="button"
                                      role="menuitem"
                                      className="swb-floating-menu-item is-danger"
                                      disabled={resolveWorkStatus(activeMenuProject) === "running" || resolveWorkStatus(activeMenuProject) === "queued"}
                                      onClick={() => {
                                          state.remove(activeMenuProject);
                                          setMenuState(null);
                                      }}
                                  >
                                      <Trash2 className="size-3.5" />
                                      <span>删除记录</span>
                                  </button>
                              </motion.div>
                          ) : null}
                      </AnimatePresence>,
                      document.body,
                  )
                : null}

            {publishingProject && publishOutput && resolveWorkStatus(publishingProject) === "done"
                ? createPortal(
                      <PublishVideoDialog
                          source={{
                              resourceId: publishOutput.resourceId,
                              title: publishingProject.title,
                              model: publishingProject.parameters.modelLabel || publishingProject.parameters.model,
                              prompt: publishingProject.prompt,
                              references: publishingProject.assets.filter((asset) => asset.category.endsWith("_image")).map((asset) => asset.resourceId),
                              referenceVideoId: publishRefVideo?.resourceId,
                              referenceCategories: publishingProject.assets.filter((asset) => asset.category.endsWith("_image")).map((asset) => asset.category),
                              replaceMode: publishingProject.parameters.replaceMode,
                          }}
                          onClose={() => setPublishingProject(null)}
                      />,
                      document.body,
                  )
                : null}
        </>
    );
});
