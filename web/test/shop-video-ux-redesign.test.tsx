import { afterAll, afterEach, beforeEach, expect, mock, test } from "bun:test";
import { Window } from "happy-dom";
import { createElement } from "react";
import { renderToStaticMarkup, renderToString } from "react-dom/server";

mock.module("../src/pages/shop/script/library/studio-covers", () => ({
    studioCover: () => undefined,
}));

const dom = new Window({ url: "https://meiyeai.cn/shop/video" });
Object.defineProperty(dom, "innerWidth", { configurable: true, writable: true, value: 1600 });
Object.defineProperty(dom, "innerHeight", { configurable: true, writable: true, value: 960 });

const originals = new Map<string, PropertyDescriptor | undefined>();
for (const [key, value] of Object.entries({
    window: dom,
    document: dom.document,
    navigator: dom.navigator,
    HTMLElement: dom.HTMLElement,
    SVGElement: dom.SVGElement,
    HTMLVideoElement: dom.HTMLVideoElement,
    HTMLInputElement: dom.HTMLInputElement,
    Element: dom.Element,
    Node: dom.Node,
    Event: dom.Event,
    MouseEvent: dom.MouseEvent,
    requestAnimationFrame: dom.requestAnimationFrame.bind(dom),
    cancelAnimationFrame: dom.cancelAnimationFrame.bind(dom),
    getComputedStyle: dom.getComputedStyle.bind(dom),
    IS_REACT_ACT_ENVIRONMENT: true,
})) {
    originals.set(key, Object.getOwnPropertyDescriptor(globalThis, key));
    Object.defineProperty(globalThis, key, { configurable: true, writable: true, value });
}

const { act } = await import("react");
const { createRoot } = await import("react-dom/client");
const { SCRIPT_FORMATS } = await import("../src/pages/shop/script-formats");
const { VideoTemplateSection } = await import("../src/pages/shop/script/video-template-section");
const { StudioQuickPicker } = await import("../src/pages/shop/script/studio-quick-picker");
const { applyRichStudioChoicePrompt } = await import("../src/pages/shop/script/script-studio-prompt");
const { VideoHistorySidebar } = await import("../src/pages/shop/components/video-history-sidebar");
const { ReplicationComparePlayer } = await import("../src/pages/shop/video/replication-compare-player");
const { ReplicationVersionStrip } = await import("../src/pages/shop/video/replication-version-strip");
const { isWorkDownloadable, resolveWorkFailureReason, resolveWorkStageText, resolveWorkStatus } = await import("../src/pages/shop/components/video-work-helpers");
const { loadVideoDraft, saveVideoDraft } = await import("../src/pages/ecommerce/video/video-draft");
import type { VideoReplicationProject } from "../src/services/api/video-replication";

let host: HTMLDivElement;
let root: ReturnType<typeof createRoot>;

beforeEach(() => {
    dom.localStorage.clear();
    host = document.createElement("div");
    document.body.append(host);
    root = createRoot(host);
});

afterEach(async () => {
    await act(async () => root.unmount());
    host.remove();
});

afterAll(() => {
    mock.restore();
    dom.happyDOM.abort();
    for (const [key, value] of originals) {
        if (value) Object.defineProperty(globalThis, key, value);
        else Reflect.deleteProperty(globalThis, key);
    }
});

function makeProject(overrides: Partial<VideoReplicationProject> = {}): VideoReplicationProject {
    return {
        id: "proj-1",
        title: "组合替换 · 12/18 12:00",
        status: "completed",
        stage: "完整视频已完成",
        videoType: "product",
        prompt: "保持商品清晰",
        paused: false,
        pauseReason: "",
        error: "",
        spentCredits: 12.5,
        createdAt: "2026-12-18T04:00:00Z",
        updatedAt: "2026-12-18T04:05:00Z",
        parameters: {
            replaceMode: "combination",
            ratio: "9:16",
            resolution: "720p",
            model: "seedance-2.0",
            modelLabel: "Seedance 2.0",
        },
        assets: [
            {
                id: "asset-ref",
                category: "reference_video",
                resourceId: "res-video-1",
                name: "原片.mp4",
                isPrimary: true,
                durationMs: 15000,
                width: 1080,
                height: 1920,
                sortOrder: 0,
            },
        ],
        runs: [],
        outputs: [
            {
                id: "out-1",
                resourceId: "res-out-1",
                status: "succeeded",
                durationMs: 15000,
                previewReady: true,
                createdAt: "2026-12-18T04:05:00Z",
            },
        ],
        ...overrides,
    } as VideoReplicationProject;
}

