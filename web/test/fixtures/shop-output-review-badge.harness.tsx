import { afterAll, afterEach, expect, mock, test } from "bun:test";
import { Window } from "happy-dom";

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

mock.module("react-router", () => ({ useNavigate: () => () => {}, useBlocker: () => ({ state: "unblocked", proceed: () => {}, reset: () => {} }), Link: (props: any) => createElement("a", props) }));
mock.module("antd", () => ({
    Button: (props: any) => createElement("button", props),
    Dropdown: ({ children }: any) => children,
    Input: { TextArea: (props: any) => createElement("textarea", props) },
    App: { useApp: () => ({ modal: { confirm: mock() } }) },
}));
const motionEl =
    (tag: string) =>
    ({ initial, animate, exit, transition, layout, ...props }: any) =>
        createElement(tag, props);
mock.module("motion/react", () => ({
    AnimatePresence: ({ children }: any) => children,
    useReducedMotion: () => true,
    motion: { article: motionEl("article"), div: motionEl("div"), section: motionEl("section"), span: motionEl("span") },
}));
mock.module("../../src/components/ui/base/tooltip/ant-tooltip", () => ({ AntTooltip: ({ children }: any) => children }));
mock.module("../../src/components/model-picker", () => ({ ModelPicker: () => null }));
mock.module("../../src/components/ui/product/app-modal", () => ({ AppModal: ({ children }: any) => children }));
mock.module("../../src/pages/ecommerce/video/publish-video-dialog", () => ({ PublishVideoDialog: () => null }));
mock.module("../../src/pages/ecommerce/video/replication-output-review", () => ({ ReplicationOutputReview: () => null }));
mock.module("../../src/pages/ecommerce/video/video-generating", () => ({ VideoGeneratingCard: () => null }));
mock.module("../../src/pages/shop/shop-thinking", () => ({ ShopOrb: () => null }));
mock.module("../../src/lib/marketing-navigation", () => ({ openMarketingPublish: () => {} }));

const { VideoWorksSection } = await import("../../src/pages/shop/script/video-works-section");
const { VideoWorkDetailModal } = await import("../../src/pages/shop/script/video-work-detail-modal");

let root: ReturnType<typeof createRoot> | undefined;
let host: HTMLDivElement;

afterEach(async () => {
    if (root) await act(async () => root!.unmount());
    root = undefined;
    host?.remove();
});
afterAll(() => dom.happyDOM.abort());

function makeProject(creativeStatus: "passed" | "deviated", hasCritical = false): any {
    return {
        id: `proj-${creativeStatus}`,
        title: "测试电商视频",
        videoType: "viral",
        status: "completed",
        stage: "已完成",
        progress: 100,
        error: "",
        createdAt: "2026-12-19T06:00:00Z",
        updatedAt: "2026-12-19T06:05:00Z",
        prompt: "测试",
        storyboardRevision: 1,
        parameters: { viralSource: "draft", generateAudio: true, watermark: false, subtitles: false, faceConsent: false, ratio: "9:16", targetSeconds: 45 },
        assets: [],
        mentions: [],
        runs: [],
        planStale: false,
        spentCredits: 12,
        paused: false,
        pauseReason: "",
        analysisFresh: true,
        storyboard: {
            shots: [
                { id: "seg-1", index: 0, durationSec: 15, title: "片段 1", productionMode: "ai_original", prompt: "第一段卧室场景" },
                { id: "seg-2", index: 1, durationSec: 15, title: "片段 2", productionMode: "real_clip_bg_replace", prompt: "第二段实拍换背景" },
                { id: "seg-3", index: 2, durationSec: 15, title: "片段 3", productionMode: "reference_driven", prompt: "第三段底面接口操作" },
            ],
        },
        outputs: [
            {
                id: "out-1",
                projectId: `proj-${creativeStatus}`,
                taskId: "t1",
                status: "succeeded",
                resourceId: "res-video-1",
                subtitleSrt: "",
                durationMs: 45000,
                error: "",
                createdAt: "2026-12-19T06:05:00Z",
                quality: {
                    passed: true,
                    durationMs: 45000,
                    expectedMs: 45000,
                    width: 720,
                    height: 1280,
                    hasAudio: true,
                    blackMs: 0,
                    checks: [],
                    creative: {
                        status: creativeStatus,
                        hasCritical,
                        detail: creativeStatus === "deviated" ? "检测到严重偏差" : "通过",
                        checkedAt: "2026-12-19T06:05:10Z",
                        issues:
                            creativeStatus === "deviated"
                                ? [
                                      { dimension: "background", severity: "critical", segmentIndex: 1, start: 2, end: 8, expected: "温馨卧室", observed: "残留电脑桌", suggestion: "更换卧室背景" },
                                      { dimension: "product", severity: "critical", segmentIndex: 3, start: 33, end: 36, expected: "底面USB口", observed: "插在背面", suggestion: "改为底面操作" },
                                  ]
                                : [],
                    },
                },
            },
        ],
    };
}

