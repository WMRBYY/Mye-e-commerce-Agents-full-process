import { App } from "antd";
import { motion, useReducedMotion } from "motion/react";
import { Plus } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import { AntTooltip as Tooltip } from "@/components/ui/base/tooltip/ant-tooltip";
import "@/pages/ecommerce/composer.css";
import "@/pages/ecommerce/output-gallery.css";
import "@/pages/ecommerce/video/ecommerce-video.css";
import { useEcommerceVideo } from "@/pages/ecommerce/video/use-ecommerce-video";
import { useViralPlan } from "@/pages/ecommerce/video/use-viral-plan";
import "@/pages/ecommerce/video/viral-plan.css";
import type { VideoReplicationProject } from "@/services/api/video-replication";
import { useUserStore } from "@/stores/use-user-store";
import { VideoHistorySidebar } from "./components/video-history-sidebar";
import { resolveWorkStatus } from "./components/video-work-helpers";
import { SCRIPT_FORMATS, scriptFormat, type ScriptFormat, type ScriptFormatId } from "./script-formats";
import { DRAMA_COMMERCE_FORMAT } from "./script/drama-styles";
import { useScriptDrafts } from "./script/script-drafts";
import { ScriptProgress } from "./script/script-progress";
import { applyRichStudioChoicePrompt, buildRichSceneFormatPrompt, useStudioCatalog } from "./script/script-studio-catalog";
import "./script/script.css";
import { VideoCreationComposer, type CreationMode } from "./script/video-creation-composer";
import { VideoTemplateSection } from "./script/video-template-section";
import { VideoWorkDetailModal } from "./script/video-work-detail-modal";
import { VideoWorksSection } from "./script/video-works-section";
import "./shop-workbench.css";

const FORMAT_KEY = "meiye.shop.script.format";
const MODE_KEY = "meiye.shop.script.creationMode";

const KNOWN_SCENE_PROMPTS = SCRIPT_FORMATS.filter((item) => item.id !== "free").flatMap((item) => [buildRichSceneFormatPrompt(item), item.examples[0] || ""].filter(Boolean));

function readFormat(): ScriptFormatId {
    try {
        return scriptFormat(window.localStorage.getItem(FORMAT_KEY) || "free").id;
    } catch {
        return "free";
    }
}

function readCreationMode(): CreationMode {
    try {
        return window.localStorage.getItem(MODE_KEY) === "brain" ? "brain" : "free";
    } catch {
        return "free";
    }
}

/** 视频创作工作台：左侧统一作品记录栏 + 顶部常驻小云雀风格 AI 输入面板 + 下方「创作模板 | 生成作品」原地平滑动画切换。 */
export default function ShopScript() {
    const user = useUserStore((state) => state.user?.id || "");
    return <ShopScriptWorkspace key={user} />;
}

