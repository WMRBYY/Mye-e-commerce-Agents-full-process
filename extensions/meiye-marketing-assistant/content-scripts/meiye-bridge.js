/**
 * MeiyeAI 网站与浏览器助手的安全通信桥（仅在受信任 MeiyeAI 域名运行）。
 * 安全约束：
 * 1. 严格校验 event.source === window 且 event.origin 属于可信 MeiyeAI 域名。
 * 2. 严格校验消息信封与白名单指令类型。
 * 3. 严禁由网页直接向插件注入未验证任务负载——网页只能触发 MEIYE_EXT_SYNC_NOW，
 *    真实任务一律由插件后台持限权设备令牌向后端 /api/marketing/device/tasks/claim 认证拉取！
 */
(function initMeiyeMarketingBridge() {
  const CHANNEL = "MEIYE_MARKETING_BRIDGE_V1";
  const ALLOWED_TYPES = new Set([
    "MEIYE_EXT_PING",
    "MEIYE_EXT_PAIR",
    "MEIYE_EXT_SYNC_NOW",
    "MEIYE_EXT_OPEN_SIDEPANEL",
    "MEIYE_EXT_CHECK_PLATFORM_LOGIN",
    "MEIYE_EXT_COLLECT_METRICS",
    "MEIYE_EXT_SYNC_FOLLOWERS",
    "MEIYE_EXT_UNLINK",
    "MEIYE_EXT_RELOAD",
  ]);

  function isTrustedOrigin(origin) {
    try {
      const u = new URL(origin);
      if (u.protocol === "https:" && (u.hostname === "meiyeai.cn" || u.hostname === "www.meiyeai.cn")) {
        return true;
      }
      if (u.protocol === "http:" && (u.hostname === "localhost" || u.hostname === "127.0.0.1")) {
        return true;
      }
      return false;
    } catch {
      return false;
    }
  }

  function replyToPage(requestId, type, payload) {
    window.postMessage(
      {
        channel: CHANNEL,
        direction: "ext_to_page",
        requestId,
        type,
        payload,
      },
      window.location.origin
    );
  }

  window.addEventListener("message", (event) => {
    if (event.source !== window || event.origin !== window.location.origin) return;
    if (!isTrustedOrigin(event.origin)) return;

    const data = event.data;
    if (!data || typeof data !== "object") return;
    if (data.channel !== CHANNEL || data.direction !== "page_to_ext") return;
    if (typeof data.requestId !== "string" || !data.requestId) return;
    if (typeof data.type !== "string") return;
    if (!ALLOWED_TYPES.has(data.type)) {
      if (data.type.startsWith("MEIYE_EXT_")) {
        replyToPage(data.requestId, `${data.type}_RESULT`, {
          ok: false,
          installed: true,
          unsupportedCommand: true,
          error: "当前浏览器加载的 MeiyeAI 营销助手版本较旧，请下载新版扩展并在 chrome://extensions 点击刷新",
        });
      }
      return;
    }

    const safePayload = data.payload && typeof data.payload === "object" ? data.payload : {};

    chrome.runtime.sendMessage(
      {
        source: "meiye-web-bridge",
        origin: window.location.origin,
        type: data.type,
        payload: safePayload,
      },
      (response) => {
        if (chrome.runtime.lastError) {
          replyToPage(data.requestId, `${data.type}_RESULT`, {
            ok: false,
            installed: true,
            error: chrome.runtime.lastError.message || "扩展后台暂时休眠，请重试",
          });
          return;
        }
        replyToPage(data.requestId, `${data.type}_RESULT`, response || { ok: false });
      }
    );
  });
})();
