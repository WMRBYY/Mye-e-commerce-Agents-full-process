import type { MarketingDeviceView } from "@/services/api/marketing";
import { apiBaseURL } from "@/services/api/request";

export const MARKETING_EXTENSION_MIN_VERSION = "0.1.0";
export const MARKETING_EXTENSION_RECOMMENDED_VERSION = "0.3.1";
export const BRIDGE_CHANNEL_TAG = "MEIYE_MARKETING_BRIDGE_V1";

/**
 * 第十部分 10.1 要求的六种浏览器助手真实连接状态：
 * - not_installed: 未安装
 * - installed_unpaired: 已安装未关联
 * - connected: 已连接
 * - offline: 已离线（服务端已有历史关联设备，但当前浏览器未响应或设备已离线）
 * - incompatible_version: 版本不兼容
 * - auth_expired: 授权已过期（本地保存了设备凭证但已被撤销或服务端校验失效）
 */
export type MarketingExtensionConnectionState =
    | "not_installed"
    | "installed_unpaired"
    | "connected"
    | "offline"
    | "incompatible_version"
    | "auth_expired";

export type ExtensionPongPayload = {
    installed: boolean;
    extensionVersion: string;
    capabilities?: string[];
    paired: boolean;
    deviceId?: string;
    deviceName?: string;
    accountLabel?: string;
    workspaceId?: string;
    apiOrigin?: string;
    authExpired?: boolean;
    activeTaskCount?: number;
    updateInfo?: {
        latestVersion?: string;
        hasUpdate?: boolean;
        releaseDate?: string;
        highlights?: string[];
        downloadUrl?: string;
        packageFileName?: string;
        pendingReloadVersion?: string;
    } | null;
};

export type ExtensionDetectedSnapshot = {
    state: MarketingExtensionConnectionState;
    label: string;
    detail: string;
    pong: ExtensionPongPayload | null;
    matchedDevice: MarketingDeviceView | null;
};

type BridgeEnvelope = {
    channel: typeof BRIDGE_CHANNEL_TAG;
    direction: "page_to_ext" | "ext_to_page";
    requestId: string;
    type: string;
    payload?: Record<string, unknown>;
};

function parseSemver(version: string): [number, number, number] {
    const clean = (version || "").trim().replace(/^v/i, "").split("-")[0];
    const parts = clean.split(".").map((n) => Number.parseInt(n, 10) || 0);
    return [parts[0] || 0, parts[1] || 0, parts[2] || 0];
}

export function isExtensionVersionCompatible(version: string, minVersion = MARKETING_EXTENSION_MIN_VERSION): boolean {
    const cur = parseSemver(version);
    const min = parseSemver(minVersion);
    for (let i = 0; i < 3; i += 1) {
        if (cur[i] > min[i]) return true;
        if (cur[i] < min[i]) return false;
    }
    return true;
}

export function resolveBackendOriginForExtension(): string {
    if (typeof window === "undefined") return "";
    const base = String(apiBaseURL || "/api").trim();
    if (/^https?:\/\//i.test(base)) {
        try {
            return new URL(base).origin;
        } catch {
            return window.location.origin;
        }
    }
    return window.location.origin;
}

function sendBridgeRequest<T>(type: string, payload: Record<string, unknown> = {}, timeoutMs = 1200): Promise<T | null> {
    if (typeof window === "undefined") return Promise.resolve(null);
    const requestId = `mbr_${Date.now()}_${Math.random().toString(36).slice(2, 9)}`;

    return new Promise<T | null>((resolve) => {
        let settled = false;
        const finish = (result: T | null) => {
            if (settled) return;
            settled = true;
            window.removeEventListener("message", onMessage);
            window.clearTimeout(timer);
            resolve(result);
        };

        const onMessage = (event: MessageEvent) => {
            if (event.source !== window || event.origin !== window.location.origin) return;
            const data = event.data as Partial<BridgeEnvelope> | undefined;
            if (!data || data.channel !== BRIDGE_CHANNEL_TAG || data.direction !== "ext_to_page") return;
            if (data.requestId !== requestId) return;
            finish((data.payload ?? null) as T | null);
        };

        const timer = window.setTimeout(() => finish(null), timeoutMs);
        window.addEventListener("message", onMessage);

        const message: BridgeEnvelope = {
            channel: BRIDGE_CHANNEL_TAG,
            direction: "page_to_ext",
            requestId,
            type,
            payload,
        };
        window.postMessage(message, window.location.origin);
    });
}

export async function pingMarketingExtension(timeoutMs = 950): Promise<ExtensionPongPayload | null> {
    return sendBridgeRequest<ExtensionPongPayload>("MEIYE_EXT_PING", {}, timeoutMs);
}

