import { afterAll, afterEach, expect, mock, test } from "bun:test";
import { Window } from "happy-dom";
import type { ComponentProps } from "react";

const dom = new Window({ url: "https://shop.example.test/shop/script" });
for (const [key, value] of Object.entries({
    window: dom,
    document: dom.document,
    navigator: dom.navigator,
    HTMLElement: dom.HTMLElement,
    Element: dom.Element,
    Node: dom.Node,
    requestAnimationFrame: (cb: FrameRequestCallback) => setTimeout(() => cb(Date.now()), 0),
    cancelAnimationFrame: (id: number) => clearTimeout(id),
    IS_REACT_ACT_ENVIRONMENT: true,
})) {
    Object.defineProperty(globalThis, key, { configurable: true, writable: true, value });
}

const { act, createElement } = await import("react");
const { createRoot } = await import("react-dom/client");
mock.module("antd", () => ({ App: { useApp: () => ({ modal: { confirm: mock() } }) } }));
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
    useScriptCreditsQuote: () => ({ credits: 12 }),
}));
mock.module("../../src/pages/shop/script/script-spec", () => ({ DurationTrack: () => null, ScriptModelButton: () => null, ScriptSpecButton: () => null }));
mock.module("../../src/pages/shop/script/script-progress", () => ({ ScriptProgress: () => <p>正在分析素材</p> }));
mock.module("../../src/pages/shop/script/script-creative-direction", () => ({ ScriptCreativeDirection: () => null }));

const { ScriptBrainModal } = await import("../../src/pages/shop/script/script-brain");
const { SCRIPT_FORMATS } = await import("../../src/pages/shop/script-formats");
const { DEFAULT_VIRAL_OPTIONS } = await import("../../src/pages/ecommerce/video/viral-plan-model");

type Props = ComponentProps<typeof ScriptBrainModal>;
let root: ReturnType<typeof createRoot> | undefined;
let host: HTMLDivElement;

afterEach(async () => {
    if (root) await act(async () => root!.unmount());
    root = undefined;
    host?.remove();
});
afterAll(() => dom.happyDOM.abort());

function makePlan(overrides: Record<string, unknown> = {}): Props["p"] {
    return {
        options: { ...DEFAULT_VIRAL_OPTIONS, studioFlow: true },
        analysis: { materials: [], insight: { name: "毛绒大象玩偶", category: "毛绒玩具" }, openingCandidates: [] },
        selected: null,
        batches: [],
        scripts: [],
        images: [],
        voices: [],
        missing: "",
        fresh: true,
        running: false,
        recognizing: false,
        scriptRunning: false,
        storyRunning: false,
        storyReady: false,
        storyMatchesSettings: false,
        story: null,
        error: "",
        seconds: 45,
        project: { id: "p-1", status: "analyzed", parameters: { viral: { stage: "recognize" } } },
        run: mock(async () => true),
        generateOpenings: mock(async () => true),
        generateStoryFromOpening: mock(async () => true),
        optimizeStory: mock(async () => true),
        confirmStory: mock(async () => true),
        repairStorySegments: mock(async () => true),
        createCustomOpening: mock(async () => true),
        setSelectedId: mock(),
        saveScript: mock(async () => true),
        saveStory: mock(async () => true),
        patch: mock(),
        patchCreativeSettings: mock(),
        ...overrides,
    } as unknown as Props["p"];
}

async function mount(props: Props) {
    host = document.createElement("div");
    document.body.append(host);
    root = createRoot(host);
    await act(async () => root!.render(<ScriptBrainModal {...props} />));
}

test("选择「全场景种草」模板也统一走 4 步流程，并在写剧情页展示「已锁定创作基因」", async () => {
    const sceneSeed = SCRIPT_FORMATS.find((item) => item.id === "scene-seed")!;
    const p = makePlan({ options: { ...DEFAULT_VIRAL_OPTIONS, studioFlow: true, format: "scene-seed" } });
    await mount({
        open: true,
        onClose: mock(),
        state: { workspace: "script", publicConfig: { viralRecognizeCredits: 2, viralScriptCredits: 0.5 } } as Props["state"],
        p,
        format: sceneSeed,
        view: 2,
        setView: mock(),
        onGenerate: mock(),
    });
    const steps = [...document.querySelectorAll(".ss-brain-steps button")].map((el) => el.textContent?.trim());
    expect(steps.length).toBe(4);
    expect(steps.some((s) => s?.includes("看懂商品"))).toBe(true);
    expect(steps.some((s) => s?.includes("写剧情"))).toBe(true);
    expect(steps.some((s) => s?.includes("生成资产"))).toBe(true);
    expect(steps.some((s) => s?.includes("分镜脚本"))).toBe(true);
    expect(document.body.textContent).toContain("已锁定创作基因");
    expect(document.body.textContent).toContain("场景模板：场景种草");
});

test("未选择任何模板与风格时，显示「自由创作 · 4 步成片」", async () => {
    const free = SCRIPT_FORMATS.find((item) => item.id === "free")!;
    const p = makePlan({ options: { ...DEFAULT_VIRAL_OPTIONS, studioFlow: true, format: "" } });
    await mount({
        open: true,
        onClose: mock(),
        state: { workspace: "script", publicConfig: { viralRecognizeCredits: 2, viralScriptCredits: 0.5 } } as Props["state"],
        p,
        format: free,
        view: 2,
        setView: mock(),
        onGenerate: mock(),
    });
    expect(document.body.textContent).toContain("自由创作 · 4 步成片");
    expect(document.body.textContent).not.toContain("已锁定创作基因");
});

test("兼容打开旧版 2 步 scene-seed 草稿：展示 4 步侧栏，保留已有脚本生成入口，并提供去写剧情按钮", async () => {
    const sceneSeed = SCRIPT_FORMATS.find((item) => item.id === "scene-seed")!;
    const legacyScript = {
        id: "legacy-1",
        title: "旧版种草脚本",
        hook: "开场",
        seconds: 45,
        overview: [],
        sceneLighting: [],
        alignment: [],
        forbidden: [],
        shots: [{ start: 0, end: 45, visual: "展示大象", camera: "固定", voiceover: "", sound: "环境声" }],
    };
    const setView = mock();
    const p = makePlan({
        options: { ...DEFAULT_VIRAL_OPTIONS, studioFlow: undefined, format: "scene-seed" },
        selected: legacyScript,
        scripts: [legacyScript],
        batches: [{ id: "b-1", inputs: { format: "scene-seed" }, scripts: [legacyScript] }],
    });
    await mount({
        open: true,
        onClose: mock(),
        state: { workspace: "script", publicConfig: { viralRecognizeCredits: 2, viralScriptCredits: 0.5 } } as Props["state"],
        p,
        format: sceneSeed,
        view: 4,
        setView,
        onGenerate: mock(),
    });
    expect(document.querySelectorAll(".ss-brain-steps button").length).toBe(4);
    expect(document.body.textContent).toContain("旧版种草脚本");
    const genBtn = [...document.querySelectorAll<HTMLButtonElement>("button")].find((b) => b.textContent?.includes("生成视频"));
    expect(genBtn?.disabled).toBe(false);
    const storyBtn = [...document.querySelectorAll<HTMLButtonElement>("button")].find((b) => b.textContent?.includes("去写剧情（黄金三秒）"));
    expect(storyBtn).toBeDefined();
    await act(async () => storyBtn!.click());
    expect(setView).toHaveBeenCalledWith(2);
});
