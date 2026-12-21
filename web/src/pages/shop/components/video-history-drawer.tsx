import { Dropdown } from "antd";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { AlertTriangle, Clapperboard, Download, Eye, LoaderCircle, MoreHorizontal, Pencil, Play, RefreshCw, Trash2, Upload, X } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { createPortal } from "react-dom";

import { PassiveVideoPoster } from "@/components/passive-video-poster";
import { PublishVideoDialog } from "@/pages/ecommerce/video/publish-video-dialog";
import type { EcommerceVideoState } from "@/pages/ecommerce/video/use-ecommerce-video";
import { resourceFileUrl, resourceStorageKey } from "@/services/api/resources";
import type { VideoReplicationProject } from "@/services/api/video-replication";
import { downloadBrowserMedia } from "@/services/browser-download";
import { formatSpentCredits, formatWorkTime, isWorkDownloadable, resolveProjectOutput, resolveProjectPosterImage, resolveProjectReferenceVideo, resolveWorkStageText, resolveWorkStatus, workKindLabel, type WorkFilterKey } from "./video-work-helpers";

export function VideoHistoryDrawer({
    open,
    title = "作品记录",
    state,
    onClose,
    onInspect,
    onEdit,
}: {
    open: boolean;
    title?: string;
    state: EcommerceVideoState;
    onClose: () => void;
    onInspect: (project: VideoReplicationProject) => void;
    onEdit: (project: VideoReplicationProject) => void;
}) {
    const reduced = useReducedMotion();
    const [filter, setFilter] = useState<WorkFilterKey>("all");
    const [publishingProject, setPublishingProject] = useState<VideoReplicationProject | null>(null);
    const [downloadingId, setDownloadingId] = useState("");

    useEffect(() => {
        if (!open) return;
        const onKeyDown = (event: KeyboardEvent) => {
            if (event.key === "Escape" && !publishingProject) {
                event.preventDefault();
                onClose();
            }
        };
        document.addEventListener("keydown", onKeyDown);
        return () => document.removeEventListener("keydown", onKeyDown);
    }, [open, onClose, publishingProject]);

    const counts = useMemo(() => {
        const map: Record<WorkFilterKey, number> = { all: state.projects.length, queued: 0, running: 0, done: 0, failed: 0 };
        for (const proj of state.projects) map[resolveWorkStatus(proj)] += 1;
        return map;
    }, [state.projects]);

    const visible = useMemo(() => (filter === "all" ? state.projects : state.projects.filter((proj) => resolveWorkStatus(proj) === filter)), [state.projects, filter]);

    const handleDownload = async (project: VideoReplicationProject) => {
        const output = resolveProjectOutput(project);
        if (!output || !isWorkDownloadable(project) || downloadingId) return;
        setDownloadingId(project.id);
        try {
            await downloadBrowserMedia({
                storageKey: `resource:${output.resourceId}`,
                fileName: `${(project.title || "视频作品").replace(/[\\/:*?"<>|]/g, "-")}.mp4`,
            });
        } finally {
            setDownloadingId("");
        }
    };

    const publishOutput = publishingProject ? resolveProjectOutput(publishingProject) : undefined;
    const publishRefVideo = publishingProject ? resolveProjectReferenceVideo(publishingProject) : undefined;

    return createPortal(
        <>
            <AnimatePresence>
                {open ? (
                    <>
                        <motion.div className="swb-drawer-scrim" initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }} transition={{ duration: reduced ? 0 : 0.18 }} onClick={onClose} aria-hidden="true" />
                        <motion.aside
                            role="dialog"
                            aria-modal="true"
                            aria-label={title}
                            className="swb-drawer swb-scope"
                            initial={reduced ? { opacity: 0 } : { x: "100%" }}
                            animate={reduced ? { opacity: 1 } : { x: 0 }}
                            exit={reduced ? { opacity: 0 } : { x: "100%" }}
                            transition={{ duration: reduced ? 0 : 0.22, ease: [0.22, 1, 0.36, 1] }}
                        >
                            <header className="swb-drawer-head">
                                <div style={{ display: "flex", alignItems: "baseline", gap: 10 }}>
                                    <h2>{title}</h2>
                                    <span style={{ fontSize: 12.5, color: "var(--swb-muted)" }}>共 {counts.all} 条</span>
                                </div>
                                <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
                                    <button type="button" className="swb-icon-btn" aria-label="关闭历史记录抽屉" onClick={onClose}>
                                        <X className="size-4" />
                                    </button>
                                </div>
                            </header>

                            <div className="swb-drawer-filters" role="group" aria-label="记录状态筛选">
                                <div style={{ display: "flex", alignItems: "center", gap: 4, flexWrap: "wrap" }}>
                                    {(
                                        [
                                            ["all", "全部"],
                                            ["queued", "排队中"],
                                            ["running", "生成中"],
                                            ["done", "已完成"],
                                            ["failed", "失败"],
                                        ] as const
                                    ).map(([key, label]) => (
                                        <button key={key} type="button" className="swb-filter-btn" aria-pressed={filter === key} onClick={() => setFilter(key)}>
                                            {label}
                                            {key !== "all" && counts[key] > 0 ? ` (${counts[key]})` : ""}
                                        </button>
                                    ))}
                                </div>
                            </div>

                            <div className="swb-drawer-list">
                                {state.loadingProjects && !state.projects.length ? (
                                    <div className="swb-empty-state" role="status">
                                        <strong>正在读取{title}…</strong>
                                    </div>
                                ) : visible.length > 0 ? (
                                    visible.map((project) => {
                                        const status = resolveWorkStatus(project);
                                        const output = resolveProjectOutput(project);
                                        const poster = resolveProjectPosterImage(project);
                                        const downloadable = isWorkDownloadable(project) && Boolean(output?.resourceId);
                                        const isActive = status === "running" || status === "queued";
                                        const spent = formatSpentCredits(project.spentCredits);

                                        return (
                                            <div key={project.id} className="swb-drawer-item">
                                                <button type="button" className="swb-drawer-thumb" aria-label={`查看 ${project.title || workKindLabel(project)}`} onClick={() => onInspect(project)}>
                                                    {output?.resourceId ? (
                                                        <>
                                                            <PassiveVideoPoster
                                                                src={resourceFileUrl(output.resourceId)}
                                                                storageKey={resourceStorageKey(output.resourceId)}
                                                                poster={project.coverResourceId ? resourceFileUrl(project.coverResourceId) : undefined}
                                                                alt={project.title || workKindLabel(project)}
                                                                className="size-full object-cover"
                                                                fallback={<Clapperboard className="size-5" />}
                                                            />
                                                            <span
                                                                style={{
                                                                    position: "absolute",
                                                                    inset: 0,
                                                                    display: "grid",
                                                                    placeItems: "center",
                                                                    background: "rgba(16,17,20,0.28)",
                                                                }}
                                                            >
                                                                <Play className="size-4" fill="currentColor" />
                                                            </span>
                                                        </>
                                                    ) : poster ? (
                                                        <>
                                                            <img src={poster} alt="" loading="lazy" style={isActive ? { filter: "brightness(0.45)" } : undefined} />
                                                            <span style={{ position: "absolute", inset: 0, display: "grid", placeItems: "center" }}>
                                                                {isActive ? <LoaderCircle className="size-4 animate-spin" style={{ color: "#c5f76a" }} /> : <AlertTriangle className="size-4" />}
                                                            </span>
                                                        </>
                                                    ) : isActive ? (
                                                        <LoaderCircle className="size-5 animate-spin" style={{ color: "#c5f76a" }} />
                                                    ) : status === "failed" ? (
                                                        <AlertTriangle className="size-5" style={{ color: "var(--swb-danger)" }} />
                                                    ) : (
                                                        <Clapperboard className="size-5" />
                                                    )}
                                                </button>

                                                <div className="swb-drawer-copy">
                                                    <strong title={project.title || workKindLabel(project)}>{project.title || workKindLabel(project)}</strong>
                                                    <div className="swb-drawer-meta">
                                                        <span className="swb-status-pill" data-status={status}>
                                                            {resolveWorkStageText(project)}
                                                        </span>
                                                        <span>{formatWorkTime(project.updatedAt || project.createdAt)}</span>
                                                        {spent ? <span>{spent}</span> : null}
                                                    </div>
                                                </div>

                                                <div style={{ display: "flex", alignItems: "center", gap: 2 }}>
                                                    {downloadable ? (
                                                        <button type="button" className="swb-icon-btn" aria-label="下载视频" title="下载视频" disabled={downloadingId === project.id} onClick={() => void handleDownload(project)}>
                                                            <Download className="size-4" />
                                                        </button>
                                                    ) : null}

                                                    <Dropdown
                                                        trigger={["click"]}
                                                        placement="bottomRight"
                                                        overlayStyle={{ zIndex: 1400 }}
                                                        menu={{
                                                            items: [
                                                                { key: "inspect", label: "播放 / 查看", icon: <Eye className="size-3.5" /> },
                                                                { key: "edit", label: "编辑重做", icon: <Pencil className="size-3.5" /> },
                                                                { key: "regenerate", label: "重新生成", icon: <RefreshCw className="size-3.5" />, disabled: isActive },
                                                                ...(status === "done" && output ? [{ key: "publish", label: "上传作品", icon: <Upload className="size-3.5" /> }] : []),
                                                                { type: "divider" as const },
                                                                { key: "delete", label: "删除记录", icon: <Trash2 className="size-3.5" />, danger: true, disabled: isActive },
                                                            ],
                                                            onClick: ({ key }) => {
                                                                if (key === "inspect") onInspect(project);
                                                                else if (key === "edit") {
                                                                    onEdit(project);
                                                                    onClose();
                                                                } else if (key === "regenerate") void state.regenerate(project);
                                                                else if (key === "publish") setPublishingProject(project);
                                                                else if (key === "delete") state.remove(project);
                                                            },
                                                        }}
                                                    >
                                                        <button type="button" className="swb-icon-btn" aria-label="更多操作">
                                                            <MoreHorizontal className="size-4" />
                                                        </button>
                                                    </Dropdown>
                                                </div>
                                            </div>
                                        );
                                    })
                                ) : (
                                    <div className="swb-empty-state" role="status">
                                        <Clapperboard className="size-7" />
                                        <strong>{filter === "all" ? `暂无${title}` : "没有符合筛选条件的记录"}</strong>
                                    </div>
                                )}
                            </div>
                        </motion.aside>
                    </>
                ) : null}
            </AnimatePresence>

            {publishingProject && publishOutput && resolveWorkStatus(publishingProject) === "done" ? (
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
                />
            ) : null}
        </>,
        document.body,
    );
}
