import { expect, spyOn, test } from "bun:test";
import { Window } from "happy-dom";
import localforage from "localforage";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { renderToStaticMarkup } from "react-dom/server";
import { MemoryRouter } from "react-router";
import { ModelPicker } from "../src/components/model-picker";
import type { WorkbenchComposerParts, WorkbenchVideoControls } from "../src/pages/workbench/image-workbench-page";
import { http } from "../src/services/api/request";
import { createModelChannel, defaultConfig, normalizeConfigSnapshot } from "../src/stores/use-config-store";

function videoConfigFixture() {
    const channel = createModelChannel({
        id: "wan",
        name: "Wan",
        scope: "system",
        models: ["wan3.0"],
        modelCosts: [
            {
                model: "wan3.0",
                displayName: "wan3.0",
                capability: "video",
                pricePolicy: "channel",
                billingMode: "per_second",
                unitPriceMicrocredits: 600_000,
            },
        ],
    });
    return normalizeConfigSnapshot({
        config: {
            ...defaultConfig,
            channels: [channel],
            model: "wan::wan3.0",
            videoModel: "wan::wan3.0",
        },
    }).config;
}

test("ModelPicker inline 模式直接加载候选模型组，不误报暂无支持当前输入的视频模型", () => {
    const config = videoConfigFixture();
    const markup = renderToStaticMarkup(<ModelPicker config={config} value={config.videoModel} capability="video" inline variant="creation" onChange={() => {}} placeholder="选择视频模型" />);
    expect(markup).toContain("wan3.0");
    expect(markup).not.toContain("暂无支持当前输入的视频模型");
});

test("电商首页移除折叠案例胶囊与案例中心按钮，默认直接展示图片/视频/画布并配备动态主标题", async () => {
    const [homeSource, homeCss] = await Promise.all([
        Bun.file(new URL("../src/pages/shop/shop-home.tsx", import.meta.url)).text(),
        Bun.file(new URL("../src/pages/shop/shop-home.css", import.meta.url)).text(),
    ]);
    expect(homeSource).not.toContain("看看大家做的案例");
    expect(homeSource).not.toContain("sh-case-pill");
    expect(homeSource).not.toContain("sh-case-center");
    expect(homeSource).not.toContain("view=cases");
    expect(homeSource).toContain('aria-label="案例类型"');
    expect(homeSource).toContain('["image", "图片"]');
    expect(homeSource).toContain('["video", "视频"]');
    expect(homeSource).toContain('["canvas", "画布"]');
    expect(homeSource).toContain("HERO_PHRASES");
    expect(homeSource).toContain("sh-hero-halo");
    expect(homeSource).toContain("sh-brand-mark");
    expect(homeSource).toContain("sh-phrase-char");
    expect(homeCss).toContain("@keyframes sh-halo-breathe");
    expect(homeCss).toContain("@keyframes sh-brand-sheen");
});

test("电商视频创作工具栏同步创作页双栏悬浮模型选择器与圆润电商规格/条数面板", async () => {
    const [videoGenSource, videoGenCss, workbenchSource] = await Promise.all([
        Bun.file(new URL("../src/pages/shop/shop-video-generation.tsx", import.meta.url)).text(),
        Bun.file(new URL("../src/pages/shop/shop-video-generation.css", import.meta.url)).text(),
        Bun.file(new URL("../src/pages/workbench/image-workbench-page.tsx", import.meta.url)).text(),
    ]);
    expect(videoGenSource).not.toContain('modelPickerPresentation="inline"');
    expect(videoGenSource).toContain("videoControls.toolbarModelPicker");
    expect(videoGenSource).toContain("VideoSpecPanel");
    expect(videoGenSource).toContain("VideoCountPanel");
    expect(videoGenSource).toContain("DurationSelect");
    expect(videoGenSource).toContain("DurationSlider");
    expect(workbenchSource).toContain('popoverClassName="svg-model-picker-popover"');
    expect(workbenchSource).toContain('placement="topLeft"');
    expect(workbenchSource).toContain("workspaceSurface");
    expect(videoGenCss).toContain("border-radius: 22px");
    expect(videoGenCss).toContain(".svg-duration-slider");
    expect(videoGenCss).toContain(".svg-slider-bubble");
    expect(videoGenCss).toContain(".svg-duration-menu");
    expect(videoGenCss).toContain(".svg-pill-seg");
    expect(videoGenCss).toContain(".svg-ratio-card");
    expect(videoGenCss).toContain(".svg-toggle-card");
    expect(videoGenCss).toContain(".svg-stepper");
});

