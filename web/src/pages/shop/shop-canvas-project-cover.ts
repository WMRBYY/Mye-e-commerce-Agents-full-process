import type { CanvasLayer } from "@/pages/shop/shop-workflow-layer";
import type { CanvasNodeData, CanvasNodeMetadata } from "@/types/canvas";

export type ShopCanvasGeneratedCover = { kind: "image" | "video"; resourceId: string };

export type ShopCanvasCoverAssetHint = {
    id: string;
    kind?: string;
    coverUrl?: string;
    data?: Record<string, unknown>;
};

export type ShopCanvasProjectCover =
    | (ShopCanvasGeneratedCover & {
          counted?: boolean;
          videoPreview?: CanvasNodeMetadata["videoPreview"];
      })
    | { kind: "image-local"; storageKey: string; fallbackSrc?: string; counted?: boolean }
    | { kind: "image-url"; src: string; counted?: boolean }
    | { kind: "custom"; src: string };

const BARE_RESOURCE_ID_RE = /^[0-9a-f]{32}$/i;
// 仅匹配当前账号/团队私有资源文件地址；公开画布模版地址 (/api/public/canvas-templates/...) 归属模版作者，必须保留原公开 URL 直接加载。
const OWNED_RESOURCE_FILE_URL_RE = /^(?:https?:\/\/[^/?#]+)?\/api\/(?:teams\/[^/?#]+\/)?resources\/([0-9a-f]{32})\/file(?:$|[/?#])/i;
const PREVIEWABLE_IMAGE_URL_RE = /^(?:https?:\/\/|blob:|data:image\/|\/(?:api|commerce-workflows|commerce|assets|ecommerce-models)\/)/i;

export function shopCanvasCoverKey(cover: ShopCanvasProjectCover): string {
    switch (cover.kind) {
        case "custom":
            return `custom:${cover.src}`;
        case "image-url":
            return `image-url:${cover.src}`;
        case "image-local":
            return `image-local:${cover.storageKey}`;
        case "image":
        case "video":
            return `${cover.kind}:${cover.resourceId}`;
    }
}

export function isShopCanvasImageCover(cover: ShopCanvasProjectCover): boolean {
    if (cover.kind !== "image" && cover.kind !== "image-local" && cover.kind !== "image-url") return false;
    return cover.counted !== false;
}

function normalizeCoverApiUrl(value: string): string {
    const url = value.trim();
    if (!url.startsWith("/api/")) return url;
    const base = String(import.meta.env?.VITE_CANVAS_BACKEND_URL || "/api")
        .trim()
        .replace(/\/+$/, "");
    return base === "/api" ? url : `${base}${url.slice("/api".length)}`;
}

function extractOwnedResourceId(storageKey?: string, ...urls: Array<string | undefined>): string {
    const key = typeof storageKey === "string" ? storageKey.trim() : "";
    if (key.startsWith("resource:")) {
        const id = key.slice("resource:".length).trim();
        if (id) return id;
    }
    if (BARE_RESOURCE_ID_RE.test(key)) return key.toLowerCase();
    for (const candidate of urls) {
        const trimmed = typeof candidate === "string" ? candidate.trim() : "";
        if (!trimmed) continue;
        const match = OWNED_RESOURCE_FILE_URL_RE.exec(trimmed);
        if (match?.[1]) return match[1].toLowerCase();
    }
    return "";
}

function isLocalImageStorageKey(storageKey?: string): storageKey is string {
    const key = typeof storageKey === "string" ? storageKey.trim() : "";
    return key.startsWith("image:") || key.startsWith("generation-image:");
}

function normalizePreviewImageUrl(value?: string): string {
    const trimmed = typeof value === "string" ? value.trim() : "";
    if (!trimmed || !PREVIEWABLE_IMAGE_URL_RE.test(trimmed)) return "";
    return normalizeCoverApiUrl(trimmed);
}

function resolveImageCoverFromMedia(
    storageKey: string | undefined,
    previewUrl: string | undefined,
    contentUrl: string | undefined,
    counted = true,
): ShopCanvasProjectCover | null {
    const resourceId = extractOwnedResourceId(storageKey, previewUrl, contentUrl);
    if (resourceId) return counted ? { kind: "image", resourceId } : { kind: "image", resourceId, counted: false };
    const fallbackSrc = normalizePreviewImageUrl(previewUrl) || normalizePreviewImageUrl(contentUrl);
    if (isLocalImageStorageKey(storageKey)) {
        return {
            kind: "image-local",
            storageKey: storageKey.trim(),
            ...(fallbackSrc ? { fallbackSrc } : {}),
            ...(counted ? {} : { counted: false }),
        };
    }
    if (fallbackSrc) {
        return { kind: "image-url", src: fallbackSrc, ...(counted ? {} : { counted: false }) };
    }
    return null;
}

function nodeTimestampMs(node: Partial<CanvasNodeData>): number {
    const raw = node.updatedAt || node.createdAt || "";
    const parsed = raw ? Date.parse(raw) : Number.NaN;
    return Number.isFinite(parsed) ? parsed : 0;
}

function isGeneratedImageNode(meta?: CanvasNodeMetadata): boolean {
    return Boolean(meta?.taskId || meta?.producedModel || meta?.generationEffectKeys?.length);
}

/** Extract ordered cover candidates from unified CanvasProject nodes (images strictly ahead of videos). */
export function shopCanvasUnifiedCoverCandidates(
    nodes: unknown,
    assets: ReadonlyArray<ShopCanvasCoverAssetHint> = [],
): ShopCanvasProjectCover[] {
    if (!Array.isArray(nodes) || !nodes.length) return [];
    const assetsById = new Map<string, ShopCanvasCoverAssetHint>();
    for (const asset of assets) {
        if (asset?.id) assetsById.set(asset.id, asset);
    }

    type RankedCandidate = { tier: number; timestamp: number; index: number; cover: ShopCanvasProjectCover };
    const ranked: RankedCandidate[] = [];

    nodes.forEach((rawNode, index) => {
        if (!rawNode || typeof rawNode !== "object") return;
        const node = rawNode as Partial<CanvasNodeData>;
        const type = typeof node.type === "string" ? node.type : "";
        const meta = node.metadata;
        const timestamp = nodeTimestampMs(node);

        if (type === "image" || type === "panorama") {
            if (meta?.fileUpload === "error" && !meta.storageKey && !meta.content && !meta.previewContent) return;
            const directUrl = type === "panorama" ? meta?.panoramaConfig?.directImageUrl ?? undefined : undefined;
            let cover = resolveImageCoverFromMedia(meta?.storageKey, meta?.previewContent, meta?.content || directUrl, true);
            if (!cover && meta?.imageRotation?.original) {
                cover = resolveImageCoverFromMedia(meta.imageRotation.original.storageKey, undefined, meta.imageRotation.original.content, true);
            }
            if (!cover && Array.isArray(meta?.mediaVersions) && meta.mediaVersions.length) {
                for (let i = meta.mediaVersions.length - 1; i >= 0 && !cover; i--) {
                    const versionMedia = meta.mediaVersions[i]?.media;
                    if (versionMedia) {
                        cover = resolveImageCoverFromMedia(versionMedia.storageKey, versionMedia.previewContent, versionMedia.content, true);
                    }
                }
            }
            if (!cover && meta?.assetId) {
                const asset = assetsById.get(meta.assetId);
                if (asset && (!asset.kind || asset.kind === "image")) {
                    const storageKey = typeof asset.data?.storageKey === "string" ? asset.data.storageKey : typeof asset.data?.coverStorageKey === "string" ? asset.data.coverStorageKey : undefined;
                    const dataUrl = typeof asset.data?.dataUrl === "string" ? asset.data.dataUrl : typeof asset.data?.url === "string" ? asset.data.url : undefined;
                    cover = resolveImageCoverFromMedia(storageKey, asset.coverUrl, dataUrl, true);
                }
            }
            if (cover) {
                ranked.push({ tier: isGeneratedImageNode(meta) ? 0 : 1, timestamp, index, cover });
            }
            return;
        }

        if (type === "drawing") {
            const hasShapes = (meta?.drawingShapeCount ?? 0) > 0 || Boolean(meta?.drawingPreviewStorageKey || meta?.drawingPreviewUrl);
            if (!hasShapes) return;
            const cover = resolveImageCoverFromMedia(
                meta?.drawingPreviewStorageKey || meta?.drawingDocument?.previewStorageKey,
                meta?.drawingPreviewUrl,
                undefined,
                false,
            );
            if (cover) ranked.push({ tier: 2, timestamp, index, cover });
            return;
        }

        if (meta?.characterCoverUrl) {
            const cover = resolveImageCoverFromMedia(undefined, meta.characterCoverUrl, undefined, false);
            if (cover) ranked.push({ tier: 2, timestamp, index, cover });
        }

        if (type === "video") {
            if (meta?.status === "error" && !meta.storageKey && !meta.content) return;
            const resourceId = extractOwnedResourceId(meta?.storageKey, meta?.content);
            if (resourceId) {
                ranked.push({
                    tier: 3,
                    timestamp,
                    index,
                    cover: {
                        kind: "video",
                        resourceId,
                        ...(meta?.videoPreview ? { videoPreview: meta.videoPreview } : {}),
                    },
                });
                return;
            }
            if (meta?.videoPreview) {
                const posterCover = resolveImageCoverFromMedia(meta.videoPreview.storageKey, meta.videoPreview.content, undefined, false);
                if (posterCover) ranked.push({ tier: 3, timestamp, index, cover: posterCover });
            }
        }
    });

    ranked.sort((a, b) => a.tier - b.tier || b.timestamp - a.timestamp || b.index - a.index);

    const covers: ShopCanvasProjectCover[] = [];
    const seen = new Set<string>();
    for (const item of ranked) {
        const key = shopCanvasCoverKey(item.cover);
        if (seen.has(key)) continue;
        seen.add(key);
        covers.push(item.cover);
    }
    return covers;
}

/** Prefer generated images; older/imported image nodes can still represent the canvas. */
export function shopCanvasGeneratedCoverCandidates(nodes: unknown): ShopCanvasGeneratedCover[] {
    if (!Array.isArray(nodes)) return [];
    const covers: ShopCanvasGeneratedCover[] = [];
    const seen = new Set<string>();
    const ordered = [...nodes].sort((a, b) => priority(a) - priority(b));
    for (const candidate of ordered) {
        if (!candidate || typeof candidate !== "object") continue;
        const node = candidate as Partial<CanvasLayer>;
        if (typeof node.resourceId !== "string" || !node.resourceId.trim() || seen.has(node.resourceId) || node.videoFailed) continue;
        const kind = node.type === "video" && (node.videoProjectId || node.videoTaskId) ? "video" : ["generation", "image", "result"].includes(node.type || "") ? "image" : null;
        if (!kind) continue;
        covers.push({ kind, resourceId: node.resourceId });
        seen.add(node.resourceId);
    }
    return covers;
}

function priority(node: Partial<CanvasLayer> | null) {
    if (node?.type === "generation" || (node?.type === "image" && node.generationKey)) return 0;
    if (node?.type === "image" || node?.type === "result") return 1;
    return 2;
}

export function selectShopCanvasGeneratedCover(nodes: unknown): ShopCanvasGeneratedCover | null {
    return shopCanvasGeneratedCoverCandidates(nodes)[0] || null;
}
