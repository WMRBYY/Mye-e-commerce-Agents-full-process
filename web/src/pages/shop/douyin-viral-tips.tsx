import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { ArrowUpRight, Check, ChevronDown, ChevronUp, Flame, Plus, RotateCcw, Sparkles } from "lucide-react";
import { useState } from "react";

import "./douyin-viral-tips.css";

export type DouyinViralTrend = {
    id: string;
    badge: string;
    title: string;
    metric: string;
    cue: string;
    formula: string;
    targetFormTag?: string;
    searchKeyword?: string;
    detailPrompt: string;
};

export const DOUYIN_VIRAL_TRENDS: ReadonlyArray<DouyinViralTrend> = [
    {
        id: "anti-common-sense",
        badge: "爆款趋势 01",
        title: "黄金3秒反常识钩子",
        metric: "前3秒留存 TOP",
        cue: "0.5s 音效急停 + 反直觉提问",
        formula: "跳过冗长开场，首句用反常识结论或情绪冲突打断滑动（如“90%的人买错了”），第3秒内必须亮出核心商品锚点。",
        targetFormTag: "剧情广告",
        detailPrompt: "首屏以反常识痛点对比抓眼球，大字标题直击误区，主次留白克制，第二屏立即用真实产品特写完成认知反转。",
    },
    {
        id: "pain-contrast",
        badge: "爆款趋势 02",
        title: "痛点实证·前后反差",
        metric: "完播率 +118%",
        cue: "同画面对比 + 可验证细节",
        formula: "先还原用户最抓狂的使用瞬间，再用一镜到底或分屏微距展示使用前后的直观变化，克制夸大宣传，信任感更高。",
        targetFormTag: "效果实证",
        detailPrompt: "采用真实使用前后同框对比构图，局部微距放大材质与工艺细节，文案精炼突出可验证的实测核心数据。",
    },
    {
        id: "peer-talking",
        badge: "爆款趋势 03",
        title: "平权听劝·闺蜜口播",
        metric: "高互动转化",
        cue: "过来人口吻 + 素人口碑感",
        formula: "告别喊麦式硬广，以“听劝/实测避坑”平视视角切入，配合手持实物近景与自然停顿，更容易建立高信任种草。",
        targetFormTag: "达人口播",
        detailPrompt: "整体调性真实生活化，减少过度包装硬广感，以自然手持场景与真实口碑短句建立亲和力与信任背书。",
    },
    {
        id: "plot-twist",
        badge: "爆款趋势 04",
        title: "剧情反转·道具破局",
        metric: "分享率翻倍",
        cue: "生活冲突 → 商品解围",
        formula: "用2秒微剧场冲突抛出悬念，把真实商品功能藏进扭转局面的关键动作里，结尾自然收束到卖点记忆点。",
        targetFormTag: "抖音爆款",
        detailPrompt: "采用强视觉叙事节奏，第一屏抛出情绪冲突与悬念，中段以产品关键动作破局，尾屏统一高级配色收束品牌记忆点。",
    },
];

export type DouyinTemplateViralMeta = {
    tag: string;
    tip: string;
};

/**
 * 抖音近期爆款模板角标与悬浮小提示映射（同时支持 studioTemplateId 与 `scene:*`）。
 */
