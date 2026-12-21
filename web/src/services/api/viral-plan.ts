import { http } from "./request";
import type { VideoReplicationProject, VideoReplicationSourceShot } from "./video-replication";

export type ViralVoiceBinding = { audioResourceId: string; imageResourceIds: string[]; role: string; default: boolean };
export type ViralStudioChoices = { template?: string; skill?: string; creative?: string; hook?: string; style?: string };
export type ViralStudioAssetSelection = { id: string; imageId?: string; audioId?: string; imageTask?: string; audioTask?: string; imageFailed?: boolean; audioFailed?: boolean; imagePending?: boolean; audioPending?: boolean; audioPreviewOnly?: boolean };
export type ViralWebResearch = { status: "found" | "empty" | "unavailable"; queries?: string[]; sources?: { title: string; url: string; publishTime: string; site?: string; summary?: string }[] };
export type ViralProductEntryPace = "" | "auto" | "early" | "mid" | "late";
export type ViralAttractionDirection =
    "auto" | "male_power" | "female_drama" | "flirty_twist" | "suspense_mystery" | "comedy_contrast" | "family_emotion" | "time_travel_brain" | "extreme_challenge" | "healing_tearjerker" | "workplace_comeback" | "urban_emotion";
export type ViralOpeningIntensity = "natural" | "strong" | "high_conflict";
export type ViralProductEntryMode = "auto" | "early" | "mid" | "late";
export type ViralMarketingIntensity = "weak" | "balanced" | "strong";
export type ViralProductState = "NOT_PRESENT" | "VISIBLE" | "IN_USE" | "RESULT";
export type ViralGenerationStatus = "SETTINGS_READY" | "GENERATING_OPENINGS" | "OPENINGS_READY" | "OPENING_SELECTED" | "GENERATING_SCRIPT" | "REVIEWING_SCRIPT" | "REPAIRING_SCRIPT" | "SCRIPT_READY" | "SCRIPT_CONFIRMED" | "FAILED";

export type ViralStoryCreativeSettings = {
    attractionDirection?: ViralAttractionDirection;
    openingIntensity?: ViralOpeningIntensity;
    productEntryMode?: ViralProductEntryMode;
    marketingIntensity?: ViralMarketingIntensity;
    customRequirement?: string;
};

export type ViralOpeningCandidate = {
    id: string;
    title: string;
    category: string;
    hookType: string;
    firstFrame: string;
    action: string;
    dialogue: string;
    speaker: string;
    durationSeconds: number;
    suspense: string;
    storyDirection: string;
    productEntry: string;
    productEntryTiming: "early" | "middle" | "late";
    payoff: string;
    characters: string[];
    recommendationReason: string;
    score: number;
    scoreBreakdown?: number[];
    isCustom?: boolean;
    edited?: boolean;
};

export type ViralOpeningHistoryBatch = {
    version: number;
    createdAt: string;
    creativeSettings: ViralStoryCreativeSettings;
    candidates: ViralOpeningCandidate[];
    recommendedId: string;
};

export type ViralStoryDialogue = {
    speaker: string;
    line: string;
};

export type ViralStorySegment = {
    startSec: number;
    endSec: number;
    phase: string;
    action: string;
    dialogues?: ViralStoryDialogue[];
    productState: ViralProductState;
};

export type ViralStoryReviewIssue = {
    segment: string;
    segmentIdx: number;
    type: string;
    severity: "error" | "suggestion";
    reason: string;
    suggestion: string;
};

export type ViralStoryReviewResult = {
    passed: boolean;
    autoRepairCount: number;
    totalScore?: number;
    summary?: string;
    issues: ViralStoryReviewIssue[];
};

