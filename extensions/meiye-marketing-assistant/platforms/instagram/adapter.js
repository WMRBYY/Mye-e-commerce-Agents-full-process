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

export const instagramAdapter = {
  id: "instagram",
  name: "Instagram",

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
      return { loggedIn: false, requiresCaptcha: true, reason: "Instagram 要求安全验证" };
    }
    if (url.includes("/accounts/login") || queryFirstMatching(doc, ["input[name='username']"])) {
      return { loggedIn: false, reason: "尚未登录 Instagram 网页端" };
    }
    return { loggedIn: true, actualNickname: "" };
  },

  validateContent(task) {
    if (Array.from(task.description || "").length > 2200) {
      return { valid: false, error: "Instagram Caption 不能超过 2200 字符" };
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

    // 点击左侧导航「创建 / New post」打开上传模态框
    if (!queryFirstMatching(doc, ["div[role='dialog'] input[type='file']"])) {
      const createSvg = queryFirstMatching(doc, [
        "svg[aria-label*='New post']",
        "svg[aria-label*='新帖子']",
        "svg[aria-label*='创建']",
      ]);
      createSvg?.closest("a, div[role='button'], button")?.click();
      await sleep(700);
    }
    return { ready: true };
  },

  async uploadMedia(doc, task, helpers) {
    const fileInput = await waitForSelectorDeep(
      doc,
      ["div[role='dialog'] input[type='file']", "input[type='file'][accept*='video']"],
      15000
    );
    if (!fileInput) {
      await helpers.triggerGuidedManualFallback("请点击 Instagram 左侧栏「+ 创建」选择已准备的视频并粘贴文案。");
      return { uploaded: false, manualFallback: true };
    }
    const videoFile = await helpers.streamCloudMedia(task.videoReference, "video");
    if (!injectFileIntoInput(fileInput, videoFile)) {
      await helpers.triggerGuidedManualFallback("Instagram 上传框需要手动拖入视频，已为您准备素材与剪贴板文案。");
      return { uploaded: false, manualFallback: true };
    }

    // 自动推进两步 Next 进入 Caption 页面
    for (let step = 0; step < 2; step += 1) {
      await sleep(1800);
      const nextBtns = queryAllDeep(doc, "div[role='dialog'] div[role='button'], div[role='dialog'] button").filter((el) =>
        /^(Next|下一步)$/i.test(el.textContent?.trim() || "")
      );
      nextBtns[0]?.click();
    }
    await sleep(1000);
    return { uploaded: true };
  },

  async fillMetadata(doc, task) {
    const captionBox = await waitForSelectorDeep(
      doc,
      [
        "div[role='dialog'] div[aria-label*='Write a caption'][contenteditable='true']",
        "div[role='dialog'] div[aria-label*='输入说明文字'][contenteditable='true']",
        "div[role='dialog'] div[role='textbox'][contenteditable='true']",
      ],
      10000
    );
    if (captionBox) {
      await fillContentEditable(captionBox, task.description || "", (task.hashtags || []).slice(0, 15));
    }
    return { filled: Boolean(captionBox) };
  },

  async requestUserConfirmation(doc, _task, helpers) {
    helpers.showBanner({
      stage: "等待您点击分享 (Share)",
      detail: "Instagram Reels 视频与文案已准备就绪，请核对画面裁切与封面后点击右上角「Share / 分享」。",
      tone: "accent",
    });
    const shareBtns = queryAllDeep(doc, "div[role='dialog'] div[role='button'], div[role='dialog'] button").filter((el) =>
      /^(Share|分享)$/i.test(el.textContent?.trim() || "")
    );
    if (shareBtns[0] && !shareBtns[0].dataset.meiyeBound) {
      shareBtns[0].dataset.meiyeBound = "1";
      shareBtns[0].addEventListener("click", () => {
        helpers.onUserClickedSubmit("检测到创作者已点击 Instagram Share 按钮…");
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
