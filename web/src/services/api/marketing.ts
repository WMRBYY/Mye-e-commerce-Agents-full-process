import { captureUserSession } from "@/lib/user-scope";
import { workspaceApiPath } from "@/lib/workspace-routes";
import { apiBaseURL, compactApiParams, http } from "@/services/api/request";

export type MarketingPlatformId = "douyin" | "xiaohongshu" | "kuaishou" | "wechat_channels" | "bilibili" | "youtube" | "tiktok" | "instagram" | "x" | string;

export type PublishItemStatus = "DRAFT" | "PENDING" | "SCHEDULED" | "WAITING_DEVICE" | "WAITING_LOGIN" | "PREPARING" | "UPLOADING" | "FILLING" | "WAITING_CONFIRM" | "SUBMITTED" | "PROCESSING" | "PUBLISHED" | "FAILED" | "CANCELLED" | "UNKNOWN";

export type PublishAggregateStatus = "DRAFT" | "SCHEDULED" | "PENDING" | "IN_PROGRESS" | "WAITING_CONFIRM" | "ALL_PUBLISHED" | "PARTIAL_SUCCESS" | "ALL_FAILED" | "CANCELLED";

export type MarketingAccountStatus = "authorized" | "linked" | "not_logged_in" | "token_expired" | "device_offline" | "needs_reconfirm" | "unsupported";

export type MarketingProductInfo = {
    name: string;
    category?: string;
    sellingPoints?: string[];
    material?: string;
    targetAudience?: string;
    imageResourceIds?: string[];
};

export type MarketingScriptInfo = {
    summary?: string;
    hook?: string;
    dialogue?: string;
    shots?: string[];
};

export type MarketingVideoAsset = {
    assetId: string;
    resourceId: string;
    coverResourceId?: string;
    sourceType: string;
    sourceLabel: string;
    sourceId: string;
    ownerId: string;
    workspaceId: string;
    videoUrl: string;
    coverUrl: string;
    duration: number;
    durationMs: number;
    width: number;
    height: number;
    fileSize: number;
    mimeType: string;
    createdAt: string;
    title: string;
    prompt?: string;
    productInfo: MarketingProductInfo;
    script: MarketingScriptInfo;
    status: string;
};

export type MarketingPlatformLimits = {
    titleMinRunes: number;
    titleMaxRunes: number;
    titleLabel: string;
    descriptionMinRunes: number;
    descriptionMaxRunes: number;
    descriptionLabel: string;
    maxHashtags: number;
    maxSingleTagRunes?: number;
    maxTagsTotalChars?: number;
    allowExternalLinks: boolean;
    forbidAngleBrackets?: boolean;
    useXWeightedCount?: boolean;
    xStandardWeightMax?: number;
    maxVideoSizeMB: number;
    maxDurationSeconds: number;
    acceptedMimeTypes: string[];
    categoryOptions?: string[];
    visibilityOptions?: string[];
    disclosureOptions?: string[];
};

export type MarketingPlatformCapabilities = {
    id: MarketingPlatformId;
    name: string;
    region: "domestic" | "global";
    priorityTier: number;
    accessBadge: string;
    primaryExecutionMode: "official_api" | "browser_assisted" | "export_package";
    supportsOfficialApi: boolean;
    officialApiConfigured: boolean;
    officialApiStatusNote: string;
    requiredOfficialScopes: string[];
    supportsBrowserAssist: boolean;
    browserAssistNote: string;
    requiresManualConfirm: boolean;
    manualConfirmReason: string;
    supportsCustomCover: boolean;
    coverRatios: string[];
    supportsScheduledPublish: boolean;
    scheduleModeNote: string;
    scheduleMinLeadMinutes: number;
    scheduleMaxDays: number;
    supportsAutoLinkBackfill: boolean;
    supportsMetricsSync: boolean;
    supportsProductLink: boolean;
    productLinkPermissionNote: string;
    creatorUploadUrl: string;
    creatorManageUrl: string;
    loginUrl: string;
    supportedFields: string[];
    limits: MarketingPlatformLimits;
};

export type MarketingAccountView = {
    id: string;
    userId: string;
    workspaceId: string;
    platform: MarketingPlatformId;
    platformName: string;
    accountIdentifier: string;
    nickname: string;
    avatar: string;
    connectionType: "official_oauth" | "browser_assisted";
    status: MarketingAccountStatus;
    effectiveStatus: MarketingAccountStatus;
    statusReason?: string;
    deviceId?: string;
    deviceName?: string;
    deviceOnline: boolean;
    supportedPublishModes: string[];
    loginUrl: string;
    creatorUploadUrl: string;
    tokenExpiresAt?: string;
    lastCheckedAt?: string;
    createdAt: string;
    updatedAt: string;
};

export type MarketingDeviceView = {
    id: string;
    deviceName: string;
    browserType: string;
    extensionVersion: string;
    tokenPrefix: string;
    status: "connected" | "offline" | "revoked" | "version_incompatible";
    versionCompatible: boolean;
    lastSeenAt?: string;
    createdAt: string;
    revokedAt?: string;
};

