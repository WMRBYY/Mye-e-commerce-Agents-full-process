import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { ChevronLeft, ChevronRight, LoaderCircle, Maximize2, Mic, Plus, Trash2, X } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";

import { AntTooltip as Tooltip } from "@/components/ui/base/tooltip/ant-tooltip";

export interface MediaDeckItem {
    id: string;
    kind: "product" | "model" | "video" | "audio";
    src?: string;
    fullSrc?: string;
    label: string;
    name: string;
    pasteTarget: "product" | "model" | "video" | "audio";
    uploading?: boolean;
    error?: string;
    removeAriaLabel: string;
    onRemove: () => void;
    onClickNonImage?: () => void;
    onVideoMeta?: (meta: { durationMs: number; width: number; height: number }) => void;
}

const CARD_WIDTH = 76;
const CARD_HEIGHT = 82;
const EXPANDED_STRIDE_X = 86;
const MIN_COMPRESSED_STRIDE_X = 46;
const DEFAULT_LANE_WIDTH = 960;

const SINGLE_COLLAPSED_POSE = { x: 0, y: 0, rotate: 0, scale: 1, opacity: 1, zIndex: 14 } as const;

const MULTI_COLLAPSED_POSES = [
    { x: 0, y: 0, rotate: 0, scale: 1, opacity: 1, zIndex: 14 },
    { x: 9, y: 1, rotate: 4, scale: 0.96, opacity: 1, zIndex: 13 },
    { x: 17, y: 2, rotate: 7.5, scale: 0.92, opacity: 0.96, zIndex: 12 },
] as const;

const OVERFLOW_COLLAPSED_POSE = { x: 20, y: 3, rotate: 9, scale: 0.88, opacity: 0, zIndex: 10 } as const;

const PREVIEW_MAX_SIZE = 184;
const PREVIEW_MIN_ABOVE = 132;
const PREVIEW_BELOW_SIZE = 176;
const PREVIEW_GAP = 14;
const PREVIEW_MARGIN = 16;
const PREVIEW_WARMUP_MS = 180;
const PREVIEW_HIDE_GRACE_MS = 80;
const CLOSE_DEBOUNCE_MS = 200;

const OPAQUE_HASH_NAME_RE =
    /^(?:[0-9a-f]{16,}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})(?:[-_][0-9a-f]+)*(?:\.[a-z0-9]+)?$/i;

function formatPreviewTitle(item: Pick<MediaDeckItem, "name" | "label">): string {
    const trimmed = (item.name || "").trim();
    if (!trimmed || OPAQUE_HASH_NAME_RE.test(trimmed)) {
        return item.label;
    }
    return trimmed;
}

interface AnchorRect {
    left: number;
    top: number;
    bottom: number;
}

function isPreviewable(item: MediaDeckItem | null): item is MediaDeckItem {
    return Boolean(
        item &&
            item.src &&
            (item.kind === "product" || item.kind === "model" || item.kind === "video"),
    );
}

