import { useCanvasStore } from "@/stores/canvas/use-canvas-store";
import { saveRemoteUserDataNow, loadCanvasProjectForEditing } from "@/services/user-data-sync";
import { useEffect, useRef, useState } from "react";
import { App, Dropdown, Tooltip } from "antd";
import { Clock3, Layers } from "lucide-react";
import { ShopCanvasGlyph } from "./shop-canvas-glyph";
import { AppModal } from "@/components/ui/product/app-modal";
import { getResourceAccess, resolveResourceAccessURL, resourceStorageKey } from "@/services/api/resources";
import { resolveImageUrl } from "@/services/image-storage";
import { hydrateCanvasVideoPreview } from "@/services/canvas-video-preview";
import { localForageStorageForScope } from "@/lib/localforage-storage";
import { getActiveUserScope } from "@/lib/user-scope";
import type { CanvasNodeMetadata } from "@/types/canvas";
import { readShopCanvasProjects, saveShopCanvasProjects, SHOP_CANVAS_SNAPSHOT_SAVED, shopCanvasProjectLayerKey, type ShopCanvasProject } from "./shop-canvas-projects";
import { duplicateCanvasProject, readCanvasProjectCovers, saveCanvasCover } from "./shop-canvas-project-actions";
import { isShopCanvasImageCover, shopCanvasCoverKey, type ShopCanvasProjectCover } from "./shop-canvas-project-cover";

type ImageCoverStep = { variant: "thumbnail" | "original"; forceRefresh?: boolean };
const IMAGE_COVER_STEPS: readonly ImageCoverStep[] = [
    { variant: "thumbnail" },
    { variant: "original" },
    { variant: "original", forceRefresh: true },
];

function ProjectImageCover({ resourceId, alt, onError }: { resourceId: string; alt: string; onError: () => void }) {
    const [stepIndex, setStepIndex] = useState(0);
    const [src, setSrc] = useState("");
    const failure = useRef(onError);
    failure.current = onError;
    const advance = () => {
        if (stepIndex + 1 < IMAGE_COVER_STEPS.length) setStepIndex((index) => index + 1);
        else failure.current();
    };
    useEffect(() => {
        let alive = true;
        setSrc("");
        const step = IMAGE_COVER_STEPS[stepIndex];
        if (!step) {
            failure.current();
            return;
        }
        void getResourceAccess(resourceStorageKey(resourceId), "display", step.variant, "", step.forceRefresh ? { forceRefresh: true } : undefined)
            .then((access) => {
                if (alive) setSrc(resolveResourceAccessURL(access.url));
            })
            .catch(() => {
                if (alive) {
                    if (stepIndex + 1 < IMAGE_COVER_STEPS.length) setStepIndex((index) => index + 1);
                    else failure.current();
                }
            });
        return () => {
            alive = false;
        };
    }, [resourceId, stepIndex]);
    return src ? <img src={src} alt={alt} decoding="async" onError={advance} /> : <ShopCanvasGlyph name="workflows" size={30} aria-hidden="true" />;
}

function ProjectLocalImageCover({ storageKey, fallbackSrc, alt, onError }: { storageKey: string; fallbackSrc?: string; alt: string; onError: () => void }) {
    const [src, setSrc] = useState("");
    const failure = useRef(onError);
    failure.current = onError;
    useEffect(() => {
        let alive = true;
        setSrc("");
        void resolveImageUrl(storageKey, fallbackSrc || "")
            .then((resolved) => {
                if (!alive) return;
                if (resolved) setSrc(resolved);
                else failure.current();
            })
            .catch(() => {
                if (alive) {
                    if (fallbackSrc) setSrc(fallbackSrc);
                    else failure.current();
                }
            });
        return () => {
            alive = false;
        };
    }, [storageKey, fallbackSrc]);
    return src ? <img src={src} alt={alt} decoding="async" onError={onError} /> : <ShopCanvasGlyph name="workflows" size={30} aria-hidden="true" />;
}

