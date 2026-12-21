import { useEffect, useMemo, useState } from "react";
import { App, Button, Input } from "antd";
import { LayoutGroup, motion, useReducedMotion } from "motion/react";
import { ArrowUpRight, Eye, LoaderCircle, Plus, Search, Sparkles, Workflow, X } from "lucide-react";
import { useNavigate } from "react-router";

import { AppModal } from "@/components/ui/product/app-modal";
import { getCanvasNodesBounds, viewportForBounds } from "@/lib/canvas/canvas-viewport";
import {
    canvasTemplateMediaUrl,
    getPublicCanvasTemplateCanvas,
    listPublicCanvasTemplates,
    type CanvasTemplate,
} from "@/services/api/canvas-templates";
import { flushCanvasStorePersistence, useCanvasStore } from "@/stores/canvas/use-canvas-store";
import { useUserStore } from "@/stores/use-user-store";

import { ShopCanvasGlyph } from "./shop-canvas-glyph";
import { ShopCanvasProjectCard } from "./shop-canvas-project-card";
import { readShopCanvasProjects, saveShopCanvasProjects } from "./shop-canvas-projects";
import { copyWorkflowProject, readShopWorkflows, SYSTEM_WORKFLOWS, type ShopWorkflow } from "./shop-canvas-workflows";
import { useShopScope } from "./shop-context";
import { ShopWorkflowGraph, ShopWorkflowPreview } from "./shop-workflow-preview";
import { ShopWorkflowSubmit } from "./shop-workflow-submit";
import "./shop-canvas-home.css";

// 过滤早期测试遗留的非正式模版，确保当前只保留精选单模版，同时后续新上传并过审的电商画布模版自动展示。
const LEGACY_TEST_TEMPLATE_IDS = new Set(["e455f40228671ab12d31a667892d9a4b"]);

