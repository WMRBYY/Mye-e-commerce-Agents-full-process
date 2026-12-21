import { AnimatePresence, LayoutGroup, motion, useReducedMotion } from "motion/react";
import { Check, ChevronDown, Clock3, Minus, Plus, SlidersHorizontal, Sparkles, Volume2, VolumeX } from "lucide-react";
import { useEffect, useId, useRef, useState, type ReactNode } from "react";

import { WorkbenchPage, type WorkbenchComposerParts, type WorkbenchVideoControls } from "@/pages/workbench/image-workbench-page";
import { ShopCreationPortal } from "./shop-creation-dock";
import { ShopDropdown } from "./shop-dropdown";
import "./shop-video-generation.css";

function formatResolutionLabel(value: string) {
    const trimmed = value.trim();
    if (!trimmed) return "";
    return /p$/i.test(trimmed) ? trimmed.toUpperCase() : `${trimmed.toUpperCase()}P`;
}

function RatioFrame({ ratio }: { ratio?: number }) {
    if (!ratio || !Number.isFinite(ratio) || ratio <= 0) {
        return <span className="svg-ratio-frame is-auto" aria-hidden />;
    }
    const width = Math.max(9, Math.round(18 * Math.min(1, ratio)));
    const height = Math.max(9, Math.round(18 * Math.min(1, 1 / ratio)));
    return <span className="svg-ratio-frame" style={{ width, height }} aria-hidden />;
}

function PillSegmented({
    groupId,
    ariaLabel,
    value,
    options,
    onChange,
}: {
    groupId: string;
    ariaLabel: string;
    value: string;
    options: Array<{ value: string; label: string }>;
    onChange: (value: string) => void;
}) {
    const reduced = useReducedMotion();
    return (
        <LayoutGroup id={groupId}>
            <div className="svg-pill-seg" role="radiogroup" aria-label={ariaLabel}>
                {options.map((option) => {
                    const active = option.value === value;
                    return (
                        <button
                            key={option.value}
                            type="button"
                            role="radio"
                            aria-checked={active}
                            data-active={active || undefined}
                            onClick={() => onChange(option.value)}
                        >
                            {active ? (
                                <motion.i
                                    layoutId={`${groupId}-thumb`}
                                    className="svg-seg-thumb"
                                    transition={reduced ? { duration: 0 } : { type: "spring", stiffness: 500, damping: 36 }}
                                />
                            ) : null}
                            <span>{option.label}</span>
                        </button>
                    );
                })}
            </div>
        </LayoutGroup>
    );
}

type DurationOption = { value: string; label: string };

type SliderMilestone = {
    index: number;
    value: string;
    shortLabel: string;
    fullLabel: string;
    percent: number;
};

const PREFERRED_MILESTONE_SECONDS = [5, 10, 15, 20, 25, 30, 45, 60];
const COMPACT_MILESTONE_SECONDS = [4, 6, 8, 10, 12, 15];

function formatCompactSeconds(option: DurationOption) {
    const numeric = Number(option.value);
    if (Number.isFinite(numeric) && numeric > 0) return `${numeric}s`;
    return option.label.replace(/\s*秒$/, "s");
}

export function buildDurationMilestones(options: DurationOption[]): SliderMilestone[] {
    const last = options.length - 1;
    if (last < 0) return [];
    const toMilestone = (index: number): SliderMilestone => {
        const option = options[index]!;
        return {
            index,
            value: option.value,
            shortLabel: formatCompactSeconds(option),
            fullLabel: option.label,
            percent: last > 0 ? (index / last) * 100 : 100,
        };
    };
    if (last === 0) return [toMilestone(0)];

    const picked = new Set<number>([0, last]);
    const maxNumeric = Number(options[last]?.value);
    const preferred = Number.isFinite(maxNumeric) && maxNumeric <= 16 ? COMPACT_MILESTONE_SECONDS : PREFERRED_MILESTONE_SECONDS;
    const minGapPercent = last >= 18 ? 14.5 : 18;

    const canPlace = (candidateIndex: number) => {
        const candidatePercent = (candidateIndex / last) * 100;
        for (const existing of picked) {
            const existingPercent = (existing / last) * 100;
            if (Math.abs(candidatePercent - existingPercent) < minGapPercent) return false;
        }
        return true;
    };

    for (const targetSec of preferred) {
        const idx = options.findIndex((item) => Number(item.value) === targetSec);
        if (idx > 0 && idx < last && canPlace(idx)) {
            picked.add(idx);
        }
    }

    if (picked.size < Math.min(4, options.length)) {
        const fractions = last >= 8 ? [0.25, 0.5, 0.75] : [0.5];
        for (const fraction of fractions) {
            const idx = Math.round(last * fraction);
            if (idx > 0 && idx < last && canPlace(idx)) {
                picked.add(idx);
            }
        }
    }

    return [...picked].sort((a, b) => a - b).map(toMilestone);
}

