import { useNativeDropState } from "@/hooks/use-native-drop-state";
import { App, Input, Switch } from "antd";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { ArrowRight, AtSign, Check, Lightbulb, LoaderCircle, Mic, Paintbrush, Plus, Scissors, Sparkles, UserRound, Video, Wand2, X, Zap } from "lucide-react";
import { useEffect, useId, useMemo, useRef, useState, type DragEvent, type RefObject } from "react";

import type { CanvasResourceMentionTextareaActions } from "@/components/canvas/canvas-resource-mention-textarea";
import { Select } from "@/components/ui/base/select";
import { AntTooltip as Tooltip } from "@/components/ui/base/tooltip/ant-tooltip";
import { CreditStar } from "@/components/ui/credit-star";
import { ReferencePromptTextarea } from "@/components/ui/reference-prompt-textarea";
import { linkProgressText } from "@/pages/ecommerce/video/link-progress";
import { referencePick } from "@/pages/ecommerce/video/reference-link-dialog";
import type { EcommerceVideoState } from "@/pages/ecommerce/video/use-ecommerce-video";
import type { ViralPlan } from "@/pages/ecommerce/video/use-viral-plan";
import { TrimVideoModal } from "@/pages/ecommerce/video/video-editors";
import type { MaterialSlot } from "@/pages/ecommerce/video/video-kinds";
import { viralReferenceItems } from "@/pages/ecommerce/video/viral-reference-images";
import { creditsLabel, useScriptCreditsQuote, useViralMedia, ViralPreviewModal } from "@/pages/ecommerce/video/viral-script-panel";
import { resourceFileUrl } from "@/services/api/resources";
import type { StudioCatalog } from "@/services/api/studio-catalog";
import { SCRIPT_FORMATS, type ScriptFormat } from "../script-formats";
import { SCRIPT_FORMAT_COVERS } from "../shop-covers";
import { ShopMediaLibrary } from "../shop-media-library";
import { useMaterialPaste } from "../use-material-paste";
import { DRAMA_COMMERCE_FORMAT, DRAMA_STYLES, dramaStyle } from "./drama-styles";
import { studioCover } from "./library/studio-covers";
import { BrainButtonLabel, ScriptBrainModal, type BrainView } from "./script-brain";
import { SCRIPT_MODEL_LIMIT } from "./script-model-catalog";
import { ScriptModelLibrary } from "./script-model-library";
import { ScriptDouyinPackButton } from "./script-douyin-pack-button";
import { ScriptModelButton, ScriptPop, ScriptSpecButton } from "./script-spec";
import { applyRichStudioChoicePrompt, buildRichSceneFormatPrompt } from "./script-studio-prompt";
import { StudioQuickPicker } from "./studio-quick-picker";
import { VideoMediaStack, type MediaDeckItem } from "./video-media-stack";

export type CreationMode = "free" | "brain";
type CreativeTabKind = "hook" | "style" | "creative";

const CREATIVE_TABS: ReadonlyArray<{
    kind: CreativeTabKind;
    label: string;
    tip: string;
    collection: "hooks" | "styles" | "creatives";
    icon: typeof Zap;
}> = [
    { kind: "hook", label: "Hook", tip: "设定黄金前 3 秒开场留人悬念与视觉抓手", collection: "hooks", icon: Zap },
    { kind: "style", label: "风格", tip: "定义整体镜头影调、光影氛围与商业视觉审美", collection: "styles", icon: Paintbrush },
    { kind: "creative", label: "创意", tip: "套用成熟高转化叙事结构与爆款拍摄编排", collection: "creatives", icon: Lightbulb },
];

const KNOWN_SCENE_PROMPTS = SCRIPT_FORMATS.filter((item) => item.id !== "free").flatMap((item) => [buildRichSceneFormatPrompt(item), item.examples[0] || ""].filter(Boolean));