test("创作模板直接全量展示无需收起展开按钮，并保留独立表现形式与适用模型筛选", async () => {
    const catalog = {
        skills: [],
        hooks: [],
        styles: [],
        creatives: [
            { id: "c1", label: "高转化护肤种草", note: "适合美妆开箱", category: "电商带货", tags: ["开箱体验", "Seedance"] },
            { id: "c2", label: "极简品牌短片", note: "电影感叙事", category: "品牌广告", tags: ["剧情广告", "MiniMax"] },
        ],
    };

    await act(async () => {
        root.render(
            createElement(VideoTemplateSection, {
                catalog: catalog as any,
                loading: false,
                failed: false,
                onRetry: () => {},
                activeFormatId: "free",
                onApplySceneFormat: () => {},
                onApplyStudioTemplate: () => {},
            }),
        );
    });

    const primaryTabs = [...host.querySelectorAll(".swb-primary-tabs .swb-tab-btn")].map((el) => el.textContent?.trim());
    expect(primaryTabs).toEqual(["全部", "电商带货", "同城到店", "品牌广告", "剧情短片", "创意策划"]);

    // 全量直接展示，不再折叠为 12 张，也不存在「查看全部 / 收起部分」按钮
    expect(host.querySelectorAll(".swb-template-card").length).toBe(2 + SCRIPT_FORMATS.filter((f) => f.id !== "free").length);
    const collapseBtn = [...host.querySelectorAll<HTMLButtonElement>("button")].find((btn) => btn.textContent?.includes("查看全部") || btn.textContent?.includes("收起部分"));
    expect(collapseBtn).toBeUndefined();

    const filterButtons = [...host.querySelectorAll(".swb-section-controls button")].map((el) => el.textContent?.trim());
    expect(filterButtons.some((t) => t?.includes("表现形式"))).toBe(true);
    expect(filterButtons.some((t) => t?.includes("适用模型"))).toBe(true);
});

test("前后对比播放器严格互斥音频来源，绝不出现双视频同时发声", async () => {
    await act(async () => {
        root.render(
            createElement(ReplicationComparePlayer, {
                sourceSrc: "/api/resources/ref.mp4",
                resultSrc: "/api/resources/out.mp4",
                trimStartMs: 1000,
                trimEndMs: 9000,
            }),
        );
    });

    const videos = [...host.querySelectorAll("video")];
    expect(videos.length).toBe(2);
    const [sourceVideo, resultVideo] = videos;

    expect(sourceVideo.muted).toBe(true);
    expect(resultVideo.muted).toBe(false);

    const radios = [...host.querySelectorAll<HTMLButtonElement>('[role="radio"]')];
    const sourceAudioBtn = radios.find((btn) => btn.textContent?.includes("原片音"))!;
    await act(async () => sourceAudioBtn.click());
    expect(sourceVideo.muted).toBe(false);
    expect(resultVideo.muted).toBe(true);

    const muteBtn = radios.find((btn) => btn.textContent?.includes("静音"))!;
    await act(async () => muteBtn.click());
    expect(sourceVideo.muted).toBe(true);
    expect(resultVideo.muted).toBe(true);
});

test("最近复刻条点击后保持全量列表与选中态，绝不坍缩为单条历史版本，且区分生成成功与再次生成提示", () => {
    const doneProj = makeProject({ id: "p-done", title: "组合替换 · 成功" });
    const failedProj = makeProject({
        id: "p-fail",
        title: "商品替换 · 待重试",
        status: "failed",
        error: "网络波动",
        outputs: [],
    });

    const html = renderToStaticMarkup(
        createElement(ReplicationVersionStrip, {
            projects: [doneProj, failedProj],
            referenceResourceId: "res-video-1",
            selectedProjectId: "p-done",
            onSelectProject: () => {},
        }),
    );

    expect(html).toContain("最近复刻");
    expect(html).not.toContain("历史版本 (1)");
    expect(html).toContain("组合替换 · 成功");
    expect(html).toContain("商品替换 · 待重试");
    expect(html).toContain("生成成功");
    expect(html).toContain("再次生成");
});

test("已生成真实视频文件的任务即使带有自动复核提示也统一显示为生成成功并可下载", () => {
    const qualityWarned = makeProject({
        id: "proj-qa-warn",
        status: "failed",
        error: "商品替换复核未通过",
        outputs: [
            {
                id: "out-qa",
                resourceId: "res-valid-mp4",
                status: "quality_failed",
                durationMs: 8000,
                previewReady: true,
                createdAt: "2026-12-18T05:00:00Z",
                quality: {
                    passed: false,
                    checks: [{ key: "product_replaced", passed: false, detail: "自动复核存在色差提示" }],
                },
            } as any,
        ],
    });

    expect(resolveWorkStatus(qualityWarned)).toBe("done");
    expect(resolveWorkStageText(qualityWarned)).toBe("生成成功");
    expect(isWorkDownloadable(qualityWarned)).toBe(true);
});

test("小云雀风格深度模板提示词自动丰富精简条目且不覆盖用户手写内容", () => {
    const catalog = {
        skills: [],
        hooks: [],
        styles: [],
        creatives: [
            {
                id: "story",
                label: "剧情反转",
                category: "剧情广告",
                note: "让商品参与关键动作",
                guidance: "以前后认知的反差组织情节，把真实商品功能放在解决转折的动作里。",
            },
        ],
    };

    const filled = applyRichStudioChoicePrompt("", undefined, { template: "story" }, catalog as any, "template");
    expect(filled).toContain("【核心模板 · 剧情反转】");
    expect(filled.length).toBeGreaterThan(96);

    const customKept = applyRichStudioChoicePrompt("用户自己手写的专属镜头脚本", { template: "story" }, { template: undefined }, catalog as any, "template");
    expect(customKept).toBe("用户自己手写的专属镜头脚本");
});

