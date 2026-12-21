import { DEFAULT_WEB_ORIGIN, PLATFORM_CREATOR_URLS, compareSemver } from "../shared/constants.js";

const badgeEl = document.getElementById("conn-badge");
const badgeTextEl = document.getElementById("conn-badge-text");
const versionBtn = document.getElementById("ext-version-btn");
const versionStateEl = document.getElementById("version-state-label");
const checkUpdateBtn = document.getElementById("check-update-btn");
const updateDotEl = document.getElementById("update-dot");
const reloadExtBtn = document.getElementById("reload-ext-btn");
const footerCheckUpdateBtn = document.getElementById("footer-check-update-btn");
const footerReloadBtn = document.getElementById("footer-reload-btn");
const toastEl = document.getElementById("toast-bar");

const updateBannerEl = document.getElementById("update-banner");
const updateVersionPillEl = document.getElementById("update-version-pill");
const updateHighlightsEl = document.getElementById("update-highlights");
const oneClickUpdateBtn = document.getElementById("one-click-update-btn");
const updateDownloadedPanel = document.getElementById("update-downloaded-panel");
const updateReloadNowBtn = document.getElementById("update-reload-now-btn");
const openExtensionsBtn = document.getElementById("open-extensions-btn");

const pairedSec = document.getElementById("paired-section");
const unpairedSec = document.getElementById("unpaired-section");
const avatarEl = document.getElementById("account-avatar");
const accountEl = document.getElementById("account-label");
const workspaceEl = document.getElementById("workspace-label");
const taskCountEl = document.getElementById("active-task-count");
const unlinkBtn = document.getElementById("unlink-btn");

const apiOriginInput = document.getElementById("api-origin-input");
const pairCodeInput = document.getElementById("pair-code-input");
const manualPairBtn = document.getElementById("manual-pair-btn");
const pairErrorEl = document.getElementById("pair-error");
const checkLoginBtn = document.getElementById("check-login-btn");
const openWorkbenchBtn = document.getElementById("open-workbench-btn");
const openSidepanelBtn = document.getElementById("open-sidepanel-btn");

let currentWebOrigin = DEFAULT_WEB_ORIGIN;
let currentVersion = "0.3.0";
let toastTimer = null;

function sendUI(type, payload = {}) {
  return chrome.runtime.sendMessage({
    source: "meiye-extension-ui",
    type,
    payload,
  });
}

function showToast(text, tone = "info", durationMs = 2800) {
  if (!toastEl) return;
  toastEl.textContent = text;
  toastEl.dataset.tone = tone;
  toastEl.hidden = false;
  if (toastTimer) clearTimeout(toastTimer);
  if (durationMs > 0) {
    toastTimer = setTimeout(() => {
      toastEl.hidden = true;
    }, durationMs);
  }
}

function formatWorkspaceLabel(rawWorkspaceId) {
  const raw = String(rawWorkspaceId || "").trim();
  if (!raw) return { text: "默认工作空间", title: "默认工作空间" };
  if (raw.startsWith("personal:")) {
    const id = raw.slice("personal:".length);
    const shortId = id.slice(0, 6);
    return {
      text: shortId ? `个人工作空间 · #${shortId}` : "个人工作空间",
      title: raw,
    };
  }
  if (raw.startsWith("team:")) {
    const id = raw.slice("team:".length);
    const shortId = id.slice(0, 6);
    return {
      text: shortId ? `团队工作空间 · #${shortId}` : "团队工作空间",
      title: raw,
    };
  }
  const shortText = raw.length > 18 ? `${raw.slice(0, 14)}…` : raw;
  return { text: shortText, title: raw };
}

function renderUpdateInfo(updateInfo, extVersion) {
  currentVersion = extVersion || currentVersion;
  const latest = String(updateInfo?.latestVersion || "").trim();
  const hasUpdate = Boolean(latest && compareSemver(latest, currentVersion) > 0);

  if (updateDotEl) updateDotEl.hidden = !hasUpdate;

  if (versionStateEl) {
    if (hasUpdate) {
      versionStateEl.textContent = `可更新 v${latest}`;
      versionStateEl.className = "metric-value is-warn";
    } else {
      versionStateEl.textContent = `v${currentVersion} · 最新`;
      versionStateEl.className = "metric-value";
    }
  }

  if (!updateBannerEl) return;
  if (!hasUpdate) {
    updateBannerEl.hidden = true;
    return;
  }

  updateBannerEl.hidden = false;
  if (updateVersionPillEl) {
    updateVersionPillEl.textContent = `v${currentVersion} → v${latest}`;
  }
  if (oneClickUpdateBtn) {
    oneClickUpdateBtn.textContent = `一键更新 v${latest}`;
  }
  if (updateHighlightsEl) {
    updateHighlightsEl.textContent = "";
    const notes = Array.isArray(updateInfo?.highlights) && updateInfo.highlights.length
      ? updateInfo.highlights.slice(0, 3)
      : ["性能优化与体验升级，建议更新至最新版本"];
    for (const item of notes) {
      const li = document.createElement("li");
      li.textContent = String(item);
      updateHighlightsEl.appendChild(li);
    }
  }
  if (updateDownloadedPanel) {
    updateDownloadedPanel.hidden = updateInfo?.pendingReloadVersion !== latest;
  }
}

