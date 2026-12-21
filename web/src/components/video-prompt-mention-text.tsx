import { Film, Image as ImageIcon, Music2, X } from "lucide-react";
import { Fragment, useEffect, useMemo, useState } from "react";
import { createPortal } from "react-dom";

import { AntTooltip as Tooltip } from "@/components/ui/base/tooltip/ant-tooltip";
import { resourceFileUrl, resourceVariantUrl } from "@/services/api/resources";
import type { VideoReplicationAsset, VideoReplicationProject } from "@/services/api/video-replication";
import "./video-prompt-mention-text.css";

export type VideoPromptMentionKind = "image" | "video" | "audio";

export type VideoPromptMentionItem = {
    label: string;
    kind: VideoPromptMentionKind;
    resourceId?: string;
    thumbUrl?: string;
    mediaUrl?: string;
    name?: string;
    assetId?: string;
};

export type VideoPromptMentionSegment =
    | { type: "text"; value: string }
    | { type: "mention"; token: string; item: VideoPromptMentionItem };

export type ProjectPromptMentions = {
    lookup: Map<string, VideoPromptMentionItem>;
    orderedImages: VideoPromptMentionItem[];
    orderedVideos: VideoPromptMentionItem[];
    orderedAudios: VideoPromptMentionItem[];
};

const MENTION_TOKEN_PATTERN = /@(图片|视频|音频)(\d+)|@\[node:([A-Za-z0-9_-]{1,64})\]|(?<![A-Za-z0-9_@])(参考图|参考视频|参考音频)(\d+)/g;

function explicitSlotNumber(asset: Pick<VideoReplicationAsset, "name" | "label">, prefix: "图片" | "视频" | "音频"): number | null {
    for (const candidate of [asset.name, asset.label]) {
        if (!candidate) continue;
        const match = new RegExp(`^${prefix}(\\d+)$`).exec(candidate.trim());
        if (match) {
            const num = Number(match[1]);
            if (Number.isInteger(num) && num >= 1) return num;
        }
    }
    return null;
}

function imageCategoryPriority(category: string): number {
    if (category === "product_image") return 0;
    if (category === "viral_reference_image") return 1;
    return 2;
}

function toMentionItem(asset: VideoReplicationAsset, label: string, kind: VideoPromptMentionKind): VideoPromptMentionItem {
    const rawName = (asset.name || asset.label || "").trim();
    return {
        label,
        kind,
        resourceId: asset.resourceId,
        thumbUrl: kind === "image" && asset.resourceId ? resourceVariantUrl(asset.resourceId, "thumbnail-small") : undefined,
        mediaUrl: asset.resourceId ? resourceFileUrl(asset.resourceId) : undefined,
        name: rawName && rawName !== label ? rawName : undefined,
        assetId: asset.id,
    };
}

export function buildMentionLookupFromItems(items: ReadonlyArray<VideoPromptMentionItem>): Map<string, VideoPromptMentionItem> {
    const lookup = new Map<string, VideoPromptMentionItem>();
    for (const item of items) {
        const cleanLabel = item.label.replace(/^@/, "").trim();
        if (!cleanLabel) continue;
        const normalized: VideoPromptMentionItem = {
            ...item,
            label: cleanLabel,
            thumbUrl: item.thumbUrl || (item.kind === "image" && item.resourceId ? resourceVariantUrl(item.resourceId, "thumbnail-small") : undefined),
            mediaUrl: item.mediaUrl || (item.resourceId ? resourceFileUrl(item.resourceId) : undefined),
        };
        if (!lookup.has(cleanLabel)) {
            lookup.set(cleanLabel, normalized);
        }
        const numbered = /^(图片|视频|音频)(\d+)$/.exec(cleanLabel);
        if (numbered) {
            const aliasPrefix = numbered[1] === "图片" ? "参考图" : numbered[1] === "视频" ? "参考视频" : "参考音频";
            const aliasLabel = `${aliasPrefix}${numbered[2]}`;
            if (!lookup.has(aliasLabel)) {
                lookup.set(aliasLabel, { ...normalized, label: aliasLabel });
            }
        }
        if (item.assetId && !lookup.has(`node:${item.assetId}`)) {
            lookup.set(`node:${item.assetId}`, normalized);
        }
    }
    return lookup;
}

