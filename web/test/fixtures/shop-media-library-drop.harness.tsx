import { afterEach, expect, mock, test } from "bun:test";
import { Window } from "happy-dom";

const dom = new Window({ url: "https://shop.example.test/shop/script" });
for (const [key, value] of Object.entries({
    window: dom,
    document: dom.document,
    navigator: dom.navigator,
    HTMLElement: dom.HTMLElement,
    Element: dom.Element,
    Node: dom.Node,
    Event: dom.Event,
    File: dom.File,
    requestAnimationFrame: (cb: FrameRequestCallback) => setTimeout(() => cb(Date.now()), 0),
    cancelAnimationFrame: (id: number) => clearTimeout(id),
    IS_REACT_ACT_ENVIRONMENT: true,
})) {
    Object.defineProperty(globalThis, key, { configurable: true, writable: true, value });
}

const { act, createElement } = await import("react");
const { createRoot } = await import("react-dom/client");

const msgWarning = mock();
const msgError = mock();
const msgInfo = mock();

mock.module("antd", () => ({ App: { useApp: () => ({ message: { warning: msgWarning, error: msgError, info: msgInfo } }) } }));
mock.module("@tanstack/react-query", () => ({
    useQuery: () => ({ data: { assets: [] }, isLoading: false }),
}));
const motionElement =
    (tag: string) =>
    ({ initial, animate, exit, transition, layout, layoutId, ...props }: any) =>
        createElement(tag, props);
mock.module("motion/react", () => ({
    AnimatePresence: ({ children }: any) => children,
    useReducedMotion: () => true,
    motion: { div: motionElement("div"), button: motionElement("button"), video: motionElement("video"), i: motionElement("i") },
}));
mock.module("../../src/services/api/resources", () => ({
    resourceFileUrl: (id: string) => `/api/resources/${id}/file`,
    resourceIdFromStorageKey: () => "",
}));
mock.module("../../src/services/user-data-sync", () => ({
    loadAssetLibraryPage: async () => ({ assets: [] }),
}));
mock.module("../../src/pages/ecommerce/video/voice-presets", () => ({
    VOICE_PRESETS: [],
    voicePresetFile: async () => new File([], "preset.wav", { type: "audio/wav" }),
    voicePresetUrl: () => "",
}));
mock.module("../../src/pages/shop/shop-context", () => ({ useShopScope: () => "" }));
mock.module("../../src/pages/shop/shop-edits", () => ({
    favoriteWithNotice: async () => undefined,
    useShopFavorites: () => new Set<string>(),
}));

const { ShopMediaLibrary, filterMediaLibraryFiles } = await import("../../src/pages/shop/shop-media-library");

let root: ReturnType<typeof createRoot> | undefined;
let host: HTMLDivElement | undefined;

afterEach(async () => {
    if (root) await act(async () => root!.unmount());
    root = undefined;
    host?.remove();
    host = undefined;
    msgWarning.mockClear();
    msgError.mockClear();
    msgInfo.mockClear();
});

function createDragEvent(type: string, files: File[]) {
    const ev = new dom.Event(type, { bubbles: true, cancelable: true }) as any;
    ev.dataTransfer = {
        types: files.length > 0 ? ["Files"] : ["Files"],
        files,
        dropEffect: "none",
    };
    return ev;
}

async function renderLibrary(kind: "video" | "audio", onUpload: (files: File[]) => Promise<void> | void, onClose: () => void, max = 1) {
    host = document.createElement("div");
    document.body.appendChild(host);
    root = createRoot(host);
    await act(async () => {
        root!.render(createElement(ShopMediaLibrary, { kind, open: true, max, onClose, onPick: () => undefined, onUpload }));
    });
}

test("filterMediaLibraryFiles 兼容 Windows 无 MIME 的 MOV/MP4 与音频扩展名", () => {
    const mp4 = new File(["a"], "demo.mp4", { type: "video/mp4" });
    const movNoMime = new File(["b"], "clip.MOV", { type: "" });
    const png = new File(["c"], "pic.png", { type: "image/png" });
    const wavNoMime = new File(["d"], "voice.wav", { type: "" });

    expect(filterMediaLibraryFiles("video", [mp4, movNoMime, png])).toEqual([mp4, movNoMime]);
    expect(filterMediaLibraryFiles("audio", [wavNoMime, mp4, png])).toEqual([wavNoMime]);
});