export type ViralStudioTimingPlan = {
    trendInsights?: string;
    golden3sStrategy?: string;
    productEntryWindow?: string;
    productEntryReason?: string;
};
export type ViralStudioStory = {
    decision?: { total: number; idea: { approach: string; hook: string; arc: string }; lessons: string[] | null; final: { scores: number[]; reason: string } };
    id: string;
    title: string;
    opening: string;
    plot: string;
    timingPlan?: ViralStudioTimingPlan;
    productEntryPace?: ViralProductEntryPace;
    storyRevision?: string;
    seconds: number;
    choices: ViralStudioChoices;
    supplement: string;
    platform?: string;
    language: string;
    displayOnly: boolean;
    generateAudio: boolean;
    confirmedAnswers?: Record<string, string>;
    confirmedInsight?: ViralInsight;
    webSearch: boolean;
    webResearch?: ViralWebResearch;
    format?: string;
    dramaStyle?: string;
    selectedOpening?: ViralOpeningCandidate;
    creativeSettings?: ViralStoryCreativeSettings;
    segments?: ViralStorySegment[];
    review?: ViralStoryReviewResult;
    assets: { id: string; kind: "character" | "scene"; name: string; description: string; prompt: string; voiceOnly?: boolean; voiceText?: string; voicePrompt?: string; voiceGender?: "female" | "male" }[];
};
export type ViralCreativeBrief = {
    version: 1;
    genre: string;
    era: string;
    world: string;
    medium: "live-action" | "animation-2d" | "animation-3d" | "stop-motion" | "mixed" | "unknown";
    visualStyle: string;
    artDirection: string;
    characters: string;
    performance: string;
    sound: string;
    preserve: string[];
    adapt: string[];
    uncertainty: string[];
    conflicts: string[];
    evidence?: { video: number; start: number; end: number; observation: string; confidence: "high" | "medium" | "low" }[];
};
/** 商品理解。usageSteps / proofPlan 每条以【可见】【用户】【推测】开头标明来源；unknowns 是拍摄前需要确认的信息。 */
export type ViralInsight = {
    name: string;
    category: string;
    identity: string;
    problem: string;
    features: string[];
    sellingPoints: string[];
    usageSteps: string[];
    proofPlan: string[];
    audience: string[];
    scenarios: string[];
    unknowns: string[];
};
/** 脚本自述的商品交代方式：哪一镜说明是什么、怎么用、卖点如何证明。 */
export type ViralProductClarity = { identity: string; usage: string; proof: string };
export type ViralSubtitleStyle = "auto" | "clean" | "editorial" | "bold";
export type ViralSubtitleFont = "auto" | "sans" | "serif";
export type ViralBGMMode = "" | "off" | "auto" | "scifi" | "upbeat" | "drama" | "custom";
export type ViralDirectorPlan = { tone: string; pacing: string; hookFirstFrame: string; hookBy3s: string; hookProductLink: string; hookPayoff: string; propPolicy: string; openingStyle?: string; editStyle?: string };
export type ViralTextFont = "sans-black" | "sans-bold" | "sans-light" | "serif-black" | "serif-bold" | "serif-light";
export type ViralOverlayPosition = "top" | "center" | "upper-left" | "upper-right";
/** 按产品调性生成的字体与排版方案，后期叠加字幕与花字时使用。 */
export type ViralTextDesign = { font: ViralTextFont; primary: string; accent: string; layout: string; reason: string };
export type ViralPlanOptions = {
    webSearch?: boolean;
    studioFlow?: boolean;
    studioChoices?: ViralStudioChoices;
    studioStoryId?: string;
    studioAssets?: ViralStudioAssetSelection[];
    productEntryPace?: ViralProductEntryPace;
    storyRevision?: string;
    creativeSettings?: ViralStoryCreativeSettings;
    creativeBrief?: ViralCreativeBrief;
    conflictResolution?: string;
    referenceDelivery?: "video" | "frames";
    referenceFrameIds?: string[];
    mode?: "direct" | "studio";
    autoMatch?: boolean;
    platform?: string;
    stage: "recognize" | "story" | "script";
    confirmed?: boolean;
    /** 业务场景：电商带货 / 同城到店 / 品牌广告 / 剧情短片 / 上门服务 / 教育培训。 */
    scene: string;
    /** 剧本创作选的创作功能（后端 viraldirector.Formats 的 ID），空为自由创作。 */
    format?: string;
    /** 短剧带货的剧情风格，与视频画面质感独立。 */
    dramaStyle?: string;
    language: string;
    contentType?: string;
    filmingMethod?: string;
    videoStyle?: string;
    displayOnly: boolean;
    subtitles?: boolean;
    subtitleStyle?: ViralSubtitleStyle;
    subtitleFont?: ViralSubtitleFont;
    /** 花字与 UI 元素：开场标题、卖点标签、结尾引导在后期按字体排版方案叠加。 */
    textOverlays?: boolean;
    bgmMode?: ViralBGMMode;
    bgmResourceId?: string;
    bgmFileName?: string;
    aiDisclaimer?: boolean;
    supplement: string;
    /** 用户对识别时待确认问题（insight.unknowns）的回答，键为问题原文，写脚本时按已确认事实使用。 */
    answers?: Record<string, string>;
    deepThinking: boolean;
    /** 每批生成的候选脚本条数（1–3）。 */
    count: number;
    /** 用户改过的逐图画面描述，键为素材 resourceId。 */
    descriptions?: Record<string, string>;
    /** 用户确认后的商品洞察；未改过时为空，后端用识别结果。 */
    insight?: ViralInsight | null;
    bindings: ViralVoiceBinding[];
};
export type ViralMaterialAnalysis = { resourceId: string; name: string; description: string };
export type ViralReferenceScript = { overview: string; sceneLighting: string; alignment: string; forbidden: string; shots: VideoReplicationSourceShot[] };
export type ViralShotProductionMode = "ai_original" | "reference_driven" | "real_clip_bg_replace";
export type ProductPartFact = {
    name: string;
    location?: string;
    function?: string;
    certainty: "confirmed" | "inferred" | "unknown";
    source?: string;
    visibleOn?: string;
};
export type ProductOperationFact = {
    name: string;
    targetPart?: string;
    preState?: string;
    productPosture?: string;
    contactPoint?: string;
    motionDirection?: string;
    steps?: string;
    feedback?: string;
    endState?: string;
    certainty: "confirmed" | "inferred" | "unknown";
    source?: string;
};
export type ReferenceOperationClip = {
    id: string;
    videoIndex: number;
    startSec: number;
    endSec: number;
    operationName: string;
    targetPart?: string;
    actionSequence?: string;
    productState?: string;
    motionTrajectory?: string;
    functionalFeedback?: string;
    precisionLevel?: string;
    qualityScore?: number;
    reusable: boolean;
    rawEnvironment?: string;
    foregroundBox?: { x: number; y: number; w: number; h: number };
};
export type ProductFactProfile = {
    version: number;
    productSummary?: string;
    dimensionsScale?: string;
    materials?: string[];
    parts?: ProductPartFact[];
    confirmedOps?: ProductOperationFact[];
    inferredUsage?: string[];
    unknowns?: string[];
    physicalRules?: string[];
    excludedRawEnvs?: string[];
    referenceOpClips?: ReferenceOperationClip[];
};
export type ViralShotOperationSpec = {
    preState?: string;
    productPosture?: string;
    targetPart?: string;
    contactPoint?: string;
    motionDirection?: string;
    executionSteps?: string;
    observableFeedback?: string;
    endState?: string;
};
export type ViralScriptShot = {
    start: number;
    end: number;
    visual: string;
    camera: string;
    voiceover: string;
    sound: string;
    evidence?: string;
    framing?: string;
    delivery?: string;
    performance?: string;
    transition?: string;
    overlay?: string;
    overlayPosition?: ViralOverlayPosition | "";
    productionMode?: ViralShotProductionMode;
    sceneName?: string;
    refImages?: number[];
    refClipId?: string;
    operationSpec?: ViralShotOperationSpec;
};
export type ViralReferenceNeed = { id: string; kind: "person" | "prop" | "scene"; name: string; description: string; shotStarts: number[] };
export type ViralScript = {
    id: string;
    title: string;
    hook: string;
    overview: string[];
    sceneLighting: string[];
    alignment: string[];
    shots: ViralScriptShot[];
    forbidden: string[];
    referenceNeeds?: ViralReferenceNeed[];
    director?: ViralDirectorPlan;
    textDesign?: ViralTextDesign;
    narrative?: { role: string; shot: number; action: string }[];
    productClarity?: ViralProductClarity;
    extendedSeconds?: number;
    segmentSeconds?: number[];
};
export type ViralScriptInputs = {
    productFacts?: ProductFactProfile;
    webResearch?: ViralWebResearch;
    studioStoryId?: string;
    studioAssets?: ViralStudioAssetSelection[];
    mediaDigest?: string;
    creativeBrief?: ViralCreativeBrief;
    conflictResolution?: string;
    modelFamily?: string;
    format?: string;
    dramaStyle?: string;
    productName?: string;
    scene?: string;
    platform?: string;
    mode?: "direct" | "studio";
    modelKey?: string;
    logicalModelId?: string;
    channelId?: string;
    ratio: string;
    resolution: string;
    generateAudio: boolean;
    displayOnly?: boolean;
    subtitles?: boolean;
    subtitleStyle?: ViralSubtitleStyle;
    subtitleFont?: ViralSubtitleFont;
    textOverlays?: boolean;
    bgmMode?: ViralBGMMode;
    bgmResourceId?: string;
    bgmFileName?: string;
    aiDisclaimer?: boolean;
    directorVersion?: string;
    directorSkillIds?: string[];
    language?: string;
    segmentMaxSeconds?: number;
    segmentSeconds?: number[];
    voiceResourceIds: string[];
    voiceBindings: ViralVoiceBinding[] | null;
};
export type ViralScriptBatch = { id: string; index: number; seconds: number; createdAt: string; scripts: ViralScript[]; error?: string; inputs?: ViralScriptInputs };
export type ViralPlanAnalysis = {
    studioStory?: ViralStudioStory;
    creativeSettings?: ViralStoryCreativeSettings;
    openingCandidates?: ViralOpeningCandidate[];
    recommendedOpeningId?: string;
    selectedOpeningId?: string;
    selectedOpeningSnapshot?: ViralOpeningCandidate;
    openingHistory?: ViralOpeningHistoryBatch[];
    openingVersion?: number;
    scriptVersion?: number;
    storyVersions?: ViralStudioStory[];
    scriptSegments?: ViralStorySegment[];
    scriptReview?: ViralStoryReviewResult;
    generationStatus?: ViralGenerationStatus;
    lastFailedAction?: string;
    creativeBrief?: ViralCreativeBrief;
    suggestedConflictResolution?: string;
    modelFamily?: string;
    modelKey?: string;
    logicalModelId?: string;
    channelId?: string;
    format?: string;
    dramaStyle?: string;
    productName?: string;
    studioChoices?: ViralStudioChoices;
    sourceResourceIds: string[];
    sourceTrimStartMs: number;
    sourceTrimEndMs: number;
    subjectHint: string;
    materials: ViralMaterialAnalysis[];
    insight?: ViralInsight;
    productFacts?: ProductFactProfile;
    reference?: ViralReferenceScript;
    voiceProfiles?: Record<string, string>;
    batches?: ViralScriptBatch[];
    scriptReady: boolean;
};
export type ViralGenerateInput = {
    idempotencyKey: string;
    autoFit?: boolean;
    referenceLayout?: string;
    scriptId: string;
    title?: string;
    segments: Array<{ seconds: number; prompt: string }>;
    voiceResourceIds: string[];
    referenceIds?: string[];
    allowMissingReferences?: boolean;
    model: string;
    logicalModelId?: string;
    channelId?: string;
    modelLabel?: string;
    ratio: string;
    resolution: string;
    shotSeconds: number[];
    generateAudio: boolean;
    maxReferenceImages: number;
    maxReferenceAudios: number;
    estimatedCredits: number;
    bgmMode?: ViralBGMMode;
    bgmResourceId?: string;
    bgmFileName?: string;
    aiDisclaimer?: boolean;
    subtitles?: boolean;
    subtitleStyle?: ViralSubtitleStyle;
    subtitleFont?: ViralSubtitleFont;
    textOverlays?: boolean;
};