test("圆润视频规格浮层与条数浮层支持画幅、胶囊时长下拉、清晰度、音频开关与条数交互", async () => {
    const dom = new Window({ url: "https://commerce.example.com/shop/image?media=video" });
    Reflect.deleteProperty(dom.Element.prototype, "animate");
    const originals = new Map<string, PropertyDescriptor | undefined>();
    const keys = ["window", "document", "navigator", "HTMLElement", "HTMLInputElement", "SVGElement", "Element", "Node", "Event", "InputEvent", "MouseEvent", "PointerEvent", "ResizeObserver", "requestAnimationFrame", "cancelAnimationFrame", "IS_REACT_ACT_ENVIRONMENT"];
    for (const key of keys) {
        originals.set(key, Object.getOwnPropertyDescriptor(globalThis, key));
        const value = key === "IS_REACT_ACT_ENVIRONMENT" ? true : key === "window" ? dom : Reflect.get(dom, key);
        Object.defineProperty(globalThis, key, { configurable: true, value: typeof value === "function" && key.endsWith("AnimationFrame") ? value.bind(dom) : value });
    }

    try {
        let state = { ratio: "16:9", seconds: "30", resolution: "1080", audio: true, count: 1 };
        const durationOptions = Array.from({ length: 10 }, (_, index) => {
            const sec = String((index + 1) * 3);
            return { value: sec, label: `${sec} 秒` };
        });
        const { ShopCreationDock, ShopCreationPortal } = await import("../src/pages/shop/shop-creation-dock");
        const { ShopDropdown } = await import("../src/pages/shop/shop-dropdown");
        const { ShopVideoGeneration, VideoSpecPanel, VideoCountPanel, buildDurationMilestones } = await import("../src/pages/shop/shop-video-generation");
        expect(typeof ShopVideoGeneration).toBe("function");

        const wanMilestones = buildDurationMilestones(Array.from({ length: 29 }, (_, idx) => ({ value: String(idx + 2), label: `${idx + 2} 秒` })));
        expect(wanMilestones.map((item) => item.shortLabel)).toEqual(["2s", "10s", "15s", "20s", "25s", "30s"]);
        const seedanceMilestones = buildDurationMilestones(Array.from({ length: 12 }, (_, idx) => ({ value: String(idx + 4), label: `${idx + 4} 秒` })));
        expect(seedanceMilestones.map((item) => item.shortLabel)).toEqual(["4s", "6s", "8s", "10s", "12s", "15s"]);

        const host = document.createElement("div");
        document.body.append(host);
        const root = createRoot(host);
        const React = await import("react");

        function Harness() {
            const [, rerender] = React.useState(0);
            const controls: WorkbenchVideoControls = {
                hasModels: true,
                selectedModel: "wan::wan3.0",
                toolbarModelPicker: <button type="button" className="creation-model-picker sp-model-picker svg-model-picker">wan3.0</button>,
                notice: null,
                durationSupported: true,
                seconds: state.seconds,
                durationOptions,
                onSecondsChange: (seconds) => {
                    state = { ...state, seconds };
                    rerender((n) => n + 1);
                },
                ratios: [
                    { value: "16:9", label: "16:9", caption: "详情横屏", ratio: 16 / 9 },
                    { value: "9:16", label: "9:16", caption: "竖屏短视频", ratio: 9 / 16 },
                ],
                ratio: state.ratio,
                onRatioChange: (ratio) => {
                    state = { ...state, ratio };
                    rerender((n) => n + 1);
                },
                resolutions: [
                    { value: "720", label: "720P" },
                    { value: "1080", label: "1080P" },
                ],
                resolution: state.resolution,
                onResolutionChange: (resolution) => {
                    state = { ...state, resolution };
                    rerender((n) => n + 1);
                },
                audioSupported: true,
                audioChecked: state.audio,
                onAudioChange: (audio) => {
                    state = { ...state, audio };
                    rerender((n) => n + 1);
                },
                watermarkSupported: false,
                watermarkChecked: false,
                onWatermarkChange: () => {},
                count: state.count,
                maxCount: 8,
                countHint: "最多 8 条",
                onCountChange: (count) => {
                    state = { ...state, count };
                    rerender((n) => n + 1);
                },
            };
            const parts: WorkbenchComposerParts = {
                inputs: <div>inputs</div>,
                settings: <div>legacy</div>,
                footer: <div>footer</div>,
                modelLabel: "wan3.0",
                specLabel: `${state.seconds} 秒 · ${state.ratio} · ${state.resolution}P`,
                videoControls: controls,
                onPaste: () => {},
                onSubmit: () => {},
            };
            return (
                <ShopCreationDock mode="video">
                    <ShopCreationPortal>
                        <div className="svg-controls">
                            {parts.videoControls?.toolbarModelPicker}
                            <ShopDropdown placement="top" width={344} ariaLabel="视频规格参数" label={parts.specLabel}>
                                {() => <VideoSpecPanel controls={controls} />}
                            </ShopDropdown>
                            <ShopDropdown placement="top" width={224} ariaLabel="设置生成条数" label={`${controls.count} 条`}>
                                {() => <VideoCountPanel controls={controls} />}
                            </ShopDropdown>
                        </div>
                    </ShopCreationPortal>
                </ShopCreationDock>
            );
        }
        await act(async () =>
            root.render(
                <MemoryRouter initialEntries={["/shop/image?media=video"]}>
                    <Harness />
                </MemoryRouter>,
            ),
        );

        expect(host.querySelector(".svg-model-picker")?.textContent).toBe("wan3.0");
        await act(async () => host.querySelector<HTMLButtonElement>('button[aria-label="视频规格参数"]')!.click());
        expect(document.querySelector(".svg-spec-panel")).not.toBeNull();

        // 切换画幅 16:9 -> 9:16
        const ratioCards = [...document.querySelectorAll<HTMLButtonElement>(".svg-ratio-card")];
        expect(ratioCards.length).toBe(2);
        await act(async () => ratioCards[1].click());
        expect(state.ratio).toBe("9:16");

        // 时长胶囊下方默认展示小云雀风格滑块，支持点击刻度快捷切秒与拖动连续选秒
        const trigger = document.querySelector<HTMLButtonElement>(".svg-duration-trigger")!;
        const sliderCard = document.querySelector<HTMLDivElement>(".svg-duration-slider")!;
        expect(sliderCard).not.toBeNull();
        expect(trigger.nextElementSibling).toBe(sliderCard);

        const sliderInput = sliderCard.querySelector<HTMLInputElement>(".svg-slider-input")!;
        expect(sliderInput.value).toBe("9");
        expect(sliderInput.getAttribute("aria-valuetext")).toBe("30 秒");

        const mark9s = [...sliderCard.querySelectorAll<HTMLButtonElement>(".svg-slider-mark")].find((btn) => btn.textContent === "9s");
        expect(mark9s).not.toBeUndefined();
        await act(async () => mark9s!.click());
        expect(state.seconds).toBe("9");
        expect(trigger.textContent).toContain("9 秒");

        await act(async () => {
            const previousValue = sliderInput.value;
            sliderInput.value = "6";
            (sliderInput as HTMLInputElement & { _valueTracker?: { setValue: (v: string) => void } })._valueTracker?.setValue(previousValue);
            sliderInput.dispatchEvent(new dom.Event("input", { bubbles: true }));
            sliderInput.dispatchEvent(new dom.Event("change", { bubbles: true }));
        });
        expect(state.seconds).toBe("21");
        expect(trigger.textContent).toContain("21 秒");

        // 打开圆润胶囊时长下拉，选择 15 秒，滑块同步定位
        await act(async () => trigger.click());
        const duration15 = [...document.querySelectorAll<HTMLButtonElement>(".svg-duration-menu button")].find((btn) => btn.textContent?.includes("15 秒"));
        expect(duration15).not.toBeUndefined();
        await act(async () => duration15!.click());
        expect(state.seconds).toBe("15");
        expect(sliderInput.value).toBe("4");

        // 切换清晰度 1080P -> 720P
        const res720 = [...document.querySelectorAll<HTMLButtonElement>('[aria-label="清晰度"] button')].find((btn) => btn.textContent === "720P");
        expect(res720).not.toBeUndefined();
        await act(async () => res720!.click());
        expect(state.resolution).toBe("720");

        // 切换生成音频开关
        await act(async () => document.querySelector<HTMLButtonElement>(".svg-toggle-card")!.click());
        expect(state.audio).toBe(false);

        // 打开条数浮层，点击 + 与快捷 4 条
        await act(async () => host.querySelector<HTMLButtonElement>('button[aria-label="设置生成条数"]')!.click());
        await act(async () => document.querySelector<HTMLButtonElement>('button[aria-label="增加数量"]')!.click());
        expect(state.count).toBe(2);
        const quick4 = [...document.querySelectorAll<HTMLButtonElement>(".svg-count-quick button")].find((btn) => btn.textContent === "4");
        await act(async () => quick4!.click());
        expect(state.count).toBe(4);

        await act(async () => root.unmount());
        host.remove();
    } finally {
        for (const [key, descriptor] of originals) {
            if (descriptor) Object.defineProperty(globalThis, key, descriptor);
            else Reflect.deleteProperty(globalThis, key);
        }
        await dom.happyDOM.abort();
    }
});

