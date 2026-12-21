import { App, Dropdown, Popover } from "antd";
import { AntTooltip as Tooltip } from "@/components/ui/base/tooltip/ant-tooltip";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import {
    AtSign,
    Box,
    Check,
    ChevronDown,
    Columns2,
    Download,
    FileCheck2,
    FileText,
    FolderOpen,
    Image as ImageIcon,
    LoaderCircle,
    Mic,
    Music2,
    Package,
    Pause,
    Play,
    Plus,
    RefreshCw,
    ScanFace,
    Shirt,
    SlidersHorizontal,
    Sparkles,
    SquareDashedMousePointer,
    User,
    Video,
    Volume2,
    VolumeX,
    X,
} from "lucide-react";
import { useEffect, useId, useMemo, useRef, useState, type DragEvent, type KeyboardEvent } from "react";

import { ModelPicker } from "@/components/model-picker";
import { RollingCreditAmount } from "@/components/rolling-credit-text";
import { CreditStar } from "@/components/ui/credit-star";
import { usePopoverAnchorAlign } from "@/hooks/use-popover-anchor-align";
import { getActiveUserScope } from "@/lib/user-scope";
import { referenceView, type ReferenceSelection } from "@/pages/ecommerce/tryon/reference-catalog";
import { TryOnReferenceLibrary } from "@/pages/ecommerce/tryon/reference-library";
import { ProductIdentification } from "@/pages/ecommerce/video/product-identification";
import type { CombinationTarget, DraftImage, EcommerceVideoState } from "@/pages/ecommerce/video/use-ecommerce-video";
import { subjectExamples, VOICE_SLOT, type AudioChoice, type MaterialSlot } from "@/pages/ecommerce/video/video-kinds";
import { WorkbenchAssetPicker } from "@/pages/workbench/workbench-asset-picker";
import { resourceFileUrl } from "@/services/api/resources";
import { downloadVideoReplicationComparison, type VideoReplicationProject } from "@/services/api/video-replication";
import { downloadBrowserMedia } from "@/services/browser-download";
import { ScriptModelLibrary } from "../script/script-model-library";
import { ShopPromptPopup } from "../shop-creation-dock";
import { ShopMediaLibrary } from "../shop-media-library";
import { ShopReferencePreview } from "../shop-reference-preview";
import { VIDEO_GUIDES } from "../shop-video-guide";
import { useMaterialPaste, type PasteTarget } from "../use-material-paste";
import { isWorkDownloadable, resolveProjectOutput, resolveProjectReferenceVideo, resolveWorkStatus } from "../components/video-work-helpers";

const PRODUCT_TYPES = ["上衣", "裤子", "裙子", "连衣裙", "外套", "鞋子", "帽子", "包", "项链", "耳环", "眼镜", "手表", "口红", "护肤品", "饮料", "零食", "手机", "小家电"];

function isProductSupplement(slot: MaterialSlot) {
    return slot.category === "product_detail_image" || slot.category === "packaging_image";
}

function slotIcon(slot: MaterialSlot) {
    if (slot.category === "packaging_image") return <Package className="size-4" strokeWidth={1.7} />;
    if (slot.category === "product_detail_image") return <FileText className="size-4" strokeWidth={1.7} />;
    if (slot.category === "product_image") return <Box className="size-4" strokeWidth={1.7} />;
    if (slot.category === "face_image") return <ScanFace className="size-4" strokeWidth={1.7} />;
    if (slot.category === "apparel_image") return <Shirt className="size-4" strokeWidth={1.7} />;
    if (slot.category === "background_image") return <ImageIcon className="size-4" strokeWidth={1.7} />;
    return <User className="size-4" strokeWidth={1.7} />;
}

function ReplicationSpecPopover({ state, ratioChoice }: { state: EcommerceVideoState; ratioChoice: boolean }) {
    const [open, setOpen] = useState(false);
    const popoverRef = usePopoverAnchorAlign(open);
    if (!state.selectedModel) return null;

    const summary = [state.ratio, state.resolution ? state.resolution.toUpperCase() : ""].filter(Boolean).join(" · ") || "视频参数";

    return (
        <Popover
            ref={popoverRef}
            open={open}
            onOpenChange={setOpen}
            trigger="click"
            placement="topLeft"
            arrow={false}
            classNames={{ root: "swb-popover-root swb-scope" }}
            content={
                <div className="swb-popover-panel" style={{ width: 300 }}>
                    {state.resolutions.length > 0 ? (
                        <div className="swb-popover-section">
                            <span className="swb-popover-label">分辨率</span>
                            <div className="swb-option-grid">
                                {state.resolutions.map((res) => (
                                    <button key={res} type="button" className="swb-option-chip" aria-pressed={state.resolution === res} onClick={() => state.setResolution(res)}>
                                        {res.toUpperCase()}
                                    </button>
                                ))}
                            </div>
                        </div>
                    ) : null}

                    {ratioChoice && state.ratios.length > 0 ? (
                        <div className="swb-popover-section">
                            <span className="swb-popover-label">视频比例</span>
                            <div className="swb-option-grid">
                                {state.ratios.map((item) => (
                                    <button key={item} type="button" className="swb-option-chip" aria-pressed={state.ratio === item} onClick={() => state.setRatio(item)}>
                                        {item}
                                    </button>
                                ))}
                            </div>
                        </div>
                    ) : (
                        <div className="swb-popover-section">
                            <span className="swb-popover-label">视频比例</span>
                            <span style={{ fontSize: 12.5, color: "var(--swb-text-2)" }}>自动跟随参考视频比例{state.ratio ? `（${state.ratio}）` : ""}</span>
                        </div>
                    )}

                    <div style={{ fontSize: 12, color: "var(--swb-muted)", lineHeight: 1.5 }}>
                        {state.editMode
                            ? `单段最长生成 ${state.referenceSegmentSeconds} 秒${state.outputSeconds > 0 ? ` · 预计总时长 ${state.outputSeconds} 秒（${state.estimatedVideoTasks} 段）` : ""}`
                            : "当前模型不支持参考视频直传，请切换至支持参考视频的模型"}
                    </div>
                </div>
            }
        >
            <Tooltip title="配置复刻视频的清晰度分辨率与输出画幅比例" mouseEnterDelay={0.35}>
                <button type="button" className="swb-tool-pill" aria-label="视频参数" aria-expanded={open} data-active={open || undefined}>
                    <SlidersHorizontal className="size-3.5" />
                    <span>{summary}</span>
                    <ChevronDown className="size-3.5" />
                </button>
            </Tooltip>
        </Popover>
    );
}

