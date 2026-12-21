import { afterEach, beforeEach, expect, test } from "bun:test";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { Window } from "happy-dom";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { ShopRecognitionStage, ShopThumbScanOverlay } from "../src/pages/shop/shop-recognition-stage";

const webRoot = join(import.meta.dir, "..");
const globalKeys = ["window", "document", "navigator", "HTMLElement", "SVGElement", "Element", "Node", "Text", "Event", "getComputedStyle", "IS_REACT_ACT_ENVIRONMENT"] as const;
let savedGlobals = new Map<string, PropertyDescriptor | undefined>();
let win: Window;
let host: HTMLDivElement;
let root: Root;

function setupDom() {
    savedGlobals = new Map(globalKeys.map((key) => [key, Object.getOwnPropertyDescriptor(globalThis, key)]));
    win = new Window({ url: "https://meiyeai.cn/shop/detail" });
    const g = globalThis as Record<string, unknown>;
    g.window = win;
    g.document = win.document;
    g.navigator = win.navigator;
    g.HTMLElement = win.HTMLElement;
    g.SVGElement = win.SVGElement;
    g.Element = win.Element;
    g.Node = win.Node;
    g.Text = win.Text;
    g.Event = win.Event;
    g.getComputedStyle = win.getComputedStyle.bind(win);
    g.IS_REACT_ACT_ENVIRONMENT = true;
    (win as unknown as Record<string, unknown>).matchMedia = () => ({
        matches: false,
        media: "",
        onchange: null,
        addListener() {},
        removeListener() {},
        addEventListener() {},
        removeEventListener() {},
        dispatchEvent() {
            return false;
        },
    });
    host = win.document.createElement("div") as unknown as HTMLDivElement;
    win.document.body.appendChild(host as unknown as Node);
    root = createRoot(host);
}

beforeEach(() => setupDom());

afterEach(async () => {
    await act(async () => {
        root?.unmount();
    });
    host?.remove();
    for (const key of globalKeys) {
        const prev = savedGlobals.get(key);
        if (prev) Object.defineProperty(globalThis, key, prev);
        else delete (globalThis as Record<string, unknown>)[key];
    }
});

test("longReference with webSearch renders 4-step pipeline, progressbar, elapsed clock, and status role", async () => {
    const startedAt = Date.now() - 12_000;
    await act(async () => {
        root.render(
            <ShopRecognitionStage
                longReference={true}
                webSearchEnabled={true}
                platformCount={3}
                productCount={1}
                referenceCount={1}
                live={{ startedAt }}
            />,
        );
    });

    const hud = host.querySelector(".sdx-analyze-hud");
    expect(hud).not.toBeNull();
    expect(hud?.textContent).toContain("AI 智能解析分屏与商品");

    const steps = [...host.querySelectorAll(".sdx-analyze-step")];
    expect(steps.map((el) => el.textContent?.trim())).toEqual([
        "识别商品特征",
        "解析参考分屏",
        "电商联网检索",
        "生成商品档案",
    ]);
    expect(steps[0].getAttribute("data-state")).toBe("done");
    expect(steps[1].getAttribute("data-state")).toBe("done");
    expect(steps[2].getAttribute("data-state")).toBe("active");
    expect(steps[3].getAttribute("data-state")).toBe("pending");

    const progress = host.querySelector('[role="progressbar"]');
    expect(progress).not.toBeNull();
    const val = Number(progress?.getAttribute("aria-valuenow"));
    expect(val).toBeGreaterThan(0);
    expect(val).toBeLessThanOrEqual(93);

    const status = host.querySelector('[role="status"]');
    expect(status?.textContent).toContain("3 个平台");

    const timer = host.querySelector(".sdx-analyze-timer");
    expect(timer?.textContent).toMatch(/^00:(1[2-9]|[2-5]\d)$/);
});

test("respects backend live.progress and live.stage overrides", async () => {
    await act(async () => {
        root.render(
            <ShopRecognitionStage
                longReference={true}
                webSearchEnabled={false}
                platformCount={0}
                productCount={2}
                referenceCount={1}
                live={{ progress: 68, stage: "正在拆分第 5 屏版式", startedAt: Date.now() - 2_000 }}
            />,
        );
    });

    const progress = host.querySelector('[role="progressbar"]');
    expect(progress?.getAttribute("aria-valuenow")).toBe("68");

    const status = host.querySelector('[role="status"]');
    expect(status?.textContent).toBe("正在拆分第 5 屏版式");

    const steps = [...host.querySelectorAll(".sdx-analyze-step")];
    expect(steps.map((el) => el.textContent?.trim())).toEqual([
        "识别商品特征",
        "解析参考分屏",
        "匹配视觉节奏",
        "生成商品档案",
    ]);
    expect(steps[2].getAttribute("data-state")).toBe("active");
});

test("product-only recognition renders 3-step pipeline and thumb scan overlay", async () => {
    await act(async () => {
        root.render(
            <>
                <ShopThumbScanOverlay />
                <ShopRecognitionStage
                    longReference={false}
                    webSearchEnabled={false}
                    platformCount={0}
                    productCount={1}
                    referenceCount={0}
                />
            </>,
        );
    });

    expect(host.querySelector(".sdx-thumb-scan-beam")).not.toBeNull();
    expect(host.querySelector(".sdx-thumb-scan-corners")).not.toBeNull();
    expect(host.textContent).toContain("AI 智能识别商品信息");

    const steps = [...host.querySelectorAll(".sdx-analyze-step")];
    expect(steps.map((el) => el.textContent?.trim())).toEqual([
        "解析商品图像",
        "提炼核心卖点",
        "拟定逐张提纲",
    ]);
});

test("shop-detail wires recognition motion and css includes keyframes and reduced-motion fallbacks", () => {
    const tsx = readFileSync(join(webRoot, "src/pages/shop/shop-detail.tsx"), "utf8");
    const css = readFileSync(join(webRoot, "src/pages/shop/shop-auto-package.css"), "utf8");

    expect(tsx).toContain("ShopRecognitionStage");
    expect(tsx).toContain("ShopThumbScanOverlay");
    expect(tsx).toContain("data-analyzing={recognitionBusy || undefined}");
    expect(tsx).toContain("data-scanning={scanning || undefined}");
    expect(tsx).toContain("setRecognitionLive");
    expect(tsx).not.toContain("loading={recognitionBusy}");

    for (const marker of [
        "sdx-analyze-hud",
        "sdx-thumb-scan-beam",
        "sdx-analyze-orb",
        "sdx-analyze-progress",
        "sdx-analyze-steps",
        "@keyframes sdx-field-shimmer",
        "@keyframes sdx-thumb-laser",
        "@keyframes sdx-top-beam",
        "@keyframes sdx-btn-sheen",
        "prefers-reduced-motion: reduce",
    ]) {
        expect(css).toContain(marker);
    }
});
