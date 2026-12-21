import { afterAll, afterEach, expect, mock, test } from "bun:test";
import { Window } from "happy-dom";
import type { ComponentProps } from "react";

const dom = new Window({ url: "https://shop.example.test/shop/script" });
for (const [key, value] of Object.entries({ window: dom, document: dom.document, navigator: dom.navigator, HTMLElement: dom.HTMLElement, Element: dom.Element, Node: dom.Node, IS_REACT_ACT_ENVIRONMENT: true }))
    Object.defineProperty(globalThis, key, { configurable: true, writable: true, value });
const { act, createElement } = await import("react");
const { createRoot } = await import("react-dom/client");
const confirm = mock();
mock.module("antd", () => ({ App: { useApp: () => ({ modal: { confirm } }) } }));
const motionElement =
    (tag: string) =>
    ({ initial, animate, exit, transition, ...props }: any) =>
        createElement(tag, props);
mock.module("motion/react", () => ({ AnimatePresence: ({ children }: any) => children, useReducedMotion: () => true, motion: { div: motionElement("div"), section: motionElement("section") } }));
mock.module("../../src/components/ui/base/select", () => ({ Select: () => null }));
mock.module("../../src/components/ui/reference-prompt-textarea", () => ({
    ReferencePromptTextarea: ({ materials, containerClassName, highlightLabels, onChange, ...props }: any) => <textarea {...props} onChange={(event) => onChange(event.target.value)} />,
}));
mock.module("../../src/pages/ecommerce/video/video-editors", () => ({ formatClock: (ms: number) => String(ms) }));
mock.module("../../src/pages/ecommerce/video/viral-script-panel", () => ({
    creditsLabel: String,
    ScriptBody: ({ script }: any) => <p>{script.title}</p>,
    useViralMedia: () => ({ images: [], voices: [] }),
    useScriptCreditsQuote: () => ({ credits: 20 }),
}));
mock.module("../../src/pages/shop/script/script-spec", () => ({ DurationTrack: () => null, ScriptModelButton: () => null, ScriptSpecButton: () => null }));
mock.module("../../src/pages/shop/script/script-progress", () => ({ ScriptProgress: () => <p>正在分析素材</p> }));
mock.module("../../src/pages/shop/script/script-creative-direction", () => ({ ScriptCreativeDirection: () => null }));

const { ScriptBrainModal } = await import("../../src/pages/shop/script/script-brain");
const { SCRIPT_FORMATS } = await import("../../src/pages/shop/script-formats");
const { DEFAULT_VIRAL_OPTIONS, formatShotClockRange, parsePlotSegmentsForDisplay } = await import("../../src/pages/ecommerce/video/viral-plan-model");

type Props = ComponentProps<typeof ScriptBrainModal>;
let root: ReturnType<typeof createRoot> | undefined;
let host: HTMLDivElement;
let props: Props;

afterEach(async () => {
    if (root) await act(async () => root!.unmount());
    root = undefined;
    host?.remove();
    confirm.mockClear();
});
afterAll(() => dom.happyDOM.abort());

async function render(overrides: Partial<Props> = {}) {
    props = { ...props, ...overrides };
    if (!root) {
        host = document.createElement("div");
        document.body.append(host);
        root = createRoot(host);
    }
    await act(async () => root!.render(<ScriptBrainModal {...props} />));
}

function findButton(label: string) {
    return [...document.querySelectorAll<HTMLButtonElement>("button")].find((item) => item.textContent?.trim().includes(label));
}

function button(label: string) {
    const element = findButton(label);
    expect(element, `button ${label}`).toBeDefined();
    return element!;
}

async function click(label: string) {
    await act(async () => button(label).click());
}

