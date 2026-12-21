import {
  detectHumanVerificationGate,
  fillContentEditable,
  injectFileIntoInput,
  queryFirstMatching,
  verifyAccountMatch,
  waitForSelectorDeep,
} from "../../shared/dom-helpers.js";

export const xAdapter = {
  id: "x",
  name: "X",

  getCapabilities() {
    return {
      supportsOfficialApi: true,
      supportsBrowserAssist: true,
      supportsCustomCover: false,
      supportsScheduledPublish: true,
      requiresManualConfirm: true,
      supportsAutoLinkBackfill: false,
      supportsMetricsSync: false,
      supportsProductLink: false,
    };
  },

  checkConnection(doc = document) {
    const url = doc.location?.href || "";
    if (detectHumanVerificationGate(doc)) {
      return { loggedIn: false, requiresCaptcha: true, reason: "X 要求完成安全验证" };
    }
    if (url.includes("/i/flow/login") || url.includes("/login")) {
      return { loggedIn: false, reason: "尚未登录 X 账号" };
    }
    const switcher = queryFirstMatching(doc, ["[data-testid='SideNav_AccountSwitcher_Button']"]);
    return { loggedIn: true, actualNickname: switcher?.textContent?.trim() || "" };
  },

  validateContent(task) {
    const text = [task.description || "", ...(task.hashtags || []).map((t) => `#${t}`)].join(" ").trim();
    if (!text) return { valid: true };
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
      ["input[data-testid='fileInput'][type='file']", "input[type='file']"],
      18000
    );
    if (!fileInput) {
      await helpers.triggerGuidedManualFallback("未定位到 X 发帖框媒体上传控件，已为您准备视频与推文文案。");
      return { uploaded: false, manualFallback: true };
    }
    const videoFile = await helpers.streamCloudMedia(task.videoReference, "video");
    if (!injectFileIntoInput(fileInput, videoFile)) {
      await helpers.triggerGuidedManualFallback("X 页面阻止了自动视频注入，请手动选择视频文件。");
      return { uploaded: false, manualFallback: true };
    }
    return { uploaded: true };
  },

  async fillMetadata(doc, task) {
    const editor = await waitForSelectorDeep(
      doc,
      ["div[data-testid='tweetTextarea_0'][contenteditable='true']", "div[role='textbox'][contenteditable='true']"],
      12000
    );
    if (editor) {
      await fillContentEditable(editor, task.description || "", (task.hashtags || []).slice(0, 4));
    }
    return { filled: Boolean(editor) };
  },

  async requestUserConfirmation(doc, _task, helpers) {
    helpers.showBanner({
      stage: "等待您点击 Post",
      detail: "X 视频与推文内容已填充完毕，请等待视频转码进度条完成后点击「Post」发出。",
      tone: "accent",
    });
    const postBtn = queryFirstMatching(doc, ["button[data-testid='tweetButton']", "button[data-testid='tweetButtonInline']"]);
    if (postBtn && !postBtn.dataset.meiyeBound) {
      postBtn.dataset.meiyeBound = "1";
      postBtn.addEventListener("click", () => {
        helpers.onUserClickedSubmit("检测到创作者已点击 X Post 按钮…");
      });
    }
    return { status: "WAITING_CONFIRM" };
  },

  getPublishResult() {
    return { submitted: false, published: false };
  },

  getPublishStatus() {
    return "WAITING_CONFIRM";
  },

  collectMetrics() {
    return null;
  },
};