test("电商画布首页仅保留单个内置精品模版，消除封面两侧黑边并限定卡片作用域", async () => {
    const [{ SYSTEM_WORKFLOWS }, canvasHomeSource, canvasHomeCss] = await Promise.all([
        import("../src/pages/shop/shop-canvas-workflows"),
        Bun.file(new URL("../src/pages/shop/shop-canvas-home.tsx", import.meta.url)).text(),
        Bun.file(new URL("../src/pages/shop/shop-canvas-home.css", import.meta.url)).text(),
    ]);
    expect(SYSTEM_WORKFLOWS).toHaveLength(1);
    expect(SYSTEM_WORKFLOWS[0]?.id).toBe("image-skincare-stone");
    expect(SYSTEM_WORKFLOWS[0]?.name).toBe("护肤品 · 石台质感");
    expect(canvasHomeSource).toContain("sp-canvas-project-wrap sp-canvas-create-card");
    expect(canvasHomeSource).toContain("listPublicCanvasTemplates");
    expect(canvasHomeSource).toContain("cloneUploadedTemplate");
    expect(canvasHomeCss).not.toContain("object-fit: contain");
    expect(canvasHomeCss).toContain(".sp-canvas-home .sp-workflow-card");
    expect(canvasHomeCss).toContain("border-radius: 22px");
});

