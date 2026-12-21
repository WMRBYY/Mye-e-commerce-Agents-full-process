import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { LoaderCircle, Maximize2, Plus, X } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode, type RefObject } from "react";
import { createPortal } from "react-dom";

import { CanvasImagePreview } from "@/components/canvas/media-gallery-preview";
import { useNativeDropState } from "@/hooks/use-native-drop-state";
import {
    COMMERCE_IMAGE_ACCEPT,
    mightContainCommerceImage,
    readCommerceImageTransfer,
    type CommerceImageTransfer,
} from "@/pages/ecommerce/image-transfer";
import type { EcommerceReference } from "@/services/api/ecommerce";
import { resourceFileUrl, resourceStorageKey, resourceVariantUrl } from "@/services/api/resources";
import { hasDetailLongReference } from "./detail-execution";

import "./detail-media-stack.css";

export interface DetailMediaStackProps {
    items: EcommerceReference[];
    label: string;
    max: number;
    required?: boolean;
    expandDirection: "right" | "left";
    boundaryRef: RefObject<HTMLElement | null>;
    scanning?: boolean;
    uploading?: boolean;
    disabled?: boolean;
    onTransfer: (transfer: CommerceImageTransfer) => void;
    onRemove: (resourceId: string) => void;
    onExpandedChange?: (expanded: boolean) => void;
    renderScanOverlay?: () => ReactNode;
}

const CARD_WIDTH = 80;
const CARD_HEIGHT = 96;
const EXPANDED_STRIDE_X = 88;
const MIN_COMPRESSED_STRIDE_X = 34;
const DOCK_PAD_X = 14;
const DOCK_TOP_HEADER = 42;
const DOCK_BOTTOM_PAD = 16;
const CAPTION_GAP = 12;
const CAPTION_HEIGHT = 16;
const DEFAULT_WELL_WIDTH = 220;
const DEFAULT_WELL_HEIGHT = 158;
const DEFAULT_BOUNDARY_WIDTH = 640;

const SINGLE_COLLAPSED_POSE = { x: 0, y: 0, rotate: 0, scale: 1.04, opacity: 1, zIndex: 14 } as const;

const TWO_COLLAPSED_POSES = [
    { x: -6, y: 0, rotate: -3.5, scale: 1, opacity: 1, zIndex: 14 },
    { x: 11, y: 2, rotate: 5.5, scale: 0.95, opacity: 1, zIndex: 13 },
] as const;

const MULTI_COLLAPSED_POSES = [
    { x: -10, y: 0, rotate: -4.5, scale: 1, opacity: 1, zIndex: 14 },
    { x: 3, y: 1, rotate: 2, scale: 0.96, opacity: 1, zIndex: 13 },
    { x: 15, y: 3, rotate: 7.5, scale: 0.92, opacity: 0.96, zIndex: 12 },
] as const;

const OVERFLOW_COLLAPSED_POSE = { x: 18, y: 4, rotate: 9, scale: 0.88, opacity: 0, zIndex: 10 } as const;

const PREVIEW_MAX_SIZE = 176;
const PREVIEW_MIN_ABOVE = 176;
const PREVIEW_BELOW_SIZE = 176;
const PREVIEW_GAP = 10;
const PREVIEW_MARGIN = 16;
const PREVIEW_TOP_SAFE_MARGIN = 112;
const PREVIEW_WARMUP_MS = 220;
const PREVIEW_HIDE_GRACE_MS = 80;
const CLOSE_DEBOUNCE_MS = 200;

const OPAQUE_HASH_NAME_RE =
    /^(?:[0-9a-f]{16,}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})(?:[-_][0-9a-f]+)*(?:\.[a-z0-9]+)?$/i;

function formatPreviewTitle(item: EcommerceReference, index: number, label: string): string {
    const trimmed = (item.name || "").trim();
    if (!trimmed || OPAQUE_HASH_NAME_RE.test(trimmed)) {
        return `${label} ${index + 1}`;
    }
    return trimmed;
}

interface AnchorRect {
    left: number;
    top: number;
    bottom: number;
}

