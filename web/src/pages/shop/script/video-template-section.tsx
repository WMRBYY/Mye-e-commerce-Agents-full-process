import { motion, useReducedMotion } from "motion/react";
import { ArrowUpRight, Check, ChevronDown, Filter, Flame, Layers, Search, Sparkles, X } from "lucide-react";
import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";

import { AntTooltip as Tooltip } from "@/components/ui/base/tooltip/ant-tooltip";
import type { StudioCatalog, StudioEntry } from "@/services/api/studio-catalog";
import { DouyinViralRadarBar, getTemplateViralMeta, type DouyinViralTrend } from "../douyin-viral-tips";
import { SCRIPT_FORMATS, type ScriptFormat, type ScriptFormatId } from "../script-formats";
import { SCRIPT_FORMAT_COVERS } from "../shop-covers";
import { createSharedCard3DTiltHandlers } from "../use-card-3d-tilt";
import { studioCoverAspect } from "./library/cover-aspects";
import { studioCover } from "./library/studio-covers";
import { ScriptPop } from "./script-spec";
import { buildRichSceneFormatPrompt } from "./script-studio-prompt";
import "./video-template-premium.css";

export type PrimarySceneTab = "全部" | "电商带货" | "同城到店" | "品牌广告" | "剧情短片" | "创意策划";

const PRIMARY_SCENE_TABS: ReadonlyArray<{ key: PrimarySceneTab; tip: string }> = [
    { key: "全部", tip: "浏览全部行业高转化视频创作模板" },
    { key: "电商带货", tip: "短剧带货、达人口播、痛点实证等功能卖点转化模板" },
    { key: "同城到店", tip: "餐饮探店、门店体验、同城团购种草模板" },
    { key: "品牌广告", tip: "商业质感大片、品牌故事与美学光影模板" },
    { key: "剧情短片", tip: "高反转剧情、生活小剧场与情绪悬念模板" },
    { key: "创意策划", tip: "AI 炫酷视效、脑洞奇观与社媒吸睛创意模板" },
];

const MODEL_TAG_REGEX = /^(seedance|minimax|hailuo|kling|可灵|vidu|veo|sora|wan|通义)/i;
const FORM_DIMENSIONS = ["抖音爆款", "效果实证", "达人口播", "口播种草", "剧情广告", "开箱体验", "AI炫酷视觉", "穿搭试用", "生活种草", "质感大片", "品牌TVC", "社媒创意", "跨境电商"] as const;
const FLAGSHIP_COMMERCE_ORDER = [
    "alien-science-commerce",
    "douyin-hardcore-test",
    "factory-source-direct",
    "product-pov-talk",
    "immersive-asmr-sell",
    "anti-pitfall-spoken",
    "micro-world-real-sell",
] as const;
const FLAGSHIP_COMMERCE_SET = new Set<string>(FLAGSHIP_COMMERCE_ORDER);

export type UnifiedCreationTemplate = {
    key: string;
    title: string;
    summary: string;
    primaryGroup: Exclude<PrimarySceneTab, "全部">;
    sceneFormatId?: ScriptFormatId;
    sceneLabel: string;
    formTag?: string;
    modelTags: string[];
    coverUrl?: string;
    coverAspect?: number;
    viralTag?: string;
    viralTip?: string;
    studioTemplateId?: string;
    starterPrompt?: string;
};

function colsForWidth(width: number): number {
    if (width >= 1560) return 5;
    if (width >= 1180) return 4;
    if (width >= 820) return 3;
    return 2;
}

function useMasonryCols() {
    const ref = useRef<HTMLDivElement>(null);
    const [cols, setCols] = useState<number>(() => (typeof window === "undefined" ? 4 : colsForWidth(window.innerWidth)));

    useEffect(() => {
        const el = ref.current;
        if (!el || typeof ResizeObserver === "undefined") {
            if (typeof window !== "undefined") setCols(colsForWidth(window.innerWidth));
            return;
        }
        const update = (w: number) => {
            if (w > 0) setCols(colsForWidth(w + 260));
        };
        update(el.clientWidth);
        const ro = new ResizeObserver((entries) => {
            const width = entries[0]?.contentRect.width;
            if (width) update(width);
        });
        ro.observe(el);
        return () => ro.disconnect();
    }, []);

    return { ref, cols };
}

