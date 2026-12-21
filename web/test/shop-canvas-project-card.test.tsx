import { afterEach, expect, spyOn, test } from "bun:test";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { MemoryRouter } from "react-router";
import { Window } from "happy-dom";
import localforage from "localforage";

import { setActiveUserScope } from "../src/lib/user-scope";
import { http } from "../src/services/api/request";
import { clearResourceAccessCache } from "../src/services/api/resources";
import { clearRemoteCanvasCoverCache } from "../src/pages/shop/shop-canvas-project-actions";
import { saveShopCanvasProjects } from "../src/pages/shop/shop-canvas-projects";
import { useCanvasStore, withCanvasStorePersistenceSuppressed } from "../src/stores/canvas/use-canvas-store";
import { useUserStore } from "../src/stores/use-user-store";

afterEach(() => {
    clearRemoteCanvasCoverCache();
    clearResourceAccessCache();
});

test("ShopCanvasHome 项目卡片：有图项目（含延迟水合、未标 unified、云端同步与克隆模版）展示图片封面，无图项目保持空白占位", async () => {
    const dom = new Window({ url: "https://commerce.example.com/shop/canvas" });
    Reflect.deleteProperty(dom.Element.prototype, "animate");
    const originals = new Map<string, PropertyDescriptor | undefined>();
    const keys = [
        "window",
        "document",
        "navigator",
        "localStorage",
        "HTMLElement",
        "SVGElement",
        "Element",
        "Node",
        "Event",
        "MouseEvent",
        "PointerEvent",
        "ResizeObserver",
        "IntersectionObserver",
        "getComputedStyle",
        "requestAnimationFrame",
        "cancelAnimationFrame",
        "IS_REACT_ACT_ENVIRONMENT",
    ];
    for (const key of keys) {
        originals.set(key, Object.getOwnPropertyDescriptor(globalThis, key));
        const value = key === "IS_REACT_ACT_ENVIRONMENT" ? true : key === "window" ? dom : Reflect.get(dom, key);
        Object.defineProperty(globalThis, key, {
            configurable: true,
            value: typeof value === "function" && (key.endsWith("AnimationFrame") || key === "getComputedStyle") ? value.bind(dom) : value,
        });
    }

    // 触发 IntersectionObserver 立即进入可视区
    Object.defineProperty(globalThis, "IntersectionObserver", {
        configurable: true,
        value: class {
            private cb: IntersectionObserverCallback;
            constructor(cb: IntersectionObserverCallback) {
                this.cb = cb;
            }
            observe(target: Element) {
                this.cb([{ isIntersecting: true, target } as IntersectionObserverEntry], this as unknown as IntersectionObserver);
            }
            disconnect() {}
            unobserve() {}
            takeRecords() {
                return [];
            }
        },
    });

    const readSpy = spyOn(localforage, "getItem").mockImplementation(async () => null);
    const writeSpy = spyOn(localforage, "setItem").mockImplementation(async (_k, v) => v);
    const getSpy = spyOn(http, "get");
    const postSpy = spyOn(http, "post");

    const prevUser = useUserStore.getState().user;
    const prevCanvasState = {
        hydrated: useCanvasStore.getState().hydrated,
        projects: useCanvasStore.getState().projects,
        drafts: useCanvasStore.getState().drafts,
    };

    const ridLocal = "11111111111111111111111111111111";
    const ridCloud = "22222222222222222222222222222222";
    const templateImgUrl = "/api/public/canvas-templates/tpl-1/resources/33333333333333333333333333333333/file";

    try {
        const userId = "shop-cover-user";
        setActiveUserScope(userId);
        useUserStore.setState({ user: { id: userId, email: "u@example.com", username: "u", displayName: "U", role: "user" } as never });

        // 模拟首屏时 useCanvasStore 尚未完成 IndexedDB 水合
        withCanvasStorePersistenceSuppressed(() => {
            useCanvasStore.setState({ hydrated: false, projects: [], drafts: {} });
        });

        saveShopCanvasProjects(userId, [
            // 1. 旧记录未标记 unified，但实际在 useCanvasStore 中含有图片
            { id: "proj-local", name: "护肤品 · 石台质感", updatedAt: "2026-12-14T10:00:00.000Z" },
            // 2. 本机 IndexedDB 未缓存该画布，从云端 /canvas-projects/:id 读取节点图片
            { id: "proj-cloud", name: "111", updatedAt: "2026-12-12T10:00:00.000Z", unified: true },
            // 3. 克隆公开模版项目（仅有公开模版图片 URL，无私有 storageKey）
            { id: "proj-tpl", name: "克隆模版项目", updatedAt: "2026-12-12T09:00:00.000Z", unified: true },
            // 4. 空白项目（无任何图片，应保持图1空白节点图标展示）
            { id: "proj-empty", name: "11", updatedAt: "2026-12-12T08:00:00.000Z", unified: true },
        ]);

        getSpy.mockImplementation(async (url: string) => {
            if (url === "/public/canvas-templates") {
                return { items: [], total: 0, page: 1, pageSize: 60 } as never;
            }
            if (url === "/canvas-projects/proj-cloud") {
                return {
                    project: {
                        id: "proj-cloud",
                        title: "111",
                        revision: 2,
                        createdAt: "2026-12-12T09:00:00.000Z",
                        updatedAt: "2026-12-12T10:00:00.000Z",
                        nodes: [
                            {
                                id: "cloud-img-1",
                                type: "image",
                                title: "商品图",
                                position: { x: 0, y: 0 },
                                width: 320,
                                height: 320,
                                metadata: { storageKey: `resource:${ridCloud}`, content: `/api/resources/${ridCloud}/file` },
                            },
                        ],
                        connections: [],
                        chatSessions: [],
                        activeChatId: null,
                        backgroundMode: "dots",
                        showImageInfo: false,
                        viewport: { x: 0, y: 0, k: 1 },
                        previsScenes: [],
                    },
                } as never;
            }
            throw Object.assign(new Error("not found"), { status: 404 });
        });

        postSpy.mockImplementation(async (url: string, body?: unknown) => {
            if (url === "/resources/access" && Array.isArray(body)) {
                return {
                    items: body.map((item: { resourceId: string; variant: string }) => ({
                        resourceId: item.resourceId,
                        access: {
                            resourceId: item.resourceId,
                            requestedVariant: item.variant,
                            actualVariant: item.variant,
                            url: `https://cdn.example.com/${item.resourceId}-${item.variant}.webp`,
                            delivery: "cdn",
                            issuedAt: new Date().toISOString(),
                            refreshAt: new Date(Date.now() + 600_000).toISOString(),
                            revision: "r1",
                        },
                    })),
                } as never;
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

        // 模拟 useCanvasStore 完成异步水合
        await act(async () => {
            withCanvasStorePersistenceSuppressed(() => {
                useCanvasStore.setState({
                    hydrated: true,
                    projects: [
                        {
                            id: "proj-local",
                            title: "护肤品 · 石台质感",
                            revision: 1,
                            createdAt: "2026-12-14T09:00:00.000Z",
                            updatedAt: "2026-12-14T10:00:00.000Z",
                            nodes: [
                                {
                                    id: "local-img-1",
                                    type: "image",
                                    title: "生成主图",
                                    position: { x: 0, y: 0 },
                                    width: 400,
                                    height: 400,
                                    metadata: { storageKey: `resource:${ridLocal}`, producedModel: "seedream-4.0" },
                                },
                            ],
                            connections: [],
                            chatSessions: [],
                            activeChatId: null,
                            backgroundMode: "dots",
                            showImageInfo: false,
                            viewport: { x: 0, y: 0, k: 1 },
                            previsScenes: [],
                        },
                        {
                            id: "proj-tpl",
                            title: "克隆模版项目",
                            revision: 1,
                            createdAt: "2026-12-12T09:00:00.000Z",
                            updatedAt: "2026-12-12T09:00:00.000Z",
                            nodes: [
                                {
                                    id: "tpl-img-1",
                                    type: "image",
                                    title: "模版图",
                                    position: { x: 0, y: 0 },
                                    width: 400,
                                    height: 400,
                                    metadata: { content: templateImgUrl },
                                },
                            ],
                            connections: [],
                            chatSessions: [],
                            activeChatId: null,
                            backgroundMode: "dots",
                            showImageInfo: false,
                            viewport: { x: 0, y: 0, k: 1 },
                            previsScenes: [],
                        },
                        {
                            id: "proj-empty",
                            title: "11",
                            revision: 1,
                            createdAt: "2026-12-12T08:00:00.000Z",
                            updatedAt: "2026-12-12T08:00:00.000Z",
                            nodes: [
                                {
                                    id: "empty-placeholder",
                                    type: "image",
                                    title: "图片",
                                    position: { x: 0, y: 0 },
                                    width: 400,
                                    height: 400,
                                    metadata: { content: "", status: "idle", prompt: "未生成" },
                                },
                            ],
                            connections: [],
                            chatSessions: [],
                            activeChatId: null,
                            backgroundMode: "dots",
                            showImageInfo: false,
                            viewport: { x: 0, y: 0, k: 1 },
                            previsScenes: [],
                        },
                    ],
                });
            });
        });

        await act(async () => {
            await new Promise((resolve) => setTimeout(resolve, 60));
        });

        const localCard = host.querySelector('article[aria-label="护肤品 · 石台质感 项目"]')!;
        const cloudCard = host.querySelector('article[aria-label="111 项目"]')!;
        const tplCard = host.querySelector('article[aria-label="克隆模版项目 项目"]')!;
        const emptyCard = host.querySelector('article[aria-label="11 项目"]')!;

        expect(localCard.querySelector(".sp-canvas-project-preview img")?.getAttribute("src")).toBe(
            `https://cdn.example.com/${ridLocal}-thumbnail.webp`,
        );
        expect(localCard.querySelector(".sp-project-image-count")?.textContent).toContain("1");

        expect(cloudCard.querySelector(".sp-canvas-project-preview img")?.getAttribute("src")).toBe(
            `https://cdn.example.com/${ridCloud}-thumbnail.webp`,
        );
        expect(cloudCard.querySelector(".sp-project-image-count")?.textContent).toContain("1");

        expect(tplCard.querySelector(".sp-canvas-project-preview img")?.getAttribute("src")).toBe(templateImgUrl);
        expect(tplCard.querySelector(".sp-project-image-count")?.textContent).toContain("1");

        // 无图片项目：不渲染 img，也不显示图片数角标，保持图1原空白节点图标占位
        expect(emptyCard.querySelector(".sp-canvas-project-preview img")).toBeNull();
        expect(emptyCard.querySelector(".sp-project-image-count")).toBeNull();
        expect(emptyCard.querySelector(".sp-canvas-project-preview > svg")).not.toBeNull();

        await act(async () => root.unmount());
        host.remove();
    } finally {
        useUserStore.setState({ user: prevUser });
        withCanvasStorePersistenceSuppressed(() => {
            useCanvasStore.setState(prevCanvasState);
        });
        setActiveUserScope("guest");
        readSpy.mockRestore();
        writeSpy.mockRestore();
        getSpy.mockRestore();
        postSpy.mockRestore();
        await dom.happyDOM.abort();
        for (const [key, descriptor] of originals) {
            if (descriptor) Object.defineProperty(globalThis, key, descriptor);
            else Reflect.deleteProperty(globalThis, key);
        }
    }
});