export type MarketingDevicePairingTicket = {
    pairingId: string;
    pairingCode: string;
    pairingHint: string;
    workspaceId: string;
    expiresAt: string;
    expiresInSeconds: number;
    minExtensionVersion: string;
};

export type MarketingExistingPlatformCopy = {
    title?: string;
    description?: string;
    hashtags?: string[];
    coverTitle?: string;
    lockedFields?: string[];
};

export type MarketingCopywritingRequest = {
    assetId: string;
    platforms: string[];
    productName?: string;
    sellingPoints?: string[];
    material?: string;
    targetAudience?: string;
    tone?: string;
    language?: string;
    userNotes?: string;
    analyzeVisuals?: boolean;
    frameDataUrl?: string;
    existingContent?: Record<string, MarketingExistingPlatformCopy>;
};

export type MarketingPlatformGeneratedCopy = {
    platform: MarketingPlatformId;
    platformName: string;
    title: string;
    description: string;
    hashtags: string[];
    coverTitle: string;
    coverPrompt: string;
    recommendedPublishTime: string;
    recommendedTimeNote: string;
    contentDisclosure: string;
    warnings: string[];
    preservedLocks?: string[];
};

export type MarketingCopywritingResponse = {
    assetId: string;
    evidenceSources: string[];
    visionAnalyzed: boolean;
    visionMode?: string;
    visualSummary?: string;
    keyElements?: string[];
    sourceNotice: string;
    modelUsed: string;
    items: MarketingPlatformGeneratedCopy[];
};

export type MarketingCopyStreamVisionPayload = {
    visionMode: string;
    visualSummary: string;
    keyElements?: string[];
    contentCategory?: string;
    modelUsed?: string;
};

export type MarketingCopyStreamItemPayload = {
    item: MarketingPlatformGeneratedCopy;
    completed: number;
    total: number;
    modelUsed?: string;
};

export type MarketingCoverRequest = {
    assetId: string;
    mode: "existing" | "upload" | "frame" | "ai_suggest" | "ai_generate";
    coverResourceId?: string;
    frameDataUrl?: string;
    timestampSec?: number;
    platform?: string;
    ratio?: "3:4" | "16:9" | "9:16" | "4:3" | "1:1" | string;
    titleHint?: string;
    stylePrompt?: string;
    productName?: string;
    sellingPoints?: string[];
    material?: string;
    targetAudience?: string;
    tone?: string;
    coverStyle?: string;
};

export type MarketingCoverResponse = {
    mode: string;
    coverResourceId?: string;
    coverUrl: string;
    coverTitle?: string;
    coverSubTag?: string;
    coverPrompt?: string;
    subjectMatchSummary?: string;
    visualSummary?: string;
    ratio?: string;
    modelUsed?: string;
};

export type MarketingContentInput = {
    assetId: string;
    platform: string;
    title: string;
    description: string;
    hashtags: string[];
    coverAssetId?: string;
    coverUrl?: string;
    platformOptions?: Record<string, unknown>;
    lockedFields?: string[];
};

export type MarketingDraftSaveRequest = {
    campaignId?: string;
    name: string;
    assetIds: string[];
    selectedPlatforms: string[];
    accountMap: Record<string, string>;
    unifiedCopy?: Record<string, unknown>;
    publishMode?: "immediate" | "scheduled";
    scheduledAt?: string;
    timezone?: string;
    contents: MarketingContentInput[];
};

export type MarketingContentView = {
    id: string;
    campaignId: string;
    assetId: string;
    platform: string;
    title: string;
    description: string;
    hashtags: string[];
    coverAssetId?: string;
    coverUrl?: string;
    platformOptions: Record<string, unknown>;
    lockedFields: string[];
    contentVersion: number;
    updatedAt: string;
};

export type MarketingDraftView = {
    id: string;
    name: string;
    status: string;
    assetIds: string[];
    selectedPlatforms: string[];
    accountMap: Record<string, string>;
    unifiedCopy: Record<string, unknown>;
    publishMode: "immediate" | "scheduled";
    scheduledAt?: string;
    timezone: string;
    contents: MarketingContentView[];
    createdAt: string;
    updatedAt: string;
};

export type CreateMarketingTaskItemInput = {
    assetId: string;
    platform: string;
    accountId?: string;
    deviceId?: string;
    title: string;
    description: string;
    hashtags: string[];
    coverResourceId?: string;
    coverUrl?: string;
    platformOptions?: Record<string, unknown>;
    scheduledAt?: string;
};

export type CreateMarketingPublishTaskRequest = {
    campaignId?: string;
    title?: string;
    idempotencyKey: string;
    publishMode: "immediate" | "scheduled";
    scheduledAt?: string;
    timezone?: string;
    userConfirmed: boolean;
    items: CreateMarketingTaskItemInput[];
};

