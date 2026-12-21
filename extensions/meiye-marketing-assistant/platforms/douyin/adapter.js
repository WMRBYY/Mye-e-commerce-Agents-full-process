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

export const douyinAdapter = {
  id: "douyin",
  name: "抖音",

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
      return { loggedIn: false, requiresCaptcha: true, reason: "抖音创作者后台要求本人完成安全验证" };
    }
    const loginBtn = queryFirstMatching(doc, [
      "button.login",
      "[class*='login-btn']",
      "div[class*='qrcode']",
    ]);
    if (url.includes("/passport") || ( !url.includes("/content/") && loginBtn)) {
      return { loggedIn: false, reason: "尚未登录抖音创作者服务平台" };
    }
    const nickEl = queryFirstMatching(doc, [
      "[class*='avatar-wrapper'] + span",
      "[class*='header'] [class*='name']",
      "[class*='user-info'] [class*='name']",
      ".semi-navigation-footer span",
    ]);
    const actualNickname = nickEl?.textContent?.trim() || "";
    return { loggedIn: true, actualNickname };
  },

  validateContent(task) {
    const titleLen = Array.from(task.title || "").length;
    if (titleLen > 30) {
      return { valid: false, error: `抖音作品标题不能超过 30 字（当前 ${titleLen} 字）` };
    }
    if ((task.hashtags || []).length > 5) {
      return { valid: false, error: "抖音作品最多添加 5 个话题标签" };
    }
    return { valid: true };
  },

  async preparePublish(doc, task) {
    const conn = this.checkConnection(doc);
    if (conn.requiresCaptcha) {
      return { ready: false, status: "WAITING_CONFIRM", reason: conn.reason };
    }
    if (!conn.loggedIn) {
      return { ready: false, status: "WAITING_LOGIN", reason: conn.reason || "请扫码登录抖音创作者服务平台" };
    }
    const match = verifyAccountMatch(conn.actualNickname, task.expectedAccountNickname);
    if (!match.matched) {
      return { ready: false, status: "FAILED", errorCode: "ACCOUNT_MISMATCH", reason: match.reason };
    }
    return { ready: true, actualNickname: conn.actualNickname };
  },

  async uploadMedia(doc, task, helpers) {
    const fileInput = await waitForSelectorDeep(
      doc,
      [
        "input[type='file'][accept*='video']",
        "input[type='file'][accept*='mp4']",
        "label input[type='file']",
        "input[type='file']",
      ],
      22000
    );
    if (!fileInput) {
      throw new Error("未在抖音上传页找到视频文件选择框，请确认当前账号已进入视频发布页");
    }
    const videoFile = await helpers.streamCloudMedia(task.videoReference, "video");
    const ok = injectFileIntoInput(fileInput, videoFile);
    if (!ok) {
      throw new Error("向抖音上传控件注入云端视频失败");
    }

    // 等待视频上传进入编辑表单区域
    const editorReady = await waitForSelectorDeep(
      doc,
      [
        "input[placeholder*='作品标题']",
        "input[placeholder*='填写作品标题']",
        ".zone-container[contenteditable='true']",
        "[data-placeholder*='作品简介']",
      ],
      60000
    );
    if (!editorReady) {
      throw new Error("抖音视频上传超时或页面结构变化，请检查页面上传进度");
    }

    // 可选：注入自定义封面
    if (task.coverReference?.signedUrl) {
      try {
        const coverTriggers = queryAllDeep(doc, "div, button, span").filter((el) =>
          /选择封面|更换封面/.test(el.textContent?.trim() || "")
        );
        if (coverTriggers[0]) {
          coverTriggers[0].click();
          await sleep(800);
          const imgInput = queryFirstMatching(doc, ["input[type='file'][accept*='image']"]);
          if (imgInput) {
            const coverFile = await helpers.streamCloudMedia(task.coverReference, "cover");
            injectFileIntoInput(imgInput, coverFile);
            await sleep(1200);
            const confirmBtns = queryAllDeep(doc, "button").filter((b) => /^(完成|确定|保存)$/.test(b.textContent?.trim() || ""));
            confirmBtns[0]?.click();
          }
        }
      } catch {
        // 封面辅助上传失败不阻断主体视频与文案填写
      }
    }
    return { uploaded: true };
  },

  async fillMetadata(doc, task) {
    if (task.title) {
      const titleInput = queryFirstMatching(doc, [
        "input[placeholder*='作品标题']",
        "input[placeholder*='填写作品标题']",
        ".semi-input-wrapper input.semi-input",
      ]);
      if (titleInput) {
        setNativeInputValue(titleInput, Array.from(task.title).slice(0, 30).join(""));
      }
    }

    const descEditor = queryFirstMatching(doc, [
      ".zone-container[contenteditable='true']",
      "[contenteditable='true'][data-placeholder*='简介']",
      "[contenteditable='true'][data-placeholder*='话题']",
      "div[contenteditable='true']",
    ]);
    if (descEditor) {
      await fillContentEditable(descEditor, task.description || "", (task.hashtags || []).slice(0, 5));
    }

    // 可见范围
    const vis = task.platformOptions?.visibility;
    if (vis && vis !== "公开") {
      const radios = queryAllDeep(doc, "label, span").filter((el) => el.textContent?.trim() === vis);
      radios[0]?.click();
    }

    // 定时发布
    if (task.publishMode === "scheduled" && task.scheduledAt) {
      const schedLabels = queryAllDeep(doc, "label, span").filter((el) => /定时发布/.test(el.textContent?.trim() || ""));
      if (schedLabels[0]) {
        schedLabels[0].click();
        await sleep(400);
        const dtInput = queryFirstMatching(doc, ["input[placeholder*='日期']", "input[placeholder*='时间']", ".semi-datepicker input"]);
        if (dtInput) {
          const dt = new Date(task.scheduledAt);
          const pad = (n) => String(n).padStart(2, "0");
          const formatted = `${dt.getFullYear()}-${pad(dt.getMonth() + 1)}-${pad(dt.getDate())} ${pad(dt.getHours())}:${pad(dt.getMinutes())}`;
          setNativeInputValue(dtInput, formatted);
        }
      }
    }
    return { filled: true };
  },

  async requestUserConfirmation(doc, task, helpers) {
    helpers.showBanner({
      stage: "等待您确认发布",
      detail: "视频与抖音标题、简介、话题已自动填充完成。请核对封面及自主声明后点击页面下方「发布」按钮。",
      tone: "accent",
    });

    // 监听用户点击真实「发布」按钮，回传 SUBMITTED 并在跳转作品管理页后核实
    const pubBtns = queryAllDeep(doc, "button").filter((b) => /^(发布|定时发布)$/.test(b.textContent?.trim() || ""));
    if (pubBtns[0] && !pubBtns[0].dataset.meiyeBound) {
      pubBtns[0].dataset.meiyeBound = "1";
      pubBtns[0].addEventListener("click", () => {
        helpers.onUserClickedSubmit("检测到创作者已点击抖音发布按钮，等待平台跳转确认…");
      });
    }
    return { status: "WAITING_CONFIRM" };
  },

  getPublishResult(doc) {
    const url = doc.location?.href || "";
    if (url.includes("/content/manage")) {
      const firstLink = queryFirstMatching(doc, ["a[href*='douyin.com/video/']"]);
      return {
        submitted: true,
        published: Boolean(firstLink?.href),
        publishedUrl: firstLink?.href || "",
      };
    }
    return { submitted: false, published: false };
  },

  getPublishStatus(doc) {
    const res = this.getPublishResult(doc);
    if (res.published) return "PUBLISHED";
    if (res.submitted) return "SUBMITTED";
    return "WAITING_CONFIRM";
  },

  collectMetrics(doc) {
    const nums = queryAllDeep(doc, "[class*='metric'], [class*='count'], [class*='data-num']")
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
