import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { Plus, Sparkles } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useLocation, useNavigate } from "react-router";

import { AntTooltip as Tooltip } from "@/components/ui/base/tooltip/ant-tooltip";
import "@/pages/ecommerce/composer.css";
import "@/pages/ecommerce/video/ecommerce-video.css";
import { ReferenceLinkDialog, referencePick } from "@/pages/ecommerce/video/reference-link-dialog";
import { ReplicationOutputReview } from "@/pages/ecommerce/video/replication-output-review";
import { canDeliverVideo } from "@/pages/ecommerce/video/replication-verdict";
import { useEcommerceVideo } from "@/pages/ecommerce/video/use-ecommerce-video";
import { RegionSelectModal, TrimVideoModal } from "@/pages/ecommerce/video/video-editors";
import { REPLACE_KINDS, type ReplaceKind } from "@/pages/ecommerce/video/video-kinds";
import type { EcommerceWorkRemix } from "@/services/api/canvas-templates";
import type { VideoReplicationProject } from "@/services/api/video-replication";
import { useUserStore } from "@/stores/use-user-store";

import { VideoHistorySidebar } from "./components/video-history-sidebar";
import { resolveProjectOutput, resolveProjectReferenceVideo, resolveWorkStatus } from "./components/video-work-helpers";
import { takeHotLaunch } from "./hot-launch";
import { VideoWorkDetailModal } from "./script/video-work-detail-modal";
import { ShopMediaLibrary } from "./shop-media-library";
import { VIDEO_GUIDES } from "./shop-video-guide";
import "./shop-video-library.css";
import "./shop-workbench.css";
import { ReplicationEditorPanel } from "./video/replication-editor-panel";
import { loadReplicationStage, saveReplicationStage } from "./video/replication-stage-storage";
import { ReplicationVersionStrip } from "./video/replication-version-strip";
import { ReplicationVideoStage, type ReplicationStageTab } from "./video/replication-video-stage";

type ModeId = ReplaceKind | "dance";

// 图8：取消“更多方式”折叠下拉，9 种复刻方式直接依次排开，配合平滑过渡动画与新手零门槛引导
const ALL_MODES_ORDER: readonly ModeId[] = ["combination", "product", "model", "clothing", "background", "face", "precise-product", "precise-person", "dance"];

const MODE_LABELS: Record<ModeId, string> = {
    combination: "组合替换",
    product: "更换商品",
    model: "更换模特",
    clothing: "更换服饰",
    background: "更换背景",
    face: "更换人脸",
    "precise-product": "框选商品替换",
    "precise-person": "框选人物替换",
    dance: "舞蹈复刻",
};

const MODE_STEP_HINTS: Record<ModeId, string> = {
    combination: "1. 左侧上传参考视频  →  2. 右侧勾选并上传商品 / 模特 / 背景图  →  3. 点击右下角「开始复刻」",
    product: "1. 左侧上传参考视频  →  2. 右侧上传新商品主图（自动保留原片手持与展示动作）  →  3. 点击「开始复刻」",
    model: "1. 左侧上传参考视频  →  2. 右侧上传新模特参考照（自动复刻原片表情与运镜）  →  3. 点击「开始复刻」",
    clothing: "1. 左侧上传穿搭视频  →  2. 右侧上传平铺或人台服装图  →  3. 点击「开始复刻」一键试穿",
    background: "1. 左侧上传参考视频  →  2. 右侧上传新场景背景图（自动匹配透视与光影）  →  3. 点击「开始复刻」",
    face: "1. 左侧上传人物视频  →  2. 右侧上传清晰正脸照片并勾选肖像授权  →  3. 点击「开始复刻」",
    "precise-product": "1. 左侧上传多物体视频并点击「框选商品」  →  2. 右侧上传新商品图  →  3. 点击「开始复刻」精准替换",
    "precise-person": "1. 左侧上传多人视频并点击「框选人物」  →  2. 右侧上传目标模特照  →  3. 点击「开始复刻」定向替换",
    dance: "1. 左侧上传舞蹈动作视频  →  2. 右侧上传全身单人形象照  →  3. 点击「开始复刻」驱动同款舞蹈",
};