const SAMPLE_CANDIDATES = [
    {
        id: "opening_01",
        title: "谁才配当掌门",
        category: "男频爽剧",
        hookType: "赌约逆袭",
        firstFrame: "大师兄一脚踢翻粮袋",
        action: "大师兄一脚踢翻面前的粮袋，当众指着小师弟。",
        dialogue: "你能运走，掌门归你！",
        speaker: "大师兄",
        durationSeconds: 3,
        suspense: "没有马匹的小师弟如何运走粮食",
        storyDirection: "众人封锁马厩，小师弟却拿出了一件所有人都没见过的东西。",
        productEntry: "作为完成赌约的关键工具。",
        productEntryTiming: "middle",
        productRelation: "宽大车厢运粮",
        payoff: "师父最终想要的却是这辆车",
        characters: ["大师兄", "小师弟", "师父"],
        recommendationReason: "身份与利益冲突明确，后续具有反差空间",
        score: 93,
    },
    {
        id: "opening_02",
        title: "老板娘的秘密",
        category: "暧昧反转",
        hookType: "反差喜剧",
        firstFrame: "老板娘突然拉住准备离开的男人",
        action: "老板娘突然拉住准备离开的男人，压低声音。",
        dialogue: "今晚，还得再来三趟。",
        speaker: "老板娘",
        durationSeconds: 3,
        suspense: "两人深夜到底在秘密运什么",
        storyDirection: "众人以为两人关系不简单，直到后院大门被打开。",
        productEntry: "揭晓两人实际约定的送货任务。",
        productEntryTiming: "middle",
        productRelation: "电动三轮车夜间拉货",
        payoff: "众人恍然大悟",
        characters: ["老板娘", "男主"],
        recommendationReason: "双关台词抓人，生活喜剧收尾自然",
        score: 89,
    },
    {
        id: "opening_03",
        title: "隔壁门派的秘密",
        category: "搞笑反差",
        hookType: "武侠脑洞",
        firstFrame: "徒弟慌慌张张冲进大殿按住茶杯",
        action: "徒弟慌慌张张冲进大殿，一把按住师父的茶杯。",
        dialogue: "师父！他们的马没长腿！",
        speaker: "徒弟",
        durationSeconds: 3,
        suspense: "没长腿的马到底是什么",
        storyDirection: "师父带领众人前往一探究竟，却发现了现代交通工具。",
        productEntry: "作为古代人物眼中的神奇坐骑。",
        productEntryTiming: "middle",
        productRelation: "骑行拉货反差",
        payoff: "师父试骑后不肯下来",
        characters: ["师父", "徒弟"],
        recommendationReason: "古今反差笑点强",
        score: 87,
    },
];

function makeGuidedPlan(overrides: Record<string, unknown> = {}): Props["p"] {
    return {
        options: { ...DEFAULT_VIRAL_OPTIONS, studioFlow: true },
        analysis: {
            materials: [],
            insight: { ...DEFAULT_VIRAL_OPTIONS, name: "蓝色电动载货三轮车", category: "电动三轮车", identity: "电动三轮车", usageSteps: [], sellingPoints: [], scenarios: [], unknowns: [], features: [], proofPlan: [], audience: [], problem: "" },
        },
        insight: {
            name: "蓝色电动载货三轮车",
            category: "电动三轮车",
            identity: "电动三轮车",
            usageSteps: [],
            sellingPoints: [],
            scenarios: [],
            unknowns: [],
            features: [],
            proofPlan: [],
            audience: [],
            problem: "",
            visualHooks: [],
            mustShow: [],
            callToAction: "",
            support: "",
            riskNotes: [],
        } as any,
        selected: null,
        batches: [],
        scripts: [],
        images: [],
        voices: [],
        missing: "",
        fresh: true,
        running: false,
        recognizing: false,
        storyRunning: false,
        scriptRunning: false,
        openingBusy: null,
        rewritingOpeningId: "",
        storyActionBusy: null,
        storyReady: false,
        storyMatchesSettings: false,
        story: undefined,
        seconds: 45,
        max: 60,
        error: "",
        project: null,
        run: mock(async () => true),
        patch: mock(),
        patchInsight: mock(),
        patchCreativeSettings: mock(),
        setSeconds: mock(),
        setSelectedId: mock(),
        saveScript: mock(async () => true),
        saveStory: mock(async () => true),
        generateOpenings: mock(async () => true),
        rewriteOpening: mock(async () => true),
        createCustomOpening: mock(async () => true),
        editOpening: mock(async () => true),
        chooseOpening: mock(async () => true),
        generateStoryFromOpening: mock(async () => true),
        optimizeStory: mock(async () => true),
        reviewStory: mock(async () => true),
        repairStorySegments: mock(async () => true),
        confirmStory: mock(async () => true),
        ...overrides,
    } as unknown as Props["p"];
}