function SlotUploadCard({
    slot,
    images,
    blocked,
    busy,
    compact = false,
    onPickFiles,
    onOpenLibrary,
    onDropFiles,
    onRemoveImage,
}: {
    slot: MaterialSlot;
    images: DraftImage[];
    blocked: boolean;
    busy: boolean;
    compact?: boolean;
    onPickFiles: (slot: MaterialSlot) => void;
    onOpenLibrary: (slot: MaterialSlot) => void;
    onDropFiles: (slot: MaterialSlot, files: File[]) => void;
    onRemoveImage: (id: string) => void;
}) {
    const [dragOver, setDragOver] = useState(false);
    const reduced = useReducedMotion();
    const libraryLabel = slot.category === "model_image" ? "模特库" : slot.category === "apparel_image" && slot.key === "front" ? "服装库" : "素材库";

    const handleDrop = (event: DragEvent<HTMLDivElement>) => {
        event.preventDefault();
        setDragOver(false);
        if (blocked || busy) return;
        const files = [...(event.dataTransfer?.files || [])].filter((file) => file.type.startsWith("image/"));
        if (files.length) onDropFiles(slot, files);
    };

    return (
        <motion.div
            layout={!reduced}
            initial={reduced ? false : { opacity: 0, y: 8, scale: 0.985 }}
            animate={{ opacity: 1, y: 0, scale: 1 }}
            exit={reduced ? { opacity: 0 } : { opacity: 0, y: -6, scale: 0.985 }}
            transition={{ duration: 0.2, ease: [0.22, 1, 0.36, 1] }}
            className="swb-slot-card"
            data-material-paste={slot.key}
            style={dragOver ? { borderColor: "var(--swb-accent)", background: "var(--swb-accent-soft)" } : compact ? { padding: 12 } : undefined}
            onDragOver={(event) => {
                event.preventDefault();
                if (!blocked && !busy) setDragOver(true);
            }}
            onDragLeave={() => setDragOver(false)}
            onDrop={handleDrop}
        >
            <div className="swb-field-head">
                <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
                    <span style={{ color: "var(--swb-text-2)", display: "inline-flex" }}>{slotIcon(slot)}</span>
                    <strong style={{ fontSize: 13.5, fontWeight: 600, color: "var(--swb-text)" }}>{slot.label}</strong>
                    <span className="swb-field-sub">
                        ({images.length}/{slot.max})
                    </span>
                </div>
                <Tooltip title={blocked ? slot.requiresNote || "请先上传主图" : `从${libraryLabel}快速挑选已保存的${slot.label}`}>
                    <button type="button" className="swb-btn is-ghost" style={{ height: 26, padding: "0 8px", fontSize: 12 }} disabled={blocked || images.length >= slot.max || busy} onClick={() => onOpenLibrary(slot)}>
                        <FolderOpen className="size-3.5" />
                        <span>{libraryLabel}</span>
                    </button>
                </Tooltip>
            </div>

            <div className="swb-slot-thumbs">
                <AnimatePresence initial={false} mode="popLayout">
                    {images.map((image, index) => (
                        <motion.div
                            key={image.id}
                            layout={!reduced}
                            initial={reduced ? false : { opacity: 0, scale: 0.86 }}
                            animate={{ opacity: 1, scale: 1 }}
                            exit={reduced ? { opacity: 0 } : { opacity: 0, scale: 0.86 }}
                            transition={{ duration: 0.17, ease: [0.22, 1, 0.36, 1] }}
                            className="swb-asset-thumb"
                            style={compact ? { width: 72, height: 72 } : { width: 84, height: 84 }}
                            title={image.error || image.name}
                        >
                            <ShopReferencePreview src={image.previewUrl || (image.resourceId ? resourceFileUrl(image.resourceId) : "")} fullSrc={image.resourceId ? resourceFileUrl(image.resourceId) : image.previewUrl} name={image.name || slot.label} />
                            {!image.resourceId && !image.error ? (
                                <span
                                    style={{
                                        position: "absolute",
                                        inset: 0,
                                        display: "grid",
                                        placeItems: "center",
                                        background: "rgba(10,11,14,0.65)",
                                        color: "#c5f76a",
                                    }}
                                >
                                    <LoaderCircle className="size-4 animate-spin" />
                                </span>
                            ) : null}
                            <span className="swb-asset-badge">{image.error ? "失败" : `${slot.label}${images.length > 1 ? index + 1 : ""}`}</span>
                            <Tooltip title={`移除此${slot.label}`}>
                                <button type="button" className="swb-asset-remove" aria-label={`移除${image.name || slot.label}`} onClick={() => onRemoveImage(image.id)}>
                                    <X className="size-3" />
                                </button>
                            </Tooltip>
                        </motion.div>
                    ))}
                </AnimatePresence>

                {images.length < slot.max ? (
                    <Tooltip title={blocked ? slot.requiresNote || "请先上传前置主图" : `点击上传${slot.label}，也支持直接拖拽图片或 Ctrl+V 粘贴`}>
                        <motion.button
                            type="button"
                            className="swb-asset-add"
                            style={compact ? { width: 72, height: 72 } : { width: 84, height: 84 }}
                            disabled={blocked || busy}
                            whileHover={reduced || blocked || busy ? undefined : { y: -1 }}
                            whileTap={reduced || blocked || busy ? undefined : { scale: 0.97 }}
                            onClick={() => onPickFiles(slot)}
                        >
                            <Plus className="size-4" />
                            <span>{blocked ? "需先传主图" : images.length ? "继续添加" : "上传图片"}</span>
                        </motion.button>
                    </Tooltip>
                ) : null}
            </div>
        </motion.div>
    );
}

function InlineProductFields({ state }: { state: EcommerceVideoState }) {
    const subjectId = useId();
    const nameId = useId();
    const listId = useId();
    const suggestions = useMemo(() => [...new Set([...PRODUCT_TYPES, ...subjectExamples()])], []);

    if (!state.sourceIdentification.visible && !state.productIdentification.visible) return null;

    return (
        <div
            style={{
                display: "grid",
                gridTemplateColumns: "repeat(auto-fit, minmax(180px, 1fr))",
                gap: 10,
                padding: "10px 12px",
                borderRadius: 12,
                border: "1px solid var(--swb-border)",
                background: "var(--swb-surface-2)",
            }}
        >
            <ProductIdentification label="原片中的商品" field={state.sourceIdentification}>
                <div style={{ display: "flex", flexDirection: "column", gap: 5 }}>
                    <label htmlFor={subjectId} style={{ fontSize: 12, color: "var(--swb-muted)" }}>
                        原片中的商品（可修改）
                    </label>
                    <input
                        id={subjectId}
                        list={listId}
                        value={state.subjectHint}
                        maxLength={10}
                        placeholder="例如：左侧白色护肤瓶"
                        onChange={(event) => state.setSubjectHint(Array.from(event.target.value).slice(0, 10).join(""))}
                        style={{
                            height: 34,
                            padding: "0 10px",
                            borderRadius: 8,
                            border: "1px solid var(--swb-border)",
                            background: "var(--swb-surface)",
                            color: "var(--swb-text)",
                            fontSize: 13,
                            outline: "none",
                        }}
                    />
                    <datalist id={listId}>
                        {suggestions.map((item) => (
                            <option key={item} value={item} />
                        ))}
                    </datalist>
                </div>
            </ProductIdentification>

            <ProductIdentification label="新商品名称" field={state.productIdentification}>
                <div style={{ display: "flex", flexDirection: "column", gap: 5 }}>
                    <label htmlFor={nameId} style={{ fontSize: 12, color: "var(--swb-muted)" }}>
                        新商品名称（选填）
                    </label>
                    <input
                        id={nameId}
                        value={state.productName}
                        maxLength={60}
                        placeholder="用于口播与字幕改写，可留空"
                        onChange={(event) => state.setProductName(event.target.value)}
                        style={{
                            height: 34,
                            padding: "0 10px",
                            borderRadius: 8,
                            border: "1px solid var(--swb-border)",
                            background: "var(--swb-surface)",
                            color: "var(--swb-text)",
                            fontSize: 13,
                            outline: "none",
                        }}
                    />
                </div>
            </ProductIdentification>
        </div>
    );
}

