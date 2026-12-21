import { AnimatePresence } from "motion/react";
import { AlertCircle, CalendarClock, Camera, Check, CheckSquare, Crop, Download, Eye, FileDown, FolderOpen, ImagePlus, Lock, Plus, RefreshCw, Save, Send, Sparkles, Trash2, Type, Unlock, Upload, ZoomIn } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import type { MarketingQuickPublishContext } from "@/lib/marketing-navigation";
import { AssetPickerModal } from "@/pages/marketing/asset-picker-modal";
import {
    captureLocalVideoMetadataAndPoster,
    captureVideoElementFrame,
    captureVideoElementFrameDataUrl,
    downloadMarketingMaterialPackage,
    isAutoPlaceholderVideoTitle,
    isLandscapeCoverPlatform,
    platformPreferredCoverRatio,
    renderCoverTypographyOverlayFile,
    renderSmartAdaptedCoverRatioFile,
    type CoverAspectTab,
    type CoverCandidateItem,
    type CoverOverlayStyle,
} from "@/pages/marketing/cover-studio-utils";
import {
    MarketingAIAdaptIcon,
    MarketingAICoverIcon,
    MarketingAIGeneratingBanner,
    MarketingAISpinner,
    MarketingCoverGeneratingOverlay,
    MarketingCoverLightbox,
    MarketingDropdown,
    MarketingPillButton,
    MarketingPillTabs,
    useMarketingElapsed,
} from "@/pages/marketing/marketing-ui";
import { accountStatusMeta, formatBytes, formatDuration, PlatformBadgeIcon } from "@/pages/marketing/platform-icons";
import { PublishConfirmModal, type PreparedConfirmItem } from "@/pages/marketing/publish-confirm-modal";
import {
    computeXWeightedLength,
    createMarketingPublishTask,
    getMarketingPublicConfig,
    listMarketingAssets,
    listMarketingDrafts,
    prepareMarketingCover,
    runeLength,
    saveMarketingDraft,
    streamMarketingCopywriting,
    type CreateMarketingTaskItemInput,
    type MarketingAccountView,
    type MarketingCopywritingResponse,
    type MarketingDraftView,
    type MarketingPlatformCapabilities,
    type MarketingVideoAsset,
    type MarketingWorkbenchPublicConfig,
} from "@/services/api/marketing";
import { uploadResourceFile } from "@/services/api/resources";
import { triggerExtensionTaskSync, type ExtensionDetectedSnapshot } from "@/services/marketing-extension-bridge";

export type PlatformFormContent = {
    title: string;
    description: string;
    hashtags: string[];
    coverResourceId: string;
    coverUrl: string;
    coverTitle: string;
    coverPrompt: string;
    category: string;
    visibility: string;
    contentDisclosure: string;
    recommendedPublishTime: string;
    warnings: string[];
    lockedFields: string[];
};

function emptyPlatformContent(asset?: MarketingVideoAsset, cap?: MarketingPlatformCapabilities): PlatformFormContent {
    const cleanInitialTitle =
        asset?.title && !isAutoPlaceholderVideoTitle(asset.title) ? asset.title : "";
    return {
        title:
            cap?.supportedFields.includes("title") || cap?.supportedFields.includes("shortTitle")
                ? Array.from(cleanInitialTitle).slice(0, cap?.limits.titleMaxRunes || 30).join("")
                : "",
        description: asset?.script?.summary || asset?.prompt || "",
        hashtags: [],
        coverResourceId: asset?.coverResourceId || "",
        coverUrl: asset?.coverUrl || "",
        coverTitle: "",
        coverPrompt: "",
        category: cap?.limits.categoryOptions?.[0] || "",
        visibility: cap?.limits.visibilityOptions?.[0] || "",
        contentDisclosure: cap?.limits.disclosureOptions?.[0] || "",
        recommendedPublishTime: "",
        warnings: [],
        lockedFields: [],
    };
}

function formatUploadSpeed(bps: number): string {
    if (!Number.isFinite(bps) || bps <= 0) return "";
    const mb = bps / (1024 * 1024);
    if (mb >= 1) return `${mb.toFixed(1)} MB/s`;
    return `${Math.max(1, Math.round(bps / 1024))} KB/s`;
}

