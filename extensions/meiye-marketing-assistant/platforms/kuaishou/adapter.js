import {
  detectHumanVerificationGate,
  fillContentEditable,
  injectFileIntoInput,
  queryAllDeep,
  queryFirstMatching,
  setNativeInputValue,
  sleep,
  verifyAccountMatch,
  waitForSelectorDeep,
} from "../../shared/dom-helpers.js";

export const kuaishouAdapter = {
  id: "kuaishou",
  name: "快手",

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
      return { loggedIn: false, requiresCaptcha: true, reason: "快手创作者服务平台要求本人完成人机验证" };
    }
    if (url.includes("passport.kuaishou.com") || (!url.includes("/article/") && queryFirstMatching(doc, ["a[href*='passport']", "button[class*='login']"]))) {
      return { loggedIn: false, reason: "尚未登录快手创作者服务平台" };
    }
    const nickEl = queryFirstMatching(doc, [".user-info-name", "[class*='userName']", "[class*='nick-name']"]);
    return { loggedIn: true, actualNickname: nickEl?.textContent?.trim() || "" };
  },

  validateContent(task) {
    const descLen = Array.from(task.description || "").length;
    if (descLen > 500) {
      return { valid: false, error: `快手作品描述上限 500 字（当前 ${descLen} 字）` };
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
      ["input[type='file'][accept*='video']", "input[type='file'][accept*='.mp4']", "input[type='file']"],
      20000
    );
    if (!fileInput) {
      throw new Error("未在快手发布页找到视频上传文件框");
    }
    const videoFile = await helpers.streamCloudMedia(task.videoReference, "video");
    if (!injectFileIntoInput(fileInput, videoFile)) {
      throw new Error("向快手上传控件注入云端视频失败");
    }

    const editorReady = await waitForSelectorDeep(
      doc,
      ["#work-description-edit[contenteditable='true']", "[placeholder*='添加合适的话题和描述']", "div[contenteditable='true']", "textarea"],
      60000
    );
    if (!editorReady) {
      throw new Error("快手视频上传等待超时，请检查当前页面上传进度");
    }

    if (task.coverReference?.signedUrl) {
      try {
        const coverBtn = queryAllDeep(doc, "div, span, button").filter((el) => /封面设置|编辑封面|上传封面/.test(el.textContent?.trim() || ""));
        if (coverBtn[0]) {
          coverBtn[0].click();
          await sleep(600);
          const imgInput = queryFirstMatching(doc, ["input[type='file'][accept*='image']"]);
          if (imgInput) {
            const coverFile = await helpers.streamCloudMedia(task.coverReference, "cover");
            injectFileIntoInput(imgInput, coverFile);
            await sleep(1000);
            const confirmBtns = queryAllDeep(doc, "button").filter((b) => /^(确认|确定|完成)$/.test(b.textContent?.trim() || ""));
            confirmBtns[0]?.click();
          }
        }
      } catch {
        // non-blocking
      }
    }
    return { uploaded: true };
  },

  async fillMetadata(doc, task) {
    const descEditor = queryFirstMatching(doc, [
      "#work-description-edit[contenteditable='true']",
      "div[contenteditable='true']",
    ]);
    if (descEditor) {
      await fillContentEditable(descEditor, task.description || "", (task.hashtags || []).slice(0, 5));
    } else {
      const ta = queryFirstMatching(doc, ["textarea[placeholder*='描述']", "textarea"]);
      if (ta) {
        const tagStr = (task.hashtags || []).slice(0, 5).map((t) => `#${String(t).replace(/^#/, "")}`).join(" ");
        setNativeInputValue(ta, [task.description, tagStr].filter(Boolean).join(" "));
      }
    }
    return { filled: true };
  },

  async requestUserConfirmation(doc, _task, helpers) {
    helpers.showBanner({
      stage: "等待您确认发布",
      detail: "快手视频、作品描述与话题已填写完成。请核对封面与可见范围后点击页面底部「发布」按钮。",
      tone: "accent",
    });
    const pubBtns = queryAllDeep(doc, "button, div[role='button']").filter((b) => /^(发布|定时发布)$/.test(b.textContent?.trim() || ""));
    if (pubBtns[0] && !pubBtns[0].dataset.meiyeBound) {
      pubBtns[0].dataset.meiyeBound = "1";
      pubBtns[0].addEventListener("click", () => {
        helpers.onUserClickedSubmit("检测到创作者已点击快手发布按钮，等待后台处理…");
      });
    }
    return { status: "WAITING_CONFIRM" };
  },

  getPublishResult(doc) {
    const url = doc.location?.href || "";
    if (url.includes("/article/manage/video")) {
      const link = queryFirstMatching(doc, ["a[href*='kuaishou.com/short-video/']"]);
      return { submitted: true, published: Boolean(link?.href), publishedUrl: link?.href || "" };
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
