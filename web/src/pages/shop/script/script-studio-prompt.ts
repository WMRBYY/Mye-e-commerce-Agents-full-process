import type { StudioCatalog, StudioEntry, StudioSkillEntry } from "@/services/api/studio-catalog";
import type { ViralStudioChoices } from "@/services/api/viral-plan";
import type { ScriptFormat } from "../script-formats";

export type StudioPromptChoiceKind = "template" | "hook" | "style" | "creative" | "skill";
export type StudioChoiceTag = { key: keyof ViralStudioChoices; prefix: string; label: string };

const MAX_ORDERED_PROMPT_CHARS = 1150;
const MAX_SUPPLEMENT_CHARS = 1900;

export function studioChoiceTags(choices: ViralStudioChoices | undefined, catalog: StudioCatalog | undefined): StudioChoiceTag[] {
    if (!choices) return [];
    const defs: Array<{ key: keyof ViralStudioChoices; prefix: string; collection: keyof StudioCatalog }> = [
        { key: "hook", prefix: "Hook", collection: "hooks" },
        { key: "template", prefix: "模板", collection: "creatives" },
        { key: "creative", prefix: "创意", collection: "creatives" },
        { key: "style", prefix: "风格", collection: "styles" },
        { key: "skill", prefix: "技能", collection: "skills" },
    ];
    return defs.flatMap(({ key, prefix, collection }) => {
        const id = choices[key];
        if (!id) return [];
        const label = catalog?.[collection]?.find((entry) => entry.id === id)?.label || id;
        return [{ key, prefix, label }];
    });
}

function clipText(text: string, maxChars: number): string {
    const clean = text.trim();
    if (clean.length <= maxChars) return clean;
    const cut = clean.slice(0, maxChars);
    const punc = Math.max(cut.lastIndexOf("。"), cut.lastIndexOf("；"), cut.lastIndexOf("！"), cut.lastIndexOf("，"));
    if (punc >= Math.floor(maxChars * 0.55)) {
        return cut.slice(0, punc + 1);
    }
    return cut.replace(/[，,、；; ]+$/, "") + "…";
}

function ensureSentenceEnd(text: string): string {
    const t = text.trim();
    if (!t) return "";
    return /[。！？!?…]$/.test(t) ? t : `${t}。`;
}

function choicePromptText(catalog: StudioCatalog | undefined, choices: ViralStudioChoices | undefined, kind: StudioPromptChoiceKind) {
    const id = choices?.[kind];
    if (!catalog || !id) return "";
    if (kind === "hook") {
        const entry = catalog.hooks.find((item) => item.id === id);
        return (entry?.guidance || entry?.note || "").trim().slice(0, 2000);
    }
    if (kind === "style") {
        const entry = catalog.styles.find((item) => item.id === id);
        return (entry?.guidance || entry?.note || "").trim().slice(0, 2000);
    }
    if (kind === "skill") {
        const entry = catalog.skills.find((item) => item.id === id);
        return (entry?.seed || entry?.guidance || entry?.note || "").trim().slice(0, 2000);
    }
    const entry = catalog.creatives.find((item) => item.id === id);
    return (entry?.guidance || entry?.note || "").trim().slice(0, 2000);
}

