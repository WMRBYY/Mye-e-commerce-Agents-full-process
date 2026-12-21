import { Popover } from "antd";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import {
    Check,
    ChevronDown,
    ChevronRight,
    ChevronUp,
    Copy,
    Heart,
    ImagePlus,
    Info,
    LayoutGrid,
    LoaderCircle,
    Sparkles,
    X,
} from "lucide-react";
import { useEffect, useState, type MouseEvent } from "react";
import { createPortal } from "react-dom";

import { BrandLogoFrame } from "@/components/brand/brand-logo";
import { useAppearanceStore } from "@/stores/use-appearance-store";

import {
    HOME_IMAGE_CATEGORY_LABEL,
    showcaseAssetUrl,
    type HomeShowcaseImage,
} from "./shop-home-showcase-data";

export type ShopHomeImageModalProps = {
    items: HomeShowcaseImage[];
    activeIndex: number;
    likedIds: ReadonlySet<string>;
    resolvedModelLabel: string;
    resolvedRatio: string;
    resolvedResolution: string;
    busyAction?: "" | "ref" | "canvas";
    onClose: () => void;
    onNavigate: (nextIndex: number) => void;
    onToggleLike: (id: string) => void;
    onCopyPrompt: (item: HomeShowcaseImage) => void;
    onMakeSameStyle: (item: HomeShowcaseImage, sourceRect: DOMRect | null) => void;
    onUseAsReference: (item: HomeShowcaseImage, sourceRect: DOMRect | null) => void;
    onEditInCanvas: (item: HomeShowcaseImage) => void;
};

