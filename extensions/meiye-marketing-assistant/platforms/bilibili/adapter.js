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

export const bilibiliAdapter = {
  id: "bilibili",
  name: "哔哩哔哩",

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
      return { loggedIn: false, requiresCaptcha: true, reason: "B站创作中心要求完成极验安全验证" };
    }
    if (url.includes("passport.bilibili.com")) {
      return { loggedIn: false, reason: "尚未登录哔哩哔哩创作中心" };
    }
    const nickEl = queryFirstMatching(doc, [".header-entry-avatar + span", ".user-name", "[class*='nick-name']"]);
    return { loggedIn: true, actualNickname: nickEl?.textContent?.trim() || "" };
  },

  validateContent(task) {
    const tLen = Array.from(task.title || "").length;
    if (tLen < 1 || tLen > 80) {
      return { valid: false, error: `B站稿件标题需为 1~80 字（当前 ${tLen} 字）` };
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
      ["input[type='file'][accept*='.mp4']", "input[type='file'][accept*='video']", "input[type='file']"],
      22000
    );
    if (!fileInput) {
      throw new Error("未在B站投稿页找到视频文件上传控件");
    }
    const videoFile = await helpers.streamCloudMedia(task.videoReference, "video");
    if (!injectFileIntoInput(fileInput, videoFile)) {
      throw new Error("向B站投稿页注入云端视频失败");
    }

    const titleReady = await waitForSelectorDeep(
      doc,
      ["input[placeholder*='请输入稿件标题']", "input[placeholder*='标题']"],
      60000
    );
    if (!titleReady) {
      throw new Error("B站视频上传等待表单就绪超时");
    }
    return { uploaded: true };
  },

  async fillMetadata(doc, task) {
    const titleInput = queryFirstMatching(doc, ["input[placeholder*='请输入稿件标题']", "input[placeholder*='标题']"]);
    if (titleInput && task.title) {
      setNativeInputValue(titleInput, Array.from(task.title).slice(0, 80).join(""));
    }

    // 标签按回车录入
    const tagInput = queryFirstMatching(doc, ["input[placeholder*='按回车键Enter创建标签']", "input[placeholder*='创建标签']"]);
    if (tagInput && Array.isArray(task.hashtags)) {
      for (const rawTag of task.hashtags.slice(0, 10)) {
        const clean = String(rawTag || "").trim().replace(/^#+/, "");
        if (!clean) continue;
        setNativeInputValue(tagInput, clean);
        tagInput.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", code: "Enter", keyCode: 13, bubbles: true }));
        tagInput.dispatchEvent(new KeyboardEvent("keyup", { key: "Enter", code: "Enter", keyCode: 13, bubbles: true }));
        await sleep(160);
      }
    }

    const descArea = queryFirstMatching(doc, [
      "div.ql-editor[contenteditable='true']",
      "textarea[placeholder*='填写更全面的相关信息']",
      "textarea[placeholder*='简介']",
    ]);
    if (descArea) {
      if (descArea.tagName === "TEXTAREA") {
        setNativeInputValue(descArea, task.description || "");
      } else {
        await fillContentEditable(descArea, task.description || "", []);
      }
    }
    return { filled: true };
  },

  async requestUserConfirmation(doc, _task, helpers) {
    helpers.showBanner({
      stage: "等待您确认投稿",
      detail: "B站视频、稿件标题、标签与简介已自动填写。请确认投稿分区与自制声明后点击「立即投稿」。",
      tone: "accent",
    });
    const btns = queryAllDeep(doc, "span.submit-add, button").filter((b) => /立即投稿/.test(b.textContent?.trim() || ""));
    if (btns[0] && !btns[0].dataset.meiyeBound) {
      btns[0].dataset.meiyeBound = "1";
      btns[0].addEventListener("click", () => {
        helpers.onUserClickedSubmit("检测到创作者已点击B站「立即投稿」按钮…");
      });
    }
    return { status: "WAITING_CONFIRM" };
  },

  getPublishResult(doc) {
    const bvMatch = (doc.body?.textContent || "").match(/BV[0-9A-Za-z]{10}/);
    if (bvMatch) {
      return {
        submitted: true,
        published: true,
        externalPostId: bvMatch[0],
        publishedUrl: `https://www.bilibili.com/video/${bvMatch[0]}`,
      };
    }
    return { submitted: false, published: false };
  },

  getPublishStatus(doc) {
    const r = this.getPublishResult(doc);
    if (r.published) return "PUBLISHED";
    return "WAITING_CONFIRM";
  },

  collectMetrics() {
    return null;
  },
};