export function DetailMediaStack({
    items,
    label,
    max,
    required = false,
    expandDirection,
    boundaryRef,
    scanning = false,
    uploading = false,
    disabled = false,
    onTransfer,
    onRemove,
    onExpandedChange,
    renderScanOverlay,
}: DetailMediaStackProps) {
    const reduced = useReducedMotion();
    const [expanded, setExpanded] = useState(false);
    const [isOpening, setIsOpening] = useState(false);
    const [hoveredId, setHoveredId] = useState<string | null>(null);
    const [previewId, setPreviewId] = useState<string | null>(null);
    const [addHovered, setAddHovered] = useState(false);
    const [anchorRect, setAnchorRect] = useState<AnchorRect | null>(null);
    const [wellWidth, setWellWidth] = useState(DEFAULT_WELL_WIDTH);
    const [wellHeight, setWellHeight] = useState(DEFAULT_WELL_HEIGHT);
    const [boundaryWidth, setBoundaryWidth] = useState(DEFAULT_BOUNDARY_WIDTH);
    const [lightboxId, setLightboxId] = useState<string | null>(null);
    const [drag, setDrag] = useNativeDropState();

    const wellRef = useRef<HTMLDivElement>(null);
    const stageRef = useRef<HTMLDivElement>(null);
    const inputRef = useRef<HTMLInputElement>(null);
    const closeTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
    const openingTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
    const previewOpenTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
    const previewHideTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
    const expandedRef = useRef(false);
    const previewIdRef = useRef<string | null>(null);
    const onExpandedChangeRef = useRef(onExpandedChange);

    useEffect(() => {
        onExpandedChangeRef.current = onExpandedChange;
    }, [onExpandedChange]);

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
        const node = stageRef.current;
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

    const setExpandedState = useCallback((next: boolean) => {
        if (expandedRef.current !== next) {
            expandedRef.current = next;
            setExpanded(next);
            onExpandedChangeRef.current?.(next);
        }
    }, []);

    const syncWellSizes = useCallback(() => {
        const wellNode = wellRef.current;
        const boundaryNode = boundaryRef.current;
        if (wellNode) {
            if (wellNode.clientWidth > 0) setWellWidth(wellNode.clientWidth);
            if (wellNode.clientHeight > 0) setWellHeight(wellNode.clientHeight);
        }
        if (boundaryNode && boundaryNode.clientWidth > 0) {
            setBoundaryWidth(boundaryNode.clientWidth);
        } else if (wellNode && wellNode.clientWidth > 0) {
            setBoundaryWidth(Math.max(wellNode.clientWidth, DEFAULT_BOUNDARY_WIDTH));
        }
    }, [boundaryRef]);

    const openDeck = useCallback(() => {
        clearCloseTimer();
        syncWellSizes();
        syncAnchorRect();
        if (!expandedRef.current) {
            clearOpeningTimer();
            setIsOpening(true);
            openingTimerRef.current = setTimeout(() => {
                setIsOpening(false);
                openingTimerRef.current = null;
            }, 240);
            setExpandedState(true);
        }
    }, [clearCloseTimer, clearOpeningTimer, setExpandedState, syncAnchorRect, syncWellSizes]);

    const collapseDeckNow = useCallback(() => {
        clearCloseTimer();
        clearOpeningTimer();
        clearPreviewTimers();
        setIsOpening(false);
        setExpandedState(false);
        setHoveredId(null);
        setPreviewId(null);
        previewIdRef.current = null;
        setAddHovered(false);
        setAnchorRect(null);
    }, [clearCloseTimer, clearOpeningTimer, clearPreviewTimers, setExpandedState]);

    const scheduleCloseDeck = useCallback(() => {
        clearCloseTimer();
        closeTimerRef.current = setTimeout(() => {
            collapseDeckNow();
        }, CLOSE_DEBOUNCE_MS);
    }, [clearCloseTimer, collapseDeckNow]);

    // Notify parent on unmount if we were expanded
    useEffect(() => {
        return () => {
            clearCloseTimer();
            clearOpeningTimer();
            clearPreviewTimers();
            if (expandedRef.current) {
                onExpandedChangeRef.current?.(false);
            }
        };
    }, [clearCloseTimer, clearOpeningTimer, clearPreviewTimers]);

    // Observe well width/height and boundary width so stack stays centered and dock stays strictly within Step 1 card width
    useEffect(() => {
        const wellNode = wellRef.current;
        const boundaryNode = boundaryRef.current;
        syncWellSizes();
        if (typeof ResizeObserver === "undefined") return;
        const observer = new ResizeObserver((entries) => {
            for (const entry of entries) {
                const w = entry.contentRect?.width;
                const h = entry.contentRect?.height;
                if (entry.target === wellNode) {
                    if (typeof w === "number" && Number.isFinite(w) && w > 0) setWellWidth(w);
                    if (typeof h === "number" && Number.isFinite(h) && h > 0) setWellHeight(h);
                } else if (entry.target === boundaryNode) {
                    if (typeof w === "number" && Number.isFinite(w) && w > 0) setBoundaryWidth(w);
                }
            }
        });
        if (wellNode) observer.observe(wellNode);
        if (boundaryNode) observer.observe(boundaryNode);
        return () => observer.disconnect();
    }, [boundaryRef, syncWellSizes]);

    const previewIndex = useMemo(
        () => (previewId ? items.findIndex((item) => item.resourceId === previewId) : -1),
        [previewId, items],
    );
    const previewItem = previewIndex >= 0 ? items[previewIndex] : null;

    const hoveredIndex = useMemo(
        () => (hoveredId ? items.findIndex((item) => item.resourceId === hoveredId) : -1),
        [hoveredId, items],
    );

    const lightboxIndex = useMemo(
        () => (lightboxId ? items.findIndex((item) => item.resourceId === lightboxId) : -1),
        [lightboxId, items],
    );
    const lightboxItem = lightboxIndex >= 0 ? items[lightboxIndex] : null;

    // Clear hovered/preview/lightbox state if removed
    useEffect(() => {
        if (hoveredId && !items.some((item) => item.resourceId === hoveredId)) {
            setHoveredId(null);
        }
        if (previewId && !items.some((item) => item.resourceId === previewId)) {
            clearPreviewTimers();
            setPreviewId(null);
            previewIdRef.current = null;
            setAnchorRect(null);
        }
        if (lightboxId && !items.some((item) => item.resourceId === lightboxId)) {
            setLightboxId(null);
        }
    }, [hoveredId, previewId, lightboxId, items, clearPreviewTimers]);

    // Sync floating hover preview position while active
    useEffect(() => {
        if (!expanded || !previewId || lightboxItem) return;
        syncAnchorRect();
        const onViewportChange = () => syncAnchorRect();
        window.addEventListener("scroll", onViewportChange, true);
        window.addEventListener("resize", onViewportChange);
        return () => {
            window.removeEventListener("scroll", onViewportChange, true);
            window.removeEventListener("resize", onViewportChange);
        };
    }, [expanded, previewId, lightboxItem, wellWidth, boundaryWidth, items.length, syncAnchorRect]);

    // Escape key + click outside (for touch devices)
    useEffect(() => {
        if (!expanded || lightboxItem) return;
        const onKey = (event: KeyboardEvent) => {
            if (event.key === "Escape") {
                collapseDeckNow();
            }
        };
        const onPointerDown = (event: PointerEvent) => {
            const target = event.target as Node | null;
            if (target && wellRef.current && !wellRef.current.contains(target)) {
                collapseDeckNow();
            }
        };
        document.addEventListener("keydown", onKey);
        document.addEventListener("pointerdown", onPointerDown);
        return () => {
            document.removeEventListener("keydown", onKey);
            document.removeEventListener("pointerdown", onPointerDown);
        };
    }, [expanded, lightboxItem, collapseDeckNow]);

    const canAdd = items.length < max && !scanning;
    const addDisabled = disabled || scanning || uploading;

    // Single-row layout math (zero horizontal scrollbars ever, even at 14/14 images)
    const maxDockWidth = Math.max(wellWidth, boundaryWidth);
    const totalExpandedSlots = items.length + (canAdd ? 1 : 0);
    const maxInnerWidth = Math.max(CARD_WIDTH, maxDockWidth - DOCK_PAD_X * 2);

    const naturalInnerWidth =
        totalExpandedSlots <= 1
            ? CARD_WIDTH
            : (totalExpandedSlots - 1) * EXPANDED_STRIDE_X + CARD_WIDTH;

    const fitsNaturally = naturalInnerWidth <= maxInnerWidth;
    const activeStrideX =
        totalExpandedSlots <= 1
            ? EXPANDED_STRIDE_X
            : fitsNaturally
              ? EXPANDED_STRIDE_X
              : Math.max(
                    MIN_COMPRESSED_STRIDE_X,
                    Math.min(
                        EXPANDED_STRIDE_X,
                        (maxInnerWidth - CARD_WIDTH) / Math.max(1, totalExpandedSlots - 1),
                    ),
                );

    const isCompressed = totalExpandedSlots > 1 && activeStrideX < CARD_WIDTH + 6;
    const baseInnerWidth =
        totalExpandedSlots <= 1
            ? CARD_WIDTH
            : (totalExpandedSlots - 1) * activeStrideX + CARD_WIDTH;

    // Cap hover parting so dock stays strictly within maxDockWidth
    const maxAllowedNudge = Math.max(0, maxInnerWidth - baseInnerWidth);
    const nudgePx =
        expanded && isCompressed && hoveredIndex >= 0
            ? Math.min(Math.max(0, CARD_WIDTH + 8 - activeStrideX), 38, maxAllowedNudge)
            : 0;

    const getCardX = (index: number) =>
        index * activeStrideX + (hoveredIndex >= 0 && index > hoveredIndex ? nudgePx : 0);

    const addX = items.length * activeStrideX + (hoveredIndex >= 0 ? nudgePx : 0);

    const expandedInnerWidth = baseInnerWidth + nudgePx;
    const expandedDockWidth = Math.min(
        maxDockWidth,
        Math.max(wellWidth, Math.ceil(expandedInnerWidth + DOCK_PAD_X * 2)),
    );
    // Keep inner deck left-padded inside dock, or anchored left/right cleanly
    const dockLeft = expandDirection === "left" ? wellWidth - expandedDockWidth : 0;
    const fanOffsetX = items.length >= 3 ? 3 : items.length === 2 ? 2 : 0;
    const collapsedOriginX = Math.max(20, Math.round((wellWidth - CARD_WIDTH) / 2 - fanOffsetX));
    const collapsedBlockHeight = CARD_HEIGHT + CAPTION_GAP + CAPTION_HEIGHT;
    const collapsedY = Math.max(16, Math.round((wellHeight - collapsedBlockHeight) / 2));
    const dockHeight = DOCK_TOP_HEADER + CARD_HEIGHT + DOCK_BOTTOM_PAD;
    const dockTop = Math.max(0, Math.round((wellHeight - dockHeight) / 2));
    const expandedStageTop = dockTop + DOCK_TOP_HEADER;

    const deckSpring = reduced
        ? { duration: 0 }
        : { type: "spring" as const, stiffness: 380, damping: 34, mass: 0.82 };

    const liftSpring = reduced
        ? { duration: 0 }
        : { type: "spring" as const, stiffness: 520, damping: 34, mass: 0.58 };

    const previewSpring = reduced
        ? { duration: 0 }
        : { type: "spring" as const, stiffness: 460, damping: 36, mass: 0.65 };

    const handleCardEnter = (item: EcommerceReference) => {
        openDeck();
        setAddHovered(false);
        setHoveredId(item.resourceId);
        clearPreviewTimers();

        if (lightboxItem) {
            setPreviewId(null);
            previewIdRef.current = null;
            return;
        }

        if (reduced || previewIdRef.current !== null) {
            setPreviewId(item.resourceId);
            previewIdRef.current = item.resourceId;
            syncAnchorRect();
            return;
        }

        previewOpenTimerRef.current = setTimeout(() => {
            previewOpenTimerRef.current = null;
            setPreviewId(item.resourceId);
            previewIdRef.current = item.resourceId;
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

    const handleCardClick = (item: EcommerceReference) => {
        if (!expanded) {
            openDeck();
            return;
        }
        clearPreviewTimers();
        setHoveredId(null);
        setPreviewId(null);
        previewIdRef.current = null;
        setAnchorRect(null);
        setLightboxId(item.resourceId);
    };

    const handleRemoveClick = (resourceId: string) => {
        clearPreviewTimers();
        setHoveredId(null);
        setPreviewId(null);
        previewIdRef.current = null;
        setAnchorRect(null);
        onRemove(resourceId);
    };

    const triggerUpload = () => {
        if (addDisabled) return;
        inputRef.current?.click();
    };

    const showHoverPreview = Boolean(
        expanded && previewItem && previewIndex >= 0 && anchorRect && !lightboxItem,
    );

    const hoverPreviewStyle = useMemo(() => {
        if (!anchorRect || previewIndex < 0 || typeof window === "undefined") return undefined;
        const cardX = dockLeft + DOCK_PAD_X + getCardX(previewIndex);
        const cardCenterX = anchorRect.left + cardX + CARD_WIDTH / 2;
        const dockScreenTop = anchorRect.top + dockTop;
        const dockScreenBottom = dockScreenTop + dockHeight;
        const availableAbove = dockScreenTop - PREVIEW_GAP - PREVIEW_TOP_SAFE_MARGIN;
        const availableBelow = window.innerHeight - dockScreenBottom - PREVIEW_GAP - PREVIEW_MARGIN;
        const placeAbove = availableAbove >= PREVIEW_MIN_ABOVE && availableAbove >= availableBelow;
        const size = placeAbove
            ? Math.min(PREVIEW_MAX_SIZE, Math.max(120, Math.floor(availableAbove)))
            : Math.min(PREVIEW_BELOW_SIZE, Math.max(120, Math.floor(availableBelow)));
        const top = placeAbove
            ? Math.max(PREVIEW_TOP_SAFE_MARGIN, dockScreenTop - PREVIEW_GAP - size)
            : Math.min(window.innerHeight - size - PREVIEW_MARGIN, dockScreenBottom + PREVIEW_GAP);
        const left = Math.max(
            PREVIEW_MARGIN,
            Math.min(cardCenterX - size / 2, window.innerWidth - size - PREVIEW_MARGIN),
        );
        return { left, top, size, placeAbove };
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [anchorRect, previewIndex, dockLeft, dockTop, dockHeight, activeStrideX, hoveredIndex, nudgePx]);

    const collapsedCaption = uploading
        ? "正在上传图片…"
        : scanning
          ? "正在智能扫描识别…"
          : items.length > 1
            ? `已传 ${items.length} 张 · 悬停展开`
            : "悬停管理 · 点击放大";

    const previewIsLong = previewItem ? hasDetailLongReference([previewItem]) : false;

    return (
        <>
            <div
                ref={wellRef}
                className="sdx-stack-well"
                data-expanded={expanded ? "true" : "false"}
                data-required={required || undefined}
                data-drag={drag || undefined}
                data-scanning={scanning || undefined}
                aria-label={`${label}，已添加 ${items.length} 张`}
                onMouseEnter={openDeck}
                onMouseLeave={scheduleCloseDeck}
                onFocus={openDeck}
                onBlur={(event) => {
                    if (!event.currentTarget.contains(event.relatedTarget as Node | null)) {
                        scheduleCloseDeck();
                    }
                }}
                onDragOver={(event) => {
                    if (!mightContainCommerceImage(event.dataTransfer)) return;
                    event.preventDefault();
                    if (!addDisabled && canAdd) setDrag(true);
                }}
                onDragLeave={(event) => {
                    if (!event.currentTarget.contains(event.relatedTarget as Node | null)) {
                        setDrag(false);
                    }
                }}
                onDrop={(event) => {
                    event.preventDefault();
                    event.stopPropagation();
                    setDrag(false);
                    if (!addDisabled && canAdd) {
                        onTransfer(readCommerceImageTransfer(event.dataTransfer));
                    }
                }}
            >
                <input
                    ref={inputRef}
                    type="file"
                    accept={COMMERCE_IMAGE_ACCEPT}
                    multiple
                    hidden
                    aria-label={`添加${label}`}
                    onChange={(event) => {
                        onTransfer({ files: Array.from(event.target.files || []) });
                        event.target.value = "";
                    }}
                />

                <div
                    ref={stageRef}
                    className="sdx-stack-stage"
                    data-expanded={expanded ? "true" : "false"}
                    data-direction={expandDirection}
                >
                    {expanded ? (
                        <div
                            className="sdx-stack-hit-bridge"
                            aria-hidden="true"
                            style={{
                                left: dockLeft - 12,
                                width: expandedDockWidth + 24,
                                top: dockTop - 12,
                                height: dockHeight + 24,
                            }}
                        />
                    ) : null}

                    {/* 展开态毛玻璃浮层底座（绝对定位，严格限制在 Step 1 宽度内） */}
                    <AnimatePresence>
                        {expanded ? (
                            <motion.div
                                key="sdx-stack-dock-bg"
                                className="sdx-stack-dock-bg"
                                data-direction={expandDirection}
                                data-dock-top={dockTop}
                                initial={reduced ? false : { opacity: 0, scale: 0.97 }}
                                animate={{
                                    opacity: 1,
                                    scale: 1,
                                    left: dockLeft,
                                    top: dockTop,
                                    width: expandedDockWidth,
                                    height: dockHeight,
                                }}
                                exit={reduced ? { opacity: 0 } : { opacity: 0, scale: 0.97 }}
                                transition={deckSpring}
                                style={{
                                    top: dockTop,
                                    transformOrigin: expandDirection === "left" ? "right center" : "left center",
                                }}
                            >
                                <div className="sdx-stack-dock-head">
                                    <strong>
                                        {label} · {items.length} / {max} 张
                                    </strong>
                                    <span>{scanning ? "识别扫描中" : "点击放大 · 拖入续传"}</span>
                                </div>
                            </motion.div>
                        ) : null}
                    </AnimatePresence>

                    {/* 折叠态底部的轻提示文案 */}
                    <AnimatePresence>
                        {!expanded ? (
                            <motion.div
                                key="sdx-stack-caption"
                                className="sdx-stack-caption"
                                style={{ top: collapsedY + CARD_HEIGHT + CAPTION_GAP }}
                                initial={reduced ? false : { opacity: 0, y: 4 }}
                                animate={{ opacity: 1, y: 0 }}
                                exit={reduced ? { opacity: 0 } : { opacity: 0, y: 4 }}
                                transition={{ duration: reduced ? 0 : 0.14, ease: [0.22, 1, 0.36, 1] }}
                                aria-hidden="true"
                            >
                                {collapsedCaption}
                            </motion.div>
                        ) : null}
                    </AnimatePresence>

                    {/* 卡片组（纯 GPU transform 弹簧驱动，折叠扇形 -> 展开单行） */}
                    <AnimatePresence initial={false}>
                        {items.map((item, index) => {
                            const collapsedPose =
                                items.length === 1
                                    ? SINGLE_COLLAPSED_POSE
                                    : items.length === 2
                                      ? TWO_COLLAPSED_POSES[index] || OVERFLOW_COLLAPSED_POSE
                                      : MULTI_COLLAPSED_POSES[index] || OVERFLOW_COLLAPSED_POSE;

                            const isCardHovered = expanded && hoveredId === item.resourceId;
                            const isLong = hasDetailLongReference([item]);

                            const animateTarget = expanded
                                ? {
                                      x: dockLeft + DOCK_PAD_X + getCardX(index),
                                      y: expandedStageTop,
                                      rotate: 0,
                                      scale: 1,
                                      opacity: 1,
                                  }
                                : {
                                      x: collapsedOriginX + collapsedPose.x,
                                      y: collapsedY + collapsedPose.y,
                                      rotate: collapsedPose.rotate,
                                      scale: collapsedPose.scale,
                                      opacity: collapsedPose.opacity,
                                  };

                            const zIndex = isCardHovered
                                ? 45
                                : expanded
                                  ? 20 + (items.length - Math.min(index, items.length))
                                  : collapsedPose.zIndex;

                            const title = formatPreviewTitle(item, index, label);

                            return (
                                <motion.div
                                    key={item.resourceId}
                                    className="sdx-stack-card"
                                    data-active={isCardHovered ? "true" : undefined}
                                    data-expanded={expanded ? "true" : undefined}
                                    data-long={isLong || undefined}
                                    data-scanning={scanning || undefined}
                                    data-card-x={expanded ? Math.round(dockLeft + DOCK_PAD_X + getCardX(index)) : Math.round(collapsedOriginX + collapsedPose.x)}
                                    data-card-y={expanded ? Math.round(expandedStageTop) : Math.round(collapsedY + collapsedPose.y)}
                                    initial={
                                        reduced
                                            ? false
                                            : {
                                                  opacity: 0,
                                                  scale: 0.84,
                                                  x: collapsedOriginX + collapsedPose.x,
                                                  y: collapsedY + 6,
                                              }
                                    }
                                    animate={animateTarget}
                                    exit={reduced ? { opacity: 0 } : { opacity: 0, scale: 0.78, y: collapsedY + 8 }}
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
                                    onMouseLeave={() => handleCardLeave(item.resourceId)}
                                >
                                    <motion.div
                                        className="sdx-stack-card-inner"
                                        animate={{
                                            y: isCardHovered ? -4 : 0,
                                            scale: isCardHovered ? 1.03 : 1,
                                        }}
                                        transition={liftSpring}
                                    >
                                        <button
                                            type="button"
                                            className="sdx-stack-card-trigger"
                                            aria-label={`放大查看${item.name || `${label} ${index + 1}`}`}
                                            aria-haspopup="dialog"
                                            onClick={() => handleCardClick(item)}
                                        >
                                            <span className="sdx-stack-card-frame">
                                                <img
                                                    src={resourceVariantUrl(item.resourceId, "thumbnail")}
                                                    alt={title}
                                                    draggable={false}
                                                    onError={(event) => {
                                                        const img = event.currentTarget;
                                                        if (img.dataset.fallbackApplied === "1") return;
                                                        img.dataset.fallbackApplied = "1";
                                                        img.src = resourceFileUrl(item.resourceId);
                                                    }}
                                                />
                                                {scanning ? renderScanOverlay?.() : null}
                                                {isCardHovered && !scanning ? (
                                                    <span className="sdx-stack-zoom-badge" aria-hidden="true">
                                                        <Maximize2 className="size-3.5" />
                                                    </span>
                                                ) : null}
                                            </span>
                                        </button>

                                        {expanded ? (
                                            <button
                                                type="button"
                                                className="sdx-stack-remove"
                                                aria-label={`移除${item.name || `图片 ${index + 1}`}`}
                                                title={`移除${item.name || `图片 ${index + 1}`}`}
                                                disabled={disabled || scanning}
                                                onClick={(event) => {
                                                    event.stopPropagation();
                                                    handleRemoveClick(item.resourceId);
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
                                key="sdx-stack-count"
                                className="sdx-stack-count"
                                initial={reduced ? false : { opacity: 0, scale: 0.7 }}
                                animate={{ opacity: 1, scale: 1 }}
                                exit={reduced ? { opacity: 0 } : { opacity: 0, scale: 0.7 }}
                                transition={{ duration: reduced ? 0 : 0.14 }}
                                style={{
                                    left: collapsedOriginX - 16,
                                    top: collapsedY - 10,
                                }}
                                aria-hidden="true"
                            >
                                {items.length}
                            </motion.span>
                        ) : null}
                    </AnimatePresence>

                    {/* 折叠态右下角圆形 + 按钮 */}
                    <AnimatePresence>
                        {!expanded && canAdd ? (
                            <motion.button
                                key="sdx-stack-add-circle"
                                type="button"
                                className="sdx-stack-add-circle"
                                aria-label={`添加${label}`}
                                title={`点击或拖入添加${label}（${items.length} / ${max}）`}
                                disabled={addDisabled}
                                initial={reduced ? false : { opacity: 0, scale: 0.7 }}
                                animate={{ opacity: 1, scale: 1 }}
                                exit={reduced ? { opacity: 0 } : { opacity: 0, scale: 0.7 }}
                                whileHover={reduced || addDisabled ? undefined : { scale: 1.09 }}
                                whileTap={reduced || addDisabled ? undefined : { scale: 0.94 }}
                                transition={{ duration: reduced ? 0 : 0.16, ease: [0.22, 1, 0.36, 1] }}
                                style={{
                                    left: collapsedOriginX + CARD_WIDTH - (items.length > 1 ? 4 : 10),
                                    top: collapsedY + CARD_HEIGHT - 20,
                                }}
                                onClick={(event) => {
                                    event.stopPropagation();
                                    triggerUpload();
                                }}
                            >
                                {uploading ? <LoaderCircle className="size-3.5 animate-spin" /> : <Plus className="size-4" strokeWidth={2.4} />}
                            </motion.button>
                        ) : null}
                    </AnimatePresence>

                    {/* 展开态尾部 + 卡片槽 */}
                    <AnimatePresence>
                        {expanded && canAdd ? (
                            <motion.button
                                key="sdx-stack-add-tile"
                                type="button"
                                className="sdx-stack-add-tile"
                                aria-label={`添加${label}`}
                                title={`点击或拖入添加${label}（${items.length} / ${max}）`}
                                disabled={addDisabled}
                                initial={
                                    reduced
                                        ? false
                                        : {
                                              opacity: 0,
                                              x: dockLeft + DOCK_PAD_X + Math.max(0, addX - 18),
                                              y: expandedStageTop,
                                              scale: 0.9,
                                          }
                                }
                                animate={{
                                    opacity: 1,
                                    x: dockLeft + DOCK_PAD_X + addX,
                                    y: expandedStageTop + (addHovered ? -3 : 0),
                                    scale: addHovered ? 1.03 : 1,
                                }}
                                exit={
                                    reduced
                                        ? { opacity: 0 }
                                        : {
                                              opacity: 0,
                                              scale: 0.88,
                                              x: dockLeft + DOCK_PAD_X + Math.max(0, addX - 18),
                                          }
                                }
                                transition={
                                    addHovered || !isOpening
                                        ? liftSpring
                                        : {
                                              ...deckSpring,
                                              delay: reduced ? 0 : Math.min(items.length, 7) * 0.016,
                                          }
                                }
                                style={{
                                    width: CARD_WIDTH,
                                    height: CARD_HEIGHT,
                                    zIndex: addHovered ? 42 : 18,
                                }}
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
                                    triggerUpload();
                                }}
                            >
                                {uploading ? <LoaderCircle className="size-5 animate-spin" /> : <Plus className="size-5" strokeWidth={1.9} />}
                                <span>{uploading ? "上传中" : "继续添加"}</span>
                            </motion.button>
                        ) : null}
                    </AnimatePresence>
                </div>
            </div>

            {/* 单实例平滑滑动高清悬浮预览（Portal 到 body，绝不遮挡表单） */}
            {typeof document !== "undefined"
                ? createPortal(
                      <AnimatePresence>
                          {showHoverPreview && previewItem && hoverPreviewStyle ? (
                              <motion.div
                                  key="sdx-stack-hover-preview"
                                  className="sdx-stack-hover-preview"
                                  data-placement={hoverPreviewStyle.placeAbove ? "above" : "below"}
                                  data-long={previewIsLong || undefined}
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
                                  <img
                                      key={previewItem.resourceId}
                                      src={resourceFileUrl(previewItem.resourceId)}
                                      alt=""
                                      draggable={false}
                                      onError={(event) => {
                                          const img = event.currentTarget;
                                          if (img.dataset.fallbackApplied === "1") return;
                                          img.dataset.fallbackApplied = "1";
                                          img.src = resourceVariantUrl(previewItem.resourceId, "thumbnail");
                                      }}
                                  />
                                  <div className="sdx-stack-hover-preview-head">
                                      <span>{formatPreviewTitle(previewItem, previewIndex, label)}</span>
                                  </div>
                              </motion.div>
                          ) : null}
                      </AnimatePresence>,
                      document.body,
                  )
                : null}

            {/* 点击放大：沿用画布全功能预览弹窗 */}
            {lightboxItem ? (
                <CanvasImagePreview
                    storageKey={resourceStorageKey(lightboxItem.resourceId)}
                    previewSrc={resourceVariantUrl(lightboxItem.resourceId, "thumbnail")}
                    alt={lightboxItem.name || `${label} ${lightboxIndex + 1}`}
                    navigation={{
                        index: lightboxIndex,
                        total: items.length,
                        onPrevious: () =>
                            setLightboxId(items[(lightboxIndex - 1 + items.length) % items.length].resourceId),
                        onNext: () => setLightboxId(items[(lightboxIndex + 1) % items.length].resourceId),
                    }}
                    onClose={() => setLightboxId(null)}
                />
            ) : null}
        </>
    );
}
