import { afterAll, afterEach, beforeEach, expect, test } from "bun:test";
import { Window } from "happy-dom";
import { createElement } from "react";

const dom = new Window({ url: "https://meiyeai.cn/shop/video" });
const originals = new Map<string, PropertyDescriptor | undefined>();
for (const [key, value] of Object.entries({
    window: dom,
    document: dom.document,
    navigator: dom.navigator,
    HTMLElement: dom.HTMLElement,
    SVGElement: dom.SVGElement,
    HTMLVideoElement: dom.HTMLVideoElement,
    Element: dom.Element,
    Node: dom.Node,
    Event: dom.Event,
    MouseEvent: dom.MouseEvent,
    WheelEvent: dom.WheelEvent,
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
const { ReplicationVersionStrip } = await import("../src/pages/shop/video/replication-version-strip");
import type { VideoReplicationProject } from "../src/services/api/video-replication";

let host: HTMLDivElement;
let root: ReturnType<typeof createRoot>;

beforeEach(() => {
    host = document.createElement("div");
    document.body.append(host);
    root = createRoot(host);
});

afterEach(async () => {
    await act(async () => root.unmount());
    host.remove();
});

afterAll(() => {
    dom.happyDOM.abort();
    for (const [key, value] of originals) {
        if (value) Object.defineProperty(globalThis, key, value);
        else Reflect.deleteProperty(globalThis, key);
    }
});

function makeProject(index: number): VideoReplicationProject {
    return {
        id: `proj-${index}`,
        title: `组合替换 · ${index}`,
        status: "completed",
        stage: "完整视频已完成",
        videoType: "product",
        prompt: "",
        paused: false,
        pauseReason: "",
        error: "",
        spentCredits: 5,
        createdAt: "2026-12-18T08:00:00Z",
        updatedAt: "2026-12-18T08:05:00Z",
        parameters: { replaceMode: "combination", ratio: "9:16", resolution: "720p" },
        assets: [],
        runs: [],
        outputs: [{ id: `out-${index}`, resourceId: `res-${index}`, status: "succeeded", durationMs: 15000, previewReady: true, createdAt: "2026-12-18T08:05:00Z" }],
    } as VideoReplicationProject;
}

test("底部最近复刻列表提供半透明左右滑动按钮，具备真实平滑滚动与边界状态控制且不误触发选中切换", async () => {
    const projects = Array.from({ length: 8 }, (_, idx) => makeProject(idx + 1));
    const selected: string[] = [];

    await act(async () => {
        root.render(
            createElement(ReplicationVersionStrip, {
                projects,
                selectedProjectId: "proj-1",
                onSelectProject: (p) => selected.push(p.id),
            }),
        );
    });

    const viewport = host.querySelector<HTMLDivElement>(".swb-version-viewport")!;
    const list = host.querySelector<HTMLDivElement>(".swb-version-list")!;
    const prevBtn = host.querySelector<HTMLButtonElement>('button[aria-label="向左滑动"]')!;
    const nextBtn = host.querySelector<HTMLButtonElement>('button[aria-label="向右滑动"]')!;

    expect(viewport).toBeTruthy();
    expect(list).toBeTruthy();
    expect(prevBtn).toBeTruthy();
    expect(nextBtn).toBeTruthy();

    let currentLeft = 0;
    Object.defineProperty(list, "clientWidth", { configurable: true, get: () => 500 });
    Object.defineProperty(list, "scrollWidth", { configurable: true, get: () => 1500 });
    Object.defineProperty(list, "scrollLeft", {
        configurable: true,
        get: () => currentLeft,
        set: (v: number) => {
            currentLeft = v;
        },
    });
    list.scrollTo = ((opts: ScrollToOptions | number, y?: number) => {
        currentLeft = typeof opts === "number" ? opts : (opts.left ?? y ?? 0);
        list.dispatchEvent(new dom.Event("scroll"));
    }) as typeof list.scrollTo;

    await act(async () => {
        dom.dispatchEvent(new dom.Event("resize"));
    });

    expect(prevBtn.disabled).toBe(true);
    expect(nextBtn.disabled).toBe(false);
    expect(viewport.getAttribute("data-can-right")).toBe("true");

    // 点击向右滑动：真实推进横向滚动位置，且绝不误触发卡片选中
    await act(async () => {
        nextBtn.click();
    });
    expect(currentLeft).toBe(340);
    expect(prevBtn.disabled).toBe(false);
    expect(viewport.getAttribute("data-can-left")).toBe("true");
    expect(selected).toEqual([]);

    // 点击向左滑动：平滑回到起点并禁用左滑按钮
    await act(async () => {
        prevBtn.click();
    });
    expect(currentLeft).toBe(0);
    expect(prevBtn.disabled).toBe(true);
    expect(selected).toEqual([]);
});
