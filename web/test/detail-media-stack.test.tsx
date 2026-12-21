import { afterAll, afterEach, beforeEach, expect, test } from "bun:test";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { Window } from "happy-dom";
import { createElement, createRef } from "react";

const webRoot = join(import.meta.dir, "..");

const dom = new Window({ url: "https://meiyeai.cn/shop/detail" });
Object.defineProperty(dom, "innerWidth", { configurable: true, writable: true, value: 1440 });
Object.defineProperty(dom, "innerHeight", { configurable: true, writable: true, value: 900 });
Object.defineProperty(dom.Element.prototype, "animate", { configurable: true, writable: true, value: undefined });
Object.defineProperty(dom, "matchMedia", {
    configurable: true,
    writable: true,
    value: (query: string) => ({
        matches: query.includes("prefers-reduced-motion"),
        media: query,
        onchange: null,
        addListener: () => {},
        removeListener: () => {},
        addEventListener: () => {},
        removeEventListener: () => {},
        dispatchEvent: () => false,
    }),
});

const originals = new Map<string, PropertyDescriptor | undefined>();
for (const [key, value] of Object.entries({
    window: dom,
    document: dom.document,
    navigator: dom.navigator,
    HTMLElement: dom.HTMLElement,
    SVGElement: dom.SVGElement,
    HTMLInputElement: dom.HTMLInputElement,
    Element: dom.Element,
    Node: dom.Node,
    Event: dom.Event,
    MouseEvent: dom.MouseEvent,
    PointerEvent: dom.MouseEvent,
    KeyboardEvent: dom.KeyboardEvent,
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
const { MotionConfig } = await import("motion/react");
const { DetailMediaStack } = await import("../src/pages/shop/detail-media-stack");
import type { EcommerceReference } from "../src/services/api/ecommerce";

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

function makeItems(count: number): EcommerceReference[] {
    return Array.from({ length: count }, (_, idx) => ({
        resourceId: `res-${idx + 1}`,
        role: idx === 0 ? "primary" : "detail",
        name: `商品图-${idx + 1}.jpg`,
    }));
}

function attachMockWidth(el: HTMLElement, width: number) {
    Object.defineProperty(el, "clientWidth", { configurable: true, value: width });
}

test("折叠态展示堆叠卡片、数量徽标、圆形加号与扫描层", async () => {
    const boundaryRef = createRef<HTMLElement>();
    const items = makeItems(5);
    const expandedEvents: boolean[] = [];

    await act(async () => {
        root.render(
            createElement(
                MotionConfig,
                { reducedMotion: "always" },
                createElement(
                    "div",
                    { ref: boundaryRef, style: { width: "620px" } },
                    createElement(DetailMediaStack, {
                        items,
                        label: "商品图",
                        max: 14,
                        required: true,
                        expandDirection: "right",
                        boundaryRef,
                        scanning: true,
                        onTransfer: () => {},
                        onRemove: () => {},
                        onExpandedChange: (open) => expandedEvents.push(open),
                        renderScanOverlay: () => createElement("span", { className: "test-scan-overlay" }),
                    }),
                ),
            ),
        );
    });

    const well = host.querySelector<HTMLDivElement>(".sdx-stack-well")!;
    expect(well).toBeTruthy();
    expect(well.getAttribute("data-expanded")).toBe("false");
    expect(well.getAttribute("data-scanning")).toBe("true");
    expect(host.querySelector(".sdx-stack-count")?.textContent?.trim()).toBe("5");
    expect(host.querySelector(".sdx-stack-caption")?.textContent).toContain("正在智能扫描识别");
    expect(host.querySelector(".sdx-stack-add-circle")).toBeNull();
    expect(host.querySelectorAll(".test-scan-overlay").length).toBe(5);
    expect(expandedEvents).toEqual([]);
});

test("折叠态右下角圆形 + 按钮触发隐藏文件上传 input，悬浮展开无滑块且可删除", async () => {
    const boundaryRef = createRef<HTMLElement>();
    const removed: string[] = [];
    const expandedEvents: boolean[] = [];
    const items = makeItems(5);

    await act(async () => {
        root.render(
            createElement(
                MotionConfig,
                { reducedMotion: "always" },
                createElement(
                    "div",
                    { ref: boundaryRef, style: { width: "620px" } },
                    createElement(DetailMediaStack, {
                        items,
                        label: "商品图",
                        max: 14,
                        required: true,
                        expandDirection: "right",
                        boundaryRef,
                        onTransfer: () => {},
                        onRemove: (id) => removed.push(id),
                        onExpandedChange: (open) => expandedEvents.push(open),
                    }),
                ),
            ),
        );
    });

    const well = host.querySelector<HTMLDivElement>(".sdx-stack-well")!;
    const input = host.querySelector<HTMLInputElement>('input[type="file"]')!;
    let inputClicked = 0;
    input.click = () => {
        inputClicked += 1;
    };

    const addCircle = host.querySelector<HTMLButtonElement>(".sdx-stack-add-circle")!;
    expect(addCircle).toBeTruthy();
    await act(async () => {
        addCircle.click();
    });
    expect(inputClicked).toBe(1);

    // 悬浮展开
    await act(async () => {
        well.dispatchEvent(new dom.MouseEvent("mouseover", { bubbles: true }));
    });
    expect(well.getAttribute("data-expanded")).toBe("true");
    expect(expandedEvents).toEqual([true]);
    expect(host.querySelector(".sdx-stack-dock-bg")).toBeTruthy();
    expect(host.querySelector(".sdx-stack-add-tile")).toBeTruthy();
    expect(host.querySelector(".sdx-stack-dock-head strong")?.textContent).toContain("5 / 14");

    // 悬浮第 2 张卡片应显示 Portal 大图预览
    const cards = [...host.querySelectorAll<HTMLDivElement>(".sdx-stack-card")];
    expect(cards.length).toBe(5);
    await act(async () => {
        cards[1].dispatchEvent(new dom.MouseEvent("mouseover", { bubbles: true }));
    });
    expect(document.body.querySelector(".sdx-stack-hover-preview")).toBeTruthy();

    // 点击删除后应立即关闭 hover preview 并回调 exact resourceId
    const removeBtn = cards[1].querySelector<HTMLButtonElement>(".sdx-stack-remove")!;
    expect(removeBtn).toBeTruthy();
    await act(async () => {
        removeBtn.click();
    });
    expect(removed).toEqual(["res-2"]);
    expect(document.body.querySelector(".sdx-stack-hover-preview")).toBeNull();
});

test("14 张满额展开（含向右与向左展开）所有卡片严格控制在边界宽度内，零横向溢出", async () => {
    const boundaryWidth = 640;
    const wellWidth = 180;
    const items = makeItems(14);

    for (const direction of ["right", "left"] as const) {
        const boundaryRef = createRef<HTMLElement>();
        await act(async () => {
            root.render(
                createElement(
                    MotionConfig,
                    { reducedMotion: "always" },
                    createElement(
                        "div",
                        { ref: boundaryRef },
                        createElement(DetailMediaStack, {
                            items,
                            label: direction === "right" ? "商品图" : "参考图",
                            max: 14,
                            expandDirection: direction,
                            boundaryRef,
                            onTransfer: () => {},
                            onRemove: () => {},
                        }),
                    ),
                ),
            );
        });

        const boundary = boundaryRef.current!;
        const well = host.querySelector<HTMLDivElement>(".sdx-stack-well")!;
        attachMockWidth(boundary, boundaryWidth);
        attachMockWidth(well, wellWidth);

        // 触发 resize 同步模拟宽度
        await act(async () => {
            well.dispatchEvent(new dom.MouseEvent("mouseover", { bubbles: true }));
        });

        const cards = [...host.querySelectorAll<HTMLDivElement>(".sdx-stack-card")];
        expect(cards.length).toBe(14);
        const xs = cards.map((card) => Number(card.getAttribute("data-card-x")));
        const minX = Math.min(...xs);
        const maxX = Math.max(...xs);
        const expectedDockLeft = direction === "left" ? wellWidth - boundaryWidth : 0;
        expect(minX).toBeGreaterThanOrEqual(expectedDockLeft);
        expect(maxX + 80).toBeLessThanOrEqual(expectedDockLeft + boundaryWidth + 1);
    }
});

test("shop-auto-package.css 与 shop-detail-premium.css 不再对 .sdx-upload 设置横向滚动条", () => {
    const autoCss = readFileSync(join(webRoot, "src/pages/shop/shop-auto-package.css"), "utf8");
    const premiumCss = readFileSync(join(webRoot, "src/pages/shop/shop-detail-premium.css"), "utf8");

    const autoUploadBlock = autoCss.match(/\.sdx-package\s+\.sdx-upload\s*\{[^}]*\}/)?.[0] || "";
    const premiumUploadBlock = premiumCss.match(/\.sdx-premium\s+\.sdx-upload\s*\{[^}]*\}/)?.[0] || "";

    expect(autoUploadBlock).toContain("overflow: visible");
    expect(autoUploadBlock).not.toContain("overflow-x: auto");
    expect(premiumUploadBlock).toContain("overflow: visible");
    expect(premiumUploadBlock).not.toContain("overflow-x: auto");
});

test("折叠态与展开态在容器内垂直居中，顶部空间不足时预览自动置于展开栏下方且不裁切", async () => {
    const boundaryRef = createRef<HTMLElement>();
    const items = makeItems(5);

    await act(async () => {
        root.render(
            createElement(
                MotionConfig,
                { reducedMotion: "always" },
                createElement(
                    "div",
                    { ref: boundaryRef },
                    createElement(DetailMediaStack, {
                        items,
                        label: "商品图",
                        max: 14,
                        required: true,
                        expandDirection: "right",
                        boundaryRef,
                        onTransfer: () => {},
                        onRemove: () => {},
                    }),
                ),
            ),
        );
    });

    const boundary = boundaryRef.current!;
    const well = host.querySelector<HTMLDivElement>(".sdx-stack-well")!;
    const stage = host.querySelector<HTMLDivElement>(".sdx-stack-stage")!;
    attachMockWidth(boundary, 640);
    attachMockWidth(well, 220);
    Object.defineProperty(well, "clientHeight", { configurable: true, value: 240 });
    stage.getBoundingClientRect = () =>
        ({ left: 100, top: 170, right: 320, bottom: 410, width: 220, height: 240, x: 100, y: 170, toJSON: () => ({}) }) as DOMRect;

    // 触发尺寸同步
    await act(async () => {
        well.dispatchEvent(new dom.MouseEvent("mouseover", { bubbles: true }));
    });
    const dockBg = host.querySelector<HTMLDivElement>(".sdx-stack-dock-bg")!;
    const dockTop = Number(dockBg.getAttribute("data-dock-top"));
    expect(dockTop).toBeGreaterThanOrEqual(35);

    const expandedCards = [...host.querySelectorAll<HTMLDivElement>(".sdx-stack-card")];
    expect(Number(expandedCards[0].getAttribute("data-card-y"))).toBe(dockTop + 42);

    // 悬浮第 2 张卡片：顶部被 banner + topbar 占满时应自动放到展开栏下方
    await act(async () => {
        expandedCards[1].dispatchEvent(new dom.MouseEvent("mouseover", { bubbles: true }));
    });
    const preview = document.body.querySelector<HTMLDivElement>(".sdx-stack-hover-preview")!;
    expect(preview).toBeTruthy();
    expect(preview.getAttribute("data-placement")).toBe("below");

    // 按 Esc 收起后验证折叠态垂直居中位置
    await act(async () => {
        document.dispatchEvent(new dom.KeyboardEvent("keydown", { key: "Escape" }));
    });
    const collapsedTopCardY = Number(host.querySelector<HTMLDivElement>(".sdx-stack-card")!.getAttribute("data-card-y"));
    expect(collapsedTopCardY).toBeGreaterThanOrEqual(50);
    expect(collapsedTopCardY).toBeLessThanOrEqual(70);
});

test("shop-auto-package.css 使用双列上传行并将商品信息置于下方全宽卡片，展开永不遮挡信息", () => {
    const autoCss = readFileSync(join(webRoot, "src/pages/shop/shop-auto-package.css"), "utf8");
    const mediaBlock = autoCss.match(/\.sdx-package-media\s*\{[^}]*\}/)?.[0] || "";
    const infoBlock = autoCss.match(/\.sdx-package\s+\.sdx-info\s*\{[^}]*\}/)?.[0] || "";

    expect(mediaBlock).toContain("grid-template-columns: repeat(2, minmax(0, 1fr))");
    expect(infoBlock).toContain("grid-column: 1 / -1");
    expect(infoBlock).toContain("grid-row: 4");
});