const freeFormat = SCRIPT_FORMATS.find((item) => item.id === "free")!;

test("精细分镜时间轴格式与剧情分段文本解析准确", () => {
    expect(formatShotClockRange(0, 2)).toBe("00:00–00:02");
    expect(formatShotClockRange(2, 4.5)).toBe("00:02–00:04.5");
    expect(formatShotClockRange(60, 63)).toBe("01:00–01:03");

    const parsed = parsePlotSegmentsForDisplay("0-3秒｜黄金开场\n大师兄一脚踢翻粮袋。\n大师兄：“你能运走，掌门归你！”\n\n3-8秒｜立下赌约\n小师弟拿起掌门令牌。\n小师弟：“一言为定。”", 8);
    expect(parsed).toHaveLength(2);
    expect(parsed[0].phase).toBe("黄金开场");
    expect(parsed[0].dialogues[0]).toEqual({ speaker: "大师兄", line: "你能运走，掌门归你！" });
    expect(parsed[1].startSec).toBe(3);
    expect(parsed[1].endSec).toBe(8);
});

test("阶段一与看懂商品提供创作方向配置，儿童商品自动禁用暧昧反转，首次点击触发生成黄金三秒而非提前写完整剧本", async () => {
    const p = makeGuidedPlan();
    const setView = mock();
    props = {
        open: true,
        onClose: mock(),
        state: { workspace: "script", publicConfig: { viralRecognizeCredits: 2, viralScriptCredits: 1 } } as Props["state"],
        p,
        format: freeFormat,
        view: 1,
        setView,
        onGenerate: mock(),
    };
    await render();

    expect(document.body.textContent).toContain("剧情吸引力方向");
    expect(document.body.textContent).toContain("男频爽剧");
    expect(document.body.textContent).toContain("女频爽剧");
    expect(document.body.textContent).toContain("暧昧反转");
    expect(button("暧昧反转").disabled).toBe(false);

    // Clicking primary CTA in Step 1 calls generateOpenings(false), NEVER p.run("story") or generateStoryFromOpening!
    await click("生成黄金三秒");
    expect(setView).toHaveBeenCalledWith(2);
    expect(p.generateOpenings).toHaveBeenCalledWith(false);
    expect(p.generateStoryFromOpening).not.toHaveBeenCalled();
    expect(p.run).not.toHaveBeenCalled();

    // Child product disables "暧昧反转"
    const childPlan = makeGuidedPlan({
        insight: { name: "儿童磁力拼搭积木", category: "儿童益智玩具", identity: "适合3-6岁宝宝的磁力积木", usageSteps: [], sellingPoints: [], scenarios: [], unknowns: [], features: [], proofPlan: [], audience: ["宝妈"], problem: "" } as any,
    });
    await render({ p: childPlan, view: 1 });
    expect(button("暧昧反转").disabled).toBe(true);
    expect(button("暧昧反转").title).toContain("儿童或亲子商品不适用暧昧反转方向");

    await render({ p: childPlan, view: 2 });
    expect(button("暧昧反转").disabled).toBe(true);
});