export type ViralPrepareInput = Omit<ViralGenerateInput, "idempotencyKey">;
export type ViralPreparedVideo = {
    segments: Array<{ seconds: number; prompt: string; start: number; end: number }>;
    autoFit: boolean;
    actualDuration: number;
    estimatedCredits: number;
    adjustments: string[];
    tailFrameContinuation?: boolean;
    ratio?: string;
    resolution?: string;
    generateAudio?: boolean;
    maxReferenceImages?: number;
    maxReferenceAudios?: number;
    referenceLayout?: string;
    referenceCounts?: { images: number; audios: number; videos: number; tail: number };
    referenceMapping?: Record<string, string>;
    executionMode?: "reference_to_video" | "image_to_video" | "text_to_video" | string;
    audioDelivery?: "native" | "tts_voiceover" | "mute" | string;
    usesFfmpegCompose?: boolean;
    stitchReason?: string;
    droppedVoiceCount?: number;
    droppedVideoCount?: number;
};

export type VideoStitchClipInput = {
    resourceId: string;
    startMs?: number;
    durationMs?: number;
    volume?: number;
};

export type VideoStitchInput = {
    clips: VideoStitchClipInput[];
    ratio?: string;
    resolution?: string;
    transition?: "cut" | "fade";
    title?: string;
};