export type PublishContentSnapshot = {
    assetId: string;
    assetTitle: string;
    videoResourceId: string;
    coverResourceId?: string;
    coverUrl?: string;
    platform: string;
    platformName: string;
    accountId?: string;
    accountNickname?: string;
    accountIdentifier?: string;
    title: string;
    description: string;
    hashtags: string[];
    platformOptions?: Record<string, unknown>;
    scheduledAt?: string;
    timezone: string;
};

export type PublishLogEntry = {
    id: string;
    taskId: string;
    taskItemId?: string;
    platform?: string;
    actorType: string;
    action: string;
    fromStatus?: string;
    toStatus?: string;
    message: string;
    createdAt: string;
};

export type PublishTaskItemView = {
    id: string;
    taskId: string;
    userId: string;
    workspaceId: string;
    assetId: string;
    assetTitle: string;
    sourceType: string;
    sourceId: string;
    videoResourceId: string;
    coverResourceId?: string;
    platform: MarketingPlatformId;
    platformName: string;
    accountId?: string;
    accountNickname?: string;
    accountAvatar?: string;
    deviceId?: string;
    executionMode: string;
    requiresConfirmation: boolean;
    contentVersion: number;
    status: PublishItemStatus;
    stageDetail?: string;
    progress: number;
    externalPostId?: string;
    publishedUrl?: string;
    errorCode?: string;
    errorMessage?: string;
    attemptCount: number;
    idempotencyKey: string;
    videoUrl: string;
    coverUrl: string;
    creatorUploadUrl: string;
    creatorManageUrl: string;
    snapshot: PublishContentSnapshot;
    scheduledAt?: string;
    startedAt?: string;
    submittedAt?: string;
    finishedAt?: string;
    createdAt: string;
    updatedAt: string;
};

export type PublishTaskView = {
    id: string;
    campaignId?: string;
    userId: string;
    workspaceId: string;
    title: string;
    status: PublishAggregateStatus;
    publishMode: "immediate" | "scheduled";
    scheduledAt?: string;
    timezone: string;
    coverUrl: string;
    assetTitles: string[];
    totalItems: number;
    publishedCount: number;
    waitingConfirmCount: number;
    failedCount: number;
    inProgressCount: number;
    aggregateLabel: string;
    estimatedCreditCost: number;
    items: PublishTaskItemView[];
    logs?: PublishLogEntry[];
    createdAt: string;
    updatedAt: string;
    finishedAt?: string;
};

export type MarketingCalendarEntry = {
    taskId: string;
    taskItemId: string;
    title: string;
    assetId: string;
    assetTitle: string;
    coverUrl: string;
    platform: MarketingPlatformId;
    platformName: string;
    accountNickname?: string;
    status: PublishItemStatus;
    calendarState: "pending" | "waiting_confirm" | "platform_scheduled" | "published" | "failed";
    calendarStateLabel: string;
    scheduleNature: "official_auto" | "browser_pre_scheduled" | "preparation_reminder" | "immediate";
    scheduleRequirement: string;
    displayTime: string;
    localDate: string;
    localTime: string;
    publishedUrl?: string;
    requiresDeviceOnline: boolean;
    requiresConfirmation: boolean;
    scheduledAt?: string;
};

export type MarketingCalendarResponse = {
    timezone: string;
    start: string;
    end: string;
    entries: MarketingCalendarEntry[];
};

export type PublishMetricRecord = {
    id: string;
    taskId?: string;
    taskItemId?: string;
    assetId?: string;
    assetTitle?: string;
    sourceType: "official_api" | "creator_assist" | "report_import" | "manual_entry" | string;
    videoSource?: string;
    productName?: string;
    platform: MarketingPlatformId;
    accountId?: string;
    externalPostId?: string;
    publishedUrl?: string;
    publishedAt?: string;
    metricDate: string;
    views: number | null;
    likes: number | null;
    comments: number | null;
    favorites: number | null;
    shares: number | null;
    followerDelta: number | null;
    collectedAt: string;
};

export type MarketingDimensionSummary = {
    key: string;
    label: string;
    recordCount: number;
    totalViews: number | null;
    totalLikes: number | null;
    totalComments: number | null;
    totalFavorites: number | null;
    totalShares: number | null;
    followerDelta: number | null;
};

export type MarketingAnalyticsOverview = {
    hasRealData: boolean;
    rangeStart: string;
    rangeEnd: string;
    totalRecords: number;
    totalViews: number | null;
    totalLikes: number | null;
    totalComments: number | null;
    totalFavorites: number | null;
    totalShares: number | null;
    totalFollowerDelta: number | null;
    byPlatform: MarketingDimensionSummary[];
    byVideo: MarketingDimensionSummary[];
    byProduct: MarketingDimensionSummary[];
    byCreationSource: MarketingDimensionSummary[];
    byPublishTime: MarketingDimensionSummary[];
    records: PublishMetricRecord[];
    emptyStateGuide: string;
};

