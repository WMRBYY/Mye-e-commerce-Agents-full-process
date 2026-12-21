import { AnimatePresence, LayoutGroup, motion, useReducedMotion } from "motion/react";
import { ArrowUp, Check, ChevronDown, Crop, Download, Maximize2, Minimize2, Plus, Sparkles, X } from "lucide-react";
import {
    useCallback,
    useEffect,
    useId,
    useLayoutEffect,
    useRef,
    useState,
    type ButtonHTMLAttributes,
    type CSSProperties,
    type PointerEvent as ReactPointerEvent,
    type ReactNode,
} from "react";
import { createPortal } from "react-dom";

import { BrandLogoFrame } from "@/components/brand/brand-logo";
import { CommerceModeGlyph } from "@/components/mode/commerce-rail-icon";
import { PlatformBadgeIcon } from "@/pages/marketing/platform-icons";

/* ==================== 1. 电商模式品牌徽标（Logo + 电商星芒购物袋） ==================== */
export function MarketingBrandLogo({ onClick }: { onClick?: () => void }) {
    return (
        <button
            type="button"
            className="mkt-brand-btn"
            onClick={onClick}
            title="MeiyeAI 电商营销工作台"
        >
            <span className="mkt-brand-mark">
                <BrandLogoFrame
                    className="mkt-brand-frame"
                    logoClassName="size-5 object-contain"
                    alt="MeiyeAI"
                    fallback={<CommerceModeGlyph className="size-4.5" />}
                />
                <span className="mkt-brand-commerce-badge" aria-hidden="true">
                    <CommerceModeGlyph className="size-2.5" />
                </span>
            </span>
            <span className="mkt-brand-word">
                美夜<i>营销</i>
            </span>
        </button>
    );
}

/* ==================== 2. 电商模式特色浮层下拉框（彻底替代原生下拉框） ==================== */
export type MarketingDropdownOption<T extends string = string> = {
    value: T;
    label: ReactNode;
    textLabel?: string;
    description?: string;
    icon?: ReactNode;
    badge?: ReactNode;
    disabled?: boolean;
};

type DropdownPlace = {
    left: number;
    top?: number;
    bottom?: number;
    width: number;
    maxHeight: number;
    up: boolean;
    origin: string;
};

