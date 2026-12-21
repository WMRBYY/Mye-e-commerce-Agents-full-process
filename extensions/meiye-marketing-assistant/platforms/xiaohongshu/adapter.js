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

export const xiaohongshuAdapter = {
  id: "xiaohongshu",
  name: "小红书",

  getCapabilities() {
    return {
      supportsOfficialApi: false,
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
      return { loggedIn: false, requiresCaptcha: true, reason: "小红书要求完成滑动或扫码安全验证" };
    }
    if (url.includes("/login")) {
      return { loggedIn: false, reason: "尚未登录小红书创作者服务平台" };
    }
    const nickEl = queryFirstMatching(doc, [".name-box", ".user-name", "[class*='user_name']", ".account-name"]);
    return { loggedIn: true, actualNickname: nickEl?.textContent?.trim() || "" };
  },

  validateContent(task) {
    const titleLen = Array.from(task.title || "").length;
    if (titleLen < 1 || titleLen > 20) {
      return { valid: false, error: `小红书笔记标题需为 1~20 字（当前 ${titleLen} 字）` };
    }
    const descLen = Array.from(task.description || "").length;
    if (descLen > 1000) {
      return { valid: false, error: `小红书笔记正文上限 1000 字（当前 ${descLen} 字）` };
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
    // 若在图文 Tab，确保切到「上传视频」Tab
    const videoTabs = queryAllDeep(doc, ".creator-tab, span, div").filter((el) => el.textContent?.trim() === "上传视频");
    videoTabs[0]?.click();
    return { ready: true, actualNickname: conn.actualNickname };
  },

  async uploadMedia(doc, task, helpers) {
    const fileInput = await waitForSelectorDeep(
      doc,
      [
        "input.upload-input[type='file']",
        "input[type='file'][accept*='mp4']",
        "input[type='file'][accept*='video']",
        "input[type='file']",
      ],
      20000
    );
    if (!fileInput) {
      throw new Error("未找到小红书视频上传输入框，请确认当前页面处于「发布视频笔记」");
    }
    const videoFile = await helpers.streamCloudMedia(task.videoReference, "video");
    if (!injectFileIntoInput(fileInput, videoFile)) {
      throw new Error("向小红书上传控件注入视频文件失败");
    }

    const titleReady = await waitForSelectorDeep(
      doc,
      [
        "input.d-text[placeholder*='填写标题']",
        "input[placeholder*='标题']",
        ".c-input_inner",
      ],
      60000
    );
    if (!titleReady) {
      throw new Error("小红书视频上传等待超时，请检查页面上传状态");
    }

    if (task.coverReference?.signedUrl) {
      try {
        const editCover = queryAllDeep(doc, "span, button, div").filter((el) => /设置封面|编辑封面|上传封面/.test(el.textContent?.trim() || ""));
        if (editCover[0]) {
          editCover[0].click();
          await sleep(600);
          const imgInput = queryFirstMatching(doc, ["input[type='file'][accept*='image']"]);
          if (imgInput) {
            const coverFile = await helpers.streamCloudMedia(task.coverReference, "cover");
            injectFileIntoInput(imgInput, coverFile);
            await sleep(1000);
            const okBtns = queryAllDeep(doc, "button").filter((b) => /^(确定|完成)$/.test(b.textContent?.trim() || ""));
            okBtns[0]?.click();
          }
        }
      } catch {
        // non-blocking
      }
    }
    return { uploaded: true };
  },

  async fillMetadata(doc, task) {
    const titleInput = queryFirstMatching(doc, [
      "input.d-text[placeholder*='填写标题']",
      "input[placeholder*='填写标题']",
      "input[placeholder*='标题']",
    ]);
    if (titleInput && task.title) {
      setNativeInputValue(titleInput, Array.from(task.title).slice(0, 20).join(""));
    }

    const editor = queryFirstMatching(doc, [
      ".tiptap.ProseMirror[contenteditable='true']",
      ".ql-editor[contenteditable='true']",
      "#post-textarea[contenteditable='true']",
      "div[contenteditable='true']",
    ]);
    if (editor) {
      await fillContentEditable(editor, task.description || "", (task.hashtags || []).slice(0, 10));
    }

    if (task.publishMode === "scheduled" && task.scheduledAt) {
      const schedBtn = queryAllDeep(doc, "label, span").filter((el) => /定时发布/.test(el.textContent?.trim() || ""));
      if (schedBtn[0]) {
        schedBtn[0].click();
        await sleep(350);
        const dtInput = queryFirstMatching(doc, ["input[placeholder*='选择日期']", ".d-datepicker input"]);
        if (dtInput) {
          const dt = new Date(task.scheduledAt);
          const pad = (n) => String(n).padStart(2, "0");
          setNativeInputValue(dtInput, `${dt.getFullYear()}-${pad(dt.getMonth() + 1)}-${pad(dt.getDate())} ${pad(dt.getHours())}:${pad(dt.getMinutes())}`);
        }
      }
    }
    return { filled: true };
  },

  async requestUserConfirmation(doc, _task, helpers) {
    helpers.showBanner({
      stage: "等待您确认发布",
      detail: "小红书笔记标题、正文与话题标签已填充完毕。请核对封面及原创/合作声明后点击「发布」。",
      tone: "accent",
    });
    const pubBtns = queryAllDeep(doc, "button").filter((b) => /^(发布|定时发布)$/.test(b.textContent?.trim() || ""));
    if (pubBtns[0] && !pubBtns[0].dataset.meiyeBound) {
      pubBtns[0].dataset.meiyeBound = "1";
      pubBtns[0].addEventListener("click", () => {
        helpers.onUserClickedSubmit("检测到创作者已点击小红书发布按钮，等待后台完成提交…");
      });
    }
    return { status: "WAITING_CONFIRM" };
  },

  getPublishResult(doc) {
    const url = doc.location?.href || "";
    if (url.includes("published=true") || url.includes("/note-manager")) {
      const noteLink = queryFirstMatching(doc, ["a[href*='xiaohongshu.com/explore/']"]);
      return {
        submitted: true,
        published: Boolean(noteLink?.href),
        publishedUrl: noteLink?.href || "",
      };
    }
    return { submitted: false, published: false };
  },

  getPublishStatus(doc) {
    const r = this.getPublishResult(doc);
    if (r.published) return "PUBLISHED";
    if (r.submitted) return "SUBMITTED";
    return "WAITING_CONFIRM";
  },

  collectMetrics(doc) {
    const nums = queryAllDeep(doc, ".note-data-item span, [class*='count']")
      .map((el) => Number.parseInt((el.textContent || "").replace(/[^\d]/g, ""), 10))
      .filter((n) => Number.isFinite(n));
    if (!nums.length) return null;
    return {
      views: nums[0] ?? null,
      likes: nums[1] ?? null,
      comments: nums[2] ?? null,
      favorites: nums[3] ?? null,
      shares: nums[4] ?? null,
    };
  },
};