export async function evaluateExtensionConnection(backendDevices: MarketingDeviceView[]): Promise<ExtensionDetectedSnapshot> {
    const pong = await pingMarketingExtension();
    const activeBackendDevices = backendDevices.filter((d) => !d.revokedAt && d.status !== "revoked");

    if (!pong || !pong.installed) {
        if (activeBackendDevices.length > 0) {
            const latest = activeBackendDevices[0];
            return {
                state: "offline",
                label: "已离线",
                detail: `当前工作空间曾关联设备「${latest.deviceName}」，但当前浏览器未检测到运行中的 MeiyeAI 营销助手。`,
                pong: null,
                matchedDevice: latest,
            };
        }
        return {
            state: "not_installed",
            label: "未安装",
            detail: "当前浏览器尚未安装或启用 MeiyeAI 营销助手（Manifest V3 扩展）。",
            pong: null,
            matchedDevice: null,
        };
    }

    if (!isExtensionVersionCompatible(pong.extensionVersion)) {
        return {
            state: "incompatible_version",
            label: "版本不兼容",
            detail: `当前插件版本 v${pong.extensionVersion || "未知"} 低于最低要求 v${MARKETING_EXTENSION_MIN_VERSION}，请更新插件。`,
            pong,
            matchedDevice: null,
        };
    }

    if (pong.authExpired) {
        return {
            state: "auth_expired",
            label: "授权已过期",
            detail: "浏览器助手持有的设备授权已失效或被撤销，请重新完成一次性配对。",
            pong,
            matchedDevice: null,
        };
    }

    if (!pong.paired || !pong.deviceId) {
        return {
            state: "installed_unpaired",
            label: "已安装未关联",
            detail: `已检测到 MeiyeAI 营销助手 v${pong.extensionVersion}，点击即可与当前账号安全配对。`,
            pong,
            matchedDevice: null,
        };
    }

    const matched = backendDevices.find((d) => d.id === pong.deviceId) || null;
    if (!matched || matched.status === "revoked" || matched.revokedAt) {
        const belongsToOtherAccount = !matched && Boolean(pong.accountLabel || pong.workspaceId);
        if (belongsToOtherAccount) {
            return {
                state: "installed_unpaired",
                label: "已安装未关联",
                detail: `当前浏览器助手正关联其他空间（${pong.accountLabel || pong.workspaceId}），可重新配对至当前工作空间。`,
                pong,
                matchedDevice: null,
            };
        }
        return {
            state: "auth_expired",
            label: "授权已过期",
            detail: "该浏览器设备关联记录已在服务端撤销或过期，请重新关联设备。",
            pong,
            matchedDevice: matched,
        };
    }

    if (!matched.versionCompatible) {
        return {
            state: "incompatible_version",
            label: "版本不兼容",
            detail: `插件版本 v${pong.extensionVersion} 与服务端要求不兼容，请升级后使用。`,
            pong,
            matchedDevice: matched,
        };
    }

    return {
        state: "connected",
        label: "已连接",
        detail: `已连接 ${matched.deviceName}（v${pong.extensionVersion}）`,
        pong,
        matchedDevice: matched,
    };
}

export async function pairExtensionInBrowser(params: { pairingCode: string; deviceName?: string }): Promise<{
    ok: boolean;
    deviceId?: string;
    deviceName?: string;
    error?: string;
}> {
    const browserGuess = /Edg\//i.test(navigator.userAgent) ? "Microsoft Edge" : /Chrome\//i.test(navigator.userAgent) ? "Google Chrome" : "Chromium";
    const defaultName = params.deviceName?.trim() || `${browserGuess} (${navigator.platform || "Desktop"})`;
    const res = await sendBridgeRequest<{ ok: boolean; deviceId?: string; deviceName?: string; error?: string }>(
        "MEIYE_EXT_PAIR",
        {
            pairingCode: params.pairingCode,
            apiOrigin: resolveBackendOriginForExtension(),
            webOrigin: window.location.origin,
            deviceName: defaultName,
            browserType: browserGuess,
        },
        8000,
    );
    if (!res) {
        return { ok: false, error: "未收到浏览器助手响应，请确认插件已安装启用并刷新当前页面。" };
    }
    return res;
}

export async function triggerExtensionTaskSync(): Promise<{ ok: boolean; claimed?: number }> {
    const res = await sendBridgeRequest<{ ok: boolean; claimed?: number }>("MEIYE_EXT_SYNC_NOW", {}, 4000);
    return res || { ok: false };
}

export async function openExtensionSidePanel(): Promise<boolean> {
    const res = await sendBridgeRequest<{ ok: boolean }>("MEIYE_EXT_OPEN_SIDEPANEL", {}, 2500);
    return Boolean(res?.ok);
}