function composeDirectorPrompt(entry: StudioEntry | StudioSkillEntry, isSkill: boolean): string {
    const base = ("seed" in entry && entry.seed ? entry.seed : entry.guidance || entry.note || "").trim();
    if (!base) return "";
    // 后台已自带完整多拍导演级提示词（如古代反差剧情卖货等）时直接原样保留
    if (base.length >= 96) return base.slice(0, 2000);

    const haystack = `${entry.id} ${entry.label} ${entry.category} ${entry.note} ${(entry.tags || []).join(" ")}`;
    const cleanBase = base.replace(/[。；;]+$/, "");

    if (/反转|短剧|剧情|冲突|剧场|悬念/.test(haystack)) {
        return `【${entry.label} · 导演创作方案】${cleanBase}。前 3 秒用高共鸣生活痛点或反差悬念首帧抓人眼球；中段通过紧凑的人物反应与手部实操特写，将参考商品的真实核心功能作为化解矛盾的关键转折；全程保持商品外观、材质、配色与参考图严格一致，采用电影感景别快切与自然生动的口语对白收束购买记忆点。`;
    }
    if (/口播|达人|种草|测评|Vlog/i.test(haystack)) {
        return `【${entry.label} · 达人种草方案】${cleanBase}。开场以第一人称真实生活情境切入，前 2 秒直接抛出核心体感痛点；逐句口播精准配对上手操作、质地微距与细节近景，保留自然呼吸停顿与生活化松弛光线；严格依据参考素材呈现真实商品比例与结构细节，不夸大虚构，结尾给出清晰清爽的好物推荐定格。`;
    }
    if (/开箱|新品|拆箱/.test(haystack)) {
        return `【${entry.label} · 质感开箱方案】${cleanBase}。从桌面精致全景切入拆封首帧，利用清脆开盒声效与流畅手部近景依次呈现外包装、配件细节与核心产品本体；结合微距推镜凸显材质肌理与做工质感，在真实使用动作中自然带出核心卖点，全程保持包装标识、配色与产品结构真实一致。`;
    }
    if (/痛点|实证|用法|演示|科普|跨境/.test(haystack)) {
        return `【${entry.label} · 卖点实证方案】${cleanBase}。首帧直观呈现日常具体困扰建立代入感，随后用三个连贯清晰的实拍动作完成商品操作演示与前后可见变化对比；镜头聚焦关键结构受力与真实工作状态，严守商品事实与参考素材外观，节奏利落、信息密度清晰，片尾以高辨识度产品特写强化转化。`;
    }
    if (/品牌|TVC|质感|大片|视效|材质|首饰|时装|服装/i.test(haystack)) {
        return `【${entry.label} · 商业视觉大片】${cleanBase}。以极具张力的微距光影或氛围感空镜开篇，运用平稳丝滑的推拉运镜与高低机位衔接，细腻刻画商品轮廓线条、表面纹理光泽及人物互动姿态；统一高级商业柔光调色与音乐卡点节奏，确保每一帧商品形状、色彩与品牌标识精准还原，片尾留白定格核心品牌主张。`;
    }
    if (/探店|门店|到店|团购|餐饮|食品|家居/.test(haystack)) {
        return `【${entry.label} · 场景体验方案】${cleanBase}。第一视角沉浸式带入真实空间环境，前 3 秒用最具诱惑力的招牌画面、热气光泽或空间前后对比锁住停留；中段串联核心体验动作与近景质感特写，自然传递真实分量、氛围与核心优势，画面温润通透、节奏轻快自然，结尾给出明确的体验召唤。`;
    }
    return `【${entry.label} · ${isSkill ? "专业技能方案" : "创意策划方案"}】${cleanBase}。前 3 秒以强视觉焦点首帧迅速建立场景代入感，中段结合多景别特写与连贯自然的交互动作立体呈现商品核心价值；全程严格保持商品外观结构、色彩材质与参考素材一致，光影层次干净高级，兼顾叙事节奏感与商业转化力。`;
}

function stripLeadingBracketTag(text: string): string {
    return text.replace(/^【[^】]{1,40}】\s*/, "").trim();
}

function formatHookBlock(entry: StudioEntry, maxBodyChars: number): string {
    const raw = (entry.guidance || entry.note || "").trim();
    if (!raw) return "";
    return `【0-3秒开场Hook · ${entry.label}】${ensureSentenceEnd(clipText(stripLeadingBracketTag(raw), maxBodyChars))}`;
}

function formatStyleBlock(entry: StudioEntry, maxBodyChars: number): string {
    const raw = (entry.guidance || entry.note || "").trim().replace(/[。；;]+$/, "");
    if (!raw) return "";
    let body = stripLeadingBracketTag(raw);
    if (!/(保持|原色|隔离锁|原样|真实一致)/.test(body)) {
        body += "，严格保持参考商品原色外观与包装标识不变";
    }
    return `【整体画面风格 · ${entry.label}】${ensureSentenceEnd(clipText(body, maxBodyChars))}`;
}

function formatSkillBlock(entry: StudioSkillEntry, maxBodyChars: number): string {
    const raw = (entry.note || entry.seed || entry.guidance || "").trim();
    if (!raw) return "";
    return `【导演技能 · ${entry.label}】${ensureSentenceEnd(clipText(stripLeadingBracketTag(raw), maxBodyChars))}`;
}

function formatTemplateBlock(entry: StudioEntry, isOverlayCreative: boolean, maxBodyChars: number): string {
    const composed = composeDirectorPrompt(entry, false);
    if (!composed) return "";
    const prefix = isOverlayCreative ? `【叠加创意 · ${entry.label}】` : `【核心模板 · ${entry.label}】`;
    const body = stripLeadingBracketTag(composed);
    return `${prefix}${ensureSentenceEnd(clipText(body, maxBodyChars))}`;
}

