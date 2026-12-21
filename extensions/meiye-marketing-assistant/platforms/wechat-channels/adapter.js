import {
  detectHumanVerificationGate,
  fillContentEditable,
  injectFileIntoInput,
  queryAllDeep,
  queryFirstMatching,
  setNativeInputValue,
  verifyAccountMatch,
  waitForSelectorDeep,
} from "../../shared/dom-helpers.js";

/**
 * 微信视频号助手适配器。
 * 关键适配：视频号创作者后台采用 <wujie-app> Web Component Shadow DOM 承载发表表单，
 * 所有查询通过 queryFirstMatching / waitForSelectorDeep 自动穿透 wujie-app.shadowRoot！
 */
export const wechatChannelsAdapter = {
  id: "wechat_channels",
  name: "微信视频号",

  getCapabilities() {
    return {
      supportsOfficialApi: false,
      supportsBrowserAssist: true,
      supportsCustomCover: true,
      supportsScheduledPublish: true,
      requiresManualConfirm: true,
      supportsAutoLinkBackfill: false,
      supportsMetricsSync: true,
      supportsProductLink: false,
    };
  },

  checkConnection(doc = document) {
    const url = doc.location?.href || "";
    if (detectHumanVerificationGate(doc)) {
      return { loggedIn: false, requiresCaptcha: true, reason: "微信视频号要求管理员微信扫码确认" };
    }
    if (url.includes("/login") || queryFirstMatching(doc, [".login-qrcode", "canvas.qrcode", "[class*='qrcode']"])) {
      return { loggedIn: false, reason: "请使用微信扫码登录微信视频号助手" };
    }
    const nickEl = queryFirstMatching(doc, [".finder-nickname", ".account-info .name", "[class*='nickname']"]);
    return { loggedIn: true, actualNickname: nickEl?.textContent?.trim() || "" };
  },

  validateContent(task) {
    const shortTitle = (task.title || "").trim();
    const len = Array.from(shortTitle).length;
    if (len < 6 || len > 16) {
      return { valid: false, error: `微信视频号短标题必须严格为 6~16 个字符（当前 ${len} 字）` };
    }
    return { valid: true };
  },

  async preparePublish(doc, task) {
    const conn = this.checkConnection(doc);
    if (conn.requiresCaptcha) return { ready: false, status: "WAITING_CONFIRM", reason: conn.reason };
    if (!conn.loggedIn) return { ready: false, status: "WAITING_LOGIN", reason: conn.reason };
    const match = verifyAccountMatch(conn.actualNickname, task.expectedAccountNickname);
    if (!match.matched) {
      return { ready: false, status: "FAILED", errorCode: "ACCOUNT_MISMATCH", reason: match.reason };
    }
    return { ready: true, actualNickname: conn.actualNickname };
  },

  async uploadMedia(doc, task, helpers) {
    const fileInput = await waitForSelectorDeep(
      doc,
      ["input[type='file'][accept*='video']", "input[type='file']"],
      25000
    );
    if (!fileInput) {
      throw new Error("未在微信视频号发表页（含 Shadow DOM）找到视频上传框");
    }
    const videoFile = await helpers.streamCloudMedia(task.videoReference, "video");
    if (!injectFileIntoInput(fileInput, videoFile)) {
      throw new Error("向微信视频号上传控件注入云端视频失败");
    }

    const ready = await waitForSelectorDeep(
      doc,
      [
        "input[placeholder*='概括视频主要内容']",
        "input[placeholder*='短标题']",
        ".input-editor[contenteditable='true']",
      ],
      60000
    );
    if (!ready) {
      throw new Error("微信视频号视频上传等待超时，请检查页面进度");
    }
    return { uploaded: true };
  },

  async fillMetadata(doc, task) {
    const descEditor = queryFirstMatching(doc, [
      ".input-editor[contenteditable='true']",
      "div[data-placeholder*='添加描述'][contenteditable='true']",
      "div[contenteditable='true']",
    ]);
    if (descEditor) {
      await fillContentEditable(descEditor, task.description || "", (task.hashtags || []).slice(0, 8));
    }

    const shortTitleInput = queryFirstMatching(doc, [
      "input[placeholder*='概括视频主要内容']",
      "input[placeholder*='短标题']",
    ]);
    if (shortTitleInput && task.title) {
      const cleanShort = Array.from(task.title.trim()).slice(0, 16).join("");
      setNativeInputValue(shortTitleInput, cleanShort);
    }
    return { filled: true };
  },

  async requestUserConfirmation(doc, _task, helpers) {
    helpers.showBanner({
      stage: "等待您确认发表",
      detail: "微信视频号视频、描述、话题与短标题（6-16字）已自动填写。请核对封面与原创声明后点击「发表」。",
      tone: "accent",
    });
    const btns = queryAllDeep(doc, "button").filter((b) => /^(发表|定时发表)$/.test(b.textContent?.trim() || ""));
    if (btns[0] && !btns[0].dataset.meiyeBound) {
      btns[0].dataset.meiyeBound = "1";
      btns[0].addEventListener("click", () => {
        helpers.onUserClickedSubmit("检测到创作者已点击微信视频号「发表」按钮…");
      });
    }
    return { status: "WAITING_CONFIRM" };
  },

  getPublishResult(doc) {
    const url = doc.location?.href || "";
    if (url.includes("/platform/post/list")) {
      return { submitted: true, published: true, publishedUrl: "" };
    }
    return { submitted: false, published: false };
  },

  getPublishStatus(doc) {
    const r = this.getPublishResult(doc);
    if (r.published) return "PUBLISHED";
    if (r.submitted) return "SUBMITTED";
    return "WAITING_CONFIRM";
  },

  collectMetrics() {
    return null;
  },
};