async function refreshState() {
  const res = await sendUI("UI_GET_STATE");
  if (!res?.ok) return;

  currentVersion = res.extensionVersion || "0.3.0";
  if (versionBtn) versionBtn.textContent = `v${currentVersion}`;

  const auth = res.auth;
  const tasks = res.tasks || [];
  const activeCount = tasks.filter((t) => !["PUBLISHED", "FAILED", "CANCELLED"].includes(t.status)).length;

  if (auth?.webOrigin) currentWebOrigin = auth.webOrigin;
  else if (auth?.apiOrigin) currentWebOrigin = auth.apiOrigin;

  if (auth && auth.deviceToken && !auth.authExpired) {
    badgeTextEl.textContent = "已连接";
    badgeEl.dataset.state = "connected";
    pairedSec.hidden = false;
    unpairedSec.hidden = true;
    unlinkBtn.hidden = false;

    const label = auth.accountLabel || auth.deviceName || auth.userId || "已授权账号";
    accountEl.textContent = label;
    accountEl.title = label;
    if (avatarEl) {
      avatarEl.textContent = String(label).trim().slice(0, 1).toUpperCase() || "M";
    }
    const ws = formatWorkspaceLabel(auth.workspaceId);
    workspaceEl.textContent = ws.text;
    workspaceEl.title = ws.title;
    taskCountEl.textContent = `${activeCount} 个任务`;
  } else if (auth?.authExpired) {
    badgeTextEl.textContent = "授权过期";
    badgeEl.dataset.state = "warn";
    pairedSec.hidden = true;
    unpairedSec.hidden = false;
    unlinkBtn.hidden = true;
  } else {
    badgeTextEl.textContent = "未关联";
    badgeEl.dataset.state = "warn";
    pairedSec.hidden = true;
    unpairedSec.hidden = false;
    unlinkBtn.hidden = true;
  }

  renderUpdateInfo(res.updateInfo, currentVersion);
}

async function handleCheckUpdate(silent = false) {
  if (checkUpdateBtn) {
    checkUpdateBtn.classList.add("is-spinning");
    checkUpdateBtn.disabled = true;
  }
  if (footerCheckUpdateBtn) footerCheckUpdateBtn.disabled = true;
  try {
    const [updateRes] = await Promise.all([
      sendUI("UI_CHECK_UPDATE", { apiOrigin: currentWebOrigin }),
      refreshState(),
    ]);
    if (updateRes?.updateInfo) {
      renderUpdateInfo(updateRes.updateInfo, currentVersion);
    }
    if (!silent) {
      if (updateRes?.ok) {
        if (updateRes.updateInfo?.hasUpdate) {
          showToast(`发现新版本 v${updateRes.updateInfo.latestVersion}，可点击「一键更新」`, "ok", 3800);
        } else {
          showToast(`当前已是最新版本 v${currentVersion}`, "ok", 2400);
        }
      } else {
        showToast(updateRes?.error || "暂无法连接更新服务器", "warn", 3200);
      }
    }
  } finally {
    if (checkUpdateBtn) {
      checkUpdateBtn.classList.remove("is-spinning");
      checkUpdateBtn.disabled = false;
    }
    if (footerCheckUpdateBtn) footerCheckUpdateBtn.disabled = false;
  }
}

async function handleReloadExtension() {
  showToast("正在重载插件，稍候即刻生效…", "ok", 0);
  await sendUI("UI_RELOAD_EXTENSION").catch(() => undefined);
  setTimeout(() => window.close(), 180);
}

async function handleOneClickUpdate() {
  if (!oneClickUpdateBtn) return;
  oneClickUpdateBtn.disabled = true;
  const oldText = oneClickUpdateBtn.textContent;
  oneClickUpdateBtn.textContent = "正在获取更新…";
  try {
    const res = await sendUI("UI_TRIGGER_UPDATE");
    if (!res?.ok) {
      showToast(res?.error || "更新触发失败，请稍后重试", "err", 3600);
      return;
    }
    if (res.mode === "auto_reloaded") {
      showToast(`已自动更新至 v${res.latestVersion}，正在重载…`, "ok", 0);
      return;
    }
    if (res.updateInfo) {
      renderUpdateInfo(res.updateInfo, currentVersion);
    }
    if (updateDownloadedPanel) updateDownloadedPanel.hidden = false;
    showToast(`已开始下载 v${res.latestVersion} 升级包，解压覆盖后点「立即重载生效」`, "ok", 4500);
  } finally {
    oneClickUpdateBtn.disabled = false;
    if (oneClickUpdateBtn.textContent === "正在获取更新…") {
      oneClickUpdateBtn.textContent = oldText;
    }
  }
}