function inferPrimaryGroupFromStudioEntry(entry: StudioEntry): Exclude<PrimarySceneTab, "全部"> {
    if (entry.id === "alien-science-commerce" || (FLAGSHIP_COMMERCE_SET.has(entry.id) && entry.id !== "product-pov-talk")) {
        return "电商带货";
    }
    const haystack = [entry.category, entry.label, entry.note, ...(entry.tags || [])].join(" ");
    if (/探店|门店|到店|团购|餐饮/.test(haystack)) return "同城到店";
    if (/品牌TVC|品牌|质感大片|生活方式/.test(haystack)) return "品牌广告";
    if (/剧情|反转|悬念|情感|剧场|短剧/.test(haystack)) return "剧情短片";
    if (/炫酷|创意|脑洞|视觉|社媒创意/.test(haystack)) return "创意策划";
    return "电商带货";
}

function fallbackCoverForGroup(primaryGroup: Exclude<PrimarySceneTab, "全部">, formTag?: string): string | undefined {
    if (formTag === "穿搭试用") return SCRIPT_FORMAT_COVERS["scene-seed"] || SCRIPT_FORMAT_COVERS["talking-sell"];
    if (formTag === "开箱体验") return SCRIPT_FORMAT_COVERS["demo"] || SCRIPT_FORMAT_COVERS["pain-solve"];
    if (primaryGroup === "同城到店") return SCRIPT_FORMAT_COVERS["store-visit"] || SCRIPT_FORMAT_COVERS["store-discover"];
    if (primaryGroup === "品牌广告") return SCRIPT_FORMAT_COVERS["brand-story"] || SCRIPT_FORMAT_COVERS["brand-manifesto"];
    if (primaryGroup === "剧情短片") return SCRIPT_FORMAT_COVERS["twist"] || SCRIPT_FORMAT_COVERS["dialogue"];
    if (primaryGroup === "创意策划") return SCRIPT_FORMAT_COVERS["creative-planning"] || SCRIPT_FORMAT_COVERS["brand-concept"];
    return SCRIPT_FORMAT_COVERS["drama-commerce"] || SCRIPT_FORMAT_COVERS["talking-sell"];
}

function inferFormFromFormat(format: ScriptFormat): string {
    if (format.id === "talking-sell") return "达人口播";
    if (format.group === "品牌广告") return "品牌TVC";
    if (format.group === "剧情短片" || format.id === "drama-commerce") return "剧情广告";
    if (format.id === "scene-seed") return "生活种草";
    if (format.id === "demo" || format.id === "pain-solve") return "效果实证";
    return "社媒创意";
}