function DurationSlider({
    value,
    options,
    onChange,
}: {
    value: string;
    options: DurationOption[];
    onChange: (value: string) => void;
}) {
    const [dragging, setDragging] = useState(false);
    const [hovered, setHovered] = useState(false);
    const [focused, setFocused] = useState(false);

    useEffect(() => {
        if (!dragging) return;
        const stop = () => setDragging(false);
        window.addEventListener("pointerup", stop);
        window.addEventListener("pointercancel", stop);
        window.addEventListener("blur", stop);
        return () => {
            window.removeEventListener("pointerup", stop);
            window.removeEventListener("pointercancel", stop);
            window.removeEventListener("blur", stop);
        };
    }, [dragging]);

    const last = Math.max(0, options.length - 1);
    const foundIndex = options.findIndex((item) => item.value === value);
    const activeIndex = foundIndex >= 0 ? foundIndex : 0;
    const current = options[activeIndex] || options[0];
    const percent = last > 0 ? (activeIndex / last) * 100 : 100;
    const milestones = buildDurationMilestones(options);
    const showBubble = dragging || hovered || focused;
    const bubbleEdge = percent <= 8 ? "start" : percent >= 92 ? "end" : "center";

    const handleRangeUpdate = (rawIndex: string) => {
        const next = options[Number(rawIndex)];
        if (next && next.value !== value) onChange(next.value);
    };

    return (
        <div
            className="svg-duration-slider"
            data-dragging={dragging || undefined}
            data-active={showBubble || undefined}
            onPointerEnter={() => setHovered(true)}
            onPointerLeave={() => setHovered(false)}
        >
            <div className="svg-slider-stage">
                <div className="svg-slider-rail" aria-hidden>
                    <div className="svg-slider-fill" style={{ width: `${percent}%` }} />
                    {milestones.map((mark) => (
                        <i
                            key={mark.value}
                            className="svg-slider-tick"
                            style={{ left: `${mark.percent}%` }}
                            data-passed={percent + 0.01 >= mark.percent || undefined}
                            data-current={mark.index === activeIndex || undefined}
                        />
                    ))}
                </div>
                <div className="svg-slider-thumb-wrap" style={{ left: `${percent}%` }} aria-hidden>
                    <span className="svg-slider-bubble" data-visible={showBubble || undefined} data-edge={bubbleEdge}>
                        {current?.label || `${value} 秒`}
                    </span>
                    <span className="svg-slider-thumb" />
                </div>
                <input
                    type="range"
                    className="svg-slider-input"
                    aria-label="滑动选择视频时长"
                    min={0}
                    max={last}
                    step={1}
                    value={activeIndex}
                    aria-valuetext={current?.label || `${value} 秒`}
                    onPointerDown={() => setDragging(true)}
                    onFocus={() => setFocused(true)}
                    onBlur={() => setFocused(false)}
                    onInput={(event) => handleRangeUpdate(event.currentTarget.value)}
                    onChange={(event) => handleRangeUpdate(event.currentTarget.value)}
                />
            </div>
            {milestones.length > 1 ? (
                <div className="svg-slider-marks" role="group" aria-label="快捷时长刻度">
                    {milestones.map((mark, idx) => {
                        const active = mark.index === activeIndex;
                        const align = idx === 0 ? "start" : idx === milestones.length - 1 ? "end" : "center";
                        return (
                            <button
                                key={mark.value}
                                type="button"
                                className="svg-slider-mark"
                                data-align={align}
                                data-active={active || undefined}
                                aria-label={`设为 ${mark.fullLabel}`}
                                aria-pressed={active}
                                style={{ left: `${mark.percent}%` }}
                                onClick={() => {
                                    if (mark.value !== value) onChange(mark.value);
                                }}
                            >
                                {mark.shortLabel}
                            </button>
                        );
                    })}
                </div>
            ) : null}
        </div>
    );
}