export type RecordMarketingMetricInput = {
    taskItemId?: string;
    assetId?: string;
    assetTitle?: string;
    videoSource?: string;
    productName?: string;
    coverUrl?: string;
    platform: string;
    accountId?: string;
    externalPostId?: string;
    publishedUrl?: string;
    publishedAt?: string;
    metricDate?: string;
    sourceType: "official_api" | "creator_assist" | "report_import" | "manual_entry";
    views: number | null;
    likes: number | null;
    comments: number | null;
    favorites: number | null;
    shares: number | null;
    followerDelta: number | null;
};

export type MarketingAIReviewAction = "performance_review" | "next_suggestions" | "replan_from_top" | "same_product_plan";

export type MarketingAIReviewResponse = {
    action: MarketingAIReviewAction;
    summary: string;
    highlights: string[];
    recommendations: string[];
    nextVideoBrief?: string;
    basedOnRecords: number;
    modelUsed: string;
};

export async function listMarketingAssets(params?: { sourceType?: string; q?: string; ids?: string[]; pageSize?: number }) {
    const data = await http.get<{ assets: MarketingVideoAsset[] }>("/marketing/assets", {
        params: compactApiParams({
            sourceType: params?.sourceType,
            q: params?.q,
            ids: params?.ids?.length ? params.ids.join(",") : undefined,
            pageSize: params?.pageSize,
        }),
    });
    return data.assets || [];
}

export async function listMarketingPlatforms() {
    const data = await http.get<{ platforms: MarketingPlatformCapabilities[] }>("/marketing/platforms");
    return data.platforms || [];
}

export async function listMarketingAccounts() {
    const data = await http.get<{ accounts: MarketingAccountView[] }>("/marketing/accounts");
    return data.accounts || [];
}

export type MarketingConnectAccountResult = { requiresRedirect: true; authorizationUrl: string; state: string; platform: string } | { requiresRedirect?: false; account: MarketingAccountView };

export function connectMarketingAccount(input: { platform: string; connectionType: "browser_assisted" | "official_oauth"; accountIdentifier?: string; nickname?: string; avatar?: string; deviceId?: string; verifiedLoggedIn?: boolean }) {
    return http.post<MarketingConnectAccountResult>("/marketing/accounts/connect", input);
}

export async function reportMarketingAccountCheck(
    accountId: string,
    input: {
        loggedIn: boolean;
        actualNickname?: string;
        actualId?: string;
        avatar?: string;
        reason?: string;
    },
) {
    const data = await http.post<{ account: MarketingAccountView }>(`/marketing/accounts/${encodeURIComponent(accountId)}/check`, input);
    return data.account;
}

export function deleteMarketingAccount(accountId: string) {
    return http.delete<{ deleted: boolean }>(`/marketing/accounts/${encodeURIComponent(accountId)}`);
}

export function createMarketingDevicePairing() {
    return http.post<MarketingDevicePairingTicket>("/marketing/devices/pair");
}

export async function listMarketingDevices() {
    const data = await http.get<{ devices: MarketingDeviceView[] }>("/marketing/devices");
    return data.devices || [];
}

export function revokeMarketingDevice(deviceId: string) {
    return http.delete<{ revoked: boolean }>(`/marketing/devices/${encodeURIComponent(deviceId)}`);
}

export function generateMarketingCopywriting(input: MarketingCopywritingRequest) {
    return http.post<MarketingCopywritingResponse>("/marketing/copywriting", input, { timeout: 120_000 });
}

