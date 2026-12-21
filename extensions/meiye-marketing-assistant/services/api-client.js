import { EXTENSION_VERSION, isTrustedMeiyeOrigin } from "../shared/constants.js";
import { getDeviceAuth, markDeviceAuthExpired, nextCallbackSeq } from "../storage/state-store.js";

function normalizeApiOrigin(rawOrigin) {
  const trimmed = String(rawOrigin || "").trim().replace(/\/+$/, "");
  if (!isTrustedMeiyeOrigin(trimmed)) {
    throw new Error("不受信任的 MeiyeAI 服务端域名，已拒绝建立连接");
  }
  return trimmed;
}

async function parseEnvelope(response) {
  if (response.status === 401) {
    await markDeviceAuthExpired();
    throw new Error("设备授权已失效或被撤销，请重新配对");
  }
  const body = await response.json().catch(() => null);
  if (!response.ok || !body || body.code !== 0) {
    const msg = body?.msg || `请求失败 (HTTP ${response.status})`;
    throw new Error(msg);
  }
  return body.data;
}

export async function confirmDevicePairing({ apiOrigin, webOrigin, pairingCode, deviceName, browserType }) {
  const safeApiOrigin = normalizeApiOrigin(apiOrigin);
  const safeWebOrigin = isTrustedMeiyeOrigin(webOrigin) ? String(webOrigin).replace(/\/+$/, "") : safeApiOrigin;
  const response = await fetch(`${safeApiOrigin}/api/marketing/devices/confirm`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "X-Meiye-Extension-Version": EXTENSION_VERSION,
    },
    body: JSON.stringify({
      pairingCode: String(pairingCode || "").trim(),
      deviceName: String(deviceName || "MeiyeAI Browser").trim(),
      browserType: String(browserType || "Chrome").trim(),
      extensionVersion: EXTENSION_VERSION,
      extensionOrigin: chrome.runtime.getURL("").replace(/\/+$/, ""),
    }),
  });
  const data = await parseEnvelope(response);
  return {
    deviceId: data.deviceId,
    deviceToken: data.deviceToken,
    deviceName: data.deviceName,
    userId: data.userId,
    accountLabel: data.accountLabel,
    workspaceId: data.workspaceId,
    apiOrigin: safeApiOrigin,
    webOrigin: safeWebOrigin,
    connectedAt: data.connectedAt,
    authExpired: false,
  };
}

async function authedDeviceRequest(path, method = "GET", payload = undefined) {
  const auth = await getDeviceAuth();
  if (!auth || !auth.deviceToken || auth.authExpired) {
    throw new Error("浏览器助手尚未关联账号或授权已过期");
  }
  const safeApiOrigin = normalizeApiOrigin(auth.apiOrigin);
  const response = await fetch(`${safeApiOrigin}${path}`, {
    method,
    headers: {
      Authorization: `Bearer ${auth.deviceToken}`,
      "Content-Type": "application/json",
      "X-Meiye-Extension-Version": EXTENSION_VERSION,
    },
    body: payload !== undefined ? JSON.stringify(payload) : undefined,
  });
  return parseEnvelope(response);
}

export async function pingBackendDevice() {
  return authedDeviceRequest("/api/marketing/device/ping", "GET");
}

export async function claimAuthorizedTasks(limit = 4) {
  const data = await authedDeviceRequest("/api/marketing/device/tasks/claim", "POST", { limit });
  return Array.isArray(data?.tasks) ? data.tasks : [];
}

export async function reportTaskItemStatus(taskItemId, statusPayload) {
  const seq = await nextCallbackSeq();
  return authedDeviceRequest(`/api/marketing/device/tasks/${encodeURIComponent(taskItemId)}/status`, "POST", {
    ...statusPayload,
    callbackSeq: seq,
  });
}

export async function uploadCollectedMetrics(metrics) {
  return authedDeviceRequest("/api/marketing/device/metrics", "POST", { metrics });
}

export async function uploadCollectedFollowers(snapshots) {
  return authedDeviceRequest("/api/marketing/device/followers", "POST", { snapshots });
}