function ShopScriptWorkspace() {
    const { message } = App.useApp();
    const reduced = useReducedMotion();
    const state = useEcommerceVideo({ draftNamespace: "script" });
    const p = useViralPlan(state, true);
    const [formatId, setFormatId] = useState<ScriptFormatId>(readFormat);
    const [creationMode, setCreationMode] = useState<CreationMode>(readCreationMode);
    const [activeSection, setActiveSection] = useState<"templates" | "works">("templates");
    const [detailProject, setDetailProject] = useState<VideoReplicationProject | null>(null);
    const [composerKey, setComposerKey] = useState(0);
    const [switching, setSwitching] = useState(false);

    const drafts = useScriptDrafts(state.refreshProjects);
    const format = scriptFormat(p.options.format || formatId);
    const studioCatalog = useStudioCatalog(true);
    const textarea = useRef<HTMLTextAreaElement>(null);

    useEffect(() => {
        if (state.feature !== "viral") state.setFeature("viral");
    }, [state.feature, state.setFeature]);

    useEffect(() => {
        try {
            window.localStorage.setItem(FORMAT_KEY, format.id);
        } catch {
            /* ignore storage quota/privacy block */
        }
        if (p.hydrating || p.running) return;
        const id = format.id === "free" ? "" : format.id;
        if (p.options.format !== id || p.options.scene !== format.scene) {
            p.patch({ format: id, scene: format.scene });
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [format.id, p.hydrating, p.running, p.options.format, p.options.scene]);

    const handleCreationModeChange = (next: CreationMode) => {
        setCreationMode(next);
        try {
            window.localStorage.setItem(MODE_KEY, next);
        } catch {
            /* ignore */
        }
    };

    const activeDraft = p.project?.id;
    const stage = p.project?.stage;
    const directSession = p.options.mode === "direct";
    const directRunning = directSession && p.running;
    const directError = directSession ? p.project?.error || p.error : "";
    const directSubmitted = directSession && stage === "已提交视频";

    // 新任务创建后平滑切到「生成作品」Tab，不跳转页面、不折叠移动输入框
    const prevDirectRunning = useRef(false);
    const prevTopProjectId = useRef<string | undefined>(state.projects[0]?.id);
    useEffect(() => {
        if (directRunning && !prevDirectRunning.current) {
            setActiveSection("works");
        }
        prevDirectRunning.current = directRunning;
    }, [directRunning]);

    useEffect(() => {
        if (directSubmitted) {
            void state.refreshProjects();
            setActiveSection("works");
        }
    }, [directSubmitted, state.refreshProjects]);

    useEffect(() => {
        const currentTopId = state.projects[0]?.id;
        if (currentTopId && prevTopProjectId.current && currentTopId !== prevTopProjectId.current && !state.loadingProjects) {
            setActiveSection("works");
        }
        prevTopProjectId.current = currentTopId;
    }, [state.projects, state.loadingProjects]);

    const syncedDetailProject = detailProject ? state.projects.find((item) => item.id === detailProject.id) || detailProject : null;

    const { refetch } = drafts;
    useEffect(() => {
        if (activeDraft) void refetch();
    }, [activeDraft, stage, refetch]);

    const busy = switching || p.busy || p.hydrating || state.linkBusy || state.video?.uploading === true || state.images.some((image) => !image.resourceId && !image.error);

    const saveCurrent = async () => {
        if (p.running || !(p.project || p.options.supplement.trim() || p.options.dramaStyle || state.productName.trim() || p.images.length || p.voices.length || state.video)) {
            return true;
        }
        if (await p.run("draft")) return true;
        message.error("当前创作进度保存失败，请稍后重试");
        return false;
    };

    const switchDraft = async (id?: string) => {
        if (busy || (id === activeDraft && id)) return false;
        setSwitching(true);
        try {
            if (!(await saveCurrent())) return false;
            if (id) {
                if (!(await p.openProject(id))) return false;
            } else {
                state.reset();
                setFormatId("free");
                p.resetDraft({ format: "", scene: "电商带货", autoMatch: false });
            }
            setComposerKey((value) => value + 1);
            void refetch();
            return true;
        } finally {
            setSwitching(false);
        }
    };

    const chooseFormat = (item: ScriptFormat, _starterPrompt?: string) => {
        setFormatId(item.id);
        if (item.id !== "free") handleCreationModeChange("brain");
        const nextChoices = { ...p.options.studioChoices, template: undefined };
        const supplement = applyRichStudioChoicePrompt(
            p.options.supplement,
            p.options.studioChoices,
            nextChoices,
            studioCatalog.data?.catalog,
            "template",
            KNOWN_SCENE_PROMPTS,
            format,
            item,
        );

        p.patch({
            format: item.id === "free" ? "" : item.id,
            studioFlow: true,
            dramaStyle: item.id === DRAMA_COMMERCE_FORMAT ? (state.video ? "reference" : "custom") : "",
            creativeBrief: undefined,
            conflictResolution: "",
            scene: item.scene,
            autoMatch: item.id !== "free",
            contentType: "智能匹配",
            filmingMethod: "智能匹配",
            videoStyle: "不限定",
            studioChoices: nextChoices,
            supplement,
        });
        requestAnimationFrame(() => textarea.current?.focus({ preventScroll: true }));
    };

    const clearFormatToFree = () => {
        const freeFmt = SCRIPT_FORMATS[0];
        setFormatId("free");
        const supplement = applyRichStudioChoicePrompt(
            p.options.supplement,
            p.options.studioChoices,
            p.options.studioChoices,
            studioCatalog.data?.catalog,
            "template",
            KNOWN_SCENE_PROMPTS,
            format,
            freeFmt,
        );
        p.patch({
            format: "",
            studioFlow: true,
            dramaStyle: "",
            scene: freeFmt.scene,
            autoMatch: false,
            supplement,
        });
    };

    const handleEditFromWork = (project: VideoReplicationProject) => {
        if (project.parameters.viralSource) {
            void switchDraft(project.parameters.viralSource);
            return;
        }
        if (!p.running) {
            if (project.prompt) p.patch({ supplement: project.prompt });
            state.restoreViralProject(project);
            requestAnimationFrame(() => textarea.current?.focus({ preventScroll: true }));
        }
    };

    const handleSelectSidebarProject = (project: VideoReplicationProject) => {
        const status = resolveWorkStatus(project);
        if (status === "done") {
            setDetailProject(project);
        } else if (status === "failed") {
            handleEditFromWork(project);
            setActiveSection("works");
        } else {
            setActiveSection("works");
        }
    };

    // 图1：创作模板和生成作品同处一排，点击原地平滑切换，绝不跳转页面
    const unifiedSectionTabs = (
        <div className="swb-inline-switcher" role="tablist" aria-label="创作内容视图切换">
            <Tooltip title="浏览行业爆款创作模板，一键注入导演级分镜与卖点结构" mouseEnterDelay={0.35}>
                <button type="button" role="tab" aria-selected={activeSection === "templates"} className="swb-inline-switch-tab" data-active={activeSection === "templates" || undefined} onClick={() => setActiveSection("templates")}>
                    <span>创作模板</span>
                    {activeSection === "templates" ? <motion.span layoutId="script-section-switch-line" className="swb-inline-switch-line" transition={reduced ? { duration: 0 } : { type: "spring", stiffness: 520, damping: 36 }} /> : null}
                </button>
            </Tooltip>

            <Tooltip title="在同一页面实时查看正在生成与已出片的视频作品，无需跳走" mouseEnterDelay={0.35}>
                <button type="button" role="tab" aria-selected={activeSection === "works"} className="swb-inline-switch-tab" data-active={activeSection === "works" || undefined} onClick={() => setActiveSection("works")}>
                    <span>生成作品</span>
                    <span className="swb-btn-count">{state.projects.length}</span>
                    {activeSection === "works" ? <motion.span layoutId="script-section-switch-line" className="swb-inline-switch-line" transition={reduced ? { duration: 0 } : { type: "spring", stiffness: 520, damping: 36 }} /> : null}
                </button>
            </Tooltip>
        </div>
    );

    const sidebarState = useMemo(
        () => ({
            projects: state.projects,
            loadingProjects: state.loadingProjects,
            rename: state.rename,
            remove: state.remove,
        }),
        [state.projects, state.loadingProjects, state.rename, state.remove],
    );

    const handleInspect = useCallback((proj: VideoReplicationProject) => {
        setDetailProject(proj);
    }, []);

    return (
        <div className="swb-workspace-shell swb-scope ms-scope">
            {/* 图12：左侧红框位置统一展示作品记录栏 */}
            <VideoHistorySidebar workspace="script" title="作品记录" state={sidebarState} selectedId={detailProject?.id} onSelect={handleSelectSidebarProject} onInspect={handleInspect} onLoadConfig={handleEditFromWork} />

            <div className="swb-workspace-main">
                <div className="swb-inner">
                    <header className="swb-page-header">
                        <div className="swb-page-title-group">
                            <h1 className="swb-page-title">视频创作</h1>
                        </div>

                        {/* 精简顶部按钮：作品记录已在左侧展示，草稿合并入新建，仅保留「+ 新建」 */}
                        <div className="swb-header-actions">
                            <Tooltip title="自动保存当前创作草稿，并开启一个全新的空白创作">
                                <motion.button type="button" className="swb-btn" disabled={busy} whileHover={reduced || busy ? undefined : { y: -1 }} whileTap={reduced || busy ? undefined : { scale: 0.97 }} onClick={() => void switchDraft()}>
                                    <Plus className="size-3.5" />
                                    <span>新建</span>
                                </motion.button>
                            </Tooltip>
                        </div>
                    </header>

                    <VideoCreationComposer
                        key={`composer-${composerKey}`}
                        state={state}
                        p={p}
                        format={format}
                        creationMode={creationMode}
                        onCreationModeChange={handleCreationModeChange}
                        onClearFormat={clearFormatToFree}
                        studioCatalog={studioCatalog.data?.catalog}
                        textareaRef={textarea}
                        onSubmittedVideo={() => {
                            void state.refreshProjects();
                            setActiveSection("works");
                        }}
                    />

                    {directRunning ? (
                        <div style={{ marginTop: 18 }}>
                            <ScriptProgress key={activeDraft || composerKey} p={p} />
                        </div>
                    ) : directError ? (
                        <p
                            role="alert"
                            style={{
                                marginTop: 16,
                                padding: "12px 16px",
                                borderRadius: 12,
                                background: "var(--swb-danger-soft)",
                                color: "var(--swb-danger)",
                                fontSize: 13.5,
                            }}
                        >
                            {directError}
                        </p>
                    ) : null}

                    <div className="swb-section-stage">
                        {activeSection === "templates" ? (
                            <motion.div key="section-templates" initial={reduced ? false : { opacity: 0.35 }} animate={{ opacity: 1 }} transition={{ duration: 0.16, ease: "easeOut" }}>
                                <VideoTemplateSection
                                    catalog={studioCatalog.data?.catalog}
                                    loading={studioCatalog.isPending}
                                    failed={studioCatalog.isError}
                                    onRetry={() => void studioCatalog.refetch()}
                                    activeFormatId={format.id}
                                    selectedStudioTemplateId={p.options.studioChoices?.template}
                                    headerLeft={unifiedSectionTabs}
                                    onApplySceneFormat={(sceneFmt, starterPrompt) => chooseFormat(sceneFmt, starterPrompt)}
                                    onApplyStudioTemplate={(templateId) => {
                                        if (p.running) return;
                                        const previous = p.options.studioChoices;
                                        const nextChoices = {
                                            ...previous,
                                            template: previous?.template === templateId ? undefined : templateId,
                                        };
                                        const supplement = applyRichStudioChoicePrompt(p.options.supplement, previous, nextChoices, studioCatalog.data?.catalog, "template", KNOWN_SCENE_PROMPTS, format, format);
                                        p.patch({ studioChoices: nextChoices, supplement });
                                        requestAnimationFrame(() => textarea.current?.focus({ preventScroll: true }));
                                    }}
                                />
                            </motion.div>
                        ) : (
                            <motion.div key="section-works" initial={reduced ? false : { opacity: 0.35 }} animate={{ opacity: 1 }} transition={{ duration: 0.16, ease: "easeOut" }}>
                                <VideoWorksSection
                                    state={state}
                                    directPendingStage={directRunning ? p.project?.stage || "正在识别素材并创建视频任务…" : undefined}
                                    headerLeft={unifiedSectionTabs}
                                    onOpenDetail={(proj) => setDetailProject(proj)}
                                    onEditProject={handleEditFromWork}
                                />
                            </motion.div>
                        )}
                    </div>
                </div>
            </div>

            <VideoWorkDetailModal project={syncedDetailProject} state={state} open={Boolean(syncedDetailProject)} onClose={() => setDetailProject(null)} onEdit={handleEditFromWork} />
        </div>
    );
}