export function MarketingDropdown<T extends string = string>({
    value,
    options,
    onChange,
    placeholder = "请选择",
    prefixIcon,
    prefixLabel,
    tone,
    align = "start",
    placement = "bottom",
    width,
    fullWidth = false,
    compact = false,
    disabled = false,
    ariaLabel,
    className = "",
}: {
    value: T;
    options: MarketingDropdownOption<T>[];
    onChange: (next: T) => void;
    placeholder?: string;
    prefixIcon?: ReactNode;
    prefixLabel?: string;
    tone?: "default" | "accent";
    align?: "start" | "end";
    placement?: "top" | "bottom";
    width?: number;
    fullWidth?: boolean;
    compact?: boolean;
    disabled?: boolean;
    ariaLabel?: string;
    className?: string;
}) {
    const [open, setOpen] = useState(false);
    const [portalReady, setPortalReady] = useState(false);
    const [place, setPlace] = useState<DropdownPlace | null>(null);
    const rootRef = useRef<HTMLDivElement>(null);
    const panelRef = useRef<HTMLDivElement>(null);
    const triggerRef = useRef<HTMLButtonElement>(null);
    const panelId = useId();
    const reduced = useReducedMotion();

    useEffect(() => {
        setPortalReady(true);
    }, []);

    const selected = options.find((opt) => opt.value === value) || null;

    const measure = useCallback(() => {
        const rect = rootRef.current?.getBoundingClientRect();
        if (!rect) return;
        const gap = 8;
        const desiredWidth = Math.max(width || 0, fullWidth ? rect.width : Math.max(rect.width, 196));
        const panelWidth = Math.min(desiredWidth, Math.max(160, window.innerWidth - 24));
        const above = rect.top - gap - 12;
        const below = window.innerHeight - rect.bottom - gap - 12;
        const contentHeight = Math.min(panelRef.current?.scrollHeight || 320, 420);
        const up =
            placement === "top"
                ? above >= Math.min(contentHeight, 200) || above > below
                : below < Math.min(contentHeight, 200) && above > below;

        let left = align === "end" ? rect.right - panelWidth : rect.left;
        left = Math.max(12, Math.min(window.innerWidth - panelWidth - 12, left));

        setPlace(
            up
                ? {
                      left,
                      bottom: window.innerHeight - rect.top + gap,
                      width: panelWidth,
                      maxHeight: Math.max(120, Math.min(420, above)),
                      up: true,
                      origin: align === "end" ? "bottom right" : "bottom left",
                  }
                : {
                      left,
                      top: rect.bottom + gap,
                      width: panelWidth,
                      maxHeight: Math.max(120, Math.min(420, below)),
                      up: false,
                      origin: align === "end" ? "top right" : "top left",
                  },
        );
    }, [align, fullWidth, placement, width]);

    useLayoutEffect(() => {
        if (!open) return;
        measure();
        const raf = requestAnimationFrame(measure);
        return () => cancelAnimationFrame(raf);
    }, [measure, open]);

    useEffect(() => {
        if (!open) return;
        const handleOutside = (event: PointerEvent) => {
            const target = event.target as Node;
            if (rootRef.current?.contains(target) || panelRef.current?.contains(target)) return;
            setOpen(false);
        };
        const handleEscape = (event: KeyboardEvent) => {
            if (event.key !== "Escape") return;
            event.stopPropagation();
            setOpen(false);
            triggerRef.current?.focus();
        };
        document.addEventListener("pointerdown", handleOutside);
        document.addEventListener("keydown", handleEscape);
        window.addEventListener("resize", measure);
        window.addEventListener("scroll", measure, true);
        return () => {
            document.removeEventListener("pointerdown", handleOutside);
            document.removeEventListener("keydown", handleEscape);
            window.removeEventListener("resize", measure);
            window.removeEventListener("scroll", measure, true);
        };
    }, [measure, open]);

    const offset = place?.up ? 8 : -8;
    const panelStyle: CSSProperties = {
        position: "fixed",
        zIndex: 1600,
        width: place?.width ?? width ?? 210,
        maxWidth: "calc(100vw - 24px)",
        left: place?.left ?? -9999,
        top: place?.top,
        bottom: place?.bottom,
        maxHeight: place?.maxHeight ?? 360,
        transformOrigin: place?.origin ?? "top left",
        visibility: place ? undefined : "hidden",
    };

    return (
        <div
            ref={rootRef}
            className={`mkt-dd ${fullWidth ? "is-full" : ""} ${className}`}
            onClick={(e) => e.stopPropagation()}
        >
            <motion.button
                ref={triggerRef}
                type="button"
                className={`mkt-dd-trigger ${compact ? "is-compact" : ""} ${fullWidth ? "is-full" : ""}`}
                data-open={open || undefined}
                data-tone={tone}
                disabled={disabled}
                aria-label={ariaLabel || prefixLabel || placeholder}
                aria-haspopup="listbox"
                aria-expanded={open}
                aria-controls={open ? panelId : undefined}
                whileTap={reduced || disabled ? undefined : { scale: 0.97 }}
                onClick={() => !disabled && setOpen((v) => !v)}
            >
                {selected?.icon ? (
                    <span className="mkt-dd-icon">{selected.icon}</span>
                ) : prefixIcon ? (
                    <span className="mkt-dd-icon">{prefixIcon}</span>
                ) : null}
                <span className="mkt-dd-copy">
                    {prefixLabel ? <em className="mkt-dd-prefix">{prefixLabel}</em> : null}
                    <span className="mkt-dd-value">
                        {selected ? selected.textLabel || selected.label : placeholder}
                    </span>
                </span>
                <ChevronDown className="mkt-dd-caret size-3.5" strokeWidth={2} />
            </motion.button>

            {portalReady && typeof document !== "undefined"
                ? createPortal(
                      <AnimatePresence>
                          {open ? (
                              <motion.div
                                  ref={panelRef}
                                  id={panelId}
                                  role="listbox"
                                  aria-label={ariaLabel || prefixLabel || placeholder}
                                  className="mkt-dd-panel ms-scope"
                                  style={panelStyle}
                                  initial={reduced ? false : { opacity: 0, y: offset, scale: 0.97, filter: "blur(3px)" }}
                                  animate={{ opacity: 1, y: 0, scale: 1, filter: "blur(0px)" }}
                                  exit={reduced ? { opacity: 0 } : { opacity: 0, y: offset / 2, scale: 0.98, filter: "blur(2px)" }}
                                  transition={{ duration: 0.18, ease: [0.22, 1, 0.36, 1] }}
                              >
                                  <div className="mkt-dd-list">
                                      {options.map((opt) => {
                                          const active = opt.value === value;
                                          return (
                                              <button
                                                  key={opt.value || "__empty__"}
                                                  type="button"
                                                  role="option"
                                                  aria-selected={active}
                                                  disabled={opt.disabled}
                                                  className="mkt-dd-item"
                                                  data-active={active || undefined}
                                                  onClick={() => {
                                                      if (opt.disabled) return;
                                                      onChange(opt.value);
                                                      setOpen(false);
                                                  }}
                                              >
                                                  {opt.icon ? <span className="mkt-dd-item-icon">{opt.icon}</span> : null}
                                                  <span className="mkt-dd-item-body">
                                                      <span className="mkt-dd-item-label">{opt.label}</span>
                                                      {opt.description ? (
                                                          <small className="mkt-dd-item-desc">{opt.description}</small>
                                                      ) : null}
                                                  </span>
                                                  {opt.badge ? <span className="mkt-dd-item-badge">{opt.badge}</span> : null}
                                                  {active ? <Check className="mkt-dd-check size-3.5" strokeWidth={2.4} /> : null}
                                              </button>
                                          );
                                      })}
                                  </div>
                              </motion.div>
                          ) : null}
                      </AnimatePresence>,
                      document.body,
                  )
                : null}
        </div>
    );
}

