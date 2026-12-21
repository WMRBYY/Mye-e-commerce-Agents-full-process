import { isTrustedMeiyeOrigin } from "../shared/constants.js";

const activeStreamControllers = new Map();

function uint8ToBase64Chunk(uint8) {
  let binary = "";
  const step = 0x8000;
  for (let i = 0; i < uint8.length; i += step) {
    const slice = uint8.subarray(i, i + step);
    binary += String.fromCharCode.apply(null, slice);
  }
  return btoa(binary);
}

/**
 * 取消正在下载的云端素材流，立即释放网络连接与内存缓冲。
 */
export function abortMediaStream(taskItemId) {
  const ctrl = activeStreamControllers.get(taskItemId);
  if (ctrl) {
    ctrl.abort();
    activeStreamControllers.delete(taskItemId);
  }
}

/**
 * 注册长连接分片流式传输通道（当目标创作者页面 CSP 限制 connect-src 跨域直连时自动启用）。
 * Service Worker 按 1.5MB 分块流式读取短时签名素材，边读边发边释放，不在内存中驻留整段 Base64。
 */
export function registerBackgroundMediaStreamPort() {
  chrome.runtime.onConnect.addListener((port) => {
    if (port.name !== "meiye-media-stream") return;

    let currentTaskId = "";
    port.onDisconnect.addListener(() => {
      if (currentTaskId) abortMediaStream(currentTaskId);
    });

    port.onMessage.addListener(async (msg) => {
      if (!msg || msg.type !== "START_STREAM") return;
      const { taskItemId, signedUrl, mimeType, fileName, expectedSize } = msg;
      currentTaskId = taskItemId || `tmp_${Date.now()}`;

      try {
        const parsed = new URL(signedUrl);
        if (!isTrustedMeiyeOrigin(parsed.origin) || !parsed.pathname.startsWith("/api/marketing/device/media/")) {
          port.postMessage({ type: "STREAM_ERROR", error: "临时素材签名地址来源不受信任" });
          return;
        }
      } catch {
        port.postMessage({ type: "STREAM_ERROR", error: "临时素材签名地址格式无效" });
        return;
      }

      const controller = new AbortController();
      activeStreamControllers.set(currentTaskId, controller);

      try {
        const resp = await fetch(signedUrl, {
          method: "GET",
          cache: "no-store",
          signal: controller.signal,
        });
        if (!resp.ok || !resp.body) {
          throw new Error(`云端素材流拉取失败 (HTTP ${resp.status})`);
        }
        const realMime = resp.headers.get("Content-Type") || mimeType || "video/mp4";
        const totalBytes = Number(resp.headers.get("Content-Length")) || Number(expectedSize) || 0;
        port.postMessage({ type: "STREAM_META", mimeType: realMime, fileName, totalBytes });

        const reader = resp.body.getReader();
        const CHUNK_TARGET = 1536 * 1024; // 1.5MB 分片
        let pendingParts = [];
        let pendingLen = 0;
        let transferred = 0;

        const flushPending = () => {
          if (pendingLen === 0) return;
          const merged = new Uint8Array(pendingLen);
          let offset = 0;
          for (const p of pendingParts) {
            merged.set(p, offset);
            offset += p.byteLength;
          }
          pendingParts = [];
          pendingLen = 0;
          const b64 = uint8ToBase64Chunk(merged);
          port.postMessage({
            type: "STREAM_CHUNK",
            chunkB64: b64,
            loadedBytes: transferred,
            totalBytes,
          });
        };

        while (true) {
          const { done, value } = await reader.read();
          if (done) break;
          if (value && value.byteLength > 0) {
            pendingParts.push(value);
            pendingLen += value.byteLength;
            transferred += value.byteLength;
            if (pendingLen >= CHUNK_TARGET) {
              flushPending();
            }
          }
        }
        flushPending();
        port.postMessage({ type: "STREAM_DONE", loadedBytes: transferred, totalBytes });
      } catch (err) {
        if (!controller.signal.aborted) {
          port.postMessage({
            type: "STREAM_ERROR",
            error: err instanceof Error ? err.message : "流式下载云端素材中断",
          });
        }
      } finally {
        activeStreamControllers.delete(currentTaskId);
      }
    });
  });
}
