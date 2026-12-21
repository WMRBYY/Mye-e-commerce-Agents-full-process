import { afterAll, afterEach, beforeEach, expect, test } from "bun:test";
import { Window } from "happy-dom";
import { createElement } from "react";

const dom = new Window({ url: "https://meiyeai.cn/shop/video" });
Object.defineProperty(dom, "innerWidth", { configurable: true, writable: true, value: 1440 });
Object.defineProperty(dom, "innerHeight", { configurable: true, writable: true, value: 900 });
// Prevent happy-dom's unfinished Web Animations API cancel() from rejecting with AbortError during motion-dom transitions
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
    HTMLVideoElement: dom.HTMLVideoElement,
    HTMLInputElement: dom.HTMLInputElement,
    Element: dom.Element,
    Node: dom.Node,
    Event: dom.Event,
    MouseEvent: dom.MouseEvent,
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
const { VideoMediaStack } = await import("../src/pages/shop/script/video-media-stack");
import type { MediaDeckItem } from "../src/pages/shop/script/video-media-stack";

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

function makeItems(onRemove: (id: string) => void): MediaDeckItem[] {
    return [1, 2, 3, 4].map((num) => ({
        id: `img-${num}`,
        kind: "product",
        src: `https://cdn.example.com/product-${num}.jpg`,
        fullSrc: `https://cdn.example.com/product-${num}-full.jpg`,
        label: `商品${num}`,
        name: `毛绒公仔商品图-${num}.jpg`,
        pasteTarget: "product",
        removeAriaLabel: `移除商品图 ${num}`,
        onRemove: () => onRemove(`img-${num}`),
    }));
}

test("折叠态展示堆叠素材与右下角圆形加号按钮，悬浮展开为扇形并显示大图预览、删除与点击放大", async () => {
    const removed: string[] = [];
    let addCalls = 0;

    await act(async () => {
        root.render(
            createElement(
                MotionConfig,
                { reducedMotion: "always" },
                createElement(VideoMediaStack, {
                    items: makeItems((id) => removed.push(id)),
                    canAddImage: true,
                    onAddImage: () => {
                        addCalls += 1;
                    },
                }),
            ),
        );
    });

    const anchor = host.querySelector<HTMLDivElement>(".swb-stack-anchor")!;
    expect(anchor).toBeTruthy();
    expect(anchor.getAttribute("data-expanded")).toBe("false");
    expect(host.querySelector(".swb-stack-count")?.textContent?.trim()).toBe("4");

    // 折叠态点击右下角圆形 + 按钮触发上传
    const addCircle = host.querySelector<HTMLButtonElement>(".swb-stack-add-circle")!;
    expect(addCircle).toBeTruthy();
    await act(async () => {
        addCircle.click();
    });
    expect(addCalls).toBe(1);

    // 悬浮展开为扇形并出现尾部 + 卡片槽
    await act(async () => {
        anchor.dispatchEvent(new dom.MouseEvent("mouseover", { bubbles: true }));
    });
    expect(anchor.getAttribute("data-expanded")).toBe("true");
    expect(host.querySelectorAll(".swb-stack-card").length).toBe(4);
    const addTile = host.querySelector<HTMLButtonElement>(".swb-stack-add-tile");
    expect(addTile).toBeTruthy();

    // 悬浮单张卡片后在 document.body 渲染大图预览浮层
    const cards = [...host.querySelectorAll<HTMLDivElement>(".swb-stack-card")];
    await act(async () => {
        cards[1].dispatchEvent(new dom.MouseEvent("mouseover", { bubbles: true }));
    });
    const preview = document.body.querySelector(".swb-stack-hover-preview");
    expect(preview).toBeTruthy();
    expect(preview?.textContent).toContain("毛绒公仔商品图-2.jpg");
    expect(preview?.querySelector("img")?.getAttribute("src")).toBe("https://cdn.example.com/product-2-full.jpg");

    // 点击卡片右上角删除按钮触发 onRemove 且不打开放大弹窗
    const removeBtn = cards[1].querySelector<HTMLButtonElement>(".swb-stack-remove")!;
    expect(removeBtn).toBeTruthy();
    await act(async () => {
        removeBtn.click();
    });
    expect(removed).toEqual(["img-2"]);
    expect(Boolean(document.body.querySelector(".swb-lightbox-backdrop"))).toBe(false);

    // 点击图片卡片打开 Lightbox 放大弹窗，支持左右切换与 Escape 关闭
    const firstTrigger = cards[0].querySelector<HTMLButtonElement>(".swb-stack-card-trigger")!;
    await act(async () => {
        firstTrigger.click();
    });
    const dialog = document.body.querySelector('[role="dialog"]');
    expect(Boolean(dialog)).toBe(true);
    expect(dialog?.textContent).toContain("商品1");
    expect(dialog?.querySelector(".swb-lightbox-image")?.getAttribute("src")).toBe("https://cdn.example.com/product-1-full.jpg");

    const nextBtn = dialog?.querySelector<HTMLButtonElement>(".swb-lightbox-nav.is-next")!;
    await act(async () => {
        nextBtn.click();
    });
    expect(document.body.querySelector(".swb-lightbox-image")?.getAttribute("src")).toBe("https://cdn.example.com/product-2-full.jpg");

    await act(async () => {
        document.dispatchEvent(new dom.KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
    });
    for (let i = 0; i < 20 && document.body.querySelector('[role="dialog"]'); i += 1) {
        await act(async () => {
            await new Promise((resolve) => setTimeout(resolve, 35));
        });
    }
    const afterEsc = document.body.querySelector('[role="dialog"]');
    expect(Boolean(afterEsc)).toBe(false);
});

test("展开态尾部 + 卡片触发添加图片回调", async () => {
    let addCalls = 0;
    await act(async () => {
        root.render(
            createElement(
                MotionConfig,
                { reducedMotion: "always" },
                createElement(VideoMediaStack, {
                    items: makeItems(() => {}),
                    canAddImage: true,
                    onAddImage: () => {
                        addCalls += 1;
                    },
                }),
            ),
        );
    });

    const anchor = host.querySelector<HTMLDivElement>(".swb-stack-anchor")!;
    await act(async () => {
        anchor.dispatchEvent(new dom.MouseEvent("mouseover", { bubbles: true }));
    });
    const addTile = host.querySelector<HTMLButtonElement>(".swb-stack-add-tile")!;
    await act(async () => {
        addTile.click();
    });
    expect(addCalls).toBe(1);
});