test("ShopCanvasHome 默认仅展示 1 个内置模版，过滤旧测试记录并自动展示后续新上传过审模版", async () => {
    const dom = new Window({ url: "https://commerce.example.com/shop/canvas" });
    Reflect.deleteProperty(dom.Element.prototype, "animate");
    const originals = new Map<string, PropertyDescriptor | undefined>();
    const keys = ["window", "document", "navigator", "localStorage", "HTMLElement", "SVGElement", "Element", "Node", "Event", "MouseEvent", "PointerEvent", "ResizeObserver", "IntersectionObserver", "requestAnimationFrame", "cancelAnimationFrame", "IS_REACT_ACT_ENVIRONMENT"];
    for (const key of keys) {
        originals.set(key, Object.getOwnPropertyDescriptor(globalThis, key));
        const value = key === "IS_REACT_ACT_ENVIRONMENT" ? true : key === "window" ? dom : Reflect.get(dom, key);
        Object.defineProperty(globalThis, key, { configurable: true, value: typeof value === "function" && key.endsWith("AnimationFrame") ? value.bind(dom) : value });
    }
    const readSpy = spyOn(localforage, "getItem").mockImplementation(async () => null);
    const getSpy = spyOn(http, "get");

    try {
        let remoteItems: Array<Record<string, unknown>> = [
            { id: "e455f40228671ab12d31a667892d9a4b", title: "自由画布 7", category: "ecommerce", nodeCount: 1 },
            { id: "video-rep-1", title: "爆款视频复刻", category: "ecommerce", nodeCount: 0, ecommerce: { productName: "精华" } },
        ];
        getSpy.mockImplementation(async (url: string) => {
            if (url === "/public/canvas-templates") {
                return { items: remoteItems, total: remoteItems.length, page: 1, pageSize: 60 } as never;
            }
            return {} as never;
        });

        const { App } = await import("antd");
        const { default: ShopCanvasHome } = await import("../src/pages/shop/shop-canvas-home");
        const host = document.createElement("div");
        document.body.append(host);
        const root = createRoot(host);

        await act(async () =>
            root.render(
                <App>
                    <MemoryRouter initialEntries={["/shop/canvas"]}>
                        <ShopCanvasHome />
                    </MemoryRouter>
                </App>,
            ),
        );
        await act(async () => {
            await new Promise((resolve) => setTimeout(resolve, 25));
        });

        // 仅保留 1 个精选内置模版，旧测试记录与视频复刻条目均被过滤
        expect(host.querySelectorAll(".sp-workflow-card").length).toBe(1);
        expect(host.textContent).toContain("护肤品 · 石台质感");
        expect(host.textContent).not.toContain("自由画布 7");
        expect(host.querySelector(".sp-canvas-create-card")).not.toBeNull();

        // 切换网格 / 列表视图胶囊按钮
        await act(async () => host.querySelector<HTMLButtonElement>('button[aria-label="列表排列"]')!.click());
        expect(host.querySelector(".sp-canvas-projects.is-list")).not.toBeNull();

        // 模拟用户后期新上传并通过审核 1 个电商画布模版
        await act(async () => root.unmount());
        remoteItems = [
            ...remoteItems,
            {
                id: "uploaded-ecommerce-20261218",
                title: "美妆主图 · 极简光影",
                description: "新上传的专属电商模版",
                category: "ecommerce",
                coverUrl: "/commerce-workflows/images/skincare-stone.webp",
                nodeCount: 4,
            },
        ];
        const root2 = createRoot(host);
        await act(async () =>
            root2.render(
                <App>
                    <MemoryRouter initialEntries={["/shop/canvas"]}>
                        <ShopCanvasHome />
                    </MemoryRouter>
                </App>,
            ),
        );
        await act(async () => {
            await new Promise((resolve) => setTimeout(resolve, 25));
        });

        expect(host.querySelectorAll(".sp-workflow-card").length).toBe(2);
        expect(host.textContent).toContain("美妆主图 · 极简光影");
        expect(host.textContent).toContain("精选上传");

        await act(async () => root2.unmount());
        host.remove();
    } finally {
        readSpy.mockRestore();
        getSpy.mockRestore();
        await dom.happyDOM.abort();
        for (const [key, descriptor] of originals) {
            if (descriptor) Object.defineProperty(globalThis, key, descriptor);
            else Reflect.deleteProperty(globalThis, key);
        }
    }
});