export const DOUYIN_TEMPLATE_VIRAL_META: Record<string, DouyinTemplateViralMeta> = {
    story: {
        tag: "抖音近期爆款",
        tip: "前2秒生活冲突抛悬念，第3秒商品入画破局，完播率显著高于硬广",
    },
    mini: {
        tag: "高完播推荐",
        tip: "短剧式平视冲突切入，对话简短有力，极易撬动自然评论互动",
    },
    problem: {
        tag: "抖音爆款",
        tip: "首镜直击痛点画面，紧跟可验证的前后对比，种草转化率领先",
    },
    review: {
        tag: "高信任口播",
        tip: "“听劝避坑”第一人称口播+手持实物特写，大幅降低用户广告防备",
    },
    unbox: {
        tag: "ASMR 开箱热",
        tip: "前0.5秒撕膜/卡扣清脆声做听觉钩子，逐件展示配件真实质感",
    },
    "artifact-awakes": {
        tag: "近期黑马",
        tip: "微距纹饰光影苏醒奇观开场，视觉停顿率极高，适合国风与高客单品",
    },
    "ancient-absurd-commerce": {
        tag: "爆款短剧",
        tip: "古今反差荒诞叫卖制造强记忆点，前3秒留存突出、易引发二次传播",
    },
    "apocalypse-pitch": {
        tag: "高转发脑洞",
        tip: "强紧迫情景反差切入，用商品真实功能完成硬核反转收尾",
    },
    "viral-remake": {
        tag: "爆款复刻",
        tip: "对齐抖音高赞节奏卡点与前3秒钩子结构，快速迁移到自有商品",
    },
    "ceo-drama": {
        tag: "短剧爆款",
        tip: "强身份反差快节奏对白，让商品成为扭转冲突的关键道具",
    },
    "quick-fix": {
        tag: "实证热款",
        tip: "还原常见突发小意外，实测记录解决过程，天然具备高说服力",
    },
    "alien-science-commerce": {
        tag: "外星科普热",
        tip: "外星研究员全息扫描+缩微/巨物具象痛点，结尾丝滑切回真实手持实物",
    },
    "douyin-hardcore-test": {
        tag: "千川高转化",
        tip: "同条件红黑榜直观实测对比，用肉眼可见结果秒建信任",
    },
    "factory-source-direct": {
        tag: "源头信任流",
        tip: "源头车间/仓库手持直拍拆解材质工艺，打掉中间溢价顾虑",
    },
    "product-pov-talk": {
        tag: "AI 拟人爆款",
        tip: "商品拟人第一视角吐槽错误用法，幽默反转强力拉升完播与评论",
    },
    "immersive-asmr-sell": {
        tag: "ASMR 解压热",
        tip: "极近微距配高保真开封/按压触发音，视听解压拉满停留时长",
    },
    "anti-pitfall-spoken": {
        tag: "高CVR避坑",
        tip: "首句反向劝退拆穿选购误区，再拿实物逐条核验适合谁买",
    },
    "micro-world-real-sell": {
        tag: "微缩奇观热",
        tip: "微缩角色与真实比例商品反差同框，丝滑切回手部实操锁住原色",
    },
    "scene:drama-commerce": {
        tag: "抖音爆款",
        tip: "短剧剧情自然植入卖点，避免硬广跳失，兼顾高完播与挂车转化",
    },
    "scene:talking-sell": {
        tag: "高转化口播",
        tip: "平权闺蜜口吻+3秒核心利益点前置，适合日用、美妆与高频复购品",
    },
    "scene:pain-solve": {
        tag: "爆款公式",
        tip: "先给抓狂痛点再给对比结果，第1秒就让目标用户产生强烈代入",
    },
    "scene:twist": {
        tag: "高完播反转",
        tip: "前松后紧或反直觉开头，把真实卖点放在情绪反转的高潮节点",
    },
};

export function getTemplateViralMeta(studioTemplateId?: string, key?: string): DouyinTemplateViralMeta | undefined {
    if (studioTemplateId && DOUYIN_TEMPLATE_VIRAL_META[studioTemplateId]) {
        return DOUYIN_TEMPLATE_VIRAL_META[studioTemplateId];
    }
    if (key && DOUYIN_TEMPLATE_VIRAL_META[key]) {
        return DOUYIN_TEMPLATE_VIRAL_META[key];
    }
    return undefined;
}

