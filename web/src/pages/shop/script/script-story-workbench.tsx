import { Check, ChevronRight, Edit3, History, RefreshCw, ShieldAlert, Sparkles, Wand2 } from "lucide-react";
import { useEffect, useMemo, useState, type KeyboardEvent } from "react";

import type { ViralPlan } from "@/pages/ecommerce/video/use-viral-plan";
import {
    isChildProductInsight,
    normalizeViralCreativeSettings,
    normalizeViralProductEntryPace,
    parsePlotSegmentsForDisplay,
    VIRAL_ATTRACTION_DIRECTIONS,
    VIRAL_MARKETING_INTENSITIES,
    VIRAL_OPENING_INTENSITIES,
    VIRAL_PRODUCT_ENTRY_MODES,
} from "@/pages/ecommerce/video/viral-plan-model";
import type { StudioCatalog } from "@/services/api/studio-catalog";
import type { ViralOpeningCandidate, ViralOpeningEditInput, ViralPlanOptions, ViralProductEntryPace, ViralStoryOptimizeAction, ViralStudioTimingPlan, ViralWebResearch } from "@/services/api/viral-plan";
import type { ScriptFormat } from "../script-formats";
import { studioChoiceTags } from "./script-studio-prompt";

export type StorySubStage = "settings" | "openings" | "story";

const QUICK_STORY_OPTIMIZATIONS: readonly { action: ViralStoryOptimizeAction; label: string; tip: string }[] = [
    { action: "strengthen_conflict", label: "加强冲突", tip: "保留当前开场与商品，强化人物利益对立与紧迫感" },
    { action: "add_twist", label: "增加反转", tip: "增加合理伏笔与意外结局反转" },
    { action: "boost_payoff", label: "加强爽感", tip: "拉大前期压迫与后期破局的情绪反差" },
    { action: "increase_tension", label: "增加情感张力", tip: "强化眼神互动、潜台词与情绪拉扯" },
    { action: "reduce_ad_feel", label: "弱化广告感", tip: "减少口播推销，完全靠实际操作体现价值" },
    { action: "enhance_product_demo", label: "增强商品展示", tip: "补充更清晰的商品真实操作步骤与使用结果" },
    { action: "polish_dialogue", label: "优化对白", tip: "提升口语化与生活感，严格适配自然语速" },
    { action: "rewrite_keep_opening", label: "重新写剧情", tip: "保留已确认的黄金三秒，重新构思后续冲突与反转" },
];

const LEGACY_PACE_PILLS: readonly { value: ViralProductEntryPace; label: string; hint: string }[] = [
    { value: "", label: "AI 推荐", hint: "按爆款趋势与时长自动判定" },
    { value: "early", label: "前段快出 0–5s", hint: "先钩子停滑，5 秒内快速露品" },
    { value: "mid", label: "中段破局 6–15s", hint: "前 3 秒纯冲突/抽象，6–15 秒登场" },
    { value: "late", label: "后段反转 15s+", hint: "前段铺足悬念，后段高光反转露品" },
];

const PRODUCT_STATE_LABELS: Record<string, string> = {
    VISIBLE: "商品登场",
    IN_USE: "实际操作",
    RESULT: "效果兑现",
};

function padTwo(n: number) {
    return String(Math.max(0, Math.floor(n))).padStart(2, "0");
}

export function StoryTimingPlanCard({ plan }: { plan?: ViralStudioTimingPlan }) {
    if (!plan) return null;
    const rows = [
        ["黄金三秒策略", plan.golden3sStrategy],
        ["出场时机分析", plan.productEntryReason],
        ["近期爆款与分镜观察", plan.trendInsights],
    ].filter((entry): entry is [string, string] => Boolean(entry[1]?.trim()));
    if (!plan.productEntryWindow?.trim() && !rows.length) return null;
    return (
        <article className="ss-studio-timing" aria-label="黄金三秒与产品出场策略">
            <div className="ss-studio-timing-head">
                <small>爆款节奏与出场策略</small>
                {plan.productEntryWindow?.trim() ? <span className="ss-studio-timing-badge">产品最佳出场：{plan.productEntryWindow}</span> : null}
            </div>
            {rows.length ? (
                <dl className="ss-studio-timing-grid">
                    {rows.map(([label, value]) => (
                        <div key={label}>
                            <dt>{label}</dt>
                            <dd>{value}</dd>
                        </div>
                    ))}
                </dl>
            ) : null}
        </article>
    );
}

export function StoryWebResearchCard({ research, lessons }: { research?: ViralWebResearch; lessons?: string[] | null }) {
    if (!research) return null;
    if (research.status !== "found" || !research.sources?.length) {
        return <p className="ss-run-note">本次按平台爆款规律、商品信息和知识库分析黄金三秒与出场时段。{research.status === "empty" ? "未找到近 30 天有日期的公开案例。" : "联网搜索暂未返回结果。"}</p>;
    }
    return (
        <details className="ss-web-research">
            <summary>近期爆款联网参考 · {research.sources.length} 条</summary>
            {research.queries?.length ? <p className="ss-web-queries">检索关键词：{research.queries.join(" ｜ ")}</p> : null}
            <ul>
                {research.sources.map((source, index) => (
                    <li key={source.url}>
                        <a href={source.url} target="_blank" rel="noopener noreferrer">
                            {source.title}
                        </a>
                        <small>{[source.site, source.publishTime.slice(0, 10)].filter(Boolean).join(" · ")}</small>
                        {lessons?.[index] && (
                            <p className="ss-case-lesson">
                                <strong>{source.summary?.startsWith("视频画面") ? "视频参考" : "文字参考"}</strong> · {lessons[index]}
                            </p>
                        )}
                    </li>
                ))}
            </ul>
        </details>
    );
}