export function VideoTemplateSection({
    catalog,
    loading,
    failed,
    onRetry,
    activeFormatId,
    selectedStudioTemplateId,
    headerLeft,
    onApplySceneFormat,
    onApplyStudioTemplate,
}: {
    catalog?: StudioCatalog;
    loading: boolean;
    failed: boolean;
    onRetry: () => void;
    activeFormatId: ScriptFormatId;
    selectedStudioTemplateId?: string;
    headerLeft?: ReactNode;
    onApplySceneFormat: (format: ScriptFormat, starterPrompt?: string) => void;
    onApplyStudioTemplate: (templateId: string) => void;
}) {
    const reduced = useReducedMotion();
    const [primaryTab, setPrimaryTab] = useState<PrimarySceneTab>("全部");
    const [secondaryFormatId, setSecondaryFormatId] = useState<ScriptFormatId | "all">("all");
    const [formFilter, setFormFilter] = useState<string>("all");
    const [modelFilter, setModelFilter] = useState<string>("all");
    const [search, setSearch] = useState("");
    const cardTilt = useMemo(() => createSharedCard3DTiltHandlers(7), []);
    const { ref: masonryRef, cols: masonryCols } = useMasonryCols();

    const sceneFormatsByGroup = useMemo(() => {
        const map = new Map<Exclude<PrimarySceneTab, "全部">, ScriptFormat[]>();
        for (const tab of PRIMARY_SCENE_TABS) {
            if (tab.key === "全部") continue;
            map.set(
                tab.key,
                SCRIPT_FORMATS.filter((item) => item.id !== "free" && item.group === tab.key),
            );
        }
        return map;
    }, []);

    const allTemplates = useMemo<UnifiedCreationTemplate[]>(() => {
        const sceneCards: UnifiedCreationTemplate[] = SCRIPT_FORMATS.filter((item) => item.id !== "free").map((item) => {
            const key = `scene:${item.id}`;
            const viral = getTemplateViralMeta(undefined, key);
            return {
                key,
                title: item.label,
                summary: item.tagline,
                primaryGroup: (item.group as Exclude<PrimarySceneTab, "全部">) || "电商带货",
                sceneFormatId: item.id,
                sceneLabel: item.group || "电商带货",
                formTag: inferFormFromFormat(item),
                modelTags: [],
                coverUrl: SCRIPT_FORMAT_COVERS[item.id],
                coverAspect: 1.0,
                viralTag: viral?.tag,
                viralTip: viral?.tip,
                starterPrompt: buildRichSceneFormatPrompt(item),
            };
        });

        const studioEntries = (catalog?.creatives || []).filter((entry) => !entry.disabled);
        const studioCards: UnifiedCreationTemplate[] = studioEntries.map((entry) => {
            const allTags = [entry.category, ...(entry.tags || [])].filter(Boolean);
            const modelTags = [...new Set(allTags.filter((tag) => MODEL_TAG_REGEX.test(tag.trim())))];
            const formTag = FORM_DIMENSIONS.find((f) => allTags.includes(f));
            const primaryGroup = inferPrimaryGroupFromStudioEntry(entry);
            const viral = getTemplateViralMeta(entry.id);
            return {
                key: `studio:${entry.id}`,
                title: entry.label,
                summary: entry.note,
                primaryGroup,
                sceneLabel: formTag || entry.category || primaryGroup,
                formTag,
                modelTags,
                coverUrl: studioCover(entry.id) || fallbackCoverForGroup(primaryGroup, formTag),
                coverAspect: studioCoverAspect(entry.id) ?? 0.75,
                viralTag: viral?.tag,
                viralTip: viral?.tip,
                studioTemplateId: entry.id,
            };
        });

        const orderedStudioCards = [...studioCards].sort((a, b) => {
            const ai = a.studioTemplateId ? FLAGSHIP_COMMERCE_ORDER.indexOf(a.studioTemplateId as (typeof FLAGSHIP_COMMERCE_ORDER)[number]) : -1;
            const bi = b.studioTemplateId ? FLAGSHIP_COMMERCE_ORDER.indexOf(b.studioTemplateId as (typeof FLAGSHIP_COMMERCE_ORDER)[number]) : -1;
            if (ai !== -1 && bi !== -1) return ai - bi;
            if (ai !== -1) return -1;
            if (bi !== -1) return 1;
            return 0;
        });

        return [...orderedStudioCards, ...sceneCards];
    }, [catalog?.creatives]);

    const availableForms = useMemo(() => {
        const set = new Set<string>();
        for (const item of allTemplates) if (item.formTag) set.add(item.formTag);
        return FORM_DIMENSIONS.filter((f) => set.has(f));
    }, [allTemplates]);

    const availableModels = useMemo(() => {
        const set = new Set<string>();
        for (const item of allTemplates) for (const m of item.modelTags) set.add(m);
        return [...set];
    }, [allTemplates]);

    const secondaryScenes = primaryTab === "全部" ? [] : sceneFormatsByGroup.get(primaryTab) || [];

    // 图3：全部直接展示，不折叠、不提供“查看全部 / 收起部分”按钮
    const filteredTemplates = useMemo(() => {
        const q = search.trim().toLowerCase();
        return allTemplates.filter((item) => {
            if (primaryTab !== "全部" && item.primaryGroup !== primaryTab) return false;
            if (primaryTab !== "全部" && secondaryFormatId !== "all") {
                const targetScene = SCRIPT_FORMATS.find((f) => f.id === secondaryFormatId);
                if (item.sceneFormatId) {
                    if (item.sceneFormatId !== secondaryFormatId) return false;
                } else if (targetScene) {
                    const text = `${item.title} ${item.summary} ${item.sceneLabel}`.toLowerCase();
                    const keyword = targetScene.label.slice(0, 2).toLowerCase();
                    if (!text.includes(keyword)) return false;
                }
            }
            if (formFilter !== "all" && item.formTag !== formFilter) return false;
            if (modelFilter !== "all" && !item.modelTags.includes(modelFilter)) return false;
            if (q && !`${item.title} ${item.summary} ${item.sceneLabel} ${item.primaryGroup}`.toLowerCase().includes(q)) {
                return false;
            }
            return true;
        });
    }, [allTemplates, primaryTab, secondaryFormatId, formFilter, modelFilter, search]);

    const hasActiveFilters = formFilter !== "all" || modelFilter !== "all" || Boolean(search.trim()) || primaryTab !== "全部";

    const masonryColumns = useMemo(() => {
        const count = Math.max(1, masonryCols);
        const cols: UnifiedCreationTemplate[][] = Array.from({ length: count }, () => []);
        const heights = Array.from({ length: count }, () => 0);

        for (let i = 0; i < filteredTemplates.length; i++) {
            const item = filteredTemplates[i];
            const ratio = item.coverAspect && item.coverAspect > 0 ? item.coverAspect : 0.75;
            // First row stays strictly left-to-right; subsequent items balance column height.
            let target = i;
            if (i >= count) {
                target = 0;
                for (let c = 1; c < count; c++) {
                    if (heights[c] < heights[target]) target = c;
                }
            }
            cols[target].push(item);
            heights[target] += 1 / Math.max(0.42, Math.min(2.2, ratio)) + 0.24;
        }
        return cols;
    }, [filteredTemplates, masonryCols]);

    const handleApplyTrendFilter = (trend: DouyinViralTrend) => {
        setPrimaryTab("全部");
        setSecondaryFormatId("all");
        setModelFilter("all");
        if (trend.targetFormTag && availableForms.includes(trend.targetFormTag as (typeof FORM_DIMENSIONS)[number])) {
            setFormFilter(trend.targetFormTag);
            setSearch("");
        } else if (trend.searchKeyword) {
            setFormFilter("all");
            setSearch(trend.searchKeyword);
        }
    };

    const handleResetTrendFilter = () => {
        setFormFilter("all");
        setSearch("");
    };

    return (
        <section className="swb-templates-section" aria-label="创作模板">
            <div className="swb-section-head">
                <div className="swb-section-head-left">{headerLeft || <h2 className="swb-section-title">创作模板</h2>}</div>

                <div className="swb-section-controls">
                    <label className="swb-search-box">
                        <Search className="size-3.5" aria-hidden />
                        <input type="search" aria-label="搜索模板" placeholder="搜索模板名称或风格…" value={search} onChange={(event) => setSearch(event.target.value)} />
                        {search ? (
                            <button type="button" aria-label="清空搜索" onClick={() => setSearch("")}>
                                <X className="size-3.5" />
                            </button>
                        ) : null}
                    </label>

                    {availableForms.length > 0 ? (
                        <ScriptPop
                            placement="bottom"
                            align="end"
                            trigger={(open, toggle) => (
                                <Tooltip title="按拍摄与叙事表现形式筛选模板">
                                    <button type="button" className={`swb-filter-select${formFilter !== "all" ? " is-active" : ""}`} data-open={open || undefined} onClick={toggle}>
                                        <Filter className="size-3.5" />
                                        <span>{formFilter === "all" ? "表现形式" : formFilter}</span>
                                        <ChevronDown className="size-3.5 swb-caret" />
                                    </button>
                                </Tooltip>
                            )}
                        >
                            {(close) => (
                                <div className="swb-pop-menu" role="listbox" aria-label="表现形式筛选">
                                    <button
                                        type="button"
                                        className="swb-pop-option"
                                        data-selected={formFilter === "all" || undefined}
                                        onClick={() => {
                                            setFormFilter("all");
                                            close();
                                        }}
                                    >
                                        <span>全部表现形式</span>
                                        {formFilter === "all" ? <Check className="size-3.5" /> : null}
                                    </button>
                                    {availableForms.map((f) => (
                                        <button
                                            key={f}
                                            type="button"
                                            className="swb-pop-option"
                                            data-selected={formFilter === f || undefined}
                                            onClick={() => {
                                                setFormFilter(f);
                                                close();
                                            }}
                                        >
                                            <span>{f}</span>
                                            {formFilter === f ? <Check className="size-3.5" /> : null}
                                        </button>
                                    ))}
                                </div>
                            )}
                        </ScriptPop>
                    ) : null}

                    {availableModels.length > 0 ? (
                        <ScriptPop
                            placement="bottom"
                            align="end"
                            trigger={(open, toggle) => (
                                <Tooltip title="筛选针对特定视频大模型优化过的推荐模板">
                                    <button type="button" className={`swb-filter-select${modelFilter !== "all" ? " is-active" : ""}`} data-open={open || undefined} onClick={toggle}>
                                        <Layers className="size-3.5" />
                                        <span>{modelFilter === "all" ? "适用模型" : modelFilter}</span>
                                        <ChevronDown className="size-3.5 swb-caret" />
                                    </button>
                                </Tooltip>
                            )}
                        >
                            {(close) => (
                                <div className="swb-pop-menu" role="listbox" aria-label="适用模型筛选">
                                    <button
                                        type="button"
                                        className="swb-pop-option"
                                        data-selected={modelFilter === "all" || undefined}
                                        onClick={() => {
                                            setModelFilter("all");
                                            close();
                                        }}
                                    >
                                        <span>全部适用模型</span>
                                        {modelFilter === "all" ? <Check className="size-3.5" /> : null}
                                    </button>
                                    {availableModels.map((m) => (
                                        <button
                                            key={m}
                                            type="button"
                                            className="swb-pop-option"
                                            data-selected={modelFilter === m || undefined}
                                            onClick={() => {
                                                setModelFilter(m);
                                                close();
                                            }}
                                        >
                                            <span>{m}</span>
                                            {modelFilter === m ? <Check className="size-3.5" /> : null}
                                        </button>
                                    ))}
                                </div>
                            )}
                        </ScriptPop>
                    ) : null}
                </div>
            </div>

            <div className="swb-primary-tabs" role="tablist" aria-label="创作模板一级分类">
                {PRIMARY_SCENE_TABS.map(({ key, tip }) => {
                    const active = primaryTab === key;
                    return (
                        <Tooltip key={key} title={tip} mouseEnterDelay={0.4}>
                            <button
                                type="button"
                                role="tab"
                                className="swb-tab-btn"
                                aria-selected={active}
                                onClick={() => {
                                    setPrimaryTab(key);
                                    setSecondaryFormatId("all");
                                }}
                            >
                                <span>{key}</span>
                                {active ? <motion.span layoutId="template-primary-tab-line" className="swb-tab-underline" transition={reduced ? { duration: 0 } : { type: "spring", stiffness: 520, damping: 36 }} /> : null}
                            </button>
                        </Tooltip>
                    );
                })}
            </div>

            {/* 固定高度二级快捷筛选栏：切换「全部」与其他一级分类时保持恒定 34px 高度，彻底消除页面上下跳动（图4） */}
            <div className="swb-secondary-scenes" role="group" aria-label={primaryTab === "全部" ? "热门表现形式快捷筛选" : `${primaryTab}二级场景`}>
                {primaryTab === "全部" ? (
                    <>
                        <button type="button" className="swb-scene-chip" aria-pressed={formFilter === "all"} onClick={() => setFormFilter("all")}>
                            {formFilter === "all" ? <motion.span layoutId="template-secondary-chip-pill" className="swb-scene-chip-pill" transition={reduced ? { duration: 0 } : { type: "spring", stiffness: 520, damping: 36 }} /> : null}
                            <span className="swb-scene-chip-text">全部推荐</span>
                        </button>
                        {availableForms.map((formName) => {
                            const active = formFilter === formName;
                            return (
                                <button key={`quick-form-${formName}`} type="button" className="swb-scene-chip" aria-pressed={active} onClick={() => setFormFilter(active ? "all" : formName)}>
                                    {active ? <motion.span layoutId="template-secondary-chip-pill" className="swb-scene-chip-pill" transition={reduced ? { duration: 0 } : { type: "spring", stiffness: 520, damping: 36 }} /> : null}
                                    <span className="swb-scene-chip-text">{formName}</span>
                                </button>
                            );
                        })}
                    </>
                ) : (
                    <>
                        <button type="button" className="swb-scene-chip" aria-pressed={secondaryFormatId === "all"} onClick={() => setSecondaryFormatId("all")}>
                            {secondaryFormatId === "all" ? <motion.span layoutId="template-secondary-chip-pill" className="swb-scene-chip-pill" transition={reduced ? { duration: 0 } : { type: "spring", stiffness: 520, damping: 36 }} /> : null}
                            <span className="swb-scene-chip-text">全部{primaryTab}</span>
                        </button>
                        {secondaryScenes.map((scene) => {
                            const active = secondaryFormatId === scene.id || activeFormatId === scene.id;
                            return (
                                <Tooltip key={scene.id} title={scene.tagline || `应用「${scene.label}」场景创作方案`} mouseEnterDelay={0.35}>
                                    <button
                                        type="button"
                                        className="swb-scene-chip"
                                        aria-pressed={active}
                                        onClick={() => {
                                            setSecondaryFormatId(secondaryFormatId === scene.id ? "all" : scene.id);
                                            onApplySceneFormat(scene, buildRichSceneFormatPrompt(scene));
                                        }}
                                    >
                                        {active ? <motion.span layoutId="template-secondary-chip-pill" className="swb-scene-chip-pill" transition={reduced ? { duration: 0 } : { type: "spring", stiffness: 520, damping: 36 }} /> : null}
                                        <span className="swb-scene-chip-text">{scene.label}</span>
                                    </button>
                                </Tooltip>
                            );
                        })}
                    </>
                )}
            </div>

            <DouyinViralRadarBar
                activeFormFilter={formFilter}
                onApplyTrendFilter={handleApplyTrendFilter}
                onResetTrendFilter={handleResetTrendFilter}
            />

            {loading && !allTemplates.length ? (
                <div className="swb-empty-state" role="status">
                    <strong>正在加载创作模板…</strong>
                </div>
            ) : failed && !allTemplates.length ? (
                <div className="swb-empty-state" role="alert">
                    <strong>创作模板暂时无法读取</strong>
                    <button type="button" className="swb-btn" onClick={onRetry}>
                        重新读取
                    </button>
                </div>
            ) : filteredTemplates.length > 0 ? (
                <div ref={masonryRef} className="swb-template-masonry">
                    {masonryColumns.map((columnItems, colIndex) => (
                        <div key={`masonry-col-${colIndex}`} className="swb-template-col">
                            {columnItems.map((item) => {
                                const isSelected = Boolean((item.studioTemplateId && selectedStudioTemplateId === item.studioTemplateId) || (item.sceneFormatId && activeFormatId === item.sceneFormatId));
                                return (
                                    <button
                                        key={item.key}
                                        type="button"
                                        className="swb-template-card"
                                        data-selected={isSelected || undefined}
                                        {...cardTilt}
                                        onClick={() => {
                                            if (item.studioTemplateId) {
                                                onApplyStudioTemplate(item.studioTemplateId);
                                            } else if (item.sceneFormatId) {
                                                const fmt = SCRIPT_FORMATS.find((f) => f.id === item.sceneFormatId);
                                                if (fmt) onApplySceneFormat(fmt, item.starterPrompt);
                                            }
                                        }}
                                    >
                                        <div className="swb-template-cover" style={item.coverUrl && item.coverAspect ? { aspectRatio: String(item.coverAspect) } : undefined}>
                                            {item.viralTag ? (
                                                <span className="swb-template-viral-badge">
                                                    <span className="swb-template-viral-dot" aria-hidden="true" />
                                                    <span>{item.viralTag}</span>
                                                </span>
                                            ) : null}
                                            {item.coverUrl ? (
                                                <img src={item.coverUrl} alt="" loading="lazy" decoding="async" draggable={false} />
                                            ) : (
                                                <div
                                                    style={{
                                                        width: "100%",
                                                        aspectRatio: "4 / 3",
                                                        display: "grid",
                                                        placeItems: "center",
                                                        color: "var(--swb-muted)",
                                                    }}
                                                >
                                                    <Sparkles className="size-6" />
                                                </div>
                                            )}
                                            <div className="swb-template-hover">
                                                <div className="swb-template-hover-dock">
                                                    {item.viralTip ? (
                                                        <div className="swb-template-hover-tip">
                                                            <Flame className="size-3" aria-hidden="true" />
                                                            <span>{item.viralTip}</span>
                                                        </div>
                                                    ) : null}
                                                    {item.summary ? <p>{item.summary}</p> : null}
                                                    <span className="swb-template-use">
                                                        {isSelected ? (
                                                            <>
                                                                <Check className="size-3.5" />
                                                                <span>已应用风格</span>
                                                            </>
                                                        ) : (
                                                            <>
                                                                <span>套用此模板</span>
                                                                <ArrowUpRight className="size-3.5 swb-use-arrow" />
                                                            </>
                                                        )}
                                                    </span>
                                                </div>
                                            </div>
                                        </div>
                                        <div className="swb-template-meta">
                                            <strong>
                                                {isSelected ? <span className="swb-template-selected-dot" aria-hidden="true" /> : null}
                                                {item.title}
                                            </strong>
                                            <span>{item.sceneLabel}</span>
                                        </div>
                                    </button>
                                );
                            })}
                        </div>
                    ))}
                </div>
            ) : (
                <div className="swb-empty-state" role="status">
                    <strong>没有匹配的创作模板</strong>
                    {hasActiveFilters ? (
                        <button
                            type="button"
                            className="swb-btn"
                            onClick={() => {
                                setPrimaryTab("全部");
                                setSecondaryFormatId("all");
                                setFormFilter("all");
                                setModelFilter("all");
                                setSearch("");
                            }}
                        >
                            重置筛选条件
                        </button>
                    ) : null}
                </div>
            )}
        </section>
    );
}