/* ==================== 3. 麦田胶囊分段器 + 电商模式 layoutId 弹簧滑块 ==================== */
export function MarketingPillTabs<T extends string>({
    id,
    items,
    value,
    onChange,
    tone = "card",
    size = "md",
    ariaLabel,
    className = "",
}: {
    id: string;
    items: { key: T; label: ReactNode; icon?: ReactNode; badge?: ReactNode; title?: string }[];
    value: T;
    onChange: (next: T) => void;
    tone?: "card" | "accent";
    size?: "sm" | "md";
    ariaLabel?: string;
    className?: string;
}) {
    const reduced = useReducedMotion();
    return (
        <LayoutGroup id={id}>
            <div
                role="tablist"
                aria-label={ariaLabel}
                className={`mkt-pill-seg ${size === "sm" ? "is-sm" : ""} ${tone === "accent" ? "is-accent-tone" : ""} ${className}`}
            >
                {items.map((item) => {
                    const active = item.key === value;
                    return (
                        <motion.button
                            key={item.key}
                            type="button"
                            role="tab"
                            title={item.title}
                            aria-selected={active}
                            className="mkt-pill-seg-btn"
                            data-active={active || undefined}
                            whileTap={reduced ? undefined : { scale: 0.96 }}
                            onClick={() => onChange(item.key)}
                        >
                            {active ? (
                                <motion.span
                                    layoutId={`${id}-active-pill`}
                                    className="mkt-pill-seg-thumb"
                                    transition={reduced ? { duration: 0 } : { type: "spring", stiffness: 520, damping: 38 }}
                                />
                            ) : null}
                            <span className="mkt-pill-seg-inner">
                                {item.icon}
                                <span>{item.label}</span>
                                {item.badge ? <em className="mkt-pill-seg-badge">{item.badge}</em> : null}
                            </span>
                        </motion.button>
                    );
                })}
            </div>
        </LayoutGroup>
    );
}

/* ==================== 4. 电商弹性按压胶囊按钮 ==================== */
export function MarketingPillButton({
    variant = "subtle",
    size = "md",
    loading = false,
    children,
    className = "",
    disabled,
    ...rest
}: ButtonHTMLAttributes<HTMLButtonElement> & {
    variant?: "primary" | "accent" | "subtle" | "ghost" | "danger";
    size?: "sm" | "md" | "lg";
    loading?: boolean;
}) {
    const reduced = useReducedMotion();
    const isDisabled = Boolean(disabled || loading);
    return (
        <motion.button
            type="button"
            disabled={isDisabled}
            aria-busy={loading || undefined}
            whileTap={reduced || isDisabled ? undefined : { scale: 0.96 }}
            className={`mkt-pill-btn is-${variant} is-${size} ${loading ? "is-generating" : ""} ${className}`}
            {...(rest as Record<string, unknown>)}
        >
            {children}
        </motion.button>
    );
}

/* ==================== 4b. 电商模式 AI 生成实时计时器、双环加载器、封面激光扫描与多阶段流光进度卡 ==================== */
export function useMarketingElapsed(active: boolean): { seconds: number; label: string } {
    const [elapsedMs, setElapsedMs] = useState(0);

    useEffect(() => {
        if (!active) {
            setElapsedMs(0);
            return;
        }
        const startedAt = Date.now();
        setElapsedMs(100);
        const timer = window.setInterval(() => {
            setElapsedMs(Date.now() - startedAt);
        }, 100);
        return () => window.clearInterval(timer);
    }, [active]);

    const seconds = elapsedMs / 1000;
    return {
        seconds,
        label: `${seconds.toFixed(1)}s`,
    };
}

export function MarketingAISpinner({ size = 14, className = "" }: { size?: number; className?: string }) {
    return (
        <span
            className={`mkt-ai-spinner ${className}`}
            style={{ width: size, height: size }}
            aria-hidden="true"
        >
            <svg viewBox="0 0 24 24" fill="none" width={size} height={size}>
                <circle cx="12" cy="12" r="9.5" stroke="currentColor" strokeOpacity="0.22" strokeWidth="2.4" />
                <path
                    d="M12 2.5a9.5 9.5 0 0 1 9.5 9.5"
                    stroke="currentColor"
                    strokeWidth="2.6"
                    strokeLinecap="round"
                />
                <circle cx="12" cy="12" r="3" fill="currentColor" className="mkt-ai-spinner-core" />
            </svg>
        </span>
    );
}

export function MarketingCoverGeneratingOverlay({
    mode,
    elapsedLabel,
}: {
    mode: "frame" | "upload" | "ai_generate" | "existing" | "adapt_ratio" | "typo_overlay";
    elapsedLabel: string;
}) {
    const shortText =
        mode === "ai_generate"
            ? "AI 绘图中"
            : mode === "frame"
              ? "高清截帧"
              : mode === "upload"
                ? "上传处理"
                : mode === "adapt_ratio"
                  ? "比例适配"
                  : mode === "typo_overlay"
                    ? "大字叠印"
                    : "恢复封面";
    return (
        <div className="mkt-cover-gen-overlay" role="status" aria-live="polite">
            <span className="mkt-cover-laser" aria-hidden="true" />
            <MarketingAISpinner size={18} />
            <span className="mkt-cover-gen-text">{shortText}</span>
            <span className="mkt-cover-gen-timer">{elapsedLabel}</span>
        </div>
    );
}