export function buildProjectPromptMentions(project: Pick<VideoReplicationProject, "assets"> | null | undefined): ProjectPromptMentions {
    const lookup = new Map<string, VideoPromptMentionItem>();
    const orderedImages: VideoPromptMentionItem[] = [];
    const orderedVideos: VideoPromptMentionItem[] = [];
    const orderedAudios: VideoPromptMentionItem[] = [];
    const assets = project?.assets || [];
    if (!assets.length) {
        return { lookup, orderedImages, orderedVideos, orderedAudios };
    }

    const seenIds = new Set<string>();
    const uniqueAssets = assets.filter((asset) => {
        if (!asset.resourceId) return false;
        if (asset.id && seenIds.has(asset.id)) return false;
        if (asset.id) seenIds.add(asset.id);
        return true;
    });

    const rawImages = uniqueAssets
        .filter((asset) => asset.category.endsWith("_image"))
        .sort((a, b) => {
            const numA = explicitSlotNumber(a, "图片");
            const numB = explicitSlotNumber(b, "图片");
            if (numA !== null && numB !== null && numA !== numB) return numA - numB;
            const prioDiff = imageCategoryPriority(a.category) - imageCategoryPriority(b.category);
            if (prioDiff !== 0) return prioDiff;
            return a.sortOrder - b.sortOrder;
        });

    const rawVideos = uniqueAssets
        .filter((asset) => asset.category === "reference_video")
        .sort((a, b) => {
            const numA = explicitSlotNumber(a, "视频");
            const numB = explicitSlotNumber(b, "视频");
            if (numA !== null && numB !== null && numA !== numB) return numA - numB;
            if (Boolean(a.isPrimary) !== Boolean(b.isPrimary)) return a.isPrimary ? -1 : 1;
            return a.sortOrder - b.sortOrder;
        });

    const rawAudios = uniqueAssets
        .filter((asset) => asset.category === "voice_audio")
        .sort((a, b) => {
            const numA = explicitSlotNumber(a, "音频");
            const numB = explicitSlotNumber(b, "音频");
            if (numA !== null && numB !== null && numA !== numB) return numA - numB;
            return a.sortOrder - b.sortOrder;
        });

    const registerGroup = (
        group: VideoReplicationAsset[],
        prefix: "图片" | "视频" | "音频",
        aliasPrefix: "参考图" | "参考视频" | "参考音频",
        kind: VideoPromptMentionKind,
        orderedOut: VideoPromptMentionItem[],
    ) => {
        const usedNumbers = new Set<number>();
        for (const asset of group) {
            const explicit = explicitSlotNumber(asset, prefix);
            if (explicit !== null && !usedNumbers.has(explicit)) {
                usedNumbers.add(explicit);
                const label = `${prefix}${explicit}`;
                const item = toMentionItem(asset, label, kind);
                lookup.set(label, item);
                lookup.set(`${aliasPrefix}${explicit}`, { ...item, label: `${aliasPrefix}${explicit}` });
            }
        }
        let nextNum = 1;
        for (const asset of group) {
            const explicit = explicitSlotNumber(asset, prefix);
            let assignedNum: number;
            if (explicit !== null && lookup.get(`${prefix}${explicit}`)?.assetId === asset.id) {
                assignedNum = explicit;
            } else {
                while (usedNumbers.has(nextNum)) nextNum += 1;
                assignedNum = nextNum;
                usedNumbers.add(assignedNum);
                const label = `${prefix}${assignedNum}`;
                const item = toMentionItem(asset, label, kind);
                lookup.set(label, item);
                lookup.set(`${aliasPrefix}${assignedNum}`, { ...item, label: `${aliasPrefix}${assignedNum}` });
            }
            const canonicalItem = lookup.get(`${prefix}${assignedNum}`)!;
            orderedOut.push(canonicalItem);
            if (asset.id) {
                const nodeLabel = (asset.label || asset.name || canonicalItem.label).trim();
                lookup.set(`node:${asset.id}`, {
                    ...canonicalItem,
                    label: nodeLabel,
                });
            }
        }
    };

    registerGroup(rawImages, "图片", "参考图", "image", orderedImages);
    registerGroup(rawVideos, "视频", "参考视频", "video", orderedVideos);
    registerGroup(rawAudios, "音频", "参考音频", "audio", orderedAudios);

    return { lookup, orderedImages, orderedVideos, orderedAudios };
}

