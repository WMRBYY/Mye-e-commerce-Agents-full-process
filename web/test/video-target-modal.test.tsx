import { afterEach, beforeEach, expect, spyOn, test } from "bun:test";
import { Window } from "happy-dom";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { http } from "../src/services/api/request";
import {
    buildTrackingCoverageSegments,
    matchesTargetTrackingRange,
    resolveLiveTargetFrame,
    targetFrameAt,
    type TargetTracking,
} from "../src/services/api/video-target-tracking";

let win: Window;
let host: HTMLDivElement;
let root: Root;

function setupDom() {
    win = new Window({ url: "https://meiyeai.cn/shop/video" });
    const g = globalThis as Record<string, unknown>;
    g.window = win;
    g.document = win.document;
    g.navigator = win.navigator;
    g.HTMLElement = win.HTMLElement;
    g.SVGElement = win.SVGElement;
    g.HTMLVideoElement = win.HTMLVideoElement;
    g.HTMLInputElement = win.HTMLInputElement;
    g.HTMLButtonElement = win.HTMLButtonElement;
    g.Element = win.Element;
    g.Node = win.Node;
    g.Text = win.Text;
    g.Comment = win.Comment;
    g.DocumentFragment = win.DocumentFragment;
    g.Event = win.Event;
    g.CustomEvent = win.CustomEvent;
    g.MouseEvent = win.MouseEvent;
    g.PointerEvent = win.PointerEvent || win.MouseEvent;
    g.DOMException = win.DOMException;
    g.getComputedStyle = win.getComputedStyle.bind(win);
    g.requestAnimationFrame = (cb: FrameRequestCallback) => setTimeout(() => cb(Date.now()), 0) as unknown as number;
    g.cancelAnimationFrame = (id: number) => clearTimeout(id as unknown as ReturnType<typeof setTimeout>);
    g.ResizeObserver = class {
        observe() {}
        unobserve() {}
        disconnect() {}
    };
    g.MutationObserver = win.MutationObserver;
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

beforeEach(() => {
    setupDom();
});

afterEach(async () => {
    await act(async () => {
        root?.unmount();
    });
    host?.remove();
});

const flush = async (ms = 25) => {
    await act(async () => {
        await new Promise((resolve) => setTimeout(resolve, ms));
    });
};

const samplePolygon = [
    [
        [0.2, 0.2],
        [0.5, 0.2],
        [0.5, 0.7],
        [0.2, 0.7],
    ],
];

const succeededTrack: TargetTracking = {
    id: "trk-1",
    resourceId: "res-1",
    kind: "person",
    status: "succeeded",
    progress: 100,
    fps: 25,
    startMs: 0,
    endMs: 200,
    prompts: [{ frameMs: 40, point: { x: 0.35, y: 0.45 } }],
    frames: [
        { frameMs: 0, polygons: samplePolygon, box: { x: 0.2, y: 0.2, w: 0.3, h: 0.5 } },
        { frameMs: 40, polygons: samplePolygon, box: { x: 0.21, y: 0.2, w: 0.3, h: 0.5 } },
        { frameMs: 80, polygons: samplePolygon, box: { x: 0.22, y: 0.2, w: 0.3, h: 0.5 } },
        { frameMs: 120, polygons: [] },
        { frameMs: 160, polygons: samplePolygon, box: { x: 0.24, y: 0.2, w: 0.3, h: 0.5 } },
    ],
};

test("targetFrameAt snaps to nearest frame, respects boundaries, and never stretches across gaps", () => {
    // Nearest-frame snap: 30ms is closer to 40ms than 0ms
    expect(targetFrameAt(succeededTrack, 30)?.frameMs).toBe(40);
    // Boundary tolerance at startMs and endMs
    expect(targetFrameAt(succeededTrack, -1)?.frameMs).toBe(0);
    expect(targetFrameAt(succeededTrack, 200)?.frameMs).toBe(160);
    expect(targetFrameAt(succeededTrack, -50)).toBeUndefined();
    expect(targetFrameAt(succeededTrack, 500)).toBeUndefined();
    // Missing box frame is returned accurately (never stretched from neighbor)
    expect(targetFrameAt(succeededTrack, 120)?.box).toBeUndefined();
    // Genuine gap (> 1 frame interval) returns undefined
    const gapped: TargetTracking = {
        ...succeededTrack,
        endMs: 1000,
        frames: [
            { frameMs: 0, polygons: samplePolygon, box: { x: 0.2, y: 0.2, w: 0.3, h: 0.5 } },
            { frameMs: 500, polygons: samplePolygon, box: { x: 0.3, y: 0.2, w: 0.3, h: 0.5 } },
        ],
    };
    expect(targetFrameAt(gapped, 250)).toBeUndefined();
    expect(targetFrameAt({ ...succeededTrack, status: "failed" }, 40)).toBeUndefined();
});

test("resolveLiveTargetFrame surfaces streamed keyframe previews while running and stays exact when succeeded", () => {
    const running: TargetTracking = {
        ...succeededTrack,
        status: "running",
        progress: 42,
        endMs: 5000,
        frames: [{ frameMs: 800, polygons: samplePolygon, box: { x: 0.25, y: 0.25, w: 0.28, h: 0.48 } }],
    };
    const live = resolveLiveTargetFrame(running, 100);
    expect(live.livePreview).toBe(true);
    expect(live.frame?.frameMs).toBe(800);

    const exact = resolveLiveTargetFrame(succeededTrack, 42);
    expect(exact.livePreview).toBe(false);
    expect(exact.frame?.frameMs).toBe(40);
});

test("buildTrackingCoverageSegments merges contiguous hit and miss frames cleanly", () => {
    const segs = buildTrackingCoverageSegments(succeededTrack, 0, 200);
    expect(segs.length).toBe(3);
    expect(segs[0].detected).toBe(true);
    expect(segs[1].detected).toBe(false);
    expect(segs[2].detected).toBe(true);
    expect(segs[0].startPct).toBeCloseTo(0, 1);
    expect(segs[2].startPct + segs[2].widthPct).toBeCloseTo(100, 1);
});

test("Figure 1 regression: AbortError is silent, real play error only shows inline playback banner without 未完成人物跟踪", async () => {
    const { VideoTargetModal } = await import("../src/pages/ecommerce/video/video-target-modal");
    const getSpy = spyOn(http, "get").mockImplementation(async (url: string) => {
        if (url.includes("/target-tracking/source/")) {
            return { width: 720, height: 1280, durationMs: 200, fps: 25, available: true };
        }
        return succeededTrack;
    });

    try {
        await act(async () => {
            root.render(
                <VideoTargetModal
                    open
                    kind="person"
                    src="https://media.meiyeai.cn/demo.mp4"
                    resourceId="res-1"
                    trim={null}
                    value={{
                        frameMs: 40,
                        boxes: [{ x: 0.2, y: 0.2, w: 0.3, h: 0.5 }],
                        trackingId: "trk-1",
                        resourceId: "res-1",
                        kind: "person",
                        startMs: 0,
                        endMs: 200,
                    }}
                    onCancel={() => {}}
                    onApply={() => {}}
                />,
            );
        });
        await flush(40);

        const bodyText = () => win.document.body.textContent || "";
        expect(bodyText()).toContain("全片跟踪已完成");
        expect(bodyText()).not.toContain("未完成人物跟踪");

        // Verify high-craft SVG overlay with aspect-aware viewBox
        const svg = win.document.body.querySelector("svg.vt-mask");
        expect(svg).not.toBeNull();
        expect(svg?.getAttribute("viewBox")).toBe("0 0 563 1000");
        expect(win.document.body.querySelector(".vt-contour-main")).not.toBeNull();
        expect(win.document.body.querySelector(".vt-target-box")).not.toBeNull();
        expect(win.document.body.querySelector(".vt-corner-bracket")).not.toBeNull();
        expect(win.document.body.querySelector(".vt-lock-hud")).not.toBeNull();

        const videoEl = win.document.body.querySelector("video") as unknown as HTMLVideoElement;
        expect(videoEl).not.toBeNull();

        // 1. AbortError from rapid seek/pause must be completely ignored
        const abortPlaySpy = spyOn(videoEl, "play").mockImplementation(() =>
            Promise.reject(new win.DOMException("The play() request was interrupted", "AbortError")),
        );
        const replayBtn = Array.from(win.document.body.querySelectorAll("button")).find((b) =>
            (b.textContent || "").includes("从头检查全片"),
        );
        expect(replayBtn).toBeDefined();
        await act(async () => {
            replayBtn?.click();
        });
        await flush(30);
        expect(win.document.body.querySelector(".vt-playback-banner")).toBeNull();
        expect(bodyText()).not.toContain("未完成人物跟踪");
        abortPlaySpy.mockRestore();

        // 2. Real playback error must ONLY show inline playback banner, NEVER tracking error card
        const realPlaySpy = spyOn(videoEl, "play").mockImplementation(() =>
            Promise.reject(new win.DOMException("No supported source", "NotSupportedError")),
        );
        await act(async () => {
            replayBtn?.click();
        });
        await flush(30);
        expect(win.document.body.querySelector(".vt-playback-banner")).not.toBeNull();
        expect(bodyText()).toContain("全片跟踪已完成");
        expect(bodyText()).not.toContain("未完成人物跟踪");
        expect(bodyText()).not.toContain("重试跟踪");

        // 3. Clearing playback banner on 'playing' event
        await act(async () => {
            videoEl.dispatchEvent(new win.Event("playing"));
        });
        await flush(15);
        expect(win.document.body.querySelector(".vt-playback-banner")).toBeNull();
        realPlaySpy.mockRestore();
    } finally {
        getSpy.mockRestore();
    }
});

test("running tracking shows scan beam, orbital running card, pipeline stages, and cancels cleanly", async () => {
    const { VideoTargetModal } = await import("../src/pages/ecommerce/video/video-target-modal");
    const getSpy = spyOn(http, "get").mockImplementation(async (url: string) => {
        if (url.includes("/target-tracking/source/")) {
            return { width: 720, height: 1280, durationMs: 2000, fps: 25, available: true };
        }
        return {
            id: "trk-run",
            resourceId: "res-1",
            kind: "person",
            status: "running",
            phase: "tracking",
            progress: 56,
            processedFrames: 28,
            totalFrames: 50,
            fps: 25,
            startMs: 0,
            endMs: 2000,
            prompts: [{ frameMs: 0, point: { x: 0.4, y: 0.5 } }],
            frames: [{ frameMs: 0, polygons: samplePolygon, box: { x: 0.2, y: 0.2, w: 0.3, h: 0.5 } }],
        };
    });
    const postSpy = spyOn(http, "post").mockImplementation(async () => ({
        id: "trk-run",
        resourceId: "res-1",
        kind: "person",
        status: "running",
        phase: "tracking",
        progress: 56,
        processedFrames: 28,
        totalFrames: 50,
        fps: 25,
        startMs: 0,
        endMs: 2000,
        prompts: [{ frameMs: 0, point: { x: 0.4, y: 0.5 } }],
        frames: [{ frameMs: 0, polygons: samplePolygon, box: { x: 0.2, y: 0.2, w: 0.3, h: 0.5 } }],
    }));

    try {
        await act(async () => {
            root.render(
                <VideoTargetModal
                    open
                    kind="person"
                    src="https://media.meiyeai.cn/demo.mp4"
                    resourceId="res-1"
                    trim={null}
                    value={null}
                    onCancel={() => {}}
                    onApply={() => {}}
                />,
            );
        });
        await flush(30);

        const stage = win.document.body.querySelector(".vt-stage") as unknown as HTMLDivElement;
        expect(stage).not.toBeNull();
        stage.getBoundingClientRect = () => ({ left: 0, top: 0, width: 300, height: 500, right: 300, bottom: 500, x: 0, y: 0, toJSON() {} });
        stage.setPointerCapture = () => {};
        stage.releasePointerCapture = () => {};

        await act(async () => {
            const down = new win.Event("pointerdown", { bubbles: true }) as unknown as Record<string, unknown>;
            down.button = 0;
            down.clientX = 120;
            down.clientY = 250;
            down.pointerId = 1;
            stage.dispatchEvent(down as unknown as Event);

            const up = new win.Event("pointerup", { bubbles: true }) as unknown as Record<string, unknown>;
            up.button = 0;
            up.clientX = 120;
            up.clientY = 250;
            up.pointerId = 1;
            stage.dispatchEvent(up as unknown as Event);
        });
        await flush(40);

        expect(win.document.body.querySelector(".vt-running-card")).not.toBeNull();
        expect(win.document.body.querySelector(".vt-scan-beam")).not.toBeNull();
        expect(win.document.body.querySelector(".vt-orbital")).not.toBeNull();
        expect(win.document.body.querySelectorAll(".vt-pipe-step").length).toBe(4);
        expect(win.document.body.textContent || "").toContain("56%");
        expect(win.document.body.textContent || "").toContain("28 / 50");

        const cancelBtn = Array.from(win.document.body.querySelectorAll("button")).find((b) =>
            (b.textContent || "").includes("取消跟踪"),
        );
        expect(cancelBtn).toBeDefined();
        await act(async () => {
            cancelBtn?.click();
        });
        await flush(20);
        expect(win.document.body.querySelector(".vt-running-card")).toBeNull();
        expect(win.document.body.querySelector(".vt-scan-beam")).toBeNull();
    } finally {
        getSpy.mockRestore();
        postSpy.mockRestore();
    }
});

test("matchesTargetTrackingRange tolerates untrimmed ffprobe vs browser duration drift and enforces strict trim tolerance", () => {
    // Untrimmed: allow <= 600ms endMs slack and <= 20ms startMs slack
    expect(matchesTargetTrackingRange({ startMs: 0, endMs: 12490 }, null, 12493)).toBe(true);
    expect(matchesTargetTrackingRange({ startMs: 0, endMs: 12490 }, null, 12950)).toBe(true);
    expect(matchesTargetTrackingRange({ startMs: 0, endMs: 12490 }, null, 13500)).toBe(false);
    expect(matchesTargetTrackingRange({ startMs: 100, endMs: 12490 }, null, 12490)).toBe(false);
    // Explicitly trimmed: strict <= 20ms tolerance on both ends
    expect(matchesTargetTrackingRange({ startMs: 1000, endMs: 8000 }, { startMs: 1000, endMs: 8010 }, 12490)).toBe(true);
    expect(matchesTargetTrackingRange({ startMs: 1000, endMs: 8000 }, { startMs: 1000, endMs: 8200 }, 12490)).toBe(false);
    expect(matchesTargetTrackingRange({ startMs: 1000, endMs: 8000 }, { startMs: 1100, endMs: 8000 }, 12490)).toBe(false);
    // Invalid / missing ranges rejected
    expect(matchesTargetTrackingRange(null, null, 12490)).toBe(false);
    expect(matchesTargetTrackingRange({ startMs: 5000, endMs: 5000 }, null, 5000)).toBe(false);
});

test("video-target-modal.css preserves .svc-model-controls/.svc-specs and reduced-motion rules", async () => {
    const css = await Bun.file(new URL("../src/pages/ecommerce/video/video-target-modal.css", import.meta.url)).text();
    expect(css).toContain(".svc-model-controls");
    expect(css).toContain(".svc-specs");
    expect(css).toContain("@media (prefers-reduced-motion: reduce)");
    expect(css).toContain(".vt-running-card");
    expect(css).toContain(".vt-scan-beam");
    expect(css).toContain(".vt-corner-bracket");
    expect(css).toContain(".vt-coverage-track");
    expect(css).toContain(".vt-playback-banner");
});