test("拖入 MP4 到 .sml-upload 调用 onUpload 并关闭弹窗", async () => {
    const uploaded: File[][] = [];
    const onClose = mock();
    await renderLibrary("video", (files) => void uploaded.push(files), onClose);

    const uploadBtn = document.body.querySelector(".sml-upload") as HTMLButtonElement;
    const dialog = document.body.querySelector(".sml") as HTMLDivElement;
    expect(uploadBtn).toBeTruthy();

    const mp4 = new File(["video"], "ref.mp4", { type: "video/mp4" });
    await act(async () => {
        uploadBtn.dispatchEvent(createDragEvent("dragenter", [mp4]));
    });
    expect(dialog.getAttribute("data-dragging")).toBe("true");
    expect(uploadBtn.getAttribute("data-dragging")).toBe("true");
    expect(uploadBtn.textContent).toContain("松开即可上传");

    await act(async () => {
        uploadBtn.dispatchEvent(createDragEvent("drop", [mp4]));
    });
    expect(dialog.getAttribute("data-dragging")).toBeNull();
    expect(uploaded.length).toBe(1);
    expect(uploaded[0][0].name).toBe("ref.mp4");
    expect(onClose).toHaveBeenCalledTimes(1);
});

test("拖入无 MIME 的 MOV 到 .sml 弹窗主体也能上传", async () => {
    const uploaded: File[][] = [];
    const onClose = mock();
    await renderLibrary("video", (files) => void uploaded.push(files), onClose);

    const dialog = document.body.querySelector(".sml") as HTMLDivElement;
    const mov = new File(["mov"], "iphone.mov", { type: "" });
    await act(async () => {
        dialog.dispatchEvent(createDragEvent("dragenter", [mov]));
        dialog.dispatchEvent(createDragEvent("dragover", [mov]));
    });
    expect(dialog.getAttribute("data-dragging")).toBe("true");
    await act(async () => {
        dialog.dispatchEvent(createDragEvent("drop", [mov]));
    });
    expect(uploaded.length).toBe(1);
    expect(uploaded[0][0].name).toBe("iphone.mov");
    expect(onClose).toHaveBeenCalledTimes(1);
});

test("dragLeave 后清除高亮状态", async () => {
    await renderLibrary("video", () => undefined, () => undefined);
    const dialog = document.body.querySelector(".sml") as HTMLDivElement;
    const mp4 = new File(["video"], "a.mp4", { type: "video/mp4" });
    await act(async () => {
        dialog.dispatchEvent(createDragEvent("dragenter", [mp4]));
    });
    expect(dialog.getAttribute("data-dragging")).toBe("true");
    await act(async () => {
        dialog.dispatchEvent(createDragEvent("dragleave", [mp4]));
    });
    expect(dialog.getAttribute("data-dragging")).toBeNull();
});

test("向视频素材库拖入 PNG 会提示警告且不调用 onUpload、不关闭弹窗", async () => {
    const uploaded: File[][] = [];
    const onClose = mock();
    await renderLibrary("video", (files) => void uploaded.push(files), onClose);

    const dialog = document.body.querySelector(".sml") as HTMLDivElement;
    const png = new File(["img"], "bad.png", { type: "image/png" });
    await act(async () => {
        dialog.dispatchEvent(createDragEvent("drop", [png]));
    });
    expect(uploaded.length).toBe(0);
    expect(onClose).not.toHaveBeenCalled();
    expect(msgWarning).toHaveBeenCalledTimes(1);
});

test("向音频素材库拖入 WAV 调用 onUpload 并关闭弹窗", async () => {
    const uploaded: File[][] = [];
    const onClose = mock();
    await renderLibrary("audio", (files) => void uploaded.push(files), onClose);

    const dialog = document.body.querySelector(".sml") as HTMLDivElement;
    const wav = new File(["audio"], "sample.wav", { type: "audio/wav" });
    await act(async () => {
        dialog.dispatchEvent(createDragEvent("drop", [wav]));
    });
    expect(uploaded.length).toBe(1);
    expect(uploaded[0][0].name).toBe("sample.wav");
    expect(onClose).toHaveBeenCalledTimes(1);
});
