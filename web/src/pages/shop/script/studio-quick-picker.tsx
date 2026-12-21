import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { Check, Search, Sparkles, X } from "lucide-react";
import { useMemo, useState } from "react";

import { AntTooltip as Tooltip } from "@/components/ui/base/tooltip/ant-tooltip";
import type { StudioEntry } from "@/services/api/studio-catalog";
import { SCRIPT_FORMAT_COVERS } from "../shop-covers";
import { studioCover } from "./library/studio-covers";

const MODEL_VERSION_NOISE = /^(seedance|minimax|hailuo|kling|可灵|vidu|veo|sora|wan|通义)/i;
const DOUYIN_RECOMMENDED_LABEL = "抖音高转化推荐";
const DOUYIN_RECOMMENDED_IDS: Record<"hook" | "style" | "creative" | "skill", ReadonlySet<string>> = {
    hook: new Set([
        "audience-callout",
        "pain-first-frame",
        "reverse-dissuade",
        "science-stop",
        "factory-craft-hook",
        "red-black-compare",
        "value-anchor-shock",
        "social-banter-hook",
        "contrast",
        "reveal",
        "unbox-sound",
        "small-test",
    ]),
    style: new Set([
        "science-commerce",
        "iphone-ugc-raw",
        "factory-docu-real",
        "warm-home-sunlit",
        "pov-handheld-real",
        "clean-white-studio",
        "appetizing-warm-macro",
        "luxury-champagne-gold",
        "warm-cinema-film",
        "dark-lab-test",
        "red-black-split-real",
        "dopamine-vivid-pop",
        "felt-miniature-hybrid",
    ]),
    creative: new Set([
        "alien-science-commerce",
        "douyin-hardcore-test",
        "factory-source-direct",
        "product-pov-talk",
        "immersive-asmr-sell",
        "anti-pitfall-spoken",
        "micro-world-real-sell",
        "ancient-absurd-commerce",
        "retro-wuxia",
        "ceo-drama",
        "problem",
        "review",
        "unbox",
        "story",
    ]),
    skill: new Set(["science-commerce", "reversal", "product-demo", "hook-lab", "sales-script", "unbox-skill", "creator-reel"]),
};

function resolvePickerCover(entry: StudioEntry): string | undefined {
    const direct = studioCover(entry.id);
    if (direct) return direct;
    const text = `${entry.id} ${entry.label} ${entry.category} ${entry.note}`;
    if (/探店|门店|餐饮|食品/.test(text)) return SCRIPT_FORMAT_COVERS["store-visit"];
    if (/品牌|TVC|质感|首饰|时装/i.test(text)) return SCRIPT_FORMAT_COVERS["brand-story"];
    if (/反转|短剧|剧情|悬念/.test(text)) return SCRIPT_FORMAT_COVERS["twist"];
    if (/开箱|拆箱|新品/.test(text)) return SCRIPT_FORMAT_COVERS["demo"];
    if (/口播|达人|种草/.test(text)) return SCRIPT_FORMAT_COVERS["talking-sell"];
    if (/痛点|实证|科普/.test(text)) return SCRIPT_FORMAT_COVERS["pain-solve"];
    return SCRIPT_FORMAT_COVERS["creative-planning"] || SCRIPT_FORMAT_COVERS["drama-commerce"];
}