export function DouyinViralRadarBar({
    activeFormFilter,
    onApplyTrendFilter,
    onResetTrendFilter,
}: {
    activeFormFilter: string;
    onApplyTrendFilter: (trend: DouyinViralTrend) => void;
    onResetTrendFilter: () => void;
}) {
    const reduced = useReducedMotion();
    const [selectedId, setSelectedId] = useState<string>(DOUYIN_VIRAL_TRENDS[0].id);
    const [expanded, setExpanded] = useState(true);

    const activeTrend = DOUYIN_VIRAL_TRENDS.find((item) => item.id === selectedId) || DOUYIN_VIRAL_TRENDS[0];
    const isFilteringThisTrend = Boolean(activeTrend.targetFormTag && activeFormFilter === activeTrend.targetFormTag);

    return (
        <aside className="douyin-viral-radar" aria-label="抖音近期爆款提示">
            <div className="douyin-viral-radar-top">
                <div className="douyin-viral-radar-brand">
                    <span className="douyin-viral-pulse" aria-hidden="true" />
                    <span className="douyin-viral-radar-title">抖音近期爆款风向</span>
                    <span className="douyin-viral-radar-tag">LIVE INSIGHT</span>
                </div>

                <div className="douyin-viral-pills" role="group" aria-label="爆款策略选择">
                    {DOUYIN_VIRAL_TRENDS.map((trend) => {
                        const pressed = selectedId === trend.id;
                        return (
                            <button
                                key={trend.id}
                                type="button"
                                className="douyin-viral-pill"
                                aria-pressed={pressed}
                                onClick={() => {
                                    setSelectedId(trend.id);
                                    if (!expanded) setExpanded(true);
                                }}
                            >
                                <Flame className="size-3" aria-hidden="true" />
                                <span>{trend.title}</span>
                                <span className="douyin-viral-pill-metric">{trend.metric}</span>
                            </button>
                        );
                    })}
                </div>

                <button
                    type="button"
                    className="douyin-viral-toggle"
                    aria-label={expanded ? "收起爆款提示" : "展开爆款提示"}
                    aria-expanded={expanded}
                    onClick={() => setExpanded((prev) => !prev)}
                >
                    {expanded ? <ChevronUp className="size-3.5" /> : <ChevronDown className="size-3.5" />}
                </button>
            </div>

            <AnimatePresence initial={false}>
                {expanded ? (
                    <motion.div
                        key={activeTrend.id}
                        className="douyin-viral-drawer"
                        initial={reduced ? false : { opacity: 0, y: -4 }}
                        animate={{ opacity: 1, y: 0 }}
                        exit={reduced ? undefined : { opacity: 0, y: -4 }}
                        transition={{ duration: 0.2, ease: [0.22, 1, 0.36, 1] }}
                    >
                        <div className="douyin-viral-drawer-copy">
                            <div className="douyin-viral-drawer-head">
                                <strong>{activeTrend.badge} · {activeTrend.title}</strong>
                                <span className="douyin-viral-drawer-cue">{activeTrend.cue}</span>
                            </div>
                            <p>{activeTrend.formula}</p>
                        </div>

                        <div className="douyin-viral-cta-group">
                            {isFilteringThisTrend ? (
                                <button type="button" className="douyin-viral-cta is-subtle" onClick={onResetTrendFilter}>
                                    <RotateCcw className="size-3" />
                                    <span>显示全部模板</span>
                                </button>
                            ) : (
                                <button type="button" className="douyin-viral-cta" onClick={() => onApplyTrendFilter(activeTrend)}>
                                    <Sparkles className="size-3" />
                                    <span>筛选同款爆款模板</span>
                                    <ArrowUpRight className="size-3.5" />
                                </button>
                            )}
                        </div>
                    </motion.div>
                ) : null}
            </AnimatePresence>
        </aside>
    );
}

export function DouyinDetailViralTip({
    platform,
    onInsertTip,
}: {
    platform: string;
    onInsertTip: (text: string) => void;
}) {
    const [selectedId, setSelectedId] = useState<string>(DOUYIN_VIRAL_TRENDS[1].id);
    const [insertedId, setInsertedId] = useState<string | null>(null);
    const isDouyin = platform === "douyin" || platform === "doudian" || platform === "tiktok";
    const activeTrend = DOUYIN_VIRAL_TRENDS.find((item) => item.id === selectedId) || DOUYIN_VIRAL_TRENDS[0];

    const handleInsert = () => {
        onInsertTip(activeTrend.detailPrompt);
        setInsertedId(activeTrend.id);
        window.setTimeout(() => setInsertedId((cur) => (cur === activeTrend.id ? null : cur)), 2000);
    };

    return (
        <div className="douyin-detail-viral-tip" data-highlighted={isDouyin || undefined} aria-label="抖音近期爆款视觉小提示">
            <div className="douyin-detail-viral-head">
                <div className="douyin-viral-radar-brand">
                    <span className="douyin-viral-pulse" aria-hidden="true" />
                    <span className="douyin-viral-radar-title">抖音近期爆款小提示</span>
                    <span className="douyin-viral-radar-tag">{isDouyin ? "当前平台优选" : "爆款参考"}</span>
                </div>
                <button type="button" className="douyin-viral-cta" style={{ height: 26, padding: "0 11px", fontSize: 11.5 }} onClick={handleInsert}>
                    {insertedId === activeTrend.id ? (
                        <>
                            <Check className="size-3" />
                            <span>已融入补充要求</span>
                        </>
                    ) : (
                        <>
                            <Plus className="size-3" />
                            <span>一键融入补充要求</span>
                        </>
                    )}
                </button>
            </div>

            <div className="douyin-detail-viral-pills" role="group" aria-label="选择抖音爆款详情图策略">
                {DOUYIN_VIRAL_TRENDS.map((trend) => (
                    <button
                        key={trend.id}
                        type="button"
                        className="douyin-detail-viral-pill"
                        aria-pressed={selectedId === trend.id}
                        onClick={() => setSelectedId(trend.id)}
                    >
                        {trend.title}
                    </button>
                ))}
            </div>

            <div className="douyin-detail-viral-body">
                <p className="douyin-detail-viral-copy">
                    <strong>{activeTrend.metric}：</strong>
                    {activeTrend.detailPrompt}
                </p>
            </div>
        </div>
    );
}