export function MarketingPublishTab({
    platforms,
    accounts,
    extensionSnapshot,
    initialAssetIds,
    initialScheduledDate,
    initialDraftId,
    onInitialDraftConsumed,
    quickContext,
    republishSeed,
    onOpenAccountsTab,
    onTaskCreated,
}: {
    platforms: MarketingPlatformCapabilities[];
    accounts: MarketingAccountView[];
    extensionSnapshot: ExtensionDetectedSnapshot;
    initialAssetIds: string[];
    initialScheduledDate?: string;
    initialDraftId?: string;
    onInitialDraftConsumed?: () => void;
    quickContext?: MarketingQuickPublishContext;
    republishSeed?: {
        assetId: string;
        platform: string;
        accountId?: string;
        title: string;
        description: string;
        hashtags: string[];
        coverResourceId?: string;
        coverUrl?: string;
    } | null;
    onOpenAccountsTab: (platform?: string) => void;
    onTaskCreated: (taskId: string) => void;
}) {
    const [queuedAssets, setQueuedAssets] = useState<MarketingVideoAsset[]>([]);
    const [activeAssetId, setActiveAssetId] = useState<string>("");
    const [selectedPlatforms, setSelectedPlatforms] = useState<string[]>(["douyin", "xiaohongshu"]);
    const [accountMap, setAccountMap] = useState<Record<string, string>>({});
    const [editMode, setEditMode] = useState<"per_platform" | "unified">("per_platform");
    const [activePlatformTab, setActivePlatformTab] = useState<string>("douyin");

    // contentMatrix[assetId][platformId] -> PlatformFormContent
    const [contentMatrix, setContentMatrix] = useState<Record<string, Record<string, PlatformFormContent>>>({});
    const [unifiedCopy, setUnifiedCopy] = useState<{ title: string; description: string; hashtagsText: string }>({
        title: "",
        description: "",
        hashtagsText: "",
    });

    // AI 营销策划上下文与语气设置
    const [productName, setProductName] = useState(quickContext?.productName || "");
    const [sellingPointsText, setSellingPointsText] = useState((quickContext?.sellingPoints || []).join("，"));
    const [materialText, setMaterialText] = useState("");
    const [targetAudience, setTargetAudience] = useState("");
    const [userNotes, setUserNotes] = useState("");
    const [tone, setTone] = useState("真实种草与场景痛点");
    const [language, setLanguage] = useState("按平台默认语种（国内中文 / 海外英文）");
    const [analyzeVisuals, setAnalyzeVisuals] = useState(true);
    const [lastCopyMeta, setLastCopyMeta] = useState<
        Pick<
            MarketingCopywritingResponse,
            "evidenceSources" | "visionAnalyzed" | "visionMode" | "visualSummary" | "keyElements" | "sourceNotice" | "modelUsed"
        > | null
    >(null);
    const [visualDigestPreview, setVisualDigestPreview] = useState<{
        visualSummary: string;
        visionMode?: string;
        keyElements?: string[];
        modelUsed?: string;
    } | null>(null);
    const [streamCompletedPlatforms, setStreamCompletedPlatforms] = useState<string[]>([]);
    const [streamStageMessage, setStreamStageMessage] = useState<string>("");

    // 双比例封面（3:4 竖版 / 16:9 横版）、安全区辅助线、候选封面历史与一键大字叠印
    const [coverRatioTab, setCoverRatioTab] = useState<CoverAspectTab>("3:4");
    const [showSafeZone, setShowSafeZone] = useState<boolean>(false);
    const [ratioCoversByAsset, setRatioCoversByAsset] = useState<
        Record<string, Partial<Record<CoverAspectTab, { coverResourceId: string; coverUrl: string }>>>
    >({});
    const [coverCandidatesByAsset, setCoverCandidatesByAsset] = useState<Record<string, CoverCandidateItem[]>>({});
    const [coverOverlayText, setCoverOverlayText] = useState<string>("");
    const [coverSubTag, setCoverSubTag] = useState<string>("");
    const [coverOverlayStyle, setCoverOverlayStyle] = useState<CoverOverlayStyle>("editorial_ctr");
    const [autoComposeCoverTitle, setAutoComposeCoverTitle] = useState<boolean>(true);
    const [coverLightboxOpen, setCoverLightboxOpen] = useState<boolean>(false);
    const [coverMatchSummary, setCoverMatchSummary] = useState<string>("");
    const [lastCoverModelUsed, setLastCoverModelUsed] = useState<string>("");

    // 排期与草稿状态
    const defaultTz = useMemo(() => Intl.DateTimeFormat().resolvedOptions().timeZone || "Asia/Shanghai", []);
    const [publishMode, setPublishMode] = useState<"immediate" | "scheduled">(initialScheduledDate ? "scheduled" : "immediate");
    const [scheduledAtLocal, setScheduledAtLocal] = useState<string>(initialScheduledDate ? `${initialScheduledDate}T19:30` : "");
    const [timezone, setTimezone] = useState<string>(defaultTz);
    const [showScheduleBar, setShowScheduleBar] = useState(Boolean(initialScheduledDate));

    const [drafts, setDrafts] = useState<MarketingDraftView[]>([]);
    const [currentCampaignId, setCurrentCampaignId] = useState<string>("");
    const [pickerOpen, setPickerOpen] = useState(false);
    const [confirmOpen, setConfirmOpen] = useState(false);

    const [uploadingVideo, setUploadingVideo] = useState(false);
    const [uploadProgress, setUploadProgress] = useState(0);
    const [uploadStatusByAsset, setUploadStatusByAsset] = useState<
        Record<string, { progress: number; speedBps: number; stage: "uploading" | "finalizing" }>
    >({});
    const [dragging, setDragging] = useState(false);
    const [coverBusyMode, setCoverBusyMode] = useState<
        "frame" | "upload" | "ai_generate" | "existing" | "adapt_ratio" | "typo_overlay" | null
    >(null);
    const coverBusy = coverBusyMode !== null;
    const [aiBusyPlatform, setAiBusyPlatform] = useState<string | "all" | null>(null);
    const [publicConfig, setPublicConfig] = useState<MarketingWorkbenchPublicConfig | null>(null);
    const coverElapsed = useMarketingElapsed(coverBusy);
    const copyElapsed = useMarketingElapsed(aiBusyPlatform !== null);
    const [savingDraft, setSavingDraft] = useState(false);
    const [submittingTask, setSubmittingTask] = useState(false);
    const [banner, setBanner] = useState<{ tone: "ok" | "err" | "warn"; text: string } | null>(null);
    const [tagDraft, setTagDraft] = useState("");

    const videoElRef = useRef<HTMLVideoElement>(null);
    const videoInputRef = useRef<HTMLInputElement>(null);
    const coverInputRef = useRef<HTMLInputElement>(null);
    const localBlobUrlsRef = useRef<Map<string, string>>(new Map());
    const autoCoverAttemptedRef = useRef<Set<string>>(new Set());
    const ratioCoversRef = useRef(ratioCoversByAsset);
    ratioCoversRef.current = ratioCoversByAsset;

    const cleanupAssetBlobUrl = useCallback((assetId: string) => {
        const url = localBlobUrlsRef.current.get(assetId);
        if (url) {
            URL.revokeObjectURL(url);
            localBlobUrlsRef.current.delete(assetId);
        }
    }, []);

    useEffect(() => {
        const map = localBlobUrlsRef.current;
        return () => {
            for (const url of map.values()) {
                URL.revokeObjectURL(url);
            }
            map.clear();
        };
    }, []);

    const activeAsset = useMemo(() => queuedAssets.find((a) => a.assetId === activeAssetId) || queuedAssets[0] || null, [queuedAssets, activeAssetId]);

    const platformMap = useMemo(() => new Map(platforms.map((p) => [p.id, p])), [platforms]);

    // 确保某个视频的各平台初始内容已初始化
    const ensureContentForAsset = useCallback((asset: MarketingVideoAsset, platList: MarketingPlatformCapabilities[]) => {
        setContentMatrix((prev) => {
            const existingForAsset = prev[asset.assetId] || {};
            const nextForAsset = { ...existingForAsset };
            let changed = !prev[asset.assetId];
            for (const cap of platList) {
                if (!nextForAsset[cap.id]) {
                    nextForAsset[cap.id] = emptyPlatformContent(asset, cap);
                    changed = true;
                }
            }
            if (!changed) return prev;
            return { ...prev, [asset.assetId]: nextForAsset };
        });
    }, []);

    // 自动加载 URL ?assets=... 携带的视频引用
    useEffect(() => {
        if (!initialAssetIds.length) return;
        let active = true;
        (async () => {
            try {
                const resolved = await listMarketingAssets({ ids: initialAssetIds, pageSize: Math.max(20, initialAssetIds.length) });
                if (!active || !resolved.length) return;
                setQueuedAssets(resolved);
                setActiveAssetId(resolved[0].assetId);
                if (resolved[0].productInfo?.name && !productName) {
                    setProductName(resolved[0].productInfo.name);
                }
                if (resolved[0].productInfo?.sellingPoints?.length && !sellingPointsText) {
                    setSellingPointsText(resolved[0].productInfo.sellingPoints.join("，"));
                }
                if (resolved[0].productInfo?.material && !materialText) {
                    setMaterialText(resolved[0].productInfo.material);
                }
                if (resolved[0].productInfo?.targetAudience && !targetAudience) {
                    setTargetAudience(resolved[0].productInfo.targetAudience);
                }
            } catch (err) {
                if (active) setBanner({ tone: "err", text: err instanceof Error ? err.message : "加载指定视频素材失败" });
            }
        })();
        return () => {
            active = false;
        };
    }, [initialAssetIds.join(",")]);

    // 从「发布记录 -> 编辑后重新发布」回填快照
    useEffect(() => {
        if (!republishSeed) return;
        let active = true;
        (async () => {
            try {
                const resolved = await listMarketingAssets({ ids: [republishSeed.assetId], pageSize: 5 });
                if (!active || !resolved.length) return;
                const asset = resolved[0];
                setQueuedAssets([asset]);
                setActiveAssetId(asset.assetId);
                setSelectedPlatforms([republishSeed.platform]);
                setActivePlatformTab(republishSeed.platform);
                if (republishSeed.accountId) {
                    setAccountMap((prev) => ({ ...prev, [republishSeed.platform]: republishSeed.accountId! }));
                }
                const cap = platformMap.get(republishSeed.platform);
                setContentMatrix((prev) => ({
                    ...prev,
                    [asset.assetId]: {
                        ...(prev[asset.assetId] || {}),
                        [republishSeed.platform]: {
                            ...emptyPlatformContent(asset, cap),
                            title: republishSeed.title,
                            description: republishSeed.description,
                            hashtags: republishSeed.hashtags,
                            coverResourceId: republishSeed.coverResourceId || asset.coverResourceId || "",
                            coverUrl: republishSeed.coverUrl || asset.coverUrl || "",
                        },
                    },
                }));
                setBanner({ tone: "ok", text: "已载入历史任务快照，您可修改文案后重新创建独立发布任务。" });
            } catch {
                // ignore
            }
        })();
        return () => {
            active = false;
        };
    }, [republishSeed, platformMap]);

    useEffect(() => {
        if (!platforms.length) return;
        for (const asset of queuedAssets) {
            ensureContentForAsset(asset, platforms);
        }
    }, [queuedAssets, platforms, ensureContentForAsset]);

    // 默认自动为每个平台匹配第一个已关联账号
    useEffect(() => {
        if (!accounts.length) return;
        setAccountMap((prev) => {
            const next = { ...prev };
            let changed = false;
            for (const acc of accounts) {
                if (!next[acc.platform]) {
                    next[acc.platform] = acc.id;
                    changed = true;
                }
            }
            return changed ? next : prev;
        });
    }, [accounts]);

    // 读取草稿列表
    const refreshDrafts = useCallback(async () => {
        try {
            const list = await listMarketingDrafts();
            setDrafts(list);
        } catch {
            // ignore non-critical draft list load failure
        }
    }, []);

    useEffect(() => {
        void refreshDrafts();
        getMarketingPublicConfig()
            .then((cfg) => setPublicConfig(cfg))
            .catch(() => undefined);
    }, [refreshDrafts]);

    // 切换当前队列视频时同步填充商品信息提示
    const selectActiveVideo = (asset: MarketingVideoAsset) => {
        setActiveAssetId(asset.assetId);
        if (asset.productInfo?.name) setProductName(asset.productInfo.name);
        if (asset.productInfo?.sellingPoints?.length) setSellingPointsText(asset.productInfo.sellingPoints.join("，"));
        if (asset.productInfo?.material) setMaterialText(asset.productInfo.material);
        if (asset.productInfo?.targetAudience) setTargetAudience(asset.productInfo.targetAudience);
    };

    // 本地文件上传（点击、拖拽、Ctrl+V 粘贴共用）：秒开本地视频预览 + 首帧非黑屏封面 + 4路并发分片上传
    const handleUploadLocalVideo = useCallback(async (file: File) => {
        if (!file.type.startsWith("video/") && !/\.(mp4|mov|webm|m4v)$/i.test(file.name)) {
            setBanner({ tone: "err", text: "请选择 MP4 / MOV / WebM 视频文件" });
            return;
        }
        const tempAssetId = `local-upload:${Date.now()}_${Math.random().toString(36).slice(2, 6)}`;
        const baseTitle = file.name.replace(/\.[^.]+$/, "") || "本地上传视频";
        setUploadingVideo(true);
        setUploadProgress(0);
        setBanner(null);

        let meta: Awaited<ReturnType<typeof captureLocalVideoMetadataAndPoster>> | null = null;
        try {
            meta = await captureLocalVideoMetadataAndPoster(file, 1280);
            localBlobUrlsRef.current.set(tempAssetId, meta.blobUrl);

            const optimisticAsset: MarketingVideoAsset = {
                assetId: tempAssetId,
                resourceId: "",
                sourceType: "local_upload",
                sourceLabel: "本地上传（上传中）",
                sourceId: tempAssetId,
                ownerId: "",
                workspaceId: "",
                videoUrl: meta.blobUrl,
                coverUrl: meta.posterDataUrl,
                duration: (meta.durationMs || 0) / 1000,
                durationMs: meta.durationMs || 0,
                width: meta.width || 0,
                height: meta.height || 0,
                fileSize: file.size,
                mimeType: file.type || "video/mp4",
                createdAt: new Date().toISOString(),
                title: baseTitle,
                productInfo: { name: "" },
                script: {},
                status: "ready",
            };
            setQueuedAssets((prev) => [...prev, optimisticAsset]);
            setActiveAssetId(tempAssetId);
            setUploadStatusByAsset((prev) => ({
                ...prev,
                [tempAssetId]: { progress: 0, speedBps: 0, stage: "uploading" },
            }));
            if (meta.posterDataUrl) {
                setRatioCoversByAsset((prev) => ({
                    ...prev,
                    [tempAssetId]: {
                        "3:4": { coverResourceId: "", coverUrl: meta!.posterDataUrl },
                        "16:9": { coverResourceId: "", coverUrl: meta!.posterDataUrl },
                    },
                }));
                setCoverCandidatesByAsset((prev) => ({
                    ...prev,
                    [tempAssetId]: [
                        {
                            id: `init_${tempAssetId}`,
                            coverResourceId: "",
                            coverUrl: meta!.posterDataUrl,
                            ratio: "3:4",
                            label: "自动首帧",
                            createdAt: Date.now(),
                        },
                    ],
                }));
            }

            const startedAt = Date.now();
            const resource = await uploadResourceFile(
                file,
                "video",
                {
                    fileName: file.name,
                    width: meta.width,
                    height: meta.height,
                    durationMs: meta.durationMs,
                },
                (loaded, total) => {
                    if (total > 0) {
                        const pct = Math.min(100, Math.round((loaded / total) * 100));
                        const elapsedSec = Math.max(0.25, (Date.now() - startedAt) / 1000);
                        const speedBps = loaded / elapsedSec;
                        const stage: "uploading" | "finalizing" = loaded >= Math.max(0, total - 1) && loaded < total ? "finalizing" : "uploading";
                        setUploadProgress(pct);
                        setUploadStatusByAsset((prev) => ({
                            ...prev,
                            [tempAssetId]: { progress: pct, speedBps, stage },
                        }));
                    }
                },
            );

            const finalAssetId = `res:${resource.id}`;
            // 保留本地 blobUrl 绑定至 finalAssetId，确保播放器不断流、零黑屏、零 CORS 污染
            const existingBlob = localBlobUrlsRef.current.get(tempAssetId);
            if (existingBlob) {
                localBlobUrlsRef.current.delete(tempAssetId);
                localBlobUrlsRef.current.set(finalAssetId, existingBlob);
            }
            const capturedPosterUrl = ratioCoversRef.current[tempAssetId]?.["3:4"]?.coverUrl || meta.posterDataUrl || "";
            const finalAsset: MarketingVideoAsset = {
                assetId: finalAssetId,
                resourceId: resource.id,
                sourceType: "local_upload",
                sourceLabel: "本地上传",
                sourceId: resource.id,
                ownerId: resource.userId,
                workspaceId: "",
                videoUrl: `/api/resources/${resource.id}/file`,
                coverUrl: capturedPosterUrl,
                duration: (meta.durationMs || 0) / 1000,
                durationMs: meta.durationMs || 0,
                width: meta.width || 0,
                height: meta.height || 0,
                fileSize: file.size,
                mimeType: file.type || "video/mp4",
                createdAt: resource.createdAt,
                title: baseTitle,
                productInfo: { name: "" },
                script: {},
                status: "ready",
            };

            setQueuedAssets((prev) => {
                const replaced = prev.map((p) => (p.assetId === tempAssetId ? finalAsset : p));
                return replaced.some((p) => p.assetId === finalAssetId) ? replaced : [...replaced, finalAsset];
            });
            setActiveAssetId((cur) => (cur === tempAssetId ? finalAssetId : cur));
            setContentMatrix((prev) => {
                const tempObj = prev[tempAssetId];
                if (!tempObj) return prev;
                const next = { ...prev, [finalAssetId]: tempObj };
                delete next[tempAssetId];
                return next;
            });
            setRatioCoversByAsset((prev) => {
                const tempRatios = prev[tempAssetId];
                if (!tempRatios) return prev;
                const next = { ...prev, [finalAssetId]: tempRatios };
                delete next[tempAssetId];
                return next;
            });
            setCoverCandidatesByAsset((prev) => {
                const tempCands = prev[tempAssetId];
                if (!tempCands) return prev;
                const next = { ...prev, [finalAssetId]: tempCands };
                delete next[tempAssetId];
                return next;
            });
            setUploadStatusByAsset((prev) => {
                const next = { ...prev };
                delete next[tempAssetId];
                return next;
            });
            setBanner({ tone: "ok", text: `视频「${finalAsset.title}」上传完成，已加入发布台。` });

            // 后台静默持久化封面资源，不阻塞上传完成提示
            autoCoverAttemptedRef.current.add(finalAssetId);
            void prepareMarketingCover({
                assetId: finalAssetId,
                mode: "frame",
                frameDataUrl: capturedPosterUrl.startsWith("data:image/") ? capturedPosterUrl : undefined,
                timestampSec: meta.posterSec || 0,
            })
                .then((res) => {
                    if (!res.coverUrl) return;
                    const persistedId = res.coverResourceId || "";
                    setQueuedAssets((prev) =>
                        prev.map((a) => (a.assetId === finalAssetId ? { ...a, coverResourceId: persistedId || a.coverResourceId, coverUrl: res.coverUrl } : a)),
                    );
                    setRatioCoversByAsset((prev) => {
                        const cur = { ...(prev[finalAssetId] || {}) };
                        const nextEntry = { coverResourceId: persistedId, coverUrl: res.coverUrl };
                        if (!cur["3:4"]?.coverResourceId) cur["3:4"] = nextEntry;
                        if (!cur["16:9"]?.coverResourceId) cur["16:9"] = nextEntry;
                        return { ...prev, [finalAssetId]: cur };
                    });
                    setCoverCandidatesByAsset((prev) => {
                        const list = prev[finalAssetId] || [];
                        const idx = list.findIndex((x) => !x.coverResourceId && x.label === "自动首帧");
                        if (idx >= 0) {
                            const updated = [...list];
                            updated[idx] = { ...updated[idx], coverResourceId: persistedId, coverUrl: res.coverUrl };
                            return { ...prev, [finalAssetId]: updated };
                        }
                        if (list.some((x) => x.coverUrl === res.coverUrl)) return prev;
                        return {
                            ...prev,
                            [finalAssetId]: [
                                {
                                    id: `auto_${persistedId || Date.now()}`,
                                    coverResourceId: persistedId,
                                    coverUrl: res.coverUrl,
                                    ratio: "3:4" as CoverAspectTab,
                                    label: "自动首帧",
                                    createdAt: Date.now(),
                                },
                                ...list,
                            ].slice(0, 8),
                        };
                    });
                })
                .catch(() => {
                    // 非致命：用户仍可随时点击「从视频截取封面」重试
                });
        } catch (err) {
            cleanupAssetBlobUrl(tempAssetId);
            setQueuedAssets((prev) => {
                const rest = prev.filter((p) => p.assetId !== tempAssetId);
                setActiveAssetId((cur) => (cur === tempAssetId ? rest[0]?.assetId || "" : cur));
                return rest;
            });
            setUploadStatusByAsset((prev) => {
                const next = { ...prev };
                delete next[tempAssetId];
                return next;
            });
            setBanner({ tone: "err", text: err instanceof Error ? err.message : "视频上传失败" });
        } finally {
            setUploadingVideo(false);
            setUploadProgress(0);
        }
    }, [cleanupAssetBlobUrl]);

    // 支持页面原有 Ctrl+V 粘贴上传视频文件
    useEffect(() => {
        const onPaste = (event: ClipboardEvent) => {
            const target = event.target as HTMLElement | null;
            if (target && (target.tagName === "INPUT" || target.tagName === "TEXTAREA" || target.isContentEditable)) {
                return;
            }
            const files = Array.from(event.clipboardData?.files || []);
            const videoFile = files.find((f) => f.type.startsWith("video/") || /\.(mp4|mov|webm)$/i.test(f.name));
            if (videoFile) {
                event.preventDefault();
                void handleUploadLocalVideo(videoFile);
            }
        };
        window.addEventListener("paste", onPaste);
        return () => window.removeEventListener("paste", onPaste);
    }, [handleUploadLocalVideo]);

    // 更新当前视频在指定平台的表单字段
    const updatePlatformField = useCallback(
        (assetId: string, platformId: string, updater: (cur: PlatformFormContent) => PlatformFormContent) => {
            setContentMatrix((prev) => {
                const assetObj = prev[assetId] || {};
                const asset = queuedAssets.find((a) => a.assetId === assetId);
                const cap = platformMap.get(platformId);
                const cur = assetObj[platformId] || emptyPlatformContent(asset, cap);
                return {
                    ...prev,
                    [assetId]: {
                        ...assetObj,
                        [platformId]: updater(cur),
                    },
                };
            });
        },
        [queuedAssets, platformMap],
    );

    const recordCoverCandidate = useCallback(
        (assetId: string, cand: Omit<CoverCandidateItem, "id" | "createdAt">) => {
            if (!cand.coverUrl) return;
            setCoverCandidatesByAsset((prev) => {
                const list = prev[assetId] || [];
                const deduped = list.filter((x) => !(x.coverUrl === cand.coverUrl && x.ratio === cand.ratio));
                const nextItem: CoverCandidateItem = {
                    ...cand,
                    id: `${cand.ratio}_${cand.coverResourceId || Date.now()}_${Math.random().toString(36).slice(2, 6)}`,
                    createdAt: Date.now(),
                };
                return {
                    ...prev,
                    [assetId]: [nextItem, ...deduped].slice(0, 8),
                };
            });
        },
        [],
    );

    // 按目标比例（3:4 竖版 / 16:9 横版 / 全部）更新当前视频封面，并智能分配给对应横竖构图平台
    const applyCoverToCurrentAsset = useCallback(
        (
            coverResourceId: string,
            coverUrl: string,
            coverTitle?: string,
            coverPrompt?: string,
            options?: { targetRatio?: CoverAspectTab | "both"; candidateLabel?: string },
        ) => {
            if (!activeAsset) return;
            const targetRatio = options?.targetRatio || "both";
            const assetId = activeAsset.assetId;

            if (coverUrl) {
                setQueuedAssets((prev) =>
                    prev.map((a) =>
                        a.assetId === assetId
                            ? { ...a, coverResourceId: coverResourceId || a.coverResourceId, coverUrl }
                            : a,
                    ),
                );
            }

            setRatioCoversByAsset((prev) => {
                const curAssetRatios = { ...(prev[assetId] || {}) };
                if (targetRatio === "both" || targetRatio === "3:4") {
                    curAssetRatios["3:4"] = { coverResourceId, coverUrl };
                }
                if (targetRatio === "both" || targetRatio === "16:9") {
                    curAssetRatios["16:9"] = { coverResourceId, coverUrl };
                }
                // 若另一侧比例还没有专属封面，顺带作为初始兜底
                if (!curAssetRatios["3:4"] && coverUrl) {
                    curAssetRatios["3:4"] = { coverResourceId, coverUrl };
                }
                if (!curAssetRatios["16:9"] && coverUrl) {
                    curAssetRatios["16:9"] = { coverResourceId, coverUrl };
                }
                return { ...prev, [assetId]: curAssetRatios };
            });

            if (coverTitle) {
                setCoverOverlayText(coverTitle);
            }

            if (options?.candidateLabel && coverUrl) {
                const candRatio: CoverAspectTab = targetRatio === "16:9" ? "16:9" : targetRatio === "3:4" ? "3:4" : coverRatioTab;
                recordCoverCandidate(assetId, {
                    coverResourceId,
                    coverUrl,
                    ratio: candRatio,
                    label: options.candidateLabel,
                    coverTitle,
                });
            }

            setContentMatrix((prev) => {
                const assetObj = { ...(prev[assetId] || {}) };
                const curRatios = ratioCoversRef.current[assetId] || {};
                for (const cap of platforms) {
                    const cur = assetObj[cap.id] || emptyPlatformContent(activeAsset, cap);
                    const platRatio = platformPreferredCoverRatio(cap);
                    const matchesRatio =
                        targetRatio === "both" ||
                        targetRatio === platRatio ||
                        (!curRatios[platRatio]?.coverUrl && !cur.coverUrl);
                    assetObj[cap.id] = {
                        ...cur,
                        coverResourceId: matchesRatio ? coverResourceId || cur.coverResourceId : cur.coverResourceId,
                        coverUrl: matchesRatio ? coverUrl || cur.coverUrl : cur.coverUrl,
                        coverTitle: coverTitle !== undefined ? coverTitle : cur.coverTitle,
                        coverPrompt: coverPrompt !== undefined ? coverPrompt : cur.coverPrompt,
                    };
                }
                return { ...prev, [assetId]: assetObj };
            });
        },
        [activeAsset, coverRatioTab, platforms, recordCoverCandidate],
    );

    // 站内已有视频缺少封面时，自动在后台补截一帧非黑屏高清封面
    useEffect(() => {
        if (!activeAsset || activeAsset.assetId.startsWith("local-upload:")) return;
        const assetId = activeAsset.assetId;
        const hasCover = Boolean(
            ratioCoversRef.current[assetId]?.["3:4"]?.coverUrl ||
                ratioCoversRef.current[assetId]?.["16:9"]?.coverUrl ||
                activeAsset.coverUrl,
        );
        if (hasCover || autoCoverAttemptedRef.current.has(assetId)) return;
        autoCoverAttemptedRef.current.add(assetId);
        let cancelled = false;
        void prepareMarketingCover({
            assetId,
            mode: "frame",
            timestampSec: 0,
        })
            .then((res) => {
                if (cancelled || !res.coverUrl) return;
                const persistedId = res.coverResourceId || "";
                setQueuedAssets((prev) =>
                    prev.map((a) => (a.assetId === assetId ? { ...a, coverResourceId: persistedId || a.coverResourceId, coverUrl: res.coverUrl } : a)),
                );
                setRatioCoversByAsset((prev) => {
                    const cur = prev[assetId] || {};
                    if (cur["3:4"]?.coverUrl || cur["16:9"]?.coverUrl) return prev;
                    return {
                        ...prev,
                        [assetId]: {
                            "3:4": { coverResourceId: persistedId, coverUrl: res.coverUrl },
                            "16:9": { coverResourceId: persistedId, coverUrl: res.coverUrl },
                        },
                    };
                });
                recordCoverCandidate(assetId, {
                    coverResourceId: persistedId,
                    coverUrl: res.coverUrl,
                    ratio: "3:4",
                    label: "自动首帧",
                });
            })
            .catch(() => {
                // 非致命：忽略自动补帧失败
            });
        return () => {
            cancelled = true;
        };
    }, [activeAsset?.assetId, activeAsset?.coverUrl, recordCoverCandidate]);

    // 封面操作 1：从视频当前播放帧截取封面
    const handleCaptureVideoFrame = async () => {
        if (!activeAsset) return;
        const videoEl = videoElRef.current;
        const rawSec = videoEl && Number.isFinite(videoEl.currentTime) ? videoEl.currentTime : 0;
        const captured = captureVideoElementFrame(videoEl, 1280);

        if (activeAsset.assetId.startsWith("local-upload:")) {
            if (!captured.dataUrl) {
                setBanner({ tone: "warn", text: "视频画面尚未加载完成，请稍候再截取" });
                return;
            }
            applyCoverToCurrentAsset("", captured.dataUrl, undefined, undefined, {
                targetRatio: coverRatioTab,
                candidateLabel: `截帧 ${rawSec.toFixed(1)}s`,
            });
            setBanner({ tone: "ok", text: "已即时截取当前画面作为封面（上传完成后自动保存）。" });
            return;
        }

        setCoverBusyMode("frame");
        setBanner(null);
        try {
            const skipClientFrame = !captured.dataUrl || (rawSec <= 0.1 && captured.isBlack);
            const res = await prepareMarketingCover({
                assetId: activeAsset.assetId,
                mode: "frame",
                frameDataUrl: skipClientFrame ? undefined : captured.dataUrl,
                timestampSec: rawSec,
                platform: activePlatformTab,
            });
            applyCoverToCurrentAsset(res.coverResourceId || "", res.coverUrl, undefined, undefined, {
                targetRatio: coverRatioTab,
                candidateLabel: rawSec > 0.1 ? `截帧 ${rawSec.toFixed(1)}s` : "智能截帧",
            });
            setBanner({
                tone: "ok",
                text: rawSec > 0.1
                    ? `已从视频 ${rawSec.toFixed(1)}s 画面截取高清封面并应用至 ${coverRatioTab} 构图。`
                    : `已从视频自动截取清晰封面并应用至 ${coverRatioTab} 构图。`,
            });
        } catch (err) {
            setBanner({ tone: "err", text: err instanceof Error ? err.message : "截取视频封面失败" });
        } finally {
            setCoverBusyMode(null);
        }
    };

    // 封面操作 2：上传自定义封面
    const handleUploadCoverFile = async (file: File) => {
        if (!activeAsset) return;
        if (activeAsset.assetId.startsWith("local-upload:")) {
            setBanner({ tone: "warn", text: "视频正在上传中，请等待上传完成后再上传自定义封面" });
            return;
        }
        if (!file.type.startsWith("image/")) {
            setBanner({ tone: "err", text: "请选择 PNG / JPG / WebP 封面图片" });
            return;
        }
        setCoverBusyMode("upload");
        setBanner(null);
        try {
            const uploaded = await uploadResourceFile(file, "image", { fileName: file.name });
            const res = await prepareMarketingCover({
                assetId: activeAsset.assetId,
                mode: "upload",
                coverResourceId: uploaded.id,
                platform: activePlatformTab,
            });
            applyCoverToCurrentAsset(res.coverResourceId || uploaded.id, res.coverUrl, undefined, undefined, {
                targetRatio: coverRatioTab,
                candidateLabel: `上传 ${coverRatioTab}`,
            });
            setBanner({ tone: "ok", text: `已应用自定义上传封面（${coverRatioTab}）。` });
        } catch (err) {
            setBanner({ tone: "err", text: err instanceof Error ? err.message : "上传封面失败" });
        } finally {
            setCoverBusyMode(null);
        }
    };

    // 封面操作 3：调用后台多模态视频理解 + 封面图片大模型，自动匹配人物与产品生成高点击率商业大片封面，并可选自动精排爆款标题
    const handleGenerateAICover = async () => {
        if (!activeAsset) return;
        if (activeAsset.assetId.startsWith("local-upload:")) {
            setBanner({ tone: "warn", text: "视频正在上传中，请等待上传完成后再生成 AI 封面" });
            return;
        }
        setCoverBusyMode("ai_generate");
        setBanner(null);
        try {
            const currentFrameDataUrl = captureVideoElementFrameDataUrl(videoElRef.current, 1080);
            const targetPlatformForRatio =
                coverRatioTab === "16:9"
                    ? selectedPlatforms.find((p) => isLandscapeCoverPlatform(platformMap.get(p))) || "bilibili"
                    : selectedPlatforms.find((p) => !isLandscapeCoverPlatform(platformMap.get(p))) || activePlatformTab || "douyin";
            const sellingPoints = sellingPointsText
                .split(/[,，;；\n]+/)
                .map((s) => s.trim())
                .filter(Boolean);
            const res = await prepareMarketingCover({
                assetId: activeAsset.assetId,
                mode: "ai_generate",
                platform: targetPlatformForRatio,
                ratio: coverRatioTab,
                titleHint: productName.trim() || undefined,
                productName: productName.trim() || undefined,
                sellingPoints: sellingPoints.length ? sellingPoints : undefined,
                material: materialText.trim() || undefined,
                targetAudience: targetAudience.trim() || undefined,
                tone: tone.trim() || undefined,
                coverStyle: "high_ctr",
                frameDataUrl: currentFrameDataUrl || undefined,
            });
            if (res.visualSummary) {
                setVisualDigestPreview((prev) => ({
                    visualSummary: res.visualSummary!,
                    visionMode: prev?.visionMode || "multi_keyframes",
                    keyElements: prev?.keyElements,
                    modelUsed: res.modelUsed,
                }));
            }
            if (res.coverSubTag) {
                setCoverSubTag(res.coverSubTag);
            }
            if (res.subjectMatchSummary) {
                setCoverMatchSummary(res.subjectMatchSummary);
            }
            if (res.modelUsed) {
                setLastCoverModelUsed(res.modelUsed);
            }
            const usedRatio: CoverAspectTab = res.ratio === "16:9" ? "16:9" : coverRatioTab;
            // 先保存纯净商业精修底图至候选条，随时可一键切回
            applyCoverToCurrentAsset(res.coverResourceId || "", res.coverUrl, res.coverTitle, res.coverPrompt, {
                targetRatio: usedRatio,
                candidateLabel: `AI精修 ${usedRatio}`,
            });

            let composedHeadlineApplied = false;
            if (autoComposeCoverTitle && res.coverTitle?.trim() && res.coverUrl) {
                try {
                    const styledFile = await renderCoverTypographyOverlayFile(
                        res.coverUrl,
                        usedRatio,
                        res.coverTitle.trim(),
                        coverOverlayStyle,
                        res.coverSubTag?.trim() || undefined,
                    );
                    const uploaded = await uploadResourceFile(styledFile, "image", { fileName: styledFile.name });
                    const savedStyled = await prepareMarketingCover({
                        assetId: activeAsset.assetId,
                        mode: "upload",
                        coverResourceId: uploaded.id,
                    });
                    applyCoverToCurrentAsset(
                        savedStyled.coverResourceId || uploaded.id,
                        savedStyled.coverUrl,
                        res.coverTitle,
                        res.coverPrompt,
                        {
                            targetRatio: usedRatio,
                            candidateLabel: `AI爆款 ${usedRatio}`,
                        },
                    );
                    composedHeadlineApplied = true;
                } catch {
                    // 优雅降级：保留纯净高点击率 AI 精修封面
                }
            }

            setBanner({
                tone: "ok",
                text: composedHeadlineApplied
                    ? `AI 已自动匹配人物与产品并生成 ${usedRatio} 爆款高定封面${res.coverTitle ? `（${res.coverTitle}）` : ""}，点击缩略图可放大检视，纯净底图亦保留在候选条。`
                    : `AI 已自动匹配人物与产品并生成 ${usedRatio} 高清精修封面${res.modelUsed ? `（${res.modelUsed}）` : ""}${res.coverTitle ? `，推荐大字：「${res.coverTitle}」` : ""}。`,
            });
        } catch (err) {
            setBanner({ tone: "err", text: err instanceof Error ? err.message : "AI 封面生成失败" });
        } finally {
            setCoverBusyMode(null);
        }
    };

    // 封面操作 4：恢复原有封面
    const handleUseExistingCover = async () => {
        if (!activeAsset) return;
        setCoverBusyMode("existing");
        setBanner(null);
        try {
            const res = await prepareMarketingCover({ assetId: activeAsset.assetId, mode: "existing" });
            applyCoverToCurrentAsset(res.coverResourceId || "", res.coverUrl, undefined, undefined, {
                targetRatio: "both",
                candidateLabel: "原片封面",
            });
            setBanner({ tone: "ok", text: "已恢复使用视频原有封面。" });
        } catch (err) {
            setBanner({ tone: "err", text: err instanceof Error ? err.message : "当前视频无现成封面" });
        } finally {
            setCoverBusyMode(null);
        }
    };

    // 方向 ④：一键将另一比例或当前封面通过模糊环境光延展适配为 16:9 横版 / 3:4 竖版
    const handleSmartAdaptCoverRatio = async (targetRatio: CoverAspectTab) => {
        if (!activeAsset) return;
        if (activeAsset.assetId.startsWith("local-upload:")) {
            setBanner({ tone: "warn", text: "视频正在上传中，请等待上传完成后再智能适配横竖封面" });
            return;
        }
        const assetRatios = ratioCoversByAsset[activeAsset.assetId] || {};
        const oppositeRatio: CoverAspectTab = targetRatio === "16:9" ? "3:4" : "16:9";
        const sourceUrl =
            assetRatios[oppositeRatio]?.coverUrl ||
            assetRatios[targetRatio]?.coverUrl ||
            activeForm.coverUrl ||
            activeAsset.coverUrl;
        if (!sourceUrl) {
            setBanner({ tone: "warn", text: "请先从视频截取一帧或由 AI 生成一张基础封面，再一键智能适配横竖比例" });
            return;
        }
        setCoverBusyMode("adapt_ratio");
        setBanner(null);
        try {
            const adaptedFile = await renderSmartAdaptedCoverRatioFile(sourceUrl, targetRatio);
            const uploaded = await uploadResourceFile(adaptedFile, "image", { fileName: adaptedFile.name });
            const res = await prepareMarketingCover({
                assetId: activeAsset.assetId,
                mode: "upload",
                coverResourceId: uploaded.id,
            });
            setCoverRatioTab(targetRatio);
            applyCoverToCurrentAsset(res.coverResourceId || uploaded.id, res.coverUrl, undefined, undefined, {
                targetRatio,
                candidateLabel: `适配 ${targetRatio}`,
            });
            setBanner({
                tone: "ok",
                text:
                    targetRatio === "16:9"
                        ? "已生成零黑边模糊氛围延展 16:9 横版封面，自动绑定至 B站 / YouTube / X 等横版平台。"
                        : "已生成零黑边模糊氛围延展 3:4 竖版封面，自动绑定至抖音 / 小红书 / 视频号 / 快手等竖版平台。",
            });
        } catch (err) {
            setBanner({ tone: "err", text: err instanceof Error ? err.message : "横竖比例智能适配失败" });
        } finally {
            setCoverBusyMode(null);
        }
    };

    // 方向 ②：一键将推荐大字（或自定义标题）高清排版叠印到当前比例封面图上
    const handleOverlayTypographyToCover = async () => {
        if (!activeAsset) return;
        if (activeAsset.assetId.startsWith("local-upload:")) {
            setBanner({ tone: "warn", text: "视频正在上传中，请等待上传完成后再叠印封面大字" });
            return;
        }
        const headline = (coverOverlayText || activeForm.coverTitle || "").trim();
        if (!headline) {
            setBanner({ tone: "warn", text: "请先在封面大字输入框填写或由 AI 生成需要叠印的吸睛标题" });
            return;
        }
        const assetRatios = ratioCoversByAsset[activeAsset.assetId] || {};
        const sourceUrl =
            assetRatios[coverRatioTab]?.coverUrl ||
            activeForm.coverUrl ||
            activeAsset.coverUrl;
        if (!sourceUrl) {
            setBanner({ tone: "warn", text: "请先截取视频帧或点击「AI生成封面」获得底图后，再一键叠印大字" });
            return;
        }
        setCoverBusyMode("typo_overlay");
        setBanner(null);
        try {
            const overlaidFile = await renderCoverTypographyOverlayFile(
                sourceUrl,
                coverRatioTab,
                headline,
                coverOverlayStyle,
                coverSubTag.trim() || undefined,
            );
            const uploaded = await uploadResourceFile(overlaidFile, "image", { fileName: overlaidFile.name });
            const res = await prepareMarketingCover({
                assetId: activeAsset.assetId,
                mode: "upload",
                coverResourceId: uploaded.id,
            });
            applyCoverToCurrentAsset(res.coverResourceId || uploaded.id, res.coverUrl, headline, undefined, {
                targetRatio: coverRatioTab,
                candidateLabel: `字标 ${coverRatioTab}`,
            });
            setBanner({
                tone: "ok",
                text: `已将「${headline}」高清叠印至 ${coverRatioTab} 封面（原纯净底图仍保留在下方候选封面条中，随时可一键切回）。`,
            });
        } catch (err) {
            setBanner({ tone: "err", text: err instanceof Error ? err.message : "封面大字叠印失败" });
        } finally {
            setCoverBusyMode(null);
        }
    };

    // 统一编辑 -> 应用到当前视频所有已选且未锁定的平台
    const applyUnifiedCopyToSelected = () => {
        if (!activeAsset) return;
        const parsedTags = unifiedCopy.hashtagsText
            .split(/[\s,，#]+/)
            .map((t) => t.trim())
            .filter(Boolean);

        for (const platId of selectedPlatforms) {
            const cap = platformMap.get(platId);
            updatePlatformField(activeAsset.assetId, platId, (cur) => {
                const locks = new Set(cur.lockedFields);
                if (locks.has("all")) return cur;
                const maxTitle = cap?.limits.titleMaxRunes || 30;
                const maxTags = cap?.limits.maxHashtags || 5;
                return {
                    ...cur,
                    title: !locks.has("title") && (cap?.supportedFields.includes("title") || cap?.supportedFields.includes("shortTitle")) && unifiedCopy.title.trim() ? Array.from(unifiedCopy.title.trim()).slice(0, maxTitle).join("") : cur.title,
                    description: !locks.has("description") && unifiedCopy.description.trim() ? unifiedCopy.description.trim() : cur.description,
                    hashtags: !locks.has("hashtags") && parsedTags.length > 0 ? parsedTags.slice(0, maxTags) : cur.hashtags,
                };
            });
        }
        setBanner({ tone: "ok", text: "已将公共文案同步至未锁定字段的目标平台，您可切换「按平台编辑」微调细节。" });
    };

    // 方向 ①：AI 流式生成全部或单平台文案（先输出多模态全视频理解摘要，再逐平台实时推流落表，尊重锁定字段）
    const handleGenerateAICopy = async (targetPlatforms: string[], busyTag: string | "all") => {
        if (!activeAsset) {
            setBanner({ tone: "warn", text: "请先在左侧选择或上传待发布视频素材" });
            return;
        }
        if (activeAsset.assetId.startsWith("local-upload:")) {
            setBanner({ tone: "warn", text: "视频正在极速上传中，上传完成后即可调用 AI 生成多平台文案" });
            return;
        }
        if (!targetPlatforms.length) {
            setBanner({ tone: "warn", text: "请至少选择一个发布平台" });
            return;
        }
        const targetAssetId = activeAsset.assetId;
        setAiBusyPlatform(busyTag);
        setStreamCompletedPlatforms([]);
        setStreamStageMessage("");
        setBanner(null);
        setEditMode("per_platform");
        if (!targetPlatforms.includes(activePlatformTab)) {
            setActivePlatformTab(targetPlatforms[0]);
        }

        try {
            const curAssetMap = contentMatrix[targetAssetId] || {};
            const existingContent: Record<string, { title?: string; description?: string; hashtags?: string[]; coverTitle?: string; lockedFields?: string[] }> = {};
            for (const pid of targetPlatforms) {
                const form = curAssetMap[pid];
                if (form) {
                    existingContent[pid] = {
                        title: form.title,
                        description: form.description,
                        hashtags: form.hashtags,
                        coverTitle: form.coverTitle,
                        lockedFields: form.lockedFields,
                    };
                }
            }
            const sellingPoints = sellingPointsText
                .split(/[,，;；\n]+/)
                .map((s) => s.trim())
                .filter(Boolean);
            const currentFrameDataUrl = analyzeVisuals ? captureVideoElementFrameDataUrl(videoElRef.current, 960) : "";

            let autoSwitchedFirst = false;

            const res = await streamMarketingCopywriting(
                {
                    assetId: targetAssetId,
                    platforms: targetPlatforms,
                    productName: productName.trim() || undefined,
                    sellingPoints: sellingPoints.length ? sellingPoints : undefined,
                    material: materialText.trim() || undefined,
                    targetAudience: targetAudience.trim() || undefined,
                    tone: tone.trim() || undefined,
                    language: language.includes("按平台默认") ? undefined : language,
                    userNotes: userNotes.trim() || undefined,
                    analyzeVisuals,
                    frameDataUrl: currentFrameDataUrl || undefined,
                    existingContent,
                },
                {
                    onStage: (st) => {
                        if (st.message) setStreamStageMessage(st.message);
                    },
                    onVisionReady: (v) => {
                        if (v.visualSummary) {
                            setVisualDigestPreview({
                                visualSummary: v.visualSummary,
                                visionMode: v.visionMode,
                                keyElements: v.keyElements,
                                modelUsed: v.modelUsed,
                            });
                        }
                    },
                    onPlatformItem: ({ item, completed, total }) => {
                        setStreamStageMessage(`已完成 ${completed}/${total} 个平台（${item.platformName || item.platform} 就绪）…`);
                        setStreamCompletedPlatforms((prev) => (prev.includes(item.platform) ? prev : [...prev, item.platform]));
                        if (item.coverTitle) {
                            setCoverOverlayText((prev) => prev || item.coverTitle);
                        }
                        updatePlatformField(targetAssetId, item.platform, (cur) => ({
                            ...cur,
                            title: item.title,
                            description: item.description,
                            hashtags: item.hashtags || [],
                            coverTitle: item.coverTitle || cur.coverTitle,
                            coverPrompt: item.coverPrompt || cur.coverPrompt,
                            contentDisclosure: item.contentDisclosure || cur.contentDisclosure,
                            recommendedPublishTime: item.recommendedPublishTime || cur.recommendedPublishTime,
                            warnings: item.warnings || [],
                        }));
                        if (!autoSwitchedFirst && targetPlatforms.length > 1) {
                            autoSwitchedFirst = true;
                            setActivePlatformTab(item.platform);
                        }
                    },
                },
            );

            setLastCopyMeta({
                evidenceSources: res.evidenceSources,
                visionAnalyzed: res.visionAnalyzed,
                visionMode: res.visionMode,
                visualSummary: res.visualSummary,
                keyElements: res.keyElements,
                sourceNotice: res.sourceNotice,
                modelUsed: res.modelUsed,
            });
            if (res.visualSummary) {
                setVisualDigestPreview({
                    visualSummary: res.visualSummary,
                    visionMode: res.visionMode,
                    keyElements: res.keyElements,
                    modelUsed: res.modelUsed,
                });
            }

            for (const item of res.items) {
                if (item.coverTitle) {
                    setCoverOverlayText((prev) => prev || item.coverTitle);
                }
                updatePlatformField(targetAssetId, item.platform, (cur) => ({
                    ...cur,
                    title: item.title,
                    description: item.description,
                    hashtags: item.hashtags || [],
                    coverTitle: item.coverTitle || cur.coverTitle,
                    coverPrompt: item.coverPrompt || cur.coverPrompt,
                    contentDisclosure: item.contentDisclosure || cur.contentDisclosure,
                    recommendedPublishTime: item.recommendedPublishTime || cur.recommendedPublishTime,
                    warnings: item.warnings || [],
                }));
            }
            setBanner({
                tone: "ok",
                text: `已结合原视频真实画面为 ${res.items.length} 个平台流式生成专属文案（已锁定字段保持不变）。`,
            });
        } catch (err) {
            setBanner({ tone: "err", text: err instanceof Error ? err.message : "AI 文案生成失败" });
        } finally {
            setAiBusyPlatform(null);
            setStreamStageMessage("");
        }
    };

    const toggleLockField = (platformId: string, field: string) => {
        if (!activeAsset) return;
        updatePlatformField(activeAsset.assetId, platformId, (cur) => {
            const exists = cur.lockedFields.includes(field);
            return {
                ...cur,
                lockedFields: exists ? cur.lockedFields.filter((f) => f !== field) : [...cur.lockedFields, field],
            };
        });
    };

    // 保存草稿
    const handleSaveDraft = async () => {
        if (!queuedAssets.length) {
            setBanner({ tone: "warn", text: "请先选择至少一支视频后再保存草稿" });
            return;
        }
        if (queuedAssets.some((a) => a.assetId.startsWith("local-upload:"))) {
            setBanner({ tone: "warn", text: "仍有视频正在上传中，请稍候完成后再保存草稿" });
            return;
        }
        setSavingDraft(true);
        setBanner(null);
        try {
            const contents = queuedAssets.flatMap((asset) =>
                selectedPlatforms.map((platId) => {
                    const form = contentMatrix[asset.assetId]?.[platId] || emptyPlatformContent(asset, platformMap.get(platId));
                    return {
                        assetId: asset.assetId,
                        platform: platId,
                        title: form.title,
                        description: form.description,
                        hashtags: form.hashtags,
                        coverAssetId: form.coverResourceId || undefined,
                        coverUrl: form.coverUrl || undefined,
                        platformOptions: {
                            category: form.category,
                            visibility: form.visibility,
                            contentDisclosure: form.contentDisclosure,
                            coverTitle: form.coverTitle,
                        },
                        lockedFields: form.lockedFields,
                    };
                }),
            );
            const scheduledIso = publishMode === "scheduled" && scheduledAtLocal ? new Date(scheduledAtLocal).toISOString() : undefined;
            const saved = await saveMarketingDraft({
                campaignId: currentCampaignId || undefined,
                name: `${queuedAssets[0].title || "视频发布"} (${selectedPlatforms.length}平台)`,
                assetIds: queuedAssets.map((a) => a.assetId),
                selectedPlatforms,
                accountMap,
                unifiedCopy,
                publishMode,
                scheduledAt: scheduledIso,
                timezone,
                contents,
            });
            setCurrentCampaignId(saved.id);
            await refreshDrafts();
            setBanner({ tone: "ok", text: `草稿「${saved.name}」已保存（已提交执行的历史任务不受草稿修改影响）。` });
        } catch (err) {
            setBanner({ tone: "err", text: err instanceof Error ? err.message : "保存草稿失败" });
        } finally {
            setSavingDraft(false);
        }
    };

    // 载入草稿
    const handleLoadDraft = async (draft: MarketingDraftView) => {
        try {
            setCurrentCampaignId(draft.id);
            setSelectedPlatforms(draft.selectedPlatforms.length ? draft.selectedPlatforms : ["douyin"]);
            if (draft.selectedPlatforms[0]) setActivePlatformTab(draft.selectedPlatforms[0]);
            setAccountMap(draft.accountMap || {});
            setPublishMode(draft.publishMode === "scheduled" ? "scheduled" : "immediate");
            if (draft.scheduledAt) {
                const d = new Date(draft.scheduledAt);
                const pad = (n: number) => String(n).padStart(2, "0");
                setScheduledAtLocal(`${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`);
                setShowScheduleBar(true);
            }
            if (draft.timezone) setTimezone(draft.timezone);
            if (draft.assetIds.length) {
                const resolved = await listMarketingAssets({ ids: draft.assetIds, pageSize: Math.max(20, draft.assetIds.length) });
                if (resolved.length) {
                    setQueuedAssets(resolved);
                    setActiveAssetId(resolved[0].assetId);
                }
            }
            setContentMatrix((prev) => {
                const next = { ...prev };
                for (const c of draft.contents) {
                    if (!next[c.assetId]) next[c.assetId] = {};
                    const opts = c.platformOptions || {};
                    next[c.assetId][c.platform] = {
                        title: c.title || "",
                        description: c.description || "",
                        hashtags: c.hashtags || [],
                        coverResourceId: c.coverAssetId || "",
                        coverUrl: c.coverUrl || "",
                        coverTitle: String(opts.coverTitle || ""),
                        coverPrompt: "",
                        category: String(opts.category || ""),
                        visibility: String(opts.visibility || ""),
                        contentDisclosure: String(opts.contentDisclosure || ""),
                        recommendedPublishTime: "",
                        warnings: [],
                        lockedFields: c.lockedFields || [],
                    };
                }
                return next;
            });
            setBanner({ tone: "ok", text: `已载入草稿「${draft.name}」。` });
        } catch (err) {
            setBanner({ tone: "err", text: err instanceof Error ? err.message : "载入草稿失败" });
        }
    };

    // 支持从「档案 -> 草稿 -> 载入继续编辑」自动回填对应草稿
    useEffect(() => {
        if (!initialDraftId || !drafts.length) return;
        const matched = drafts.find((d) => d.id === initialDraftId);
        if (matched) {
            onInitialDraftConsumed?.();
            void handleLoadDraft(matched);
        }
    }, [initialDraftId, drafts]);

    const handleExportMaterialPackage = () => {
        if (!activeAsset) {
            setBanner({ tone: "warn", text: "请先选择视频后再导出多平台素材包" });
            return;
        }
        const assetForms = contentMatrix[activeAsset.assetId] || {};
        const assetRatios = ratioCoversByAsset[activeAsset.assetId] || {};
        const formsByPlatform: Record<
            string,
            {
                title: string;
                description: string;
                hashtags: string[];
                coverUrl: string;
                coverTitle: string;
                recommendedPublishTime: string;
            }
        > = {};
        for (const pid of selectedPlatforms) {
            const cap = platformMap.get(pid);
            const f = assetForms[pid] || emptyPlatformContent(activeAsset, cap);
            formsByPlatform[pid] = {
                title: f.title,
                description: f.description,
                hashtags: f.hashtags,
                coverUrl: f.coverUrl || activeAsset.coverUrl,
                coverTitle: f.coverTitle || coverOverlayText,
                recommendedPublishTime: f.recommendedPublishTime,
            };
        }
        downloadMarketingMaterialPackage({
            asset: activeAsset,
            selectedPlatforms: selectedPlatforms.length ? selectedPlatforms : ["douyin"],
            platformMap,
            formsByPlatform,
            visualSummary: visualDigestPreview?.visualSummary || lastCopyMeta?.visualSummary,
            portraitCoverUrl: assetRatios["3:4"]?.coverUrl,
            landscapeCoverUrl: assetRatios["16:9"]?.coverUrl,
        });
        setBanner({ tone: "ok", text: "已导出多平台文案、话题标签与双比例封面素材包清单（.md）。" });
    };

    // 提交前前端预校验并打开确认弹窗
    const preparedConfirmItems = useMemo<PreparedConfirmItem[]>(() => {
        const list: PreparedConfirmItem[] = [];
        for (const asset of queuedAssets) {
            for (const platId of selectedPlatforms) {
                const cap = platformMap.get(platId);
                if (!cap) continue;
                const form = contentMatrix[asset.assetId]?.[platId] || emptyPlatformContent(asset, cap);
                const accId = accountMap[platId];
                const acc = accounts.find((a) => a.id === accId) || null;
                list.push({
                    asset,
                    platform: cap,
                    account: acc,
                    title: form.title,
                    description: form.description,
                    hashtags: form.hashtags,
                    coverUrl: form.coverUrl || asset.coverUrl,
                });
            }
        }
        return list;
    }, [queuedAssets, selectedPlatforms, platformMap, contentMatrix, accountMap, accounts]);

    const handlePreSubmitCheck = () => {
        if (!queuedAssets.length) {
            setBanner({ tone: "warn", text: "请先选择或上传至少一支待发布视频" });
            return;
        }
        if (queuedAssets.some((a) => a.assetId.startsWith("local-upload:"))) {
            setBanner({ tone: "warn", text: "仍有视频正在上传中，请稍候上传完成后再发起发布" });
            return;
        }
        if (!selectedPlatforms.length) {
            setBanner({ tone: "warn", text: "请至少勾选一个目标发布平台" });
            return;
        }
        if (publishMode === "scheduled") {
            if (!scheduledAtLocal) {
                setBanner({ tone: "warn", text: "已开启定时排期，请选择计划发布时间" });
                return;
            }
            if (new Date(scheduledAtLocal).getTime() <= Date.now() + 60_000) {
                setBanner({ tone: "warn", text: "计划发布时间必须晚于当前时间" });
                return;
            }
        }

        // 按真实平台配置校验字数与必填项
        for (const item of preparedConfirmItems) {
            const { platform, title, description, hashtags, asset } = item;
            const lim = platform.limits;
            if ((platform.supportedFields.includes("title") || platform.supportedFields.includes("shortTitle")) && lim.titleMinRunes > 0) {
                const tLen = runeLength(title.trim());
                if (tLen < lim.titleMinRunes) {
                    setActiveAssetId(asset.assetId);
                    setEditMode("per_platform");
                    setActivePlatformTab(platform.id);
                    setBanner({
                        tone: "err",
                        text: `【${asset.title} · ${platform.name}】${lim.titleLabel || "标题"}至少需要 ${lim.titleMinRunes} 个字（当前 ${tLen} 字）`,
                    });
                    return;
                }
            }
            if (lim.titleMaxRunes > 0 && runeLength(title) > lim.titleMaxRunes) {
                setActiveAssetId(asset.assetId);
                setEditMode("per_platform");
                setActivePlatformTab(platform.id);
                setBanner({
                    tone: "err",
                    text: `【${asset.title} · ${platform.name}】${lim.titleLabel || "标题"}不能超过 ${lim.titleMaxRunes} 字`,
                });
                return;
            }
            if (lim.useXWeightedCount) {
                const joined = [description, hashtags.map((t) => `#${t}`).join(" ")].filter(Boolean).join(" ");
                const w = computeXWeightedLength(joined);
                const maxW = lim.xStandardWeightMax || 280;
                if (w > maxW) {
                    setActiveAssetId(asset.assetId);
                    setEditMode("per_platform");
                    setActivePlatformTab(platform.id);
                    setBanner({ tone: "err", text: `【${asset.title} · X】推文加权长度 ${w}/${maxW} 超出标准账号上限` });
                    return;
                }
            } else if (lim.descriptionMaxRunes > 0 && runeLength(description) > lim.descriptionMaxRunes) {
                setActiveAssetId(asset.assetId);
                setEditMode("per_platform");
                setActivePlatformTab(platform.id);
                setBanner({
                    tone: "err",
                    text: `【${asset.title} · ${platform.name}】${lim.descriptionLabel || "正文"}超出 ${lim.descriptionMaxRunes} 字上限`,
                });
                return;
            }
            if (lim.forbidAngleBrackets && (/[<>]/.test(title) || /[<>]/.test(description))) {
                setActiveAssetId(asset.assetId);
                setEditMode("per_platform");
                setActivePlatformTab(platform.id);
                setBanner({ tone: "err", text: `【${platform.name}】标题与描述不允许包含尖括号 < 或 >` });
                return;
            }
        }
        setBanner(null);
        setConfirmOpen(true);
    };

    // 用户在确认弹窗点击确认后，真实创建发布任务并唤醒插件领取
    const handleConfirmCreateTask = async () => {
        setSubmittingTask(true);
        setBanner(null);
        try {
            const scheduledIso = publishMode === "scheduled" && scheduledAtLocal ? new Date(scheduledAtLocal).toISOString() : undefined;
            const taskItems: CreateMarketingTaskItemInput[] = queuedAssets.flatMap((asset) =>
                selectedPlatforms.map((platId) => {
                    const cap = platformMap.get(platId);
                    const form = contentMatrix[asset.assetId]?.[platId] || emptyPlatformContent(asset, cap);
                    return {
                        assetId: asset.assetId,
                        platform: platId,
                        accountId: accountMap[platId] || undefined,
                        title: form.title.trim(),
                        description: form.description.trim(),
                        hashtags: form.hashtags,
                        coverResourceId: form.coverResourceId || asset.coverResourceId || undefined,
                        coverUrl: form.coverUrl || asset.coverUrl || undefined,
                        platformOptions: {
                            category: form.category || undefined,
                            visibility: form.visibility || undefined,
                            contentDisclosure: form.contentDisclosure || undefined,
                            coverTitle: form.coverTitle || undefined,
                        },
                        scheduledAt: scheduledIso,
                    };
                }),
            );

            const idempotencyKey = `mkt_${Date.now()}_${Math.random().toString(36).slice(2, 10)}`;
            const task = await createMarketingPublishTask({
                campaignId: currentCampaignId || undefined,
                title: queuedAssets.length > 1 ? `${queuedAssets[0].title} 等 ${queuedAssets.length} 支视频批量分发` : `${queuedAssets[0].title || "视频作品"} 多平台分发`,
                idempotencyKey,
                publishMode,
                scheduledAt: scheduledIso,
                timezone,
                userConfirmed: true,
                items: taskItems,
            });

            setConfirmOpen(false);
            if (publishMode === "immediate") {
                void triggerExtensionTaskSync();
            }
            onTaskCreated(task.id);
        } catch (err) {
            setBanner({ tone: "err", text: err instanceof Error ? err.message : "创建发布任务失败" });
            setConfirmOpen(false);
        } finally {
            setSubmittingTask(false);
        }
    };

    const domesticPlatforms = useMemo(() => platforms.filter((p) => p.region === "domestic"), [platforms]);
    const globalPlatforms = useMemo(() => platforms.filter((p) => p.region === "global"), [platforms]);

    const activeCap = platformMap.get(activePlatformTab) || platformMap.get(selectedPlatforms[0]) || platforms[0];
    const activeForm = activeAsset && activeCap ? contentMatrix[activeAsset.assetId]?.[activeCap.id] || emptyPlatformContent(activeAsset, activeCap) : emptyPlatformContent(undefined, activeCap);

    const togglePlatformSelection = (platId: string) => {
        setSelectedPlatforms((prev) => {
            const exists = prev.includes(platId);
            const next = exists ? prev.filter((id) => id !== platId) : [...prev, platId];
            if (!exists) setActivePlatformTab(platId);
            else if (activePlatformTab === platId && next[0]) setActivePlatformTab(next[0]);
            return next;
        });
    };

    const selectAllAvailablePlatforms = () => {
        const available = platforms.filter((p) => p.officialApiConfigured || p.supportsBrowserAssist).map((p) => p.id);
        setSelectedPlatforms(available);
        if (available[0] && !available.includes(activePlatformTab)) {
            setActivePlatformTab(available[0]);
        }
    };

    const renderPlatformCard = (cap: MarketingPlatformCapabilities) => {
        const selected = selectedPlatforms.includes(cap.id);
        const platAccounts = accounts.filter((a) => a.platform === cap.id);
        const chosenAccountId = accountMap[cap.id] || "";
        const chosenAccount = platAccounts.find((a) => a.id === chosenAccountId) || null;
        const accStatus = chosenAccount ? accountStatusMeta(chosenAccount.effectiveStatus) : null;

        return (
            <div key={cap.id} className="mkt-platform-card" data-selected={selected || undefined} onClick={() => togglePlatformSelection(cap.id)}>
                <div className="flex items-start justify-between gap-2">
                    <div className="flex items-center gap-2.5">
                        <PlatformBadgeIcon platform={cap.id} size={30} />
                        <div>
                            <div className="flex items-center gap-1.5">
                                <strong className="text-sm">{cap.name}</strong>
                            </div>
                            <span className="mkt-badge mt-1" data-tone={cap.officialApiConfigured ? "accent" : cap.supportsBrowserAssist ? (cap.requiresManualConfirm ? "info" : "accent") : "warn"}>
                                {cap.accessBadge}
                            </span>
                        </div>
                    </div>
                    <input type="checkbox" checked={selected} onChange={() => togglePlatformSelection(cap.id)} onClick={(e) => e.stopPropagation()} aria-label={`选择 ${cap.name}`} className="mt-1 size-4 accent-[var(--mkt-accent)]" />
                </div>

                {/* 账号选择与关联入口（使用电商模式特色浮层下拉框，0 原生 select） */}
                <div className="flex items-center justify-between gap-1.5 border-t border-[var(--mkt-border)] pt-2 text-xs" onClick={(e) => e.stopPropagation()}>
                    {platAccounts.length > 0 ? (
                        <div className="flex min-w-0 flex-1 items-center gap-1.5">
                            <MarketingDropdown
                                compact
                                fullWidth
                                value={chosenAccountId || platAccounts[0]?.id || ""}
                                options={platAccounts.map((acc) => ({
                                    value: acc.id,
                                    label: acc.nickname,
                                    textLabel: `${acc.nickname} (${accountStatusMeta(acc.effectiveStatus).label})`,
                                    description: accountStatusMeta(acc.effectiveStatus).label,
                                    icon: acc.avatar ? (
                                        <img src={acc.avatar} alt="" className="size-4 shrink-0 rounded-full object-cover" />
                                    ) : (
                                        <PlatformBadgeIcon platform={cap.id} size={15} />
                                    ),
                                }))}
                                onChange={(val) => setAccountMap((prev) => ({ ...prev, [cap.id]: val }))}
                                ariaLabel={`${cap.name} 发布账号`}
                            />
                            {accStatus ? (
                                <span className="mkt-badge shrink-0" data-tone={accStatus.tone}>
                                    {accStatus.label}
                                </span>
                            ) : null}
                        </div>
                    ) : (
                        <span className="truncate text-[var(--mkt-muted)]">使用本地当前登录号</span>
                    )}
                    <button type="button" className="shrink-0 text-xs font-semibold text-[var(--mkt-accent-text)] hover:underline" onClick={() => onOpenAccountsTab(cap.id)}>
                        +关联
                    </button>
                </div>
            </div>
        );
    };

    const activeAssetRatios = activeAsset ? ratioCoversByAsset[activeAsset.assetId] || {} : {};
    const activeCoverUrl =
        activeAssetRatios[coverRatioTab]?.coverUrl ||
        activeForm.coverUrl ||
        activeAsset?.coverUrl ||
        "";
    const activeUploadStatus = activeAsset ? uploadStatusByAsset[activeAsset.assetId] || null : null;
    const effectiveVideoSrc = (activeAsset && localBlobUrlsRef.current.get(activeAsset.assetId)) || activeAsset?.videoUrl || "";
    const activeCoverCandidates = activeAsset ? coverCandidatesByAsset[activeAsset.assetId] || [] : [];
    const hasSelectedLandscapePlatform = selectedPlatforms.some((p) => isLandscapeCoverPlatform(platformMap.get(p)));
    const hasSelectedPortraitPlatform = selectedPlatforms.some((p) => !isLandscapeCoverPlatform(platformMap.get(p)));

    return (
        <div className="flex flex-col gap-5">
            <div className="mkt-page-head">
                <div>
                    <h1 className="mkt-page-h1">发布</h1>
                    <p className="mkt-page-lead">
                        选一支电商成片，AI 按商品卖点适配各平台文案与封面，由浏览器助手分批填好创作者后台（国内平台只填写不自动提交，最后一下由您点）。
                    </p>
                </div>
            </div>

            {banner ? (
                <div
                    className="mkt-subcard flex items-center justify-between gap-3 text-xs"
                    style={{
                        borderColor: banner.tone === "ok" ? "var(--mkt-accent)" : banner.tone === "warn" ? "rgba(245,158,11,0.4)" : "rgba(239,68,68,0.45)",
                    }}
                >
                    <div className="flex items-center gap-2">
                        <AlertCircle className="size-4 shrink-0" />
                        <span>{banner.text}</span>
                    </div>
                    <button type="button" className="text-[var(--mkt-muted)] hover:text-[var(--mkt-text)]" onClick={() => setBanner(null)}>
                        关闭
                    </button>
                </div>
            ) : null}

            <div className="mkt-publish-grid">
                {/* ==================== 6.1 左侧视频素材区域（38%） ==================== */}
                <section className="mkt-panel flex flex-col">
                    <div className="mkt-section-head">
                        <h2>视频素材{queuedAssets.length > 1 ? `（批量队列 ${queuedAssets.length} 支）` : ""}</h2>
                        <div className="flex items-center gap-1.5">
                            {queuedAssets.length > 0 ? (
                                <button type="button" className="mkt-btn" style={{ height: 32, padding: "0 10px", fontSize: 12 }} onClick={() => setPickerOpen(true)}>
                                    <Plus className="size-3.5" />
                                    添加视频
                                </button>
                            ) : null}
                        </div>
                    </div>

                    {/* 批量多视频切换条（每条视频可独立编辑各平台文案） */}
                    {queuedAssets.length > 1 ? (
                        <div className="mkt-queue-strip" role="tablist" aria-label="批量待发布视频切换">
                            {queuedAssets.map((item, idx) => (
                                <div
                                    key={item.assetId}
                                    role="tab"
                                    aria-selected={activeAsset?.assetId === item.assetId}
                                    tabIndex={0}
                                    className="mkt-queue-item"
                                    data-active={activeAsset?.assetId === item.assetId || undefined}
                                    onClick={() => selectActiveVideo(item)}
                                    onKeyDown={(e) => {
                                        if (e.key === "Enter" || e.key === " ") selectActiveVideo(item);
                                    }}
                                >
                                    <span className="font-semibold">#{idx + 1}</span>
                                    <span className="truncate">{item.title || "视频"}</span>
                                    <button
                                        type="button"
                                        className="ml-auto text-[var(--mkt-muted)] hover:text-red-400"
                                        title="从队列移除"
                                        onClick={(e) => {
                                            e.stopPropagation();
                                            cleanupAssetBlobUrl(item.assetId);
                                            setQueuedAssets((prev) => {
                                                const rest = prev.filter((p) => p.assetId !== item.assetId);
                                                if (activeAssetId === item.assetId && rest[0]) setActiveAssetId(rest[0].assetId);
                                                return rest;
                                            });
                                        }}
                                    >
                                        ×
                                    </button>
                                </div>
                            ))}
                        </div>
                    ) : null}

                    {!activeAsset ? (
                        <div
                            className="mkt-video-dropzone"
                            data-dragging={dragging || undefined}
                            onDragOver={(e) => {
                                e.preventDefault();
                                setDragging(true);
                            }}
                            onDragLeave={() => setDragging(false)}
                            onDrop={(e) => {
                                e.preventDefault();
                                setDragging(false);
                                const file = e.dataTransfer.files?.[0];
                                if (file) void handleUploadLocalVideo(file);
                            }}
                        >
                            <div className="grid size-12 place-items-center rounded-xl bg-[var(--mkt-panel)] text-[var(--mkt-accent-text)]">
                                <Upload className="size-6" />
                            </div>
                            <div>
                                <strong className="block text-sm">选择站内视频作品或上传本地视频</strong>
                                <p className="mt-1 text-xs text-[var(--mkt-muted)]">支持视频复刻、视频创作、灵犀中枢、爆款视频、普通视频、无限画布、AI短剧成片、作品中心，也支持拖拽与 Ctrl+V 粘贴上传</p>
                            </div>
                            <div className="flex flex-wrap items-center justify-center gap-2.5">
                                <button type="button" className="mkt-btn-primary is-compact" onClick={() => setPickerOpen(true)}>
                                    <FolderOpen className="size-4" />
                                    从我的作品选择
                                </button>
                                <button type="button" className="mkt-btn" disabled={uploadingVideo} onClick={() => videoInputRef.current?.click()}>
                                    <Upload className="size-4" />
                                    {uploadingVideo ? `上传中 ${uploadProgress}%` : "上传本地视频"}
                                </button>
                            </div>
                        </div>
                    ) : (
                        <div className="flex flex-col">
                            {/* 视频预览器：严格 object-fit: contain，右上角带电商模式特色毛玻璃悬浮操作按钮 */}
                            <div className="mkt-video-stage">
                                <video ref={videoElRef} key={effectiveVideoSrc} src={effectiveVideoSrc} poster={activeCoverUrl || undefined} controls playsInline preload="metadata" className="mkt-video-player" />
                                <div className="mkt-stage-floats">
                                    <button
                                        type="button"
                                        className={`mkt-stage-float-btn ${coverBusyMode === "frame" ? "is-generating" : ""}`}
                                        disabled={coverBusy}
                                        onClick={() => void handleCaptureVideoFrame()}
                                    >
                                        {coverBusyMode === "frame" ? <MarketingAISpinner size={13} /> : <Camera className="size-3.5" />}
                                        {coverBusyMode === "frame" ? `截帧中 ${coverElapsed.label}` : "截帧封面"}
                                    </button>
                                    <button type="button" className="mkt-stage-float-btn" onClick={() => setPickerOpen(true)}>
                                        <FolderOpen className="size-3.5" />
                                        更换视频
                                    </button>
                                    <button
                                        type="button"
                                        className="mkt-stage-float-btn"
                                        onClick={() => {
                                            cleanupAssetBlobUrl(activeAsset.assetId);
                                            setQueuedAssets((prev) => {
                                                const rest = prev.filter((p) => p.assetId !== activeAsset.assetId);
                                                setActiveAssetId(rest[0]?.assetId || "");
                                                return rest;
                                            });
                                        }}
                                    >
                                        <Trash2 className="size-3.5" />
                                    </button>
                                </div>
                            </div>

                            {activeUploadStatus ? (
                                <div className="mt-2.5 rounded-lg border border-[var(--mkt-accent)]/40 bg-[var(--mkt-panel-2)] px-3 py-2 text-xs">
                                    <div className="flex items-center justify-between gap-2">
                                        <span className="inline-flex items-center gap-1.5 font-medium text-[var(--mkt-accent-text)]">
                                            <MarketingAISpinner size={12} />
                                            {activeUploadStatus.stage === "finalizing"
                                                ? "正在完成云端入库…"
                                                : `并发极速上传中 ${activeUploadStatus.progress}%`}
                                        </span>
                                        {activeUploadStatus.speedBps > 0 ? (
                                            <span className="tabular-nums text-[var(--mkt-muted)]">
                                                {formatUploadSpeed(activeUploadStatus.speedBps)}
                                            </span>
                                        ) : null}
                                    </div>
                                    <div className="mt-1.5 h-1.5 w-full overflow-hidden rounded-full bg-white/10">
                                        <div
                                            className="h-full rounded-full bg-[var(--mkt-accent)] transition-[width] duration-150"
                                            style={{ width: `${Math.max(2, activeUploadStatus.progress)}%` }}
                                        />
                                    </div>
                                </div>
                            ) : null}

                            {/* 视频切换与移除操作 */}
                            <div className="mt-3 flex flex-wrap items-center justify-between gap-2">
                                <div className="min-w-0 flex-1">
                                    <div className="truncate text-sm font-semibold" title={activeAsset.title}>
                                        {activeAsset.title || "未命名视频"}
                                    </div>
                                </div>
                                <div className="flex items-center gap-1.5">
                                    <button type="button" className="mkt-btn" style={{ height: 32, padding: "0 10px", fontSize: 12 }} onClick={() => setPickerOpen(true)}>
                                        更换视频
                                    </button>
                                    <button type="button" className="mkt-btn" style={{ height: 32, padding: "0 10px", fontSize: 12 }} onClick={() => videoInputRef.current?.click()}>
                                        本地上传
                                    </button>
                                    <button
                                        type="button"
                                        className="mkt-btn"
                                        style={{ height: 32, padding: "0 10px", fontSize: 12 }}
                                        aria-label="删除当前选择"
                                        onClick={() => {
                                            cleanupAssetBlobUrl(activeAsset.assetId);
                                            setQueuedAssets((prev) => {
                                                const rest = prev.filter((p) => p.assetId !== activeAsset.assetId);
                                                setActiveAssetId(rest[0]?.assetId || "");
                                                return rest;
                                            });
                                        }}
                                    >
                                        <Trash2 className="size-3.5" />
                                    </button>
                                </div>
                            </div>

                            {/* 视频真实元数据 */}
                            <div className="mkt-meta-grid">
                                <div className="mkt-meta-cell">
                                    <span>作品来源</span>
                                    <strong>{activeAsset.sourceLabel || "站内视频"}</strong>
                                </div>
                                <div className="mkt-meta-cell">
                                    <span>视频时长</span>
                                    <strong>{formatDuration(activeAsset.duration)}</strong>
                                </div>
                                <div className="mkt-meta-cell">
                                    <span>分辨率</span>
                                    <strong>{activeAsset.width && activeAsset.height ? `${activeAsset.width} × ${activeAsset.height}` : "保持原片"}</strong>
                                </div>
                                <div className="mkt-meta-cell">
                                    <span>文件大小</span>
                                    <strong>{formatBytes(activeAsset.fileSize)}</strong>
                                </div>
                            </div>

                            {/* 视频封面管理（3:4 竖版 & 16:9 横版双比例预览、安全区参考线、AI原片参考生图、候选历史与一键大字叠印） */}
                            <div className="mt-4 rounded-xl border border-[var(--mkt-border)] bg-[var(--mkt-panel-2)] p-3.5">
                                <div className="flex flex-wrap items-center justify-between gap-2">
                                    <div className="flex items-center gap-2">
                                        <strong className="text-xs font-semibold">视频封面设置</strong>
                                        <MarketingPillTabs
                                            id="mkt-cover-ratio-switch"
                                            size="sm"
                                            ariaLabel="封面构图比例切换"
                                            value={coverRatioTab}
                                            onChange={setCoverRatioTab}
                                            items={[
                                                {
                                                    key: "3:4",
                                                    label: "竖版 3:4",
                                                    badge: activeAssetRatios["3:4"]?.coverUrl ? "✓" : undefined,
                                                    title: "抖音 / 小红书 / 视频号 / 快手 / TikTok 主推比例",
                                                },
                                                {
                                                    key: "16:9",
                                                    label: "横版 16:9",
                                                    badge: activeAssetRatios["16:9"]?.coverUrl ? "✓" : undefined,
                                                    title: "哔哩哔哩 / YouTube / X 横屏封面比例",
                                                },
                                            ]}
                                        />
                                    </div>
                                    <button
                                        type="button"
                                        className="inline-flex items-center gap-1 text-[11px] text-[var(--mkt-muted)] hover:text-[var(--mkt-text)]"
                                        onClick={() => setShowSafeZone((v) => !v)}
                                        title="显示各平台信息流标题与图标遮挡安全参考框"
                                    >
                                        <Crop className="size-3" />
                                        {showSafeZone ? "隐藏安全区" : "安全区参考"}
                                    </button>
                                </div>

                                <div className="mt-1.5 text-[11px] text-[var(--mkt-muted)]">
                                    {coverRatioTab === "3:4"
                                        ? "竖版 3:4 自动用于：抖音 · 小红书 · 视频号 · 快手 · TikTok"
                                        : "横版 16:9 自动用于：哔哩哔哩 · YouTube · X"}
                                    {hasSelectedLandscapePlatform && hasSelectedPortraitPlatform ? "（已启用横竖双封面独立绑定）" : ""}
                                </div>

                                <div className="mt-2.5 flex items-center gap-3">
                                    <div
                                        role={activeCoverUrl ? "button" : undefined}
                                        tabIndex={activeCoverUrl ? 0 : undefined}
                                        aria-label={activeCoverUrl ? "单击放大预览当前封面" : undefined}
                                        title={activeCoverUrl ? "单击放大查看高清封面与安全区" : undefined}
                                        className={`mkt-cover-thumb-box ${coverRatioTab === "16:9" ? "is-landscape" : "is-portrait"} ${activeCoverUrl && !coverBusy ? "is-zoomable" : ""}`}
                                        data-generating={coverBusy || undefined}
                                        onClick={() => {
                                            if (activeCoverUrl && !coverBusy) setCoverLightboxOpen(true);
                                        }}
                                        onKeyDown={(e) => {
                                            if ((e.key === "Enter" || e.key === " ") && activeCoverUrl && !coverBusy) {
                                                e.preventDefault();
                                                setCoverLightboxOpen(true);
                                            }
                                        }}
                                    >
                                        {activeCoverUrl ? (
                                            <img src={activeCoverUrl} alt="当前视频封面" className="h-full w-full object-cover" />
                                        ) : (
                                            <span className="px-1 text-center text-[10px] text-[var(--mkt-muted)]">使用首帧</span>
                                        )}
                                        {activeCoverUrl && !coverBusy ? (
                                            <span className="mkt-cover-zoom-hint" aria-hidden="true">
                                                <ZoomIn className="size-3.5" />
                                                <span>放大</span>
                                            </span>
                                        ) : null}
                                        {showSafeZone ? <span className="mkt-cover-safezone" aria-hidden="true" /> : null}
                                        {coverBusyMode ? <MarketingCoverGeneratingOverlay mode={coverBusyMode} elapsedLabel={coverElapsed.label} /> : null}
                                    </div>
                                    <div className="grid flex-1 grid-cols-2 gap-1.5">
                                        <button
                                            type="button"
                                            className={`mkt-btn ${coverBusyMode === "frame" ? "is-generating" : ""}`}
                                            style={{ height: 32, fontSize: 12 }}
                                            disabled={coverBusy}
                                            onClick={() => void handleCaptureVideoFrame()}
                                        >
                                            {coverBusyMode === "frame" ? <MarketingAISpinner size={13} /> : <Camera className="size-3.5" />}
                                            {coverBusyMode === "frame" ? `截帧中 ${coverElapsed.label}` : "从视频截取封面"}
                                        </button>
                                        <button
                                            type="button"
                                            className={`mkt-btn ${coverBusyMode === "upload" ? "is-generating" : ""}`}
                                            style={{ height: 32, fontSize: 12 }}
                                            disabled={coverBusy}
                                            onClick={() => coverInputRef.current?.click()}
                                        >
                                            {coverBusyMode === "upload" ? <MarketingAISpinner size={13} /> : <ImagePlus className="size-3.5" />}
                                            {coverBusyMode === "upload" ? `上传中 ${coverElapsed.label}` : "上传自定义封面"}
                                        </button>
                                        <button
                                            type="button"
                                            className={`mkt-btn mkt-btn-ai-cover ${coverBusyMode === "ai_generate" ? "is-generating" : ""}`}
                                            style={{ height: 32, fontSize: 12 }}
                                            disabled={coverBusy || publicConfig?.coverGenerationEnabled === false}
                                            title={
                                                publicConfig?.coverGenerationEnabled === false
                                                    ? "管理后台已关闭 AI 封面生成"
                                                    : `自动匹配原视频人物与产品，重拍升维生成高点击率 ${coverRatioTab} 商业封面`
                                            }
                                            onClick={() => void handleGenerateAICover()}
                                        >
                                            {coverBusyMode === "ai_generate" ? <MarketingAISpinner size={13} /> : <MarketingAICoverIcon size={14} />}
                                            {coverBusyMode === "ai_generate" ? `AI绘图中 ${coverElapsed.label}` : `AI生成 ${coverRatioTab} 封面`}
                                        </button>
                                        <button
                                            type="button"
                                            className={`mkt-btn ${coverBusyMode === "adapt_ratio" ? "is-generating" : ""}`}
                                            style={{ height: 32, fontSize: 12 }}
                                            disabled={coverBusy}
                                            title="使用高斯模糊环境光背景延展，一键生成零黑边的横版/竖版配对封面"
                                            onClick={() => void handleSmartAdaptCoverRatio(coverRatioTab === "3:4" ? "16:9" : "3:4")}
                                        >
                                            {coverBusyMode === "adapt_ratio" ? <MarketingAISpinner size={13} /> : <Crop className="size-3.5" />}
                                            {coverBusyMode === "adapt_ratio"
                                                ? "智能延展中…"
                                                : coverRatioTab === "3:4"
                                                  ? "智能适配 16:9 横版"
                                                  : "智能适配 3:4 竖版"}
                                        </button>
                                    </div>
                                </div>

                                {/* 方向 ②：候选封面历史缩略图对比切换条 */}
                                {activeCoverCandidates.length > 0 ? (
                                    <div className="mt-2.5 flex items-center justify-between gap-2">
                                        <div className="mkt-cover-candidates">
                                            {activeCoverCandidates.map((cand) => {
                                                const isCurrent = activeCoverUrl === cand.coverUrl && coverRatioTab === cand.ratio;
                                                return (
                                                    <button
                                                        key={cand.id}
                                                        type="button"
                                                        className={`mkt-cover-cand-btn ${cand.ratio === "16:9" ? "is-landscape" : ""}`}
                                                        data-active={isCurrent || undefined}
                                                        title={`点击切换为：${cand.label} (${cand.ratio})`}
                                                        onClick={() => {
                                                            setCoverRatioTab(cand.ratio);
                                                            applyCoverToCurrentAsset(cand.coverResourceId, cand.coverUrl, cand.coverTitle, undefined, {
                                                                targetRatio: cand.ratio,
                                                            });
                                                        }}
                                                    >
                                                        <img src={cand.coverUrl} alt={cand.label} className="h-full w-full object-cover" />
                                                        <span className="mkt-cover-cand-tag">{cand.label}</span>
                                                    </button>
                                                );
                                            })}
                                        </div>
                                        {activeAsset.coverUrl ? (
                                            <button
                                                type="button"
                                                className="shrink-0 text-[11px] text-[var(--mkt-muted)] hover:text-[var(--mkt-text)]"
                                                disabled={coverBusy}
                                                onClick={() => void handleUseExistingCover()}
                                            >
                                                恢复原封面
                                            </button>
                                        ) : null}
                                    </div>
                                ) : null}

                                {coverMatchSummary ? (
                                    <div className="mkt-cover-match-chip mt-2">
                                        <span className="mkt-cover-match-spark">✦</span>
                                        <span className="truncate">{coverMatchSummary}</span>
                                    </div>
                                ) : null}

                                {/* 方向 ②：推荐封面大字一键高清排版叠印 */}
                                <div className="mt-2.5 flex flex-wrap items-center gap-1.5 border-t border-[var(--mkt-border)] pt-2.5">
                                    <input
                                        type="text"
                                        className="mkt-input min-w-[140px] flex-1"
                                        style={{ height: 30, padding: "4px 9px", fontSize: 12 }}
                                        placeholder="输入封面吸睛大字（AI 生成后自动填入，支持 ｜ 换行）"
                                        value={coverOverlayText}
                                        onChange={(e) => setCoverOverlayText(e.target.value)}
                                    />
                                    <MarketingDropdown
                                        compact
                                        value={coverOverlayStyle}
                                        options={[
                                            { value: "editorial_ctr", label: "爆款杂志高定（推荐）", textLabel: "杂志高定" },
                                            { value: "lime_badge", label: "青柠爆款贴纸", textLabel: "青柠贴纸" },
                                            { value: "cinema_stroke", label: "电影白字描边", textLabel: "电影白字" },
                                            { value: "dark_ribbon", label: "暗调质感横幅", textLabel: "暗调横幅" },
                                        ]}
                                        onChange={(v) => setCoverOverlayStyle(v as CoverOverlayStyle)}
                                        ariaLabel="选择封面大字排版样式"
                                    />
                                    <button
                                        type="button"
                                        className={`mkt-btn ${coverBusyMode === "typo_overlay" ? "is-generating" : ""}`}
                                        style={{ height: 30, padding: "0 10px", fontSize: 11.5 }}
                                        disabled={coverBusy || !activeCoverUrl}
                                        title="将标题文字以高分辨率排版合成至当前比例封面上，原底图仍保留可切回"
                                        onClick={() => void handleOverlayTypographyToCover()}
                                    >
                                        {coverBusyMode === "typo_overlay" ? <MarketingAISpinner size={12} /> : <Type className="size-3.5" />}
                                        叠印大字
                                    </button>
                                </div>
                                <div className="mt-1.5 flex items-center justify-between gap-2 text-[11px] text-[var(--mkt-muted)]">
                                    <label className="inline-flex cursor-pointer items-center gap-1.5 select-none hover:text-[var(--mkt-text)]">
                                        <input
                                            type="checkbox"
                                            checked={autoComposeCoverTitle}
                                            onChange={(e) => setAutoComposeCoverTitle(e.target.checked)}
                                            className="accent-[var(--mkt-accent)]"
                                        />
                                        <span>AI 生成封面时自动匹配人物×产品并精排高点击率大字</span>
                                    </label>
                                    {activeCoverUrl ? (
                                        <button
                                            type="button"
                                            className="shrink-0 text-[11px] text-[var(--mkt-accent-text)] hover:underline"
                                            onClick={() => setCoverLightboxOpen(true)}
                                        >
                                            点击放大预览
                                        </button>
                                    ) : null}
                                </div>

                                <AnimatePresence>
                                    {coverBusyMode === "ai_generate" ? (
                                        <div className="mt-3">
                                            <MarketingAIGeneratingBanner
                                                compact
                                                title={`多模态视频与生图大模型正在围绕原视频真实画面绘制 ${coverRatioTab} 高清封面…`}
                                                elapsedSec={coverElapsed.seconds}
                                                elapsedLabel={coverElapsed.label}
                                                stages={[
                                                    { label: "多帧观看原视频人物动作、服饰与场景", thresholdSec: 0 },
                                                    { label: "提炼剧情主题封面字与同源视觉构图", thresholdSec: 2.2 },
                                                    { label: `参考原片关键帧渲染 ${coverRatioTab} 高清封面图`, thresholdSec: 5.0 },
                                                ]}
                                            />
                                        </div>
                                    ) : coverBusyMode === "frame" || coverBusyMode === "upload" || coverBusyMode === "adapt_ratio" || coverBusyMode === "typo_overlay" ? (
                                        <div className="mt-3">
                                            <MarketingAIGeneratingBanner
                                                compact
                                                title={
                                                    coverBusyMode === "frame"
                                                        ? "正在从视频截取高清帧并保存至云端…"
                                                        : coverBusyMode === "adapt_ratio"
                                                          ? "正在渲染高斯模糊环境光延展无黑边双比例封面…"
                                                          : coverBusyMode === "typo_overlay"
                                                            ? "正在合成高 DPI 封面大字排版并同步云端…"
                                                            : "正在上传并处理自定义封面图…"
                                                }
                                                elapsedSec={coverElapsed.seconds}
                                                elapsedLabel={coverElapsed.label}
                                                stages={[
                                                    { label: "合成高清图像画布", thresholdSec: 0 },
                                                    { label: "持久化封面并同步平台预览", thresholdSec: 0.7 },
                                                ]}
                                            />
                                        </div>
                                    ) : null}
                                </AnimatePresence>
                            </div>

                            {/* AI 策划商品与卖点补充（自动继承视频复刻/创作的商品分析结果，也支持手动补充） */}
                            <div className="mt-4 rounded-xl border border-[var(--mkt-border)] bg-[var(--mkt-panel-2)] p-3.5">
                                <div className="mb-2 flex items-center justify-between">
                                    <strong className="text-xs font-semibold">商品与 AI 策划上下文（自动携带真实作品信息）</strong>
                                    <span className="text-[11px] text-[var(--mkt-muted)]">严禁虚构卖点</span>
                                </div>
                                <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                                    <input type="text" className="mkt-input" style={{ padding: "7px 10px", fontSize: 12.5 }} placeholder="商品名称（选填）" value={productName} onChange={(e) => setProductName(e.target.value)} />
                                    <input type="text" className="mkt-input" style={{ padding: "7px 10px", fontSize: 12.5 }} placeholder="材质/规格（如 100%桑蚕丝）" value={materialText} onChange={(e) => setMaterialText(e.target.value)} />
                                    <input
                                        type="text"
                                        className="mkt-input sm:col-span-2"
                                        style={{ padding: "7px 10px", fontSize: 12.5 }}
                                        placeholder="真实商品卖点（逗号分隔，AI 仅依据真实卖点与剧本生成）"
                                        value={sellingPointsText}
                                        onChange={(e) => setSellingPointsText(e.target.value)}
                                    />
                                    <input type="text" className="mkt-input" style={{ padding: "7px 10px", fontSize: 12.5 }} placeholder="目标人群（如 通勤职场女性）" value={targetAudience} onChange={(e) => setTargetAudience(e.target.value)} />
                                    <input type="text" className="mkt-input" style={{ padding: "7px 10px", fontSize: 12.5 }} placeholder="自定义语气（如 自然真实分享）" value={tone} onChange={(e) => setTone(e.target.value)} />
                                    <MarketingDropdown
                                        fullWidth
                                        value={language}
                                        options={[
                                            {
                                                value: "按平台默认语种（国内中文 / 海外英文）",
                                                label: "按平台默认语种（国内中文/海外英文）",
                                                textLabel: "按平台默认语种",
                                            },
                                            { value: "简体中文", label: "全部使用简体中文", textLabel: "全部简体中文" },
                                            { value: "English", label: "全部使用英文 (English)", textLabel: "English" },
                                            { value: "日本語", label: "日语 (日本語)", textLabel: "日本語" },
                                        ]}
                                        onChange={setLanguage}
                                        ariaLabel="生成文案语言"
                                    />
                                    <label className="flex items-center gap-2 text-xs text-[var(--mkt-text-2)]">
                                        <input type="checkbox" checked={analyzeVisuals} onChange={(e) => setAnalyzeVisuals(e.target.checked)} className="accent-[var(--mkt-accent)]" />
                                        启用多模态全视频画面与剧情理解（推荐）
                                    </label>
                                    <input
                                        type="text"
                                        className="mkt-input sm:col-span-2"
                                        style={{ padding: "7px 10px", fontSize: 12.5 }}
                                        placeholder="补充说明（如 强调早秋叠穿场景、不提价格）"
                                        value={userNotes}
                                        onChange={(e) => setUserNotes(e.target.value)}
                                    />
                                </div>
                            </div>
                        </div>
                    )}

                    <input
                        ref={videoInputRef}
                        type="file"
                        accept="video/mp4,video/quicktime,video/webm,.mp4,.mov,.webm"
                        hidden
                        onChange={(e) => {
                            const file = e.target.files?.[0];
                            e.target.value = "";
                            if (file) void handleUploadLocalVideo(file);
                        }}
                    />
                    <input
                        ref={coverInputRef}
                        type="file"
                        accept="image/png,image/jpeg,image/webp"
                        hidden
                        onChange={(e) => {
                            const file = e.target.files?.[0];
                            e.target.value = "";
                            if (file) void handleUploadCoverFile(file);
                        }}
                    />
                </section>

                {/* ==================== 6.2 & 6.3 & 6.4 右侧平台选择与文案编辑（62%） ==================== */}
                <section className="mkt-panel flex flex-col">
                    {/* 6.2 选择发布平台 */}
                    <div className="mkt-section-head">
                        <div>
                            <h2>选择发布平台</h2>
                            <p className="mt-0.5 text-xs text-[var(--mkt-muted)]">
                                已选 <strong>{selectedPlatforms.length}</strong> 个平台 · 如实展示各平台接入方式，未配置官方直发权限的平台绝不伪造自动成功
                            </p>
                        </div>
                        <div className="flex items-center gap-2">
                            <button type="button" className="mkt-btn" style={{ height: 34, fontSize: 12 }} onClick={selectAllAvailablePlatforms}>
                                <CheckSquare className="size-3.5" />
                                全选可用平台
                            </button>
                            {selectedPlatforms.length > 0 ? (
                                <button type="button" className="mkt-btn mkt-btn-ghost" style={{ height: 34, fontSize: 12 }} onClick={() => setSelectedPlatforms([])}>
                                    取消全选
                                </button>
                            ) : null}
                        </div>
                    </div>

                    <div className="space-y-3.5">
                        <div>
                            <div className="mb-2 text-xs font-medium text-[var(--mkt-muted)]">国内主流内容平台</div>
                            <div className="mkt-platform-grid">{domesticPlatforms.map(renderPlatformCard)}</div>
                        </div>
                        <div>
                            <div className="mb-2 text-xs font-medium text-[var(--mkt-muted)]">海外社媒平台</div>
                            <div className="mkt-platform-grid">{globalPlatforms.map(renderPlatformCard)}</div>
                        </div>
                    </div>

                    {/* 6.3 文案编辑区域 */}
                    <div className="mt-6 border-t border-[var(--mkt-border)] pt-5">
                        <div className="flex flex-wrap items-center justify-between gap-3">
                            <MarketingPillTabs
                                id="mkt-copy-edit-mode"
                                size="sm"
                                tone="accent"
                                ariaLabel="文案编辑模式"
                                value={editMode}
                                onChange={setEditMode}
                                items={[
                                    { key: "per_platform", label: "按平台独立编辑" },
                                    { key: "unified", label: "统一批量编辑" },
                                ]}
                            />

                            <MarketingPillButton
                                variant="accent"
                                size="sm"
                                className="mkt-ai-adapt-cta"
                                loading={aiBusyPlatform === "all"}
                                disabled={aiBusyPlatform !== null || !activeAsset || selectedPlatforms.length === 0 || publicConfig?.copywritingEnabled === false}
                                title={publicConfig?.copywritingEnabled === false ? "管理后台已关闭 AI 文案生成" : "按商品真实卖点与各平台社区调性一键生成适配文案"}
                                onClick={() => void handleGenerateAICopy(selectedPlatforms, "all")}
                            >
                                <span className="mkt-ai-adapt-icon-wrap" aria-hidden="true">
                                    {aiBusyPlatform === "all" ? <MarketingAISpinner size={13} /> : <MarketingAIAdaptIcon size={16} />}
                                </span>
                                <span className="mkt-ai-adapt-label">
                                    {aiBusyPlatform === "all" ? `AI 正在适配 (${selectedPlatforms.length}平台) · ${copyElapsed.label}` : "AI 一键适配全部已选平台"}
                                </span>
                            </MarketingPillButton>
                        </div>

                        <AnimatePresence>
                            {aiBusyPlatform !== null ? (
                                <div className="mt-3.5">
                                    <MarketingAIGeneratingBanner
                                        title={
                                            streamStageMessage ||
                                            (aiBusyPlatform === "all"
                                                ? `AI 正在观看原视频并为 ${selectedPlatforms.length} 个平台并行流式撰写文案…`
                                                : `AI 正在结合视频真实画面重新生成「${platformMap.get(aiBusyPlatform)?.name || aiBusyPlatform}」专属文案…`)
                                        }
                                        elapsedSec={copyElapsed.seconds}
                                        elapsedLabel={copyElapsed.label}
                                        badges={(aiBusyPlatform === "all" ? selectedPlatforms : [aiBusyPlatform]).map((pid) => {
                                            const cap = platformMap.get(pid);
                                            if (!cap) return null;
                                            const isDone = streamCompletedPlatforms.includes(pid);
                                            return (
                                                <span key={pid} className="mkt-badge" data-tone={isDone ? "accent" : "info"}>
                                                    <PlatformBadgeIcon platform={pid} size={13} />
                                                    <span>
                                                        {cap.name}
                                                        {isDone ? " ✓" : ""}
                                                    </span>
                                                </span>
                                            );
                                        })}
                                        stages={[
                                            {
                                                label: analyzeVisuals ? "多模态视频大模型解析全片剧情、人物与视觉要素" : "读取视频作品脚本与真实商品卖点",
                                                thresholdSec: 0,
                                            },
                                            {
                                                label: "多平台并发撰写并逐个实时推流上屏",
                                                thresholdSec: 2.0,
                                            },
                                            {
                                                label: "校验字数上限、话题标签与合规守卫",
                                                thresholdSec: 4.5,
                                            },
                                        ]}
                                    />
                                </div>
                            ) : null}
                        </AnimatePresence>

                        {/* 多模态视频真实画面理解摘要（让用户直观确认 AI 看懂了视频剧情与人物！） */}
                        {visualDigestPreview?.visualSummary ? (
                            <div className="mkt-vision-digest-card mt-3">
                                <div className="flex flex-wrap items-center justify-between gap-2">
                                    <div className="flex items-center gap-1.5 font-semibold text-[var(--mkt-accent-text)]">
                                        <Eye className="size-3.5" />
                                        <span>AI 视频画面理解摘要</span>
                                        <span className="mkt-badge" data-tone="accent">
                                            {visualDigestPreview.visionMode === "full_video"
                                                ? "全视频动态+音轨理解"
                                                : "多关键帧视觉解析"}
                                        </span>
                                    </div>
                                    {visualDigestPreview.modelUsed ? (
                                        <span className="text-[11px] text-[var(--mkt-muted)]">{visualDigestPreview.modelUsed}</span>
                                    ) : null}
                                </div>
                                <p className="mt-1 m-0 text-xs text-[var(--mkt-text)]">{visualDigestPreview.visualSummary}</p>
                                {visualDigestPreview.keyElements?.length ? (
                                    <div className="mt-1.5 flex flex-wrap gap-1.5">
                                        {visualDigestPreview.keyElements.map((el) => (
                                            <span key={el} className="mkt-badge" data-tone="neutral">
                                                {el}
                                            </span>
                                        ))}
                                    </div>
                                ) : null}
                            </div>
                        ) : null}

                        {/* AI 创作信息来源透明披露 */}
                        {lastCopyMeta ? (
                            <div className="mt-2.5 rounded-lg border border-[var(--mkt-border)] bg-[var(--mkt-panel-2)] px-3 py-2 text-xs text-[var(--mkt-text-2)]">
                                <span>{lastCopyMeta.sourceNotice}</span>
                                {lastCopyMeta.modelUsed ? <span className="ml-2 text-[var(--mkt-muted)]">（模型：{lastCopyMeta.modelUsed}）</span> : null}
                            </div>
                        ) : null}

                        {editMode === "unified" ? (
                            <div className="mt-4 flex flex-col gap-3 rounded-xl border border-[var(--mkt-border)] bg-[var(--mkt-panel-2)] p-4">
                                <div>
                                    <label className="mb-1 block text-xs font-medium text-[var(--mkt-text-2)]">公共标题（自动按各平台字数上限截断，不影响无标题字段的平台）</label>
                                    <input
                                        type="text"
                                        className="mkt-input"
                                        style={{ background: "var(--mkt-panel)" }}
                                        placeholder="输入核心视频标题…"
                                        value={unifiedCopy.title}
                                        onChange={(e) => setUnifiedCopy((prev) => ({ ...prev, title: e.target.value }))}
                                    />
                                </div>
                                <div>
                                    <label className="mb-1 block text-xs font-medium text-[var(--mkt-text-2)]">公共正文描述</label>
                                    <textarea
                                        className="mkt-textarea"
                                        style={{ background: "var(--mkt-panel)" }}
                                        placeholder="输入公共发布正文…"
                                        value={unifiedCopy.description}
                                        onChange={(e) => setUnifiedCopy((prev) => ({ ...prev, description: e.target.value }))}
                                    />
                                </div>
                                <div>
                                    <label className="mb-1 block text-xs font-medium text-[var(--mkt-text-2)]">公共话题标签（空格或逗号分隔）</label>
                                    <input
                                        type="text"
                                        className="mkt-input"
                                        style={{ background: "var(--mkt-panel)" }}
                                        placeholder="例如：秋冬穿搭 显瘦神裤 OOTD"
                                        value={unifiedCopy.hashtagsText}
                                        onChange={(e) => setUnifiedCopy((prev) => ({ ...prev, hashtagsText: e.target.value }))}
                                    />
                                </div>
                                <div className="flex justify-end">
                                    <button type="button" className="mkt-btn-primary is-compact" disabled={!activeAsset} onClick={applyUnifiedCopyToSelected}>
                                        同步应用至已选未锁定平台（{selectedPlatforms.length}）
                                    </button>
                                </div>
                            </div>
                        ) : selectedPlatforms.length === 0 ? (
                            <div className="mt-4 rounded-xl border border-[var(--mkt-border)] bg-[var(--mkt-panel-2)] py-10 text-center text-xs text-[var(--mkt-muted)]">请先在上方勾选至少一个需要分发的平台</div>
                        ) : (
                            <div className="mt-4 flex flex-col gap-3.5">
                                {/* 平台独立弹簧胶囊 Tab 栏 */}
                                <MarketingPillTabs
                                    id="mkt-publish-plat-tab"
                                    size="sm"
                                    ariaLabel="当前编辑平台切换"
                                    value={activeCap?.id || selectedPlatforms[0]}
                                    onChange={setActivePlatformTab}
                                    items={selectedPlatforms
                                        .map((pid) => {
                                            const cap = platformMap.get(pid);
                                            if (!cap) return null;
                                            const hasLock = Boolean(activeAsset && contentMatrix[activeAsset.assetId]?.[pid]?.lockedFields?.length);
                                            const streamedDone = aiBusyPlatform === "all" && streamCompletedPlatforms.includes(pid);
                                            return {
                                                key: pid,
                                                label: cap.name,
                                                icon: <PlatformBadgeIcon platform={pid} size={16} />,
                                                badge: streamedDone ? <Check className="size-2.5 text-[var(--mkt-accent-text)]" /> : hasLock ? <Lock className="size-2.5" /> : undefined,
                                            };
                                        })
                                        .filter((x): x is NonNullable<typeof x> => Boolean(x))}
                                />

                                {activeCap ? (
                                    <div
                                        className={`rounded-xl border border-[var(--mkt-border)] bg-[var(--mkt-panel-2)] p-4 ${
                                            aiBusyPlatform === "all" || aiBusyPlatform === activeCap.id ? "mkt-copy-card-generating" : ""
                                        }`}
                                    >
                                        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                                            <div className="text-xs text-[var(--mkt-text-2)]">
                                                <strong>{activeCap.name}</strong>：{activeCap.browserAssistNote}
                                            </div>
                                            <button
                                                type="button"
                                                className={`mkt-btn ${aiBusyPlatform === activeCap.id ? "is-generating" : ""}`}
                                                style={{ height: 30, padding: "0 10px", fontSize: 12 }}
                                                disabled={!activeAsset || aiBusyPlatform !== null || publicConfig?.copywritingEnabled === false}
                                                onClick={() => void handleGenerateAICopy([activeCap.id], activeCap.id)}
                                            >
                                                {aiBusyPlatform === activeCap.id ? <MarketingAISpinner size={13} /> : <RefreshCw className="size-3" />}
                                                {aiBusyPlatform === activeCap.id ? `重新生成中 ${copyElapsed.label}` : "单平台重新生成"}
                                            </button>
                                        </div>

                                        <div className="flex flex-col gap-3">
                                            {/* 标题 / 短标题字段（仅在平台真实具备该字段时展示！） */}
                                            {activeCap.supportedFields.includes("title") || activeCap.supportedFields.includes("shortTitle") ? (
                                                <div>
                                                    <div className="mb-1 flex items-center justify-between text-xs">
                                                        <span className="font-medium text-[var(--mkt-text-2)]">
                                                            {activeCap.limits.titleLabel || "视频标题"}
                                                            {activeCap.limits.titleMinRunes > 0 ? `（必填 ${activeCap.limits.titleMinRunes}-${activeCap.limits.titleMaxRunes} 字）` : ""}
                                                        </span>
                                                        <div className="flex items-center gap-2">
                                                            <span className={runeLength(activeForm.title) > activeCap.limits.titleMaxRunes ? "font-semibold text-red-400" : "text-[var(--mkt-muted)]"}>
                                                                {runeLength(activeForm.title)} / {activeCap.limits.titleMaxRunes}
                                                            </span>
                                                            <button type="button" className="inline-flex items-center gap-1 text-[11px] text-[var(--mkt-muted)] hover:text-[var(--mkt-text)]" onClick={() => toggleLockField(activeCap.id, "title")}>
                                                                {activeForm.lockedFields.includes("title") ? (
                                                                    <>
                                                                        <Lock className="size-3 text-[var(--mkt-accent-text)]" /> 已锁定
                                                                    </>
                                                                ) : (
                                                                    <>
                                                                        <Unlock className="size-3" /> 锁定
                                                                    </>
                                                                )}
                                                            </button>
                                                        </div>
                                                    </div>
                                                    <input
                                                        type="text"
                                                        className="mkt-input"
                                                        style={{ background: "var(--mkt-panel)" }}
                                                        disabled={!activeAsset}
                                                        placeholder={`请输入${activeCap.name}${activeCap.limits.titleLabel || "标题"}…`}
                                                        value={activeForm.title}
                                                        onChange={(e) => {
                                                            if (!activeAsset) return;
                                                            const val = e.target.value;
                                                            updatePlatformField(activeAsset.assetId, activeCap.id, (cur) => ({ ...cur, title: val }));
                                                        }}
                                                    />
                                                </div>
                                            ) : null}

                                            {/* 正文 / 描述字段 */}
                                            {activeCap.supportedFields.includes("description") ? (
                                                <div>
                                                    <div className="mb-1 flex items-center justify-between text-xs">
                                                        <span className="font-medium text-[var(--mkt-text-2)]">
                                                            {activeCap.limits.descriptionLabel || "发布正文"}
                                                            {!activeCap.limits.allowExternalLinks ? "（禁止站外网址导流）" : ""}
                                                        </span>
                                                        <div className="flex items-center gap-2">
                                                            {activeCap.limits.useXWeightedCount ? (
                                                                <span className={computeXWeightedLength(activeForm.description) > (activeCap.limits.xStandardWeightMax || 280) ? "font-semibold text-red-400" : "text-[var(--mkt-muted)]"}>
                                                                    权重 {computeXWeightedLength(activeForm.description)} / {activeCap.limits.xStandardWeightMax || 280}
                                                                </span>
                                                            ) : (
                                                                <span className={runeLength(activeForm.description) > activeCap.limits.descriptionMaxRunes ? "font-semibold text-red-400" : "text-[var(--mkt-muted)]"}>
                                                                    {runeLength(activeForm.description)} / {activeCap.limits.descriptionMaxRunes}
                                                                </span>
                                                            )}
                                                            <button type="button" className="inline-flex items-center gap-1 text-[11px] text-[var(--mkt-muted)] hover:text-[var(--mkt-text)]" onClick={() => toggleLockField(activeCap.id, "description")}>
                                                                {activeForm.lockedFields.includes("description") ? (
                                                                    <>
                                                                        <Lock className="size-3 text-[var(--mkt-accent-text)]" /> 已锁定
                                                                    </>
                                                                ) : (
                                                                    <>
                                                                        <Unlock className="size-3" /> 锁定
                                                                    </>
                                                                )}
                                                            </button>
                                                        </div>
                                                    </div>
                                                    <textarea
                                                        className="mkt-textarea"
                                                        style={{ background: "var(--mkt-panel)" }}
                                                        disabled={!activeAsset}
                                                        placeholder={`请输入适配 ${activeCap.name} 社区风格的发布内容…`}
                                                        value={activeForm.description}
                                                        onChange={(e) => {
                                                            if (!activeAsset) return;
                                                            const val = e.target.value;
                                                            updatePlatformField(activeAsset.assetId, activeCap.id, (cur) => ({ ...cur, description: val }));
                                                        }}
                                                    />
                                                </div>
                                            ) : null}

                                            {/* 话题标签字段 */}
                                            {activeCap.supportedFields.includes("hashtags") ? (
                                                <div>
                                                    <div className="mb-1 flex items-center justify-between text-xs">
                                                        <span className="font-medium text-[var(--mkt-text-2)]">话题标签（最多 {activeCap.limits.maxHashtags} 个）</span>
                                                        <button type="button" className="inline-flex items-center gap-1 text-[11px] text-[var(--mkt-muted)] hover:text-[var(--mkt-text)]" onClick={() => toggleLockField(activeCap.id, "hashtags")}>
                                                            {activeForm.lockedFields.includes("hashtags") ? (
                                                                <>
                                                                    <Lock className="size-3 text-[var(--mkt-accent-text)]" /> 已锁定
                                                                </>
                                                            ) : (
                                                                <>
                                                                    <Unlock className="size-3" /> 锁定
                                                                </>
                                                            )}
                                                        </button>
                                                    </div>
                                                    <div className="flex flex-wrap items-center gap-1.5 rounded-lg border border-[var(--mkt-border)] bg-[var(--mkt-panel)] p-2">
                                                        {activeForm.hashtags.map((tag) => (
                                                            <span key={tag} className="mkt-badge" data-tone="accent">
                                                                #{tag.replace(/^#/, "")}
                                                                <button
                                                                    type="button"
                                                                    className="ml-1 opacity-75 hover:opacity-100"
                                                                    onClick={() => {
                                                                        if (!activeAsset) return;
                                                                        updatePlatformField(activeAsset.assetId, activeCap.id, (cur) => ({
                                                                            ...cur,
                                                                            hashtags: cur.hashtags.filter((t) => t !== tag),
                                                                        }));
                                                                    }}
                                                                >
                                                                    ×
                                                                </button>
                                                            </span>
                                                        ))}
                                                        {activeForm.hashtags.length < activeCap.limits.maxHashtags ? (
                                                            <input
                                                                type="text"
                                                                className="min-w-[140px] flex-1 bg-transparent text-xs outline-none"
                                                                disabled={!activeAsset}
                                                                placeholder="输入话题按回车添加…"
                                                                value={tagDraft}
                                                                onChange={(e) => setTagDraft(e.target.value)}
                                                                onKeyDown={(e) => {
                                                                    if ((e.key === "Enter" || e.key === ",") && activeAsset) {
                                                                        e.preventDefault();
                                                                        const clean = tagDraft.trim().replace(/^#+/, "");
                                                                        if (!clean) return;
                                                                        updatePlatformField(activeAsset.assetId, activeCap.id, (cur) => {
                                                                            if (cur.hashtags.includes(clean) || cur.hashtags.length >= activeCap.limits.maxHashtags) {
                                                                                return cur;
                                                                            }
                                                                            return { ...cur, hashtags: [...cur.hashtags, clean] };
                                                                        });
                                                                        setTagDraft("");
                                                                    }
                                                                }}
                                                            />
                                                        ) : null}
                                                    </div>
                                                </div>
                                            ) : null}

                                            {/* 平台专属字段：分区/分类、可见范围、内容声明（使用电商特色浮层下拉框，0 原生 select） */}
                                            <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-3">
                                                {activeCap.supportedFields.includes("category") && activeCap.limits.categoryOptions?.length ? (
                                                    <div>
                                                        <label className="mb-1 block text-xs text-[var(--mkt-text-2)]">分区 / 视频分类</label>
                                                        <MarketingDropdown
                                                            fullWidth
                                                            value={activeForm.category}
                                                            options={activeCap.limits.categoryOptions.map((opt) => ({
                                                                value: opt,
                                                                label: opt,
                                                                textLabel: opt,
                                                            }))}
                                                            onChange={(val) => activeAsset && updatePlatformField(activeAsset.assetId, activeCap.id, (cur) => ({ ...cur, category: val }))}
                                                            ariaLabel="选择分区或视频分类"
                                                        />
                                                    </div>
                                                ) : null}

                                                {activeCap.supportedFields.includes("visibility") && activeCap.limits.visibilityOptions?.length ? (
                                                    <div>
                                                        <label className="mb-1 block text-xs text-[var(--mkt-text-2)]">可见范围</label>
                                                        <MarketingDropdown
                                                            fullWidth
                                                            value={activeForm.visibility}
                                                            options={activeCap.limits.visibilityOptions.map((opt) => ({
                                                                value: opt,
                                                                label: opt,
                                                                textLabel: opt,
                                                            }))}
                                                            onChange={(val) => activeAsset && updatePlatformField(activeAsset.assetId, activeCap.id, (cur) => ({ ...cur, visibility: val }))}
                                                            ariaLabel="选择可见范围"
                                                        />
                                                    </div>
                                                ) : null}

                                                {activeCap.supportedFields.includes("contentDisclosure") && activeCap.limits.disclosureOptions?.length ? (
                                                    <div>
                                                        <label className="mb-1 block text-xs text-[var(--mkt-text-2)]">内容声明</label>
                                                        <MarketingDropdown
                                                            fullWidth
                                                            value={activeForm.contentDisclosure}
                                                            options={activeCap.limits.disclosureOptions.map((opt) => ({
                                                                value: opt,
                                                                label: opt,
                                                                textLabel: opt,
                                                            }))}
                                                            onChange={(val) =>
                                                                activeAsset &&
                                                                updatePlatformField(activeAsset.assetId, activeCap.id, (cur) => ({
                                                                    ...cur,
                                                                    contentDisclosure: val,
                                                                }))
                                                            }
                                                            ariaLabel="选择内容声明"
                                                        />
                                                    </div>
                                                ) : null}
                                            </div>

                                            {/* 商品挂载真实权限提示与 AI 审核提示 */}
                                            <div className="flex flex-col gap-1.5 pt-1 text-[11.5px] text-[var(--mkt-muted)]">
                                                {activeForm.recommendedPublishTime ? <div>建议发布时段（参考建议）：{activeForm.recommendedPublishTime}</div> : null}
                                                <div>商品关联说明：{activeCap.productLinkPermissionNote}</div>
                                                {activeForm.warnings?.map((w, i) => (
                                                    <div key={i} className="text-amber-400">
                                                        合规提示：{w}
                                                    </div>
                                                ))}
                                            </div>
                                        </div>
                                    </div>
                                ) : null}
                            </div>
                        )}
                    </div>

                    {/* 定时发布时间设置面板 */}
                    {showScheduleBar ? (
                        <div className="mt-4 rounded-xl border border-[var(--mkt-border)] bg-[var(--mkt-panel-2)] p-3.5 text-xs">
                            <div className="flex flex-wrap items-center justify-between gap-3">
                                <div className="flex flex-wrap items-center gap-2.5">
                                    <label className="inline-flex items-center gap-1.5 font-medium">
                                        <input type="radio" name="mkt-pub-mode" checked={publishMode === "immediate"} onChange={() => setPublishMode("immediate")} className="accent-[var(--mkt-accent)]" />
                                        立即发布
                                    </label>
                                    <label className="inline-flex items-center gap-1.5 font-medium">
                                        <input type="radio" name="mkt-pub-mode" checked={publishMode === "scheduled"} onChange={() => setPublishMode("scheduled")} className="accent-[var(--mkt-accent)]" />
                                        计划排期时间
                                    </label>
                                    {publishMode === "scheduled" ? (
                                        <>
                                            <input
                                                type="datetime-local"
                                                className="mkt-input"
                                                style={{ width: 210, height: 34, padding: "4px 10px", background: "var(--mkt-panel)" }}
                                                value={scheduledAtLocal}
                                                onChange={(e) => setScheduledAtLocal(e.target.value)}
                                            />
                                            <span className="text-[var(--mkt-muted)]">时区：{timezone}</span>
                                        </>
                                    ) : null}
                                </div>
                                <button type="button" className="text-[var(--mkt-muted)] hover:text-[var(--mkt-text)]" onClick={() => setShowScheduleBar(false)}>
                                    收起
                                </button>
                            </div>
                            {publishMode === "scheduled" ? (
                                <p className="mt-2 text-[11.5px] text-[var(--mkt-muted)]">
                                    真实排期规则：支持原生定时的平台由浏览器助手在线预填定时参数并由您确认提交平台托管；不支持网页定时的平台仅执行素材准备并在排期时间发送确认提醒，绝不把定时提醒伪装成后台自动发出。
                                </p>
                            ) : null}
                        </div>
                    ) : null}

                    {/* ==================== 6.4 底部操作区域 ==================== */}
                    <div className="mkt-action-bar">
                        <div className="flex flex-wrap items-center gap-2">
                            <button type="button" className="mkt-btn" disabled={savingDraft || !queuedAssets.length} onClick={() => void handleSaveDraft()}>
                                <Save className="size-4" />
                                {savingDraft ? "保存中…" : "保存草稿"}
                            </button>

                            {drafts.length > 0 ? (
                                <MarketingDropdown
                                    placement="top"
                                    prefixIcon={<FileDown className="size-3.5" />}
                                    placeholder={`读取草稿（${drafts.length}）`}
                                    value=""
                                    options={drafts.map((d) => ({
                                        value: d.id,
                                        label: d.name,
                                        textLabel: d.name,
                                        description: `${d.assetIds.length} 支视频 · ${d.selectedPlatforms.length} 个平台`,
                                    }))}
                                    onChange={(val) => {
                                        const found = drafts.find((d) => d.id === val);
                                        if (found) void handleLoadDraft(found);
                                    }}
                                    ariaLabel="读取已保存草稿"
                                />
                            ) : null}

                            <button
                                type="button"
                                className={`mkt-btn ${aiBusyPlatform === "all" ? "is-generating" : ""}`}
                                disabled={aiBusyPlatform !== null || !activeAsset || selectedPlatforms.length === 0 || publicConfig?.copywritingEnabled === false}
                                onClick={() => void handleGenerateAICopy(selectedPlatforms, "all")}
                            >
                                {aiBusyPlatform === "all" ? <MarketingAISpinner size={14} /> : <Sparkles className="size-4" />}
                                {aiBusyPlatform === "all" ? `AI 生成中 ${copyElapsed.label}` : "AI生成全部平台文案"}
                            </button>

                            <button type="button" className="mkt-btn" onClick={() => setShowScheduleBar((v) => !v)}>
                                <CalendarClock className="size-4" />
                                {publishMode === "scheduled" && scheduledAtLocal ? "已设定时" : "设置发布时间"}
                            </button>

                            <button
                                type="button"
                                className="mkt-btn"
                                disabled={!activeAsset}
                                title="一键导出包含视频链接、3:4与16:9双比例封面及全部已选平台文案标签的素材包清单（适合存档及 TikTok 等半自动平台）"
                                onClick={handleExportMaterialPackage}
                            >
                                <Download className="size-4" />
                                导出素材包
                            </button>
                        </div>

                        <button type="button" className="mkt-btn-primary" disabled={!queuedAssets.length || selectedPlatforms.length === 0} onClick={handlePreSubmitCheck}>
                            <Send className="size-4" />
                            {queuedAssets.length > 1 ? `开始分发（${queuedAssets.length}支视频 · ${preparedConfirmItems.length}个子任务）` : `开始分发（${selectedPlatforms.length}个平台）`}
                        </button>
                    </div>
                </section>
            </div>

            <AssetPickerModal
                open={pickerOpen}
                onClose={() => setPickerOpen(false)}
                initialSelectedIds={queuedAssets.map((a) => a.assetId)}
                onConfirm={(chosen) => {
                    setQueuedAssets(chosen);
                    if (chosen[0]) {
                        selectActiveVideo(chosen[0]);
                    }
                }}
            />

            <PublishConfirmModal
                open={confirmOpen}
                submitting={submittingTask}
                items={preparedConfirmItems}
                publishMode={publishMode}
                scheduledAtLocal={scheduledAtLocal}
                timezone={timezone}
                extensionSnapshot={extensionSnapshot}
                onClose={() => setConfirmOpen(false)}
                onConfirm={() => void handleConfirmCreateTask()}
            />

            <MarketingCoverLightbox
                open={coverLightboxOpen}
                coverUrl={activeCoverUrl}
                ratio={coverRatioTab}
                title={coverOverlayText || activeForm.coverTitle || activeAsset?.title}
                modelUsed={lastCoverModelUsed}
                subjectMatchSummary={coverMatchSummary}
                candidates={activeCoverCandidates}
                initialSafeZone={showSafeZone}
                onClose={() => setCoverLightboxOpen(false)}
                onSelectCandidate={(cand) => {
                    setCoverRatioTab(cand.ratio);
                    applyCoverToCurrentAsset(cand.coverResourceId || "", cand.coverUrl, cand.coverTitle, undefined, {
                        targetRatio: cand.ratio,
                    });
                }}
            />
        </div>
    );
}