export function VideoCreationComposer({
    state,
    p,
    format,
    creationMode,
    onCreationModeChange,
    onClearFormat,
    studioCatalog,
    textareaRef,
    onSubmittedVideo,
}: {
    state: EcommerceVideoState;
    p: ViralPlan;
    format: ScriptFormat;
    creationMode: CreationMode;
    onCreationModeChange: (mode: CreationMode) => void;
    onClearFormat: () => void;
    studioCatalog?: StudioCatalog;
    textareaRef?: RefObject<HTMLTextAreaElement | null>;
    compact?: boolean;
    onSubmittedVideo?: () => void;
}) {
    const { message } = App.useApp();
    const reduced = useReducedMotion();
    const productNameID = useId();
    const media = useViralMedia(p);
    const [brainOpen, setBrainOpen] = useState(false);
    const [brainView, setBrainView] = useState<BrainView>(1);
    const [previewOpen, setPreviewOpen] = useState(false);
    const [creativeTab, setCreativeTab] = useState<CreativeTabKind>("creative");
    const [dragging, setDragging] = useNativeDropState();
    const imageInput = useRef<HTMLInputElement>(null);
    const [modelLib, setModelLib] = useState(false);
    const [videoLib, setVideoLib] = useState(false);
    const [audioLib, setAudioLib] = useState(false);
    const [trimOpen, setTrimOpen] = useState(false);
    const ownTextarea = useRef<HTMLTextAreaElement>(null);
    const textarea = textareaRef || ownTextarea;
    const promptActions = useRef<CanvasResourceMentionTextareaActions | null>(null);

    useEffect(() => {
        setBrainOpen(false);
        setBrainView(1);
        setPreviewOpen(false);
    }, [p.materialReset]);

    const isFreeFormat = format.id === "free";
    const isBrainMode = creationMode === "brain";
    const dramaCommerce = format.id === DRAMA_COMMERCE_FORMAT;
    const selectedDramaStyle = dramaStyle(p.options.dramaStyle);
    const productLabel = !isBrainMode && isFreeFormat ? "商品 / 素材" : "商品图片";
    const audioLabel = "参考音频";

    const productSlot: MaterialSlot = {
        key: "viral-product",
        category: "product_image",
        label: productLabel,
        max: Math.max(0, p.limit - p.planningReferences.length),
        note: `最多 ${p.limit} 张`,
        tip: "product",
    };
    const modelSlot: MaterialSlot = {
        key: "viral-reference",
        category: "viral_reference_image",
        label: "角色 / 模特",
        max: Math.min(SCRIPT_MODEL_LIMIT, Math.max(0, p.limit - Math.max(1, p.productImages.length))),
        note: "人物形象参考",
        tip: "model",
    };
    const voiceSlot: MaterialSlot = {
        key: "voice",
        category: "voice_audio",
        label: audioLabel,
        media: "audio",
        max: p.maxAudios,
        note: `最多 ${p.maxAudios} 段`,
        tip: "voice",
    };

    const productImages = p.productImages;
    const availableAudioCount = Math.max(0, p.maxAudios - p.voices.length);
    const recognizeFee = state.publicConfig?.viralRecognizeCredits || 0;
    const reusableScript = Boolean(p.selected && p.fresh && !p.scriptModelIssue && p.selected.requestedSeconds === p.seconds);
    const directFee = reusableScript ? 0 : recognizeFee + (state.publicConfig?.viralScriptCredits || 0);
    const quote = useScriptCreditsQuote(state, p, reusableScript);
    const quotedSegments = quote.segments;
    const referenceItems = viralReferenceItems(p);

    const works = useMemo(
        () =>
            state.projects.flatMap((project) =>
                (project.outputs || [])
                    .filter((output) => output.resourceId && output.status === "succeeded")
                    .map((output) => ({
                        resourceId: output.resourceId,
                        name: project.title || "商品视频",
                        durationMs: output.durationMs,
                    })),
            ),
        [state.projects],
    );

    const videoKey = state.video?.resourceId || "";
    const lastVideo = useRef(videoKey);
    useEffect(() => {
        if (videoKey && videoKey !== lastVideo.current) setVideoLib(false);
        lastVideo.current = videoKey;
    }, [videoKey]);

    const videoReady = Boolean(state.video?.resourceId && !state.video.uploading);
    const modelReferenceSeconds = state.profile?.references.maxVideoDurationSeconds || 0;
    const referenceTrimLimit = modelReferenceSeconds > 0 ? Math.min(state.maxReferenceSeconds, modelReferenceSeconds) : state.maxReferenceSeconds;
    const referenceClipMs = state.clipMs || state.video?.durationMs || 0;
    const overReferenceLimit = Boolean(state.video && referenceClipMs > referenceTrimLimit * 1000 + 50);
    const overReferenceLimitKey = overReferenceLimit && videoReady ? `${state.video!.previewUrl}:${referenceTrimLimit}:${referenceClipMs}` : "";
    useEffect(() => {
        if (overReferenceLimitKey) setTrimOpen(true);
    }, [overReferenceLimitKey]);

    const addImages = async (files: File[], slot = productSlot) => {
        if (p.running || p.hydrating) return;
        const images = files.filter((file) => file.type.startsWith("image/"));
        if (!images.length) return;
        if (!p.limit) {
            message.warning(state.profile ? "当前模型不支持参考图片，请切换视频模型" : "正在读取模型能力，请稍候");
            return;
        }
        await state.addImageFiles(slot, images);
    };

    const onPickFiles = (files: File[]) => {
        if (p.running || p.hydrating) return;
        const images = files.filter((file) => file.type.startsWith("image/"));
        const video = files.find((file) => file.type.startsWith("video/") || /\.(mp4|mov)$/i.test(file.name));
        const audios = files.filter((file) => file.type.startsWith("audio/") || /\.(mp3|wav|m4a|aac|ogg|flac)$/i.test(file.name));
        if (images.length) void addImages(images);
        if (video) void state.addVideoFile(video);
        if (audios.length) {
            if (!p.maxAudios) message.warning(`当前模型不支持${audioLabel}`);
            else void state.addImageFiles(voiceSlot, audios);
        }
    };

    const onDrop = (event: DragEvent<HTMLDivElement>) => {
        event.preventDefault();
        setDragging(false);
        onPickFiles(Array.from(event.dataTransfer.files || []));
    };

    const showRoleSlot = isBrainMode || !isFreeFormat || p.planningReferences.length > 0;

    const materialPaste = useMaterialPaste({
        targets: {
            product: {
                kind: "image",
                label: productLabel,
                room: Math.max(0, productSlot.max - productImages.length),
                blocked: p.limit ? undefined : "当前模型不支持参考图片",
                addFiles: (files) => addImages(files),
                addImageResources: (images) => state.addPickedImages(productSlot, images),
            },
            ...(showRoleSlot
                ? {
                      model: {
                          kind: "image" as const,
                          label: "角色图",
                          room: Math.max(0, modelSlot.max - p.planningReferences.length),
                          blocked: p.limit ? undefined : "当前模型不支持参考图片",
                          addFiles: (files: File[]) => addImages(files, modelSlot),
                          addImageResources: (images: Array<{ resourceId: string; name: string }>) => state.addPickedImages(modelSlot, images),
                      },
                  }
                : {}),
            video: { kind: "video", label: "参考视频", addFiles: (files) => state.addVideoFile(files[0]) },
            audio: {
                kind: "audio",
                label: audioLabel,
                room: availableAudioCount,
                blocked: p.maxAudios ? undefined : `当前模型不支持${audioLabel}`,
                addFiles: (files) => state.addImageFiles(voiceSlot, files),
            },
        },
        defaults: { image: "product", video: "video", audio: "audio" },
        identity: `${format.id}:${creationMode}`,
        pageFallback: true,
        disabled: p.running || p.hydrating || videoLib || audioLib || modelLib || trimOpen || brainOpen || previewOpen,
        warn: (text) => message.warning(text),
    });

    const insertMention = (label: string) => {
        promptActions.current?.insertTextAtSelection(`@${label} `);
    };

    const startRecognize = async () => {
        if (p.missing) {
            message.warning(p.missing);
            return;
        }
        setBrainView(1);
        setBrainOpen(true);
        await p.run("recognize", {
            mode: "studio",
            format: isFreeFormat ? "" : format.id,
            scene: format.scene,
            ...(state.workspace === "script" ? { studioFlow: true, subtitles: false } : {}),
        });
    };

    const openBrainSession = () => {
        const useGuided = state.workspace === "script";
        const hasScript = p.scriptRunning || (p.scripts.length > 0 && p.fresh && !p.recognizing && (!useGuided || (p.storyReady && !p.scriptModelIssue)));
        const hasLegacyScriptOnly = useGuided && !p.options.studioFlow && !p.story && p.scripts.length > 0 && p.fresh;
        setBrainView(useGuided ? (p.storyRunning ? 2 : hasScript || hasLegacyScriptOnly ? 4 : p.storyReady ? 3 : 1) : hasScript ? 2 : 1);
        setBrainOpen(true);
    };

    const brainSessionActive = Boolean(p.running || (p.analysis && p.fresh) || p.error || p.project?.error);
    const requiresPlanningFirst = isBrainMode || !isFreeFormat || Boolean(state.video);

    const primaryActionLabel = (() => {
        if (p.running) return p.options.mode === "direct" ? "生成中…" : "策划中…";
        if (reusableScript) return "确认生成";
        if (isBrainMode && p.analysis && p.fresh) return "继续策划";
        if (requiresPlanningFirst) return "生成策划";
        return "生成视频";
    })();

    const primaryActionTooltip = (() => {
        if (p.running) return "正在处理当前创作请求，请稍候";
        if (reusableScript) return "策划脚本已就绪，点击核对分镜并提交视频生成";
        if (requiresPlanningFirst) return "由灵犀中枢深度识别商品特征、输出黄金前 3 秒钩子与分镜策划案";
        return "根据您上传的商品素材与画面构想，直接驱动大模型生成高质感成片";
    })();

    const handlePrimarySubmit = () => {
        if (!productImages.some((image) => image.resourceId)) {
            message.warning(isBrainMode ? "请先上传至少一张商品图片" : "请先上传至少一张商品或素材图片");
            return;
        }
        if (reusableScript) {
            setPreviewOpen(true);
            return;
        }
        if (isBrainMode && p.analysis && p.fresh) {
            openBrainSession();
            return;
        }
        if (p.missing) {
            message.warning(p.missing);
            return;
        }
        if (!requiresPlanningFirst) {
            if (quote.loading || quote.failed) {
                message.warning(quote.loading ? "正在读取当前模型报价" : "当前模型报价失败，请稍后重试");
                return;
            }
            void p.run("recognize", { mode: "direct", format: "", scene: format.scene });
            return;
        }
        void startRecognize();
    };

    const choices = p.options.studioChoices || {};
    const selectedTemplate = choices.template ? studioCatalog?.creatives.find((entry) => entry.id === choices.template) : undefined;
    const selectedHook = choices.hook ? studioCatalog?.hooks.find((entry) => entry.id === choices.hook) : undefined;
    const selectedStyle = choices.style ? studioCatalog?.styles.find((entry) => entry.id === choices.style) : undefined;
    const selectedCreative = choices.creative ? studioCatalog?.creatives.find((entry) => entry.id === choices.creative) : undefined;
    const creativeSelectedCount = (["hook", "style", "creative"] as const).filter((key) => Boolean(choices[key])).length;
    const skillOptions = useMemo(() => (studioCatalog?.skills || []).filter((entry) => !entry.disabled), [studioCatalog?.skills]);
    const selectedSkill = skillOptions.find((entry) => entry.id === choices.skill);

    const updateStudioChoice = (kind: "hook" | "style" | "creative" | "skill", id?: string) => {
        const nextChoices = { ...choices, [kind]: id };
        const supplement = applyRichStudioChoicePrompt(p.options.supplement, p.options.studioChoices, nextChoices, studioCatalog, kind, KNOWN_SCENE_PROMPTS, format, format);
        p.patch({ studioChoices: nextChoices, supplement });
        requestAnimationFrame(() => textarea.current?.focus({ preventScroll: true }));
    };

    const removeTemplate = () => {
        const previous = p.options.studioChoices;
        const nextChoices = { ...previous, template: undefined };
        const supplement = applyRichStudioChoicePrompt(p.options.supplement, previous, nextChoices, studioCatalog, "template", KNOWN_SCENE_PROMPTS, format, format);
        p.patch({ studioChoices: nextChoices, supplement });
    };

    const totalEstimatedCredits = (() => {
        if (reusableScript) return quote.credits;
        if (requiresPlanningFirst) return recognizeFee || quote.credits;
        return quote.credits !== null ? quote.credits + directFee : null;
    })();

    const activeCreativeCollection = CREATIVE_TABS.find((tab) => tab.kind === creativeTab) || CREATIVE_TABS[0];
    const activeCreativeOptions = (studioCatalog?.[activeCreativeCollection.collection] || []).filter((entry) => !entry.disabled);
    const activeCreativeSelected = activeCreativeOptions.find((entry) => entry.id === choices[creativeTab]);

    // Resolve prominent active style/template banner data (图13)
    const primaryBanner = useMemo(() => {
        if (selectedTemplate) {
            return {
                badge: "创作模板",
                title: selectedTemplate.label,
                subtitle: selectedTemplate.note || selectedTemplate.category || "已自动注入导演级分镜与卖点结构",
                cover: studioCover(selectedTemplate.id) || SCRIPT_FORMAT_COVERS["drama-commerce"],
                onClear: removeTemplate,
            };
        }
        if (!isFreeFormat) {
            return {
                badge: format.group || "场景方案",
                title: format.label,
                subtitle: format.tagline || "已启用专属营销场景结构与灵犀分镜引导",
                cover: SCRIPT_FORMAT_COVERS[format.id],
                onClear: onClearFormat,
            };
        }
        if (selectedCreative) {
            return {
                badge: "叙事创意",
                title: selectedCreative.label,
                subtitle: selectedCreative.note || selectedCreative.category || "已应用高转化创意编排",
                cover: studioCover(selectedCreative.id),
                onClear: () => updateStudioChoice("creative", undefined),
            };
        }
        return null;
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [selectedTemplate, isFreeFormat, format, selectedCreative]);

    const extraBadges = useMemo(() => {
        const list: Array<{ key: string; prefix: string; label: string; onClear: () => void }> = [];
        if (selectedHook) {
            list.push({ key: "hook", prefix: "Hook", label: selectedHook.label, onClear: () => updateStudioChoice("hook", undefined) });
        }
        if (!isFreeFormat && selectedTemplate) {
            list.push({ key: "scene", prefix: "场景", label: format.label, onClear: onClearFormat });
        }
        if (selectedCreative && primaryBanner?.title !== selectedCreative.label) {
            list.push({
                key: "creative",
                prefix: "创意",
                label: selectedCreative.label,
                onClear: () => updateStudioChoice("creative", undefined),
            });
        }
        if (selectedStyle) {
            list.push({ key: "style", prefix: "风格", label: selectedStyle.label, onClear: () => updateStudioChoice("style", undefined) });
        }
        if (selectedSkill) {
            list.push({ key: "skill", prefix: "Skill", label: selectedSkill.label, onClear: () => updateStudioChoice("skill", undefined) });
        }
        return list;
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [isFreeFormat, format.label, selectedTemplate, selectedHook, selectedStyle, selectedCreative, selectedSkill, primaryBanner?.title]);

    const mediaDeckItems = useMemo<MediaDeckItem[]>(() => {
        const list: MediaDeckItem[] = [];
        productImages.forEach((image, index) => {
            const fullSrc = image.previewUrl || (image.resourceId ? resourceFileUrl(image.resourceId) : "");
            list.push({
                id: image.id,
                kind: "product",
                src: fullSrc,
                fullSrc,
                label: productImages.length > 1 ? `商品${index + 1}` : "商品",
                name: image.name || productLabel,
                pasteTarget: "product",
                uploading: !image.resourceId && !image.error,
                error: image.error || undefined,
                removeAriaLabel: `移除${productLabel}`,
                onRemove: () => state.removeImage(image.id),
            });
        });
        p.planningReferences.forEach((image, index) => {
            const fullSrc = image.previewUrl || (image.resourceId ? resourceFileUrl(image.resourceId) : "");
            list.push({
                id: image.id,
                kind: "model",
                src: fullSrc,
                fullSrc,
                label: `角色${p.planningReferences.length > 1 ? index + 1 : ""}`,
                name: image.name || "角色图",
                pasteTarget: "model",
                uploading: !image.resourceId && !image.error,
                error: image.error || undefined,
                removeAriaLabel: "移除模特图",
                onRemove: () => state.removeImage(image.id),
            });
        });
        if (state.video) {
            list.push({
                id: "ref-video",
                kind: "video",
                src: state.video.previewUrl,
                fullSrc: state.video.previewUrl,
                label: "参考视频",
                name: state.video.name || "参考视频",
                pasteTarget: "video",
                uploading: Boolean(state.video.uploading),
                removeAriaLabel: "移除参考视频",
                onRemove: state.removeVideo,
                onClickNonImage: () => setVideoLib(true),
                onVideoMeta: state.setVideoMeta,
            });
        }
        p.voices.forEach((voice) => {
            list.push({
                id: voice.id,
                kind: "audio",
                label: voice.name || "音频",
                name: voice.name || audioLabel,
                pasteTarget: "audio",
                error: voice.error || undefined,
                removeAriaLabel: "移除参考音频",
                onRemove: () => state.removeImage(voice.id),
                onClickNonImage: () => setAudioLib(true),
            });
        });
        return list;
    }, [productImages, productLabel, p.planningReferences, p.voices, state, audioLabel]);

    const hasDeckItems = mediaDeckItems.length > 0;
    const canAddProductImage = productImages.length < productSlot.max || !p.limit;

    return (
        <>
            <div
                className="swb-composer is-xyq"
                {...materialPaste}
                data-drag={dragging || undefined}
                onDragOver={(event) => {
                    event.preventDefault();
                    setDragging(true);
                }}
                onDragLeave={() => setDragging(false)}
                onDrop={onDrop}
            >
                {/* 顶部模式切换栏 */}
                <div className="swb-composer-top">
                    <div className="swb-composer-mode-bar">
                        <div className="swb-mode-seg" role="tablist" aria-label="创作模式选择">
                            <Tooltip title="自由直出模式：上传商品图，直接描述画面构想、运镜调度与光影氛围，快速生成高质感成片">
                                <button
                                    type="button"
                                    role="tab"
                                    aria-selected={creationMode === "free"}
                                    aria-pressed={creationMode === "free"}
                                    data-active={creationMode === "free" || undefined}
                                    onClick={() => onCreationModeChange("free")}
                                    disabled={p.running}
                                >
                                    {creationMode === "free" ? <motion.span layoutId="script-creation-mode-pill" className="swb-mode-seg-pill" transition={reduced ? { duration: 0 } : { type: "spring", stiffness: 520, damping: 36 }} /> : null}
                                    <span className="swb-mode-seg-label">自由创作</span>
                                </button>
                            </Tooltip>

                            <Tooltip title="AI 营销导演模式：自动拆解商品卖点、受众痛点并定制黄金前 3 秒分镜脚本，确认方案后精准出片">
                                <button
                                    type="button"
                                    role="tab"
                                    aria-selected={creationMode === "brain"}
                                    aria-pressed={creationMode === "brain"}
                                    data-active={creationMode === "brain" || undefined}
                                    onClick={() => onCreationModeChange("brain")}
                                    disabled={p.running}
                                >
                                    {creationMode === "brain" ? <motion.span layoutId="script-creation-mode-pill" className="swb-mode-seg-pill" transition={reduced ? { duration: 0 } : { type: "spring", stiffness: 520, damping: 36 }} /> : null}
                                    <span className="swb-mode-seg-label">灵犀中枢</span>
                                </button>
                            </Tooltip>
                        </div>

                        {isBrainMode && state.publicConfig?.viralWebSearchReady ? (
                            <Tooltip title="开启后将结合全网实时爆款趋势与品类热梗优化营销脚本">
                                <label className="swb-trend-switch">
                                    <span>联网趋势研究</span>
                                    <Switch size="small" checked={Boolean(p.options.webSearch)} onChange={(webSearch) => p.patch({ webSearch })} disabled={p.running} />
                                </label>
                            </Tooltip>
                        ) : null}
                    </div>

                    <div className="swb-composer-tags">
                        {brainSessionActive ? (
                            <Tooltip title="打开当前灵犀中枢策划进度或分镜方案">
                                <button type="button" className="swb-brain-resume" onClick={openBrainSession}>
                                    <Sparkles className="size-3.5" />
                                    <span>
                                        <BrainButtonLabel p={p} />
                                    </span>
                                </button>
                            </Tooltip>
                        ) : null}
                    </div>
                </div>

                {/* 中部核心区：小云雀风格左侧柔和媒体槽 + 右侧无边框自由输入区（无任何竖线/横线分割） */}
                <div className="swb-composer-body" data-stacked={hasDeckItems ? "true" : undefined}>
                    <div className="swb-media-well" data-single={(!showRoleSlot && !hasDeckItems) || undefined} data-stacked={hasDeckItems ? "true" : undefined} aria-label="创作素材区">
                        {hasDeckItems ? (
                            <VideoMediaStack
                                items={mediaDeckItems}
                                canAddImage={canAddProductImage}
                                onAddImage={() => imageInput.current?.click()}
                                disabled={p.running}
                                addTooltip={`点击、拖拽或 Ctrl+V 粘贴上传参考图片${p.limit ? `（最多 ${p.limit} 张）` : ""}`}
                            />
                        ) : (
                            <div className="swb-media-well-track">
                                {canAddProductImage ? (
                                    <Tooltip placement="bottomLeft" mouseEnterDelay={0.35} title={`点击、拖拽或 Ctrl+V 粘贴上传参考图片${p.limit ? `（最多 ${p.limit} 张）` : ""}`}>
                                        <span style={{ display: "inline-flex", flexShrink: 0 }}>
                                            <button type="button" className="swb-well-slot" data-material-paste="product" onClick={() => imageInput.current?.click()} disabled={p.running}>
                                                <span className="swb-well-slot-label">商品</span>
                                                <Plus className="size-4 swb-well-slot-plus" />
                                            </button>
                                        </span>
                                    </Tooltip>
                                ) : null}

                                {showRoleSlot && (p.planningReferences.length < modelSlot.max || !p.limit) ? (
                                    <Tooltip placement="bottomLeft" mouseEnterDelay={0.35} title="上传或从模特库选择出镜角色形象，保持全片人物长相一致">
                                        <span style={{ display: "inline-flex", flexShrink: 0 }}>
                                            <button type="button" className="swb-well-slot" data-material-paste="model" onClick={() => setModelLib(true)} disabled={p.running}>
                                                <span className="swb-well-slot-label">角色</span>
                                                <Plus className="size-4 swb-well-slot-plus" />
                                            </button>
                                        </span>
                                    </Tooltip>
                                ) : null}
                            </div>
                        )}

                        <input
                            ref={imageInput}
                            hidden
                            type="file"
                            multiple
                            accept="image/*"
                            aria-label={`上传${productLabel}`}
                            onChange={(event) => {
                                void addImages(Array.from(event.target.files || []));
                                event.target.value = "";
                            }}
                        />
                    </div>

                    <div className="swb-prompt-zone">
                        {/* 图13：选中模板/风格/技能时显眼的高级风格提示栏 */}
                        <AnimatePresence initial={false}>
                            {primaryBanner || extraBadges.length > 0 ? (
                                <motion.div
                                    key="active-style-banner"
                                    className="swb-active-style-wrap"
                                    initial={reduced ? false : { opacity: 0, y: -6 }}
                                    animate={{ opacity: 1, y: 0 }}
                                    exit={reduced ? { opacity: 0 } : { opacity: 0, y: -6 }}
                                    transition={{ duration: 0.18, ease: [0.22, 1, 0.36, 1] }}
                                >
                                    {primaryBanner ? (
                                        <div className="swb-active-style-banner">
                                            {primaryBanner.cover ? (
                                                <img src={primaryBanner.cover} alt="" className="swb-active-style-thumb" />
                                            ) : (
                                                <span className="swb-active-style-icon">
                                                    <Sparkles className="size-3.5" />
                                                </span>
                                            )}
                                            <div className="swb-active-style-copy">
                                                <div className="swb-active-style-head">
                                                    <span className="swb-active-style-pill">{primaryBanner.badge}</span>
                                                    <strong>{primaryBanner.title}</strong>
                                                </div>
                                                <small>{primaryBanner.subtitle}</small>
                                            </div>
                                            <Tooltip title={`取消「${primaryBanner.title}」风格设定`}>
                                                <button type="button" className="swb-active-style-close" aria-label={`移除模板 ${primaryBanner.title}`} onClick={primaryBanner.onClear} disabled={p.running}>
                                                    <X className="size-3.5" />
                                                </button>
                                            </Tooltip>
                                        </div>
                                    ) : null}

                                    {extraBadges.length > 0 ? (
                                        <div className="swb-active-style-chips">
                                            {extraBadges.map((badge) => (
                                                <span key={badge.key} className="swb-style-chip">
                                                    <em>{badge.prefix}</em>
                                                    <span>{badge.label}</span>
                                                    <button type="button" aria-label={`移除 ${badge.label}`} onClick={badge.onClear} disabled={p.running}>
                                                        <X className="size-3" />
                                                    </button>
                                                </span>
                                            ))}
                                        </div>
                                    ) : null}
                                </motion.div>
                            ) : null}
                        </AnimatePresence>

                        {dramaCommerce && productImages.length > 0 ? (
                            <div style={{ display: "flex", alignItems: "center", gap: 8, maxWidth: 320 }}>
                                <label htmlFor={productNameID} style={{ fontSize: 12, color: "var(--swb-muted)", whiteSpace: "nowrap" }}>
                                    商品名称
                                </label>
                                <Input
                                    id={productNameID}
                                    size="small"
                                    aria-label="商品名称"
                                    variant="filled"
                                    value={state.productName}
                                    maxLength={60}
                                    placeholder="选填，例如：随行保温杯"
                                    disabled={p.running}
                                    onChange={(event) => state.setProductName(event.target.value)}
                                />
                            </div>
                        ) : null}

                        <ReferencePromptTextarea
                            ref={textarea}
                            actionsRef={promptActions}
                            materials={[...media.images, ...media.voices]}
                            className="ss-textarea"
                            value={p.options.supplement}
                            maxLength={2000}
                            rows={4}
                            placeholder={isBrainMode && isFreeFormat ? "添加商品，写下核心卖点、受众痛点或创意方向，让灵犀中枢为你补全导演级分镜方案（支持输入 @ 引用素材）" : format.placeholder}
                            onChange={(supplement) => p.patch({ supplement })}
                            disabled={p.running}
                        />

                        <div className="swb-prompt-helpers">
                            <div className="swb-helper-links">
                                <ScriptPop
                                    placement="bottom"
                                    trigger={(open, toggle) => (
                                        <Tooltip title="在提示词中精准点名已上传的商品图、角色图或音频（也可直接输入 @ 唤起）">
                                            <button type="button" className="swb-helper-btn" data-open={open || undefined} onClick={toggle} aria-label="引用素材">
                                                <AtSign className="size-3.5" />
                                                <span>引用素材</span>
                                            </button>
                                        </Tooltip>
                                    )}
                                >
                                    {(close) => (
                                        <div className="ss-mention">
                                            {[...media.images, ...media.voices].length ? (
                                                [...media.images, ...media.voices].map((item) => (
                                                    <button
                                                        key={item.resourceId}
                                                        type="button"
                                                        onClick={() => {
                                                            insertMention(item.label);
                                                            close();
                                                        }}
                                                    >
                                                        {item.kind === "image" ? <img src={resourceFileUrl(item.resourceId)} alt="" /> : <Mic className="size-4" />}
                                                        <span>@{item.label}</span>
                                                    </button>
                                                ))
                                            ) : (
                                                <p className="ss-pop-empty">先上传图片或音频，即可在提示词中 @ 引用</p>
                                            )}
                                        </div>
                                    )}
                                </ScriptPop>

                                <Tooltip title="上传对标爆款视频，自动拆解镜头节奏、运镜轨迹与画面编排">
                                    <button type="button" className="swb-helper-btn" onClick={() => setVideoLib(true)} disabled={p.running}>
                                        <Video className="size-3.5" />
                                        <span>{state.video ? "更换参考视频" : "参考视频"}</span>
                                    </button>
                                </Tooltip>

                                {state.video ? (
                                    <Tooltip title="截取参考视频中最精华的片段参与分析与生成">
                                        <button type="button" className="swb-helper-btn" onClick={() => setTrimOpen(true)} disabled={p.running || state.video.uploading || !state.video.resourceId}>
                                            <Scissors className="size-3.5" />
                                            <span>{state.trim ? `已裁剪 ${Math.round((state.clipMs || 0) / 1000)}s` : "裁剪视频"}</span>
                                        </button>
                                    </Tooltip>
                                ) : null}

                                {p.planningReferences.length < modelSlot.max || !p.limit ? (
                                    <Tooltip title="添加专属出镜人物或模特形象，锁定角色一致性">
                                        <button type="button" className="swb-helper-btn" onClick={() => setModelLib(true)} disabled={p.running}>
                                            <UserRound className="size-3.5" />
                                            <span>角色参考</span>
                                        </button>
                                    </Tooltip>
                                ) : null}

                                {availableAudioCount > 0 || p.voices.length > 0 ? (
                                    <Tooltip title="上传旁白或配音样本，定制专属音色与语速节奏">
                                        <button type="button" className="swb-helper-btn" onClick={() => setAudioLib(true)} disabled={p.running}>
                                            <Mic className="size-3.5" />
                                            <span>{audioLabel}</span>
                                        </button>
                                    </Tooltip>
                                ) : null}
                            </div>

                            {(p.images.length > 0 || state.video || p.voices.length > 0) && !p.running ? (
                                <Tooltip title="一键清空当前已上传的所有图片、视频与音频素材">
                                    <button
                                        type="button"
                                        className="swb-helper-btn"
                                        onClick={() => {
                                            for (const image of state.images) state.removeImage(image.id);
                                            if (state.video) state.removeVideo();
                                        }}
                                    >
                                        <X className="size-3.5" />
                                        <span>清空素材</span>
                                    </button>
                                </Tooltip>
                            ) : null}
                        </div>
                    </div>
                </div>

                {/* 底部工具栏：无顶部分割横线，圆润胶囊工具组 + 右下荧光绿核心生成按钮 */}
                <div className="swb-composer-bottom">
                    <div className="swb-composer-tools">
                        <Tooltip title="切换视频生成大模型与高速推理渠道" mouseEnterDelay={0.35}>
                            <span style={{ display: "inline-flex" }}>
                                <ScriptModelButton state={state} p={p} />
                            </span>
                        </Tooltip>

                        <Tooltip title="配置视频画幅比例、成片时长、清晰度与原生音效" mouseEnterDelay={0.35}>
                            <span style={{ display: "inline-flex" }}>
                                <ScriptSpecButton state={state} p={p} placement="bottom" compact={false} />
                            </span>
                        </Tooltip>
                        {state.ratio === "16:9" && (p.options.studioChoices?.template === "alien-science-commerce" || p.options.studioChoices?.style === "science-commerce" || p.options.studioChoices?.template === "douyin-hardcore-test" || p.options.format === "drama-commerce" || p.options.format === "pain-solve" || p.options.format === "talking-sell") ? (
                            <button
                                type="button"
                                className="swb-douyin-ratio-hint"
                                onClick={() => state.setRatio("9:16")}
                                title="抖音带货推荐使用 9:16 竖屏，点击一键切换"
                            >
                                建议切换 9:16 抖音竖屏
                            </button>
                        ) : null}

                        <ScriptDouyinPackButton
                            p={p}
                            recommended={
                                p.options.studioChoices?.template === "alien-science-commerce" ||
                                p.options.studioChoices?.style === "science-commerce" ||
                                p.options.studioChoices?.creative === "alien-science-commerce" ||
                                p.options.format === "drama-commerce"
                            }
                        />
                        {p.maxAudios === 0 &&
                        p.bestVoiceModel &&
                        (p.options.studioChoices?.template === "alien-science-commerce" ||
                            p.options.studioChoices?.style === "science-commerce" ||
                            p.options.studioChoices?.creative === "alien-science-commerce" ||
                            p.options.format === "drama-commerce" ||
                            Boolean(p.options.studioAssets?.some((item) => Boolean(item.audioId)))) ? (
                            <button
                                type="button"
                                className="swb-voice-guard-chip"
                                disabled={p.running}
                                onClick={() => {
                                    const switched = p.switchToVoiceBindingModel();
                                    if (switched) message.success(`已切换至 ${switched.label}，角色音色可自动绑定`);
                                }}
                                title="当前视频模型不支持参考音频，角色配音仅试听不会带入成片；点击一键切换支持绑音的模型"
                            >
                                <span>不支持角色音色绑定 · 一键切换 {p.bestVoiceModel.label}</span>
                            </button>
                        ) : null}

                        <ScriptPop
                            placement="bottom"
                            align="start"
                            className="swb-creative-pop-host"
                            trigger={(open, toggle) => (
                                <Tooltip title="自由组合前 3 秒黄金 Hook、画面影调风格与高转化叙事创意">
                                    <button type="button" className="swb-tool-trigger" data-open={open || undefined} data-active={open || creativeSelectedCount > 0 || Boolean(selectedDramaStyle) || undefined} onClick={toggle} disabled={p.running}>
                                        <Wand2 className="size-3.5" />
                                        <span>创意设置</span>
                                        {creativeSelectedCount > 0 ? <span className="swb-btn-count">{creativeSelectedCount}</span> : null}
                                    </button>
                                </Tooltip>
                            )}
                        >
                            {() => (
                                <div className="swb-creative-popover swb-scope">
                                    <div className="swb-creative-tabs" role="tablist" aria-label="创意设置维度">
                                        {CREATIVE_TABS.map((tab) => {
                                            const Icon = tab.icon;
                                            const active = creativeTab === tab.kind;
                                            const hasValue = Boolean(choices[tab.kind]);
                                            return (
                                                <Tooltip key={tab.kind} title={tab.tip} placement="bottom" mouseEnterDelay={0.35}>
                                                    <button type="button" role="tab" aria-selected={active} onClick={() => setCreativeTab(tab.kind)}>
                                                        <Icon className="size-3.5" />
                                                        <span>{tab.label}</span>
                                                        {hasValue ? <span className="swb-btn-count">1</span> : null}
                                                        {active ? <motion.span layoutId="creative-popover-tab-line" className="swb-creative-tab-line" transition={reduced ? { duration: 0 } : { type: "spring", stiffness: 520, damping: 36 }} /> : null}
                                                    </button>
                                                </Tooltip>
                                            );
                                        })}
                                    </div>
                                    {dramaCommerce ? (
                                        <div
                                            style={{
                                                padding: "10px 16px",
                                                borderBottom: "1px solid var(--swb-border)",
                                                display: "flex",
                                                alignItems: "center",
                                                gap: 12,
                                            }}
                                        >
                                            <span style={{ fontSize: 12.5, color: "var(--swb-text-2)", flexShrink: 0 }}>剧情风格</span>
                                            <Select
                                                ariaLabel="剧情风格"
                                                placeholder="选择剧情风格"
                                                value={p.options.dramaStyle || "custom"}
                                                disabled={p.running}
                                                options={[{ value: "reference", label: "从参考识别" }, { value: "custom", label: "自定题材" }, ...DRAMA_STYLES.map((style) => ({ value: style.id, label: style.label }))]}
                                                onChange={(dramaStyleValue: string) => p.patch({ dramaStyle: dramaStyleValue })}
                                            />
                                        </div>
                                    ) : null}
                                    <StudioQuickPicker
                                        kind={creativeTab}
                                        label={activeCreativeCollection.label}
                                        options={activeCreativeOptions}
                                        selected={activeCreativeSelected}
                                        onSelect={(picked) => {
                                            updateStudioChoice(creativeTab, picked?.id);
                                        }}
                                    />
                                </div>
                            )}
                        </ScriptPop>

                        <ScriptPop
                            placement="bottom"
                            align="start"
                            className="swb-creative-pop-host"
                            trigger={(open, toggle) => (
                                <Tooltip title="挂载专业商业导演 Skill，自动注入行业级镜头调度、质感打光与卖点表达规范">
                                    <button type="button" className="swb-tool-trigger" data-open={open || undefined} data-active={open || Boolean(selectedSkill) || undefined} onClick={toggle} disabled={p.running}>
                                        <Sparkles className="size-3.5" />
                                        <span>{selectedSkill ? `技能 · ${selectedSkill.label}` : "技能"}</span>
                                        {selectedSkill ? <span className="swb-btn-count">1</span> : null}
                                    </button>
                                </Tooltip>
                            )}
                        >
                            {(close) => (
                                <div className="swb-creative-popover swb-scope">
                                    <StudioQuickPicker
                                        kind="skill"
                                        label="技能"
                                        options={skillOptions}
                                        selected={selectedSkill}
                                        onSelect={(picked) => {
                                            updateStudioChoice("skill", picked?.id);
                                            close();
                                        }}
                                    />
                                </div>
                            )}
                        </ScriptPop>
                    </div>

                    <div className="swb-composer-cta">
                        {quote.enabled ? (
                            <Tooltip title={requiresPlanningFirst && !reusableScript ? `灵犀识别与策划预计消耗 ${creditsLabel(recognizeFee)} 积分；确认分镜后生成视频按所选模型计费` : `预计调用 ${quotedSegments.length || 1} 次模型生成高清成片`}>
                                <span className="swb-quote-badge" aria-live="polite">
                                    <CreditStar aria-hidden />
                                    <span>{quote.loading ? "估算中…" : quote.failed ? "待报价" : totalEstimatedCredits !== null ? `预计 ${creditsLabel(totalEstimatedCredits)} 积分` : "按量计费"}</span>
                                </span>
                            </Tooltip>
                        ) : null}

                        <Tooltip title={primaryActionTooltip}>
                            <motion.button
                                type="button"
                                className="swb-primary-btn"
                                whileHover={reduced || p.running ? undefined : { y: -1 }}
                                whileTap={reduced || p.running ? undefined : { scale: 0.98 }}
                                onClick={handlePrimarySubmit}
                                disabled={p.running}
                            >
                                {p.running ? <LoaderCircle className="size-4 animate-spin" /> : null}
                                <span>{primaryActionLabel}</span>
                                {!p.running ? <ArrowRight className="size-4" /> : null}
                            </motion.button>
                        </Tooltip>
                    </div>
                </div>
            </div>

            {modelLib ? (
                <ScriptModelLibrary
                    open={modelLib}
                    max={Math.max(0, modelSlot.max - p.planningReferences.length)}
                    current={p.planningReferences.filter((item) => item.resourceId).map((item) => ({ resourceId: item.resourceId, name: item.name }))}
                    disabled={p.running}
                    onClose={() => setModelLib(false)}
                    onPick={(items) =>
                        state.addPickedImages(
                            modelSlot,
                            items.filter((item) => !p.planningReferences.some((image) => image.resourceId === item.resourceId)),
                        )
                    }
                />
            ) : null}

            <ShopMediaLibrary
                kind="video"
                open={videoLib}
                onRemove={(item) => {
                    if (state.video?.resourceId === item.resourceId) state.removeVideo();
                }}
                current={state.video?.resourceId ? [{ resourceId: state.video.resourceId, name: state.video.name }] : []}
                onClose={() => setVideoLib(false)}
                onPick={(items) => items[0] && state.pickVideo(items[0])}
                onUpload={async (files) => {
                    if (files[0]) await state.addVideoFile(files[0]);
                }}
                works={works}
                link={{
                    text: state.linkText,
                    setText: state.setLinkText,
                    busy: state.linkBusy,
                    error: state.linkError?.message || undefined,
                    progress: state.linkProgress ? linkProgressText(state.linkProgress) : undefined,
                    parse: () => state.parseLink(),
                    paste: () => state.pasteLink(),
                }}
            />

            {state.video ? (
                <TrimVideoModal
                    open={trimOpen}
                    src={state.video.previewUrl}
                    value={state.trim && state.clipMs <= referenceTrimLimit * 1000 + 50 ? state.trim : null}
                    maxSeconds={referenceTrimLimit}
                    onMeta={state.setVideoMeta}
                    onCancel={() => setTrimOpen(false)}
                    resourceId={state.video.resourceId}
                    onClipped={(result) => {
                        state.pickVideo(referencePick(result));
                        setTrimOpen(false);
                    }}
                />
            ) : null}

            <ShopMediaLibrary
                kind="audio"
                label={audioLabel}
                open={audioLib}
                max={availableAudioCount}
                current={p.voices.filter((item) => item.resourceId && !item.error).map((item) => ({ resourceId: item.resourceId, name: item.name }))}
                onRemove={(item) => {
                    const voice = p.voices.find((entry) => entry.resourceId === item.resourceId);
                    if (voice) state.removeImage(voice.id);
                }}
                onClose={() => setAudioLib(false)}
                onPick={(items) => state.addPickedImages(voiceSlot, items)}
                onUpload={async (files) => {
                    await state.addImageFiles(voiceSlot, files);
                }}
                recordSeconds={Math.min(15, state.maxVoiceSeconds || 15)}
            />

            <ScriptBrainModal open={brainOpen} onClose={() => setBrainOpen(false)} state={state} p={p} format={format} view={brainView} setView={setBrainView} onGenerate={() => setPreviewOpen(true)} studioCatalog={studioCatalog} />

            <ViralPreviewModal
                state={state}
                p={p}
                open={previewOpen}
                onClose={() => setPreviewOpen(false)}
                onSubmitted={() => {
                    setPreviewOpen(false);
                    setBrainOpen(false);
                    onSubmittedVideo?.();
                }}
                referenceItems={referenceItems}
                onModelChange={p.requestModelChange}
            />

            <span hidden>{Check.displayName}</span>
        </>
    );
}