/** 轻量级剧情创作配置组件（可在「看懂商品」与「写剧情·阶段一」共用，独立于世界观/美术风格）。 */
export function StoryCreativeSettingsFields({ p, compact = false, lockedMode = false }: { p: ViralPlan; compact?: boolean; lockedMode?: boolean }) {
    const settings = normalizeViralCreativeSettings(p.options.creativeSettings || p.analysis?.creativeSettings, p.options.productEntryPace);
    const childProduct = isChildProductInsight(p.insight, p.options.supplement);
    const update = (patchValues: Partial<typeof settings>) => {
        if (typeof p.patchCreativeSettings === "function") {
            p.patchCreativeSettings(patchValues);
            return;
        }
        const next = normalizeViralCreativeSettings({ ...settings, ...patchValues }, p.options.productEntryPace);
        p.patch?.({
            creativeSettings: next,
            productEntryPace: next.productEntryMode === "auto" ? undefined : next.productEntryMode,
        });
    };

    return (
        <section className="ss-creative-settings" data-compact={compact || undefined} aria-label="剧情吸引力与创作设置">
            <div className="ss-cs-group">
                <div className="ss-cs-label-row">
                    <h5>剧情吸引力方向</h5>
                    <small>{lockedMode ? "在已锁定的模板与风格内部叠加情绪张力（不会改变已选风格）" : "与所选世界观/画面风格相互独立，可自由组合"}</small>
                </div>
                <div className="ss-studio-pace-pills" role="radiogroup" aria-label="剧情吸引力方向">
                    {VIRAL_ATTRACTION_DIRECTIONS.map((item) => {
                        const blocked = childProduct && item.value === "flirty_twist";
                        const active = settings.attractionDirection === item.value;
                        return (
                            <button
                                key={item.value}
                                type="button"
                                role="radio"
                                aria-checked={active}
                                aria-pressed={active}
                                data-active={active || undefined}
                                disabled={p.running || blocked}
                                title={blocked ? "儿童或亲子商品不适用暧昧反转方向" : item.hint}
                                onClick={() => update({ attractionDirection: item.value })}
                            >
                                {item.label}
                            </button>
                        );
                    })}
                </div>
            </div>

            <div className="ss-cs-row-grid">
                <div className="ss-cs-group">
                    <h5>开场吸引力</h5>
                    <div className="ss-studio-pace-pills" role="radiogroup" aria-label="开场吸引力">
                        {VIRAL_OPENING_INTENSITIES.map((item) => {
                            const active = settings.openingIntensity === item.value;
                            return (
                                <button
                                    key={item.value}
                                    type="button"
                                    role="radio"
                                    aria-checked={active}
                                    aria-pressed={active}
                                    data-active={active || undefined}
                                    disabled={p.running}
                                    title={item.hint}
                                    onClick={() => update({ openingIntensity: item.value })}
                                >
                                    {item.label}
                                </button>
                            );
                        })}
                    </div>
                </div>

                <div className="ss-cs-group">
                    <h5>商品介入方式</h5>
                    <div className="ss-studio-pace-pills" role="radiogroup" aria-label="商品介入方式">
                        {VIRAL_PRODUCT_ENTRY_MODES.map((item) => {
                            const active = settings.productEntryMode === item.value;
                            return (
                                <button
                                    key={item.value}
                                    type="button"
                                    role="radio"
                                    aria-checked={active}
                                    aria-pressed={active}
                                    data-active={active || undefined}
                                    disabled={p.running}
                                    title={item.hint}
                                    onClick={() => update({ productEntryMode: item.value })}
                                >
                                    {item.label}
                                </button>
                            );
                        })}
                    </div>
                </div>

                <div className="ss-cs-group">
                    <h5>营销浓度</h5>
                    <div className="ss-studio-pace-pills" role="radiogroup" aria-label="营销浓度">
                        {VIRAL_MARKETING_INTENSITIES.map((item) => {
                            const active = settings.marketingIntensity === item.value;
                            return (
                                <button
                                    key={item.value}
                                    type="button"
                                    role="radio"
                                    aria-checked={active}
                                    aria-pressed={active}
                                    data-active={active || undefined}
                                    disabled={p.running}
                                    title={item.hint}
                                    onClick={() => update({ marketingIntensity: item.value })}
                                >
                                    {item.label}
                                </button>
                            );
                        })}
                    </div>
                </div>
            </div>

            <details className="ss-cs-advanced" open={Boolean(settings.customRequirement.trim()) || undefined}>
                <summary>高级创作要求（选填）</summary>
                <div className="ss-cs-advanced-body">
                    <textarea
                        rows={2}
                        maxLength={600}
                        disabled={p.running}
                        value={settings.customRequirement}
                        aria-label="自定义创作要求"
                        placeholder="例如：希望开头有一点暧昧误会，中间出现身份反转，最后搞笑收尾。"
                        onChange={(e) => update({ customRequirement: e.target.value })}
                    />
                </div>
            </details>
        </section>
    );
}

/** 黄金三秒生成期间的三卡片骨架屏（与真实三列布局一致，展示真实阶段文本，不伪造百分比或倒计时）。 */
function OpeningCardsSkeleton({ stageNote }: { stageNote: string }) {
    return (
        <section className="ss-g3s-wrap" aria-busy="true" aria-label="正在生成黄金三秒">
            <div className="ss-g3s-head">
                <div>
                    <h3>正在构思黄金三秒方案</h3>
                    <p>{stageNote}</p>
                </div>
            </div>
            <div className="ss-g3s-grid">
                {["方案 A", "方案 B", "方案 C"].map((label) => (
                    <div key={label} className="ss-g3s-card is-skeleton" aria-hidden="true">
                        <div className="ss-g3s-card-top">
                            <span className="ss-g3s-slot">{label}</span>
                            <i className="ss-skel-pill" />
                        </div>
                        <i className="ss-skel-line is-title" />
                        <i className="ss-skel-line" />
                        <i className="ss-skel-box" />
                        <i className="ss-skel-line is-short" />
                        <i className="ss-skel-line is-short" />
                    </div>
                ))}
            </div>
        </section>
    );
}