export function tokenizeVideoPromptMentions(text: string, lookup: ReadonlyMap<string, VideoPromptMentionItem>): VideoPromptMentionSegment[] {
    if (!text) return [];
    const segments: VideoPromptMentionSegment[] = [];
    let cursor = 0;

    for (const match of text.matchAll(MENTION_TOKEN_PATTERN)) {
        const matchStart = match.index ?? 0;
        if (matchStart < cursor) continue;
        const matchEnd = matchStart + match[0].length;

        let resolved: VideoPromptMentionItem | undefined;
        if (match[1] && match[2]) {
            const label = `${match[1]}${match[2]}`;
            const kind: VideoPromptMentionKind = match[1] === "视频" ? "video" : match[1] === "音频" ? "audio" : "image";
            resolved = lookup.get(label) || { label, kind };
        } else if (match[3]) {
            resolved = lookup.get(`node:${match[3]}`);
        } else if (match[4] && match[5]) {
            resolved = lookup.get(`${match[4]}${match[5]}`);
        }

        if (!resolved) continue;

        const before = text.slice(cursor, matchStart);
        const after = text.slice(matchEnd);
        const openParen = /([（(])[ \t]*$/.exec(before);
        const closeParen = /^[ \t]*([)）])/.exec(after);

        let tokenStart = matchStart;
        let tokenEnd = matchEnd;
        if (openParen && closeParen) {
            tokenStart = cursor + openParen.index;
            tokenEnd = matchEnd + closeParen[0].length;
        }

        if (tokenStart > cursor) {
            segments.push({ type: "text", value: text.slice(cursor, tokenStart) });
        }
        segments.push({
            type: "mention",
            token: text.slice(tokenStart, tokenEnd),
            item: resolved,
        });
        cursor = tokenEnd;
    }

    if (cursor < text.length) {
        segments.push({ type: "text", value: text.slice(cursor) });
    }
    return segments;
}

function resolvePrimaryThumbSrc(item: VideoPromptMentionItem): string {
    if (item.thumbUrl) return item.thumbUrl;
    if (item.kind === "image" && item.resourceId) return resourceVariantUrl(item.resourceId, "thumbnail-small");
    return item.mediaUrl || (item.resourceId ? resourceFileUrl(item.resourceId) : "");
}

function resolveFullMediaSrc(item: VideoPromptMentionItem): string {
    if (item.mediaUrl) return item.mediaUrl;
    if (item.resourceId) return resourceFileUrl(item.resourceId);
    return item.thumbUrl || "";
}

function MentionThumb({ item }: { item: VideoPromptMentionItem }) {
    const primarySrc = resolvePrimaryThumbSrc(item);
    const fullSrc = resolveFullMediaSrc(item);
    const [stage, setStage] = useState<"primary" | "full" | "fallback">("primary");

    useEffect(() => {
        setStage("primary");
    }, [primarySrc, fullSrc, item.kind]);

    if (item.kind === "audio") {
        return (
            <span className="vpm-chip-thumb" data-kind="audio">
                <Music2 className="vpm-chip-thumb-icon" aria-hidden="true" />
            </span>
        );
    }

    if (item.kind === "video") {
        if (item.thumbUrl && stage !== "fallback") {
            return (
                <span className="vpm-chip-thumb" data-kind="video">
                    <img src={item.thumbUrl} alt="" loading="lazy" onError={() => setStage("fallback")} />
                </span>
            );
        }
        if (fullSrc && stage !== "fallback") {
            return (
                <span className="vpm-chip-thumb" data-kind="video">
                    <video src={`${fullSrc}#t=0.1`} muted playsInline preload="metadata" aria-hidden="true" onError={() => setStage("fallback")} />
                </span>
            );
        }
        return (
            <span className="vpm-chip-thumb" data-kind="video">
                <Film className="vpm-chip-thumb-icon" aria-hidden="true" />
            </span>
        );
    }

    const activeSrc = stage === "primary" ? primarySrc : stage === "full" ? fullSrc : "";
    if (activeSrc) {
        return (
            <span className="vpm-chip-thumb" data-kind="image">
                <img
                    src={activeSrc}
                    alt=""
                    loading="lazy"
                    onError={() => {
                        if (stage === "primary" && fullSrc && fullSrc !== primarySrc) {
                            setStage("full");
                        } else {
                            setStage("fallback");
                        }
                    }}
                />
            </span>
        );
    }

    return (
        <span className="vpm-chip-thumb" data-kind="image">
            <ImageIcon className="vpm-chip-thumb-icon" aria-hidden="true" />
        </span>
    );
}

function MentionHoverCard({ item }: { item: VideoPromptMentionItem }) {
    const fullSrc = resolveFullMediaSrc(item);
    const thumbSrc = resolvePrimaryThumbSrc(item);
    const [useFull, setUseFull] = useState(false);
    const title = item.name ? `${item.label} · ${item.name}` : item.label;

    if (item.kind === "audio") {
        return <span>{title}（点击试听）</span>;
    }

    const previewSrc = useFull ? fullSrc : thumbSrc || fullSrc;
    return (
        <div className="vpm-hover-card">
            {previewSrc ? (
                <div className="vpm-hover-media">
                    {item.kind === "video" && !item.thumbUrl ? (
                        <video src={`${fullSrc}#t=0.1`} muted playsInline preload="metadata" />
                    ) : (
                        <img
                            src={previewSrc}
                            alt={title}
                            onError={() => {
                                if (!useFull && fullSrc && fullSrc !== previewSrc) setUseFull(true);
                            }}
                        />
                    )}
                </div>
            ) : null}
            <div className="vpm-hover-caption">
                <span>{title}</span>
                <small>点击预览</small>
            </div>
        </div>
    );
}

