import { expect, test } from "bun:test";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { Window } from "happy-dom";

import { buildProjectPromptMentions, tokenizeVideoPromptMentions } from "../src/components/video-prompt-mention-text";
import { VideoWorkDetailModal } from "../src/pages/shop/script/video-work-detail-modal";
import type { EcommerceVideoState } from "../src/pages/ecommerce/video/use-ecommerce-video";
import type { VideoReplicationProject } from "../src/services/api/video-replication";

function makeProject(): VideoReplicationProject {
    return {
        id: "proj-wuxia-1",
        title: "爆款策划·邵氏武侠：赤影神驹",
        status: "completed",
        stage: "已完成",
        progress: 100,
        videoType: "",
        prompt: "保持@[node:asset-img-1]车头金属漆高光与(@音频1)旁白浑厚音色，运镜节奏参考（@视频1）。",
        spentCredits: 9,
        paused: false,
        createdAt: "2026-12-15T03:32:00.000Z",
        updatedAt: "2026-12-15T03:35:00.000Z",
        parameters: {
            workspace: "script",
            model: "seedance-2.0",
            modelLabel: "Seedance 2.0",
            ratio: "9:16",
            resolution: "1080p",
            targetSeconds: 30,
            generateAudio: true,
        },
        assets: [
            {
                id: "asset-img-1",
                projectId: "proj-wuxia-1",
                category: "product_image",
                resourceId: "res-scooter-1",
                name: "图片1",
                label: "四轮电动代步车",
                isPrimary: true,
                sortOrder: 0,
                createdAt: "2026-12-15T03:32:00.000Z",
            },
            {
                id: "asset-img-2",
                projectId: "proj-wuxia-1",
                category: "viral_reference_image",
                resourceId: "res-shopkeeper-2",
                name: "图片2",
                label: "老掌柜",
                isPrimary: false,
                sortOrder: 1,
                createdAt: "2026-12-15T03:32:01.000Z",
            },
            {
                id: "asset-img-3",
                projectId: "proj-wuxia-1",
                category: "viral_reference_image",
                resourceId: "res-assassin-3",
                name: "图片3",
                label: "黑衣杀手",
                isPrimary: false,
                sortOrder: 2,
                createdAt: "2026-12-15T03:32:02.000Z",
            },
            {
                id: "asset-vid-1",
                projectId: "proj-wuxia-1",
                category: "reference_video",
                resourceId: "res-ref-video-1",
                name: "视频1",
                label: "",
                isPrimary: true,
                sortOrder: 0,
                createdAt: "2026-12-15T03:32:03.000Z",
            },
            {
                id: "asset-aud-1",
                projectId: "proj-wuxia-1",
                category: "voice_audio",
                resourceId: "res-voice-1",
                name: "音频1",
                label: "",
                isPrimary: false,
                sortOrder: 0,
                createdAt: "2026-12-15T03:32:04.000Z",
            },
        ],
        storyboard: {
            notes: "",
            subtitles: false,
            shots: [
                {
                    id: "seg-1",
                    index: 0,
                    durationSec: 30,
                    title: "片段 1",
                    prompt:
                        "商品事实：第7-12镜，通过老掌柜抓取T型把手和坐入皮质座椅的动作，让观众明确识别这是一台四轮电动代步车(@图片1)。兑现：老掌柜坐上代步车(@图片1) 平稳后退碾过碎石；首帧：朱红青绿的棚拍光影下，老掌柜(@图片2)搂米袋跪倒在地，远处阴影中黑衣杀手(@图片3)拔刀逼近的脚步声同步响起；商品出场时序：前段未标注 @图片1 的镜头严禁提前出现或手持商品。",
                },
            ],
        },
        outputs: [
            {
                id: "out-1",
                projectId: "proj-wuxia-1",
                status: "succeeded",
                resourceId: "res-final-video",
                durationMs: 30000,
                createdAt: "2026-12-15T03:35:00.000Z",
                quality: {
                    creative: {
                        status: "deviated",
                        detail: "成片中(@图片1)在第8秒准时登场，与(@图片2)交互自然。",
                        issues: [
                            {
                                start: 8,
                                end: 12,
                                dimension: "product",
                                expected: "老掌柜坐上(@图片1)后退",
                                observed: "@图片1 车轮减震清晰",
                                suggestion: "保持 @图片3 远景景深对比",
                            },
                        ],
                    },
                },
            },
        ],
        runs: [],
    } as unknown as VideoReplicationProject;
}