function OpeningCandidateCard({
    candidate,
    slotLabel,
    selected,
    recommended,
    rewriting,
    disabled,
    onSelect,
    onRewrite,
    onSaveEdit,
}: {
    candidate: ViralOpeningCandidate;
    slotLabel: string;
    selected: boolean;
    recommended: boolean;
    rewriting: boolean;
    disabled: boolean;
    onSelect: () => void;
    onRewrite: () => void;
    onSaveEdit: (edit: ViralOpeningEditInput) => Promise<boolean>;
}) {
    const [editing, setEditing] = useState(false);
    const [title, setTitle] = useState(candidate.title);
    const [action, setAction] = useState(candidate.action);
    const [dialogue, setDialogue] = useState(candidate.dialogue);
    const [speaker, setSpeaker] = useState(candidate.speaker);
    const [charactersText, setCharactersText] = useState((candidate.characters || []).join("、"));
    const [storyDirection, setStoryDirection] = useState(candidate.storyDirection);
    const [productEntry, setProductEntry] = useState(candidate.productEntry);

    useEffect(() => {
        setTitle(candidate.title);
        setAction(candidate.action);
        setDialogue(candidate.dialogue);
        setSpeaker(candidate.speaker);
        setCharactersText((candidate.characters || []).join("、"));
        setStoryDirection(candidate.storyDirection);
        setProductEntry(candidate.productEntry);
        setEditing(false);
    }, [candidate]);

    const handleCardKey = (e: KeyboardEvent<HTMLElement>) => {
        if (editing || disabled) return;
        if (e.key === "Enter" || e.key === " ") {
            e.preventDefault();
            onSelect();
        }
    };

    const submitEdit = async () => {
        const characters = charactersText
            .split(/[、，,/\s]+/u)
            .map((s) => s.trim())
            .filter(Boolean);
        const ok = await onSaveEdit({
            title: title.trim() || candidate.title,
            firstFrame: action.trim().slice(0, 120),
            action: action.trim(),
            dialogue: dialogue.trim(),
            speaker: speaker.trim(),
            characters,
            suspense: candidate.suspense,
            storyDirection: storyDirection.trim(),
            productEntry: productEntry.trim(),
            payoff: candidate.payoff,
        });
        if (ok) setEditing(false);
    };

    return (
        <article
            className="ss-g3s-card"
            data-selected={selected || undefined}
            data-rewriting={rewriting || undefined}
            role={editing ? undefined : "radio"}
            aria-checked={editing ? undefined : selected}
            tabIndex={editing || disabled ? -1 : 0}
            onClick={() => {
                if (!editing && !disabled) onSelect();
            }}
            onKeyDown={handleCardKey}
        >
            <header className="ss-g3s-card-top">
                <div className="ss-g3s-card-badges">
                    <span className="ss-g3s-slot">{slotLabel}</span>
                    <span className="ss-g3s-tag">
                        {candidate.category}
                        {candidate.hookType ? ` · ${candidate.hookType}` : ""}
                    </span>
                </div>
                <div className="ss-g3s-card-right">
                    {recommended ? <span className="ss-g3s-rec">AI 推荐</span> : null}
                    {selected ? (
                        <span className="ss-g3s-check" aria-label="已选中">
                            <Check className="size-3.5" />
                        </span>
                    ) : null}
                </div>
            </header>

            {editing ? (
                <div className="ss-g3s-edit-form" onClick={(e) => e.stopPropagation()}>
                    <label>
                        <span>开场标题</span>
                        <input value={title} maxLength={40} onChange={(e) => setTitle(e.target.value)} />
                    </label>
                    <label>
                        <span>0–3秒开场动作</span>
                        <textarea rows={2} maxLength={220} value={action} onChange={(e) => setAction(e.target.value)} />
                    </label>
                    <div className="ss-g3s-edit-row">
                        <label>
                            <span>发言角色</span>
                            <input value={speaker} maxLength={32} placeholder="如：老板娘" onChange={(e) => setSpeaker(e.target.value)} />
                        </label>
                        <label>
                            <span>人物列表</span>
                            <input value={charactersText} maxLength={80} placeholder="顿号分隔" onChange={(e) => setCharactersText(e.target.value)} />
                        </label>
                    </div>
                    <label>
                        <span>第一句核心对白（3秒内）</span>
                        <input value={dialogue} maxLength={60} onChange={(e) => setDialogue(e.target.value)} />
                    </label>
                    <label>
                        <span>后续剧情走向</span>
                        <textarea rows={2} maxLength={240} value={storyDirection} onChange={(e) => setStoryDirection(e.target.value)} />
                    </label>
                    <label>
                        <span>商品介入方式</span>
                        <input value={productEntry} maxLength={220} onChange={(e) => setProductEntry(e.target.value)} />
                    </label>
                    <div className="ss-g3s-edit-actions">
                        <button type="button" className="ss-ghost" disabled={disabled} onClick={() => setEditing(false)}>
                            取消
                        </button>
                        <button type="button" className="ss-primary" disabled={disabled || !action.trim() || !storyDirection.trim()} onClick={() => void submitEdit()}>
                            保存修改
                        </button>
                    </div>
                </div>
            ) : (
                <>
                    <div className="ss-g3s-card-mid">
                        <h4>《{candidate.title}》</h4>
                        <p className="ss-g3s-action">{candidate.action || candidate.firstFrame}</p>
                        {candidate.dialogue ? (
                            <blockquote className="ss-g3s-dialogue">
                                {candidate.speaker ? <cite>{candidate.speaker}：</cite> : null}
                                <span>“{candidate.dialogue}”</span>
                            </blockquote>
                        ) : (
                            <blockquote className="ss-g3s-dialogue is-silent">
                                <span>（纯画面无台词悬念开场）</span>
                            </blockquote>
                        )}
                    </div>

                    <dl className="ss-g3s-meta">
                        <div>
                            <dt>后续走向</dt>
                            <dd>{candidate.storyDirection}</dd>
                        </div>
                        <div>
                            <dt>商品介入</dt>
                            <dd>{candidate.productEntry}</dd>
                        </div>
                    </dl>

                    <details className="ss-g3s-more" onClick={(e) => e.stopPropagation()}>
                        <summary>展开详情</summary>
                        <dl className="ss-g3s-meta is-detail">
                            {candidate.suspense ? (
                                <div>
                                    <dt>核心悬念</dt>
                                    <dd>{candidate.suspense}</dd>
                                </div>
                            ) : null}
                            {candidate.payoff ? (
                                <div>
                                    <dt>结局回收</dt>
                                    <dd>{candidate.payoff}</dd>
                                </div>
                            ) : null}
                            {candidate.characters?.length ? (
                                <div>
                                    <dt>核心角色</dt>
                                    <dd>{candidate.characters.join(" · ")}</dd>
                                </div>
                            ) : null}
                            {candidate.recommendationReason ? (
                                <div>
                                    <dt>推荐理由</dt>
                                    <dd>{candidate.recommendationReason}</dd>
                                </div>
                            ) : null}
                        </dl>
                    </details>

                    <footer className="ss-g3s-card-foot" onClick={(e) => e.stopPropagation()}>
                        <button type="button" className={selected ? "ss-primary" : "ss-ghost"} aria-pressed={selected} disabled={disabled} onClick={onSelect}>
                            {selected ? "已选此开场" : "选择此开场"}
                        </button>
                        <div className="ss-g3s-card-tools">
                            <button type="button" className="ss-ghost" disabled={disabled} aria-label={`编辑${slotLabel}`} onClick={() => setEditing(true)}>
                                <Edit3 className="size-3.5" /> 编辑
                            </button>
                            <button type="button" className="ss-ghost" disabled={disabled} aria-label={`单独重写${slotLabel}`} onClick={onRewrite}>
                                <RefreshCw className={`size-3.5${rewriting ? " animate-spin" : ""}`} /> {rewriting ? "重写中…" : "单独重写"}
                            </button>
                        </div>
                    </footer>
                </>
            )}
        </article>
    );
}