function DurationSelect({
    value,
    options,
    onChange,
}: {
    value: string;
    options: DurationOption[];
    onChange: (value: string) => void;
}) {
    const [open, setOpen] = useState(false);
    const reduced = useReducedMotion();
    const listId = useId();
    const rootRef = useRef<HTMLDivElement>(null);
    const menuRef = useRef<HTMLDivElement>(null);
    const current = options.find((item) => item.value === value) || options[0];
    const rangeText = options.length > 1 ? `${options[0].label.replace(/\s*秒$/, "")}–${options[options.length - 1].label}` : "";

    useEffect(() => {
        if (!open) return;
        const activeButton = menuRef.current?.querySelector<HTMLButtonElement>("[data-active]");
        activeButton?.scrollIntoView({ block: "nearest" });
        const onPointerDown = (event: PointerEvent) => {
            if (!rootRef.current?.contains(event.target as Node)) setOpen(false);
        };
        const onKeyDown = (event: KeyboardEvent) => {
            if (event.key !== "Escape") return;
            event.preventDefault();
            event.stopPropagation();
            setOpen(false);
        };
        document.addEventListener("pointerdown", onPointerDown);
        document.addEventListener("keydown", onKeyDown, true);
        return () => {
            document.removeEventListener("pointerdown", onPointerDown);
            document.removeEventListener("keydown", onKeyDown, true);
        };
    }, [open]);

    return (
        <div ref={rootRef} className="svg-duration-select">
            <button
                type="button"
                className="svg-duration-trigger"
                aria-label="视频时长"
                aria-haspopup="listbox"
                aria-expanded={open}
                aria-controls={open ? listId : undefined}
                data-open={open || undefined}
                onClick={() => setOpen((previous) => !previous)}
            >
                <span className="svg-duration-trigger-main">
                    <Clock3 className="size-3.5" aria-hidden />
                    <strong>{current?.label || `${value} 秒`}</strong>
                </span>
                <span className="svg-duration-trigger-meta">
                    {rangeText ? <small>可选 {rangeText}</small> : null}
                    <ChevronDown className="svg-duration-caret size-3.5" aria-hidden />
                </span>
            </button>
            {options.length > 1 ? <DurationSlider value={value} options={options} onChange={onChange} /> : null}
            <AnimatePresence initial={false}>
                {open ? (
                    <motion.div
                        ref={menuRef}
                        id={listId}
                        role="listbox"
                        aria-label="选择视频时长"
                        className="svg-duration-menu"
                        initial={reduced ? { opacity: 0 } : { opacity: 0, y: -6, scale: 0.98 }}
                        animate={{ opacity: 1, y: 0, scale: 1 }}
                        exit={reduced ? { opacity: 0 } : { opacity: 0, y: -4, scale: 0.98 }}
                        transition={{ duration: 0.18, ease: [0.22, 1, 0.36, 1] }}
                    >
                        {options.map((option) => {
                            const active = option.value === value;
                            return (
                                <button
                                    key={option.value}
                                    type="button"
                                    role="option"
                                    aria-selected={active}
                                    data-active={active || undefined}
                                    onClick={() => {
                                        onChange(option.value);
                                        setOpen(false);
                                    }}
                                >
                                    <span>{option.label}</span>
                                    {active ? <Check className="size-3" strokeWidth={2.5} aria-hidden /> : null}
                                </button>
                            );
                        })}
                    </motion.div>
                ) : null}
            </AnimatePresence>
        </div>
    );
}