export function StudioQuickPicker<T extends StudioEntry>({ kind, label, options, selected, onSelect }: { kind: "hook" | "style" | "creative" | "skill"; label: string; options: readonly T[]; selected?: T; onSelect: (picked?: T) => void }) {
    const reduced = useReducedMotion();
    const [search, setSearch] = useState("");
    const [category, setCategory] = useState("全部");

    const categories = useMemo(() => {
        const set = new Set<string>();
        for (const item of options) {
            if (item.category && !MODEL_VERSION_NOISE.test(item.category.trim())) {
                set.add(item.category.trim());
            }
        }
        const list = [...set];
        const recSet = DOUYIN_RECOMMENDED_IDS[kind];
        const hasRec = options.some((item) => recSet.has(item.id));
        const head = hasRec ? ["全部", DOUYIN_RECOMMENDED_LABEL] : ["全部"];
        return list.length > 0 ? [...head, ...list] : hasRec ? head : [];
    }, [kind, options]);

    const visible = useMemo(() => {
        const q = search.trim().toLowerCase();
        const recSet = DOUYIN_RECOMMENDED_IDS[kind];
        return options.filter((item) => {
            if (category === DOUYIN_RECOMMENDED_LABEL) {
                if (!recSet.has(item.id)) return false;
            } else if (category !== "全部" && item.category !== category && !(item.tags || []).includes(category)) {
                return false;
            }
            if (!q) return true;
            return [item.label, item.note, item.category, ...(item.tags || [])].some((field) => field?.toLowerCase().includes(q));
        });
    }, [kind, options, category, search]);

    return (
        <div className="swb-qp" data-kind={kind}>
            <div className="swb-qp-toolbar">
                <label className="swb-qp-search">
                    <Search className="size-3.5" aria-hidden />
                    <input type="search" value={search} placeholder={`搜索${label}…`} aria-label={`搜索${label}`} onChange={(event) => setSearch(event.target.value)} />
                    {search ? (
                        <button type="button" aria-label="清空搜索" onClick={() => setSearch("")}>
                            <X className="size-3.5" />
                        </button>
                    ) : null}
                </label>

                {selected ? (
                    <motion.button type="button" className="swb-qp-clear" whileTap={reduced ? undefined : { scale: 0.96 }} onClick={() => onSelect(undefined)}>
                        <X className="size-3.5" />
                        <span>取消「{selected.label}」</span>
                    </motion.button>
                ) : null}
            </div>

            {categories.length > 0 ? (
                <div className="swb-qp-cats" role="tablist" aria-label={`${label}分类`}>
                    {categories.map((cat) => {
                        const active = category === cat;
                        return (
                            <button key={cat} type="button" role="tab" aria-selected={active} className="swb-qp-cat" data-active={active || undefined} onClick={() => setCategory(cat)}>
                                {active ? <motion.span layoutId={`qp-cat-pill-${kind}`} className="swb-qp-cat-pill" transition={reduced ? { duration: 0 } : { type: "spring", stiffness: 520, damping: 36 }} /> : null}
                                <span className="swb-qp-cat-text">{cat}</span>
                            </button>
                        );
                    })}
                </div>
            ) : null}

            <div className="swb-qp-grid-wrap">
                {visible.length > 0 ? (
                    <motion.div key={`${kind}-${category}`} className="swb-qp-grid" initial={reduced ? false : { opacity: 0, y: 6 }} animate={{ opacity: 1, y: 0 }} transition={{ duration: 0.18, ease: [0.22, 1, 0.36, 1] }}>
                        {visible.map((item) => {
                            const isSelected = selected?.id === item.id;
                            const cover = resolvePickerCover(item);
                            const tipText = item.note || item.guidance || `应用「${item.label}」${label}设定`;
                            return (
                                <Tooltip key={item.id} title={tipText} mouseEnterDelay={0.35}>
                                    <motion.button
                                        type="button"
                                        className="swb-qp-card"
                                        data-selected={isSelected || undefined}
                                        aria-pressed={isSelected}
                                        whileHover={reduced ? undefined : { y: -2 }}
                                        whileTap={reduced ? undefined : { scale: 0.98 }}
                                        onClick={() => onSelect(isSelected ? undefined : item)}
                                    >
                                        <span className="swb-qp-cover">
                                            {cover ? <img src={cover} alt="" loading="lazy" decoding="async" /> : <Sparkles className="size-4" />}
                                            <AnimatePresence>
                                                {isSelected ? (
                                                    <motion.span className="swb-qp-check" initial={{ scale: 0.6, opacity: 0 }} animate={{ scale: 1, opacity: 1 }} exit={{ scale: 0.6, opacity: 0 }} transition={{ duration: 0.15 }}>
                                                        <Check className="size-3.5" strokeWidth={2.6} />
                                                    </motion.span>
                                                ) : null}
                                            </AnimatePresence>
                                        </span>
                                        <span className="swb-qp-meta">
                                            <strong>{item.label}</strong>
                                            {item.note ? <small>{item.note}</small> : null}
                                        </span>
                                    </motion.button>
                                </Tooltip>
                            );
                        })}
                    </motion.div>
                ) : (
                    <div className="swb-qp-empty">
                        <span>没有找到匹配的{label}</span>
                        {search || category !== "全部" ? (
                            <button
                                type="button"
                                className="swb-btn is-ghost"
                                style={{ height: 28, fontSize: 12 }}
                                onClick={() => {
                                    setSearch("");
                                    setCategory("全部");
                                }}
                            >
                                重置筛选
                            </button>
                        ) : null}
                    </div>
                )}
            </div>
        </div>
    );
}
