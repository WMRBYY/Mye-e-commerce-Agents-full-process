import {
  DEFAULT_WEB_ORIGIN,
  EXTENSION_VERSION,
  compareSemver,
  isTrustedMeiyeOrigin,
} from "../shared/constants.js";
import { getDeviceAuth, getUpdateState, saveUpdateState } from "../storage/state-store.js";

const CHECK_CACHE_TTL_MS = 15 * 60 * 1000;

function resolveUpdateOrigin(explicitOrigin, auth) {
  if (explicitOrigin && isTrustedMeiyeOrigin(explicitOrigin)) {
    return String(explicitOrigin).replace(/\/+$/, "");
  }
  if (auth?.apiOrigin && isTrustedMeiyeOrigin(auth.apiOrigin)) {
    return String(auth.apiOrigin).replace(/\/+$/, "");
  }
  return DEFAULT_WEB_ORIGIN;
}

function updateActionBadge(hasUpdate) {
  if (!chrome?.action?.setBadgeText) return;
  try {
    if (hasUpdate) {
      chrome.action.setBadgeText({ text: "新" }).catch?.(() => undefined);
      chrome.action.setBadgeBackgroundColor?.({ color: "#c5f76a" }).catch?.(() => undefined);
      chrome.action.setBadgeTextColor?.({ color: "#101114" }).catch?.(() => undefined);
    } else {
      chrome.action.setBadgeText({ text: "" }).catch?.(() => undefined);
    }
  } catch {
    // ignore badge errors in restricted contexts
  }
}

function broadcastUpdateChanged(updateInfo) {
  chrome?.runtime?.sendMessage?.({ type: "LOCAL_UPDATE_CHANGED", updateInfo }).catch?.(() => undefined);
}

export async function syncUpdateBadgeFromCache() {
  const cached = await getUpdateState();
  if (!cached?.latestVersion) {
    updateActionBadge(false);
    return null;
  }
  const hasUpdate = compareSemver(cached.latestVersion, EXTENSION_VERSION) > 0;
  updateActionBadge(hasUpdate);
  if (cached.hasUpdate !== hasUpdate) {
    return saveUpdateState({ hasUpdate });
  }
  return cached;
}

export async function checkExtensionUpdate({ force = false, apiOrigin } = {}) {
  const [cached, auth] = await Promise.all([getUpdateState(), getDeviceAuth()]);
  const now = Date.now();

  if (!force && cached?.checkedAt && cached?.latestVersion) {
    const age = now - new Date(cached.checkedAt).getTime();
    if (age >= 0 && age < CHECK_CACHE_TTL_MS) {
      const hasUpdate = compareSemver(cached.latestVersion, EXTENSION_VERSION) > 0;
      const merged = cached.hasUpdate === hasUpdate ? cached : await saveUpdateState({ hasUpdate });
      updateActionBadge(hasUpdate);
      return { ok: true, cached: true, updateInfo: merged };
    }
  }

  const origin = resolveUpdateOrigin(apiOrigin, auth);
  try {
    const res = await fetch(`${origin}/api/marketing/extension/latest`, {
      method: "GET",
      cache: "no-store",
      headers: {
        "X-Meiye-Extension-Version": EXTENSION_VERSION,
      },
    });
    const body = await res.json().catch(() => null);
    if (!res.ok || !body || body.code !== 0 || !body.data?.latestVersion) {
      throw new Error(body?.msg || `版本检查失败 (HTTP ${res.status})`);
    }
    const data = body.data;
    const latestVersion = String(data.latestVersion).trim();
    const hasUpdate = compareSemver(latestVersion, EXTENSION_VERSION) > 0;
    let notifiedVersion = cached?.notifiedVersion || "";

    if (hasUpdate && notifiedVersion !== latestVersion && chrome?.notifications?.create) {
      const highlight = Array.isArray(data.highlights) && data.highlights[0]
        ? data.highlights[0]
        : "点击立即获取新版本并一键重载生效";
      try {
        chrome.notifications.create(`meiye_update_${latestVersion}`, {
          type: "basic",
          iconUrl: chrome.runtime.getURL("assets/icon-128.png"),
          title: `MeiyeAI 营销助手发现新版本 v${latestVersion}`,
          message: highlight,
          priority: 1,
        });
        notifiedVersion = latestVersion;
      } catch {
        // ignore notification errors when OS notifications are disabled
      }
    }

    const updateInfo = await saveUpdateState({
      currentVersion: EXTENSION_VERSION,
      latestVersion,
      minVersion: String(data.minVersion || "0.1.0"),
      releaseDate: String(data.releaseDate || ""),
      highlights: Array.isArray(data.highlights) ? data.highlights.slice(0, 5) : [],
      packageFileName: String(data.packageFileName || `meiye-marketing-assistant-v${latestVersion}.zip`),
      downloadUrl: String(data.downloadUrl || "/api/marketing/extension/download"),
      packageSizeBytes: Number(data.packageSizeBytes) || 0,
      forceUpdate: Boolean(data.forceUpdate),
      origin,
      checkedAt: new Date(now).toISOString(),
      hasUpdate,
      notifiedVersion,
      pendingReloadVersion: hasUpdate ? cached?.pendingReloadVersion || "" : "",
      lastError: "",
    });

    updateActionBadge(hasUpdate);
    broadcastUpdateChanged(updateInfo);
    return { ok: true, cached: false, updateInfo };
  } catch (err) {
    const errorText = err instanceof Error ? err.message : "网络异常，暂无法检查更新";
    const fallbackHasUpdate = cached?.latestVersion
      ? compareSemver(cached.latestVersion, EXTENSION_VERSION) > 0
      : false;
    const updateInfo = await saveUpdateState({
      currentVersion: EXTENSION_VERSION,
      hasUpdate: fallbackHasUpdate,
      lastError: errorText,
      checkedAt: cached?.checkedAt || new Date(now).toISOString(),
    });
    updateActionBadge(fallbackHasUpdate);
    return { ok: false, error: errorText, updateInfo };
  }
}