export function MarketingAIGeneratingBanner({
    title,
    stages,
    elapsedSec,
    elapsedLabel,
    badges,
    compact = false,
}: {
    title: string;
    stages: { label: string; thresholdSec: number }[];
    elapsedSec: number;
    elapsedLabel: string;
    badges?: ReactNode;
    compact?: boolean;
}) {
    const reduced = useReducedMotion();
    let activeStageIdx = 0;
    for (let i = 0; i < stages.length; i++) {
        if (elapsedSec >= stages[i].thresholdSec) {
            activeStageIdx = i;
        }
    }

    return (
        <motion.div
            role="status"
            aria-live="polite"
            className={`mkt-ai-gen-banner ${compact ? "is-compact" : ""}`}
            initial={reduced ? false : { opacity: 0, y: -6, scale: 0.99 }}
            animate={{ opacity: 1, y: 0, scale: 1 }}
            exit={reduced ? { opacity: 0 } : { opacity: 0, y: -4, scale: 0.99 }}
            transition={{ duration: 0.2, ease: [0.22, 1, 0.36, 1] }}
        >
            <div className="mkt-ai-gen-main">
                <div className="mkt-ai-gen-orb" aria-hidden="true">
                    <span className="mkt-ai-gen-orb-ring" />
                    <Sparkles className="size-3.5" />
                </div>

                <div className="mkt-ai-gen-body">
                    <div className="mkt-ai-gen-head">
                        <strong className="mkt-ai-gen-title">{title}</strong>
                        {badges ? <div className="mkt-ai-gen-badges">{badges}</div> : null}
                        <span className="mkt-ai-gen-clock">{elapsedLabel}</span>
                    </div>

                    <div className="mkt-ai-gen-stages">
                        {stages.map((st, idx) => {
                            const state = idx < activeStageIdx ? "done" : idx === activeStageIdx ? "active" : "pending";
                            return (
                                <span key={st.label} className="mkt-ai-gen-stage" data-state={state}>
                                    <i className="mkt-ai-gen-stage-dot">
                                        {state === "done" ? "✓" : idx + 1}
                                    </i>
                                    <span>{st.label}</span>
                                </span>
                            );
                        })}
                    </div>
                </div>
            </div>

            <div className="mkt-ai-progress-track" aria-hidden="true">
                <span className="mkt-ai-progress-beam" />
            </div>
        </motion.div>
    );
}

/* ==================== 4c. 浏览器助手跨平台巡检逐平台实时流式进度条（方向 ③） ==================== */
export type MarketingInspectionItem = {
    key: string;
    platform: string;
    label: string;
    state: "pending" | "running" | "ok" | "skip" | "warn";
    detail?: string;
};

export function MarketingPlatformInspectionBar({
    title,
    elapsedLabel,
    completedCount,
    totalCount,
    items,
    onDismiss,
}: {
    title: string;
    elapsedLabel?: string;
    completedCount: number;
    totalCount: number;
    items: MarketingInspectionItem[];
    onDismiss?: () => void;
}) {
    const reduced = useReducedMotion();
    const pct = totalCount > 0 ? Math.min(100, Math.round((completedCount / totalCount) * 100)) : 0;

    return (
        <motion.div
            role="status"
            aria-live="polite"
            className="mkt-inspect-bar"
            initial={reduced ? false : { opacity: 0, y: -5, scale: 0.99 }}
            animate={{ opacity: 1, y: 0, scale: 1 }}
            exit={reduced ? { opacity: 0 } : { opacity: 0, y: -4, scale: 0.99 }}
            transition={{ duration: 0.18, ease: [0.22, 1, 0.36, 1] }}
        >
            <div className="mkt-inspect-head">
                <div className="flex items-center gap-2">
                    {completedCount < totalCount ? (
                        <MarketingAISpinner size={14} />
                    ) : (
                        <span className="inline-grid size-4 place-items-center rounded-full bg-[var(--mkt-accent)] text-[10px] font-bold text-[#101114]">
                            ✓
                        </span>
                    )}
                    <strong className="text-xs font-semibold text-[var(--mkt-text)]">{title}</strong>
                    <span className="text-[11px] text-[var(--mkt-muted)]">
                        {completedCount}/{totalCount} ({pct}%)
                    </span>
                </div>
                <div className="flex items-center gap-2">
                    {elapsedLabel ? <span className="mkt-ai-gen-clock">{elapsedLabel}</span> : null}
                    {onDismiss ? (
                        <button
                            type="button"
                            className="text-[11px] text-[var(--mkt-muted)] hover:text-[var(--mkt-text)]"
                            onClick={onDismiss}
                        >
                            收起
                        </button>
                    ) : null}
                </div>
            </div>

            <div className="mkt-inspect-pills">
                {items.map((it) => (
                    <span key={it.key} className="mkt-inspect-pill" data-state={it.state}>
                        <PlatformBadgeIcon platform={it.platform} size={15} />
                        <span className="font-medium">{it.label}</span>
                        {it.state === "running" ? (
                            <span className="inline-flex items-center gap-1 text-[var(--mkt-accent-text)]">
                                <MarketingAISpinner size={11} />
                                <span>{it.detail || "巡检中…"}</span>
                            </span>
                        ) : it.state === "ok" ? (
                            <span className="font-semibold text-[var(--mkt-accent-text)]">✓ {it.detail || "已同步"}</span>
                        ) : it.state === "warn" ? (
                            <span className="text-amber-400">! {it.detail || "未登录"}</span>
                        ) : it.state === "skip" ? (
                            <span className="text-[var(--mkt-muted)]">{it.detail || "未打开"}</span>
                        ) : (
                            <span className="text-[var(--mkt-muted)]">待巡检</span>
                        )}
                    </span>
                ))}
            </div>

            <div className="mkt-inspect-track" aria-hidden="true">
                <span className="mkt-inspect-fill" style={{ width: `${Math.max(6, pct)}%` }} />
            </div>
        </motion.div>
    );
}