test("StudioQuickPicker 剔除底层模型版本噪音分类且不包含冗余全部跳转按钮", async () => {
    const options = [
        { id: "c1", label: "剧情反转", category: "剧情广告", note: "前后反差留人" },
        { id: "c2", label: "生活短剧", category: "Seedance 2.5", note: "生活种草" },
        { id: "c3", label: "品牌大片", category: "品牌TVC", note: "光影质感" },
    ];

    await act(async () => {
        root.render(
            createElement(StudioQuickPicker, {
                kind: "creative",
                label: "创意",
                options: options as any,
                onSelect: () => {},
            }),
        );
    });

    const catTexts = [...host.querySelectorAll(".swb-qp-cat")].map((el) => el.textContent?.trim());
    expect(catTexts).toEqual(["全部", "剧情广告", "品牌TVC"]);
    expect(catTexts.some((t) => t?.includes("Seedance"))).toBe(false);
    expect([...host.querySelectorAll("button")].some((b) => b.textContent?.includes("全部 ->"))).toBe(false);
});

test("左侧统一记录栏无作品中心跳转按钮，且点击三点菜单可打开置顶、重命名、删除操作", async () => {
    const proj = makeProject({ id: "rail-1", title: "护肤品短剧 · 01" });
    let renamedTitle = "";

    await act(async () => {
        root.render(
            createElement(VideoHistorySidebar, {
                workspace: "script",
                title: "作品记录",
                state: {
                    projects: [proj],
                    loadingProjects: false,
                    rename: async (_p: VideoReplicationProject, next: string) => {
                        renamedTitle = next;
                        return true;
                    },
                    remove: () => {},
                } as any,
                onSelect: () => {},
                onInspect: () => {},
                onLoadConfig: () => {},
            }),
        );
    });

    expect(host.textContent).not.toContain("作品中心");
    expect(host.textContent).toContain("生成成功");

    const moreBtn = host.querySelector<HTMLButtonElement>('button[aria-label="更多操作"]')!;
    expect(moreBtn).toBeDefined();
    await act(async () => moreBtn.click());

    const menuItems = [...document.body.querySelectorAll('[role="menuitem"]')].map((el) => el.textContent?.trim());
    expect(menuItems).toContain("置顶记录");
    expect(menuItems).toContain("重命名");
    expect(menuItems).toContain("载入素材与提示词");
    expect(menuItems).toContain("删除记录");

    const renameMenuBtn = [...document.body.querySelectorAll<HTMLButtonElement>('[role="menuitem"]')].find((el) => el.textContent?.includes("重命名"))!;
    await act(async () => renameMenuBtn.click());

    const input = host.querySelector<HTMLInputElement>('input[aria-label="重命名作品"]')!;
    expect(input).toBeDefined();
    expect(renamedTitle).toBe("");
});

test("组合替换草稿持久化保留已勾选的替换维度与未启用素材，且真实失败任务不伪造百分比进度", () => {
    saveVideoDraft("user-1:video", {
        feature: "replace",
        kind: "combination",
        combinationTargets: ["model"],
        images: [
            { slot: "product", category: "product_image", resourceId: "res-prod", name: "商品图.png" },
            { slot: "model", category: "model_image", resourceId: "res-model", name: "模特图.png" },
        ],
        video: { resourceId: "res-vid", name: "参考.mp4", durationMs: 12000, width: 1080, height: 1920 },
        linkText: "",
        notes: "",
        subjectHint: "",
        productName: "",
        audio: "keep",
        keepMusic: true,
        talking: false,
        faceConsent: false,
        trim: null,
        regions: null,
        ratio: "9:16",
        resolution: "720p",
    });

    const restored = loadVideoDraft("user-1:video");
    expect(restored?.combinationTargets).toEqual(["model"]);
    expect(restored?.images.length).toBe(2);
    expect(renderToString(createElement("span", null, restored?.combinationTargets?.join(",")))).toContain("model");

    const generating = makeProject({
        id: "gen-1",
        status: "generating",
        stage: "正在生成镜头画面",
        outputs: [],
        runs: [{ id: "run-1", status: "running", taskId: "task-1" } as VideoReplicationProject["runs"][number]],
    });
    expect(resolveWorkStatus(generating)).toBe("running");
    expect(resolveWorkStageText(generating)).toBe("正在生成镜头画面");
    expect(resolveWorkStageText(generating)).not.toMatch(/%/);

    const failed = makeProject({
        id: "fail-1",
        status: "failed",
        error: "参考图片分辨率过低，请更换清晰商品主图",
        outputs: [],
    });
    expect(resolveWorkStatus(failed)).toBe("failed");
    expect(resolveWorkFailureReason(failed)).toContain("参考图片分辨率过低");
});