export default function ShopVideo() {
    const location = useLocation();
    const navigate = useNavigate();
    const reduced = useReducedMotion();
    const userId = useUserStore((store) => store.user?.id || "");

    const [initialStage] = useState(() => loadReplicationStage(userId));
    const [activeProjectId, setActiveProjectId] = useState<string | null>(() => initialStage?.activeProjectId ?? null);
    const [stageTab, setStageTab] = useState<ReplicationStageTab>(() => initialStage?.stageTab ?? "source");
    const [explicitFresh, setExplicitFresh] = useState<boolean>(() => Boolean(initialStage?.explicitFresh));
    const [cachedProject, setCachedProject] = useState<VideoReplicationProject | null>(() => initialStage?.projectSnapshot ?? null);
    const hydratedUserIdRef = useRef(userId);
    const projectsSettledForUserRef = useRef("");
    const [videoLibOpen, setVideoLibOpen] = useState(false);
    const [parseLinkOpen, setParseLinkOpen] = useState(false);
    const [trimOpen, setTrimOpen] = useState(false);
    const [regionLockOpen, setRegionLockOpen] = useState(false);
    const [reviewProject, setReviewProject] = useState<VideoReplicationProject | null>(null);
    const [detailProject, setDetailProject] = useState<VideoReplicationProject | null>(null);

    const state = useEcommerceVideo({
        initialKind: "combination",
        preserveAfterSubmit: true,
        onSubmitted: (project) => {
            setActiveProjectId(project.id);
            setCachedProject(project);
            setStageTab("result");
            setExplicitFresh(false);
        },
    });

    const editProjectRef = useRef(state.edit);
    editProjectRef.current = state.edit;
    const draftHydratedReadyRef = useRef(state.draftHydrated);

    const appliedRender = useRef<typeof state | null>(null);
    const pending = useRef<{ work: EcommerceWorkRemix; started: number; loaded: boolean } | null>(null);
    // 防止用户点击最近复刻/左侧记录静默回填参考视频时，误触发“新上传不同视频清空 activeProjectId”
    const restoringProjectRef = useRef<string | null>(null);

    // 刷新页面时 userId 可能晚于首帧就绪；就绪后同步读取该用户的复刻舞台状态。
    useEffect(() => {
        if (hydratedUserIdRef.current === userId) return;
        hydratedUserIdRef.current = userId;
        projectsSettledForUserRef.current = "";
        const saved = loadReplicationStage(userId);
        setActiveProjectId(saved?.activeProjectId ?? null);
        setStageTab(saved?.stageTab ?? "source");
        setExplicitFresh(Boolean(saved?.explicitFresh));
        setCachedProject(saved?.projectSnapshot ?? null);
    }, [userId]);

    // 视频创作会把共享特征切到 viral；进入视频复刻时切回 replace
    useEffect(() => {
        if (state.feature === "viral") state.setFeature("replace");
    }, [state.feature, state.setFeature]);

    // 承接首页 / 作品中心跳转过来的复刻同款或指定模式
    useEffect(() => {
        const incoming = location.state as {
            hotLaunch?: string;
            videoFeature?: unknown;
            workRemix?: EcommerceWorkRemix;
            workPrompt?: unknown;
        } | null;
        if (!incoming) return;
        if (incoming.hotLaunch) {
            const work = takeHotLaunch(incoming.hotLaunch);
            if (work) pending.current = { work, started: Date.now(), loaded: false };
        }
        if (incoming.videoFeature === "dance" || incoming.videoFeature === "replace") {
            state.setFeature(incoming.videoFeature);
        }
        if (incoming.videoFeature === "viral") {
            navigate("/shop/script", { replace: true });
            return;
        }
        if (incoming.workRemix?.materials?.length) {
            state.applyWorkRemix(incoming.workRemix);
            setActiveProjectId(null);
            setCachedProject(null);
            setStageTab("source");
            setExplicitFresh(true);
        } else if (typeof incoming.workPrompt === "string" && incoming.workPrompt.trim()) {
            state.setNotes(incoming.workPrompt.slice(0, 6000));
        }
        navigate(location.pathname + location.search, { replace: true, state: null });
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [location.key]);

    useEffect(() => {
        const task = pending.current;
        if (!task) return;
        if (Date.now() - task.started > 60000) {
            pending.current = null;
            return;
        }
        if (!state.draftHydrated || state.publicConfigLoading || !state.publicConfig || !state.config) return;
        const { work } = task;
        if (!task.loaded) {
            if (!state.applyWorkRemix(work)) {
                pending.current = null;
                return;
            }
            appliedRender.current = state;
            task.loaded = true;
            return;
        }
        if (appliedRender.current === state) return;
        appliedRender.current = null;
        const ref = work.materials.find((v) => v.category === "reference_video");
        const images = work.materials.filter((v) => v.category === "product_image");
        if (
            state.kind !== work.replaceMode ||
            state.feature !== "replace" ||
            state.notes !== work.prompt ||
            state.video?.resourceId !== ref?.resourceId ||
            state.images.length !== images.length ||
            images.some((v, i) => v.resourceId !== state.images[i]?.resourceId)
        ) {
            pending.current = null;
            return;
        }
        if (state.missing === "正在估算积分" || !state.selectedModel || state.submitting) return;
        pending.current = null;
        void state.generate();
    }, [state]);

    const availableModes = useMemo(() => {
        const map = new Map<ModeId, { id: ModeId; comingSoon?: boolean }>();
        for (const kind of REPLACE_KINDS) {
            if (!state.disabledKinds.includes(kind.id)) {
                map.set(kind.id, { id: kind.id, comingSoon: kind.comingSoon });
            }
        }
        if (!state.disabledKinds.includes("dance")) {
            map.set("dance", { id: "dance" });
        }
        return map;
    }, [state.disabledKinds]);

    const activeModeId: ModeId = state.feature === "dance" ? "dance" : state.kind;

    const selectMode = (id: ModeId) => {
        const info = availableModes.get(id);
        if (!info || info.comingSoon || state.submitting) return;
        if (id === "dance") {
            state.setFeature("dance");
        } else {
            state.setFeature("replace");
            state.setKind(id);
        }
    };

    const replicationProjects = useMemo(() => state.projects.filter((project) => !project.parameters.viralSource), [state.projects]);

    const sidebarState = useMemo(
        () => ({
            projects: replicationProjects,
            loadingProjects: state.loadingProjects,
            rename: state.rename,
            remove: state.remove,
        }),
        [replicationProjects, state.loadingProjects, state.rename, state.remove],
    );

    const liveActiveProject = useMemo(() => (activeProjectId ? replicationProjects.find((item) => item.id === activeProjectId) || null : null), [activeProjectId, replicationProjects]);
    const isProjectsSettled = Boolean(userId && projectsSettledForUserRef.current === userId);
    const activeProject = liveActiveProject || (activeProjectId && !isProjectsSettled && cachedProject?.id === activeProjectId ? cachedProject : null);

    // 列表首次同步完成后：若存在已选任务则刷新快照或清理已删除项；若无记录且未主动点新建，则自动续接进行中的任务。
    useEffect(() => {
        if (!userId || hydratedUserIdRef.current !== userId || state.loadingProjects) return;
        projectsSettledForUserRef.current = userId;
        if (activeProjectId) {
            if (liveActiveProject) {
                setCachedProject((prev) => {
                    if (
                        prev &&
                        prev.id === liveActiveProject.id &&
                        prev.updatedAt === liveActiveProject.updatedAt &&
                        prev.status === liveActiveProject.status &&
                        prev.stage === liveActiveProject.stage &&
                        (prev.outputs?.length || 0) === (liveActiveProject.outputs?.length || 0)
                    ) {
                        return prev;
                    }
                    return liveActiveProject;
                });
            } else {
                setActiveProjectId(null);
                setCachedProject(null);
                setStageTab("source");
            }
            return;
        }
        if (explicitFresh) return;
        const running = replicationProjects.filter((project) => {
            const st = resolveWorkStatus(project);
            return st === "running" || st === "queued";
        });
        if (!running.length) return;
        const refId = state.video?.resourceId || "";
        const matched = (refId ? running.find((project) => resolveProjectReferenceVideo(project)?.resourceId === refId) : undefined) || running[0];
        if (matched) {
            setActiveProjectId(matched.id);
            setCachedProject(matched);
            setStageTab("result");
        }
    }, [userId, state.loadingProjects, activeProjectId, liveActiveProject, explicitFresh, replicationProjects, state.video?.resourceId]);

    // 持久化当前选中任务与视图 Tab，刷新或切页回来后保持原画面不跳回参考视频页。
    useEffect(() => {
        if (!userId || hydratedUserIdRef.current !== userId) return;
        saveReplicationStage(userId, {
            activeProjectId,
            stageTab,
            explicitFresh,
            projectSnapshot: activeProject,
            updatedAt: Date.now(),
        });
    }, [userId, activeProjectId, stageTab, explicitFresh, activeProject]);

    // 当关注的任务刚变成已完成时，自动切至「复刻结果」Tab；等待列表水合期间绝不把 stageTab 重置为 source。
    const prevActiveStatusRef = useRef<string | null>(null);
    useEffect(() => {
        if (!activeProject) {
            if (activeProjectId && !isProjectsSettled) return;
            prevActiveStatusRef.current = null;
            if (stageTab !== "source") setStageTab("source");
            return;
        }
        const currentStatus = resolveWorkStatus(activeProject);
        if (currentStatus === "failed" && stageTab !== "source") {
            setStageTab("source");
        } else if (prevActiveStatusRef.current && prevActiveStatusRef.current !== "done" && currentStatus === "done" && resolveProjectOutput(activeProject)?.resourceId) {
            setStageTab("result");
        }
        prevActiveStatusRef.current = currentStatus;
    }, [activeProject, activeProjectId, isProjectsSettled, stageTab]);

    // 用户手动上传了一份全新的不同参考视频时，切回「原始视频」预览以便查看和裁剪；忽略刷新时的草稿水合。
    const lastUploadedVideoRef = useRef(state.video?.resourceId || "");
    useEffect(() => {
        const nextId = state.video?.resourceId || "";
        if (!state.draftHydrated) {
            draftHydratedReadyRef.current = false;
            lastUploadedVideoRef.current = nextId;
            return;
        }
        if (!draftHydratedReadyRef.current) {
            draftHydratedReadyRef.current = true;
            lastUploadedVideoRef.current = nextId;
            return;
        }
        if (nextId && nextId !== lastUploadedVideoRef.current) {
            setVideoLibOpen(false);
            if (restoringProjectRef.current) {
                restoringProjectRef.current = null;
            } else if (activeProject) {
                const activeRef = resolveProjectReferenceVideo(activeProject);
                if (activeRef?.resourceId !== nextId) {
                    setActiveProjectId(null);
                    setCachedProject(null);
                    setExplicitFresh(false);
                    setStageTab("source");
                }
            }
        }
        lastUploadedVideoRef.current = nextId;
    }, [activeProject, state.draftHydrated, state.video?.resourceId]);

    // 图9 & 图10：点击最近复刻或左侧记录卡片时，保持选中状态，同时静默回填该次上传的图片、参考视频、提示词、音频模式与模型（不自动扣费提交）
    const handleSelectRecord = useCallback((project: VideoReplicationProject) => {
        restoringProjectRef.current = project.id;
        setActiveProjectId(project.id);
        setCachedProject(project);
        setExplicitFresh(false);
        void editProjectRef.current(project, undefined, { silent: true });
        const status = resolveWorkStatus(project);
        if (status === "done" && resolveProjectOutput(project)?.resourceId) {
            setStageTab("result");
        } else if (status === "running" || status === "queued") {
            setStageTab("result");
        } else {
            // 未完成记录直接展示恢复后的原始参考视频与右侧完整参数，绝不进入图10死黑报错框
            setStageTab("source");
        }
    }, []);

    const handleInspect = useCallback((proj: VideoReplicationProject) => {
        setDetailProject(proj);
    }, []);

    const handleStartFresh = () => {
        restoringProjectRef.current = null;
        state.reset();
        setActiveProjectId(null);
        setCachedProject(null);
        setStageTab("source");
        setExplicitFresh(true);
    };

    const worksForVideoLibrary = useMemo(
        () =>
            state.projects.flatMap((project) =>
                (project.outputs || [])
                    .filter((output) => canDeliverVideo(project, output))
                    .map((output) => ({
                        resourceId: output.resourceId,
                        name: project.title || "商品视频",
                        durationMs: output.durationMs,
                    })),
            ),
        [state.projects],
    );

    const visibleModes = useMemo(() => ALL_MODES_ORDER.filter((id) => availableModes.has(id)), [availableModes]);

    const isComparing = Boolean(stageTab === "compare" && activeProject && resolveWorkStatus(activeProject) === "done" && resolveProjectOutput(activeProject)?.resourceId);

    const reviewOutput = reviewProject ? resolveProjectOutput(reviewProject) : undefined;

    return (
        <div className="swb-workspace-shell swb-scope is-replication-mode" data-material-drop-zone="">
            {/* 图12：左侧红框位置统一展示复刻记录栏 */}
            <VideoHistorySidebar workspace="video" title="复刻记录" state={sidebarState} selectedId={activeProject?.id} onSelect={handleSelectRecord} onInspect={handleInspect} onLoadConfig={handleSelectRecord} />

            <div className="swb-workspace-main">
                <div className="swb-rep-shell">
                    {/* 顶部标题与平铺式全量 9 种复刻方式导航 */}
                    <header className="swb-rep-header">
                        <div className="swb-rep-header-top">
                            <div className="swb-page-title-group">
                                <h1 className="swb-page-title">视频复刻</h1>
                            </div>

                            <div className="swb-header-actions">
                                <Tooltip title="清空当前画布素材，开始一个全新的视频复刻任务">
                                    <motion.button type="button" className="swb-btn" whileHover={reduced ? undefined : { y: -1 }} whileTap={reduced ? undefined : { scale: 0.97 }} onClick={handleStartFresh}>
                                        <Plus className="size-3.5" />
                                        <span>新建复刻</span>
                                    </motion.button>
                                </Tooltip>
                            </div>
                        </div>

                        {/* 图8：所有复刻方式直接依次排开，无“更多方式”折叠菜单，带弹簧滑动下划线过渡 */}
                        <nav className="swb-rep-modes" role="tablist" aria-label="复刻方式导航">
                            {visibleModes.map((id) => {
                                const info = availableModes.get(id);
                                const active = activeModeId === id;
                                const tip = VIDEO_GUIDES[id]?.summary || `切换至「${MODE_LABELS[id]}」复刻模式`;
                                return (
                                    <Tooltip key={id} title={tip} mouseEnterDelay={0.3}>
                                        <button type="button" role="tab" aria-selected={active} className="swb-tab-btn" data-active={active || undefined} disabled={Boolean(info?.comingSoon) || state.submitting} onClick={() => selectMode(id)}>
                                            <span>{MODE_LABELS[id]}</span>
                                            {active ? <motion.span layoutId="rep-mode-tab-underline" className="swb-tab-underline" transition={reduced ? { duration: 0 } : { type: "spring", stiffness: 520, damping: 36 }} /> : null}
                                        </button>
                                    </Tooltip>
                                );
                            })}
                        </nav>

                        {/* 新手零门槛一步式动态操作引导 */}
                        <div className="swb-rep-step-guide" aria-live="polite">
                            <Sparkles className="size-3.5 swb-rep-step-icon" />
                            <AnimatePresence mode="wait" initial={false}>
                                <motion.span key={activeModeId} initial={reduced ? false : { opacity: 0, y: 4 }} animate={{ opacity: 1, y: 0 }} exit={reduced ? { opacity: 0 } : { opacity: 0, y: -4 }} transition={{ duration: 0.16 }}>
                                    {MODE_STEP_HINTS[activeModeId]}
                                </motion.span>
                            </AnimatePresence>
                        </div>
                    </header>

                    {/* 双栏工作区：默认 40% / 60%，前后对比时平滑扩展为 62% / 38% */}
                    <div className="swb-rep-grid" data-compare={isComparing || undefined}>
                        <ReplicationVideoStage
                            state={state}
                            activeProject={activeProject}
                            stageTab={stageTab}
                            onStageTabChange={setStageTab}
                            onOpenVideoLibrary={() => setVideoLibOpen(true)}
                            onOpenTrim={() => setTrimOpen(true)}
                            onOpenRegionLock={() => setRegionLockOpen(true)}
                        />

                        <ReplicationEditorPanel
                            state={state}
                            activeProject={activeProject}
                            externalModalOpen={videoLibOpen || parseLinkOpen || trimOpen || regionLockOpen || Boolean(reviewProject || detailProject)}
                            onOpenRegionLock={() => setRegionLockOpen(true)}
                            onOpenReview={(project) => setReviewProject(project)}
                        />
                    </div>

                    {/* 图9 & 图10：底部最近复刻列表，点击回填原素材与提示词且永不坍缩 */}
                    <ReplicationVersionStrip projects={replicationProjects} selectedProjectId={activeProject?.id} onSelectProject={handleSelectRecord} />
                </div>
            </div>

            {/* 视频详情弹窗 */}
            <VideoWorkDetailModal
                open={Boolean(detailProject)}
                project={detailProject}
                state={state}
                onClose={() => setDetailProject(null)}
                onEdit={(project) => {
                    setDetailProject(null);
                    handleSelectRecord(project);
                }}
            />

            {/* 核对替换效果弹窗 */}
            {reviewProject && reviewOutput ? (
                <ReplicationOutputReview
                    project={reviewProject}
                    output={reviewOutput}
                    onClose={() => setReviewProject(null)}
                    onEditPart={async (part) => {
                        const ok = await state.edit(reviewProject, part);
                        if (ok) {
                            setReviewProject(null);
                            setStageTab("source");
                        }
                    }}
                />
            ) : null}

            {/* 参考视频素材库与链接解析弹窗 */}
            <ShopMediaLibrary
                kind="video"
                guided
                open={videoLibOpen}
                current={state.video?.resourceId ? [{ resourceId: state.video.resourceId, name: state.video.name }] : []}
                onClose={() => setVideoLibOpen(false)}
                onPick={(items) => items[0] && state.pickVideo(items[0])}
                onUpload={async (files) => {
                    if (files[0]) await state.addVideoFile(files[0]);
                }}
                works={worksForVideoLibrary}
                onParseLink={() => {
                    setVideoLibOpen(false);
                    setParseLinkOpen(true);
                }}
            />

            {parseLinkOpen ? (
                <ReferenceLinkDialog
                    onClose={() => {
                        setParseLinkOpen(false);
                        setVideoLibOpen(true);
                    }}
                    onUse={(item) => {
                        state.pickVideo(item);
                        setParseLinkOpen(false);
                    }}
                />
            ) : null}

            {/* 参考视频裁剪弹窗 */}
            {state.video ? (
                <TrimVideoModal
                    open={trimOpen}
                    src={state.video.previewUrl}
                    value={state.trim}
                    maxSeconds={state.maxReferenceSeconds}
                    onMeta={state.setVideoMeta}
                    onCancel={() => setTrimOpen(false)}
                    resourceId={state.video.resourceId}
                    onClipped={(result) => {
                        state.pickVideo(referencePick(result));
                        setTrimOpen(false);
                    }}
                />
            ) : null}

            {/* 框选商品 / 框选人物全片跟踪弹窗 */}
            {state.video && state.kindConfig.lock ? (
                <RegionSelectModal
                    open={regionLockOpen}
                    kind={state.kindConfig.lock}
                    src={state.video.previewUrl}
                    resourceId={state.video.resourceId}
                    trim={state.trim}
                    value={state.regions}
                    onMeta={state.setVideoMeta}
                    onCancel={() => setRegionLockOpen(false)}
                    onApply={(regions) => {
                        state.setRegions(regions);
                        setRegionLockOpen(false);
                    }}
                />
            ) : null}
        </div>
    );
}
