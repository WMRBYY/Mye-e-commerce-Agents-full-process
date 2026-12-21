(() => {
  // marketing-workbench-20261218/extensions/meiye-marketing-assistant/shared/dom-helpers.js
  function sleep(ms) {
    return new Promise((resolve) => setTimeout(resolve, ms));
  }
  function queryDeep(root, selector) {
    if (!root)
      return null;
    const direct = root.querySelector?.(selector);
    if (direct)
      return direct;
    const walker = [];
    const all = root.querySelectorAll ? root.querySelectorAll("*") : [];
    for (const el of all) {
      if (el.shadowRoot)
        walker.push(el.shadowRoot);
      if (el.tagName === "IFRAME") {
        try {
          if (el.contentDocument)
            walker.push(el.contentDocument);
        } catch {}
      }
    }
    for (const subRoot of walker) {
      const found = queryDeep(subRoot, selector);
      if (found)
        return found;
    }
    return null;
  }
  function queryAllDeep(root, selector) {
    const results = [];
    if (!root)
      return results;
    if (root.querySelectorAll) {
      results.push(...root.querySelectorAll(selector));
    }
    const all = root.querySelectorAll ? root.querySelectorAll("*") : [];
    for (const el of all) {
      if (el.shadowRoot) {
        results.push(...queryAllDeep(el.shadowRoot, selector));
      }
      if (el.tagName === "IFRAME") {
        try {
          if (el.contentDocument) {
            results.push(...queryAllDeep(el.contentDocument, selector));
          }
        } catch {}
      }
    }
    return results;
  }
  function queryFirstMatching(root, selectors) {
    for (const sel of selectors) {
      const el = queryDeep(root, sel);
      if (el)
        return el;
    }
    return null;
  }
  async function waitForSelectorDeep(root, selectors, timeoutMs = 20000, intervalMs = 350) {
    const list = Array.isArray(selectors) ? selectors : [selectors];
    const deadline = Date.now() + timeoutMs;
    while (Date.now() < deadline) {
      const found = queryFirstMatching(root, list);
      if (found)
        return found;
      await sleep(intervalMs);
    }
    return null;
  }
  function setNativeInputValue(inputEl, value) {
    if (!inputEl)
      return false;
    inputEl.focus?.();
    const proto = inputEl.tagName === "TEXTAREA" ? window.HTMLTextAreaElement.prototype : window.HTMLInputElement.prototype;
    const descriptor = Object.getOwnPropertyDescriptor(proto, "value");
    if (descriptor && descriptor.set) {
      descriptor.set.call(inputEl, value);
    } else {
      inputEl.value = value;
    }
    inputEl.dispatchEvent(new Event("input", { bubbles: true }));
    inputEl.dispatchEvent(new Event("change", { bubbles: true }));
    inputEl.dispatchEvent(new Event("blur", { bubbles: true }));
    return true;
  }
  async function fillContentEditable(editorEl, text, hashtags = []) {
    if (!editorEl)
      return false;
    editorEl.focus();
    await sleep(120);
    try {
      const doc = editorEl.ownerDocument || document;
      const selection = doc.getSelection?.();
      if (selection) {
        const range = doc.createRange();
        range.selectNodeContents(editorEl);
        selection.removeAllRanges();
        selection.addRange(range);
      }
      doc.execCommand?.("insertText", false, text || "");
    } catch {
      editorEl.textContent = text || "";
    }
    editorEl.dispatchEvent(new InputEvent("input", {
      bubbles: true,
      inputType: "insertText",
      data: text || ""
    }));
    for (const rawTag of hashtags) {
      const clean = String(rawTag || "").trim().replace(/^#+/, "");
      if (!clean)
        continue;
      await sleep(180);
      const topicToken = ` #${clean} `;
      try {
        const doc = editorEl.ownerDocument || document;
        doc.execCommand?.("insertText", false, topicToken);
      } catch {
        editorEl.textContent = `${editorEl.textContent || ""}${topicToken}`;
      }
      editorEl.dispatchEvent(new InputEvent("input", {
        bubbles: true,
        inputType: "insertText",
        data: topicToken
      }));
    }
    editorEl.dispatchEvent(new Event("change", { bubbles: true }));
    return true;
  }
  function injectFileIntoInput(fileInput, file) {
    if (!fileInput || !file)
      return false;
    const dt = new DataTransfer;
    dt.items.add(file);
    fileInput.files = dt.files;
    fileInput.dispatchEvent(new Event("input", { bubbles: true }));
    fileInput.dispatchEvent(new Event("change", { bubbles: true }));
    return fileInput.files && fileInput.files.length > 0;
  }
  function detectHumanVerificationGate(doc = document) {
    const captchaSelectors = [
      "#captcha_container",
      ".captcha-verify-container",
      ".secsdk-captcha-drag-wrapper",
      "iframe[src*='captcha']",
      "iframe[src*='turnstile']",
      "iframe[src*='recaptcha']",
      "iframe[src*='hcaptcha']",
      ".geetest_panel_box"
    ];
    for (const sel of captchaSelectors) {
      const el = queryDeep(doc, sel);
      if (el && el.offsetParent !== null) {
        return true;
      }
    }
    return false;
  }
  function verifyAccountMatch(detectedNickname, expectedNickname) {
    const exp = String(expectedNickname || "").trim();
    const act = String(detectedNickname || "").trim();
    if (!exp || !act) {
      return { matched: true };
    }
    if (exp.toLowerCase() === act.toLowerCase() || act.toLowerCase().includes(exp.toLowerCase()) || exp.toLowerCase().includes(act.toLowerCase())) {
      return { matched: true };
    }
    return {
      matched: false,
      reason: `检测到当前浏览器登录账号「${act}」与任务指定目标账号「${exp}」不一致，已暂停发布以防发错账号。请切换账号或核对后再继续。`
    };
  }
  function renderMeiyeAssistBanner(doc, { stage, detail, tone = "accent" }) {
    const id = "meiye-marketing-assist-banner";
    let bar = doc.getElementById(id);
    if (!bar) {
      bar = doc.createElement("div");
      bar.id = id;
      bar.style.cssText = [
        "position:fixed",
        "right:18px",
        "top:18px",
        "z-index:2147483645",
        "max-width:360px",
        "padding:12px 15px",
        "border-radius:12px",
        "background:#17181c",
        "color:#f5f5f7",
        "border:1px solid rgba(197,247,106,0.45)",
        "box-shadow:0 12px 32px rgba(0,0,0,0.45)",
        "font-family:system-ui,-apple-system,'PingFang SC','Microsoft YaHei',sans-serif",
        "font-size:12.5px",
        "line-height:1.5"
      ].join(";");
      doc.body?.appendChild(bar);
    }
    const accentColor = tone === "error" ? "#ef4444" : tone === "warn" ? "#f59e0b" : "#c5f76a";
    bar.style.borderColor = accentColor;
    bar.innerHTML = "";
    const head = doc.createElement("div");
    head.style.cssText = "display:flex;align-items:center;justify-content:space-between;gap:8px;margin-bottom:4px;";
    const title = doc.createElement("strong");
    title.style.color = accentColor;
    title.textContent = `MeiyeAI 营销助手 · ${stage}`;
    const closeBtn = doc.createElement("button");
    closeBtn.type = "button";
    closeBtn.textContent = "×";
    closeBtn.style.cssText = "background:none;border:none;color:#858893;font-size:16px;cursor:pointer;padding:0 2px;";
    closeBtn.onclick = () => bar.remove();
    head.appendChild(title);
    head.appendChild(closeBtn);
    const body = doc.createElement("div");
    body.style.color = "#a0a3ab";
    body.textContent = detail || "";
    bar.appendChild(head);
    bar.appendChild(body);
  }

  // marketing-workbench-20261218/extensions/meiye-marketing-assistant/platforms/bilibili/adapter.js
  var bilibiliAdapter = {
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
        supportsProductLink: false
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
      if (conn.requiresCaptcha)
        return { ready: false, status: "WAITING_CONFIRM", reason: conn.reason };
      if (!conn.loggedIn)
        return { ready: false, status: "WAITING_LOGIN", reason: conn.reason };
      const match = verifyAccountMatch(conn.actualNickname, task.expectedAccountNickname);
      if (!match.matched) {
        return { ready: false, status: "FAILED", errorCode: "ACCOUNT_MISMATCH", reason: match.reason };
      }
      return { ready: true, actualNickname: conn.actualNickname };
    },
    async uploadMedia(doc, task, helpers) {
      const fileInput = await waitForSelectorDeep(doc, ["input[type='file'][accept*='.mp4']", "input[type='file'][accept*='video']", "input[type='file']"], 22000);
      if (!fileInput) {
        throw new Error("未在B站投稿页找到视频文件上传控件");
      }
      const videoFile = await helpers.streamCloudMedia(task.videoReference, "video");
      if (!injectFileIntoInput(fileInput, videoFile)) {
        throw new Error("向B站投稿页注入云端视频失败");
      }
      const titleReady = await waitForSelectorDeep(doc, ["input[placeholder*='请输入稿件标题']", "input[placeholder*='标题']"], 60000);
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
      const tagInput = queryFirstMatching(doc, ["input[placeholder*='按回车键Enter创建标签']", "input[placeholder*='创建标签']"]);
      if (tagInput && Array.isArray(task.hashtags)) {
        for (const rawTag of task.hashtags.slice(0, 10)) {
          const clean = String(rawTag || "").trim().replace(/^#+/, "");
          if (!clean)
            continue;
          setNativeInputValue(tagInput, clean);
          tagInput.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", code: "Enter", keyCode: 13, bubbles: true }));
          tagInput.dispatchEvent(new KeyboardEvent("keyup", { key: "Enter", code: "Enter", keyCode: 13, bubbles: true }));
          await sleep(160);
        }
      }
      const descArea = queryFirstMatching(doc, [
        "div.ql-editor[contenteditable='true']",
        "textarea[placeholder*='填写更全面的相关信息']",
        "textarea[placeholder*='简介']"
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
        tone: "accent"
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
          publishedUrl: `https://www.bilibili.com/video/${bvMatch[0]}`
        };
      }
      return { submitted: false, published: false };
    },
    getPublishStatus(doc) {
      const r = this.getPublishResult(doc);
      if (r.published)
        return "PUBLISHED";
      return "WAITING_CONFIRM";
    },
    collectMetrics() {
      return null;
    }
  };

  // marketing-workbench-20261218/extensions/meiye-marketing-assistant/platforms/douyin/adapter.js
  var douyinAdapter = {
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
        supportsProductLink: false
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
        "div[class*='qrcode']"
      ]);
      if (url.includes("/passport") || !url.includes("/content/") && loginBtn) {
        return { loggedIn: false, reason: "尚未登录抖音创作者服务平台" };
      }
      const nickEl = queryFirstMatching(doc, [
        "[class*='avatar-wrapper'] + span",
        "[class*='header'] [class*='name']",
        "[class*='user-info'] [class*='name']",
        ".semi-navigation-footer span"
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
      const fileInput = await waitForSelectorDeep(doc, [
        "input[type='file'][accept*='video']",
        "input[type='file'][accept*='mp4']",
        "label input[type='file']",
        "input[type='file']"
      ], 22000);
      if (!fileInput) {
        throw new Error("未在抖音上传页找到视频文件选择框，请确认当前账号已进入视频发布页");
      }
      const videoFile = await helpers.streamCloudMedia(task.videoReference, "video");
      const ok = injectFileIntoInput(fileInput, videoFile);
      if (!ok) {
        throw new Error("向抖音上传控件注入云端视频失败");
      }
      const editorReady = await waitForSelectorDeep(doc, [
        "input[placeholder*='作品标题']",
        "input[placeholder*='填写作品标题']",
        ".zone-container[contenteditable='true']",
        "[data-placeholder*='作品简介']"
      ], 60000);
      if (!editorReady) {
        throw new Error("抖音视频上传超时或页面结构变化，请检查页面上传进度");
      }
      if (task.coverReference?.signedUrl) {
        try {
          const coverTriggers = queryAllDeep(doc, "div, button, span").filter((el) => /选择封面|更换封面/.test(el.textContent?.trim() || ""));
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
        } catch {}
      }
      return { uploaded: true };
    },
    async fillMetadata(doc, task) {
      if (task.title) {
        const titleInput = queryFirstMatching(doc, [
          "input[placeholder*='作品标题']",
          "input[placeholder*='填写作品标题']",
          ".semi-input-wrapper input.semi-input"
        ]);
        if (titleInput) {
          setNativeInputValue(titleInput, Array.from(task.title).slice(0, 30).join(""));
        }
      }
      const descEditor = queryFirstMatching(doc, [
        ".zone-container[contenteditable='true']",
        "[contenteditable='true'][data-placeholder*='简介']",
        "[contenteditable='true'][data-placeholder*='话题']",
        "div[contenteditable='true']"
      ]);
      if (descEditor) {
        await fillContentEditable(descEditor, task.description || "", (task.hashtags || []).slice(0, 5));
      }
      const vis = task.platformOptions?.visibility;
      if (vis && vis !== "公开") {
        const radios = queryAllDeep(doc, "label, span").filter((el) => el.textContent?.trim() === vis);
        radios[0]?.click();
      }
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
        tone: "accent"
      });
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
          publishedUrl: firstLink?.href || ""
        };
      }
      return { submitted: false, published: false };
    },
    getPublishStatus(doc) {
      const res = this.getPublishResult(doc);
      if (res.published)
        return "PUBLISHED";
      if (res.submitted)
        return "SUBMITTED";
      return "WAITING_CONFIRM";
    },
    collectMetrics(doc) {
      const nums = queryAllDeep(doc, "[class*='metric'], [class*='count'], [class*='data-num']").map((el) => Number.parseInt((el.textContent || "").replace(/[^\d]/g, ""), 10)).filter((n) => Number.isFinite(n));
      if (!nums.length)
        return null;
      return {
        views: nums[0] ?? null,
        likes: nums[1] ?? null,
        comments: nums[2] ?? null,
        favorites: nums[3] ?? null,
        shares: nums[4] ?? null
      };
    }
  };

  // marketing-workbench-20261218/extensions/meiye-marketing-assistant/platforms/instagram/adapter.js
  var instagramAdapter = {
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
        supportsProductLink: false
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
      if (conn.requiresCaptcha)
        return { ready: false, status: "WAITING_CONFIRM", reason: conn.reason };
      if (!conn.loggedIn)
        return { ready: false, status: "WAITING_LOGIN", reason: conn.reason };
      const match = verifyAccountMatch(conn.actualNickname, task.expectedAccountNickname);
      if (!match.matched) {
        return { ready: false, status: "FAILED", errorCode: "ACCOUNT_MISMATCH", reason: match.reason };
      }
      if (!queryFirstMatching(doc, ["div[role='dialog'] input[type='file']"])) {
        const createSvg = queryFirstMatching(doc, [
          "svg[aria-label*='New post']",
          "svg[aria-label*='新帖子']",
          "svg[aria-label*='创建']"
        ]);
        createSvg?.closest("a, div[role='button'], button")?.click();
        await sleep(700);
      }
      return { ready: true };
    },
    async uploadMedia(doc, task, helpers) {
      const fileInput = await waitForSelectorDeep(doc, ["div[role='dialog'] input[type='file']", "input[type='file'][accept*='video']"], 15000);
      if (!fileInput) {
        await helpers.triggerGuidedManualFallback("请点击 Instagram 左侧栏「+ 创建」选择已准备的视频并粘贴文案。");
        return { uploaded: false, manualFallback: true };
      }
      const videoFile = await helpers.streamCloudMedia(task.videoReference, "video");
      if (!injectFileIntoInput(fileInput, videoFile)) {
        await helpers.triggerGuidedManualFallback("Instagram 上传框需要手动拖入视频，已为您准备素材与剪贴板文案。");
        return { uploaded: false, manualFallback: true };
      }
      for (let step = 0;step < 2; step += 1) {
        await sleep(1800);
        const nextBtns = queryAllDeep(doc, "div[role='dialog'] div[role='button'], div[role='dialog'] button").filter((el) => /^(Next|下一步)$/i.test(el.textContent?.trim() || ""));
        nextBtns[0]?.click();
      }
      await sleep(1000);
      return { uploaded: true };
    },
    async fillMetadata(doc, task) {
      const captionBox = await waitForSelectorDeep(doc, [
        "div[role='dialog'] div[aria-label*='Write a caption'][contenteditable='true']",
        "div[role='dialog'] div[aria-label*='输入说明文字'][contenteditable='true']",
        "div[role='dialog'] div[role='textbox'][contenteditable='true']"
      ], 1e4);
      if (captionBox) {
        await fillContentEditable(captionBox, task.description || "", (task.hashtags || []).slice(0, 15));
      }
      return { filled: Boolean(captionBox) };
    },
    async requestUserConfirmation(doc, _task, helpers) {
      helpers.showBanner({
        stage: "等待您点击分享 (Share)",
        detail: "Instagram Reels 视频与文案已准备就绪，请核对画面裁切与封面后点击右上角「Share / 分享」。",
        tone: "accent"
      });
      const shareBtns = queryAllDeep(doc, "div[role='dialog'] div[role='button'], div[role='dialog'] button").filter((el) => /^(Share|分享)$/i.test(el.textContent?.trim() || ""));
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
    }
  };

  // marketing-workbench-20261218/extensions/meiye-marketing-assistant/platforms/kuaishou/adapter.js
  var kuaishouAdapter = {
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
        supportsProductLink: false
      };
    },
    checkConnection(doc = document) {
      const url = doc.location?.href || "";
      if (detectHumanVerificationGate(doc)) {
        return { loggedIn: false, requiresCaptcha: true, reason: "快手创作者服务平台要求本人完成人机验证" };
      }
      if (url.includes("passport.kuaishou.com") || !url.includes("/article/") && queryFirstMatching(doc, ["a[href*='passport']", "button[class*='login']"])) {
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
      if (conn.requiresCaptcha)
        return { ready: false, status: "WAITING_CONFIRM", reason: conn.reason };
      if (!conn.loggedIn)
        return { ready: false, status: "WAITING_LOGIN", reason: conn.reason };
      const match = verifyAccountMatch(conn.actualNickname, task.expectedAccountNickname);
      if (!match.matched) {
        return { ready: false, status: "FAILED", errorCode: "ACCOUNT_MISMATCH", reason: match.reason };
      }
      return { ready: true, actualNickname: conn.actualNickname };
    },
    async uploadMedia(doc, task, helpers) {
      const fileInput = await waitForSelectorDeep(doc, ["input[type='file'][accept*='video']", "input[type='file'][accept*='.mp4']", "input[type='file']"], 20000);
      if (!fileInput) {
        throw new Error("未在快手发布页找到视频上传文件框");
      }
      const videoFile = await helpers.streamCloudMedia(task.videoReference, "video");
      if (!injectFileIntoInput(fileInput, videoFile)) {
        throw new Error("向快手上传控件注入云端视频失败");
      }
      const editorReady = await waitForSelectorDeep(doc, ["#work-description-edit[contenteditable='true']", "[placeholder*='添加合适的话题和描述']", "div[contenteditable='true']", "textarea"], 60000);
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
        } catch {}
      }
      return { uploaded: true };
    },
    async fillMetadata(doc, task) {
      const descEditor = queryFirstMatching(doc, [
        "#work-description-edit[contenteditable='true']",
        "div[contenteditable='true']"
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
        tone: "accent"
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
      if (r.published)
        return "PUBLISHED";
      if (r.submitted)
        return "SUBMITTED";
      return "WAITING_CONFIRM";
    },
    collectMetrics() {
      return null;
    }
  };

  // marketing-workbench-20261218/extensions/meiye-marketing-assistant/platforms/tiktok/adapter.js
  var tiktokAdapter = {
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
        supportsProductLink: false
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
      if (conn.requiresCaptcha)
        return { ready: false, status: "WAITING_CONFIRM", reason: conn.reason };
      if (!conn.loggedIn)
        return { ready: false, status: "WAITING_LOGIN", reason: conn.reason };
      const match = verifyAccountMatch(conn.actualNickname, task.expectedAccountNickname);
      if (!match.matched) {
        return { ready: false, status: "FAILED", errorCode: "ACCOUNT_MISMATCH", reason: match.reason };
      }
      return { ready: true, actualNickname: conn.actualNickname };
    },
    async uploadMedia(doc, task, helpers) {
      const fileInput = await waitForSelectorDeep(doc, ["input[type='file'][accept*='video']", "input[type='file']"], 15000);
      if (!fileInput) {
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
        "div[contenteditable='true']"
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
        tone: "accent"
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
    }
  };

  // marketing-workbench-20261218/extensions/meiye-marketing-assistant/platforms/wechat-channels/adapter.js
  var wechatChannelsAdapter = {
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
        supportsProductLink: false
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
      if (conn.requiresCaptcha)
        return { ready: false, status: "WAITING_CONFIRM", reason: conn.reason };
      if (!conn.loggedIn)
        return { ready: false, status: "WAITING_LOGIN", reason: conn.reason };
      const match = verifyAccountMatch(conn.actualNickname, task.expectedAccountNickname);
      if (!match.matched) {
        return { ready: false, status: "FAILED", errorCode: "ACCOUNT_MISMATCH", reason: match.reason };
      }
      return { ready: true, actualNickname: conn.actualNickname };
    },
    async uploadMedia(doc, task, helpers) {
      const fileInput = await waitForSelectorDeep(doc, ["input[type='file'][accept*='video']", "input[type='file']"], 25000);
      if (!fileInput) {
        throw new Error("未在微信视频号发表页（含 Shadow DOM）找到视频上传框");
      }
      const videoFile = await helpers.streamCloudMedia(task.videoReference, "video");
      if (!injectFileIntoInput(fileInput, videoFile)) {
        throw new Error("向微信视频号上传控件注入云端视频失败");
      }
      const ready = await waitForSelectorDeep(doc, [
        "input[placeholder*='概括视频主要内容']",
        "input[placeholder*='短标题']",
        ".input-editor[contenteditable='true']"
      ], 60000);
      if (!ready) {
        throw new Error("微信视频号视频上传等待超时，请检查页面进度");
      }
      return { uploaded: true };
    },
    async fillMetadata(doc, task) {
      const descEditor = queryFirstMatching(doc, [
        ".input-editor[contenteditable='true']",
        "div[data-placeholder*='添加描述'][contenteditable='true']",
        "div[contenteditable='true']"
      ]);
      if (descEditor) {
        await fillContentEditable(descEditor, task.description || "", (task.hashtags || []).slice(0, 8));
      }
      const shortTitleInput = queryFirstMatching(doc, [
        "input[placeholder*='概括视频主要内容']",
        "input[placeholder*='短标题']"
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
        tone: "accent"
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
      if (r.published)
        return "PUBLISHED";
      if (r.submitted)
        return "SUBMITTED";
      return "WAITING_CONFIRM";
    },
    collectMetrics() {
      return null;
    }
  };

  // marketing-workbench-20261218/extensions/meiye-marketing-assistant/platforms/x/adapter.js
  var xAdapter = {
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
        supportsProductLink: false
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
      if (!text)
        return { valid: true };
      return { valid: true };
    },
    async preparePublish(doc, task) {
      const conn = this.checkConnection(doc);
      if (conn.requiresCaptcha)
        return { ready: false, status: "WAITING_CONFIRM", reason: conn.reason };
      if (!conn.loggedIn)
        return { ready: false, status: "WAITING_LOGIN", reason: conn.reason };
      const match = verifyAccountMatch(conn.actualNickname, task.expectedAccountNickname);
      if (!match.matched) {
        return { ready: false, status: "FAILED", errorCode: "ACCOUNT_MISMATCH", reason: match.reason };
      }
      return { ready: true, actualNickname: conn.actualNickname };
    },
    async uploadMedia(doc, task, helpers) {
      const fileInput = await waitForSelectorDeep(doc, ["input[data-testid='fileInput'][type='file']", "input[type='file']"], 18000);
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
      const editor = await waitForSelectorDeep(doc, ["div[data-testid='tweetTextarea_0'][contenteditable='true']", "div[role='textbox'][contenteditable='true']"], 12000);
      if (editor) {
        await fillContentEditable(editor, task.description || "", (task.hashtags || []).slice(0, 4));
      }
      return { filled: Boolean(editor) };
    },
    async requestUserConfirmation(doc, _task, helpers) {
      helpers.showBanner({
        stage: "等待您点击 Post",
        detail: "X 视频与推文内容已填充完毕，请等待视频转码进度条完成后点击「Post」发出。",
        tone: "accent"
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
    }
  };

  // marketing-workbench-20261218/extensions/meiye-marketing-assistant/platforms/xiaohongshu/adapter.js
  var xiaohongshuAdapter = {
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
        supportsProductLink: false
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
      if (conn.requiresCaptcha)
        return { ready: false, status: "WAITING_CONFIRM", reason: conn.reason };
      if (!conn.loggedIn)
        return { ready: false, status: "WAITING_LOGIN", reason: conn.reason };
      const match = verifyAccountMatch(conn.actualNickname, task.expectedAccountNickname);
      if (!match.matched) {
        return { ready: false, status: "FAILED", errorCode: "ACCOUNT_MISMATCH", reason: match.reason };
      }
      const videoTabs = queryAllDeep(doc, ".creator-tab, span, div").filter((el) => el.textContent?.trim() === "上传视频");
      videoTabs[0]?.click();
      return { ready: true, actualNickname: conn.actualNickname };
    },
    async uploadMedia(doc, task, helpers) {
      const fileInput = await waitForSelectorDeep(doc, [
        "input.upload-input[type='file']",
        "input[type='file'][accept*='mp4']",
        "input[type='file'][accept*='video']",
        "input[type='file']"
      ], 20000);
      if (!fileInput) {
        throw new Error("未找到小红书视频上传输入框，请确认当前页面处于「发布视频笔记」");
      }
      const videoFile = await helpers.streamCloudMedia(task.videoReference, "video");
      if (!injectFileIntoInput(fileInput, videoFile)) {
        throw new Error("向小红书上传控件注入视频文件失败");
      }
      const titleReady = await waitForSelectorDeep(doc, [
        "input.d-text[placeholder*='填写标题']",
        "input[placeholder*='标题']",
        ".c-input_inner"
      ], 60000);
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
        } catch {}
      }
      return { uploaded: true };
    },
    async fillMetadata(doc, task) {
      const titleInput = queryFirstMatching(doc, [
        "input.d-text[placeholder*='填写标题']",
        "input[placeholder*='填写标题']",
        "input[placeholder*='标题']"
      ]);
      if (titleInput && task.title) {
        setNativeInputValue(titleInput, Array.from(task.title).slice(0, 20).join(""));
      }
      const editor = queryFirstMatching(doc, [
        ".tiptap.ProseMirror[contenteditable='true']",
        ".ql-editor[contenteditable='true']",
        "#post-textarea[contenteditable='true']",
        "div[contenteditable='true']"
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
        tone: "accent"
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
          publishedUrl: noteLink?.href || ""
        };
      }
      return { submitted: false, published: false };
    },
    getPublishStatus(doc) {
      const r = this.getPublishResult(doc);
      if (r.published)
        return "PUBLISHED";
      if (r.submitted)
        return "SUBMITTED";
      return "WAITING_CONFIRM";
    },
    collectMetrics(doc) {
      const nums = queryAllDeep(doc, ".note-data-item span, [class*='count']").map((el) => Number.parseInt((el.textContent || "").replace(/[^\d]/g, ""), 10)).filter((n) => Number.isFinite(n));
      if (!nums.length)
        return null;
      return {
        views: nums[0] ?? null,
        likes: nums[1] ?? null,
        comments: nums[2] ?? null,
        favorites: nums[3] ?? null,
        shares: nums[4] ?? null
      };
    }
  };

  // marketing-workbench-20261218/extensions/meiye-marketing-assistant/platforms/youtube/adapter.js
  var youtubeAdapter = {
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
        supportsProductLink: false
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
      if (conn.requiresCaptcha)
        return { ready: false, status: "WAITING_CONFIRM", reason: conn.reason };
      if (!conn.loggedIn)
        return { ready: false, status: "WAITING_LOGIN", reason: conn.reason };
      const match = verifyAccountMatch(conn.actualNickname, task.expectedAccountNickname);
      if (!match.matched) {
        return { ready: false, status: "FAILED", errorCode: "ACCOUNT_MISMATCH", reason: match.reason };
      }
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
      const fileInput = await waitForSelectorDeep(doc, ["ytcp-uploads-file-picker input[type='file']", "input[type='file']"], 20000);
      if (!fileInput) {
        throw new Error("未找到 YouTube Studio 上传文件选择器，请点击右上角「创建 → 上传视频」");
      }
      const videoFile = await helpers.streamCloudMedia(task.videoReference, "video");
      if (!injectFileIntoInput(fileInput, videoFile)) {
        throw new Error("向 YouTube Studio 注入云端视频文件失败");
      }
      const titleBox = await waitForSelectorDeep(doc, ["#title-textarea #textbox[contenteditable='true']", "ytcp-social-suggestions-textbox#title-textarea #textbox"], 45000);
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
        const fullDesc = [task.description || "", (task.hashtags || []).map((t) => `#${String(t).replace(/^#/, "")}`).join(" ")].filter(Boolean).join(`

`).replace(/[<>]/g, "");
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
        tone: "accent"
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
    }
  };

  // marketing-workbench-20261218/extensions/meiye-marketing-assistant/platforms/registry.js
  var PLATFORM_ADAPTERS = {
    douyin: douyinAdapter,
    xiaohongshu: xiaohongshuAdapter,
    kuaishou: kuaishouAdapter,
    wechat_channels: wechatChannelsAdapter,
    bilibili: bilibiliAdapter,
    youtube: youtubeAdapter,
    tiktok: tiktokAdapter,
    instagram: instagramAdapter,
    x: xAdapter
  };
  function getPlatformAdapter(platformId) {
    return PLATFORM_ADAPTERS[platformId] || null;
  }

  // marketing-workbench-20261218/extensions/meiye-marketing-assistant/services/follower-collectors.js
  function parseCountText(raw) {
    if (raw == null)
      return null;
    if (typeof raw === "number" && Number.isFinite(raw))
      return Math.round(raw);
    const str = String(raw).replace(/,/g, "").trim();
    const m = str.match(/^([\d.]+)\s*(万|萬|亿|K|M|w)?/i);
    if (!m)
      return null;
    const unit = (m[2] || "").toLowerCase();
    const mult = unit === "万" || unit === "萬" || unit === "w" ? 1e4 : unit === "亿" ? 1e8 : unit === "k" ? 1000 : unit === "m" ? 1e6 : 1;
    const val = Math.round(parseFloat(m[1]) * mult);
    return Number.isFinite(val) && val >= 0 ? val : null;
  }
  function formatDayStr(input) {
    const d = input instanceof Date ? input : new Date(input);
    if (Number.isNaN(d.getTime()))
      return "";
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
  }
  function extractWeChatShadowText(doc) {
    const host = doc.querySelector("wujie-app");
    const root = host?.shadowRoot;
    if (!root)
      return "";
    const walker = doc.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    const parts = [];
    let node = walker.nextNode();
    while (node) {
      const tag = node.parentElement?.tagName || "";
      if (!/^(STYLE|SCRIPT)$/i.test(tag)) {
        const txt = (node.textContent || "").trim().replace(/\s+/g, " ");
        if (txt)
          parts.push(txt);
      }
      node = walker.nextNode();
    }
    return parts.join(" | ");
  }
  async function collectCreatorFollowerSnapshot(platform, doc) {
    const norm = String(platform || "").replace(/_/g, "-").toLowerCase();
    if (norm === "bilibili") {
      const [statRes, graphRes] = await Promise.all([
        fetch("/x/web/index/stat", { credentials: "include" }).then((r) => r.ok ? r.json() : null).catch(() => null),
        fetch("/x/web/data/v2/overview/stat/graph?period=2&s_locale=zh_CN&type=fan", { credentials: "include" }).then((r) => r.ok ? r.json() : null).catch(() => null)
      ]);
      const total = parseCountText(statRes?.data?.total_fans);
      if (total == null)
        return null;
      const todayNet = parseCountText(statRes?.data?.incr_fans);
      const tendency = Array.isArray(graphRes?.data?.tendency) ? graphRes.data.tendency : [];
      const history = tendency.map((item) => ({
        day: formatDayStr(Number(item?.date_key) * 1000),
        net: typeof item?.total_inc === "number" ? Math.round(item.total_inc) : null
      })).filter((h) => h.day && h.net != null);
      return {
        platform: "bilibili",
        totalFollowers: total,
        todayNet: todayNet ?? undefined,
        history
      };
    }
    if (norm === "douyin") {
      const info = await fetch("/web/api/media/user/info/", { credentials: "include" }).then((r) => r.ok ? r.json() : null).catch(() => null);
      let total = parseCountText(info?.user?.follower_count);
      if (total == null) {
        const m = (doc.body?.innerText || "").match(/粉丝\s*\n?\s*([\d,.]+\s*[万wW亿]?)/);
        total = m ? parseCountText(m[1]) : null;
      }
      if (total == null)
        return null;
      return { platform: "douyin", totalFollowers: total, history: [] };
    }
    if (norm === "xiaohongshu") {
      const res = await fetch("/api/galaxy/creator/data/fans/overall_new", { credentials: "include" }).then((r) => r.ok ? r.json() : null).catch(() => null);
      const thirty = res?.data?.thirty;
      if (thirty && thirty.fans_count != null) {
        const total = parseCountText(thirty.fans_count);
        const gainMap = Object.fromEntries((thirty.rise_fans_list || []).map((i) => [i.date, parseCountText(i.count)]));
        const lossMap = Object.fromEntries((thirty.leave_fans_list || []).map((i) => [i.date, parseCountText(i.count)]));
        const history = (thirty.fans_list || []).map((i) => ({
          day: formatDayStr(i.date),
          total: parseCountText(i.count),
          gain: gainMap[i.date] ?? undefined,
          loss: lossMap[i.date] ?? undefined
        })).filter((h) => h.day && h.total != null);
        if (total != null) {
          return { platform: "xiaohongshu", totalFollowers: total, history };
        }
      }
      const m = (doc.body?.innerText || "").match(/粉丝(?:数)?\s*\n?\s*([\d,.]+\s*[万wW]?)/);
      const fallbackTotal = m ? parseCountText(m[1]) : null;
      return fallbackTotal != null ? { platform: "xiaohongshu", totalFollowers: fallbackTotal, history: [] } : null;
    }
    if (norm === "wechat-channels") {
      const shadowText = extractWeChatShadowText(doc) || doc.body?.innerText || "";
      const totalMatch = shadowText.match(/关注者(?:总数)?\s*(?:\|\s*)?([\d,.]+\s*[万wW]?)/);
      const total = totalMatch ? parseCountText(totalMatch[1]) : null;
      if (total == null)
        return null;
      const history = [];
      const rowRe = /(\d{4})\/(\d{1,2})\/(\d{1,2})\s*\|\s*(-?[\d,]+)\s*\|\s*([\d,]+)\s*\|\s*([\d,]+)\s*\|\s*([\d,]+)/g;
      let m = rowRe.exec(shadowText);
      while (m) {
        const day = `${m[1]}-${m[2].padStart(2, "0")}-${m[3].padStart(2, "0")}`;
        const dayTotal = parseCountText(m[7]);
        if (dayTotal != null) {
          history.push({
            day,
            total: dayTotal,
            net: Number.parseInt(m[4].replace(/,/g, ""), 10),
            gain: parseCountText(m[5]) ?? undefined,
            loss: parseCountText(m[6]) ?? undefined
          });
        }
        m = rowRe.exec(shadowText);
      }
      return { platform: "wechat-channels", totalFollowers: total, history };
    }
    if (norm === "kuaishou") {
      const bodyText = doc.body?.innerText || "";
      const m = bodyText.match(/粉丝(?:总数|数)?\s*\n?\s*([\d,.]+\s*[万wW]?)/);
      const total = m ? parseCountText(m[1]) : null;
      return total != null ? { platform: "kuaishou", totalFollowers: total, history: [] } : null;
    }
    if (norm === "youtube") {
      const text = doc.body?.innerText || "";
      const m = text.match(/(?:当前订阅人数|Current subscribers)\s*\n?\s*([\d,.]+\s*[万KM]?)/i);
      const total = m ? parseCountText(m[1]) : null;
      return total != null ? { platform: "youtube", totalFollowers: total, history: [] } : null;
    }
    if (norm === "x") {
      const el = doc.querySelector('a[href$="/verified_followers"], a[href$="/followers"]');
      const total = el ? parseCountText((el.innerText || "").replace(/\n/g, " ")) : null;
      return total != null ? { platform: "x", totalFollowers: total, history: [] } : null;
    }
    if (norm === "instagram") {
      const m = (doc.body?.innerText || "").match(/([\d,.]+\s*[万KM]?)\s*(?:位粉丝|粉丝|followers)/i);
      const total = m ? parseCountText(m[1]) : null;
      return total != null ? { platform: "instagram", totalFollowers: total, history: [] } : null;
    }
    if (norm === "tiktok") {
      const m = (doc.body?.innerText || "").match(/([\d,.]+\s*[万KM]?)\s*(?:Followers|粉丝)/i);
      const total = m ? parseCountText(m[1]) : null;
      return total != null ? { platform: "tiktok", totalFollowers: total, history: [] } : null;
    }
    return null;
  }

  // marketing-workbench-20261218/extensions/meiye-marketing-assistant/services/metrics-collectors.js
  function parseCount(raw) {
    if (raw == null)
      return null;
    if (typeof raw === "number") {
      if (!Number.isFinite(raw) || raw < 0)
        return null;
      return Math.round(raw);
    }
    const str = String(raw).replace(/,/g, "").trim().replace(/\+$/, "");
    if (!str || str === "-" || str === "--")
      return null;
    const m = str.match(/^([\d.]+)\s*(万|萬|亿|k|m|w)?$/i);
    if (!m)
      return null;
    const unit = (m[2] || "").toLowerCase();
    const mult = unit === "万" || unit === "萬" || unit === "w" ? 1e4 : unit === "亿" ? 1e8 : unit === "k" ? 1000 : unit === "m" ? 1e6 : 1;
    const val = Math.round(parseFloat(m[1]) * mult);
    return Number.isFinite(val) && val >= 0 ? val : null;
  }
  function normText(raw) {
    return String(raw || "").replace(/\s+/g, "").replace(/[，。！？、,.!?;；:："'“”‘’#]/g, "").toLowerCase();
  }
  function extractExternalIdFromUrl(platform, rawUrl) {
    const s = String(rawUrl || "").trim();
    if (!s)
      return "";
    const norm = String(platform || "").replace(/-/g, "_").toLowerCase();
    if (norm === "douyin") {
      const m = s.match(/(?:\/video\/|\/note\/|modal_id=|aweme_id=|vid=)(\d{8,})/);
      return m ? m[1] : "";
    }
    if (norm === "bilibili") {
      const m = s.match(/(BV[0-9A-Za-z]{10}|av\d+)/);
      return m ? m[1] : "";
    }
    if (norm === "xiaohongshu") {
      const m = s.match(/\/(?:explore|discovery\/item|item|notes?)\/([0-9a-fA-F]{24})/);
      return m ? m[1] : "";
    }
    if (norm === "kuaishou") {
      const m = s.match(/(?:\/short-video\/|\/fw\/photo\/|photoId=)([0-9A-Za-z]{8,32})/);
      return m ? m[1] : "";
    }
    return "";
  }
  function pickProductFromDouyinItem(item) {
    const skipTag = (tag) => {
      const t = String(tag || "").trim();
      return t === "位置" || t === "地点" || t.toLowerCase() === "poi";
    };
    if (item?.anchor_info && !skipTag(item.anchor_info.title_tag)) {
      const t = String(item.anchor_info.title || "").trim();
      if (t)
        return t;
    }
    if (Array.isArray(item?.anchors)) {
      for (const anc of item.anchors) {
        if (skipTag(anc?.title_tag))
          continue;
        const t = String(anc?.title || "").trim();
        if (t)
          return t;
      }
    }
    return "";
  }
  function matchItem(list, { externalId, title }, getId, getTitle) {
    if (!Array.isArray(list) || !list.length)
      return null;
    if (externalId) {
      const byId = list.find((it) => String(getId(it) || "") === externalId);
      if (byId)
        return byId;
    }
    const targetTitle = normText(title);
    if (targetTitle) {
      const exact = list.find((it) => normText(getTitle(it)) === targetTitle);
      if (exact)
        return exact;
      const partial = list.find((it) => {
        const candidate = normText(getTitle(it));
        return candidate && (candidate.includes(targetTitle) || targetTitle.includes(candidate));
      });
      if (partial)
        return partial;
      return null;
    }
    return externalId ? null : list[0];
  }
  function fallbackDouyinDomMetrics(doc, opts = {}) {
    const cards = Array.from(doc?.querySelectorAll?.("[class*='video-card'], [class*='work-item'], [class*='content-item']") || []);
    const targetId = extractExternalIdFromUrl("douyin", opts.publishedUrl);
    const targetTitle = normText(opts.title);
    for (const card of cards) {
      const text = (card.innerText || card.textContent || "").replace(/\s+/g, " ").trim();
      const link = card.querySelector?.("a[href*='douyin.com/video/']");
      if (targetId && link?.href && !link.href.includes(targetId))
        continue;
      if (targetTitle && !targetId && !normText(text).includes(targetTitle))
        continue;
      const grab = (labelRe) => {
        const m = text.match(labelRe);
        return m ? parseCount(m[1]) : null;
      };
      const views = grab(/(?:播放|观看)\s*[:：]?\s*([\d,.]+\s*[万wW亿]?)/);
      const likes = grab(/(?:点赞|赞)\s*[:：]?\s*([\d,.]+\s*[万wW亿]?)/);
      const comments = grab(/评论\s*[:：]?\s*([\d,.]+\s*[万wW亿]?)/);
      const favorites = grab(/收藏\s*[:：]?\s*([\d,.]+\s*[万wW亿]?)/);
      const shares = grab(/(?:分享|转发)\s*[:：]?\s*([\d,.]+\s*[万wW亿]?)/);
      if (views != null || likes != null || comments != null || favorites != null || shares != null) {
        return {
          externalPostId: targetId || extractExternalIdFromUrl("douyin", link?.href || ""),
          publishedUrl: link?.href || opts.publishedUrl || "",
          title: opts.title || "",
          coverUrl: String(card.querySelector?.("img")?.src || "").trim(),
          views,
          likes,
          comments,
          favorites,
          shares
        };
      }
    }
    return null;
  }
  async function collectCreatorWorkMetrics(platform, doc, opts = {}) {
    const norm = String(platform || "").replace(/-/g, "_").toLowerCase();
    const externalId = extractExternalIdFromUrl(norm, opts.publishedUrl);
    const title = String(opts.title || "").trim();
    if (norm === "douyin") {
      const data = await fetch("/janus/douyin/creator/pc/work_list?status=0&count=30&cursor=0", {
        credentials: "include"
      }).then((r) => r.ok ? r.json() : null).catch(() => null);
      const list = Array.isArray(data?.aweme_list) ? data.aweme_list : [];
      const matched = matchItem(list, { externalId, title }, (it) => it?.aweme_id, (it) => it?.desc);
      if (matched) {
        const st = matched.statistics || {};
        return {
          externalPostId: matched.aweme_id || externalId || "",
          publishedUrl: matched.aweme_id ? `https://www.douyin.com/video/${matched.aweme_id}` : opts.publishedUrl || "",
          title: String(matched.desc || title || "").trim(),
          productName: pickProductFromDouyinItem(matched),
          coverUrl: String(matched.video?.cover?.url_list?.[0] || matched.video?.origin_cover?.url_list?.[0] || matched.video?.dynamic_cover?.url_list?.[0] || "").trim(),
          views: parseCount(st.play_count),
          likes: parseCount(st.digg_count),
          comments: parseCount(st.comment_count),
          favorites: parseCount(st.collect_count),
          shares: parseCount(st.share_count)
        };
      }
      return fallbackDouyinDomMetrics(doc, opts);
    }
    if (norm === "bilibili") {
      const data = await fetch("/x/web/archives?status=pubed&pn=1&ps=30", {
        credentials: "include"
      }).then((r) => r.ok ? r.json() : null).catch(() => null);
      const list = Array.isArray(data?.data?.arc_audits) ? data.data.arc_audits : [];
      const matched = matchItem(list, { externalId, title }, (it) => it?.Archive?.bvid || it?.bvid, (it) => it?.Archive?.title || it?.title);
      if (!matched)
        return null;
      const arc = matched.Archive || matched;
      const st = matched.stat || arc.stat || {};
      const bvid = arc.bvid || externalId || "";
      return {
        externalPostId: bvid,
        publishedUrl: bvid ? `https://www.bilibili.com/video/${bvid}` : opts.publishedUrl || "",
        title: String(arc.title || title || "").trim(),
        coverUrl: String(arc.cover || "").trim(),
        views: parseCount(st.view),
        likes: parseCount(st.like),
        comments: parseCount(st.reply),
        favorites: parseCount(st.favorite),
        shares: parseCount(st.share)
      };
    }
    if (norm === "xiaohongshu") {
      const data = await fetch("/api/galaxy/creator/note/user/posted?tab=0&page=0", {
        credentials: "include"
      }).then((r) => r.ok ? r.json() : null).catch(() => null);
      const list = Array.isArray(data?.data?.notes) ? data.data.notes : Array.isArray(data?.data?.note_list) ? data.data.note_list : [];
      const matched = matchItem(list, { externalId, title }, (it) => it?.id || it?.note_id, (it) => it?.display_title || it?.title);
      if (!matched)
        return null;
      const noteId = matched.id || matched.note_id || externalId || "";
      return {
        externalPostId: noteId,
        publishedUrl: noteId ? `https://www.xiaohongshu.com/explore/${noteId}` : opts.publishedUrl || "",
        title: String(matched.display_title || matched.title || title || "").trim(),
        coverUrl: String(matched.cover?.url || matched.cover_url || matched.images_list?.[0]?.url || "").trim(),
        views: parseCount(matched.view_count ?? matched.read_count),
        likes: parseCount(matched.likes ?? matched.liked_count),
        comments: parseCount(matched.comments_count ?? matched.comment_count),
        favorites: parseCount(matched.collected_count ?? matched.collect_count),
        shares: parseCount(matched.shared_count ?? matched.share_count)
      };
    }
    return null;
  }

  // marketing-workbench-20261218/extensions/meiye-marketing-assistant/content-scripts/creator-executor-entry.js
  if (!window.__MEIYE_CREATOR_EXECUTOR_INSTALLED__) {
    let base64ToUint8 = function(b64) {
      const bin = atob(b64);
      const arr = new Uint8Array(bin.length);
      for (let i = 0;i < bin.length; i += 1) {
        arr[i] = bin.charCodeAt(i);
      }
      return arr;
    }, sendProgressToBackground = function(taskItemId, payload) {
      chrome.runtime.sendMessage({
        source: "meiye-creator-executor",
        type: "CREATOR_TASK_UPDATE",
        taskItemId,
        payload
      });
    };
    window.__MEIYE_CREATOR_EXECUTOR_INSTALLED__ = true;
    const activeAbortMap = new Map;
    async function streamCloudMediaToFile(taskItemId, mediaRef, kind, onProgress) {
      if (!mediaRef || !mediaRef.signedUrl) {
        throw new Error("缺少云端素材临时授权签名地址");
      }
      const controller = new AbortController;
      activeAbortMap.set(taskItemId, controller);
      try {
        try {
          const resp = await fetch(mediaRef.signedUrl, {
            method: "GET",
            mode: "cors",
            credentials: "omit",
            cache: "no-store",
            signal: controller.signal
          });
          if (!resp.ok) {
            throw new Error(`HTTP_${resp.status}`);
          }
          const realMime = resp.headers.get("Content-Type") || mediaRef.mimeType || (kind === "cover" ? "image/jpeg" : "video/mp4");
          const total = Number(resp.headers.get("Content-Length")) || Number(mediaRef.fileSize) || 0;
          if (!resp.body) {
            const blob = await resp.blob();
            return new File([blob], mediaRef.fileName || `meiye-${kind}.mp4`, { type: realMime });
          }
          const reader = resp.body.getReader();
          const chunks = [];
          let loaded = 0;
          while (true) {
            const { done, value } = await reader.read();
            if (done)
              break;
            if (value && value.byteLength > 0) {
              chunks.push(value);
              loaded += value.byteLength;
              if (kind === "video" && onProgress) {
                const pct = total > 0 ? Math.min(65, 10 + Math.round(loaded / total * 55)) : 35;
                onProgress(pct, `正在流式获取云端视频 ${(loaded / (1024 * 1024)).toFixed(1)} MB${total > 0 ? ` / ${(total / (1024 * 1024)).toFixed(1)} MB` : ""}`);
              }
            }
          }
          const blob = new Blob(chunks, { type: realMime });
          chunks.length = 0;
          return new File([blob], mediaRef.fileName || `meiye-${kind}.mp4`, { type: realMime });
        } catch (directErr) {
          if (controller.signal.aborted)
            throw new Error("素材获取已被用户取消");
          if (String(directErr?.message || "").startsWith("HTTP_4")) {
            throw new Error(`云端素材访问凭证已失效或无权访问 (${directErr.message})`);
          }
        }
        return await new Promise((resolve, reject) => {
          const port = chrome.runtime.connect({ name: "meiye-media-stream" });
          const chunks = [];
          let realMime = mediaRef.mimeType || (kind === "cover" ? "image/jpeg" : "video/mp4");
          let settled = false;
          const cleanup = () => {
            chunks.length = 0;
            try {
              port.disconnect();
            } catch {}
          };
          controller.signal.addEventListener("abort", () => {
            if (settled)
              return;
            settled = true;
            cleanup();
            reject(new Error("素材获取已被用户取消"));
          }, { once: true });
          port.onMessage.addListener((msg) => {
            if (settled || !msg)
              return;
            if (msg.type === "STREAM_META") {
              if (msg.mimeType)
                realMime = msg.mimeType;
            } else if (msg.type === "STREAM_CHUNK") {
              chunks.push(base64ToUint8(msg.chunkB64));
              if (kind === "video" && onProgress) {
                const total = msg.totalBytes || Number(mediaRef.fileSize) || 0;
                const pct = total > 0 ? Math.min(65, 10 + Math.round(msg.loadedBytes / total * 55)) : 40;
                onProgress(pct, `正在通过扩展安全通道传输云端视频 ${(msg.loadedBytes / (1024 * 1024)).toFixed(1)} MB`);
              }
            } else if (msg.type === "STREAM_DONE") {
              settled = true;
              const blob = new Blob(chunks, { type: realMime });
              const file = new File([blob], mediaRef.fileName || `meiye-${kind}.mp4`, { type: realMime });
              cleanup();
              resolve(file);
            } else if (msg.type === "STREAM_ERROR") {
              settled = true;
              cleanup();
              reject(new Error(msg.error || "扩展分片拉取云端素材失败"));
            }
          });
          port.postMessage({
            type: "START_STREAM",
            taskItemId,
            signedUrl: mediaRef.signedUrl,
            mimeType: mediaRef.mimeType,
            fileName: mediaRef.fileName,
            expectedSize: mediaRef.fileSize
          });
        });
      } finally {
        activeAbortMap.delete(taskItemId);
      }
    }
    async function executeCreatorTask(task) {
      const adapter = getPlatformAdapter(task.platform);
      if (!adapter) {
        sendProgressToBackground(task.taskItemId, {
          status: "FAILED",
          progress: 0,
          errorCode: "UNSUPPORTED_PLATFORM",
          errorMessage: `当前插件版本尚未内置平台适配器：${task.platform}`
        });
        return;
      }
      const valid = adapter.validateContent(task);
      if (!valid.valid) {
        renderMeiyeAssistBanner(document, { stage: "内容规则校验未通过", detail: valid.error, tone: "error" });
        sendProgressToBackground(task.taskItemId, {
          status: "FAILED",
          progress: 0,
          errorCode: "CONTENT_VALIDATION_FAILED",
          errorMessage: valid.error
        });
        return;
      }
      renderMeiyeAssistBanner(document, {
        stage: "正在核验创作者登录态",
        detail: `正在检查 ${adapter.name} 登录状态与目标账号一致性…`,
        tone: "accent"
      });
      await sleep(900);
      const prep = await adapter.preparePublish(document, task);
      if (!prep.ready) {
        const tone = prep.status === "FAILED" ? "error" : "warn";
        renderMeiyeAssistBanner(document, {
          stage: prep.status === "WAITING_LOGIN" ? "请先扫码登录平台" : "需要您本人处理",
          detail: prep.reason,
          tone
        });
        sendProgressToBackground(task.taskItemId, {
          status: prep.status || "WAITING_LOGIN",
          progress: 5,
          stageDetail: prep.reason,
          errorCode: prep.errorCode || "",
          errorMessage: prep.status === "FAILED" ? prep.reason : ""
        });
        return;
      }
      let manualFallbackTriggered = false;
      const helpers = {
        showBanner: (opts) => renderMeiyeAssistBanner(document, opts),
        streamCloudMedia: async (mediaRef, kind) => {
          if (kind === "video") {
            renderMeiyeAssistBanner(document, {
              stage: "正在获取云端视频",
              detail: `正在流式拉取「${task.assetTitle || "视频素材"}」…`,
              tone: "accent"
            });
            sendProgressToBackground(task.taskItemId, {
              status: "UPLOADING",
              progress: 12,
              stageDetail: "正在流式获取云端视频并注入官方创作者上传控件"
            });
          }
          return streamCloudMediaToFile(task.taskItemId, mediaRef, kind, (pct, msg) => {
            renderMeiyeAssistBanner(document, { stage: "正在传输视频素材", detail: msg, tone: "accent" });
            sendProgressToBackground(task.taskItemId, {
              status: "UPLOADING",
              progress: pct,
              stageDetail: msg
            });
          });
        },
        triggerGuidedManualFallback: async (reason) => {
          manualFallbackTriggered = true;
          const fullCopy = [task.title, task.description, (task.hashtags || []).map((t) => `#${String(t).replace(/^#/, "")}`).join(" ")].filter(Boolean).join(`

`);
          try {
            await navigator.clipboard.writeText(fullCopy);
          } catch {}
          renderMeiyeAssistBanner(document, {
            stage: "需手动选择视频确认上传",
            detail: `${reason}（完整文案已自动复制到剪贴板）`,
            tone: "warn"
          });
          if (task.videoReference?.signedUrl) {
            const a = document.createElement("a");
            a.href = task.videoReference.signedUrl;
            a.download = task.videoReference.fileName || "meiye-video.mp4";
            document.body?.appendChild(a);
            a.click();
            a.remove();
          }
        },
        onUserClickedSubmit: (detailMsg, detectedUrl = "") => {
          sendProgressToBackground(task.taskItemId, {
            status: detectedUrl ? "PUBLISHED" : "SUBMITTED",
            progress: detectedUrl ? 100 : 95,
            stageDetail: detailMsg,
            publishedUrl: detectedUrl || undefined
          });
          let checks = 0;
          const timer = setInterval(() => {
            checks += 1;
            const res = adapter.getPublishResult(document, task);
            if (res.published) {
              clearInterval(timer);
              renderMeiyeAssistBanner(document, {
                stage: "已确认发布成功",
                detail: res.publishedUrl ? `已回传作品链接至 MeiyeAI` : "平台已确认发布，结果已同步至 MeiyeAI",
                tone: "accent"
              });
              sendProgressToBackground(task.taskItemId, {
                status: "PUBLISHED",
                progress: 100,
                stageDetail: "已在创作者后台确认发布完成",
                publishedUrl: res.publishedUrl || undefined,
                externalPostId: res.externalPostId || undefined
              });
            } else if (checks >= 12) {
              clearInterval(timer);
            }
          }, 2200);
        }
      };
      try {
        const uploadRes = await adapter.uploadMedia(document, task, helpers);
        if (!manualFallbackTriggered && uploadRes?.uploaded) {
          sendProgressToBackground(task.taskItemId, {
            status: "FILLING",
            progress: 78,
            stageDetail: `视频已送入 ${adapter.name} 上传队列，正在自动填写标题、正文与话题…`
          });
          renderMeiyeAssistBanner(document, {
            stage: "正在填写文案与话题",
            detail: `正在填充 ${adapter.name} 独立文案…`,
            tone: "accent"
          });
          await adapter.fillMetadata(document, task, helpers);
        }
        await adapter.requestUserConfirmation(document, task, helpers);
        sendProgressToBackground(task.taskItemId, {
          status: "WAITING_CONFIRM",
          progress: 90,
          stageDetail: manualFallbackTriggered ? `受平台页面限制已切换人工辅助上传：视频已下载、文案已复制，请在 ${adapter.name} 页面选择文件并确认发布` : `${adapter.name} 视频与文案已自动填写完成，等待创作者本人核对并点击最终发布按钮`
        });
      } catch (err) {
        const errMsg = err instanceof Error ? err.message : "页面执行异常";
        renderMeiyeAssistBanner(document, {
          stage: "自动执行遇到阻碍",
          detail: errMsg,
          tone: "error"
        });
        sendProgressToBackground(task.taskItemId, {
          status: "FAILED",
          progress: 0,
          errorCode: "DOM_EXECUTION_ERROR",
          errorMessage: errMsg,
          stageDetail: errMsg
        });
      }
    }
    chrome.runtime.onMessage.addListener((msg, _sender, sendResponse) => {
      if (!msg || msg.target !== "meiye-creator-executor")
        return false;
      if (msg.type === "CHECK_LOGIN") {
        const adapter = getPlatformAdapter(msg.platform);
        if (!adapter) {
          sendResponse({ ok: false, loggedIn: false, reason: "不支持的平台" });
          return false;
        }
        const res = adapter.checkConnection(document);
        sendResponse({ ok: true, ...res });
        return false;
      }
      if (msg.type === "COLLECT_METRICS") {
        const adapter = getPlatformAdapter(msg.platform);
        collectCreatorWorkMetrics(msg.platform, document, {
          publishedUrl: msg.publishedUrl,
          title: msg.title
        }).then((metrics) => {
          const finalMetrics = metrics || (adapter?.collectMetrics ? adapter.collectMetrics(document) : null);
          if (!finalMetrics) {
            sendResponse({ ok: false, reason: "当前页面未检测到可读取的匹配作品数据，请确认已登录该平台创作者后台作品管理页" });
          } else {
            sendResponse({ ok: true, ...finalMetrics });
          }
        }).catch((err) => {
          sendResponse({ ok: false, reason: err instanceof Error ? err.message : "读取作品数据失败" });
        });
        return true;
      }
      if (msg.type === "COLLECT_FOLLOWERS") {
        collectCreatorFollowerSnapshot(msg.platform, document).then((snapshot) => {
          if (!snapshot) {
            sendResponse({ ok: false, reason: "未在当前创作者页面读到粉丝数据，请确认已登录创作者后台首页或粉丝统计页" });
          } else {
            sendResponse({ ok: true, snapshot });
          }
        }).catch((err) => {
          sendResponse({ ok: false, reason: err instanceof Error ? err.message : "读取粉丝快照失败" });
        });
        return true;
      }
      if (msg.type === "CANCEL_TASK") {
        const ctrl = activeAbortMap.get(msg.taskItemId);
        if (ctrl)
          ctrl.abort();
        sendResponse({ ok: true });
        return false;
      }
      if (msg.type === "EXECUTE_TASK" && msg.task) {
        executeCreatorTask(msg.task);
        sendResponse({ ok: true, accepted: true });
        return false;
      }
      return false;
    });
  }
})();