function formatSceneBlock(format: ScriptFormat, compact: boolean): string {
    if (format.id === "free") return "";
    if (!compact) {
        return buildRichSceneFormatPrompt(format);
    }
    const example = (format.examples[0] || "").trim().replace(/[。；;]+$/, "");
    const body = example ? `${format.tagline}。参考构想：${example}` : format.tagline;
    return `【场景类型 · ${format.label}】${ensureSentenceEnd(clipText(body, 220))}`;
}

export function richChoicePromptText(catalog: StudioCatalog | undefined, choices: ViralStudioChoices | undefined, kind: StudioPromptChoiceKind): string {
    const id = choices?.[kind];
    if (!catalog || !id) return "";
    if (kind === "hook") {
        const entry = catalog.hooks.find((item) => item.id === id);
        return entry ? formatHookBlock(entry, 180) : "";
    }
    if (kind === "style") {
        const entry = catalog.styles.find((item) => item.id === id);
        return entry ? formatStyleBlock(entry, 180) : "";
    }
    if (kind === "skill") {
        const entry = catalog.skills.find((item) => item.id === id);
        return entry ? formatSkillBlock(entry, 180) : "";
    }
    const entry = catalog.creatives.find((item) => item.id === id);
    return entry ? formatTemplateBlock(entry, kind === "creative", 360) : "";
}

export function buildRichSceneFormatPrompt(format: ScriptFormat): string {
    if (format.id === "free") return "";
    const example = (format.examples[0] || format.tagline || "").trim().replace(/[。；;]+$/, "");
    return `【${format.label} · ${format.group || "场景创作"}方案】${format.tagline}。参考构想：${example}。前 3 秒用强代入感首帧与悬念钩子迅速留人，中段通过近景特写与真实使用动作自然带出商品核心卖点，全程保持商品外观、材质、标识与上传素材严格一致，节奏紧凑自然，结尾定格核心利益点。`;
}

/**
 * 按标准影视制作前后顺序自动编排所有已选维度文案：
 * 1. 0-3秒开场Hook → 2. 核心模板 / 场景类型 → 3. 叠加创意 → 4. 整体画面风格 → 5. 导演技能
 * 总长度控制在 1150 字符以内，确保完整进入后端 Step 1（1200 字）与参数校验上限（2000 字）。
 */
export function composeOrderedStudioPrompt(catalog: StudioCatalog | undefined, choices: ViralStudioChoices | undefined, format?: ScriptFormat): string {
    const hookEntry = catalog && choices?.hook ? catalog.hooks.find((item) => item.id === choices.hook) : undefined;
    const templateEntry = catalog && choices?.template ? catalog.creatives.find((item) => item.id === choices.template) : undefined;
    const hasSceneFormat = Boolean(format && format.id !== "free");
    const creativeEntry =
        catalog && choices?.creative && choices.creative !== choices?.template ? catalog.creatives.find((item) => item.id === choices.creative) : undefined;
    const styleEntry = catalog && choices?.style ? catalog.styles.find((item) => item.id === choices.style) : undefined;
    const skillEntry = catalog && choices?.skill ? catalog.skills.find((item) => item.id === choices.skill) : undefined;

    const activeCount =
        (hookEntry ? 1 : 0) +
        (templateEntry ? 1 : 0) +
        (hasSceneFormat ? 1 : 0) +
        (creativeEntry ? 1 : 0) +
        (styleEntry ? 1 : 0) +
        (skillEntry ? 1 : 0);

    if (activeCount === 0) return "";

    const solo = activeCount === 1;
    const blocks: string[] = [];

    if (hookEntry) blocks.push(formatHookBlock(hookEntry, solo ? 240 : 165));
    if (templateEntry) blocks.push(formatTemplateBlock(templateEntry, false, solo ? 560 : 280));
    if (hasSceneFormat && format) blocks.push(formatSceneBlock(format, !solo));
    if (creativeEntry) blocks.push(formatTemplateBlock(creativeEntry, true, solo ? 520 : 220));
    if (styleEntry) blocks.push(formatStyleBlock(styleEntry, solo ? 260 : 165));
    if (skillEntry) blocks.push(formatSkillBlock(skillEntry, solo ? 260 : 165));

    const joined = blocks.filter(Boolean).join("\n");
    if (joined.length <= MAX_ORDERED_PROMPT_CHARS) return joined;

    // 多选叠加超限时按比例均衡压缩正文，保持所有区块标题与顺序完整。
    const tighter: string[] = [];
    if (hookEntry) tighter.push(formatHookBlock(hookEntry, 120));
    if (templateEntry) tighter.push(formatTemplateBlock(templateEntry, false, 185));
    if (hasSceneFormat && format) tighter.push(formatSceneBlock(format, true));
    if (creativeEntry) tighter.push(formatTemplateBlock(creativeEntry, true, 150));
    if (styleEntry) tighter.push(formatStyleBlock(styleEntry, 125));
    if (skillEntry) tighter.push(formatSkillBlock(skillEntry, 120));
    return clipText(tighter.filter(Boolean).join("\n"), MAX_ORDERED_PROMPT_CHARS);
}