export function VideoMediaStack({
    items,
    canAddImage,
    onAddImage,
    disabled = false,
    addTooltip,
}: {
    items: MediaDeckItem[];
    canAddImage: boolean;
    onAddImage: () => void;
    disabled?: boolean;
    addTooltip?: string;
}) {
    const reduced = useReducedMotion();
    const [expanded, setExpanded] = useState(false);
    const [isOpening, setIsOpening] = useState(false);
    const [hoveredId, setHoveredId] = useState<string | null>(null);
    const [previewId, setPreviewId] = useState<string | null>(null);
    const [addHovered, setAddHovered] = useState(false);
    const [anchorRect, setAnchorRect] = useState<AnchorRect | null>(null);
    const [laneWidth, setLaneWidth] = useState(DEFAULT_LANE_WIDTH);
    const [lightboxId, setLightboxId] = useState<string | null>(null);

    const laneRef = useRef<HTMLDivElement>(null);
    const anchorRef = useRef<HTMLDivElement>(null);
    const closeTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
    const openingTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
    const previewOpenTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
    const previewHideTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
    const expandedRef = useRef(false);
    const previewIdRef = useRef<string | null>(null);

    useEffect(() => {
        expandedRef.current = expanded;
    }, [expanded]);

    useEffect(() => {
        previewIdRef.current = previewId;
    }, [previewId]);

    const clearCloseTimer = useCallback(() => {
        if (closeTimerRef.current !== null) {
            clearTimeout(closeTimerRef.current);
            closeTimerRef.current = null;
        }
    }, []);

    const clearOpeningTimer = useCallback(() => {
        if (openingTimerRef.current !== null) {
            clearTimeout(openingTimerRef.current);
            openingTimerRef.current = null;
        }
    }, []);

    const clearPreviewTimers = useCallback(() => {
        if (previewOpenTimerRef.current !== null) {
            clearTimeout(previewOpenTimerRef.current);
            previewOpenTimerRef.current = null;
        }
        if (previewHideTimerRef.current !== null) {
            clearTimeout(previewHideTimerRef.current);
            previewHideTimerRef.current = null;
        }
    }, []);

    const syncAnchorRect = useCallback(() => {
        const node = anchorRef.current;
        if (!node) {
            setAnchorRect(null);
            return;
        }
        const rect = node.getBoundingClientRect();
        setAnchorRect({
            left: rect.left,
            top: rect.top,
            bottom: rect.bottom,
        });
    }, []);

    const openDeck = useCallback(() => {
        clearCloseTimer();
        if (!expandedRef.current) {
            clearOpeningTimer();
            setIsOpening(true);
            openingTimerRef.current = setTimeout(() => {
                setIsOpening(false);
                openingTimerRef.current = null;
            }, 240);
            setExpanded(true);
            expandedRef.current = true;
        }
    }, [clearCloseTimer, clearOpeningTimer]);

    const collapseDeckNow = useCallback(() => {
        clearCloseTimer();
        clearOpeningTimer();
        clearPreviewTimers();
        setIsOpening(false);
        setExpanded(false);
        expandedRef.current = false;
        setHoveredId(null);
        setPreviewId(null);
        previewIdRef.current = null;
        setAddHovered(false);
        setAnchorRect(null);
    }, [clearCloseTimer, clearOpeningTimer, clearPreviewTimers]);

    const scheduleCloseDeck = useCallback(() => {
        clearCloseTimer();
        closeTimerRef.current = setTimeout(() => {
            collapseDeckNow();
        }, CLOSE_DEBOUNCE_MS);
    }, [clearCloseTimer, collapseDeckNow]);

    useEffect(() => {
        return () => {
            clearCloseTimer();
            clearOpeningTimer();
            clearPreviewTimers();
        };
    }, [clearCloseTimer, clearOpeningTimer, clearPreviewTimers]);

    // Observe lane width so cards always remain on a single horizontal row
    useEffect(() => {
        const node = laneRef.current;
        if (!node) return;
        const applyWidth = (width: number) => {
            if (Number.isFinite(width) && width > 0) {
                setLaneWidth(width);
            }
        };
        applyWidth(node.clientWidth);
        if (typeof ResizeObserver === "undefined") return;
        const observer = new ResizeObserver((entries) => {
            const next = entries[0]?.contentRect?.width;
            if (typeof next === "number") {
                applyWidth(next);
            }
        });
        observer.observe(node);
        return () => observer.disconnect();
    }, []);

    const imageItems = useMemo(
        () => items.filter((item) => (item.kind === "product" || item.kind === "model") && Boolean(item.fullSrc || item.src)),
        [items],
    );

    const previewIndex = useMemo(
        () => (previewId ? items.findIndex((item) => item.id === previewId) : -1),
        [previewId, items],
    );

    const previewItem = previewIndex >= 0 ? items[previewIndex] : null;

    const hoveredIndex = useMemo(
        () => (hoveredId ? items.findIndex((item) => item.id === hoveredId) : -1),
        [hoveredId, items],
    );

    const lightboxIndex = useMemo(
        () => (lightboxId ? imageItems.findIndex((item) => item.id === lightboxId) : -1),
        [lightboxId, imageItems],
    );

    const lightboxItem = lightboxIndex >= 0 ? imageItems[lightboxIndex] : null;

    // Clear hovered/preview state if the target item was removed
    useEffect(() => {
        if (hoveredId && !items.some((item) => item.id === hoveredId)) {
            setHoveredId(null);
        }
        if (previewId && !items.some((item) => item.id === previewId)) {
            clearPreviewTimers();
            setPreviewId(null);
            previewIdRef.current = null;
            setAnchorRect(null);
        }
    }, [hoveredId, previewId, items, clearPreviewTimers]);

    // Close lightbox if target item no longer exists
    useEffect(() => {
        if (lightboxId && !imageItems.some((item) => item.id === lightboxId)) {
            setLightboxId(null);
        }
    }, [lightboxId, imageItems]);

    // Keep anchor rect synced while preview is visible
    useEffect(() => {
        if (!expanded || !previewId || lightboxItem) {
            return;
        }
        syncAnchorRect();
        const onViewportChange = () => syncAnchorRect();
        window.addEventListener("scroll", onViewportChange, true);
        window.addEventListener("resize", onViewportChange);
        return () => {
            window.removeEventListener("scroll", onViewportChange, true);
            window.removeEventListener("resize", onViewportChange);
        };
    }, [expanded, previewId, lightboxItem, laneWidth, items.length, syncAnchorRect]);

    // Keyboard support for Escape (collapse deck) and Lightbox navigation
    useEffect(() => {
        if (lightboxItem) {
            const onKey = (event: KeyboardEvent) => {
                if (event.key === "Escape") {
                    event.preventDefault();
                    setLightboxId(null);
                } else if (event.key === "ArrowLeft" && imageItems.length > 1) {
                    event.preventDefault();
                    const prev = (lightboxIndex - 1 + imageItems.length) % imageItems.length;
                    setLightboxId(imageItems[prev].id);
                } else if (event.key === "ArrowRight" && imageItems.length > 1) {
                    event.preventDefault();
                    const next = (lightboxIndex + 1) % imageItems.length;
                    setLightboxId(imageItems[next].id);
                }
            };
            document.addEventListener("keydown", onKey);
            return () => document.removeEventListener("keydown", onKey);
        }
        if (expanded) {
            const onKey = (event: KeyboardEvent) => {
                if (event.key === "Escape") {
                    collapseDeckNow();
                }
            };
            document.addEventListener("keydown", onKey);
            return () => document.removeEventListener("keydown", onKey);
        }
        return undefined;
    }, [expanded, lightboxItem, lightboxIndex, imageItems, collapseDeckNow]);

    const handleCardEnter = (item: MediaDeckItem) => {
        openDeck();
        setAddHovered(false);
        setHoveredId(item.id);
        clearPreviewTimers();

        if (!isPreviewable(item) || lightboxItem) {
            setPreviewId(null);
            previewIdRef.current = null;
            return;
        }

        if (reduced || previewIdRef.current !== null) {
            setPreviewId(item.id);
            previewIdRef.current = item.id;
            syncAnchorRect();
            return;
        }

        previewOpenTimerRef.current = setTimeout(() => {
            previewOpenTimerRef.current = null;
            setPreviewId(item.id);
            previewIdRef.current = item.id;
            syncAnchorRect();
        }, PREVIEW_WARMUP_MS);
    };

    const handleCardLeave = (id: string) => {
        setHoveredId((prev) => (prev === id ? null : prev));
        if (previewOpenTimerRef.current !== null) {
            clearTimeout(previewOpenTimerRef.current);
            previewOpenTimerRef.current = null;
        }
        if (previewHideTimerRef.current !== null) {
            clearTimeout(previewHideTimerRef.current);
        }
        previewHideTimerRef.current = setTimeout(() => {
            previewHideTimerRef.current = null;
            setPreviewId((prev) => {
                if (prev === id) {
                    previewIdRef.current = null;
                    return null;
                }
                return prev;
            });
        }, PREVIEW_HIDE_GRACE_MS);
    };

    const handleCardClick = (item: MediaDeckItem) => {
        if (!expanded) {
            openDeck();
            return;
        }
        if (item.kind === "product" || item.kind === "model") {
            if (item.fullSrc || item.src) {
                clearPreviewTimers();
                setHoveredId(null);
                setPreviewId(null);
                previewIdRef.current = null;
                setAnchorRect(null);
                setLightboxId(item.id);
            }
            return;
        }
        if (item.onClickNonImage) {
            clearPreviewTimers();
            setHoveredId(null);
            setPreviewId(null);
            previewIdRef.current = null;
            setAnchorRect(null);
            item.onClickNonImage();
        }
    };

    const handleLightboxDelete = () => {
        if (!lightboxItem) return;
        const currentIdx = lightboxIndex;
        const remaining = imageItems.filter((entry) => entry.id !== lightboxItem.id);
        lightboxItem.onRemove();
        if (remaining.length === 0) {
            setLightboxId(null);
        } else {
            const nextIdx = Math.min(currentIdx, remaining.length - 1);
            setLightboxId(remaining[nextIdx].id);
        }
    };

    // Single-row responsive layout calculations
    const totalExpandedSlots = items.length + (canAddImage ? 1 : 0);
    const fitsNaturally =
        totalExpandedSlots <= 1 ||
        (totalExpandedSlots - 1) * EXPANDED_STRIDE_X + CARD_WIDTH + 12 <= laneWidth;
    const activeStrideX = fitsNaturally
        ? EXPANDED_STRIDE_X
        : Math.max(
              MIN_COMPRESSED_STRIDE_X,
              Math.floor((laneWidth - CARD_WIDTH - 12) / Math.max(1, totalExpandedSlots - 1)),
          );
    const isCompressed = totalExpandedSlots > 1 && activeStrideX < CARD_WIDTH + 6;
    const nudgePx =
        expanded && isCompressed && hoveredIndex >= 0
            ? Math.min(CARD_WIDTH + 8 - activeStrideX, 34)
            : 0;

    const getCardX = (index: number) =>
        index * activeStrideX + (hoveredIndex >= 0 && index > hoveredIndex ? nudgePx : 0);

    const addX = items.length * activeStrideX + (hoveredIndex >= 0 ? nudgePx : 0);

    const collapsedDeckWidth =
        items.length <= 1 ? CARD_WIDTH + 10 : items.length === 2 ? CARD_WIDTH + 20 : CARD_WIDTH + 28;
    const showHint = laneWidth >= 280;
    const collapsedAnchorWidth = showHint
        ? Math.min(laneWidth, collapsedDeckWidth + 164)
        : collapsedDeckWidth;
    const expandedStageWidth = Math.max(
        CARD_WIDTH + 12,
        (Math.max(1, totalExpandedSlots) - 1) * activeStrideX + CARD_WIDTH + nudgePx + 12,
    );

    const deckSpring = reduced
        ? { duration: 0 }
        : { type: "spring" as const, stiffness: 380, damping: 34, mass: 0.82 };

    const liftSpring = reduced
        ? { duration: 0 }
        : { type: "spring" as const, stiffness: 520, damping: 34, mass: 0.58 };

    const previewSpring = reduced
        ? { duration: 0 }
        : { type: "spring" as const, stiffness: 460, damping: 36, mass: 0.65 };

    const showHoverPreview = Boolean(
        expanded && isPreviewable(previewItem) && previewIndex >= 0 && anchorRect && !lightboxItem,
    );

    const hoverPreviewStyle = useMemo(() => {
        if (!anchorRect || previewIndex < 0 || typeof window === "undefined") return undefined;
        const cardX =
            previewIndex * activeStrideX +
            (hoveredIndex >= 0 && previewIndex > hoveredIndex ? nudgePx : 0);
        const cardCenterX = anchorRect.left + cardX + CARD_WIDTH / 2;
        const availableAbove = anchorRect.top - PREVIEW_GAP - PREVIEW_MARGIN;
        const placeAbove = availableAbove >= PREVIEW_MIN_ABOVE;
        const availableBelow = window.innerHeight - anchorRect.bottom - PREVIEW_GAP - PREVIEW_MARGIN;
        const size = placeAbove
            ? Math.min(PREVIEW_MAX_SIZE, Math.floor(availableAbove))
            : Math.min(PREVIEW_BELOW_SIZE, Math.max(120, Math.floor(availableBelow)));
        const top = placeAbove
            ? Math.max(PREVIEW_MARGIN, anchorRect.top - PREVIEW_GAP - size)
            : Math.min(window.innerHeight - size - PREVIEW_MARGIN, anchorRect.bottom + PREVIEW_GAP);
        const left = Math.max(
            PREVIEW_MARGIN,
            Math.min(cardCenterX - size / 2, window.innerWidth - size - PREVIEW_MARGIN),
        );
        return { left, top, size, placeAbove };
    }, [anchorRect, previewIndex, activeStrideX, hoveredIndex, nudgePx]);

    const hintSummary = items.length > 1 ? `已添加 ${items.length} 项素材` : "已添加 1 项素材";

    return (
        <>
            <div ref={laneRef} className="swb-stack-lane">
                <div
                    ref={anchorRef}
                    className="swb-stack-anchor"
                    data-expanded={expanded ? "true" : "false"}
                    data-material-paste="product"
                    aria-label={`已添加 ${items.length} 个创作素材`}
                    style={{
                        width: expanded ? expandedStageWidth : collapsedAnchorWidth,
                        zIndex: expanded ? 60 : 10,
                    }}
                    onMouseEnter={openDeck}
                    onMouseLeave={scheduleCloseDeck}
                    onFocus={openDeck}
                    onBlur={(event) => {
                        if (!event.currentTarget.contains(event.relatedTarget as Node | null)) {
                            scheduleCloseDeck();
                        }
                    }}
                >
                    <div
                        className="swb-stack-stage"
                        data-expanded={expanded ? "true" : "false"}
                        style={{
                            width: expanded ? expandedStageWidth : collapsedDeckWidth,
                            height: CARD_HEIGHT,
                        }}
                    >
                        {expanded ? <div className="swb-stack-hit-bridge" aria-hidden="true" /> : null}

                        <AnimatePresence initial={false}>
                            {items.map((item, index) => {
                                const collapsedPose =
                                    items.length === 1
                                        ? SINGLE_COLLAPSED_POSE
                                        : MULTI_COLLAPSED_POSES[index] || OVERFLOW_COLLAPSED_POSE;
                                const cardX = getCardX(index);
                                const isCardHovered = expanded && hoveredId === item.id;
                                const isImage = item.kind === "product" || item.kind === "model";

                                const animateTarget = expanded
                                    ? {
                                          x: cardX,
                                          y: 0,
                                          rotate: 0,
                                          scale: 1,
                                          opacity: 1,
                                      }
                                    : {
                                          x: collapsedPose.x,
                                          y: collapsedPose.y,
                                          rotate: collapsedPose.rotate,
                                          scale: collapsedPose.scale,
                                          opacity: collapsedPose.opacity,
                                      };

                                const zIndex = isCardHovered
                                    ? 45
                                    : expanded
                                      ? 20 + (items.length - Math.min(index, items.length))
                                      : collapsedPose.zIndex;

                                return (
                                    <motion.div
                                        key={item.id}
                                        className={`swb-stack-card${item.kind === "audio" ? " is-audio" : ""}${item.error ? " is-error" : ""}`}
                                        data-material-paste={item.pasteTarget}
                                        data-active={isCardHovered ? "true" : undefined}
                                        data-expanded={expanded ? "true" : undefined}
                                        initial={reduced ? false : { opacity: 0, scale: 0.84, rotate: 0 }}
                                        animate={animateTarget}
                                        exit={reduced ? { opacity: 0 } : { opacity: 0, scale: 0.78, y: 6 }}
                                        transition={{
                                            ...deckSpring,
                                            delay: reduced || !isOpening ? 0 : Math.min(index, 7) * 0.016,
                                        }}
                                        style={{
                                            width: CARD_WIDTH,
                                            height: CARD_HEIGHT,
                                            zIndex,
                                            pointerEvents: !expanded && index >= 3 ? "none" : "auto",
                                        }}
                                        onMouseEnter={() => handleCardEnter(item)}
                                        onMouseLeave={() => handleCardLeave(item.id)}
                                    >
                                        <motion.div
                                            className="swb-stack-card-inner"
                                            animate={{
                                                y: isCardHovered ? -5 : 0,
                                                scale: isCardHovered ? 1.045 : 1,
                                            }}
                                            transition={liftSpring}
                                        >
                                            <button
                                                type="button"
                                                className="swb-stack-card-trigger"
                                                aria-label={isImage ? `放大查看 ${item.name || item.label}` : `查看 ${item.name || item.label}`}
                                                aria-haspopup={isImage ? "dialog" : undefined}
                                                disabled={disabled && item.kind !== "product" && item.kind !== "model"}
                                                onClick={() => handleCardClick(item)}
                                            >
                                                <span className="swb-stack-card-frame">
                                                    {item.kind === "audio" ? (
                                                        <span className="swb-stack-audio-face">
                                                            <Mic className="size-5" />
                                                            <span className="swb-stack-audio-label">{item.label}</span>
                                                        </span>
                                                    ) : item.kind === "video" && item.src ? (
                                                        <video
                                                            src={item.src}
                                                            muted
                                                            playsInline
                                                            preload="metadata"
                                                            onLoadedMetadata={(event) => {
                                                                const el = event.currentTarget;
                                                                if (Number.isFinite(el.duration) && item.onVideoMeta) {
                                                                    item.onVideoMeta({
                                                                        durationMs: Math.round(el.duration * 1000),
                                                                        width: el.videoWidth,
                                                                        height: el.videoHeight,
                                                                    });
                                                                }
                                                            }}
                                                        />
                                                    ) : item.src ? (
                                                        <img src={item.src} alt={item.name || item.label} draggable={false} />
                                                    ) : (
                                                        <span className="swb-stack-audio-face">
                                                            <LoaderCircle className="size-4 animate-spin" />
                                                        </span>
                                                    )}

                                                    {!item.src || item.uploading ? (
                                                        <span className="swb-asset-tile-loading">
                                                            <LoaderCircle className="size-4 animate-spin" />
                                                        </span>
                                                    ) : null}

                                                    {isCardHovered && isImage && item.src ? (
                                                        <span className="swb-stack-zoom-badge" aria-hidden="true">
                                                            <Maximize2 className="size-3.5" />
                                                        </span>
                                                    ) : null}
                                                </span>
                                            </button>

                                            {expanded ? (
                                                <button
                                                    type="button"
                                                    className="swb-stack-remove"
                                                    aria-label={item.removeAriaLabel}
                                                    title={item.removeAriaLabel}
                                                    disabled={disabled}
                                                    onClick={(event) => {
                                                        event.stopPropagation();
                                                        item.onRemove();
                                                    }}
                                                >
                                                    <X className="size-3" strokeWidth={2.5} />
                                                </button>
                                            ) : null}
                                        </motion.div>
                                    </motion.div>
                                );
                            })}
                        </AnimatePresence>

                        {/* 折叠态左上角数量徽标 */}
                        <AnimatePresence>
                            {!expanded && items.length > 1 ? (
                                <motion.span
                                    key="stack-count"
                                    className="swb-stack-count"
                                    initial={reduced ? false : { opacity: 0, scale: 0.7 }}
                                    animate={{ opacity: 1, scale: 1 }}
                                    exit={reduced ? { opacity: 0 } : { opacity: 0, scale: 0.7 }}
                                    transition={{ duration: reduced ? 0 : 0.14 }}
                                    aria-hidden="true"
                                >
                                    {items.length}
                                </motion.span>
                            ) : null}
                        </AnimatePresence>

                        {/* 折叠态右下角圆形 + 按钮 */}
                        <AnimatePresence>
                            {!expanded && canAddImage ? (
                                <motion.button
                                    key="stack-add-circle"
                                    type="button"
                                    className="swb-stack-add-circle"
                                    data-material-paste="product"
                                    aria-label="继续添加图片"
                                    title={addTooltip || "继续添加商品或参考图片"}
                                    disabled={disabled}
                                    initial={reduced ? false : { opacity: 0, scale: 0.7 }}
                                    animate={{ opacity: 1, scale: 1 }}
                                    exit={reduced ? { opacity: 0 } : { opacity: 0, scale: 0.7 }}
                                    whileHover={reduced || disabled ? undefined : { scale: 1.08 }}
                                    whileTap={reduced || disabled ? undefined : { scale: 0.94 }}
                                    transition={{ duration: reduced ? 0 : 0.16, ease: [0.22, 1, 0.36, 1] }}
                                    style={{
                                        left: collapsedDeckWidth - 22,
                                        bottom: -4,
                                    }}
                                    onClick={(event) => {
                                        event.stopPropagation();
                                        onAddImage();
                                    }}
                                >
                                    <Plus className="size-4" strokeWidth={2.4} />
                                </motion.button>
                            ) : null}
                        </AnimatePresence>

                        {/* 展开态尾部对齐 + 卡片槽 */}
                        <AnimatePresence>
                            {expanded && canAddImage ? (
                                <motion.button
                                    key="stack-add-tile"
                                    type="button"
                                    className="swb-stack-add-tile"
                                    data-material-paste="product"
                                    aria-label="继续添加图片"
                                    title={addTooltip || "继续添加商品或参考图片"}
                                    disabled={disabled}
                                    initial={reduced ? false : { opacity: 0, x: Math.max(0, addX - 18), y: 0, rotate: 0, scale: 0.9 }}
                                    animate={{
                                        opacity: 1,
                                        x: addX,
                                        y: addHovered ? -4 : 0,
                                        rotate: 0,
                                        scale: addHovered ? 1.04 : 1,
                                    }}
                                    exit={reduced ? { opacity: 0 } : { opacity: 0, scale: 0.88, x: Math.max(0, addX - 18) }}
                                    transition={
                                        addHovered || !isOpening
                                            ? liftSpring
                                            : {
                                                  ...deckSpring,
                                                  delay: reduced ? 0 : Math.min(items.length, 7) * 0.016,
                                              }
                                    }
                                    style={{ width: CARD_WIDTH, height: CARD_HEIGHT, zIndex: addHovered ? 42 : 18 }}
                                    onMouseEnter={() => {
                                        openDeck();
                                        clearPreviewTimers();
                                        setHoveredId(null);
                                        setPreviewId(null);
                                        previewIdRef.current = null;
                                        setAddHovered(true);
                                    }}
                                    onMouseLeave={() => setAddHovered(false)}
                                    onClick={(event) => {
                                        event.stopPropagation();
                                        onAddImage();
                                    }}
                                >
                                    <Plus className="size-5" strokeWidth={1.9} />
                                </motion.button>
                            ) : null}
                        </AnimatePresence>
                    </div>

                    {/* 折叠态右侧轻量提示文案 */}
                    <AnimatePresence>
                        {!expanded && showHint ? (
                            <motion.div
                                key="stack-hint"
                                className="swb-stack-hint"
                                style={{ left: collapsedDeckWidth + 14 }}
                                initial={reduced ? false : { opacity: 0, x: 8 }}
                                animate={{ opacity: 1, x: 0 }}
                                exit={reduced ? { opacity: 0 } : { opacity: 0, x: 14 }}
                                transition={{ duration: reduced ? 0 : 0.14, ease: [0.22, 1, 0.36, 1] }}
                                aria-hidden="true"
                            >
                                <strong>{hintSummary}</strong>
                                <span>悬停展开管理 · 点击查看大图</span>
                            </motion.div>
                        ) : null}
                    </AnimatePresence>
                </div>
            </div>

            {/* 单实例平滑滑动预览浮层（优先置于卡槽上方，绝不遮挡提示词） */}
            {typeof document !== "undefined"
                ? createPortal(
                      <AnimatePresence>
                          {showHoverPreview && previewItem && hoverPreviewStyle ? (
                              <motion.div
                                  key="swb-stack-hover-preview"
                                  className="swb-stack-hover-preview"
                                  initial={
                                      reduced
                                          ? false
                                          : {
                                                opacity: 0,
                                                scale: 0.92,
                                                y: hoverPreviewStyle.placeAbove ? 8 : -8,
                                                left: hoverPreviewStyle.left,
                                                top: hoverPreviewStyle.top,
                                                width: hoverPreviewStyle.size,
                                                height: hoverPreviewStyle.size,
                                            }
                                  }
                                  animate={{
                                      opacity: 1,
                                      scale: 1,
                                      y: 0,
                                      left: hoverPreviewStyle.left,
                                      top: hoverPreviewStyle.top,
                                      width: hoverPreviewStyle.size,
                                      height: hoverPreviewStyle.size,
                                  }}
                                  exit={
                                      reduced
                                          ? { opacity: 0 }
                                          : {
                                                opacity: 0,
                                                scale: 0.94,
                                                y: hoverPreviewStyle.placeAbove ? 6 : -6,
                                            }
                                  }
                                  transition={previewSpring}
                                  aria-hidden="true"
                              >
                                  {previewItem.kind === "video" ? (
                                      <video key={previewItem.id} src={previewItem.src} muted loop autoPlay playsInline />
                                  ) : (
                                      <img key={previewItem.id} src={previewItem.fullSrc || previewItem.src} alt="" draggable={false} />
                                  )}
                                  <div className="swb-stack-hover-preview-head">
                                      <span>{formatPreviewTitle(previewItem)}</span>
                                  </div>
                              </motion.div>
                          ) : null}
                      </AnimatePresence>,
                      document.body,
                  )
                : null}

            {/* 点击放大 Lightbox 弹窗 */}
            {typeof document !== "undefined"
                ? createPortal(
                      <AnimatePresence>
                          {lightboxItem ? (
                              <motion.div
                                  key="swb-lightbox"
                                  className="swb-lightbox-backdrop"
                                  role="dialog"
                                  aria-modal="true"
                                  aria-label={`预览 ${lightboxItem.name || lightboxItem.label}`}
                                  initial={reduced ? false : { opacity: 0 }}
                                  animate={{ opacity: 1 }}
                                  exit={{ opacity: 0 }}
                                  transition={{ duration: reduced ? 0 : 0.16 }}
                                  onClick={() => setLightboxId(null)}
                              >
                                  <motion.div
                                      className="swb-lightbox-panel"
                                      initial={reduced ? false : { opacity: 0, scale: 0.92, y: 12 }}
                                      animate={{ opacity: 1, scale: 1, y: 0 }}
                                      exit={reduced ? { opacity: 0 } : { opacity: 0, scale: 0.95, y: 8 }}
                                      transition={reduced ? { duration: 0 } : { type: "spring", stiffness: 380, damping: 32 }}
                                      onClick={(event) => event.stopPropagation()}
                                  >
                                      <div className="swb-lightbox-head">
                                          <div className="swb-lightbox-title">
                                              <span className="swb-lightbox-tag">{lightboxItem.label}</span>
                                              <strong title={lightboxItem.name}>{lightboxItem.name || lightboxItem.label}</strong>
                                              {imageItems.length > 1 ? (
                                                  <span className="swb-lightbox-counter">
                                                      {lightboxIndex + 1} / {imageItems.length}
                                                  </span>
                                              ) : null}
                                          </div>
                                          <div className="swb-lightbox-actions">
                                              {!disabled ? (
                                                  <Tooltip title="移除当前素材">
                                                      <button
                                                          type="button"
                                                          className="swb-lightbox-btn is-danger"
                                                          aria-label={lightboxItem.removeAriaLabel}
                                                          onClick={handleLightboxDelete}
                                                      >
                                                          <Trash2 className="size-4" />
                                                          <span>删除</span>
                                                      </button>
                                                  </Tooltip>
                                              ) : null}
                                              <button
                                                  type="button"
                                                  className="swb-lightbox-btn is-close"
                                                  aria-label="关闭预览"
                                                  onClick={() => setLightboxId(null)}
                                              >
                                                  <X className="size-4" />
                                              </button>
                                          </div>
                                      </div>

                                      <div className="swb-lightbox-stage">
                                          {imageItems.length > 1 ? (
                                              <button
                                                  type="button"
                                                  className="swb-lightbox-nav is-prev"
                                                  aria-label="上一张"
                                                  onClick={() => {
                                                      const prev = (lightboxIndex - 1 + imageItems.length) % imageItems.length;
                                                      setLightboxId(imageItems[prev].id);
                                                  }}
                                              >
                                                  <ChevronLeft className="size-5" />
                                              </button>
                                          ) : null}

                                          <motion.img
                                              key={lightboxItem.id}
                                              className="swb-lightbox-image"
                                              src={lightboxItem.fullSrc || lightboxItem.src}
                                              alt={lightboxItem.name || lightboxItem.label}
                                              draggable={false}
                                              initial={reduced ? false : { opacity: 0, scale: 0.96 }}
                                              animate={{ opacity: 1, scale: 1 }}
                                              transition={{ duration: reduced ? 0 : 0.18, ease: [0.22, 1, 0.36, 1] }}
                                          />

                                          {imageItems.length > 1 ? (
                                              <button
                                                  type="button"
                                                  className="swb-lightbox-nav is-next"
                                                  aria-label="下一张"
                                                  onClick={() => {
                                                      const next = (lightboxIndex + 1) % imageItems.length;
                                                      setLightboxId(imageItems[next].id);
                                                  }}
                                              >
                                                  <ChevronRight className="size-5" />
                                              </button>
                                          ) : null}
                                      </div>
                                  </motion.div>
                              </motion.div>
                          ) : null}
                      </AnimatePresence>,
                      document.body,
                  )
                : null}
        </>
    );
}