/** 拼接 2–40 段已完成视频（支持不同模型产出的视频），统一规格后经 FFmpeg 合成。 */
export function stitchVideos(input: VideoStitchInput) {
    return http.post<{ id: string; status: string }>("/video-replication/stitch", input);
}

/** Uses the generation validator without creating a task or invoking a model. */
export function prepareViralVideo(id: string, input: ViralPrepareInput, signal?: AbortSignal) {
    return http.post<ViralPreparedVideo>(`/video-replication/projects/${encodeURIComponent(id)}/viral-prepare`, viralGeneratePayload(input), { signal });
}

export function saveViralReference(id: string, reference: ViralReferenceScript) {
    return http.put<VideoReplicationProject>(`/video-replication/projects/${encodeURIComponent(id)}/viral-reference`, reference);
}
export type ViralStoryText = Pick<ViralStudioStory, "title" | "opening" | "plot">;

export type ViralOpeningGenerateInput = {
    creativeSettings?: ViralStoryCreativeSettings;
    targetSeconds?: number;
    refresh?: boolean;
};
export type ViralOpeningRewriteInput = {
    creativeSettings?: ViralStoryCreativeSettings;
    targetSeconds?: number;
    reason?: string;
};
export type ViralOpeningCustomInput = {
    creativeSettings?: ViralStoryCreativeSettings;
    targetSeconds?: number;
    prompt: string;
    title?: string;
    action?: string;
    dialogue?: string;
    speaker?: string;
};
export type ViralOpeningEditInput = {
    title: string;
    firstFrame?: string;
    action: string;
    dialogue: string;
    speaker?: string;
    characters?: string[];
    suspense?: string;
    storyDirection: string;
    productEntry?: string;
    payoff?: string;
};
export type ViralOpeningHistoryView = {
    openingVersion: number;
    creativeSettings: ViralStoryCreativeSettings;
    candidates: ViralOpeningCandidate[];
    recommendedOpeningId: string;
    selectedOpeningId: string;
    history: ViralOpeningHistoryBatch[];
};
export type ViralStoryGenerateInput = {
    openingId?: string;
    creativeSettings?: ViralStoryCreativeSettings;
    targetSeconds?: number;
    webSearch?: boolean;
};
export type ViralStoryOptimizeAction = "strengthen_conflict" | "add_twist" | "boost_payoff" | "increase_tension" | "reduce_ad_feel" | "enhance_product_demo" | "polish_dialogue" | "rewrite_keep_opening" | "custom";
export type ViralStoryOptimizeInput = {
    action: ViralStoryOptimizeAction;
    instruction?: string;
    creativeSettings?: ViralStoryCreativeSettings;
};
export type ViralStoryRepairInput = {
    segmentIndices?: number[];
    instruction?: string;
};