/** The server may not have a video poster yet; reuse the same hydration as PassiveVideoPoster. */
function ProjectVideoCover({
    resourceId,
    videoPreview,
    alt,
    onError,
}: {
    resourceId: string;
    videoPreview?: CanvasNodeMetadata["videoPreview"];
    alt: string;
    onError: () => void;
}) {
    const [src, setSrc] = useState("");
    const failure = useRef(onError);
    failure.current = onError;
    useEffect(() => {
        const controller = new AbortController();
        let localUrl = "";
        void hydrateCanvasVideoPreview(
            {
                id: "project-cover",
                metadata: {
                    storageKey: resourceStorageKey(resourceId),
                    ...(videoPreview ? { videoPreview } : {}),
                },
            },
            controller.signal,
            "thumbnail-small",
        )
            .then((poster) => {
                if (!poster) {
                    if (!controller.signal.aborted) failure.current();
                    return;
                }
                localUrl = poster.localUrl;
                if (controller.signal.aborted) {
                    if (localUrl.startsWith("blob:")) URL.revokeObjectURL(localUrl);
                    return;
                }
                setSrc(localUrl);
            })
            .catch(() => {
                if (!controller.signal.aborted) failure.current();
            });
        return () => {
            controller.abort();
            if (localUrl.startsWith("blob:")) URL.revokeObjectURL(localUrl);
        };
    }, [resourceId, videoPreview]);
    return src ? <img src={src} alt={alt} decoding="async" onError={onError} /> : <ShopCanvasGlyph name="workflows" size={30} aria-hidden="true" />;
}