export function ShopHomeImageModal({
    items,
    activeIndex,
    likedIds,
    resolvedModelLabel,
    resolvedRatio,
    resolvedResolution,
    busyAction = "",
    onClose,
    onNavigate,
    onToggleLike,
    onCopyPrompt,
    onMakeSameStyle,
    onUseAsReference,
    onEditInCanvas,
}: ShopHomeImageModalProps) {
    const reduced = useReducedMotion();
    const brand = useAppearanceStore((state) => state.appearance.brandName) || "MeiyeAI";
    const [copied, setCopied] = useState(false);

    const open = activeIndex >= 0 && activeIndex < items.length;
    const item = open ? items[activeIndex] : null;
    const hasPrev = activeIndex > 0;
    const hasNext = activeIndex >= 0 && activeIndex < items.length - 1;
    const liked = item ? likedIds.has(item.id) : false;

    useEffect(() => {
        if (!open) return;
        const onKey = (event: KeyboardEvent) => {
            if (event.key === "Escape") {
                event.preventDefault();
                onClose();
            } else if ((event.key === "ArrowUp" || event.key === "ArrowLeft") && hasPrev) {
                event.preventDefault();
                onNavigate(activeIndex - 1);
            } else if ((event.key === "ArrowDown" || event.key === "ArrowRight") && hasNext) {
                event.preventDefault();
                onNavigate(activeIndex + 1);
            }
        };
        document.addEventListener("keydown", onKey);
        const prevOverflow = document.body.style.overflow;
        document.body.style.overflow = "hidden";
        return () => {
            document.removeEventListener("keydown", onKey);
            document.body.style.overflow = prevOverflow;
        };
    }, [open, activeIndex, hasPrev, hasNext, onClose, onNavigate]);

    useEffect(() => {
        setCopied(false);
    }, [activeIndex]);

    if (typeof document === "undefined") return null;

    const handleCopy = () => {
        if (!item) return;
        onCopyPrompt(item);
        setCopied(true);
        window.setTimeout(() => setCopied(false), 1800);
    };

    const handleSameStyleClick = (event: MouseEvent<HTMLButtonElement>) => {
        if (!item) return;
        const promptEl = event.currentTarget.closest(".sh-img-modal-panel")?.querySelector(".sh-img-modal-prompt");
        const rect = (promptEl ?? event.currentTarget).getBoundingClientRect();
        onMakeSameStyle(item, rect);
    };

    const handleRefClick = () => {
        if (!item) return;
        const artEl = document.querySelector(".sh-img-modal-art");
        onUseAsReference(item, artEl ? artEl.getBoundingClientRect() : null);
    };

    return createPortal(
        <AnimatePresence>
            {item ? (
                <motion.div
                    key="sh-img-modal-backdrop"
                    className="sh-img-modal-backdrop"
                    role="dialog"
                    aria-modal="true"
                    aria-label={item.title}
                    initial={reduced ? false : { opacity: 0 }}
                    animate={{ opacity: 1 }}
                    exit={{ opacity: 0 }}
                    transition={{ duration: 0.22 }}
                    onMouseDown={(event) => {
                        if (event.target === event.currentTarget && !busyAction) onClose();
                    }}
                >
                    <motion.div
                        className="sh-img-modal"
                        initial={reduced ? false : { opacity: 0, scale: 0.94, y: 18, filter: "blur(6px)" }}
                        animate={{ opacity: 1, scale: 1, y: 0, filter: "blur(0px)" }}
                        exit={reduced ? { opacity: 0 } : { opacity: 0, scale: 0.96, y: 12 }}
                        transition={{ type: "spring", stiffness: 360, damping: 32 }}
                    >
                        {/* 左侧大图展示舞台 */}
                        <div className="sh-img-modal-stage">
                            <img
                                className="sh-img-modal-ambient"
                                src={showcaseAssetUrl(item.imagePath)}
                                alt=""
                                aria-hidden
                            />
                            <div className="sh-img-modal-art-wrap">
                                <AnimatePresence mode="wait" initial={false}>
                                    <motion.img
                                        key={item.id}
                                        className="sh-img-modal-art"
                                        src={showcaseAssetUrl(item.imagePath)}
                                        alt={item.title}
                                        width={item.width}
                                        height={item.height}
                                        initial={reduced ? false : { opacity: 0, scale: 0.965, y: 10 }}
                                        animate={{ opacity: 1, scale: 1, y: 0 }}
                                        exit={reduced ? { opacity: 0 } : { opacity: 0, scale: 0.97, y: -10 }}
                                        transition={{ duration: 0.24, ease: [0.22, 1, 0.36, 1] }}
                                    />
                                </AnimatePresence>
                            </div>

                            <span className="sh-img-modal-counter">
                                {activeIndex + 1} / {items.length}
                            </span>

                            <div className="sh-img-modal-nav" aria-label="切换作品">
                                <button
                                    type="button"
                                    disabled={!hasPrev}
                                    onClick={() => hasPrev && onNavigate(activeIndex - 1)}
                                    aria-label="上一张"
                                    title="上一张 (↑)"
                                >
                                    <ChevronUp className="size-4" />
                                </button>
                                <button
                                    type="button"
                                    disabled={!hasNext}
                                    onClick={() => hasNext && onNavigate(activeIndex + 1)}
                                    aria-label="下一张"
                                    title="下一张 (↓)"
                                >
                                    <ChevronDown className="size-4" />
                                </button>
                            </div>
                        </div>

                        {/* 右侧作品详情 & 真实操作栏（还原图2 & 图3） */}
                        <aside className="sh-img-modal-panel">
                            <header className="sh-img-modal-head">
                                <div className="sh-img-modal-brand">
                                    <span className="sh-img-modal-brand-icon">
                                        <BrandLogoFrame
                                            className="grid place-items-center"
                                            logoClassName="size-4 object-contain"
                                            fallback={<Sparkles className="size-3.5 text-lime-400" />}
                                        />
                                    </span>
                                    <strong>{brand}</strong>
                                </div>
                                <div className="sh-img-modal-head-actions">
                                    <button
                                        type="button"
                                        className="sh-modal-pill-btn"
                                        data-active={liked || undefined}
                                        onClick={() => onToggleLike(item.id)}
                                        aria-pressed={liked}
                                        aria-label={liked ? "取消点赞" : "点赞"}
                                    >
                                        <Heart className="size-3.5" fill={liked ? "currentColor" : "none"} />
                                        <span>{item.likes + (liked ? 1 : 0)}</span>
                                    </button>
                                    <button
                                        type="button"
                                        className="sh-modal-icon-btn"
                                        onClick={onClose}
                                        disabled={Boolean(busyAction)}
                                        aria-label="关闭弹窗"
                                    >
                                        <X className="size-4" />
                                    </button>
                                </div>
                            </header>

                            <h2 className="sh-img-modal-title">{item.title}</h2>
                            <div className="sh-img-modal-meta">
                                <span>{item.date}</span>
                                <i className="sh-img-modal-meta-dot" aria-hidden />
                                <span>内容由 AI 生成</span>
                            </div>

                            <div className="sh-img-modal-prompt-wrap">
                                <div className="sh-img-modal-prompt-head">
                                    <span>图片提示词</span>
                                    <button type="button" className="sh-copy-mini" onClick={handleCopy}>
                                        {copied ? <Check className="size-3" /> : <Copy className="size-3" />}
                                        {copied ? "已复制" : "复制"}
                                    </button>
                                </div>
                                <div className="sh-img-modal-prompt">{item.prompt}</div>
                            </div>

                            {/* 参考图 · 模型 · 比例 · 分辨率 · 更多（还原图3） */}
                            <div className="sh-img-modal-params">
                                <Popover
                                    trigger={["hover", "click"]}
                                    placement="topLeft"
                                    arrow={false}
                                    content={
                                        <div className="sh-ref-popover-card">
                                            <img src={showcaseAssetUrl(item.refThumbPath)} alt="参考图预览" />
                                            <p>示例参考构图。点击「做同款」时会自动同步提示词与参数，您可自行上传专属商品图作为参考。</p>
                                        </div>
                                    }
                                >
                                    <button type="button" className="sh-param-ref">
                                        <img src={showcaseAssetUrl(item.refThumbPath)} alt="" />
                                        <span>智能参考</span>
                                    </button>
                                </Popover>
                                <i className="sh-param-sep" aria-hidden />
                                <span>{resolvedModelLabel || item.modelLabel}</span>
                                <i className="sh-param-sep" aria-hidden />
                                <span>{resolvedRatio || item.aspectRatio}</span>
                                <i className="sh-param-sep" aria-hidden />
                                <span>{resolvedResolution || item.resolution}</span>
                                <i className="sh-param-sep" aria-hidden />
                                <Popover
                                    trigger={["hover", "click"]}
                                    placement="topRight"
                                    arrow={false}
                                    content={
                                        <div className="sh-ref-popover-card" style={{ width: 236 }}>
                                            <div style={{ display: "grid", gap: 6, fontSize: 12 }}>
                                                <div><strong>分类：</strong>{HOME_IMAGE_CATEGORY_LABEL[item.category]}</div>
                                                <div><strong>尺寸：</strong>{item.width} × {item.height} px</div>
                                                <div><strong>提示词长度：</strong>{item.prompt.length} 字</div>
                                                <div><strong>来源：</strong>{item.sourceLabel}</div>
                                                {item.credit ? <div><strong>作者：</strong>{item.credit}</div> : null}
                                            </div>
                                        </div>
                                    }
                                >
                                    <button type="button" className="sh-param-more">
                                        <span>更多</span>
                                        <Info className="size-3.5" />
                                    </button>
                                </Popover>
                            </div>

                            {/* 真实功能按钮组（还原图3） */}
                            <div className="sh-img-modal-actions">
                                <motion.button
                                    type="button"
                                    className="sh-btn-same-style"
                                    onClick={handleSameStyleClick}
                                    disabled={Boolean(busyAction)}
                                    whileTap={reduced ? undefined : { scale: 0.98 }}
                                >
                                    <Sparkles className="size-4" />
                                    <span>做同款</span>
                                </motion.button>

                                <div className="sh-img-modal-sub-actions">
                                    <motion.button
                                        type="button"
                                        className="sh-btn-secondary-action"
                                        onClick={handleRefClick}
                                        disabled={Boolean(busyAction)}
                                        whileTap={reduced ? undefined : { scale: 0.97 }}
                                    >
                                        {busyAction === "ref" ? (
                                            <LoaderCircle className="size-3.5 animate-spin" />
                                        ) : (
                                            <ImagePlus className="size-3.5" />
                                        )}
                                        <span>用作参考图</span>
                                    </motion.button>
                                    <motion.button
                                        type="button"
                                        className="sh-btn-secondary-action"
                                        onClick={() => onEditInCanvas(item)}
                                        disabled={Boolean(busyAction)}
                                        whileTap={reduced ? undefined : { scale: 0.97 }}
                                    >
                                        {busyAction === "canvas" ? (
                                            <LoaderCircle className="size-3.5 animate-spin" />
                                        ) : (
                                            <LayoutGrid className="size-3.5" />
                                        )}
                                        <span>在画布中编辑</span>
                                        <ChevronRight className="size-3.5 opacity-70" />
                                    </motion.button>
                                </div>
                            </div>
                        </aside>
                    </motion.div>
                </motion.div>
            ) : null}
        </AnimatePresence>,
        document.body,
    );
}
