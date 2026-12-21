import {
  detectHumanVerificationGate,
  fillContentEditable,
  injectFileIntoInput,
  queryAllDeep,
  queryFirstMatching,
  sleep,
  verifyAccountMatch,
  waitForSelectorDeep,
} from "../../shared/dom-helpers.js";

export const youtubeAdapter = {
  id: "youtube",
  name: "YouTube",

  getCapabilities() {
    return {
      supportsOfficialApi: true,
      supportsBrowserAssist: true,
      supportsCustomCover: true,
      supportsScheduledPublish: true,
      requiresManualConfirm: true,
      supportsAutoLinkBackfill: true,
      supportsMetricsSync: true,
      supportsProductLink: false,
    };
  },

  checkConnection(doc = document) {
    const url = doc.location?.href || "";
    if (detectHumanVerificationGate(doc)) {
      return { loggedIn: false, requiresCaptcha: true, reason: "Google / YouTube Studio 要求安全验证" };
    }
    if (url.includes("accounts.google.com")) {
      return { loggedIn: false, reason: "尚未登录 Google / YouTube Studio 账号" };
    }
    const nickEl = queryFirstMatching(doc, ["#entity-name", "ytcp-navigation-drawer #account-name"]);
    return { loggedIn: true, actualNickname: nickEl?.textContent?.trim() || "" };
  },

  validateContent(task) {
    const t = task.title || "";
    if (/[<>]/.test(t) || /[<>]/.test(task.description || "")) {
      return { valid: false, error: "YouTube 标题与描述严禁包含尖括号 < 或 >" };
    }
    if (Array.from(t).length < 1 || Array.from(t).length > 100) {
      return { valid: false, error: "YouTube 视频标题需为 1~100 字符" };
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

    // 若上传弹窗尚未打开，点击右上角创建 -> 上传视频
    let fileInput = queryFirstMatching(doc, ["ytcp-uploads-file-picker input[type='file']", "input[type='file'][name='Filedata']"]);
    if (!fileInput) {
      const createBtn = queryFirstMatching(doc, ["ytcp-button#create-icon", "#create-icon"]);
      createBtn?.click();
      await sleep(500);
      const uploadMenuItem = queryFirstMatching(doc, ["tp-yt-paper-item#text-item-0", "#text-item-0"]);
      uploadMenuItem?.click();
      await sleep(600);
    }
    return { ready: true, actualNickname: conn.actualNickname };
  },

  async uploadMedia(doc, task, helpers) {
    const fileInput = await waitForSelectorDeep(
      doc,
      ["ytcp-uploads-file-picker input[type='file']", "input[type='file']"],
      20000
    );
    if (!fileInput) {
      throw new Error("未找到 YouTube Studio 上传文件选择器，请点击右上角「创建 → 上传视频」");
    }
    const videoFile = await helpers.streamCloudMedia(task.videoReference, "video");
    if (!injectFileIntoInput(fileInput, videoFile)) {
      throw new Error("向 YouTube Studio 注入云端视频文件失败");
    }

    const titleBox = await waitForSelectorDeep(
      doc,
      ["#title-textarea #textbox[contenteditable='true']", "ytcp-social-suggestions-textbox#title-textarea #textbox"],
      45000
    );
    if (!titleBox) {
      throw new Error("YouTube Studio 上传对话框加载超时");
    }
    return { uploaded: true };
  },

  async fillMetadata(doc, task) {
    const titleBox = queryFirstMatching(doc, ["#title-textarea #textbox[contenteditable='true']"]);
    if (titleBox && task.title) {
      await fillContentEditable(titleBox, task.title.replace(/[<>]/g, "").slice(0, 100), []);
    }

    const descBox = queryFirstMatching(doc, ["#description-textarea #textbox[contenteditable='true']"]);
    if (descBox) {
      const fullDesc = [task.description || "", (task.hashtags || []).map((t) => `#${String(t).replace(/^#/, "")}`).join(" ")]
        .filter(Boolean)
        .join("\n\n")
        .replace(/[<>]/g, "");
      await fillContentEditable(descBox, fullDesc, []);
    }

    const notForKids = queryFirstMatching(doc, ["tp-yt-paper-radio-button[name='VIDEO_MADE_FOR_KIDS_NOT_MFK']"]);
    notForKids?.click();
    return { filled: true };
  },

  async requestUserConfirmation(doc, _task, helpers) {
    helpers.showBanner({
      stage: "等待您确认发布",
      detail: "YouTube 视频标题、描述与标签已填写完成。请核对受众声明、画面元素与公开范围后点击「保存 / 发布」。",
      tone: "accent",
    });
    const doneBtn = queryFirstMatching(doc, ["ytcp-button#done-button"]);
    if (doneBtn && !doneBtn.dataset.meiyeBound) {
      doneBtn.dataset.meiyeBound = "1";
      doneBtn.addEventListener("click", () => {
        const shareLink = queryFirstMatching(doc, ["a.style-scope.ytcp-video-info[href*='youtu']"]);
        helpers.onUserClickedSubmit("检测到创作者已点击 YouTube 发布确认按钮", shareLink?.href || "");
      });
    }
    return { status: "WAITING_CONFIRM" };
  },

  getPublishResult(doc) {
    const shareLink = queryFirstMatching(doc, ["a.style-scope.ytcp-video-info[href*='youtu']"]);
    const dialogDone = queryAllDeep(doc, "ytcp-uploads-still-processing-dialog, ytcp-video-share-dialog");
    if (dialogDone.length > 0 && shareLink?.href) {
      return { submitted: true, published: true, publishedUrl: shareLink.href };
    }
    return { submitted: false, published: false };
  },

  getPublishStatus(doc) {
    return this.getPublishResult(doc).published ? "PUBLISHED" : "WAITING_CONFIRM";
  },

  collectMetrics() {
    return null;
  },
};
