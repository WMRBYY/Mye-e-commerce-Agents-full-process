import { expect, test } from "bun:test";
import {
    isShopCanvasImageCover,
    selectShopCanvasGeneratedCover,
    shopCanvasGeneratedCoverCandidates,
    shopCanvasUnifiedCoverCandidates,
} from "../src/pages/shop/shop-canvas-project-cover";

test("project cover prefers generated images over uploaded references", () => {
    const nodes = [
        { type: "image", resourceId: "uploaded-product" },
        { type: "video", resourceId: "uploaded-video" },
        { type: "generation", generationKey: "pending" },
        { type: "generation", generationKey: "first", resourceId: "generated-image" },
        { type: "video", videoProjectId: "second", resourceId: "generated-video" },
    ];
    expect(selectShopCanvasGeneratedCover(nodes)).toEqual({ kind: "image", resourceId: "generated-image" });
});

test("an image takes cover priority even when a video was generated first", () => {
    expect(
        selectShopCanvasGeneratedCover([
            { type: "video", videoProjectId: "failed", videoFailed: true, resourceId: "failed-video" },
            { type: "video", videoProjectId: "first", resourceId: "generated-video" },
            { type: "generation", resourceId: "generated-image" },
        ]),
    ).toEqual({ kind: "image", resourceId: "generated-image" });
});

test("empty, pending and malformed canvas data have no automatic cover", () => {
    for (const nodes of [null, {}, [], [null, false, {}, { type: "generation", resourceId: " " }, { type: "draft", videoProjectId: "pending" }]]) {
        expect(selectShopCanvasGeneratedCover(nodes)).toBeNull();
    }
});

test("image nodes retaining generation provenance can cover an existing project", () => {
    expect(selectShopCanvasGeneratedCover([{ type: "image", generationKey: "image-job", resourceId: "existing-result" }])).toEqual({ kind: "image", resourceId: "existing-result" });
});

test("普通视频任务可作封面，多个生成候选按顺序保留用于失败降级", () => {
    expect(
        shopCanvasGeneratedCoverCandidates([
            { type: "video", videoTaskId: "task", resourceId: "first-video" },
            { type: "generation", resourceId: "second-image" },
            { type: "generation", resourceId: "second-image" },
            { type: "image", resourceId: "uploaded-reference" },
        ]),
    ).toEqual([
        { kind: "image", resourceId: "second-image" },
        { kind: "image", resourceId: "uploaded-reference" },
        { kind: "video", resourceId: "first-video" },
    ]);
});

test("older image nodes without provenance still provide a cover; template samples do not", () => {
    expect(selectShopCanvasGeneratedCover([{ type: "image", resourceId: "old-image" }])).toEqual({ kind: "image", resourceId: "old-image" });
    expect(
        selectShopCanvasGeneratedCover([
            { type: "image", sampleUrl: "/sample.webp" },
            { type: "generation", generationKey: "pending" },
        ]),
    ).toBeNull();
});

test("统一画布节点提取封面：有图片时优先使用生成图片，其次上传/模版/本地图片，且始终优先于视频；无图片节点保持空数组", () => {
    const rid1 = "0123456789abcdef0123456789abcdef";
    const rid2 = "fedcba9876543210fedcba9876543210";
    const candidates = shopCanvasUnifiedCoverCandidates(
        [
            { id: "v1", type: "video", updatedAt: "2026-12-18T10:00:00Z", metadata: { storageKey: "resource:video-1" } },
            { id: "up1", type: "image", updatedAt: "2026-12-18T09:00:00Z", metadata: { content: `/api/resources/${rid1}/file?variant=thumbnail` } },
            {
                id: "tpl1",
                type: "image",
                updatedAt: "2026-12-18T09:05:00Z",
                metadata: { content: `/api/public/canvas-templates/tpl-99/resources/${rid2}/file` },
            },
            { id: "loc1", type: "image", updatedAt: "2026-12-18T09:10:00Z", metadata: { storageKey: "image:user-1:local-abc" } },
            { id: "asset1", type: "image", updatedAt: "2026-12-18T09:15:00Z", metadata: { assetId: "asset-img-1" } },
            {
                id: "gen1",
                type: "image",
                updatedAt: "2026-12-18T09:20:00Z",
                metadata: { storageKey: "resource:gen-res-1", producedModel: "seedream-4.0" },
            },
            { id: "empty1", type: "image", metadata: { content: "", status: "idle", prompt: "待生成提示词" } },
            { id: "txt1", type: "text", metadata: { content: "文案说明" } },
        ],
        [{ id: "asset-img-1", kind: "image", data: { storageKey: "resource:asset-res-1" } }],
    );

    expect(candidates).toEqual([
        { kind: "image", resourceId: "gen-res-1" },
        { kind: "image", resourceId: "asset-res-1" },
        { kind: "image-local", storageKey: "image:user-1:local-abc" },
        { kind: "image-url", src: `/api/public/canvas-templates/tpl-99/resources/${rid2}/file` },
        { kind: "image", resourceId: rid1 },
        { kind: "video", resourceId: "video-1" },
    ]);
    expect(candidates.filter(isShopCanvasImageCover)).toHaveLength(5);

    // 空白画布或仅含未上传/未生成的提示词占位节点时无封面
    expect(
        shopCanvasUnifiedCoverCandidates([
            { id: "n1", type: "image", metadata: { content: "", prompt: "替换护肤品商品图", status: "idle" } },
            { id: "n2", type: "text", metadata: { content: "卖点" } },
        ]),
    ).toEqual([]);
});