export function VideoSpecPanel({ controls }: { controls: WorkbenchVideoControls }) {
    const ratioColumns = controls.ratios.length <= 2 ? Math.max(1, controls.ratios.length) : controls.ratios.some((item) => item.caption) ? Math.min(3, controls.ratios.length) : Math.min(4, controls.ratios.length);
    return (
        <div className="svg-spec-panel">
            {controls.notice ? <div className="svg-spec-notice">{controls.notice}</div> : null}

            {controls.ratios.length ? (
                <div className="svg-spec-block">
                    <div className="svg-field-head">
                        <span>画面比例</span>
                    </div>
                    <div className="svg-ratio-grid" role="radiogroup" aria-label="画面比例" style={{ gridTemplateColumns: `repeat(${ratioColumns}, minmax(0, 1fr))` }}>
                        {controls.ratios.map((option) => {
                            const active = option.value === controls.ratio;
                            return (
                                <button
                                    key={option.value}
                                    type="button"
                                    role="radio"
                                    aria-checked={active}
                                    className="svg-ratio-card"
                                    data-active={active || undefined}
                                    title={option.title}
                                    onClick={() => controls.onRatioChange(option.value)}
                                >
                                    <RatioFrame ratio={option.ratio} />
                                    <strong>{option.label}</strong>
                                    {option.caption ? <small>{option.caption}</small> : null}
                                </button>
                            );
                        })}
                    </div>
                </div>
            ) : null}

            {controls.durationSupported ? (
                <div className="svg-spec-block">
                    <div className="svg-field-head">
                        <span>视频时长</span>
                    </div>
                    {controls.durationOptions.length <= 5 ? (
                        <PillSegmented groupId="svg-duration" ariaLabel="视频时长" value={controls.seconds} options={controls.durationOptions} onChange={controls.onSecondsChange} />
                    ) : (
                        <DurationSelect value={controls.seconds} options={controls.durationOptions} onChange={controls.onSecondsChange} />
                    )}
                </div>
            ) : null}

            {controls.resolutions.length ? (
                <div className="svg-spec-block">
                    <div className="svg-field-head">
                        <span>清晰度</span>
                    </div>
                    <PillSegmented groupId="svg-resolution" ariaLabel="清晰度" value={controls.resolution} options={controls.resolutions} onChange={controls.onResolutionChange} />
                </div>
            ) : null}

            {controls.audioSupported || controls.watermarkSupported ? (
                <div className="svg-toggles">
                    {controls.audioSupported ? (
                        <button
                            type="button"
                            role="switch"
                            aria-checked={controls.audioChecked}
                            className="svg-toggle-card"
                            data-checked={controls.audioChecked || undefined}
                            onClick={() => controls.onAudioChange(!controls.audioChecked)}
                        >
                            <span className="svg-toggle-icon" aria-hidden>
                                {controls.audioChecked ? <Volume2 className="size-4" /> : <VolumeX className="size-4" />}
                            </span>
                            <span className="svg-toggle-copy">
                                <strong>生成音频</strong>
                                <small>同步生成环境音或配乐</small>
                            </span>
                            <span className="svg-toggle-track" aria-hidden>
                                <i className="svg-toggle-thumb" />
                            </span>
                        </button>
                    ) : null}
                    {controls.watermarkSupported ? (
                        <button
                            type="button"
                            role="switch"
                            aria-checked={controls.watermarkChecked}
                            className="svg-toggle-card"
                            data-checked={controls.watermarkChecked || undefined}
                            onClick={() => controls.onWatermarkChange(!controls.watermarkChecked)}
                        >
                            <span className="svg-toggle-icon" aria-hidden>
                                <Sparkles className="size-4" />
                            </span>
                            <span className="svg-toggle-copy">
                                <strong>添加水印</strong>
                                <small>投放素材建议关闭</small>
                            </span>
                            <span className="svg-toggle-track" aria-hidden>
                                <i className="svg-toggle-thumb" />
                            </span>
                        </button>
                    ) : null}
                </div>
            ) : null}
        </div>
    );
}