export function ShopCanvasProjectCard({ project, scope, userId, onOpen, onChange }: { project: ShopCanvasProject; scope: string; userId: string; onOpen: () => void; onChange: () => void }) {
    const { message } = App.useApp();
    const canvasHydrated = useCanvasStore((state) => state.hydrated);
    const storeProject = useCanvasStore((state) =>
        state.projects.find((item) => item.id === project.id) ||
        (state.drafts[project.id]?.scope === getActiveUserScope() ? state.drafts[project.id]?.project : undefined),
    );
    const [covers, setCovers] = useState<ShopCanvasProjectCover[]>([]);
    const [failedCovers, setFailedCovers] = useState<string[]>([]);
    const thumbnail = useRef<HTMLSpanElement>(null);
    const projectRef = useRef(project);
    projectRef.current = project;
    const refreshTriggerRef = useRef<(() => void) | null>(null);
    const cover = covers.find((candidate) => !failedCovers.includes(shopCanvasCoverKey(candidate)));
    const imageCount = covers.filter(isShopCanvasImageCover).length;
    const [editing, setEditing] = useState<"rename" | "delete" | null>(null);
    const [name, setName] = useState(project.name);
    const [busy, setBusy] = useState(false);
    const input = useRef<HTMLInputElement>(null);

    useEffect(() => {
        const key = shopCanvasProjectLayerKey(userId, project.id);
        let disposed = false;
        let revision = 0;
        let visible = false;
        let loading = false;
        let queued = false;
        let retry = true;
        setCovers([]);
        setFailedCovers([]);

        const refresh = async () => {
            if (!visible || disposed) return;
            if (loading) {
                queued = true;
                return;
            }
            loading = true;
            try {
                do {
                    queued = false;
                    const request = ++revision;
                    const candidates = await readCanvasProjectCovers(scope, userId, projectRef.current).catch(() => []);
                    if (disposed || request !== revision) return;
                    retry = candidates.length === 0;
                    setCovers(candidates);
                    setFailedCovers([]);
                } while (queued && !disposed);
            } finally {
                loading = false;
            }
        };

        refreshTriggerRef.current = () => {
            if (visible) void refresh();
        };

        const observeSnapshot = (event: Event) => {
            const changed = (event as CustomEvent<{ key: string; scope: string }>).detail;
            if (visible && changed?.key === key && changed.scope === scope) void refresh();
        };
        const reveal = () => {
            visible = true;
            void refresh();
        };
        const observer =
            typeof IntersectionObserver === "undefined"
                ? null
                : new IntersectionObserver(
                      (entries) => {
                          if (!entries.some((entry) => entry.isIntersecting)) return;
                          observer?.disconnect();
                          reveal();
                      },
                      { rootMargin: "240px" },
                  );
        if (observer && thumbnail.current) observer.observe(thumbnail.current);
        else reveal();
        window.addEventListener(SHOP_CANVAS_SNAPSHOT_SAVED, observeSnapshot);
        const refreshVisible = () => {
            if (visible) void refresh();
        };
        window.addEventListener("focus", refreshVisible);
        window.addEventListener("online", refreshVisible);
        const timer = window.setInterval(() => {
            if (visible && retry && document.visibilityState === "visible") void refresh();
        }, 15000);
        return () => {
            disposed = true;
            revision++;
            refreshTriggerRef.current = null;
            observer?.disconnect();
            window.removeEventListener(SHOP_CANVAS_SNAPSHOT_SAVED, observeSnapshot);
            window.removeEventListener("focus", refreshVisible);
            window.removeEventListener("online", refreshVisible);
            window.clearInterval(timer);
        };
    }, [scope, userId, project.id]);

    useEffect(() => {
        refreshTriggerRef.current?.();
    }, [canvasHydrated, project.coverKey, project.updatedAt, project.unified, storeProject?.updatedAt, storeProject?.nodes]);

    const markCoverFailed = (candidate: ShopCanvasProjectCover) => {
        const key = shopCanvasCoverKey(candidate);
        setFailedCovers((failed) => (failed.includes(key) ? failed : [...failed, key]));
    };

    const run = async (action: () => Promise<void> | void) => {
        if (busy) return;
        setBusy(true);
        try {
            await action();
            onChange();
            setEditing(null);
        } catch (error) {
            message.error(error instanceof Error ? error.message : "操作失败，请检查浏览器存储空间后重试");
        } finally {
            setBusy(false);
        }
    };
    const update = (patch: Partial<ShopCanvasProject>) =>
        saveShopCanvasProjects(
            userId,
            readShopCanvasProjects(userId).map((item) => (item.id === project.id ? { ...item, ...patch, updatedAt: new Date().toISOString() } : item)),
        );
    const remove = async () => {
        // Retain an undo snapshot and the original nodes/resources; deleting a card never deletes media assets.
        await localForageStorageForScope(scope).setItem(`shop-canvas-removed:${project.id}`, JSON.stringify(project));
        saveShopCanvasProjects(
            userId,
            readShopCanvasProjects(userId).filter((item) => item.id !== project.id),
        );
        message.success({
            duration: 8,
            content: (
                <span>
                    项目已删除{" "}
                    <button
                        onClick={() => {
                            void run(() => {
                                const current = readShopCanvasProjects(userId);
                                if (!current.some((item) => item.id === project.id)) saveShopCanvasProjects(userId, [project, ...current]);
                            });
                        }}
                    >
                        撤销
                    </button>
                </span>
            ),
        });
    };
    return (
        <article className="sp-canvas-project-wrap" aria-label={`${project.name} 项目`}>
            <button type="button" className="sp-canvas-project" onClick={onOpen}>
                <span ref={thumbnail} className="sp-canvas-project-preview">
                    {cover?.kind === "video" ? (
                        <ProjectVideoCover
                            key={`${scope}:${shopCanvasCoverKey(cover)}`}
                            resourceId={cover.resourceId}
                            videoPreview={cover.videoPreview}
                            alt={`${project.name} 视频封面`}
                            onError={() => markCoverFailed(cover)}
                        />
                    ) : cover?.kind === "image" ? (
                        <ProjectImageCover
                            key={`${scope}:${shopCanvasCoverKey(cover)}`}
                            resourceId={cover.resourceId}
                            alt={`${project.name} 封面`}
                            onError={() => markCoverFailed(cover)}
                        />
                    ) : cover?.kind === "image-local" ? (
                        <ProjectLocalImageCover
                            key={`${scope}:${shopCanvasCoverKey(cover)}`}
                            storageKey={cover.storageKey}
                            fallbackSrc={cover.fallbackSrc}
                            alt={`${project.name} 封面`}
                            onError={() => markCoverFailed(cover)}
                        />
                    ) : cover?.kind === "image-url" || cover?.kind === "custom" ? (
                        <img
                            key={shopCanvasCoverKey(cover)}
                            src={cover.src}
                            alt={`${project.name} 封面`}
                            decoding="async"
                            onError={() => markCoverFailed(cover)}
                        />
                    ) : (
                        <ShopCanvasGlyph name="workflows" size={30} aria-hidden="true" />
                    )}
                    {imageCount > 0 ? (
                        <span className="sp-project-image-count" aria-label={`${imageCount} 张图片`}>
                            <Layers size={14} aria-hidden="true" />
                            {imageCount}
                        </span>
                    ) : null}
                </span>
                <strong>{project.name}</strong>
                <span className="sp-project-meta">
                    <small>
                        <ShopCanvasGlyph name="workflows" size={14} aria-hidden="true" />
                        自由画布
                    </small>
                    <small title={`更新于 ${new Date(project.updatedAt).toLocaleString("zh-CN")}`}>
                        <Clock3 size={14} aria-hidden="true" />
                        {new Date(project.updatedAt).toLocaleDateString("zh-CN")}
                    </small>
                </span>
            </button>
            <Dropdown
                trigger={["click"]}
                placement="bottomRight"
                menu={{
                    items: [
                        { key: "rename", label: "重命名", icon: <ShopCanvasGlyph name="edit" size={15} /> },
                        { key: "copy", label: "复制", icon: <ShopCanvasGlyph name="duplicate" size={15} /> },
                        { key: "cover", label: "更换封面", icon: <ShopCanvasGlyph name="insert-media" size={15} /> },
                        { type: "divider" },
                        { key: "delete", label: "删除", danger: true, icon: <ShopCanvasGlyph name="delete" size={15} /> },
                    ],
                    onClick: ({ key }) => {
                        if (key === "copy")
                            void run(async () => {
                                await duplicateCanvasProject(scope, userId, project);
                                message.success("已复制项目，可独立编辑");
                            });
                        else if (key === "cover") input.current?.click();
                        else {
                            setName(project.name);
                            setEditing(key as "rename" | "delete");
                        }
                    },
                }}
            >
                <Tooltip title="项目操作">
                    <button className="sp-project-more" aria-label={`${project.name} 操作菜单`} disabled={busy}>
                        <ShopCanvasGlyph name="more" size={19} />
                    </button>
                </Tooltip>
            </Dropdown>
            <input
                ref={input}
                type="file"
                hidden
                accept="image/png,image/jpeg,image/webp"
                aria-label={`${project.name} 封面文件`}
                onChange={(event) => {
                    const file = event.target.files?.[0];
                    event.target.value = "";
                    if (file)
                        void run(async () => {
                            const coverKey = await saveCanvasCover(scope, file);
                            update({ coverKey });
                            message.success("封面已更新");
                        });
                }}
            />
            <AppModal open={Boolean(editing)} onCancel={() => !busy && setEditing(null)} title={editing === "delete" ? "删除项目" : "重命名项目"} footer={null} destroyOnHidden>
                <form
                    className="sp-canvas-create-form"
                    onSubmit={(event) => {
                        event.preventDefault();
                        void run(
                            editing === "delete"
                                ? remove
                                : async () => {
                                      if (!name.trim()) throw new Error("请输入项目名称");
                                      if (project.unified && !(await loadCanvasProjectForEditing(project.id))) throw new Error("项目不存在");
                                      useCanvasStore.getState().renameProject(project.id, name.trim());
                                      update({ name: name.trim() });
                                      if (project.unified) await saveRemoteUserDataNow(project.id);
                                  },
                        );
                    }}
                >
                    {editing === "delete" ? (
                        <p>删除「{project.name}」？项目将从本机列表移除，素材库中的图片和视频会保留。</p>
                    ) : (
                        <>
                            <label htmlFor={`name-${project.id}`}>项目名称</label>
                            <input id={`name-${project.id}`} value={name} onChange={(event) => setName(event.target.value)} maxLength={80} autoFocus />
                        </>
                    )}
                    <div>
                        <button type="button" disabled={busy} onClick={() => setEditing(null)}>
                            取消
                        </button>
                        <button type="submit" disabled={busy}>
                            {busy ? "处理中…" : editing === "delete" ? "删除项目" : "保存"}
                        </button>
                    </div>
                </form>
            </AppModal>
        </article>
    );
}
