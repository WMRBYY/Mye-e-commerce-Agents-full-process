/**
 * 创作者页面通用 DOM 与 Shadow DOM（如微信视频号 wujie-app）安全操作工具。
 * 遵循合规原则：绝不绕过验证码、安全门禁或读取任何用户密码/Cookie。
 */

export function sleep(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

/**
 * 递归在 Document 与所有开放的 ShadowRoot（含 wujie-app）中查询元素。
 */
export function queryDeep(root, selector) {
  if (!root) return null;
  const direct = root.querySelector?.(selector);
  if (direct) return direct;

  const walker = [];
  const all = root.querySelectorAll ? root.querySelectorAll("*") : [];
  for (const el of all) {
    if (el.shadowRoot) walker.push(el.shadowRoot);
    if (el.tagName === "IFRAME") {
      try {
        if (el.contentDocument) walker.push(el.contentDocument);
      } catch {
        // cross-origin iframe ignored safely
      }
    }
  }
  for (const subRoot of walker) {
    const found = queryDeep(subRoot, selector);
    if (found) return found;
  }
  return null;
}

export function queryAllDeep(root, selector) {
  const results = [];
  if (!root) return results;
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
      } catch {
        // ignore cross-origin iframe
      }
    }
  }
  return results;
}

export function queryFirstMatching(root, selectors) {
  for (const sel of selectors) {
    const el = queryDeep(root, sel);
    if (el) return el;
  }
  return null;
}

export async function waitForSelectorDeep(root, selectors, timeoutMs = 20000, intervalMs = 350) {
  const list = Array.isArray(selectors) ? selectors : [selectors];
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    const found = queryFirstMatching(root, list);
    if (found) return found;
    await sleep(intervalMs);
  }
  return null;
}

/**
 * 兼容 React / Vue / Semi / AntD 受控输入框的值填充。
 */
export function setNativeInputValue(inputEl, value) {
  if (!inputEl) return false;
  inputEl.focus?.();
  const proto =
    inputEl.tagName === "TEXTAREA"
      ? window.HTMLTextAreaElement.prototype
      : window.HTMLInputElement.prototype;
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

/**
 * 兼容 Slate / TipTap / ProseMirror / Quill / DraftJS 的富文本编辑器填充。
 */
export async function fillContentEditable(editorEl, text, hashtags = []) {
  if (!editorEl) return false;
  editorEl.focus();
  await sleep(120);

  // 选中现有内容以便干净覆盖本次任务快照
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

  editorEl.dispatchEvent(
    new InputEvent("input", {
      bubbles: true,
      inputType: "insertText",
      data: text || "",
    })
  );

  // 逐个输入 #话题 并触发空格以激活各创作者后台的话题标签识别
  for (const rawTag of hashtags) {
    const clean = String(rawTag || "").trim().replace(/^#+/, "");
    if (!clean) continue;
    await sleep(180);
    const topicToken = ` #${clean} `;
    try {
      const doc = editorEl.ownerDocument || document;
      doc.execCommand?.("insertText", false, topicToken);
    } catch {
      editorEl.textContent = `${editorEl.textContent || ""}${topicToken}`;
    }
    editorEl.dispatchEvent(
      new InputEvent("input", {
        bubbles: true,
        inputType: "insertText",
        data: topicToken,
      })
    );
  }

  editorEl.dispatchEvent(new Event("change", { bubbles: true }));
  return true;
}

/**
 * 将流式构建的 File 对象通过 DataTransfer 交给目标 <input type="file">。
 */
export function injectFileIntoInput(fileInput, file) {
  if (!fileInput || !file) return false;
  const dt = new DataTransfer();
  dt.items.add(file);
  fileInput.files = dt.files;
  fileInput.dispatchEvent(new Event("input", { bubbles: true }));
  fileInput.dispatchEvent(new Event("change", { bubbles: true }));
  return fileInput.files && fileInput.files.length > 0;
}

/**
 * 检测页面是否出现人机验证 / 扫码验证挑战（若出现立即暂停并通知用户本人操作，绝不绕过！）。
 */
export function detectHumanVerificationGate(doc = document) {
  const captchaSelectors = [
    "#captcha_container",
    ".captcha-verify-container",
    ".secsdk-captcha-drag-wrapper",
    "iframe[src*='captcha']",
    "iframe[src*='turnstile']",
    "iframe[src*='recaptcha']",
    "iframe[src*='hcaptcha']",
    ".geetest_panel_box",
  ];
  for (const sel of captchaSelectors) {
    const el = queryDeep(doc, sel);
    if (el && el.offsetParent !== null) {
      return true;
    }
  }
  return false;
}

/**
 * 核对当前创作者页面实际登录昵称与目标账号是否一致，严禁发错账号。
 */
export function verifyAccountMatch(detectedNickname, expectedNickname) {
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
    reason: `检测到当前浏览器登录账号「${act}」与任务指定目标账号「${exp}」不一致，已暂停发布以防发错账号。请切换账号或核对后再继续。`,
  };
}

/**
 * 在创作者页面右上角挂载轻量无侵入的 MeiyeAI 状态浮条，方便用户知晓进度并自行完成最终确认。
 */
export function renderMeiyeAssistBanner(doc, { stage, detail, tone = "accent" }) {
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
      "line-height:1.5",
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