type MentionItem = {
    token: string;
    resourceId: string;
    category: "reference_video" | MaterialSlot["category"];
    kind: "video" | "image" | "audio";
    thumb?: string;
};

export function ReplicationEditorPanel({
    state,
    activeProject,
    externalModalOpen,
    onOpenRegionLock,
    onOpenReview,
}: {
    state: EcommerceVideoState;
    activeProject: VideoReplicationProject | null;
    externalModalOpen?: boolean;
    onOpenRegionLock: () => void;
    onOpenReview: (project: VideoReplicationProject) => void;
}) {
    const { message } = App.useApp();
    const reduced = useReducedMotion();
    const notesId = useId();
    const kindConfig = state.kindConfig;
    const isDance = state.feature === "dance";
    const mode = isDance ? "dance" : kindConfig.id;
    const isCombination = !isDance && kindConfig.id === "combination";

    const [supplementOpen, setSupplementOpen] = useState(false);
    const [audioLibOpen, setAudioLibOpen] = useState(false);
    const [assetSlot, setAssetSlot] = useState<MaterialSlot | null>(null);
    const [modelSlot, setModelSlot] = useState<MaterialSlot | null>(null);
    const [garmentSlot, setGarmentSlot] = useState<MaterialSlot | null>(null);
    const [mention, setMention] = useState<{ at: number; active: number } | null>(null);
    const [playingVoice, setPlayingVoice] = useState(false);
    const [downloadingMode, setDownloadingMode] = useState<"video" | "comparison" | null>(null);

    const voicePlayerRef = useRef<HTMLAudioElement | null>(null);
    const textareaRef = useRef<HTMLTextAreaElement>(null);
    const fileInputRef = useRef<HTMLInputElement>(null);
    const activeFileSlotRef = useRef<MaterialSlot | null>(null);

    const scope = getActiveUserScope();
    const materialSession = useRef({ active: true, kind: kindConfig.id, scope });
    materialSession.current.kind = kindConfig.id;
    materialSession.current.scope = scope;

    useEffect(() => {
        materialSession.current.active = true;
        return () => {
            materialSession.current.active = false;
            voicePlayerRef.current?.pause();
        };
    }, []);

    useEffect(() => {
        setModelSlot(null);
        setGarmentSlot(null);
        setAssetSlot(null);
    }, [kindConfig.id, isDance, scope]);

    const voices = state.slotImages(VOICE_SLOT.key).filter((img) => img.category === VOICE_SLOT.category);
    const supplementSlots = useMemo(() => kindConfig.slots.filter(isProductSupplement), [kindConfig.slots]);
    const primarySlots = useMemo(() => kindConfig.slots.filter((slot) => !isProductSupplement(slot)), [kindConfig.slots]);
    const supplementCount = useMemo(() => supplementSlots.reduce((sum, slot) => sum + state.slotImages(slot.key).filter((img) => img.category === slot.category).length, 0), [state, supplementSlots]);

    const activeVisiblePrimarySlots = useMemo(() => {
        if (!isCombination) return primarySlots;
        return primarySlots.filter((slot) => {
            if (slot.category === "product_image") return state.combinationTargets.includes("product");
            if (slot.category === "model_image") return state.combinationTargets.includes("model");
            if (slot.category === "background_image") return state.combinationTargets.includes("background");
            return true;
        });
    }, [isCombination, primarySlots, state.combinationTargets]);

    const showProductSupplements = supplementSlots.length > 0 && (!isCombination || state.combinationTargets.includes("product"));

    const toggleCombinationTarget = (target: CombinationTarget) => {
        state.setCombinationTargets((current) => (current.includes(target) ? current.filter((item) => item !== target) : [...current, target]));
    };

    const pickFiles = (slot: MaterialSlot) => {
        activeFileSlotRef.current = slot;
        fileInputRef.current?.click();
    };

    const openMaterialLibrary = (slot: MaterialSlot) => {
        if (slot.category === "model_image") setModelSlot(slot);
        else if (slot.category === "apparel_image" && slot.key === "front") setGarmentSlot(slot);
        else setAssetSlot(slot);
    };

    const addGarmentReferences = async (slot: MaterialSlot, selections: ReferenceSelection[]) => {
        const session = { ...materialSession.current };
        const assertSession = () => {
            if (!materialSession.current.active || materialSession.current.kind !== session.kind || getActiveUserScope() !== session.scope) {
                throw new Error("当前模式或账号已切换，请重新打开服装素材库");
            }
        };
        assertSession();
        const room = slot.max - state.slotImages(slot.key).filter((img) => img.category === slot.category).length;
        if (!selections.length || selections.length > room || selections.some(({ entry }) => entry.kind !== "garment")) {
            throw new Error("素材类型或数量不符合服装位要求，请重新选择");
        }
        const files: File[] = [];
        for (const { entry, angle } of selections) {
            const response = await fetch(referenceView(entry, angle).image);
            if (!response.ok) throw new Error("服装图片读取失败，请稍后重试");
            const blob = await response.blob();
            if (!blob.size || !blob.type.startsWith("image/")) throw new Error("服装图片不可用，请选择其他素材");
            files.push(new File([blob], `${entry.title}.webp`, { type: blob.type }));
        }
        assertSession();
        const uploaded = await state.addImageFiles(slot, files);
        if (uploaded !== files.length) throw new Error("部分服装图片上传失败，请检查后重试");
    };

    // Ctrl+V 粘贴支持（仅针对当前激活的素材槽位与参考视频/音色）
    const pasteTargets: Record<string, PasteTarget> = {
        video: { kind: "video", label: "参考视频", addFiles: (files) => state.addVideoFile(files[0]) },
    };
    const enabledSlotsForPaste = [...activeVisiblePrimarySlots, ...(showProductSupplements ? supplementSlots : [])];
    for (const slot of enabledSlotsForPaste) {
        const imgs = state.slotImages(slot.key).filter((image) => image.category === slot.category);
        const missingRequired = slot.requires && !state.slotImages(slot.requires).some((image) => image.resourceId);
        pasteTargets[slot.key] = {
            kind: "image",
            label: slot.label,
            room: Math.max(0, slot.max - imgs.length),
            blocked: missingRequired ? slot.requiresNote || "请先添加主图" : undefined,
            addFiles: (files) => state.addImageFiles(slot, files),
            addImageResources: (picked) => state.addPickedImages(slot, picked),
        };
    }
    pasteTargets.voice = {
        kind: "audio",
        label: "参考音频",
        room: Math.max(0, VOICE_SLOT.max - voices.length),
        blocked: state.voiceSupported ? undefined : "所选模型不支持参考音频",
        addFiles: (files) => {
            if (kindConfig.audio === "modes") state.setAudio("replace");
            return state.addImageFiles(VOICE_SLOT, files);
        },
    };
    const defaultImagePasteSlot = activeVisiblePrimarySlots.find((slot) => slot.category === "product_image") ?? activeVisiblePrimarySlots.find((slot) => !slot.requires);

    const materialPaste = useMaterialPaste({
        targets: pasteTargets,
        defaults: { image: defaultImagePasteSlot?.key, video: "video", audio: "voice" },
        identity: `${kindConfig.id}:${isDance}:${state.combinationTargets.join(",")}`,
        pageFallback: true,
        disabled: state.submitting || Boolean(externalModalOpen) || audioLibOpen || Boolean(assetSlot || modelSlot || garmentSlot),
        warn: (text) => message.warning(text),
    });

    // @引用素材列表（仅包含当前已启用的素材，未启用素材不参与生成）
    const mentionables = useMemo<MentionItem[]>(() => {
        const list: MentionItem[] = [];
        if (state.video?.resourceId) {
            list.push({ token: "参考视频", resourceId: state.video.resourceId, category: "reference_video", kind: "video" });
        }
        for (const slot of enabledSlotsForPaste) {
            state
                .slotImages(slot.key)
                .filter((img) => img.category === slot.category && img.resourceId)
                .forEach((img, idx) => {
                    list.push({
                        token: `${slot.label}${idx + 1}`,
                        resourceId: img.resourceId,
                        category: img.category,
                        kind: "image",
                        thumb: img.previewUrl || resourceFileUrl(img.resourceId),
                    });
                });
        }
        if (state.audio === "replace") {
            voices
                .filter((v) => v.resourceId)
                .forEach((v, idx) => {
                    list.push({ token: `参考音频${idx + 1}`, resourceId: v.resourceId, category: "voice_audio", kind: "audio" });
                });
        }
        return list;
    }, [enabledSlotsForPaste, state, voices]);

    const insertMention = (item: MentionItem | undefined) => {
        const area = textareaRef.current;
        if (!area || !mention || !item) return;
        const before = state.notes.slice(0, mention.at);
        const after = state.notes.slice(area.selectionStart);
        const bound = `@${state.bindMention(item.token, item.resourceId, item.category)} `;
        state.setNotes(before + bound + after);
        setMention(null);
        requestAnimationFrame(() => {
            area.focus();
            const caret = before.length + bound.length;
            area.setSelectionRange(caret, caret);
        });
    };

    const triggerMentionButton = () => {
        const area = textareaRef.current;
        if (!mentionables.length) {
            message.info("请先上传参考视频或替换素材后再使用 @ 引用");
            return;
        }
        if (!area) return;
        const start = area.selectionStart ?? state.notes.length;
        const prefix = state.notes.slice(0, start);
        const suffix = state.notes.slice(start);
        const needsSpace = prefix.length > 0 && !/\s$/.test(prefix);
        const inserted = `${needsSpace ? " " : ""}@`;
        const nextVal = prefix + inserted + suffix;
        const atPos = prefix.length + inserted.length - 1;
        state.setNotes(nextVal);
        setMention({ at: atPos, active: 0 });
        requestAnimationFrame(() => {
            area.focus();
            area.setSelectionRange(atPos + 1, atPos + 1);
        });
    };

    const handleNotesChange = (value: string, caret: number) => {
        state.setNotes(value);
        const at = value.lastIndexOf("@", caret - 1);
        if (at >= 0 && at === caret - 1 && mentionables.length) {
            setMention({ at, active: 0 });
        } else if (mention && (caret <= mention.at || /\s/.test(value.slice(mention.at, caret)))) {
            setMention(null);
        }
    };

    const handleNotesKeyDown = (event: KeyboardEvent<HTMLTextAreaElement>) => {
        if (!mention || !mentionables.length) return;
        if (event.key === "ArrowDown" || event.key === "ArrowUp") {
            event.preventDefault();
            setMention({
                ...mention,
                active: (mention.active + (event.key === "ArrowDown" ? 1 : -1) + mentionables.length) % mentionables.length,
            });
        } else if (event.key === "Enter" || event.key === "Tab") {
            event.preventDefault();
            insertMention(mentionables[mention.active]);
        } else if (event.key === "Escape") {
            event.preventDefault();
            setMention(null);
        }
    };

    const toggleVoicePreview = () => {
        const readyVoice = voices.find((item) => item.resourceId);
        if (!readyVoice) return;
        if (playingVoice) {
            voicePlayerRef.current?.pause();
            setPlayingVoice(false);
            return;
        }
        const audio = new Audio(resourceFileUrl(readyVoice.resourceId));
        audio.onended = () => setPlayingVoice(false);
        void audio.play();
        voicePlayerRef.current = audio;
        setPlayingVoice(true);
    };

    const chooseAudioMode = (next: AudioChoice) => {
        state.setAudio(next);
        if (next === "replace" && !voices.length) setAudioLibOpen(true);
    };

    // 生成完成态与下载处理
    const activeStatus = activeProject ? resolveWorkStatus(activeProject) : null;
    const activeOutput = activeProject ? resolveProjectOutput(activeProject) : undefined;
    const activeRefVideo = activeProject ? resolveProjectReferenceVideo(activeProject) : undefined;
    const isCompletedView = Boolean(activeProject && activeStatus === "done" && activeOutput?.resourceId && isWorkDownloadable(activeProject));

    const downloadAbortRef = useRef<AbortController | null>(null);
    useEffect(() => () => downloadAbortRef.current?.abort(), []);

    const handleDownload = async (downloadType: "video" | "comparison") => {
        if (!activeProject || !activeOutput || downloadingMode) return;
        downloadAbortRef.current?.abort();
        const controller = new AbortController();
        downloadAbortRef.current = controller;
        setDownloadingMode(downloadType);
        try {
            if (downloadType === "video") {
                await downloadBrowserMedia({
                    storageKey: `resource:${activeOutput.resourceId}`,
                    fileName: `${(activeProject.title || "复刻成片").replace(/[\\/:*?"<>|]/g, "-")}.mp4`,
                });
            } else {
                await downloadVideoReplicationComparison(activeProject.id, activeOutput.id, controller.signal);
            }
        } catch (error) {
            if (!controller.signal.aborted) {
                message.error(error instanceof Error ? error.message : "下载失败，请稍后重试");
            }
        } finally {
            downloadAbortRef.current = null;
            setDownloadingMode(null);
        }
    };

    const handleRegenerateClick = () => {
        if (!state.missing && state.video?.resourceId) {
            void state.generate();
            return;
        }
        if (activeProject) {
            void state.regenerate(activeProject);
        }
    };

    const notesCount = Array.from(state.notes).length;
    const agentCredits = state.publicConfig?.viralRecognizeCredits ?? 0;
    const totalEstimated = state.estimate.credits !== null ? state.estimate.credits + agentCredits : null;

    const savedProductCount = state.slotImages("product").length + state.slotImages("detail").length + state.slotImages("packaging").length;
    const savedModelCount = state.slotImages("model").length;
    const savedBgCount = state.slotImages("background").length;

    const lockMode = kindConfig.lock;
    const validLock = lockMode && state.video && state.regions?.trackingId && state.regions.resourceId === state.video.resourceId && state.regions.kind === lockMode;

    // 音频选项：按当前模型能力和复刻目标动态呈现 保留原声 / 沿用音色 / 替换音色 / 静音
    const keepAudioOption =
        state.adaptProductSpeech && state.canGenerateAudio
            ? {
                  value: "keep" as AudioChoice,
                  label: "沿用音色",
                  hint: "保留原片伴奏与节奏，沿用原片人声音色改写新商品台词",
                  icon: <Volume2 className="size-3.5" />,
              }
            : {
                  value: "keep" as AudioChoice,
                  label: "保留原声",
                  hint: "完整保留参考视频的原声音轨",
                  icon: <Volume2 className="size-3.5" />,
              };

    const audioOptions = [
        keepAudioOption,
        {
            value: "replace" as AudioChoice,
            label: "替换音色",
            hint: state.adaptProductSpeech ? "上传或录制单人音色，按新商品改写口播" : "上传或录制单人音色，按原片台词配音",
            icon: <Sparkles className="size-3.5" />,
        },
        {
            value: "mute" as AudioChoice,
            label: "静音",
            hint: "生成无声视频成片",
            icon: <VolumeX className="size-3.5" />,
        },
    ];

    return (
        <section className="swb-rep-panel" aria-label="复刻素材与参数编辑" {...materialPaste}>
            <input
                ref={fileInputRef}
                type="file"
                hidden
                multiple
                accept="image/*"
                onChange={(event) => {
                    const slot = activeFileSlotRef.current;
                    if (slot) void state.addImageFiles(slot, [...(event.target.files || [])]);
                    event.target.value = "";
                }}
            />

            <div className="swb-editor-scroll">
                {/* 7.2 组合替换模式：替换内容多选器 */}
                {isCombination ? (
                    <div className="swb-field-group">
                        <div className="swb-field-head">
                            <span className="swb-field-title">替换内容</span>
                            <span className="swb-field-sub">可任意组合多选，未勾选项不参与本次生成</span>
                        </div>
                        <div className="swb-combo-toggles" role="group" aria-label="选择要替换的内容">
                            {[
                                { id: "product" as const, label: "商品", tip: "替换原片中的核心商品，保留手持、摆放与使用动作", icon: <Box className="size-4" />, saved: savedProductCount },
                                { id: "model" as const, label: "模特", tip: "替换原片中的出镜人物形象，保留动作表情与镜头节奏", icon: <User className="size-4" />, saved: savedModelCount },
                                { id: "background" as const, label: "背景", tip: "替换原片的空间环境背景，自然匹配透视与环境光影", icon: <ImageIcon className="size-4" />, saved: savedBgCount },
                            ].map((item) => {
                                const active = state.combinationTargets.includes(item.id);
                                return (
                                    <Tooltip key={item.id} title={item.tip} mouseEnterDelay={0.3}>
                                        <motion.button
                                            type="button"
                                            className="swb-combo-btn"
                                            aria-pressed={active}
                                            whileHover={reduced ? undefined : { y: -1 }}
                                            whileTap={reduced ? undefined : { scale: 0.98 }}
                                            onClick={() => toggleCombinationTarget(item.id)}
                                        >
                                            <span style={{ display: "inline-flex", alignItems: "center", gap: 8 }}>
                                                {item.icon}
                                                <span>{item.label}</span>
                                            </span>
                                            {active ? <Check className="size-4" /> : item.saved > 0 ? <span style={{ fontSize: 11, color: "var(--swb-muted)" }}>已存{item.saved}</span> : null}
                                        </motion.button>
                                    </Tooltip>
                                );
                            })}
                        </div>
                    </div>
                ) : null}

                {/* 框选模式锁定提示条 */}
                {lockMode ? (
                    <div
                        style={{
                            display: "flex",
                            alignItems: "center",
                            justifyContent: "space-between",
                            gap: 12,
                            padding: "11px 14px",
                            borderRadius: 12,
                            border: `1px solid ${validLock ? "color-mix(in srgb, var(--swb-accent) 40%, transparent)" : "var(--swb-border)"}`,
                            background: validLock ? "var(--swb-accent-soft)" : "var(--swb-surface-2)",
                        }}
                    >
                        <div style={{ display: "flex", alignItems: "center", gap: 8, fontSize: 13 }}>
                            <SquareDashedMousePointer className="size-4" style={{ color: validLock ? "var(--swb-accent)" : "var(--swb-text-2)", flexShrink: 0 }} />
                            <span style={{ color: "var(--swb-text)" }}>
                                {validLock
                                    ? `已在原片锁定 ${state.regions!.boxes.length} 个${lockMode === "product" ? "商品" : "人物"}并完成全片跟踪`
                                    : !state.video?.resourceId
                                      ? `请先在左侧上传参考视频，再框选要替换的${lockMode === "product" ? "商品" : "人物"}`
                                      : `请在参考视频画面上框选要替换的${lockMode === "product" ? "商品" : "人物"}`}
                            </span>
                        </div>
                        <button type="button" className="swb-btn" style={{ height: 30, padding: "0 11px", fontSize: 12, flexShrink: 0 }} disabled={!state.video?.resourceId || Boolean(state.video?.uploading)} onClick={onOpenRegionLock}>
                            <span>{validLock ? "重新框选" : lockMode === "product" ? "去框选商品" : "去框选人物"}</span>
                        </button>
                    </div>
                ) : null}

                {/* 动态主素材上传区 */}
                <div className="swb-field-group">
                    {!isCombination ? (
                        <div className="swb-field-head">
                            <span className="swb-field-title">替换素材</span>
                            <span className="swb-field-sub">支持拖拽上传或 Ctrl+V 粘贴图片</span>
                        </div>
                    ) : null}

                    {activeVisiblePrimarySlots.length > 0 ? (
                        <motion.div
                            layout={!reduced}
                            style={{
                                display: "grid",
                                gridTemplateColumns: activeVisiblePrimarySlots.length > 1 ? "repeat(auto-fit, minmax(230px, 1fr))" : "minmax(0, 1fr)",
                                gap: 12,
                            }}
                        >
                            <AnimatePresence initial={false} mode="popLayout">
                                {activeVisiblePrimarySlots.map((slot) => {
                                    const slotImgs = state.slotImages(slot.key).filter((img) => img.category === slot.category);
                                    const blocked = Boolean(slot.requires && !state.slotImages(slot.requires).some((img) => img.resourceId));
                                    return (
                                        <SlotUploadCard
                                            key={`${slot.category}:${slot.key}`}
                                            slot={slot}
                                            images={slotImgs}
                                            blocked={blocked}
                                            busy={state.submitting}
                                            onPickFiles={pickFiles}
                                            onOpenLibrary={openMaterialLibrary}
                                            onDropFiles={(targetSlot, files) => void state.addImageFiles(targetSlot, files)}
                                            onRemoveImage={state.removeImage}
                                        />
                                    );
                                })}
                            </AnimatePresence>
                        </motion.div>
                    ) : (
                        <div
                            style={{
                                padding: "18px 16px",
                                borderRadius: 12,
                                border: "1px dashed var(--swb-border-strong)",
                                color: "var(--swb-muted)",
                                fontSize: 13,
                                textAlign: "center",
                            }}
                        >
                            请在上方勾选至少一项要替换的内容（商品、模特或背景）
                        </div>
                    )}

                    {/* 商品智能识别主体与新商品名称 */}
                    <InlineProductFields state={state} />

                    {/* 补充商品素材（细节图 / 参数表 / 包装图）默认折叠 */}
                    {showProductSupplements ? (
                        <div className="swb-supplement-fold">
                            <button type="button" className="swb-supplement-head" aria-expanded={supplementOpen} onClick={() => setSupplementOpen((prev) => !prev)}>
                                <span style={{ display: "inline-flex", alignItems: "center", gap: 8 }}>
                                    <span>补充商品素材（细节图、参数表、包装图）</span>
                                    {supplementCount > 0 ? (
                                        <span
                                            style={{
                                                padding: "1px 7px",
                                                borderRadius: 6,
                                                background: "var(--swb-accent-soft)",
                                                color: "var(--swb-accent)",
                                                fontSize: 11.5,
                                            }}
                                        >
                                            已传 {supplementCount} 张
                                        </span>
                                    ) : (
                                        <span style={{ fontSize: 12, color: "var(--swb-muted)" }}>选填</span>
                                    )}
                                </span>
                                <ChevronDown
                                    className="size-4"
                                    style={{
                                        transform: supplementOpen ? "rotate(180deg)" : "none",
                                        transition: "transform 160ms ease",
                                    }}
                                />
                            </button>

                            <AnimatePresence initial={false}>
                                {supplementOpen ? (
                                    <motion.div
                                        key="supplement-body"
                                        initial={reduced ? false : { height: 0, opacity: 0 }}
                                        animate={{ height: "auto", opacity: 1 }}
                                        exit={reduced ? { opacity: 0 } : { height: 0, opacity: 0 }}
                                        transition={{ duration: 0.2, ease: [0.22, 1, 0.36, 1] }}
                                        style={{ overflow: "hidden" }}
                                    >
                                        <div className="swb-supplement-body">
                                            {supplementSlots.map((slot) => {
                                                const imgs = state.slotImages(slot.key).filter((img) => img.category === slot.category);
                                                return (
                                                    <SlotUploadCard
                                                        key={`${slot.category}:${slot.key}`}
                                                        slot={slot}
                                                        images={imgs}
                                                        blocked={false}
                                                        busy={state.submitting}
                                                        compact
                                                        onPickFiles={pickFiles}
                                                        onOpenLibrary={openMaterialLibrary}
                                                        onDropFiles={(targetSlot, files) => void state.addImageFiles(targetSlot, files)}
                                                        onRemoveImage={state.removeImage}
                                                    />
                                                );
                                            })}
                                        </div>
                                    </motion.div>
                                ) : null}
                            </AnimatePresence>
                        </div>
                    ) : null}

                    {/* 换脸肖像授权 */}
                    {kindConfig.consent ? (
                        <label
                            style={{
                                display: "inline-flex",
                                alignItems: "center",
                                gap: 8,
                                fontSize: 13,
                                color: "var(--swb-text-2)",
                                cursor: "pointer",
                            }}
                        >
                            <input type="checkbox" checked={state.faceConsent} onChange={(event) => state.setFaceConsent(event.target.checked)} style={{ accentColor: "#c5f76a" }} />
                            <span>我确认已取得所上传人物照片的合法肖像授权</span>
                        </label>
                    ) : null}
                </div>

                {/* 7.3 补充说明输入框 + @引用素材 */}
                <div className="swb-field-group">
                    <div className="swb-field-head">
                        <label htmlFor={notesId} className="swb-field-title">
                            补充说明
                        </label>
                        <Tooltip title="在提示词中精准点名已上传的商品图、模特图或参考视频">
                            <button type="button" className="swb-helper-link" onClick={triggerMentionButton}>
                                <AtSign className="size-3.5" />
                                <span>引用素材</span>
                            </button>
                        </Tooltip>
                    </div>

                    <div className="swb-notes-box">
                        <textarea
                            id={notesId}
                            ref={textareaRef}
                            aria-label="视频提示词"
                            rows={3}
                            value={state.notes}
                            placeholder={`选填：输入补充要求或输入 @ 引用素材。例如：${VIDEO_GUIDES[mode].example}`}
                            onChange={(event) => handleNotesChange(event.target.value, event.target.selectionStart)}
                            onKeyDown={handleNotesKeyDown}
                            onBlur={() => window.setTimeout(() => setMention(null), 150)}
                        />
                        <div className="swb-notes-foot">
                            <span>输入 @ 可点名具体商品图、模特或参考视频</span>
                            <span style={{ color: notesCount > kindConfig.notesLimit ? "var(--swb-danger)" : undefined }}>
                                {notesCount}/{kindConfig.notesLimit}
                            </span>
                        </div>

                        <AnimatePresence>
                            {mention && mentionables.length > 0 ? (
                                <ShopPromptPopup anchor={textareaRef}>
                                    <motion.div className="sp-mention svc-mention" initial={{ opacity: 0, y: -4, scale: 0.98 }} animate={{ opacity: 1, y: 0, scale: 1 }} exit={{ opacity: 0, y: -4 }} transition={{ duration: 0.14 }}>
                                        <div className="sp-list-title">引用已上传素材</div>
                                        {mentionables.map((item, idx) => (
                                            <button
                                                key={`${item.category}:${item.resourceId}:${idx}`}
                                                type="button"
                                                data-active={idx === mention.active || undefined}
                                                onMouseDown={(event) => {
                                                    event.preventDefault();
                                                    insertMention(item);
                                                }}
                                                onMouseEnter={() => setMention({ ...mention, active: idx })}
                                            >
                                                {item.thumb ? (
                                                    <img src={item.thumb} alt="" />
                                                ) : (
                                                    <span className="svc-mention-icon">{item.kind === "video" ? <Video className="size-3.5" /> : item.kind === "audio" ? <Music2 className="size-3.5" /> : <ImageIcon className="size-3.5" />}</span>
                                                )}
                                                <span>{item.token}</span>
                                            </button>
                                        ))}
                                    </motion.div>
                                </ShopPromptPopup>
                            ) : null}
                        </AnimatePresence>
                    </div>
                </div>

                {/* 7.3 音频模式 */}
                {kindConfig.audio === "modes" ? (
                    <div className="swb-field-group">
                        <div className="swb-field-head">
                            <span className="swb-field-title">音频模式</span>
                            <span className="swb-field-sub">{state.adaptProductSpeech ? "含商品/服饰替换时支持自动改写口播" : "根据所选模型动态适配"}</span>
                        </div>

                        <div className="swb-audio-seg" role="radiogroup" aria-label="音频模式">
                            {audioOptions.map((opt) => {
                                const disabled = opt.value === "replace" && (!state.canGenerateAudio || !state.voiceSupported) && state.audio !== "replace";
                                const active = state.audio === opt.value;
                                return (
                                    <Tooltip key={opt.value} title={disabled ? "当前模型不支持参考音色配音，请切换支持音频参考的模型（如 Seedance 2.0）" : opt.hint}>
                                        <button
                                            type="button"
                                            role="radio"
                                            aria-checked={active}
                                            disabled={disabled}
                                            className="swb-audio-pill-btn"
                                            data-active={active || undefined}
                                            aria-pressed={active}
                                            style={{ opacity: disabled ? 0.45 : 1 }}
                                            onClick={() => chooseAudioMode(opt.value)}
                                        >
                                            {active ? <motion.span layoutId="rep-audio-mode-pill" className="swb-audio-pill-bg" transition={reduced ? { duration: 0 } : { type: "spring", stiffness: 520, damping: 36 }} /> : null}
                                            <span className="swb-audio-pill-label">
                                                {opt.icon}
                                                <span>{opt.label}</span>
                                            </span>
                                        </button>
                                    </Tooltip>
                                );
                            })}
                        </div>

                        {state.audio === "replace" ? (
                            <div
                                data-material-paste="voice"
                                style={{
                                    display: "flex",
                                    alignItems: "center",
                                    justifyContent: "space-between",
                                    gap: 12,
                                    padding: "10px 14px",
                                    borderRadius: 10,
                                    border: "1px solid var(--swb-border)",
                                    background: "var(--swb-surface-2)",
                                }}
                            >
                                {voices.length > 0 ? (
                                    <>
                                        <div style={{ display: "flex", alignItems: "center", gap: 10, minWidth: 0 }}>
                                            <button type="button" className="swb-icon-btn" aria-label={playingVoice ? "暂停试听参考音色" : "试听参考音色"} disabled={!voices[0].resourceId} onClick={toggleVoicePreview}>
                                                {playingVoice ? <Pause className="size-4" /> : <Play className="size-4" />}
                                            </button>
                                            <div style={{ display: "flex", flexDirection: "column", minWidth: 0 }}>
                                                <strong
                                                    style={{
                                                        fontSize: 13,
                                                        color: "var(--swb-text)",
                                                        overflow: "hidden",
                                                        textOverflow: "ellipsis",
                                                        whiteSpace: "nowrap",
                                                    }}
                                                >
                                                    {voices[0].name || "已选参考音色"}
                                                </strong>
                                                <small style={{ fontSize: 11.5, color: "var(--swb-muted)" }}>
                                                    {!state.voiceSupported ? "当前模型不支持参考音色，请切换模型" : state.adaptProductSpeech ? "仅提取音色，台词按新商品改写" : "提取音色，按原片台词配音"}
                                                </small>
                                            </div>
                                        </div>
                                        <div style={{ display: "flex", alignItems: "center", gap: 6, flexShrink: 0 }}>
                                            <button type="button" className="swb-btn is-ghost" style={{ height: 30, fontSize: 12 }} onClick={() => setAudioLibOpen(true)}>
                                                更换音色
                                            </button>
                                            <button
                                                type="button"
                                                className="swb-icon-btn"
                                                aria-label="移除参考音色"
                                                onClick={() => {
                                                    voicePlayerRef.current?.pause();
                                                    setPlayingVoice(false);
                                                    state.removeImage(voices[0].id);
                                                }}
                                            >
                                                <X className="size-3.5" />
                                            </button>
                                        </div>
                                    </>
                                ) : (
                                    <>
                                        <div style={{ display: "flex", alignItems: "center", gap: 8, fontSize: 12.5, color: "var(--swb-text-2)" }}>
                                            <Mic className="size-4" style={{ color: "var(--swb-accent)" }} />
                                            <span>请上传或录制一段清晰的单人语音（最长 {state.maxVoiceSeconds} 秒）</span>
                                        </div>
                                        <button type="button" className="swb-btn" style={{ height: 30, fontSize: 12, flexShrink: 0 }} onClick={() => setAudioLibOpen(true)}>
                                            选择 / 录制音色
                                        </button>
                                    </>
                                )}
                            </div>
                        ) : null}
                    </div>
                ) : null}

                {/* 7.3 模型选择与视频参数 */}
                <div className="swb-field-group">
                    <div className="swb-field-head">
                        <span className="swb-field-title">模型与参数</span>
                        {state.video?.resourceId && (state.durationWarning || state.estimatedVideoTasks > 0) ? (
                            <span className="swb-field-sub" style={{ color: state.durationWarning ? "var(--swb-warn)" : undefined }}>
                                {state.durationWarning || `预计成片 ${state.outputSeconds} 秒 · 自动分 ${state.estimatedVideoTasks} 段生成`}
                            </span>
                        ) : null}
                    </div>

                    <div style={{ display: "flex", alignItems: "center", gap: 10, flexWrap: "wrap" }}>
                        <ModelPicker
                            config={state.config}
                            value={state.selectedModel}
                            onChange={state.setModel}
                            capability="video"
                            className="creation-model-picker svc-video-model"
                            placeholder="选择视频模型"
                            placement="topLeft"
                            showSelectedPrice={false}
                            showOptionPrices
                            adaptiveTrigger
                            mobileBack
                            modelFilter={state.systemModel}
                        />
                        <ReplicationSpecPopover state={state} ratioChoice={kindConfig.canvas === "ratio"} />
                    </div>
                </div>
            </div>

            {/* 7.3 & 8.2 固定右下操作栏：预计积分 + 缺失提示 + 主次操作按钮 */}
            <footer className="swb-editor-footer">
                <div style={{ display: "flex", flexDirection: "column", gap: 4, minWidth: 0 }}>
                    {state.creditsEnabled ? (
                        <div className="swb-credit-quote" title="预计积分消耗">
                            <span>预计消耗</span>
                            <CreditStar />
                            <strong>{totalEstimated !== null ? <RollingCreditAmount value={totalEstimated} maximumFractionDigits={4} /> : state.estimate.label || "--"}</strong>
                        </div>
                    ) : null}

                    {state.submitting ? (
                        <span className="swb-missing-hint" role="status">
                            正在提交复刻任务，请稍候…
                        </span>
                    ) : state.missing ? (
                        <span className="swb-missing-hint is-alert" role="status">
                            需补充：{state.missing}
                        </span>
                    ) : (
                        <span className="swb-missing-hint">素材与参数已就绪，可直接开始复刻</span>
                    )}
                </div>

                <div style={{ display: "flex", alignItems: "center", gap: 10, marginLeft: "auto", flexWrap: "wrap" }}>
                    {isCompletedView && activeProject && activeOutput ? (
                        <>
                            <button type="button" className="swb-btn is-ghost" style={{ height: 42, fontSize: 13 }} onClick={() => onOpenReview(activeProject)}>
                                <FileCheck2 className="size-4" />
                                <span>核对替换效果</span>
                            </button>

                            <button
                                type="button"
                                className="swb-btn"
                                style={{ height: 44, padding: "0 16px", fontSize: 13.5, fontWeight: 500 }}
                                disabled={state.submitting}
                                title={!state.missing ? "按当前右侧编辑后的素材与参数再次生成新版本" : "按该成片原有素材与参数重新生成"}
                                onClick={handleRegenerateClick}
                            >
                                {state.submitting ? <LoaderCircle className="size-4 animate-spin" /> : <RefreshCw className="size-4" />}
                                <span>重新生成</span>
                            </button>

                            {activeRefVideo?.resourceId ? (
                                <Dropdown
                                    trigger={["click"]}
                                    placement="topRight"
                                    menu={{
                                        items: [
                                            { key: "video", label: "下载复刻成片 (MP4)", icon: <Download className="size-3.5" /> },
                                            { key: "comparison", label: "下载前后对比视频", icon: <Columns2 className="size-3.5" /> },
                                        ],
                                        onClick: ({ key }) => void handleDownload(key === "comparison" ? "comparison" : "video"),
                                    }}
                                >
                                    <button type="button" className="swb-generate-btn" style={{ height: 44 }} disabled={Boolean(downloadingMode)}>
                                        {downloadingMode ? <LoaderCircle className="size-4 animate-spin" /> : <Download className="size-4" />}
                                        <span>{downloadingMode ? "下载中…" : "下载视频"}</span>
                                        <ChevronDown className="size-3.5" />
                                    </button>
                                </Dropdown>
                            ) : (
                                <button type="button" className="swb-generate-btn" style={{ height: 44 }} disabled={Boolean(downloadingMode)} onClick={() => void handleDownload("video")}>
                                    {downloadingMode ? <LoaderCircle className="size-4 animate-spin" /> : <Download className="size-4" />}
                                    <span>{downloadingMode ? "下载中…" : "下载视频"}</span>
                                </button>
                            )}
                        </>
                    ) : (
                        <Tooltip title={state.missing ? `请先完成：${state.missing}` : activeStatus === "failed" ? "素材与参数已恢复就绪，点击使用当前配置再次生成" : "按左侧参考视频与当前替换素材开始生成高还原复刻成片"}>
                            <motion.button
                                type="button"
                                className="swb-generate-btn"
                                disabled={Boolean(state.missing) || state.submitting}
                                aria-busy={state.submitting}
                                whileHover={reduced || Boolean(state.missing) || state.submitting ? undefined : { y: -1 }}
                                whileTap={reduced || Boolean(state.missing) || state.submitting ? undefined : { scale: 0.98 }}
                                onClick={() => void state.generate()}
                            >
                                {state.submitting ? <LoaderCircle className="size-4 animate-spin" /> : activeStatus === "failed" ? <RefreshCw className="size-4" /> : null}
                                <span>{state.submitting ? "提交中…" : activeStatus === "failed" ? "再次生成" : "开始复刻"}</span>
                            </motion.button>
                        </Tooltip>
                    )}
                </div>
            </footer>

            {/* 素材库弹窗群 */}
            {garmentSlot ? (
                <TryOnReferenceLibrary
                    kind="garment"
                    room={Math.max(0, garmentSlot.max - state.slotImages(garmentSlot.key).filter((img) => img.category === garmentSlot.category).length)}
                    onClose={() => setGarmentSlot(null)}
                    onPersonal={() => {
                        setAssetSlot(garmentSlot);
                        setGarmentSlot(null);
                    }}
                    onPick={(selections) => addGarmentReferences(garmentSlot, selections)}
                />
            ) : null}

            {modelSlot ? (
                <ScriptModelLibrary
                    open
                    max={Math.max(0, modelSlot.max - state.slotImages(modelSlot.key).filter((item) => item.category === modelSlot.category).length)}
                    current={state
                        .slotImages(modelSlot.key)
                        .filter((item) => item.category === modelSlot.category && item.resourceId)
                        .map((item) => ({ resourceId: item.resourceId, name: item.name }))}
                    disabled={state.submitting}
                    onClose={() => setModelSlot(null)}
                    onPick={(items) => state.addPickedImages(modelSlot, items)}
                />
            ) : null}

            <ShopMediaLibrary
                kind="audio"
                guided
                open={audioLibOpen}
                max={1}
                current={voices.filter((item) => item.resourceId).map((item) => ({ resourceId: item.resourceId, name: item.name }))}
                onClose={() => setAudioLibOpen(false)}
                onPick={(items) => {
                    voices.forEach((item) => state.removeImage(item.id));
                    state.addPickedImages(VOICE_SLOT, items);
                    if (kindConfig.audio === "modes") state.setAudio("replace");
                }}
                onUpload={async (files) => {
                    voices.forEach((item) => state.removeImage(item.id));
                    await state.addImageFiles(VOICE_SLOT, files);
                    if (kindConfig.audio === "modes") state.setAudio("replace");
                }}
                recordSeconds={Math.min(15, state.maxVoiceSeconds || 15)}
            />

            {assetSlot ? (
                <WorkbenchAssetPicker
                    open
                    accept={["image"]}
                    maxCount={Math.max(0, assetSlot.max - state.slotImages(assetSlot.key).filter((img) => img.category === assetSlot.category).length)}
                    slotName={assetSlot.label}
                    onClose={() => setAssetSlot(null)}
                    onPick={(picked) => state.addPickedImages(assetSlot, picked)}
                />
            ) : null}
        </section>
    );
}