export async function streamMarketingCopywriting(
    input: MarketingCopywritingRequest,
    callbacks?: {
        onStage?: (payload: { stage: string; message: string; total?: number }) => void;
        onVisionReady?: (payload: MarketingCopyStreamVisionPayload) => void;
        onPlatformItem?: (payload: MarketingCopyStreamItemPayload) => void;
    },
    signal?: AbortSignal,
): Promise<MarketingCopywritingResponse> {
    const base = String(apiBaseURL || "/api").replace(/\/+$/, "");
    const scopedPath = workspaceApiPath("/marketing/copywriting/stream", undefined, "post");
    const url = `${base}${scopedPath}`;

    const headers: Record<string, string> = {
        "Content-Type": "application/json",
        Accept: "text/event-stream",
    };
    try {
        const snapshot = captureUserSession(false);
        if (snapshot?.userId) {
            headers["X-Canvas-Expected-User"] = snapshot.userId;
        }
    } catch {
        // ignore in isolated test environments without active session snapshot
    }

    let emittedAnyPlatform = false;
    try {
        const res = await fetch(url, {
            method: "POST",
            credentials: "include",
            headers,
            body: JSON.stringify(input),
            signal,
        });

        const contentType = res.headers.get("content-type") || "";
        if (!res.ok || !res.body || !contentType.includes("text/event-stream")) {
            if (!res.ok) {
                const errJson = (await res.json().catch(() => null)) as { msg?: string; error?: string } | null;
                if (errJson?.msg || errJson?.error) {
                    throw new Error(errJson.msg || errJson.error);
                }
            }
            return generateMarketingCopywriting(input);
        }

        const reader = res.body.getReader();
        const decoder = new TextDecoder("utf-8");
        let buffer = "";
        let finalResponse: MarketingCopywritingResponse | null = null;
        const collectedItems: MarketingPlatformGeneratedCopy[] = [];

        const processBlock = (rawBlock: string) => {
            const lines = rawBlock.split(/\r?\n/);
            let eventName = "message";
            const dataLines: string[] = [];
            for (const line of lines) {
                if (line.startsWith("event:")) {
                    eventName = line.slice(6).trim();
                } else if (line.startsWith("data:")) {
                    dataLines.push(line.slice(5).trim());
                }
            }
            if (!dataLines.length) return;
            const rawData = dataLines.join("\n");
            const parsed = JSON.parse(rawData);
            if (eventName === "stage") {
                callbacks?.onStage?.(parsed);
            } else if (eventName === "vision_ready") {
                callbacks?.onVisionReady?.(parsed);
            } else if (eventName === "platform_item") {
                emittedAnyPlatform = true;
                if (parsed?.item) {
                    collectedItems.push(parsed.item);
                }
                callbacks?.onPlatformItem?.(parsed);
            } else if (eventName === "done") {
                finalResponse = parsed as MarketingCopywritingResponse;
            } else if (eventName === "error") {
                throw new Error(parsed?.error || "AI 流式文案生成失败");
            }
        };

        while (true) {
            const { value, done } = await reader.read();
            if (done) break;
            buffer += decoder.decode(value, { stream: true });
            let sepIdx = buffer.indexOf("\n\n");
            while (sepIdx !== -1) {
                const block = buffer.slice(0, sepIdx).trim();
                buffer = buffer.slice(sepIdx + 2);
                if (block) {
                    processBlock(block);
                }
                sepIdx = buffer.indexOf("\n\n");
            }
        }
        if (buffer.trim()) {
            processBlock(buffer.trim());
        }

        if (finalResponse) {
            return finalResponse;
        }
        if (collectedItems.length > 0) {
            return {
                assetId: input.assetId,
                evidenceSources: [],
                visionAnalyzed: Boolean(input.analyzeVisuals),
                sourceNotice: "已按平台流式生成适配文案。",
                modelUsed: "",
                items: collectedItems,
            };
        }
        return generateMarketingCopywriting(input);
    } catch (err) {
        if (signal?.aborted) throw err;
        if (emittedAnyPlatform || (err instanceof Error && err.message && !/network|fetch|stream/i.test(err.message))) {
            throw err;
        }
        return generateMarketingCopywriting(input);
    }
}

export function prepareMarketingCover(input: MarketingCoverRequest) {
    return http.post<MarketingCoverResponse>("/marketing/covers", input, { timeout: 140_000 });
}

export async function saveMarketingDraft(input: MarketingDraftSaveRequest) {
    const data = await http.post<{ draft: MarketingDraftView }>("/marketing/drafts", input);
    return data.draft;
}

export async function listMarketingDrafts() {
    const data = await http.get<{ drafts: MarketingDraftView[] }>("/marketing/drafts");
    return data.drafts || [];
}

export function deleteMarketingDraft(draftId: string) {
    return http.delete<{ deleted: boolean }>(`/marketing/drafts/${encodeURIComponent(draftId)}`);
}

export async function createMarketingPublishTask(input: CreateMarketingPublishTaskRequest) {
    const data = await http.post<{ task: PublishTaskView }>("/marketing/tasks", input);
    return data.task;
}

export async function listMarketingPublishTasks(params?: { status?: string; platform?: string; accountId?: string; q?: string; startDate?: string; endDate?: string; pageSize?: number }) {
    const data = await http.get<{ tasks: PublishTaskView[] }>("/marketing/tasks", {
        params: compactApiParams({
            status: params?.status,
            platform: params?.platform,
            accountId: params?.accountId,
            q: params?.q,
            startDate: params?.startDate,
            endDate: params?.endDate,
            pageSize: params?.pageSize,
        }),
    });
    return data.tasks || [];
}

export async function getMarketingPublishTask(taskId: string) {
    const data = await http.get<{ task: PublishTaskView }>(`/marketing/tasks/${encodeURIComponent(taskId)}`);
    return data.task;
}

export async function cancelMarketingPublishTask(taskId: string) {
    const data = await http.post<{ task: PublishTaskView }>(`/marketing/tasks/${encodeURIComponent(taskId)}/cancel`);
    return data.task;
}

export async function retryMarketingTaskItem(itemId: string, confirmedNotPublishedOnPlatform = false) {
    const data = await http.post<{ item: PublishTaskItemView }>(`/marketing/task-items/${encodeURIComponent(itemId)}/retry`, {
        confirmedNotPublishedOnPlatform,
    });
    return data.item;
}