export async function applyUpdateStateFromPing(pingData, apiOrigin) {
  const latest = String(pingData?.latestExtensionVersion || "").trim();
  if (!latest) return;
  if (compareSemver(latest, EXTENSION_VERSION) > 0) {
    const cached = await getUpdateState();
    if (cached?.latestVersion !== latest || !cached?.hasUpdate) {
      await checkExtensionUpdate({ force: true, apiOrigin });
    }
  }
}

function tryRequestNativeUpdate(timeoutMs = 1500) {
  return new Promise((resolve) => {
    if (!chrome?.runtime?.requestUpdateCheck) {
      resolve({ status: "unsupported" });
      return;
    }
    let settled = false;
    const done = (result) => {
      if (settled) return;
      settled = true;
      clearTimeout(timer);
      resolve(result);
    };
    const timer = setTimeout(() => done({ status: "timeout" }), timeoutMs);
    try {
      const maybePromise = chrome.runtime.requestUpdateCheck((status, details) => {
        done({ status, details });
      });
      if (maybePromise && typeof maybePromise.then === "function") {
        maybePromise
          .then((res) => done(res || { status: "no_update" }))
          .catch(() => done({ status: "error" }));
      }
    } catch {
      done({ status: "error" });
    }
  });
}

export async function triggerExtensionUpdate() {
  const checkRes = await checkExtensionUpdate({ force: true });
  const info = checkRes.updateInfo || (await getUpdateState()) || {};
  const auth = await getDeviceAuth();
  const origin = resolveUpdateOrigin(info.origin, auth);
  const latestVersion = info.latestVersion || EXTENSION_VERSION;

  const nativeRes = await tryRequestNativeUpdate();
  if (nativeRes?.status === "update_available") {
    setTimeout(() => {
      chrome.runtime.reload();
    }, 250);
    return {
      ok: true,
      mode: "auto_reloaded",
      latestVersion,
    };
  }

  const relativePath = String(info.downloadUrl || "/api/marketing/extension/download");
  const fullDownloadUrl = /^https?:\/\//i.test(relativePath)
    ? relativePath
    : `${origin}${relativePath.startsWith("/") ? "" : "/"}${relativePath}`;

  await chrome.tabs.create({ url: fullDownloadUrl, active: false });
  const updatedState = await saveUpdateState({
    pendingReloadVersion: latestVersion,
    origin,
  });
  broadcastUpdateChanged(updatedState);

  return {
    ok: true,
    mode: "package_downloaded",
    downloadUrl: fullDownloadUrl,
    latestVersion,
    packageFileName: info.packageFileName || `meiye-marketing-assistant-v${latestVersion}.zip`,
    highlights: info.highlights || [],
    updateInfo: updatedState,
  };
}
