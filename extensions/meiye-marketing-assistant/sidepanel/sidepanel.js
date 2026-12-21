import { compareSemver } from "../shared/constants.js";

const listEl = document.getElementById("task-list");
const statusTextEl = document.getElementById("sp-status-text");
const syncBtn = document.getElementById("sync-btn");
const reloadBtn = document.getElementById("sp-reload-btn");
const updateStripEl = document.getElementById("sp-update-strip");
const updateTitleEl = document.getElementById("sp-update-title");
const updateDescEl = document.getElementById("sp-update-desc");
const updateBtn = document.getElementById("sp-update-btn");
const updateReloadBtn = document.getElementById("sp-update-reload-btn");

function statusMeta(status) {
  switch (status) {
    case "PREPARING":
      return { label: "准备素材", tone: "neutral" };
    case "UPLOADING":
      return { label: "正在上传视频", tone: "accent" };
    case "FILLING":
      return { label: "正在填写内容", tone: "accent" };
    case "WAITING_CONFIRM":
      return { label: "等待您确认发布", tone: "warn" };
    case "WAITING_LOGIN":
      return { label: "等待平台扫码登录", tone: "warn" };
    case "SUBMITTED":
      return { label: "已提交平台", tone: "accent" };
    case "PUBLISHED":
      return { label: "已确认发布", tone: "accent" };
    case "FAILED":
      return { label: "执行失败", tone: "danger" };
    case "CANCELLED":
      return { label: "已取消", tone: "neutral" };
    default:
      return { label: status || "待执行", tone: "neutral" };
  }
}

function renderUpdateStrip(updateInfo, currentVersion) {
  if (!updateStripEl) return;
  const latest = String(updateInfo?.latestVersion || "").trim();
  const hasUpdate = Boolean(latest && currentVersion && compareSemver(latest, currentVersion) > 0);
  if (!hasUpdate) {
    updateStripEl.hidden = true;
    return;
  }
  updateStripEl.hidden = false;
  updateTitleEl.textContent = `发现新版本 v${latest}`;
  updateDescEl.textContent =
    (Array.isArray(updateInfo?.highlights) && updateInfo.highlights[0]) || "下载升级包覆盖后点击重载生效";
  updateBtn.textContent = `更新 v${latest}`;
  updateReloadBtn.hidden = updateInfo?.pendingReloadVersion !== latest;
}