export function VideoPromptMediaLightbox({ item, onClose }: { item: VideoPromptMentionItem | null; onClose: () => void }) {
    useEffect(() => {
        if (!item) return;
        const onKeyDown = (event: KeyboardEvent) => {
            if (event.key === "Escape") {
                event.preventDefault();
                event.stopPropagation();
                event.stopImmediatePropagation();
                onClose();
            }
        };
        document.addEventListener("keydown", onKeyDown, true);
        return () => document.removeEventListener("keydown", onKeyDown, true);
    }, [item, onClose]);

    if (!item || typeof document === "undefined") return null;
    const fullSrc = resolveFullMediaSrc(item);
    if (!fullSrc) return null;
    const title = item.name ? `${item.label} · ${item.name}` : item.label;

    return createPortal(
        <div className="vpm-lightbox-backdrop" role="dialog" aria-modal="true" aria-label={`预览 ${title}`} onClick={onClose}>
            <div className="vpm-lightbox-dialog" onClick={(event) => event.stopPropagation()}>
                <button type="button" className="vpm-lightbox-close" aria-label="关闭素材预览" onClick={onClose}>
                    <X className="size-4" />
                </button>
                {item.kind === "video" ? (
                    <video className="vpm-lightbox-media" src={fullSrc} controls autoPlay playsInline />
                ) : item.kind === "audio" ? (
                    <div className="vpm-lightbox-audio">
                        <strong style={{ fontSize: 14 }}>{title}</strong>
                        <audio src={fullSrc} controls autoPlay style={{ width: "100%" }} />
                    </div>
                ) : (
                    <img className="vpm-lightbox-media" src={fullSrc} alt={title} />
                )}
                <span className="vpm-lightbox-title">{title}</span>
            </div>
        </div>,
        document.body,
    );
}

export function VideoPromptMentionChip({
    item,
    token,
    onPreview,
}: {
    item: VideoPromptMentionItem;
    token?: string;
    onPreview?: (item: VideoPromptMentionItem) => void;
}) {
    const fullSrc = resolveFullMediaSrc(item);
    const interactive = Boolean(fullSrc && onPreview);
    const title = item.name ? `${item.label} · ${item.name}` : item.label;

    if (!interactive) {
        return (
            <span className="vpm-chip" data-kind={item.kind} data-mention-token={token || `@${item.label}`} title={title}>
                <MentionThumb item={item} />
                <span className="vpm-chip-label">{item.label}</span>
            </span>
        );
    }

    return (
        <Tooltip title={<MentionHoverCard item={item} />} mouseEnterDelay={0.18}>
            <button
                type="button"
                className="vpm-chip"
                data-kind={item.kind}
                data-mention-token={token || `@${item.label}`}
                aria-label={`预览 ${title}`}
                onClick={(event) => {
                    event.stopPropagation();
                    onPreview?.(item);
                }}
            >
                <MentionThumb item={item} />
                <span className="vpm-chip-label">{item.label}</span>
            </button>
        </Tooltip>
    );
}

export function VideoPromptMentionText({
    text,
    project,
    items,
    lookup: externalLookup,
    onPreview,
}: {
    text: string;
    project?: Pick<VideoReplicationProject, "assets"> | null;
    items?: ReadonlyArray<VideoPromptMentionItem>;
    lookup?: ReadonlyMap<string, VideoPromptMentionItem>;
    onPreview?: (item: VideoPromptMentionItem) => void;
}) {
    const [internalPreview, setInternalPreview] = useState<VideoPromptMentionItem | null>(null);

    const lookup = useMemo(() => {
        if (externalLookup) return externalLookup;
        if (items) return buildMentionLookupFromItems(items);
        return buildProjectPromptMentions(project).lookup;
    }, [externalLookup, items, project]);

    const segments = useMemo(() => tokenizeVideoPromptMentions(text, lookup), [text, lookup]);
    const handlePreview = onPreview || setInternalPreview;

    return (
        <>
            {segments.map((segment, index) =>
                segment.type === "text" ? (
                    <Fragment key={index}>{segment.value}</Fragment>
                ) : (
                    <VideoPromptMentionChip key={index} item={segment.item} token={segment.token} onPreview={handlePreview} />
                ),
            )}
            {!onPreview ? <VideoPromptMediaLightbox item={internalPreview} onClose={() => setInternalPreview(null)} /> : null}
        </>
    );
}