export async function verifyMarketingTaskItem(
    itemId: string,
    input: {
        outcome: "published" | "failed" | "cancelled";
        publishedUrl?: string;
        externalPostId?: string;
        note?: string;
    },
) {
    const data = await http.post<{ item: PublishTaskItemView }>(`/marketing/task-items/${encodeURIComponent(itemId)}/verify`, input);
    return data.item;
}

export function getMarketingCalendar(params: { start?: string; end?: string; timezone?: string }) {
    return http.get<MarketingCalendarResponse>("/marketing/calendar", {
        params: compactApiParams(params),
    });
}

export function getMarketingAnalytics(params: { rangeDays?: number; startDate?: string; endDate?: string; platform?: string }) {
    return http.get<MarketingAnalyticsOverview>("/marketing/analytics", {
        params: compactApiParams(params),
    });
}

export type ParsedMarketingWorkLink = {
    recognized: boolean;
    platform: MarketingPlatformId;
    platformName: string;
    publishedUrl: string;
    externalPostId?: string;
    title?: string;
    author?: string;
    productName?: string;
    coverUrl?: string;
    publishedAt?: string;
    views: number | null;
    likes: number | null;
    comments: number | null;
    favorites: number | null;
    shares: number | null;
    matchedTaskItemId?: string;
    matchedAssetId?: string;
    videoSource?: string;
    source: "public_parser" | "workspace_match" | "fallback";
    needsCreatorSync: boolean;
    notice?: string;
};

export function parseMarketingWorkLink(input: { url: string; platform?: string }) {
    return http.post<ParsedMarketingWorkLink>("/marketing/analytics/parse-link", input, { timeout: 25_000 });
}

export function recordMarketingMetricsBatch(metrics: RecordMarketingMetricInput[]) {
    return http.post<{ saved: number; metrics: PublishMetricRecord[] }>("/marketing/analytics/metrics", { metrics });
}

export function deleteMarketingMetric(metricId: string) {
    return http.delete<{ deleted: boolean }>(`/marketing/analytics/metrics/${encodeURIComponent(metricId)}`);
}

export function generateMarketingAIReview(input: { action: MarketingAIReviewAction; rangeDays: number; startDate?: string; endDate?: string; platform?: string; productName?: string }) {
    return http.post<MarketingAIReviewResponse>("/marketing/analytics/ai-review", input, { timeout: 90_000 });
}

// ---------- 数据大屏（内容与粉丝监控看板）类型与接口 ----------

export type FollowerHistoryDayInput = {
    day: string;
    total?: number | null;
    net?: number | null;
    gain?: number | null;
    loss?: number | null;
};

export type RecordMarketingFollowerInput = {
    platform: string;
    accountId?: string;
    snapshotDay?: string;
    totalFollowers?: number | null;
    todayNet?: number | null;
    dailyGain?: number | null;
    dailyLoss?: number | null;
    source?: string;
    history?: FollowerHistoryDayInput[];
};

export type DashboardSystemHealth = {
    serverReady: boolean;
    storageReady: boolean;
    devicesTotal: number;
    devicesOnline: number;
    accountsTotal: number;
    accountsHealthy: number;
    accountsWarning: number;
    accountsCheckedDay: boolean;
    accountStatusLabel: string;
    accountStatusLevel: "ok" | "warn" | "bad";
};

export type DashboardPlatformSeg = {
    platform: string;
    platformName: string;
    value: number;
    sharePct: number;
    threeDayGain?: number | null;
};

export type DashboardDailyViewBar = {
    day: string;
    state: "ok" | "before_publish" | "missing_data";
    totalViews: number | null;
    segments: DashboardPlatformSeg[];
};

export type DashboardCumPoint = {
    hours: number;
    views: number;
};

export type DashboardEpisodePlatformItem = {
    taskItemId: string;
    platform: string;
    platformName: string;
    status: string;
    statusLabel: string;
    stateTone: "on" | "todo" | "bad" | "wait";
    publishedUrl?: string;
    views: number | null;
    likes: number | null;
    comments: number | null;
    favorites: number | null;
    shares: number | null;
    interactions: number | null;
    stageDetail?: string;
};

export type DashboardThreeDayDelta = {
    mode: "uncollected" | "first_day" | "delta";
    viewDelta?: number | null;
    interDelta?: number | null;
    rateDeltaPt?: number | null;
    sampledDays: number;
};

export type DashboardPreviousComparison = {
    prevTaskId: string;
    prevTitle: string;
    prevShortName: string;
    benchmarkLabel: string;
    benchmarkViews: number;
    currentRatioPct?: number | null;
};