export function generateViralOpenings(id: string, input: ViralOpeningGenerateInput, signal?: AbortSignal) {
    return http.post<VideoReplicationProject>(`/video-replication/projects/${encodeURIComponent(id)}/viral-openings/generate`, input, { signal, timeout: 120_000 });
}

export function rewriteViralOpeningCandidate(id: string, openingId: string, input: ViralOpeningRewriteInput, signal?: AbortSignal) {
    return http.post<VideoReplicationProject>(`/video-replication/projects/${encodeURIComponent(id)}/viral-openings/${encodeURIComponent(openingId)}/rewrite`, input, { signal, timeout: 95_000 });
}

export function createCustomViralOpening(id: string, input: ViralOpeningCustomInput, signal?: AbortSignal) {
    return http.post<VideoReplicationProject>(`/video-replication/projects/${encodeURIComponent(id)}/viral-openings/custom`, input, { signal, timeout: 95_000 });
}

export function updateViralOpeningCandidate(id: string, openingId: string, input: ViralOpeningEditInput) {
    return http.put<VideoReplicationProject>(`/video-replication/projects/${encodeURIComponent(id)}/viral-openings/${encodeURIComponent(openingId)}`, input);
}

export function selectViralOpening(id: string, openingId: string, version?: number) {
    return http.post<VideoReplicationProject>(`/video-replication/projects/${encodeURIComponent(id)}/viral-openings/select`, { openingId, version });
}

