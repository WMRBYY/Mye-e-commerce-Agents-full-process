import {
  detectHumanVerificationGate,
  fillContentEditable,
  injectFileIntoInput,
  queryAllDeep,
  queryFirstMatching,
  verifyAccountMatch,
  waitForSelectorDeep,
} from "../../shared/dom-helpers.js";

/**
 * TikTok Studio 适配器（第三优先级：如实处理 TikTok 地区/安全验证限制，无法自动注入时优雅引导人工上传）。
 */
export const tiktokAdapter = {
  id: "tiktok",
  name: "TikTok",

  getCapabilities() {
    return {
      supportsOfficialApi: true,
      supportsBrowserAssist: true,
      supportsCustomCover: true,
      supportsScheduledPublish: false,
      requiresManualConfirm: true,
      supportsAutoLinkBackfill: false,
      supportsMetricsSync: false,
      supportsProductLink: false,
    };
  },

  checkConnection(doc = document) {
    const url = doc.location?.href || "";
    if (detectHumanVerificationGate(doc)) {
      return { loggedIn: false, requiresCaptcha: true, reason: "TikTok 要求本人完成安全拼图验证" };
    }
    if (url.includes("/login")) {
      return { loggedIn: false, reason: "尚未登录 TikTok Studio" };
    }
    const nickEl = queryFirstMatching(doc, ["[data-e2e='profile-icon'] + span", "[class*='profile-name']"]);
    return { loggedIn: true, actualNickname: nickEl?.textContent?.trim() || "" };
  },

  validateContent(task) {
    if (Array.from(task.description || "").length > 2200) {
      return { valid: false, error: "TikTok caption 长度不能超过 2200 字符" };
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
      15000
    );
    if (!fileInput) {
      // 如实降级到人工上传引导，绝不伪造成功
      await helpers.triggerGuidedManualFallback("当前 TikTok Studio 页面限制自动定位上传框，已为您复制文案并准备视频下载，请手动选择视频上传后确认发布。");
      return { uploaded: false, manualFallback: true };
    }
    const videoFile = await helpers.streamCloudMedia(task.videoReference, "video");
    if (!injectFileIntoInput(fileInput, videoFile)) {
      await helpers.triggerGuidedManualFallback("TikTok 页面拦截了自动文件注入，请手动拖入已下载视频文件。");
      return { uploaded: false, manualFallback: true };
    }
    await waitForSelectorDeep(doc, ["div.public-DraftEditor-content[contenteditable='true']", "div[contenteditable='true']"], 45000);
    return { uploaded: true };
  },

  async fillMetadata(doc, task) {
    const editor = queryFirstMatching(doc, [
      "div.public-DraftEditor-content[contenteditable='true']",
      "div[contenteditable='true']",
    ]);
    if (editor) {
      await fillContentEditable(editor, task.description || "", (task.hashtags || []).slice(0, 8));
    }
    return { filled: Boolean(editor) };
  },

  async requestUserConfirmation(doc, _task, helpers) {
    helpers.showBanner({
      stage: "等待您确认发布",
      detail: "请核对 TikTok 视频、Caption 及 AI 内容披露选项，确认无误后由您本人点击「Post」。",
      tone: "accent",
    });
    const postBtns = queryAllDeep(doc, "button").filter((b) => /^(Post|发布)$/i.test(b.textContent?.trim() || ""));
    if (postBtns[0] && !postBtns[0].dataset.meiyeBound) {
      postBtns[0].dataset.meiyeBound = "1";
      postBtns[0].addEventListener("click", () => {
        helpers.onUserClickedSubmit("检测到创作者已点击 TikTok Post 按钮…");
      });
    }
    return { status: "WAITING_CONFIRM" };
  },

  getPublishResult(doc) {
    const url = doc.location?.href || "";
    if (url.includes("/tiktokstudio/content")) {
      return { submitted: true, published: false };
    }
    return { submitted: false, published: false };
  },

  getPublishStatus(doc) {
    return this.getPublishResult(doc).submitted ? "SUBMITTED" : "WAITING_CONFIRM";
  },

  collectMetrics() {
    return null;
  },
};