async function renderTasks() {
  const res = await chrome.runtime.sendMessage({
    source: "meiye-extension-ui",
    type: "UI_GET_STATE",
  });
  if (!res?.ok) return;

  const auth = res.auth;
  statusTextEl.textContent = auth?.deviceToken && !auth?.authExpired
    ? `已关联：${auth.accountLabel || auth.deviceName} · v${res.extensionVersion}`
    : `尚未关联 MeiyeAI 账号 · v${res.extensionVersion}`;

  renderUpdateStrip(res.updateInfo, res.extensionVersion);

  const tasks = res.tasks || [];
  if (!tasks.length) {
    listEl.innerHTML = `<div class="empty">暂无执行中的发布任务。请在 MeiyeAI 营销工作台确认任务后开始分发。</div>`;
    return;
  }

  listEl.innerHTML = "";
  for (const t of tasks) {
    const meta = statusMeta(t.status);
    const card = document.createElement("article");
    card.className = "task-card";

    const top = document.createElement("div");
    top.className = "task-top";
    const title = document.createElement("div");
    title.className = "task-title";
    title.textContent = `${t.platformName || t.platform} · ${t.assetTitle || "视频作品"}`;

    const badge = document.createElement("span");
    badge.className = "status-tag";
    badge.dataset.tone = meta.tone;
    badge.textContent = meta.label;
    top.append(title, badge);
    card.appendChild(top);

    const progTrack = document.createElement("div");
    progTrack.className = "prog-track";
    const progFill = document.createElement("div");
    progFill.className = "prog-fill";
    progFill.style.width = `${Math.max(4, Math.min(100, Number(t.progress) || 0))}%`;
    progTrack.appendChild(progFill);
    card.appendChild(progTrack);

    if (t.stageDetail) {
      const detail = document.createElement("div");
      detail.className = "task-detail";
      detail.textContent = t.stageDetail;
      card.appendChild(detail);
    }

    if (t.errorMessage) {
      const err = document.createElement("div");
      err.className = "task-error";
      err.textContent = `失败原因：${t.errorMessage}`;
      card.appendChild(err);
    }

    const actions = document.createElement("div");
    actions.className = "task-actions";

    const jumpBtn = document.createElement("button");
    jumpBtn.type = "button";
    jumpBtn.className = t.status === "WAITING_CONFIRM" || t.status === "WAITING_LOGIN" ? "btn-small is-accent" : "btn-small";
    jumpBtn.textContent = t.status === "WAITING_CONFIRM" ? "前往平台确认发布" : "返回对应平台页面";
    jumpBtn.onclick = () => {
      chrome.runtime.sendMessage({
        source: "meiye-extension-ui",
        type: "UI_FOCUS_TASK_TAB",
        tabId: t.tabId,
        fallbackUrl: t.creatorUploadUrl,
      });
    };
    actions.appendChild(jumpBtn);

    if (["FAILED", "WAITING_LOGIN", "CANCELLED"].includes(t.status)) {
      const retryBtn = document.createElement("button");
      retryBtn.type = "button";
      retryBtn.className = "btn-small";
      retryBtn.textContent = "重新执行";
      retryBtn.onclick = async () => {
        await chrome.runtime.sendMessage({
          source: "meiye-extension-ui",
          type: "UI_RETRY_TASK",
          taskItemId: t.taskItemId,
        });
        void renderTasks();
      };
      actions.appendChild(retryBtn);
    }

    if (["PREPARING", "UPLOADING", "FILLING", "WAITING_LOGIN", "WAITING_CONFIRM"].includes(t.status)) {
      const cancelBtn = document.createElement("button");
      cancelBtn.type = "button";
      cancelBtn.className = "btn-small";
      cancelBtn.textContent = "取消任务";
      cancelBtn.onclick = async () => {
        await chrome.runtime.sendMessage({
          source: "meiye-extension-ui",
          type: "UI_CANCEL_TASK",
          taskItemId: t.taskItemId,
        });
        void renderTasks();
      };
      actions.appendChild(cancelBtn);
    }

    card.appendChild(actions);
    listEl.appendChild(card);
  }
}

syncBtn.addEventListener("click", async () => {
  syncBtn.disabled = true;
  syncBtn.textContent = "同步中…";
  try {
    await chrome.runtime.sendMessage({
      source: "meiye-extension-ui",
      type: "UI_SYNC_NOW",
    });
    await renderTasks();
  } finally {
    syncBtn.disabled = false;
    syncBtn.textContent = "同步新任务";
  }
});

reloadBtn?.addEventListener("click", async () => {
  await chrome.runtime.sendMessage({ source: "meiye-extension-ui", type: "UI_RELOAD_EXTENSION" });
});

updateReloadBtn?.addEventListener("click", async () => {
  await chrome.runtime.sendMessage({ source: "meiye-extension-ui", type: "UI_RELOAD_EXTENSION" });
});

updateBtn?.addEventListener("click", async () => {
  updateBtn.disabled = true;
  updateBtn.textContent = "获取中…";
  try {
    const res = await chrome.runtime.sendMessage({ source: "meiye-extension-ui", type: "UI_TRIGGER_UPDATE" });
    if (res?.ok && res.mode === "package_downloaded") {
      updateReloadBtn.hidden = false;
      updateDescEl.textContent = "已下载升级包，解压覆盖原目录后点「重载生效」";
    }
  } finally {
    updateBtn.disabled = false;
    void renderTasks();
  }
});

chrome.runtime.onMessage.addListener((msg) => {
  if (
    msg?.type === "LOCAL_TASKS_CHANGED" ||
    msg?.type === "LOCAL_AUTH_CHANGED" ||
    msg?.type === "LOCAL_UPDATE_CHANGED"
  ) {
    void renderTasks();
  }
});

void renderTasks();