function resolveUpdatedPrompt(
    current: string,
    previousChoices: ViralStudioChoices | undefined,
    nextChoices: ViralStudioChoices | undefined,
    catalog: StudioCatalog | undefined,
    changed: StudioPromptChoiceKind,
    knownScenePrompts: readonly string[],
    previousFormat?: ScriptFormat,
    nextFormat?: ScriptFormat,
): string {
    const trimmed = current.trim();
    const prevOrdered = composeOrderedStudioPrompt(catalog, previousChoices, previousFormat);
    const nextOrdered = composeOrderedStudioPrompt(catalog, nextChoices, nextFormat);

    const autoFilled = new Set<string>(
        [
            prevOrdered,
            ...(["hook", "template", "creative", "style", "skill"] as const).flatMap((kind) => [
                choicePromptText(catalog, previousChoices, kind),
                richChoicePromptText(catalog, previousChoices, kind),
            ]),
            ...(previousFormat && previousFormat.id !== "free" ? [buildRichSceneFormatPrompt(previousFormat), previousFormat.examples[0] || ""] : []),
            ...knownScenePrompts,
        ]
            .map((item) => item.trim())
            .filter(Boolean),
    );

    // Case A: 空文本或完全匹配此前自动回填内容 → 直接替换为最新顺序编排文案
    if (!trimmed || autoFilled.has(trimmed)) {
        return nextOrdered;
    }

    // Case B: 用户在顶部写了自定义文案，且此前自动块拼接在末尾 → 保留用户前缀，原地重排自动块
    if (prevOrdered && trimmed.endsWith(prevOrdered)) {
        const userPrefix = trimmed.slice(0, trimmed.length - prevOrdered.length).trimEnd();
        if (!nextOrdered) return userPrefix;
        return `${userPrefix}\n\n${nextOrdered}`.slice(0, MAX_SUPPLEMENT_CHARS);
    }

    // Case C: 用户先写了自定义文案、此前没有自动块，且这次是主动选中/切换了一个新选项 → 追加排好序的自动块
    const formatChangedToNonFree = Boolean(nextFormat && nextFormat.id !== "free" && nextFormat.id !== previousFormat?.id);
    const choiceAddedOrChanged = Boolean(nextChoices?.[changed] && nextChoices?.[changed] !== previousChoices?.[changed]);
    if (nextOrdered && (choiceAddedOrChanged || formatChangedToNonFree) && !trimmed.includes(nextOrdered)) {
        return `${trimmed}\n\n${nextOrdered}`.slice(0, MAX_SUPPLEMENT_CHARS);
    }

    // Case D: 用户已手动改写自动块内部文字，或无法安全区分前缀 → 保留原文绝不误删
    return current;
}

/** Keep user-written text intact while auto-filling and ordering all studio choices. */
export function applyStudioChoicePrompt(
    current: string,
    previousChoices: ViralStudioChoices | undefined,
    nextChoices: ViralStudioChoices | undefined,
    catalog: StudioCatalog | undefined,
    changed: StudioPromptChoiceKind,
    previousFormat?: ScriptFormat,
    nextFormat?: ScriptFormat,
) {
    return resolveUpdatedPrompt(current, previousChoices, nextChoices, catalog, changed, [], previousFormat, nextFormat);
}

/**
 * 全维度有序文案自动回填：
 * - 任意选择 场景类型 / 创作模板 / Hook / 画面风格 / 创意玩法 / 技能 都会生成对应文案并严格按前后顺序排列；
 * - 用户自己手写的内容完整保留不被覆盖。
 */
export function applyRichStudioChoicePrompt(
    current: string,
    previousChoices: ViralStudioChoices | undefined,
    nextChoices: ViralStudioChoices | undefined,
    catalog: StudioCatalog | undefined,
    changed: StudioPromptChoiceKind,
    knownScenePrompts: readonly string[] = [],
    previousFormat?: ScriptFormat,
    nextFormat?: ScriptFormat,
) {
    return resolveUpdatedPrompt(current, previousChoices, nextChoices, catalog, changed, knownScenePrompts, previousFormat, nextFormat);
}