test("tokenizeVideoPromptMentions：小云雀风格解析 (@图片N)、裸 @图片N、多引用括号、分格引用、模型改写参考图N 与 @[node:id]", () => {
    const project = makeProject();
    const { lookup, orderedImages, orderedVideos, orderedAudios } = buildProjectPromptMentions(project);

    expect(orderedImages.map((item) => [item.label, item.resourceId])).toEqual([
        ["图片1", "res-scooter-1"],
        ["图片2", "res-shopkeeper-2"],
        ["图片3", "res-assassin-3"],
    ]);
    expect(orderedVideos.map((item) => [item.label, item.resourceId])).toEqual([["视频1", "res-ref-video-1"]]);
    expect(orderedAudios.map((item) => [item.label, item.resourceId])).toEqual([["音频1", "res-voice-1"]]);

    // 1. 单引用括号 (@图片1) / （@图片2） 拆去冗余外层括号，直接转为小云雀标签；裸 @图片1 原位转为标签
    const shotSegments = tokenizeVideoPromptMentions(
        "四轮电动代步车(@图片1)。老掌柜（@图片2）与黑衣杀手(@图片3)对峙，未标注 @图片1 的镜头禁入。",
        lookup,
    );
    expect(shotSegments).toEqual([
        { type: "text", value: "四轮电动代步车" },
        { type: "mention", token: "(@图片1)", item: lookup.get("图片1")! },
        { type: "text", value: "。老掌柜" },
        { type: "mention", token: "（@图片2）", item: lookup.get("图片2")! },
        { type: "text", value: "与黑衣杀手" },
        { type: "mention", token: "(@图片3)", item: lookup.get("图片3")! },
        { type: "text", value: "对峙，未标注 " },
        { type: "mention", token: "@图片1", item: lookup.get("图片1")! },
        { type: "text", value: " 的镜头禁入。" },
    ]);

    // 2. 括号内含附加文字 (@图片1的第2格) 或多素材并列 (@图片1、@图片2) 时保留外层括号
    const complexSegments = tokenizeVideoPromptMentions("细节见(@图片1的第2格)以及(@图片1、@图片2)。", lookup);
    expect(complexSegments.map((seg) => (seg.type === "text" ? seg.value : `[${seg.item.label}]`))).toEqual([
        "细节见(",
        "[图片1]",
        "的第2格)以及(",
        "[图片1]",
        "、",
        "[图片2]",
        ")。",
    ]);

    // 3. 可灵/Veo/万相等模型改写后的 参考图1 / (参考视频1) / 参考音频1 命中已有素材，未登记的 参考图10 保持普通文本，显式 @图片9 兜底为图标标签
    const rewrittenSegments = tokenizeVideoPromptMentions("参考图1切入(参考视频1)配参考音频1，参考图10保留原文，(@图片9)兜底显示。", lookup);
    expect(rewrittenSegments.map((seg) => (seg.type === "text" ? seg.value : `[${seg.item.label}:${seg.item.resourceId || "fallback"}]`))).toEqual([
        "[参考图1:res-scooter-1]",
        "切入",
        "[参考视频1:res-ref-video-1]",
        "配",
        "[参考音频1:res-voice-1]",
        "，参考图10保留原文，",
        "[图片9:fallback]",
        "兜底显示。",
    ]);

    // 4. 视频复刻编译后的 @[node:asset-id] 引用还原为素材名称缩略图标签
    const nodeSegments = tokenizeVideoPromptMentions(project.prompt, lookup);
    expect(nodeSegments.map((seg) => (seg.type === "text" ? seg.value : `[${seg.item.label}:${seg.item.resourceId}]`))).toEqual([
        "保持",
        "[四轮电动代步车:res-scooter-1]",
        "车头金属漆高光与",
        "[音频1:res-voice-1]",
        "旁白浑厚音色，运镜节奏参考",
        "[视频1:res-ref-video-1]",
        "。",
    ]);
});