/* ==================== 5. 麦田同款圆形图标状态胶囊 (.st-chip) ==================== */
export function MarketingStatusChip({
    tone,
    label,
    symbol,
}: {
    tone: "accent" | "info" | "warn" | "danger" | "neutral";
    label: string;
    symbol?: string;
}) {
    const iconChar =
        symbol ||
        (tone === "accent" ? "✓" : tone === "info" ? "◷" : tone === "warn" ? "!" : tone === "danger" ? "✕" : "·");
    return (
        <span className="mkt-st-chip" data-tone={tone}>
            <i>{iconChar}</i>
            <span>{label}</span>
        </span>
    );
}

/* ==================== 7. 高级 3D 悬浮倾斜卡片 (System Health Luxury 3D Card) ==================== */
export type MarketingCard3DTone = "lime" | "emerald" | "cyan" | "amber" | "danger";

export function MarketingCard3D({
    label,
    value,
    sub,
    icon,
    tone = "lime",
    statusBadge,
    action,
    className = "",
}: {
    label: ReactNode;
    value: ReactNode;
    sub?: ReactNode;
    icon?: ReactNode;
    tone?: MarketingCard3DTone;
    statusBadge?: ReactNode;
    action?: ReactNode;
    className?: string;
}) {
    const reduced = useReducedMotion();
    const cardRef = useRef<HTMLDivElement>(null);
    const rafRef = useRef<number | null>(null);
    const [active, setActive] = useState(false);

    useEffect(() => {
        return () => {
            if (rafRef.current != null) cancelAnimationFrame(rafRef.current);
        };
    }, []);

    const handlePointerMove = useCallback(
        (e: ReactPointerEvent<HTMLDivElement>) => {
            if (reduced || !cardRef.current) return;
            const el = cardRef.current;
            const rect = el.getBoundingClientRect();
            if (rect.width <= 0 || rect.height <= 0) return;
            const px = Math.max(0, Math.min(1, (e.clientX - rect.left) / rect.width));
            const py = Math.max(0, Math.min(1, (e.clientY - rect.top) / rect.height));
            const ry = (px - 0.5) * 16; // -8deg .. +8deg
            const rx = (0.5 - py) * 14; // -7deg .. +7deg
            if (rafRef.current != null) cancelAnimationFrame(rafRef.current);
            rafRef.current = requestAnimationFrame(() => {
                el.style.setProperty("--mkt3d-rx", `${rx.toFixed(2)}deg`);
                el.style.setProperty("--mkt3d-ry", `${ry.toFixed(2)}deg`);
                el.style.setProperty("--mkt3d-mx", `${(px * 100).toFixed(1)}%`);
                el.style.setProperty("--mkt3d-my", `${(py * 100).toFixed(1)}%`);
            });
        },
        [reduced],
    );

    const handlePointerEnter = useCallback(() => {
        if (!reduced) setActive(true);
    }, [reduced]);

    const handlePointerLeave = useCallback(() => {
        setActive(false);
        const el = cardRef.current;
        if (!el) return;
        if (rafRef.current != null) cancelAnimationFrame(rafRef.current);
        el.style.setProperty("--mkt3d-rx", "0deg");
        el.style.setProperty("--mkt3d-ry", "0deg");
        el.style.setProperty("--mkt3d-mx", "50%");
        el.style.setProperty("--mkt3d-my", "20%");
    }, []);

    return (
        <div
            className={`mkt-card3d-stage ${className}`}
            onPointerEnter={handlePointerEnter}
            onPointerMove={handlePointerMove}
            onPointerLeave={handlePointerLeave}
        >
            <div
                ref={cardRef}
                className="mkt-card3d"
                data-tone={tone}
                data-active={active || undefined}
            >
                <div className="mkt-card3d-rim" aria-hidden="true" />
                <div className="mkt-card3d-grid" aria-hidden="true" />
                <div className="mkt-card3d-orb" aria-hidden="true" />
                <div className="mkt-card3d-glare" aria-hidden="true" />

                <div className="mkt-card3d-inner">
                    <div className="mkt-card3d-top">
                        <div className="mkt-card3d-lab-row">
                            {icon ? <span className="mkt-card3d-icon">{icon}</span> : null}
                            <span className="mkt-card3d-lab">{label}</span>
                        </div>
                        {action ? (
                            <div className="mkt-card3d-action">{action}</div>
                        ) : statusBadge ? (
                            <span className="mkt-card3d-pill">
                                <i className="mkt-card3d-dot" aria-hidden="true" />
                                {statusBadge}
                            </span>
                        ) : null}
                    </div>

                    <div className="mkt-card3d-val">{value}</div>
                    {sub ? <div className="mkt-card3d-sub">{sub}</div> : null}
                </div>

                <span className="mkt-card3d-bar" aria-hidden="true" />
            </div>
        </div>
    );
}