export type DashboardEpisodeCard = {
    taskId: string;
    sequenceNumber: number;
    title: string;
    subtitle?: string;
    shortName: string;
    coverUrl?: string;
    eyebrow: string;
    status: string;
    statusSummary: string;
    anchorTime: string;
    scheduledAt?: string;
    publishedAt?: string;
    publishedPlatformCount: number;
    totalPlatformCount: number;
    hasCollectedViews: boolean;
    totalViews: number | null;
    totalLikes?: number | null;
    totalComments?: number | null;
    totalFavorites?: number | null;
    totalShares?: number | null;
    totalInteractions: number | null;
    interactionRatePct: number | null;
    latestCollectedAt?: string;
    threeDayDelta: DashboardThreeDayDelta;
    platformComposition: DashboardPlatformSeg[];
    last3DaysBars: DashboardDailyViewBar[];
    cumulativeCurve: DashboardCumPoint[];
    prevCumulativeCurve?: DashboardCumPoint[];
    previousComparison?: DashboardPreviousComparison | null;
    platforms: DashboardEpisodePlatformItem[];
};

export type DashboardFollowerDayPoint = {
    day: string;
    releaseMarker?: string;
    totalFollowers: number | null;
    netDelta: number | null;
    byPlatform: Record<string, number>;
    netByPlatform: Record<string, number>;
};

export type DashboardFollowersPanel = {
    totalFollowers: number | null;
    todayNet: number | null;
    weekNet: number | null;
    monthNet: number | null;
    enabledPlatformCount: number;
    recordedPlatformCount: number;
    composition: DashboardPlatformSeg[];
    days30: DashboardFollowerDayPoint[];
    missingHistoryPlatforms: string[];
    historyCaption: string;
};

export type DashboardRuleInsight = {
    kind: string;
    tag: string;
    tone: "green" | "blue" | "purple";
    text: string;
};

export type DashboardSparkPoint = {
    day: string;
    total: number;
};

export type DashboardCardWorkRef = {
    taskId?: string;
    shortName: string;
    title: string;
    status?: string;
    statusLabel?: string;
    views: number | null;
    interactionRatePct?: number | null;
    publishedUrl?: string;
};

export type DashboardPlatformCard = {
    platform: string;
    platformName: string;
    fanUnit: string;
    accountNickname?: string;
    accountStatus?: string;
    totalFollowers: number | null;
    todayNet: number | null;
    weekNet: number | null;
    sparkline: DashboardSparkPoint[];
    currentWork?: DashboardCardWorkRef | null;
    previousWork?: DashboardCardWorkRef | null;
};

export type DashboardFeedEvent = {
    id: string;
    timestamp: string;
    localTime: string;
    taskShort?: string;
    platform?: string;
    platformName?: string;
    actionLabel: string;
    resultLabel: string;
};

export type DashboardSummaryStrip = {
    publishedTasks7d: number;
    totalViews7d: number | null;
    totalInter7d: number | null;
    netFollowers7d: number | null;
};

export type MarketingDashboardOverview = {
    timezone: string;
    serverTime: string;
    health: DashboardSystemHealth;
    heroEpisodes: DashboardEpisodeCard[];
    defaultHeroIdx: number;
    followers: DashboardFollowersPanel;
    insights: DashboardRuleInsight[];
    platformCards: DashboardPlatformCard[];
    summaryStrip: DashboardSummaryStrip;
    recentFeed: DashboardFeedEvent[];
};

export type MarketingWorkRefreshItem = {
    platform: string;
    externalPostId?: string;
    publishedUrl: string;
    title?: string;
    coverUrl?: string;
    coverUpdated: boolean;
    likes?: number | null;
    comments?: number | null;
    favorites?: number | null;
    shares?: number | null;
    views?: number | null;
    collectedAt?: string;
    status: "ok" | "skipped" | "failed";
    reason?: string;
};

export type MarketingWorkRefreshResult = {
    refreshedCount: number;
    coversUpdated: number;
    items: MarketingWorkRefreshItem[];
};

export function refreshMarketingDashboardWorks() {
    return http.post<MarketingWorkRefreshResult>("/marketing/dashboard/refresh-works", {});
}

export function getMarketingDashboardOverview(tz?: string) {
    return http.get<MarketingDashboardOverview>("/marketing/dashboard", {
        params: compactApiParams({ tz }),
    });
}

export function recordMarketingFollowerSnapshots(snapshots: RecordMarketingFollowerInput[]) {
    return http.post<{ saved: number }>("/marketing/followers", { snapshots });
}

// ---------- 管理后台：营销工作台配置、文本 API 与封面图片大模型设置 ----------

export type MarketingModelSource = "channel_model" | "custom_api";

export type MarketingModelRef = {
    logicalModelId?: string;
    channelModelId?: string;
    channelId?: string;
    modelKey?: string;
};

export type MarketingCustomAPIConfig = {
    protocol?: string;
    baseUrl?: string;
    apiKey?: string;
    hasApiKey?: boolean;
    maskedApiKey?: string;
    clearApiKey?: boolean;
    secretKey?: string;
    hasSecretKey?: boolean;
    maskedSecret?: string;
    clearSecretKey?: boolean;
    model?: string;
    visionModel?: string;
    supportsVision?: boolean;
};