test("阶段二展示三张黄金三秒卡片，AI推荐不自动替用户确认，选中后才启用生成完整剧情，支持单独重写与换一批", async () => {
    const p = makeGuidedPlan({
        analysis: {
            materials: [],
            openingCandidates: SAMPLE_CANDIDATES,
            recommendedOpeningId: "opening_01",
            selectedOpeningId: "",
            openingHistory: [{ version: 1, createdAt: "2026-12-19T00:00:00Z", recommendedId: "old_1", candidates: [{ ...SAMPLE_CANDIDATES[0], id: "old_1", title: "上一批方案" }] }],
        },
    });
    props = {
        open: true,
        onClose: mock(),
        state: { workspace: "script", publicConfig: { viralRecognizeCredits: 2, viralScriptCredits: 1 } } as Props["state"],
        p,
        format: freeFormat,
        view: 2,
        setView: mock(),
        onGenerate: mock(),
    };
    await render();

    // All 3 cards rendered, AI 推荐 shown, NO fake completion rates
    expect(document.querySelectorAll(".ss-g3s-card")).toHaveLength(3);
    expect(document.body.textContent).toContain("AI 推荐");
    expect(document.body.textContent).toContain("你能运走，掌门归你！");
    expect(document.body.textContent).toContain("今晚，还得再来三趟。");
    expect(document.body.textContent).toContain("师父！他们的马没长腿！");
    expect(document.body.textContent).not.toContain("预计完播率");

    // Before selecting any card, ALL "根据此开场生成剧情" buttons must be disabled!
    const genButtonsBefore = [...document.querySelectorAll<HTMLButtonElement>("button")].filter((b) => b.textContent?.includes("根据此开场生成剧情"));
    expect(genButtonsBefore.length).toBeGreaterThan(0);
    for (const b of genButtonsBefore) expect(b.disabled).toBe(true);

    // Clicking card 2 selects it WITHOUT triggering generateStoryFromOpening automatically!
    const cards = document.querySelectorAll<HTMLElement>(".ss-g3s-card");
    await act(async () => cards[1].click());
    expect(p.chooseOpening).toHaveBeenCalledWith("opening_02");
    expect(p.generateStoryFromOpening).not.toHaveBeenCalled();

    // Single rewrite calls rewriteOpening("opening_03")
    const rewriteButtons = [...document.querySelectorAll<HTMLButtonElement>("button")].filter((b) => b.textContent?.trim() === "单独重写");
    expect(rewriteButtons).toHaveLength(3);
    await act(async () => rewriteButtons[2].click());
    expect(p.rewriteOpening).toHaveBeenCalledWith("opening_03");

    // Once selectedOpeningId is populated, "根据此开场生成剧情" enables and triggers full story generation on click!
    const pSelected = makeGuidedPlan({
        analysis: {
            materials: [],
            openingCandidates: SAMPLE_CANDIDATES,
            recommendedOpeningId: "opening_01",
            selectedOpeningId: "opening_02",
        },
    });
    await render({ p: pSelected });
    const genButtonsAfter = [...document.querySelectorAll<HTMLButtonElement>("button")].filter((b) => b.textContent?.includes("根据此开场生成剧情"));
    for (const b of genButtonsAfter) expect(b.disabled).toBe(false);
    await act(async () => genButtonsAfter[0].click());
    expect(pSelected.generateStoryFromOpening).toHaveBeenCalledWith("opening_02");
});