/* ==================== 6. 电商模式特色右下角全局悬浮按钮组 (Floating Action Dock) ==================== */
export function MarketingFloatingDock({
    showNewPublish,
    scrollContainerRef,
    onNewPublish,
}: {
    showNewPublish: boolean;
    scrollContainerRef: React.RefObject<HTMLDivElement | null>;
    onNewPublish: () => void;
}) {
    const reduced = useReducedMotion();
    const [showTop, setShowTop] = useState(false);

    useEffect(() => {
        const el = scrollContainerRef.current;
        if (!el) return;
        const onScroll = () => setShowTop(el.scrollTop > 280);
        el.addEventListener("scroll", onScroll, { passive: true });
        return () => el.removeEventListener("scroll", onScroll);
    }, [scrollContainerRef]);

    if (!showTop && !showNewPublish) {
        return null;
    }

    return (
        <div className="mkt-float-dock" aria-label="营销快捷悬浮操作">
            <AnimatePresence>
                {showTop ? (
                    <motion.button
                        key="top"
                        type="button"
                        className="mkt-fab-circle"
                        aria-label="回到顶部"
                        title="回到顶部"
                        initial={reduced ? false : { opacity: 0, y: 10, scale: 0.88 }}
                        animate={{ opacity: 1, y: 0, scale: 1 }}
                        exit={{ opacity: 0, y: 8, scale: 0.88 }}
                        whileTap={reduced ? undefined : { scale: 0.92 }}
                        onClick={() => scrollContainerRef.current?.scrollTo({ top: 0, behavior: "smooth" })}
                    >
                        <ArrowUp className="size-4" />
                    </motion.button>
                ) : null}
            </AnimatePresence>

            <AnimatePresence>
                {showNewPublish ? (
                    <motion.button
                        key="publish"
                        type="button"
                        className="mkt-fab-primary"
                        aria-label="新建多平台发布"
                        title="新建多平台发布"
                        initial={reduced ? false : { opacity: 0, y: 10, scale: 0.92 }}
                        animate={{ opacity: 1, y: 0, scale: 1 }}
                        exit={{ opacity: 0, y: 8, scale: 0.92 }}
                        whileHover={reduced ? undefined : { y: -2, scale: 1.02 }}
                        whileTap={reduced ? undefined : { scale: 0.95 }}
                        onClick={onNewPublish}
                    >
                        <span className="mkt-fab-primary-icon">
                            <Plus className="size-4" strokeWidth={2.5} />
                        </span>
                        <span>新建多平台发布</span>
                        <Sparkles className="size-3.5 opacity-80" />
                    </motion.button>
                ) : null}
            </AnimatePresence>
        </div>
    );
}

/* ==================== 8. 高级定制 AI 图标（棱镜星芒 + 轨道光点 / 镜头星芒） ==================== */
export function MarketingAIAdaptIcon({ size = 16, className = "" }: { size?: number; className?: string }) {
    const uid = useId().replace(/:/g, "");
    return (
        <svg
            width={size}
            height={size}
            viewBox="0 0 24 24"
            fill="none"
            className={`mkt-ai-adapt-svg ${className}`}
            aria-hidden="true"
        >
            <defs>
                <linearGradient id={`mktAdaptGrad-${uid}`} x1="3" y1="3" x2="21" y2="21" gradientUnits="userSpaceOnUse">
                    <stop offset="0%" stopColor="#F1FFD2" />
                    <stop offset="48%" stopColor="#C5F76A" />
                    <stop offset="100%" stopColor="#65D985" />
                </linearGradient>
                <radialGradient id={`mktAdaptCore-${uid}`} cx="50%" cy="50%" r="50%">
                    <stop offset="0%" stopColor="#FFFFFF" stopOpacity="0.95" />
                    <stop offset="100%" stopColor="#C5F76A" stopOpacity="0" />
                </radialGradient>
            </defs>
            {/* 精密轨道光环 */}
            <ellipse
                cx="12"
                cy="12"
                rx="9.5"
                ry="4.2"
                transform="rotate(-28 12 12)"
                stroke={`url(#mktAdaptGrad-${uid})`}
                strokeWidth="1.25"
                strokeOpacity="0.55"
                strokeDasharray="18 6"
            />
            {/* 四芒棱镜主星 */}
            <path
                d="M12 2.4c.55 4.45 1.85 6.45 6.3 7.6-4.45 1.15-5.75 3.15-6.3 7.6-.55-4.45-1.85-6.45-6.3-7.6 4.45-1.15 5.75-3.15 6.3-7.6Z"
                transform="translate(0 2)"
                fill={`url(#mktAdaptGrad-${uid})`}
                stroke="#10180D"
                strokeOpacity="0.28"
                strokeWidth="0.6"
                strokeLinejoin="round"
            />
            {/* 发光核心 */}
            <circle cx="12" cy="12" r="2.2" fill={`url(#mktAdaptCore-${uid})`} />
            {/* 轨道伴星 */}
            <path
                d="M19 3.6c.22 1.28.62 1.68 1.9 1.9-1.28.22-1.68.62-1.9 1.9-.22-1.28-.62-1.68-1.9-1.9 1.28-.22 1.68-.62 1.9-1.9Z"
                fill="#EFFFCC"
            />
            <circle cx="5.2" cy="18.6" r="1.25" fill="#9AEF6B" fillOpacity="0.9" />
        </svg>
    );
}