export type MarketingTextStageSetting = {
    source: MarketingModelSource;
    model: MarketingModelRef;
    fallback: MarketingModelRef;
    thinkingLevel?: string;
    visionModel: MarketingModelRef;
    visionFallback: MarketingModelRef;
    customApi: MarketingCustomAPIConfig;
    systemPromptAppend?: string;
};

export type MarketingCoverStageSetting = {
    source: MarketingModelSource;
    model: MarketingModelRef;
    fallback: MarketingModelRef;
    customApi: MarketingCustomAPIConfig;
    quality?: string;
    resolution?: string;
    useReferenceImage: boolean;
    stylePrompt?: string;
};

export type MarketingWorkbenchSetting = {
    version: number;
    enabled: boolean;
    copywritingEnabled: boolean;
    coverGenerationEnabled: boolean;
    disabledPlatforms?: string[];
    text: MarketingTextStageSetting;
    cover: MarketingCoverStageSetting;
    defaultsApplied?: boolean;
    updatedAt?: string;
    updatedBy?: string;
};

export type MarketingWorkbenchReadiness = {
    workbenchEnabled: boolean;
    textReady: boolean;
    textSource: MarketingModelSource | string;
    textEffectiveModel?: string;
    textDetail: string;
    visionReady: boolean;
    visionEffectiveModel?: string;
    visionDetail: string;
    coverImageReady: boolean;
    coverSource: MarketingModelSource | string;
    coverEffectiveModel?: string;
    coverDetail: string;
    ffmpegReady: boolean;
};

export type MarketingAdminStats = {
    totalTasks: number;
    totalTaskItems: number;
    publishedItems: number;
    failedItems: number;
    connectedAccounts: number;
    activeDevices: number;
};

export type MarketingWorkbenchAdminStatus = {
    setting: MarketingWorkbenchSetting;
    readiness: MarketingWorkbenchReadiness;
    platforms: MarketingPlatformCapabilities[];
    stats: MarketingAdminStats;
};

export type MarketingWorkbenchTestRequest = {
    target: "text" | "vision" | "cover";
    setting?: MarketingWorkbenchSetting;
};

export type MarketingWorkbenchTestResult = {
    target: string;
    ok: boolean;
    durationMs: number;
    modelUsed: string;
    detail: string;
};

export type MarketingWorkbenchPublicConfig = {
    enabled: boolean;
    copywritingEnabled: boolean;
    coverGenerationEnabled: boolean;
    textReady: boolean;
    visionReady: boolean;
    coverImageReady: boolean;
};

export function getMarketingPublicConfig() {
    return http.get<MarketingWorkbenchPublicConfig>("/marketing/config");
}

export type MarketingExtensionReleaseInfo = {
    latestVersion: string;
    minVersion: string;
    releaseDate: string;
    highlights: string[];
    packageFileName: string;
    packageSizeBytes: number;
    packageSha256: string;
    downloadUrl: string;
    authedDownloadUrl: string;
    forceUpdate: boolean;
};

export function getMarketingExtensionLatest() {
    return http.get<MarketingExtensionReleaseInfo>("/marketing/extension/latest");
}

export function getAdminMarketingWorkbenchStatus() {
    return http.get<MarketingWorkbenchAdminStatus>("/admin/marketing-workbench");
}

export function updateAdminMarketingWorkbenchSetting(setting: MarketingWorkbenchSetting) {
    return http.put<MarketingWorkbenchAdminStatus>("/admin/marketing-workbench", setting);
}

export function testAdminMarketingWorkbenchModel(payload: MarketingWorkbenchTestRequest) {
    return http.post<MarketingWorkbenchTestResult>("/admin/marketing-workbench/test", payload);
}

/** 计算与后端一致的 X (Twitter) 字符权重（CJK 权重=2，URL 固定=23，普通 ASCII=1）。 */
export function computeXWeightedLength(text: string): number {
    if (!text) return 0;
    const urlPattern = /https?:\/\/\S+/gi;
    const urls = text.match(urlPattern) || [];
    const stripped = text.replace(urlPattern, "");
    let weight = urls.length * 23;
    for (const ch of stripped) {
        const cp = ch.codePointAt(0) || 0;
        if (
            (cp >= 0x1100 && cp <= 0x115f) ||
            (cp >= 0x2e80 && cp <= 0xa4cf) ||
            (cp >= 0xac00 && cp <= 0xd7a3) ||
            (cp >= 0xf900 && cp <= 0xfaff) ||
            (cp >= 0xfe10 && cp <= 0xfe6f) ||
            (cp >= 0xff00 && cp <= 0xff60) ||
            (cp >= 0xffe0 && cp <= 0xffe6) ||
            cp >= 0x1f000
        ) {
            weight += 2;
        } else {
            weight += 1;
        }
    }
    return weight;
}

export function runeLength(value: string): number {
    return Array.from(value || "").length;
}