test("VideoWorkDetailModal：红框内所有素材引用均渲染为小云雀风格缩略图+文字标签，支持缩略图回退与点击预览", async () => {
    const dom = new Window({ url: "https://commerce.example.com/shop/script" });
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
        "KeyboardEvent",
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

    let closeCount = 0;
    const host = dom.document.createElement("div");
    dom.document.body.appendChild(host);
    const root = createRoot(host);

    try {
        const project = makeProject();
        const stubState = {
            regenerate: async () => {},
            edit: async () => false,
        } as unknown as EcommerceVideoState;

        await act(async () => {
            root.render(
                <VideoWorkDetailModal
                    project={project}
                    state={stubState}
                    open={true}
                    onClose={() => {
                        closeCount += 1;
                    }}
                    onEdit={() => {}}
                />,
            );
        });

        const modal = dom.document.body.querySelector(".swb-detail-modal");
        expect(modal).not.toBeNull();

        // 正文中不应再残留裸露的 (@图片1)、(@图片2)、(@图片3) 或 @[node:...]
        const bodyText = modal!.textContent || "";
        expect(bodyText).not.toContain("(@图片1)");
        expect(bodyText).not.toContain("(@图片2)");
        expect(bodyText).not.toContain("(@图片3)");
        expect(bodyText).not.toContain("@[node:");

        // 分镜信息列表中所有引用均渲染为带缩略图的 .vpm-chip
        const shotItem = modal!.querySelector(".swb-detail-shots li")!;
        const shotChips = Array.from(shotItem.querySelectorAll(".vpm-chip"));
        expect(shotChips.map((chip) => chip.querySelector(".vpm-chip-label")?.textContent)).toEqual([
            "图片1",
            "图片1",
            "图片2",
            "图片3",
            "图片1",
        ]);

        // 每个图片标签内部均包含缩略图 <img>，且优先走 thumbnail-small，加载失败时自动回退原图地址
        const firstImg = shotChips[0]!.querySelector("img") as HTMLImageElement;
        expect(firstImg).not.toBeNull();
        expect(firstImg.getAttribute("src")).toBe("/api/resources/res-scooter-1/file?variant=thumbnail-small");

        await act(async () => {
            firstImg.dispatchEvent(new dom.Event("error"));
        });
        const fallbackImg = shotChips[0]!.querySelector("img") as HTMLImageElement;
        expect(fallbackImg.getAttribute("src")).toBe("/api/resources/res-scooter-1/file");

        // 点击内联标签可弹出大图预览，按 Escape 先关闭大图预览而不误关详情弹窗
        await act(async () => {
            (shotChips[2] as HTMLButtonElement).click();
        });
        const lightbox = dom.document.body.querySelector(".vpm-lightbox-backdrop");
        expect(lightbox).not.toBeNull();
        const lightboxImg = lightbox!.querySelector("img.vpm-lightbox-media") as HTMLImageElement;
        expect(lightboxImg?.getAttribute("src")).toBe("/api/resources/res-shopkeeper-2/file");

        await act(async () => {
            dom.document.dispatchEvent(new dom.KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
        });
        expect(dom.document.body.querySelector(".vpm-lightbox-backdrop")).toBeNull();
        expect(closeCount).toBe(0);
    } finally {
        await act(async () => {
            root.unmount();
        });
        await dom.happyDOM.abort();
        for (const [key, desc] of originals) {
            if (desc) Object.defineProperty(globalThis, key, desc);
            else Reflect.deleteProperty(globalThis, key);
        }
    }
});