export async function checkPlatformLoginWithExtension(
    platform: string,
    expectedNickname?: string,
): Promise<{
    ok: boolean;
    loggedIn: boolean;
    actualNickname?: string;
    actualId?: string;
    avatar?: string;
    reason?: string;
}> {
    const res = await sendBridgeRequest<{
        ok: boolean;
        loggedIn: boolean;
        actualNickname?: string;
        actualId?: string;
        avatar?: string;
        reason?: string;
    }>("MEIYE_EXT_CHECK_PLATFORM_LOGIN", { platform, expectedNickname }, 12_000);
    if (!res) {
        return {
            ok: false,
            loggedIn: false,
            reason: "未检测到在线的 MeiyeAI 营销助手，无法自动核验本地浏览器创作者后台登录状态",
        };
    }
    return res;
}

export async function collectCreatorMetricsWithExtension(
    platform: string,
    urlOrOpts?: string | { publishedUrl?: string; title?: string; openTempTab?: boolean },
) {
    const opts = typeof urlOrOpts === "string" ? { publishedUrl: urlOrOpts } : urlOrOpts || {};
    return sendBridgeRequest<{
        ok: boolean;
        externalPostId?: string;
        publishedUrl?: string;
        title?: string;
        productName?: string;
        coverUrl?: string;
        views?: number | null;
        likes?: number | null;
        comments?: number | null;
        favorites?: number | null;
        shares?: number | null;
        reason?: string;
    }>(
        "MEIYE_EXT_COLLECT_METRICS",
        {
            platform,
            publishedUrl: opts.publishedUrl || "",
            title: opts.title || "",
            openTempTab: opts.openTempTab !== false,
        },
        18_000,
    );
}

export type ExtensionFollowerSyncSnapshotItem = {
    platform: string;
    totalFollowers?: number | null;
    todayNet?: number | null;
};

export type ExtensionFollowerSyncResult = {
    ok: boolean;
    collectedCount?: number;
    savedCount?: number;
    platforms?: string[];
    snapshots?: ExtensionFollowerSyncSnapshotItem[];
    skipped?: { platform: string; reason: string; notLoggedIn?: boolean; notOpen?: boolean }[];
    unsupportedCommand?: boolean;
    needsExtensionUpdate?: boolean;
    error?: string;
};

export async function syncCreatorFollowersWithExtension(options?: {
    platforms?: string[];
    openTempTab?: boolean;
    timeoutMs?: number;
    skipCapabilityCheck?: boolean;
}): Promise<ExtensionFollowerSyncResult> {
    if (!options?.skipCapabilityCheck) {
        const pong = await pingMarketingExtension(900);
        if (!pong || !pong.installed) {
            return {
                ok: false,
                error: "未检测到运行中的 MeiyeAI 营销助手，请先安装并启用浏览器扩展，或使用「登记粉丝 / 导入 CSV」。",
            };
        }
        const supportsFastFollowers =
            Boolean(pong.capabilities?.includes("followers_sync_v2")) ||
            isExtensionVersionCompatible(pong.extensionVersion, MARKETING_EXTENSION_RECOMMENDED_VERSION);
        if (!supportsFastFollowers) {
            return {
                ok: false,
                needsExtensionUpdate: true,
                error: `当前浏览器加载的营销助手为旧版 (v${pong.extensionVersion || "0.1.0"})，建议升级至 v${MARKETING_EXTENSION_RECOMMENDED_VERSION}。请点击下载新版扩展包解压覆盖原目录，然后点击插件右上角的「重载插件」按钮即可生效（无需重新配对）！`,
            };
        }
    }

    const perCallTimeout =
        options?.timeoutMs ??
        (options?.platforms?.length === 1 ? (options.openTempTab ? 10_500 : 3_500) : options?.openTempTab ? 22_000 : 6_500);

    const res = await sendBridgeRequest<ExtensionFollowerSyncResult>(
        "MEIYE_EXT_SYNC_FOLLOWERS",
        {
            platforms: options?.platforms,
            openTempTab: Boolean(options?.openTempTab),
        },
        perCallTimeout,
    );
    if (!res) {
        return {
            ok: false,
            error: "创作者页面响应超时，请确认浏览器网络通畅或尝试仅同步当前已打开的平台标签页。",
        };
    }
    if (res.unsupportedCommand) {
        return {
            ...res,
            ok: false,
            needsExtensionUpdate: true,
        };
    }
    return res;
}

export async function unlinkExtensionLocally(): Promise<boolean> {
    const res = await sendBridgeRequest<{ ok: boolean }>("MEIYE_EXT_UNLINK", {}, 2500);
    return Boolean(res?.ok);
}

export async function reloadMarketingExtension(): Promise<boolean> {
    const res = await sendBridgeRequest<{ ok: boolean; reloading?: boolean }>("MEIYE_EXT_RELOAD", {}, 2000);
    return Boolean(res?.ok);
}