export default function ShopCanvasHome() {
    const navigate = useNavigate();
    const { message } = App.useApp();
    const reduced = useReducedMotion();
    const userId = useUserStore((state) => state.user?.id || "guest");
    const [projects, setProjects] = useState(() => readShopCanvasProjects(userId));
    const [creating, setCreating] = useState(false);
    const [draft, setDraft] = useState("");
    const [query, setQuery] = useState("");
    const [category, setCategory] = useState("全部");
    const [view, setView] = useState<"grid" | "list">("grid");
    const scope = useShopScope();
    const [templates, setTemplates] = useState<ShopWorkflow[]>([]);
    const [uploadedTemplates, setUploadedTemplates] = useState<CanvasTemplate[]>([]);
    const [cloningId, setCloningId] = useState("");
    const [preview, setPreview] = useState<ShopWorkflow | null>(null);
    const [copying, setCopying] = useState(false);

    useEffect(() => {
        let alive = true;
        setProjects(readShopCanvasProjects(userId));
        void readShopWorkflows(scope)
            .then((value) => {
                if (alive) setTemplates(value);
            })
            .catch(() => {
                if (alive) message.error("工作流读取失败，请重试");
            });
        return () => {
            alive = false;
        };
    }, [scope, userId, message]);

    useEffect(() => {
        const controller = new AbortController();
        listPublicCanvasTemplates({ category: "ecommerce", pageSize: 60 }, controller.signal)
            .then((res) => {
                const items = (res.items || []).filter(
                    (item) => !item.ecommerce && item.nodeCount > 0 && !LEGACY_TEST_TEMPLATE_IDS.has(item.id),
                );
                setUploadedTemplates(items);
            })
            .catch(() => {
                /* 公开模版读取失败时仍展示内置模版 */
            });
        return () => controller.abort();
    }, []);

    const copy = async () => {
        if (!preview || copying) return;
        setCopying(true);
        try {
            const project = await copyWorkflowProject(scope, userId, preview);
            navigate(`/shop/canvas/${project.id}`);
        } catch {
            message.error("复制失败，请检查浏览器存储空间后重试");
        } finally {
            setCopying(false);
        }
    };

    const cloneUploadedTemplate = async (item: CanvasTemplate) => {
        if (cloningId) return;
        setCloningId(item.id);
        try {
            const { project } = await getPublicCanvasTemplateCanvas(item.id);
            const idMap = new Map<string, string>((project.nodes || []).map((node) => [node.id, crypto.randomUUID()]));
            const nodes = structuredClone(project.nodes || []).map((node) => ({
                ...node,
                id: idMap.get(node.id)!,
            }));
            const connections = structuredClone(project.connections || [])
                .filter((conn) => idMap.has(conn.fromNodeId) && idMap.has(conn.toNodeId))
                .map((conn) => ({
                    ...conn,
                    id: crypto.randomUUID(),
                    fromNodeId: idMap.get(conn.fromNodeId)!,
                    toNodeId: idMap.get(conn.toNodeId)!,
                }));
            const newId = crypto.randomUUID();
            const title = item.title?.trim() || "未命名画布";
            const store = useCanvasStore.getState();
            store.createDraftProject(title, newId);
            const bounds = getCanvasNodesBounds(nodes);
            const viewport =
                project.viewport ??
                (bounds
                    ? viewportForBounds(
                          bounds,
                          { width: window.innerWidth, height: window.innerHeight },
                          { padding: window.innerWidth < 640 ? 36 : 96, maxScale: 1 },
                      )
                    : undefined);
            store.updateProject(newId, {
                nodes,
                connections,
                ...(viewport ? { viewport } : {}),
                ...(project.backgroundMode ? { backgroundMode: project.backgroundMode } : {}),
            });
            await flushCanvasStorePersistence();
            const summary = { id: newId, name: title, updatedAt: new Date().toISOString(), unified: true };
            saveShopCanvasProjects(userId, [summary, ...readShopCanvasProjects(userId)]);
            navigate(`/shop/canvas/${newId}`);
        } catch (error) {
            message.error(error instanceof Error && error.message ? error.message : "模版复制失败，请稍后重试");
        } finally {
            setCloningId("");
        }
    };

    const visible = useMemo(() => [...projects].sort((a, b) => b.updatedAt.localeCompare(a.updatedAt)), [projects]);
    const categories = useMemo(() => {
        const set = new Set<string>();
        for (const item of SYSTEM_WORKFLOWS) if (item.category) set.add(item.category);
        if (uploadedTemplates.length) set.add("精选上传");
        return ["全部", ...set];
    }, [uploadedTemplates.length]);

    const keyword = query.trim().toLowerCase();
    const visibleWorkflows = SYSTEM_WORKFLOWS.filter(
        (workflow) =>
            (category === "全部" || workflow.category === category) &&
            (!keyword || `${workflow.name} ${workflow.description || ""}`.toLowerCase().includes(keyword)),
    );
    const visibleUploaded = uploadedTemplates.filter(
        (item) =>
            (category === "全部" || category === "精选上传") &&
            (!keyword || `${item.title} ${item.description || ""}`.toLowerCase().includes(keyword)),
    );
    const totalTemplates = SYSTEM_WORKFLOWS.length + uploadedTemplates.length;

    const openCreateModal = () => {
        setDraft("");
        setCreating(true);
    };

    const create = () => {
        const project = { id: crypto.randomUUID(), name: draft.trim() || "未命名画布", updatedAt: new Date().toISOString() };
        try {
            saveShopCanvasProjects(userId, [project, ...projects]);
            navigate(`/shop/canvas/${project.id}`);
        } catch {
            message.error("画布创建失败，请检查浏览器存储空间后重试");
        }
    };

    return (
        <main className="sp-canvas-home ms-scope" aria-label="电商画布项目">
            <div className="sp-canvas-dots" aria-hidden />
            <section className="sp-canvas-home-content">
                <header className="sp-canvas-home-heading">
                    <div className="sp-canvas-title-group">
                        <div className="sp-canvas-title-row">
                            <h1>项目</h1>
                            <em className="sp-canvas-count-pill">{projects.length}</em>
                        </div>
                        <span>当前账号的本机与云端同步画布</span>
                    </div>
                    <div className="sp-canvas-head-actions">
                        <button type="button" className="sp-canvas-new-pill" onClick={openCreateModal}>
                            <Plus className="size-4" strokeWidth={2.2} aria-hidden />
                            <span>新建画布</span>
                        </button>
                        <LayoutGroup id="sp-canvas-view">
                            <div className="sp-canvas-view-seg" role="group" aria-label="排列方式">
                                {(
                                    [
                                        ["grid", "网格排列"],
                                        ["list", "列表排列"],
                                    ] as const
                                ).map(([mode, label]) => {
                                    const active = view === mode;
                                    return (
                                        <button
                                            key={mode}
                                            type="button"
                                            aria-pressed={active}
                                            data-active={active || undefined}
                                            onClick={() => setView(mode)}
                                            title={label}
                                            aria-label={label}
                                        >
                                            {active ? (
                                                <motion.i
                                                    layoutId="sp-canvas-view-thumb"
                                                    className="sp-canvas-seg-thumb"
                                                    transition={reduced ? { duration: 0 } : { type: "spring", stiffness: 500, damping: 36 }}
                                                />
                                            ) : null}
                                            <span className="sp-canvas-seg-icon">
                                                <ShopCanvasGlyph name={mode} size={16} />
                                            </span>
                                        </button>
                                    );
                                })}
                            </div>
                        </LayoutGroup>
                    </div>
                </header>

                <div className={`sp-canvas-projects is-${view}`}>
                    <article className="sp-canvas-project-wrap sp-canvas-create-card">
                        <button type="button" className="sp-canvas-project sp-canvas-create" onClick={openCreateModal}>
                            <span className="sp-canvas-project-preview sp-canvas-create-stage">
                                <span className="sp-canvas-create-orb" aria-hidden>
                                    <Plus className="size-5" strokeWidth={2} />
                                </span>
                            </span>
                            <strong>新建项目</strong>
                            <span className="sp-project-meta">
                                <small>
                                    <Sparkles className="size-3.5" aria-hidden />
                                    空白无限画布 · 自由编排
                                </small>
                            </span>
                        </button>
                    </article>
                    {visible.map((project) => (
                        <ShopCanvasProjectCard
                            key={`${userId}:${project.id}`}
                            project={project}
                            scope={scope}
                            userId={userId}
                            onOpen={() => navigate(`/shop/canvas/${project.id}`)}
                            onChange={() => setProjects(readShopCanvasProjects(userId))}
                        />
                    ))}
                </div>

                <section className="sp-canvas-workflows" aria-label="画布模版">
                    <div className="sp-workflow-head">
                        <div className="sp-workflow-title-group">
                            <div className="sp-canvas-title-row">
                                <h2>画布模版</h2>
                                <em className="sp-canvas-count-pill">{totalTemplates}</em>
                            </div>
                            <p>一键复制节点链路，替换商品图即可出片；在画布右上角点击「上传模版」可发布专属模版。</p>
                        </div>
                        <div className="sp-workflow-toolbar">
                            {categories.length > 2 ? (
                                <LayoutGroup id="sp-workflow-cat">
                                    <div className="sp-workflow-filters" role="group" aria-label="工作流分类">
                                        {categories.map((value) => {
                                            const active = category === value;
                                            return (
                                                <button
                                                    key={value}
                                                    type="button"
                                                    aria-pressed={active}
                                                    data-active={active || undefined}
                                                    onClick={() => setCategory(value)}
                                                >
                                                    {active ? (
                                                        <motion.i
                                                            layoutId="sp-workflow-cat-thumb"
                                                            className="sp-canvas-seg-thumb"
                                                            transition={reduced ? { duration: 0 } : { type: "spring", stiffness: 500, damping: 36 }}
                                                        />
                                                    ) : null}
                                                    <span>{value}</span>
                                                </button>
                                            );
                                        })}
                                    </div>
                                </LayoutGroup>
                            ) : null}
                            {totalTemplates > 1 || query ? (
                                <label className="sp-workflow-search">
                                    <Search className="size-4" aria-hidden />
                                    <input
                                        value={query}
                                        onChange={(event) => setQuery(event.target.value)}
                                        placeholder="搜索模版…"
                                        aria-label="搜索工作流"
                                    />
                                    {query ? (
                                        <button type="button" className="sp-workflow-search-clear" aria-label="清空搜索" onClick={() => setQuery("")}>
                                            <X className="size-3.5" />
                                        </button>
                                    ) : null}
                                </label>
                            ) : null}
                        </div>
                    </div>

                    <div className="sp-workflow-cards">
                        {visibleWorkflows.map((workflow) => (
                            <button key={workflow.id} type="button" className="sp-workflow-card" onClick={() => setPreview(workflow)}>
                                <div className="sp-workflow-card-stage">
                                    {workflow.cover ? (
                                        <img src={workflow.cover} alt={workflow.name} loading="lazy" decoding="async" />
                                    ) : (
                                        <ShopWorkflowGraph workflow={workflow} />
                                    )}
                                    <span className="sp-workflow-badge">
                                        <Workflow className="size-3" aria-hidden />
                                        {workflow.category || "电商"} · {workflow.nodes.length} 节点
                                    </span>
                                    <span className="sp-workflow-cta">
                                        查看制作链路 <ArrowUpRight className="size-3.5" aria-hidden />
                                    </span>
                                </div>
                                <div className="sp-workflow-card-body">
                                    <div className="sp-workflow-card-title">
                                        <strong>{workflow.name}</strong>
                                        <i className="sp-workflow-card-arrow" aria-hidden>
                                            <ArrowUpRight className="size-3.5" />
                                        </i>
                                    </div>
                                    {workflow.description ? <small>{workflow.description}</small> : null}
                                </div>
                            </button>
                        ))}

                        {visibleUploaded.map((item) => {
                            const cover = canvasTemplateMediaUrl(item.coverUrl || item.coverThumbUrl);
                            const busy = cloningId === item.id;
                            return (
                                <article key={item.id} className="sp-workflow-card is-uploaded">
                                    <button
                                        type="button"
                                        className="sp-workflow-uploaded-main"
                                        disabled={Boolean(cloningId)}
                                        onClick={() => void cloneUploadedTemplate(item)}
                                    >
                                        <div className="sp-workflow-card-stage">
                                            {cover ? <img src={cover} alt={item.title} loading="lazy" decoding="async" /> : null}
                                            <span className="sp-workflow-badge">
                                                <Workflow className="size-3" aria-hidden />
                                                {item.nodeCount} 节点
                                            </span>
                                            <span className="sp-workflow-cta">
                                                {busy ? <LoaderCircle className="size-3.5 animate-spin" aria-hidden /> : null}
                                                一键使用模版 <ArrowUpRight className="size-3.5" aria-hidden />
                                            </span>
                                        </div>
                                        <div className="sp-workflow-card-body">
                                            <div className="sp-workflow-card-title">
                                                <strong>{item.title}</strong>
                                                <i className="sp-workflow-card-arrow" aria-hidden>
                                                    <ArrowUpRight className="size-3.5" />
                                                </i>
                                            </div>
                                            {item.description ? <small>{item.description}</small> : <small>点击复制完整画布节点到我的项目</small>}
                                        </div>
                                    </button>
                                    <button
                                        type="button"
                                        className="sp-workflow-uploaded-view"
                                        title="查看作品与完整画布"
                                        aria-label={`查看 ${item.title} 详情`}
                                        onClick={() => navigate(`/works/${encodeURIComponent(item.id)}?from=shop`)}
                                    >
                                        <Eye className="size-3.5" aria-hidden />
                                    </button>
                                </article>
                            );
                        })}
                    </div>

                    {!visibleWorkflows.length && !visibleUploaded.length ? (
                        <p className="sp-canvas-workflow-empty">没有匹配的模版，试试其他关键词或分类。</p>
                    ) : null}

                    {templates.length ? (
                        <div className="sp-my-workflows">
                            <div className="sp-workflow-title-group">
                                <div className="sp-canvas-title-row">
                                    <h2>我的工作流</h2>
                                    <em className="sp-canvas-count-pill">{templates.length}</em>
                                </div>
                                <p>当前账号保存在本机的制作流程</p>
                            </div>
                            <div className="sp-workflow-cards">
                                {templates.map((workflow) => (
                                    <button key={workflow.id} type="button" className="sp-workflow-card" onClick={() => setPreview(workflow)}>
                                        <div className="sp-workflow-card-stage">
                                            <ShopWorkflowGraph workflow={workflow} />
                                            <span className="sp-workflow-badge">
                                                <Workflow className="size-3" aria-hidden />
                                                {workflow.nodes.length} 节点
                                            </span>
                                            <span className="sp-workflow-cta">
                                                查看制作链路 <ArrowUpRight className="size-3.5" aria-hidden />
                                            </span>
                                        </div>
                                        <div className="sp-workflow-card-body">
                                            <div className="sp-workflow-card-title">
                                                <strong>{workflow.name}</strong>
                                                <i className="sp-workflow-card-arrow" aria-hidden>
                                                    <ArrowUpRight className="size-3.5" />
                                                </i>
                                            </div>
                                            <small>{workflow.nodes.length} 个节点 · 可复制编辑与投稿</small>
                                        </div>
                                    </button>
                                ))}
                            </div>
                        </div>
                    ) : null}
                </section>
            </section>

            <AppModal open={creating} onCancel={() => setCreating(false)} title="新建画布" footer={null} destroyOnHidden className="sp-canvas-project-modal ms-scope">
                <form
                    className="sp-canvas-create-form"
                    onSubmit={(event) => {
                        event.preventDefault();
                        create();
                    }}
                >
                    <label htmlFor="shop-canvas-project-name">画布名称（可留空，默认「未命名画布」）</label>
                    <Input id="shop-canvas-project-name" value={draft} onChange={(event) => setDraft(event.target.value)} placeholder="未命名画布" autoFocus maxLength={80} />
                    <div>
                        <Button onClick={() => setCreating(false)}>取消</Button>
                        <Button type="primary" htmlType="submit">
                            创建
                        </Button>
                    </div>
                </form>
            </AppModal>

            <ShopWorkflowPreview
                workflow={preview}
                onClose={() => setPreview(null)}
                onCopy={() => void copy()}
                busy={copying}
                actions={
                    preview && userId !== "guest" && templates.some((item) => item.id === preview.id) ? (
                        <ShopWorkflowSubmit key={`${userId}:${preview.id}`} workflow={preview} userId={userId} />
                    ) : null
                }
            />
        </main>
    );
}