export function VideoCountPanel({ controls }: { controls: WorkbenchVideoControls }) {
    const reduced = useReducedMotion();
    const maxCount = Math.max(1, controls.maxCount);
    const quickValues = [...new Set([1, 2, 4, 8].filter((item) => item <= maxCount))];
    return (
        <div className="svg-count-panel">
            <div className="svg-field-head">
                <span>生成数量</span>
                <small>最多 {maxCount} 条</small>
            </div>
            <div className="svg-stepper">
                <button type="button" aria-label="减少数量" disabled={controls.count <= 1} onClick={() => controls.onCountChange(controls.count - 1)}>
                    <Minus className="size-3.5" />
                </button>
                <motion.strong key={controls.count} initial={reduced ? false : { y: -6, opacity: 0, filter: "blur(2px)" }} animate={{ y: 0, opacity: 1, filter: "blur(0px)" }}>
                    {controls.count}
                </motion.strong>
                <button type="button" aria-label="增加数量" disabled={controls.count >= maxCount} onClick={() => controls.onCountChange(controls.count + 1)}>
                    <Plus className="size-3.5" />
                </button>
            </div>
            {quickValues.length > 1 ? (
                <div className="svg-count-quick" style={{ gridTemplateColumns: `repeat(${quickValues.length}, minmax(0, 1fr))` }}>
                    {quickValues.map((item) => (
                        <button key={item} type="button" data-active={item === controls.count || undefined} onClick={() => controls.onCountChange(item)}>
                            {item}
                        </button>
                    ))}
                </div>
            ) : null}
        </div>
    );
}

/** 普通生视频复用工作台的上传、模型能力、报价、提交和任务恢复，界面同步电商模式圆润浮层与创作页双栏模型选择。 */
export function ShopVideoGeneration({ active, kindPicker }: { active: boolean; kindPicker: ReactNode }) {
    const composer = ({ inputs, settings, footer, specLabel, videoControls, onPaste }: WorkbenchComposerParts) => {
        if (!active) return null;
        const specSegments = videoControls
            ? [
                  videoControls.ratios.length ? videoControls.ratio : "",
                  videoControls.resolutions.length ? formatResolutionLabel(videoControls.resolution) : "",
                  videoControls.durationSupported ? `${videoControls.seconds}秒` : "",
              ].filter(Boolean)
            : [];
        return (
            <ShopCreationPortal>
                <div className="svg-composer wb-shell" onPasteCapture={onPaste}>
                    <div className="svg-inputs">{inputs}</div>
                    <div className="svg-toolbar">
                        <div className="svg-controls">
                            {kindPicker}
                            {videoControls ? (
                                <>
                                    {videoControls.hasModels ? (
                                        videoControls.toolbarModelPicker
                                    ) : (
                                        <a className="sp-chip svg-empty-model" href="/settings?section=models" target="_blank" rel="noreferrer">
                                            暂无视频模型
                                        </a>
                                    )}
                                    {videoControls.selectedModel ? (
                                        <ShopDropdown
                                            placement="top"
                                            width={344}
                                            className="svg-spec-dd"
                                            ariaLabel="视频规格参数"
                                            title="调整画面比例、时长、清晰度与音频"
                                            icon={<SlidersHorizontal className="size-3.5" />}
                                            label={
                                                specSegments.length ? (
                                                    <span className="svg-spec-pill-label">
                                                        {specSegments.map((segment, index) => (
                                                            <span key={`${segment}-${index}`} className="svg-spec-segment">
                                                                {index > 0 ? <i className="sp-chip-sep" /> : null}
                                                                {segment}
                                                            </span>
                                                        ))}
                                                    </span>
                                                ) : (
                                                    specLabel || "视频规格"
                                                )
                                            }
                                        >
                                            {() => <VideoSpecPanel controls={videoControls} />}
                                        </ShopDropdown>
                                    ) : null}
                                    <ShopDropdown
                                        placement="top"
                                        width={224}
                                        className="svg-count-dd"
                                        ariaLabel="设置生成条数"
                                        title="设置生成视频条数"
                                        icon={
                                            <svg viewBox="0 0 24 24" className="size-3.5" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round">
                                                <path d="M5 7h14M5 12h10M5 17h6" />
                                            </svg>
                                        }
                                        label={`${videoControls.count} 条`}
                                    >
                                        {() => <VideoCountPanel controls={videoControls} />}
                                    </ShopDropdown>
                                </>
                            ) : (
                                <ShopDropdown placement="top" width={360} ariaLabel="视频模型与参数" icon={<SlidersHorizontal className="size-3.5" />} label={specLabel || "视频参数"}>
                                    {() => <div className="svg-settings wb-shell">{settings}</div>}
                                </ShopDropdown>
                            )}
                        </div>
                        {footer}
                    </div>
                </div>
            </ShopCreationPortal>
        );
    };
    return (
        <div className="svg-workspace" hidden={!active}>
            <WorkbenchPage kind="video" renderComposer={composer} galleryPresentation="timeline" />
        </div>
    );
}