checkUpdateBtn?.addEventListener("click", () => void handleCheckUpdate(false));
versionBtn?.addEventListener("click", () => void handleCheckUpdate(false));
footerCheckUpdateBtn?.addEventListener("click", () => void handleCheckUpdate(false));

reloadExtBtn?.addEventListener("click", () => void handleReloadExtension());
footerReloadBtn?.addEventListener("click", () => void handleReloadExtension());
updateReloadNowBtn?.addEventListener("click", () => void handleReloadExtension());

oneClickUpdateBtn?.addEventListener("click", () => void handleOneClickUpdate());
openExtensionsBtn?.addEventListener("click", async () => {
  await sendUI("UI_OPEN_EXTENSIONS_PAGE");
});

manualPairBtn?.addEventListener("click", async () => {
  pairErrorEl.hidden = true;
  const code = pairCodeInput.value.trim();
  const apiOrigin = apiOriginInput.value.trim() || DEFAULT_WEB_ORIGIN;
  if (!code) {
    pairErrorEl.textContent = "请输入一次性配对码";
    pairErrorEl.hidden = false;
    return;
  }
  manualPairBtn.disabled = true;
  manualPairBtn.textContent = "正在验证配对…";
  try {
    const res = await sendUI("UI_MANUAL_PAIR", {
      apiOrigin,
      pairingCode: code,
      deviceName: "MeiyeAI 浏览器助手",
    });
    if (!res?.ok) {
      pairErrorEl.textContent = res?.error || "配对失败";
      pairErrorEl.hidden = false;
    } else {
      pairCodeInput.value = "";
      showToast("设备配对成功", "ok");
      await refreshState();
    }
  } finally {
    manualPairBtn.disabled = false;
    manualPairBtn.textContent = "确认配对连接";
  }
});

checkLoginBtn?.addEventListener("click", async () => {
  checkLoginBtn.disabled = true;
  checkLoginBtn.textContent = "检查中…";
  try {
    const res = await sendUI("UI_CHECK_PLATFORMS", {
      platforms: ["douyin", "xiaohongshu", "kuaishou", "wechat_channels"],
    });
    if (res?.ok && res.results) {
      for (const [plat, info] of Object.entries(res.results)) {
        const em = document.querySelector(`em[data-plat="${plat}"]`);
        if (!em) continue;
        if (info.loggedIn) {
          em.textContent = info.actualNickname ? `已登录 · ${info.actualNickname}` : "已登录";
          em.title = em.textContent;
          em.className = "plat-status ok";
        } else {
          em.textContent = "未登录 · 点击前往";
          em.title = "点击打开官方创作者平台登录";
          em.className = "plat-status no";
        }
      }
      showToast("已完成 4 大平台登录检查", "ok", 2200);
    }
  } finally {
    checkLoginBtn.disabled = false;
    checkLoginBtn.textContent = "一键检查";
  }
});

document.querySelectorAll("[data-plat-btn]").forEach((btn) => {
  btn.addEventListener("click", async () => {
    const plat = btn.getAttribute("data-plat-btn");
    const info = PLATFORM_CREATOR_URLS[plat];
    if (!info?.loginUrl) return;
    await sendUI("UI_OPEN_URL", { url: info.loginUrl });
  });
});

openWorkbenchBtn?.addEventListener("click", async () => {
  await sendUI("UI_OPEN_URL", { url: `${currentWebOrigin.replace(/\/+$/, "")}/marketing/publish` });
});

openSidepanelBtn?.addEventListener("click", async () => {
  const win = await chrome.windows.getCurrent();
  if (win?.id && chrome.sidePanel?.open) {
    await chrome.sidePanel.open({ windowId: win.id });
    window.close();
  }
});

unlinkBtn?.addEventListener("click", async () => {
  await sendUI("UI_UNLINK");
  showToast("已解除当前设备关联", "warn");
  await refreshState();
});

chrome.runtime.onMessage.addListener((msg) => {
  if (
    msg?.type === "LOCAL_TASKS_CHANGED" ||
    msg?.type === "LOCAL_AUTH_CHANGED" ||
    msg?.type === "LOCAL_UPDATE_CHANGED"
  ) {
    void refreshState();
  }
});

void refreshState().then(() => {
  // 打开弹窗时后台静默检测一次更新（15 分钟缓存节流）
  void sendUI("UI_CHECK_UPDATE", { apiOrigin: currentWebOrigin })
    .then((res) => {
      if (res?.updateInfo) renderUpdateInfo(res.updateInfo, currentVersion);
    })
    .catch(() => undefined);
});