export function MarketingAICoverIcon({ size = 14, className = "" }: { size?: number; className?: string }) {
    const uid = useId().replace(/:/g, "");
    return (
        <svg
            width={size}
            height={size}
            viewBox="0 0 24 24"
            fill="none"
            className={`mkt-ai-cover-svg ${className}`}
            aria-hidden="true"
        >
            <defs>
                <linearGradient id={`mktCoverGrad-${uid}`} x1="2" y1="2" x2="22" y2="22" gradientUnits="userSpaceOnUse">
                    <stop offset="0%" stopColor="currentColor" stopOpacity="1" />
                    <stop offset="100%" stopColor="#6EE7B7" stopOpacity="0.88" />
                </linearGradient>
            </defs>
            {/* 取景器四角框 */}
            <path
                d="M4 8.5V6a2 2 0 0 1 2-2h2.5M15.5 4H18a2 2 0 0 1 2 2v2.5M20 15.5V18a2 2 0 0 1-2 2h-2.5M8.5 20H6a2 2 0 0 1-2-2v-2.5"
                stroke={`url(#mktCoverGrad-${uid})`}
                strokeWidth="1.9"
                strokeLinecap="round"
            />
            {/* 中央光圈四芒星 */}
            <path
                d="M12 6.2c.42 3.15 1.35 4.28 4.5 5.1-3.15.82-4.08 1.95-4.5 5.1-.42-3.15-1.35-4.28-4.5-5.1 3.15-.82 4.08-1.95 4.5-5.1Z"
                fill={`url(#mktCoverGrad-${uid})`}
            />
            <circle cx="17.8" cy="6.4" r="1.15" fill="currentColor" />
        </svg>
    );
}

/* ==================== 9. 视频封面单击放大高清灯箱预览器 ==================== */
export type MarketingCoverLightboxCandidate = {
    id: string;
    coverUrl: string;
    coverResourceId?: string;
    ratio: "3:4" | "16:9";
    label: string;
    coverTitle?: string;
};