test("VideoWorksSection shows deviated warning badge instead of green success", async () => {
    host = document.createElement("div");
    document.body.appendChild(host);
    root = createRoot(host);
    const mockState: any = {
        projects: [makeProject("deviated", true), makeProject("passed", false)],
        retrySegment: mock(() => Promise.resolve()),
        regenerate: mock(() => Promise.resolve()),
        cancel: mock(() => Promise.resolve()),
        remove: mock(() => Promise.resolve()),
    };
    await act(async () => {
        root!.render(createElement(VideoWorksSection, { state: mockState, projects: mockState.projects, onOpenDetail: () => {}, onEditProject: () => {}, onBackToTemplates: () => {} }));
    });
    const tags = Array.from(host.querySelectorAll(".swb-work-check-tag"));
    expect(tags.length).toBe(2);
    expect(tags[0].getAttribute("data-status")).toBe("deviated");
    expect(tags[0].textContent).toContain("商品/背景偏差");
    expect(tags[1].getAttribute("data-status")).toBe("passed");
    expect(tags[1].textContent).toContain("生成成功");
});

test("VideoWorkDetailModal shows severity pills, dimension labels, and confirms authorized single-segment retry", async () => {
    host = document.createElement("div");
    document.body.appendChild(host);
    root = createRoot(host);
    const retrySpy = mock(() => Promise.resolve());
    const closeSpy = mock(() => {});
    const proj = makeProject("deviated", true);
    const mockState: any = {
        retrySegment: retrySpy,
        regenerate: mock(() => Promise.resolve()),
    };
    await act(async () => {
        root!.render(createElement(VideoWorkDetailModal, { project: proj, state: mockState, open: true, onClose: closeSpy, onEdit: () => {} }));
    });
    const bodyText = document.body.textContent || "";
    expect(bodyText).toContain("背景残留");
    expect(bodyText).toContain("商品结构");
    expect(bodyText).toContain("严重偏差");
    expect(bodyText).toContain("实拍换背景");

    const fixBtn = Array.from(document.body.querySelectorAll("button")).find((b) => b.textContent?.includes("局部修正重做第 3 段")) as HTMLButtonElement;
    expect(fixBtn).toBeTruthy();
    await act(async () => fixBtn.click());

    // Must NOT call retrySegment before explicit confirmation!
    expect(retrySpy).toHaveBeenCalledTimes(0);
    expect(document.body.textContent).toContain("仅重做第 3 段，按单段计费，未确认不扣费");

    const confirmBtn = Array.from(document.body.querySelectorAll("button")).find((b) => b.textContent?.includes("确认局部修正")) as HTMLButtonElement;
    expect(confirmBtn).toBeTruthy();
    await act(async () => confirmBtn.click());

    expect(retrySpy).toHaveBeenCalledTimes(1);
    const args = retrySpy.mock.calls[0];
    expect(args[2].shotId).toBe("seg-3");
    expect(args[2].allowCompleted).toBe(true);
});