test("阶段三独立展示分段剧情、支持审核待修复局部修复与9项快捷优化操作", async () => {
    const failedStory = {
        id: "story_fail",
        title: "掌门之位",
        opening: "大师兄一脚踢翻粮袋 大师兄：“你能运走，掌门归你！”",
        plot: "0–3秒｜黄金开场\n大师兄一脚踢翻粮袋。\n大师兄：“你能运走，掌门归你！”\n\n22–35秒｜商品使用\n小师弟随手一抛。",
        seconds: 45,
        assets: [],
        selectedOpening: SAMPLE_CANDIDATES[0],
        segments: [
            {
                startSec: 0,
                endSec: 3,
                phase: "黄金开场",
                action: "大师兄一脚踢翻粮袋，当众指向小师弟。",
                dialogues: [{ speaker: "大师兄", line: "你能运走，掌门归你！" }],
                productState: "NOT_PRESENT",
            },
            {
                startSec: 22,
                endSec: 35,
                phase: "商品使用",
                action: "小师弟把麻袋随手一抛。",
                dialogues: [{ speaker: "小师弟", line: "走着！" }],
                productState: "IN_USE",
            },
        ],
        review: {
            passed: false,
            summary: "22-35秒货物未放入车厢",
            issues: [
                {
                    segment: "22-35秒",
                    type: "physical_interaction",
                    severity: "error",
                    reason: "货物没有明确放置在车厢内",
                    suggestion: "补充打开尾板将粮袋放入车厢锁紧的动作",
                },
            ],
        },
    };

    const pFail = makeGuidedPlan({
        analysis: { materials: [], openingCandidates: SAMPLE_CANDIDATES, selectedOpeningId: "opening_01" },
        story: failedStory,
        storyMatchesSettings: true,
        storyReady: false,
    });
    const setView = mock();
    props = {
        open: true,
        onClose: mock(),
        state: { workspace: "script", publicConfig: { viralRecognizeCredits: 2, viralScriptCredits: 1 } } as Props["state"],
        p: pFail,
        format: freeFormat,
        view: 2,
        setView,
        onGenerate: mock(),
    };
    await render();

    // Structured segment cards + review alert shown; bottom bar provides BOTH "一键修复片段" and "确认并准备资产" so user is never trapped in "重新写剧情"!
    expect(document.querySelectorAll(".ss-story-seg-card")).toHaveLength(2);
    expect(document.body.textContent).toContain("00–03秒");
    expect(document.body.textContent).toContain("22–35秒");
    expect(document.body.textContent).toContain("货物没有明确放置在车厢内");
    expect(findButton("一键修复片段")).toBeDefined();
    expect(findButton("确认并准备资产")).toBeDefined();

    await click("一键修复片段");
    expect(pFail.repairStorySegments).toHaveBeenCalledTimes(1);

    // Compliance blocker strictly hides "确认并准备资产"!
    const complianceStory = {
        ...failedStory,
        review: {
            passed: false,
            summary: "合规拦截",
            issues: [{ segment: "00-03秒", type: "content_compliance", severity: "error", reason: "违规内容", suggestion: "修改" }],
        },
    };
    await render({ p: makeGuidedPlan({ analysis: { materials: [], openingCandidates: SAMPLE_CANDIDATES, selectedOpeningId: "opening_01" }, story: complianceStory, storyMatchesSettings: true, storyReady: false }) });
    expect(findButton("确认并准备资产")).toBeUndefined();
    expect(findButton("下一步 · 准备资产")).toBeUndefined();

    // Once review passes (even with optional suggestion), "下一步 · 准备资产" appears and confirms story!
    const passedStory = {
        ...failedStory,
        review: {
            passed: true,
            summary: "通过",
            issues: [{ segment: "03-08秒", type: "pacing", severity: "suggestion", reason: "节奏可再紧凑半拍", suggestion: "精简停顿" }],
        },
    };
    const pPass = makeGuidedPlan({
        analysis: { materials: [], openingCandidates: SAMPLE_CANDIDATES, selectedOpeningId: "opening_01" },
        story: passedStory,
        storyMatchesSettings: true,
        storyReady: true,
    });
    await render({ p: pPass });

    expect(document.body.textContent).toContain("审核通过");
    expect(document.body.textContent).toContain("可选创作润色建议");
    for (const label of ["更换开头", "加强冲突", "增加反转", "加强爽感", "增加情感张力", "弱化广告感", "增强商品展示", "优化对白", "重新写剧情"]) {
        expect(findButton(label), `quick action ${label}`).toBeDefined();
    }

    await click("加强冲突");
    expect(pPass.optimizeStory).toHaveBeenCalledWith("strengthen_conflict", undefined);

    await click("准备资产");
    expect(pPass.confirmStory).toHaveBeenCalledTimes(1);
    expect(setView).toHaveBeenCalledWith(3);
});