export function MarketingCoverLightbox({
    open,
    coverUrl,
    ratio,
    title,
    modelUsed,
    subjectMatchSummary,
    candidates = [],
    initialSafeZone = false,
    onClose,
    onSelectCandidate,
}: {
    open: boolean;
    coverUrl: string;
    ratio: "3:4" | "16:9";
    title?: string;
    modelUsed?: string;
    subjectMatchSummary?: string;
    candidates?: MarketingCoverLightboxCandidate[];
    initialSafeZone?: boolean;
    onClose: () => void;
    onSelectCandidate?: (cand: MarketingCoverLightboxCandidate) => void;
}) {
    const reduced = useReducedMotion();
    const [zoomed, setZoomed] = useState(false);
    const [safeZone, setSafeZone] = useState(initialSafeZone);
    const [portalReady, setPortalReady] = useState(false);

    useEffect(() => {
        setPortalReady(true);
    }, []);

    useEffect(() => {
        if (!open) {
            setZoomed(false);
            return;
        }
        setSafeZone(initialSafeZone);
        const onKey = (e: KeyboardEvent) => {
            if (e.key === "Escape") {
                e.stopPropagation();
                onClose();
            }
        };
        document.addEventListener("keydown", onKey);
        return () => document.removeEventListener("keydown", onKey);
    }, [open, initialSafeZone, onClose]);

    if (!portalReady || typeof document === "undefined") return null;

    const handleDownload = () => {
        if (!coverUrl) return;
        const a = document.createElement("a");
        a.href = coverUrl;
        a.download = `meiye-cover-${ratio.replace(":", "x")}-${Date.now()}.png`;
        a.target = "_blank";
        a.rel = "noopener noreferrer";
        document.body.appendChild(a);
        a.click();
        a.remove();
    };

    return createPortal(
        <AnimatePresence>
            {open && coverUrl ? (
                <motion.div
                    className="mkt-cover-lightbox-backdrop ms-scope"
                    role="dialog"
                    aria-modal="true"
                    aria-label="封面高清放大预览"
                    initial={reduced ? false : { opacity: 0 }}
                    animate={{ opacity: 1 }}
                    exit={{ opacity: 0 }}
                    transition={{ duration: 0.18 }}
                    onClick={onClose}
                >
                    <motion.div
                        className="mkt-cover-lightbox-card"
                        initial={reduced ? false : { opacity: 0, scale: 0.94, y: 12 }}
                        animate={{ opacity: 1, scale: 1, y: 0 }}
                        exit={reduced ? { opacity: 0 } : { opacity: 0, scale: 0.95, y: 8 }}
                        transition={{ duration: 0.22, ease: [0.22, 1, 0.36, 1] }}
                        onClick={(e) => e.stopPropagation()}
                    >
                        <div className="mkt-cover-lightbox-head">
                            <div className="min-w-0 flex flex-col gap-0.5">
                                <div className="flex flex-wrap items-center gap-2">
                                    <span className="mkt-cover-lightbox-ratio">{ratio} {ratio === "16:9" ? "横版" : "竖版"}</span>
                                    <strong className="truncate text-sm font-semibold text-white">
                                        {title || "视频封面高清预览"}
                                    </strong>
                                    {modelUsed ? (
                                        <span className="rounded-full border border-white/15 bg-white/8 px-2 py-0.5 text-[10.5px] text-white/75">
                                            {modelUsed}
                                        </span>
                                    ) : null}
                                </div>
                                {subjectMatchSummary ? (
                                    <span className="truncate text-[11.5px] text-[#c5f76a]/90">
                                        ✦ {subjectMatchSummary}
                                    </span>
                                ) : null}
                            </div>

                            <div className="flex shrink-0 items-center gap-1.5">
                                <button
                                    type="button"
                                    className={`mkt-cover-lb-btn ${safeZone ? "is-active" : ""}`}
                                    onClick={() => setSafeZone((v) => !v)}
                                    title="叠加平台信息流标题与按钮遮挡安全参考线"
                                >
                                    <Crop className="size-3.5" />
                                    安全区
                                </button>
                                <button
                                    type="button"
                                    className={`mkt-cover-lb-btn ${zoomed ? "is-active" : ""}`}
                                    onClick={() => setZoomed((v) => !v)}
                                    title="切换 1x / 1.65x 高清放大"
                                >
                                    {zoomed ? <Minimize2 className="size-3.5" /> : <Maximize2 className="size-3.5" />}
                                    {zoomed ? "还原" : "放大"}
                                </button>
                                <button
                                    type="button"
                                    className="mkt-cover-lb-btn"
                                    onClick={handleDownload}
                                    title="下载当前封面高清原图"
                                >
                                    <Download className="size-3.5" />
                                    下载
                                </button>
                                <button
                                    type="button"
                                    className="mkt-cover-lb-close"
                                    onClick={onClose}
                                    aria-label="关闭预览"
                                >
                                    <X className="size-4" />
                                </button>
                            </div>
                        </div>

                        <div
                            className={`mkt-cover-lightbox-stage ${zoomed ? "is-zoomed" : ""}`}
                            onClick={() => setZoomed((v) => !v)}
                            title={zoomed ? "点击还原尺寸" : "点击放大查看细节"}
                        >
                            <div className={`mkt-cover-lightbox-frame ${ratio === "16:9" ? "is-landscape" : "is-portrait"}`}>
                                <img
                                    src={coverUrl}
                                    alt={title || "放大封面"}
                                    className="mkt-cover-lightbox-img"
                                    style={{ transform: zoomed ? "scale(1.65)" : "scale(1)" }}
                                />
                                {safeZone ? (
                                    <div className="mkt-cover-lb-safezone" aria-hidden="true">
                                        <span className="mkt-cover-lb-safe-top">
                                            {ratio === "16:9" ? "横屏推荐安全区（避开角标/进度条）" : "竖屏推荐安全区（避开标题/右侧图标栏）"}
                                        </span>
                                        <span className="mkt-cover-lb-safe-bottom">底部信息流文案遮挡区</span>
                                    </div>
                                ) : null}
                            </div>
                        </div>

                        {candidates.length > 0 ? (
                            <div className="mkt-cover-lightbox-foot">
                                <span className="shrink-0 text-[11px] text-white/60">候选切换</span>
                                <div className="mkt-cover-lightbox-strip">
                                    {candidates.map((cand) => {
                                        const isActive = cand.coverUrl === coverUrl;
                                        return (
                                            <button
                                                key={cand.id}
                                                type="button"
                                                className={`mkt-cover-lb-cand ${cand.ratio === "16:9" ? "is-landscape" : ""}`}
                                                data-active={isActive || undefined}
                                                onClick={() => onSelectCandidate?.(cand)}
                                                title={`切换为 ${cand.label} (${cand.ratio})`}
                                            >
                                                <img src={cand.coverUrl} alt={cand.label} className="h-full w-full object-cover" />
                                                <span>{cand.label}</span>
                                            </button>
                                        );
                                    })}
                                </div>
                            </div>
                        ) : null}
                    </motion.div>
                </motion.div>
            ) : null}
        </AnimatePresence>,
        document.body,
    );
}