/** 「写剧情」完整三阶段工作台：1. 设定剧情方向 → 2. 选择黄金三秒 → 3. 生成和确认完整剧情。 */
export function ScriptStoryWorkbench({
    p,
    format,
    studioCatalog,
    webSearchReady,
    assetPending,
    onBeginEdit,
    onLegacyWriteStory,
    subStage,
    setSubStage,
}: {
    p: ViralPlan;
    format?: ScriptFormat;
    studioCatalog?: StudioCatalog;
    webSearchReady: boolean;
    assetPending: boolean;
    onBeginEdit: () => void;
    onLegacyWriteStory: (extra?: Partial<ViralPlanOptions>) => void;
    subStage: StorySubStage;
    setSubStage: (stage: StorySubStage) => void;
}) {
    const story = p.story;
    const hasStory = Boolean(story && (p.storyMatchesSettings ?? p.storyReady));
    const candidates = p.analysis?.openingCandidates || [];
    const recommendedId = p.analysis?.recommendedOpeningId || "";
    const selectedOpeningId = p.analysis?.selectedOpeningId || "";
    const openingHistory = p.analysis?.openingHistory || [];
    const review = p.analysis?.scriptReview || story?.review;
    const hasEnhancedActions = typeof p.generateOpenings === "function";

    const [customOpen, setCustomOpen] = useState(false);
    const [customPrompt, setCustomPrompt] = useState("");
    const [customDialogue, setCustomDialogue] = useState("");
    const [customSpeaker, setCustomSpeaker] = useState("");
    const [historyOpen, setHistoryOpen] = useState(false);

    const [paceDraft, setPaceDraft] = useState<ViralProductEntryPace>(normalizeViralProductEntryPace(story?.productEntryPace ?? p.options.productEntryPace));
    const [revisionDraft, setRevisionDraft] = useState("");

    useEffect(() => {
        setPaceDraft(normalizeViralProductEntryPace(story?.productEntryPace ?? p.options.productEntryPace));
    }, [story?.id, story?.productEntryPace, p.options.productEntryPace]);

    const storyTags = useMemo(() => studioChoiceTags(story?.choices || p.options.studioChoices, studioCatalog), [story?.choices, p.options.studioChoices, studioCatalog]);
    const lockedItems = useMemo(() => {
        const list: { key: string; prefix: string; label: string }[] = [];
        if (format && format.id !== "free") {
            list.push({ key: `format:${format.id}`, prefix: "场景模板", label: format.label });
        }
        if (format?.id === "drama-commerce" && p.options.dramaStyle && p.options.dramaStyle !== "custom") {
            list.push({ key: `drama:${p.options.dramaStyle}`, prefix: "短剧风格", label: p.options.dramaStyle === "reference" ? "跟随参考片" : p.options.dramaStyle });
        }
        for (const tag of storyTags) {
            list.push(tag);
        }
        return list;
    }, [format, p.options.dramaStyle, storyTags]);
    const isLockedMode = lockedItems.length > 0;
    const activeSettings = normalizeViralCreativeSettings(story?.creativeSettings || p.options.creativeSettings || p.analysis?.creativeSettings, story?.productEntryPace ?? p.options.productEntryPace);
    const attractionLabel = VIRAL_ATTRACTION_DIRECTIONS.find((d) => d.value === activeSettings.attractionDirection)?.label || "智能推荐";

    const displaySegments = useMemo(() => {
        if (!story) return [];
        return parsePlotSegmentsForDisplay(story.plot, story.seconds, p.analysis?.scriptSegments || story.segments);
    }, [story, p.analysis?.scriptSegments]);

    const errorIssues = (review?.issues || []).filter((i) => i.severity === "error");
    const suggestionIssues = (review?.issues || []).filter((i) => i.severity !== "error");
    const downstreamStale = Boolean(hasStory && p.batches.length > 0 && p.scriptModelIssue);

    const handleGenerateOpenings = async (refresh = false) => {
        if (!hasEnhancedActions) {
            onLegacyWriteStory();
            return;
        }
        setSubStage("openings");
        await p.generateOpenings(refresh);
    };

    const handleSubmitCustomOpening = async () => {
        if (!customPrompt.trim() && !customDialogue.trim()) return;
        const ok = await p.createCustomOpening({
            prompt: customPrompt.trim(),
            action: customPrompt.trim(),
            dialogue: customDialogue.trim(),
            speaker: customSpeaker.trim(),
        });
        if (ok) {
            setCustomOpen(false);
            setCustomPrompt("");
            setCustomDialogue("");
            setCustomSpeaker("");
            setSubStage("openings");
        }
    };

    const handleGenerateFullStory = async () => {
        if (!selectedOpeningId) return;
        const ok = await p.generateStoryFromOpening(selectedOpeningId);
        if (ok) setSubStage("story");
    };

    const handleRefineStory = () => {
        const trimmed = revisionDraft.trim();
        const nextPace = normalizeViralProductEntryPace(paceDraft) || undefined;
        setRevisionDraft("");
        if (hasEnhancedActions && story?.selectedOpening && nextPace === normalizeViralProductEntryPace(story?.productEntryPace)) {
            void p.optimizeStory(trimmed ? "custom" : "rewrite_keep_opening", trimmed || undefined);
            return;
        }
        onLegacyWriteStory({ productEntryPace: nextPace, storyRevision: trimmed || undefined });
    };

    const handleWebSearchRewrite = () => {
        if (hasEnhancedActions && (selectedOpeningId || story?.selectedOpening?.id)) {
            p.patch?.({ webSearch: true });
            void p.generateStoryFromOpening(selectedOpeningId || story?.selectedOpening?.id, true);
            return;
        }
        onLegacyWriteStory({ webSearch: true });
    };

    if (p.openingBusy === "generate" || p.openingBusy === "refresh") {
        return (
            <div className="ss-studio-stage">
                <OpeningCardsSkeleton stageNote={p.openingBusy === "refresh" ? "正在避开上一批创意，构思 3 个全新开场冲突…" : "正在分析商品适合的剧情方向，构思 3 个差异化黄金三秒方案…"} />
            </div>
        );
    }

    if (p.storyActionBusy === "generate" || p.storyActionBusy === "optimize" || p.storyActionBusy === "repair") {
        const statusTitle = p.storyActionBusy === "repair" ? "正在局部修复问题片段并重新核验…" : p.storyActionBusy === "optimize" ? "正在围绕当前开场定向优化剧情冲突与台词…" : "正在围绕你选择的黄金三秒创作完整剧情…";
        return (
            <div className="ss-studio-stage">
                <section className="ss-story-loading-card" role="status" aria-live="polite">
                    <div className="ss-story-loading-head">
                        <span className="ss-run-status-dot" aria-hidden="true" />
                        <strong>{statusTitle}</strong>
                    </div>
                    <ol className="ss-story-loading-steps">
                        <li>继承已确认的黄金三秒首句对白与核心悬念</li>
                        <li>按 {p.seconds} 秒时长编排矛盾升级、商品自然介入与二次反转</li>
                        <li>执行分段商品状态（未登场 / 露出 / 使用 / 结果）与真实性审核</li>
                    </ol>
                </section>
            </div>
        );
    }

    return (
        <div className="ss-studio-stage">
            {/* 写剧情内部三阶段导航条 */}
            <nav className="ss-story-subnav" aria-label="写剧情创作阶段">
                <button type="button" data-active={subStage === "settings" || undefined} disabled={p.running} onClick={() => setSubStage("settings")}>
                    <span>1</span> 设定剧情方向
                </button>
                <ChevronRight className="size-3.5" aria-hidden="true" />
                <button type="button" data-active={subStage === "openings" || undefined} disabled={p.running || (!candidates.length && !openingHistory.length)} onClick={() => setSubStage("openings")}>
                    <span>2</span> 选择黄金三秒{candidates.length ? `（${candidates.length}）` : ""}
                </button>
                <ChevronRight className="size-3.5" aria-hidden="true" />
                <button type="button" data-active={subStage === "story" || undefined} disabled={p.running || !hasStory} onClick={() => setSubStage("story")}>
                    <span>3</span> 完整剧情与确认
                </button>
            </nav>

            <div className="ss-lock-mode-bar" data-locked={isLockedMode || undefined} aria-label={isLockedMode ? "已锁定创作基因" : "自由创作模式"}>
                <div className="ss-lock-mode-head">
                    <span className="ss-lock-mode-badge">{isLockedMode ? "已锁定创作基因" : "自由创作 · 4 步成片"}</span>
                    <small>
                        {isLockedMode
                            ? "3 个黄金三秒与完整剧情严格在已选模板与风格框架内展开，仅变化切入点，绝不跑偏成其他风格"
                            : "未限定模板与风格，按「看懂商品 → 黄金三秒与剧情 → 资产 → 分镜」为你探索 3 种不同吸引力方向"}
                    </small>
                </div>
                {isLockedMode ? (
                    <div className="ss-studio-picked-list" aria-label="本剧情锁定的模板与风格">
                        {lockedItems.map((tag) => (
                            <span key={tag.key} className="ss-studio-template-chip is-static">
                                {tag.prefix}：{tag.label}
                            </span>
                        ))}
                    </div>
                ) : null}
            </div>

            {/* 阶段一：设定剧情方向 */}
            {subStage === "settings" ? (
                <section className="ss-stage-panel" aria-label="设定剧情方向">
                    <div className="ss-stage-panel-head">
                        <div>
                            <h3>设定剧情方向</h3>
                            <p>先确定吸引力路线、开场力度与商品介入方式，AI 将为你定制 3 个不同的黄金三秒开场供选择。</p>
                        </div>
                    </div>

                    <StoryCreativeSettingsFields p={p} lockedMode={isLockedMode} />

                    <div className="ss-stage-actions">
                        <button type="button" className="ss-primary" disabled={p.running || !p.fresh || Boolean(p.missing) || assetPending} onClick={() => void handleGenerateOpenings(false)}>
                            <Sparkles className="size-4" /> 生成黄金三秒
                        </button>
                        <button
                            type="button"
                            className="ss-ghost"
                            disabled={p.running || !p.fresh}
                            onClick={() => {
                                setCustomOpen(true);
                                setSubStage("openings");
                            }}
                        >
                            自定义开场
                        </button>
                        {candidates.length > 0 ? (
                            <button type="button" className="ss-ghost" disabled={p.running} onClick={() => setSubStage("openings")}>
                                查看已生成开场（{candidates.length}）
                            </button>
                        ) : null}
                        {hasStory ? (
                            <button type="button" className="ss-ghost" disabled={p.running} onClick={() => setSubStage("story")}>
                                返回当前完整剧情
                            </button>
                        ) : null}
                    </div>
                </section>
            ) : null}

            {/* 阶段二：选择黄金三秒 */}
            {subStage === "openings" ? (
                <section className="ss-g3s-wrap" aria-label="选择黄金三秒">
                    <div className="ss-g3s-head">
                        <div>
                            <h3>选择黄金三秒</h3>
                            <p>AI 为你设计了 3 个不同的剧情开场，选择最吸引你的一个，继续生成完整故事。</p>
                        </div>
                        <div className="ss-g3s-head-tools">
                            <button type="button" className="ss-ghost" disabled={p.running} onClick={() => setSubStage("settings")}>
                                调整剧情设置
                            </button>
                            {openingHistory.length > 1 ? (
                                <button type="button" className="ss-ghost" aria-expanded={historyOpen} disabled={p.running} onClick={() => setHistoryOpen((v) => !v)}>
                                    <History className="size-3.5" /> 历史开场（{openingHistory.length} 批）
                                </button>
                            ) : null}
                            {hasStory ? (
                                <button type="button" className="ss-ghost" disabled={p.running} onClick={() => setSubStage("story")}>
                                    保留原剧情返回
                                </button>
                            ) : null}
                        </div>
                    </div>

                    {historyOpen && openingHistory.length > 0 ? (
                        <div className="ss-g3s-history" aria-label="历史黄金三秒记录">
                            <strong>历史生成批次（点击任一方案可直接恢复选用）</strong>
                            {openingHistory
                                .slice()
                                .reverse()
                                .map((batch) => (
                                    <div key={batch.version} className="ss-g3s-history-batch">
                                        <small>第 {batch.version} 批</small>
                                        <div className="ss-g3s-history-items">
                                            {batch.candidates.map((cand) => (
                                                <button
                                                    key={cand.id}
                                                    type="button"
                                                    className="ss-ghost"
                                                    disabled={p.running}
                                                    onClick={() => {
                                                        void p.chooseOpening(cand.id, batch.version);
                                                        setHistoryOpen(false);
                                                    }}
                                                >
                                                    《{cand.title}》 · “{cand.dialogue || cand.action.slice(0, 14)}”
                                                </button>
                                            ))}
                                        </div>
                                    </div>
                                ))}
                        </div>
                    ) : null}

                    {candidates.length > 0 ? (
                        <div className="ss-g3s-grid" role="radiogroup" aria-label="黄金三秒候选方案">
                            {candidates.map((cand, index) => {
                                const slotLabel = cand.isCustom ? "自定义方案" : `方案 ${String.fromCharCode(65 + index)}`;
                                return (
                                    <OpeningCandidateCard
                                        key={cand.id}
                                        candidate={cand}
                                        slotLabel={slotLabel}
                                        selected={selectedOpeningId === cand.id}
                                        recommended={recommendedId === cand.id}
                                        rewriting={p.rewritingOpeningId === cand.id}
                                        disabled={p.running}
                                        onSelect={() => void p.chooseOpening(cand.id)}
                                        onRewrite={() => void p.rewriteOpening(cand.id)}
                                        onSaveEdit={(edit) => p.editOpening(cand.id, edit)}
                                    />
                                );
                            })}
                        </div>
                    ) : (
                        <div className="ss-g3s-empty">
                            <p>尚未生成黄金三秒候选，可立即生成三套创意开场或直接编写自定义开场。</p>
                        </div>
                    )}

                    {customOpen ? (
                        <section className="ss-g3s-custom-panel" aria-label="自定义开场">
                            <h4>自定义黄金三秒开场</h4>
                            <p>写下你想要的开场动作与第一句台词，AI 将严格保留你的核心创意并补全人物动机、悬念与商品衔接。</p>
                            <div className="ss-g3s-custom-fields">
                                <label>
                                    <span>开场情境与 0–3 秒动作</span>
                                    <textarea rows={2} maxLength={400} value={customPrompt} disabled={p.running} placeholder="例如：漂亮的老板娘突然把男主拉进仓库，神色紧张地关上门。" onChange={(e) => setCustomPrompt(e.target.value)} />
                                </label>
                                <div className="ss-g3s-edit-row">
                                    <label>
                                        <span>发言角色（选填）</span>
                                        <input value={customSpeaker} maxLength={32} disabled={p.running} placeholder="例如：老板娘" onChange={(e) => setCustomSpeaker(e.target.value)} />
                                    </label>
                                    <label>
                                        <span>第一句核心对白（选填，3秒内说完）</span>
                                        <input value={customDialogue} maxLength={60} disabled={p.running} placeholder="例如：趁我老公回来前，赶紧把它全运走！" onChange={(e) => setCustomDialogue(e.target.value)} />
                                    </label>
                                </div>
                            </div>
                            <div className="ss-g3s-edit-actions">
                                <button type="button" className="ss-ghost" disabled={p.running} onClick={() => setCustomOpen(false)}>
                                    收起
                                </button>
                                <button type="button" className="ss-primary" disabled={p.running || (!customPrompt.trim() && !customDialogue.trim())} onClick={() => void handleSubmitCustomOpening()}>
                                    {p.openingBusy === "custom" ? "正在补全开场…" : "生成并选用此自定义开场"}
                                </button>
                            </div>
                        </section>
                    ) : null}

                    <footer className="ss-g3s-bottom-bar">
                        <button type="button" className="ss-ghost" disabled={p.running || !p.fresh || Boolean(p.missing)} onClick={() => void handleGenerateOpenings(true)}>
                            <RefreshCw className="size-3.5" /> {candidates.length ? "换一批开场" : "生成黄金三秒"}
                        </button>
                        <button type="button" className="ss-ghost" disabled={p.running || !p.fresh} onClick={() => setCustomOpen((v) => !v)}>
                            <Edit3 className="size-3.5" /> 自定义开场
                        </button>
                        <span className="ss-foot-gap" />
                        <button
                            type="button"
                            className="ss-primary"
                            disabled={p.running || !selectedOpeningId || !p.fresh || Boolean(p.missing) || assetPending}
                            title={!selectedOpeningId ? "请先在上方卡片中选择一个黄金三秒方案" : undefined}
                            onClick={() => void handleGenerateFullStory()}
                        >
                            <Wand2 className="size-4" /> 根据此开场生成剧情
                        </button>
                    </footer>
                </section>
            ) : null}

            {/* 阶段三：完整剧情展示、审核与快捷优化 */}
            {subStage === "story" && story ? (
                <>
                    {downstreamStale ? (
                        <div className="ss-banner" role="status">
                            剧情版本已更新，此前已生成的资产与分镜均已安全保留在历史中；确认新剧情后请核对资产并更新分镜脚本。
                        </div>
                    ) : null}

                    {review && !review.passed ? (
                        <section className="ss-review-alert" role="alert" aria-label="剧情审核待修复项">
                            <div className="ss-review-alert-head">
                                <ShieldAlert className="size-4" />
                                <strong>剧情审核发现 {errorIssues.length} 处需调整项（原剧情已完整保留）</strong>
                            </div>
                            <ul className="ss-review-issue-list">
                                {errorIssues.map((iss, idx) => (
                                    <li key={`${iss.segment}-${idx}`}>
                                        <span className="ss-review-seg-tag">{iss.segment}</span>
                                        <div>
                                            <p>{iss.reason}</p>
                                            {iss.suggestion ? <small>修改建议：{iss.suggestion}</small> : null}
                                        </div>
                                    </li>
                                ))}
                            </ul>
                            <div className="ss-review-actions">
                                {hasEnhancedActions ? (
                                    <>
                                        <button type="button" className="ss-primary" disabled={p.running} onClick={() => void p.repairStorySegments()}>
                                            局部修复问题片段
                                        </button>
                                        <button type="button" className="ss-ghost" disabled={p.running} onClick={() => void p.reviewStory()}>
                                            {p.storyActionBusy === "review" ? "审核中…" : "重新审核"}
                                        </button>
                                    </>
                                ) : null}
                                <button type="button" className="ss-ghost" disabled={p.running} onClick={onBeginEdit}>
                                    手动编辑剧情
                                </button>
                            </div>
                        </section>
                    ) : null}

                    {story.decision ? (
                        <details className="ss-web-research ss-story-choice">
                            <summary>创作依据 · 五案择优 · 原稿 {story.decision.total} / 100</summary>
                            <p>
                                {story.decision.idea.approach} · {story.decision.final.reason}
                            </p>
                            <div className="ss-story-score">
                                {["黄金三秒", "剧情精彩度", "持续观看", "创意原创", "自然植入", "商品真实", "生成可行", "结尾记忆"].map((label, i) => (
                                    <span key={label}>
                                        {label}{" "}
                                        <b>
                                            {story?.decision?.final.scores[i]} / {[20, 20, 15, 15, 10, 10, 5, 5][i]}
                                        </b>
                                    </span>
                                ))}
                            </div>
                            <small>内部创作审核分，不代表真实播放量或完播率。</small>
                            <StoryTimingPlanCard plan={story.timingPlan} />
                            <StoryWebResearchCard research={story.webResearch} lessons={story.decision.lessons} />
                        </details>
                    ) : (
                        <StoryTimingPlanCard plan={story.timingPlan} />
                    )}

                    {/* 快捷剧情优化与微调栏 */}
                    <section className="ss-studio-refine" aria-label="快捷优化与微调剧情">
                        <div className="ss-studio-refine-head">
                            <small>快捷优化</small>
                            <div className="ss-studio-pace-pills" role="group" aria-label="快捷优化操作">
                                <button
                                    type="button"
                                    disabled={p.running || assetPending}
                                    title="返回黄金三秒选择界面，在确认新开场前保留当前完整剧情"
                                    onClick={() => {
                                        if (candidates.length > 0) setSubStage("openings");
                                        else void handleGenerateOpenings(false);
                                    }}
                                >
                                    更换开头
                                </button>
                                {QUICK_STORY_OPTIMIZATIONS.map((item) => (
                                    <button
                                        key={item.action}
                                        type="button"
                                        title={item.tip}
                                        disabled={p.running || !p.fresh || Boolean(p.missing) || assetPending}
                                        onClick={() => {
                                            if (hasEnhancedActions) {
                                                void p.optimizeStory(item.action, revisionDraft.trim() || undefined);
                                                setRevisionDraft("");
                                            } else {
                                                onLegacyWriteStory({ storyRevision: [item.label, revisionDraft.trim()].filter(Boolean).join("，").slice(0, 400) });
                                                setRevisionDraft("");
                                            }
                                        }}
                                    >
                                        {item.label}
                                    </button>
                                ))}
                            </div>
                        </div>

                        <div className="ss-studio-refine-head">
                            <small>产品出场时机</small>
                            <div className="ss-studio-pace-pills" role="group" aria-label="选择产品出场时机">
                                {LEGACY_PACE_PILLS.map((item) => (
                                    <button key={item.value || "auto"} type="button" title={item.hint} disabled={p.running} data-active={paceDraft === item.value || undefined} onClick={() => setPaceDraft(item.value)}>
                                        {item.label}
                                    </button>
                                ))}
                            </div>
                        </div>

                        <div className="ss-studio-refine-row">
                            <input
                                type="text"
                                maxLength={400}
                                disabled={p.running}
                                value={revisionDraft}
                                placeholder="一句话微调剧情（选填），例如：前3秒再反转一点，商品第15秒再登场"
                                aria-label="一句话微调剧情"
                                onChange={(event) => setRevisionDraft(event.target.value)}
                                onKeyDown={(event) => {
                                    if (event.key === "Enter" && !event.nativeEvent.isComposing) {
                                        event.preventDefault();
                                        handleRefineStory();
                                    }
                                }}
                            />
                            <button
                                type="button"
                                className={paceDraft !== normalizeViralProductEntryPace(story.productEntryPace) || revisionDraft.trim() ? "ss-primary ss-studio-refine-btn" : "ss-ghost ss-studio-refine-btn"}
                                disabled={p.running || !p.fresh || Boolean(p.missing) || assetPending}
                                onClick={handleRefineStory}
                            >
                                按调整重写
                            </button>
                        </div>
                    </section>

                    {webSearchReady && !story.webSearch ? (
                        <div className="ss-studio-web-cta">
                            <span>当前未开启联网检索，仅按平台规律与所选模板推演。</span>
                            <button type="button" className="ss-ghost" disabled={p.running || !p.fresh || Boolean(p.missing) || assetPending} onClick={handleWebSearchRewrite}>
                                开启抖音联网分析重写
                            </button>
                        </div>
                    ) : null}

                    {/* 完整剧情结构化分段展示 */}
                    <article className="ss-story-sheet" onDoubleClick={onBeginEdit}>
                        <header className="ss-story-sheet-head">
                            <div>
                                <div className="ss-story-sheet-meta">
                                    <span>{story.seconds} 秒短剧剧本</span>
                                    <span>·</span>
                                    <span>{[storyTags[0]?.label, attractionLabel].filter(Boolean).join(" × ")}</span>
                                    {review?.passed ? <span className="ss-story-verified-pill">审核通过</span> : null}
                                </div>
                                <h3>《{story.title || "剧情草稿"}》</h3>
                            </div>
                        </header>

                        {displaySegments.length > 0 ? (
                            <ol className="ss-story-segments" aria-label="分段剧情列表">
                                {displaySegments.map((seg, idx) => {
                                    const stateBadge = PRODUCT_STATE_LABELS[seg.productState];
                                    return (
                                        <li key={`${seg.startSec}-${seg.endSec}-${idx}`} className="ss-story-seg-card" data-hook={idx === 0 || undefined}>
                                            <div className="ss-story-seg-head">
                                                <span className="ss-story-seg-time">
                                                    {padTwo(seg.startSec)}–{padTwo(seg.endSec)}秒
                                                </span>
                                                <strong className="ss-story-seg-phase">{seg.phase || (idx === 0 ? "黄金开场" : "剧情推进")}</strong>
                                                {stateBadge ? <span className="ss-story-seg-state">{stateBadge}</span> : null}
                                            </div>
                                            {seg.action ? <p className="ss-story-seg-action">{seg.action}</p> : null}
                                            {seg.dialogues && seg.dialogues.length > 0 ? (
                                                <div className="ss-story-seg-dialogues">
                                                    {seg.dialogues.map((dlg, dIdx) => (
                                                        <p key={dIdx} className="ss-story-dialogue-line">
                                                            {dlg.speaker ? <strong>{dlg.speaker}：</strong> : null}
                                                            <span>“{dlg.line}”</span>
                                                        </p>
                                                    ))}
                                                </div>
                                            ) : null}
                                        </li>
                                    );
                                })}
                            </ol>
                        ) : (
                            <>
                                <div className="ss-studio-opening">
                                    <small>黄金三秒 · 0–3 秒</small>
                                    <p>{story.opening}</p>
                                </div>
                                <div className="ss-studio-plot">
                                    <p>{story.plot}</p>
                                </div>
                            </>
                        )}

                        {review?.passed && suggestionIssues.length > 0 ? (
                            <details className="ss-review-suggestions">
                                <summary>可选创作润色建议（{suggestionIssues.length} 条，不阻塞准备资产）</summary>
                                <ul>
                                    {suggestionIssues.map((iss, idx) => (
                                        <li key={idx}>
                                            <strong>{iss.segment}：</strong>
                                            {iss.reason}
                                            {iss.suggestion ? `（建议：${iss.suggestion}）` : ""}
                                        </li>
                                    ))}
                                </ul>
                            </details>
                        ) : null}
                    </article>

                    {!story.decision && <StoryWebResearchCard research={story.webResearch} />}
                </>
            ) : null}
        </div>
    );
}