export function getViralOpeningHistory(id: string) {
    return http.get<ViralOpeningHistoryView>(`/video-replication/projects/${encodeURIComponent(id)}/viral-openings/history`);
}

export function generateViralStoryFromOpening(id: string, input: ViralStoryGenerateInput, signal?: AbortSignal) {
    return http.post<VideoReplicationProject>(`/video-replication/projects/${encodeURIComponent(id)}/viral-stories/generate`, input, { signal, timeout: 240_000 });
}

export function optimizeViralStory(id: string, input: ViralStoryOptimizeInput, signal?: AbortSignal) {
    return http.post<VideoReplicationProject>(`/video-replication/projects/${encodeURIComponent(id)}/viral-stories/optimize`, input, { signal, timeout: 240_000 });
}

export function reviewViralStory(id: string, signal?: AbortSignal) {
    return http.post<VideoReplicationProject>(`/video-replication/projects/${encodeURIComponent(id)}/viral-stories/review`, {}, { signal, timeout: 120_000 });
}

export function repairViralStorySegments(id: string, input: ViralStoryRepairInput, signal?: AbortSignal) {
    return http.post<VideoReplicationProject>(`/video-replication/projects/${encodeURIComponent(id)}/viral-stories/repair`, input, { signal, timeout: 180_000 });
}

export function confirmViralStory(id: string, storyId: string) {
    return http.post<VideoReplicationProject>(`/video-replication/projects/${encodeURIComponent(id)}/viral-stories/${encodeURIComponent(storyId)}/confirm`, {});
}

export function saveViralStory(id: string, story: ViralStudioStory, text: ViralStoryText) {
    const { title, opening, plot } = story;
    return http.put<VideoReplicationProject>(`/video-replication/projects/${encodeURIComponent(id)}/viral-stories/${encodeURIComponent(story.id)}`, { original: { title, opening, plot }, text });
}

export function saveViralScript(id: string, script: ViralScript) {
    return http.put<VideoReplicationProject>(`/video-replication/projects/${encodeURIComponent(id)}/viral-scripts/${encodeURIComponent(script.id)}`, script);
}
export function deleteViralScriptBatch(id: string, batchId: string) {
    return http.delete<VideoReplicationProject>(`/video-replication/projects/${encodeURIComponent(id)}/viral-batches/${encodeURIComponent(batchId)}`);
}

export async function fetchDouyinBGMPreviewBlob(style: "scifi" | "upbeat" | "drama"): Promise<Blob> {
    const res = await http.raw<Blob>({
        url: "/video-replication/bgm-preview",
        method: "get",
        params: { style },
        responseType: "blob",
        timeout: 30_000,
    });
    return res.data;
}

export function readViralReferenceImages(id: string, scriptId: string, referenceIds: string[], signal?: AbortSignal) {
    return http.post<Record<string, string>>(`/video-replication/projects/${encodeURIComponent(id)}/viral-scripts/${encodeURIComponent(scriptId)}/reference-context`, { referenceIds }, { signal, timeout: 155_000 });
}
/** 按选中的脚本提交生成：返回新建的生成项目（进度、成片在右侧作品区展示）。 */
export function generateViralVideo(id: string, input: ViralGenerateInput) {
    return http.post<VideoReplicationProject>(`/video-replication/projects/${encodeURIComponent(id)}/viral-generate`, viralGeneratePayload(input));
}

function viralGeneratePayload(input: ViralPrepareInput & { idempotencyKey?: string }) {
    // 工作区由来源项目继承；页面状态不能透传到严格解码的生成接口。
    return {
        idempotencyKey: input.idempotencyKey,
        autoFit: input.autoFit,
        referenceLayout: input.referenceLayout,
        scriptId: input.scriptId,
        title: input.title,
        segments: input.segments.map(({ seconds, prompt }) => ({ seconds, prompt })),
        voiceResourceIds: input.voiceResourceIds,
        referenceIds: input.referenceIds,
        allowMissingReferences: input.allowMissingReferences,
        model: input.model,
        logicalModelId: input.logicalModelId,
        channelId: input.channelId,
        modelLabel: input.modelLabel,
        ratio: input.ratio,
        resolution: input.resolution,
        shotSeconds: input.shotSeconds,
        generateAudio: input.generateAudio,
        maxReferenceImages: input.maxReferenceImages,
        maxReferenceAudios: input.maxReferenceAudios,
        estimatedCredits: input.estimatedCredits,
    };
}
