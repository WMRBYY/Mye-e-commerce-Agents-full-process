import { PLATFORM_CREATOR_URLS } from "../shared/constants.js";
import { abortMediaStream } from "./media-streamer.js";
import { claimAuthorizedTasks, reportTaskItemStatus, uploadCollectedFollowers } from "./api-client.js";
import { getDeviceAuth, getStoredTasks, upsertStoredTask } from "../storage/state-store.js";

let claimingLock = false;

function waitForTabComplete(tabId, timeoutMs = 28000) {
  return new Promise((resolve) => {
    let done = false;
    const finish = () => {
      if (done) return;
      done = true;
      chrome.tabs.onUpdated.removeListener(listener);
      clearTimeout(timer);
      resolve();
    };
    const listener = (updatedTabId, info) => {
      if (updatedTabId === tabId && info.status === "complete") {
        finish();
      }
    };
    const timer = setTimeout(finish, timeoutMs);
    chrome.tabs.onUpdated.addListener(listener);
    chrome.tabs.get(tabId, (tab) => {
      if (chrome.runtime.lastError) {
        finish();
        return;
      }
      if (tab?.status === "complete") finish();
    });
  });
}

async function updateBadgeFromTasks() {
  const list = await getStoredTasks();
  const activeCount = list.filter((t) =>
    ["PREPARING", "UPLOADING", "FILLING", "WAITING_CONFIRM", "WAITING_LOGIN"].includes(t.status)
  ).length;
  await chrome.action.setBadgeText({ text: activeCount > 0 ? String(activeCount) : "" });
  await chrome.action.setBadgeBackgroundColor({ color: "#C5F76A" });
  if (chrome.action.setBadgeTextColor) {
    await chrome.action.setBadgeTextColor({ color: "#101114" });
  }
}

export async function syncAndDispatchClaimedTasks() {
  if (claimingLock) return { ok: true, claimed: 0 };
  const auth = await getDeviceAuth();
  if (!auth || !auth.deviceToken || auth.authExpired) {
    return { ok: false, claimed: 0 };
  }

  claimingLock = true;
  try {
    const claimed = await claimAuthorizedTasks(3);
    for (const task of claimed) {
      await upsertStoredTask({
        ...task,
        status: "PREPARING",
        progress: 5,
        stageDetail: `已领取 ${task.platformName} 发布子任务，正在打开官方创作者上传页…`,
      });
      await updateBadgeFromTasks();
      void launchTaskInCreatorTab(task);
    }
    return { ok: true, claimed: claimed.length };
  } catch {
    return { ok: false, claimed: 0 };
  } finally {
    claimingLock = false;
  }
}

export async function launchTaskInCreatorTab(task) {
  const meta = PLATFORM_CREATOR_URLS[task.platform];
  const uploadUrl = task.creatorUploadUrl || meta?.uploadUrl;
  if (!uploadUrl) {
    await handleTaskUpdateFromCreator(task.taskItemId, {
      status: "FAILED",
      progress: 0,
      errorCode: "NO_UPLOAD_URL",
      errorMessage: `平台 ${task.platform} 未配置创作者发布页面地址`,
    });
    return;
  }

  try {
    const tab = await chrome.tabs.create({ url: uploadUrl, active: true });
    await upsertStoredTask({
      taskItemId: task.taskItemId,
      tabId: tab.id,
      status: "PREPARING",
      progress: 8,
      stageDetail: `正在加载 ${task.platformName} 创作者页面…`,
    });

    await waitForTabComplete(tab.id, 30000);

    await chrome.scripting.executeScript({
      target: { tabId: tab.id },
      files: ["content-scripts/creator-executor.js"],
    });

    await chrome.tabs.sendMessage(tab.id, {
      target: "meiye-creator-executor",
      type: "EXECUTE_TASK",
      task,
    });
  } catch (err) {
    const msg = err instanceof Error ? err.message : "打开创作者页面或注入助手脚本失败";
    await handleTaskUpdateFromCreator(task.taskItemId, {
      status: "FAILED",
      progress: 0,
      errorCode: "TAB_LAUNCH_FAILED",
      errorMessage: msg,
      stageDetail: msg,
    });
  }
}

export async function handleTaskUpdateFromCreator(taskItemId, payload) {
  const updatedLocal = await upsertStoredTask({
    taskItemId,
    status: payload.status,
    progress: payload.progress ?? 0,
    stageDetail: payload.stageDetail || "",
    errorCode: payload.errorCode || "",
    errorMessage: payload.errorMessage || "",
    publishedUrl: payload.publishedUrl || "",
    externalPostId: payload.externalPostId || "",
  });
  await updateBadgeFromTasks();

  // 广播给已打开的 SidePanel 与 Popup 实时刷新
  chrome.runtime.sendMessage({ type: "LOCAL_TASKS_CHANGED" }).catch(() => undefined);

  if (payload.status === "WAITING_CONFIRM" || payload.status === "WAITING_LOGIN") {
    chrome.notifications.create(`meiye_${taskItemId}_${payload.status}`, {
      type: "basic",
      iconUrl: chrome.runtime.getURL("assets/icon-128.png"),
      title:
        payload.status === "WAITING_LOGIN"
          ? `请登录 ${updatedLocal.platformName || "目标平台"}`
          : `${updatedLocal.platformName || "平台"} 已填好，等待您确认发布`,
      message: payload.stageDetail || "请切回对应平台创作者标签页完成确认。",
    });
  }

  try {
    await reportTaskItemStatus(taskItemId, {
      status: payload.status,
      progress: payload.progress ?? 0,
      stageDetail: payload.stageDetail,
      externalPostId: payload.externalPostId,
      publishedUrl: payload.publishedUrl,
      errorCode: payload.errorCode,
      errorMessage: payload.errorMessage,
    });
  } catch {
    // 若网络短暂波动，任务状态已保存在 chrome.storage.local，下次重试或人工核实可恢复
  }
}

export async function cancelLocalTaskItem(taskItemId) {
  abortMediaStream(taskItemId);
  const list = await getStoredTasks();
  const target = list.find((t) => t.taskItemId === taskItemId);
  if (target?.tabId) {
    chrome.tabs
      .sendMessage(target.tabId, {
        target: "meiye-creator-executor",
        type: "CANCEL_TASK",
        taskItemId,
      })
      .catch(() => undefined);
  }
  await handleTaskUpdateFromCreator(taskItemId, {
    status: "CANCELLED",
    progress: 0,
    stageDetail: "用户在浏览器助手侧边栏取消了该未完成子任务",
  });
}

export async function retryLocalTaskItem(taskItemId) {
  const list = await getStoredTasks();
  const target = list.find((t) => t.taskItemId === taskItemId);
  if (!target) return { ok: false, error: "未找到对应本地任务记录" };
  if (target.status === "PUBLISHED" || target.status === "SUBMITTED") {
    return { ok: false, error: "该任务已提交或已发布，禁止重复执行" };
  }
  await launchTaskInCreatorTab(target);
  return { ok: true };
}

export async function checkPlatformLoginInBrowser(platform) {
  const normKey = String(platform || "").replace(/-/g, "_");
  const meta = PLATFORM_CREATOR_URLS[normKey];
  if (!meta) return { ok: false, loggedIn: false, reason: "暂不支持该平台登录检测" };

  // 查找是否已有打开的该平台创作者标签页，否则后台静默打开一个非激活标签页极速检测后关闭
  const host = new URL(meta.uploadUrl).hostname;
  const existingTabs = await chrome.tabs.query({ url: `*://${host}/*` });
  let tab = existingTabs[0];
  let createdTemp = false;

  try {
    if (!tab) {
      tab = await chrome.tabs.create({ url: meta.uploadUrl, active: false });
      createdTemp = true;
      await waitForTabComplete(tab.id, 5500);
    }
    await chrome.scripting.executeScript({
      target: { tabId: tab.id },
      files: ["content-scripts/creator-executor.js"],
    });
    const delays = createdTemp ? [150, 500] : [0];
    let lastRes = null;
    for (const waitMs of delays) {
      if (waitMs > 0) {
        await new Promise((r) => setTimeout(r, waitMs));
      }
      lastRes = await chrome.tabs.sendMessage(tab.id, {
        target: "meiye-creator-executor",
        type: "CHECK_LOGIN",
        platform: normKey,
      });
      if (lastRes?.loggedIn) {
        return lastRes;
      }
    }
    return lastRes || { ok: false, loggedIn: false, reason: "未收到创作者页面检测响应" };
  } catch (err) {
    return {
      ok: false,
      loggedIn: false,
      reason: err instanceof Error ? err.message : "检测创作者页面登录状态失败",
    };
  } finally {
    if (createdTemp && tab?.id) {
      chrome.tabs.remove(tab.id).catch(() => undefined);
    }
  }
}

export async function collectMetricsInBrowser(platform, opts = {}) {
  const normKey = String(platform || "").replace(/-/g, "_").toLowerCase();
  const meta = PLATFORM_CREATOR_URLS[normKey];
  if (!meta) return { ok: false, reason: "不支持该平台" };
  const openTempTab = opts?.openTempTab !== false;
  const host = new URL(meta.manageUrl).hostname;
  const existingTabs = await chrome.tabs.query({ url: `*://${host}/*` });
  let tab = existingTabs[0];
  let createdTemp = false;

  if (!tab && !openTempTab) {
    return { ok: false, reason: `请先在浏览器打开并登录 ${meta.name} 作品管理后台（${meta.manageUrl}）` };
  }

  try {
    if (!tab) {
      tab = await chrome.tabs.create({ url: meta.manageUrl, active: false });
      createdTemp = true;
      await waitForTabComplete(tab.id, 6000);
    }
    const latestTab = await chrome.tabs.get(tab.id).catch(() => tab);
    if (latestTab?.url && isLikelyLoginRedirectUrl(latestTab.url)) {
      return { ok: false, reason: `请先在浏览器登录 ${meta.name} 创作者后台` };
    }
    await chrome.scripting.executeScript({
      target: { tabId: tab.id },
      files: ["content-scripts/creator-executor.js"],
    });
    const delays = createdTemp ? [250, 700] : [0];
    let lastRes = null;
    for (const waitMs of delays) {
      if (waitMs > 0) {
        await new Promise((r) => setTimeout(r, waitMs));
      }
      lastRes = await chrome.tabs.sendMessage(tab.id, {
        target: "meiye-creator-executor",
        type: "COLLECT_METRICS",
        platform: normKey,
        publishedUrl: opts?.publishedUrl || "",
        title: opts?.title || "",
      });
      if (lastRes?.ok) {
        return lastRes;
      }
    }
    return lastRes || { ok: false, reason: `未在 ${meta.name} 创作者后台读取到匹配作品数据` };
  } catch (err) {
    return { ok: false, reason: err instanceof Error ? err.message : "辅助读取作品数据失败" };
  } finally {
    if (createdTemp && tab?.id) {
      chrome.tabs.remove(tab.id).catch(() => undefined);
    }
  }
}

const FOLLOWER_STATS_URLS = {
  bilibili: "https://member.bilibili.com/platform/home",
  douyin: "https://creator.douyin.com/creator-micro/home",
  xiaohongshu: "https://creator.xiaohongshu.com/statistics/fans-data",
  wechat_channels: "https://channels.weixin.qq.com/platform/statistic/follower",
  kuaishou: "https://cp.kuaishou.com/profile",
  youtube: "https://studio.youtube.com/",
  instagram: "https://www.instagram.com/",
  x: "https://x.com/",
};

const DEFAULT_FAST_FOLLOWER_KEYS = ["douyin", "xiaohongshu", "bilibili", "wechat_channels", "kuaishou"];

function isLikelyLoginRedirectUrl(url = "") {
  return /\/(login|passport|signin|account\/login|i\/flow\/login)/i.test(String(url));
}

async function collectSinglePlatformFollower(key, openTempTab) {
  const dashId = key.replace(/_/g, "-");
  const statsUrl = FOLLOWER_STATS_URLS[key] || PLATFORM_CREATOR_URLS[key]?.manageUrl;
  if (!statsUrl) {
    return { ok: false, platform: dashId, reason: "暂不支持该平台粉丝读取" };
  }
  const host = new URL(statsUrl).hostname;
  const existingTabs = await chrome.tabs.query({ url: `*://${host}/*` });
  let tab = existingTabs[0];
  let createdTemp = false;

  if (!tab && !openTempTab) {
    return { ok: false, platform: dashId, notOpen: true, reason: "未打开对应创作者后台标签页" };
  }

  try {
    if (!tab) {
      tab = await chrome.tabs.create({ url: statsUrl, active: false });
      createdTemp = true;
      await waitForTabComplete(tab.id, 5500);
    }

    const latestTab = await chrome.tabs.get(tab.id).catch(() => tab);
    if (latestTab?.url && isLikelyLoginRedirectUrl(latestTab.url)) {
      return { ok: false, platform: dashId, notLoggedIn: true, reason: "该平台创作者后台尚未登录" };
    }

    await chrome.scripting.executeScript({
      target: { tabId: tab.id },
      files: ["content-scripts/creator-executor.js"],
    });

    // 已打开标签页立即读取（0 等待）；新开后台静默页采用短步进快轮询，读到即立刻返回并关页（无需死等 2.2s）
    const pollDelays = createdTemp ? [200, 500, 850] : [0, 350];
    let lastReason = "未读到粉丝数据（可能尚未登录）";
    for (const delayMs of pollDelays) {
      if (delayMs > 0) {
        await new Promise((r) => setTimeout(r, delayMs));
      }
      const currentTab = await chrome.tabs.get(tab.id).catch(() => tab);
      if (currentTab?.url && isLikelyLoginRedirectUrl(currentTab.url)) {
        return { ok: false, platform: dashId, notLoggedIn: true, reason: "该平台创作者后台尚未登录" };
      }
      const res = await chrome.tabs.sendMessage(tab.id, {
        target: "meiye-creator-executor",
        type: "COLLECT_FOLLOWERS",
        platform: dashId,
      });
      if (res?.ok && res.snapshot) {
        return { ok: true, platform: dashId, snapshot: res.snapshot };
      }
      if (res?.reason) {
        lastReason = res.reason;
      }
    }
    return { ok: false, platform: dashId, reason: lastReason };
  } catch (err) {
    return {
      ok: false,
      platform: dashId,
      reason: err instanceof Error ? err.message : "读取失败",
    };
  } finally {
    if (createdTemp && tab?.id) {
      chrome.tabs.remove(tab.id).catch(() => undefined);
    }
  }
}

export async function syncFollowersInBrowser(requestedPlatforms, openTempTab = false) {
  let keys;
  if (Array.isArray(requestedPlatforms) && requestedPlatforms.length) {
    keys = requestedPlatforms.map((p) => String(p).replace(/-/g, "_"));
  } else {
    keys = [...DEFAULT_FAST_FOLLOWER_KEYS];
    for (const extra of ["youtube", "instagram", "x"]) {
      const statsUrl = FOLLOWER_STATS_URLS[extra];
      if (!statsUrl) continue;
      const host = new URL(statsUrl).hostname;
      const openTabs = await chrome.tabs.query({ url: `*://${host}/*` }).catch(() => []);
      if (openTabs.length > 0) {
        keys.push(extra);
      }
    }
  }

  const collected = [];
  const skipped = [];

  // 双并发池巡检（相比原串行 8×14s 提速 6~10 倍，且单平台巡检 1~2s 内返回）
  const concurrency = Math.min(2, keys.length || 1);
  let cursor = 0;
  const workers = Array.from({ length: concurrency }, async () => {
    while (cursor < keys.length) {
      const idx = cursor++;
      const key = keys[idx];
      const itemRes = await collectSinglePlatformFollower(key, openTempTab);
      if (itemRes.ok && itemRes.snapshot) {
        collected.push(itemRes.snapshot);
      } else {
        skipped.push({
          platform: itemRes.platform,
          reason: itemRes.reason || "未读到粉丝数据",
          notLoggedIn: Boolean(itemRes.notLoggedIn),
          notOpen: Boolean(itemRes.notOpen),
        });
      }
    }
  });
  await Promise.all(workers);

  if (!collected.length) {
    return {
      ok: false,
      collectedCount: 0,
      snapshots: [],
      skipped,
      error: openTempTab
        ? "巡检完成，暂未检测到已登录的创作者后台粉丝数据，请先在浏览器登录任一平台创作者后台"
        : "未在当前已打开的标签页检测到创作者后台，可切换为「后台静默巡检已登录平台」或先打开创作者页面",
    };
  }

  try {
    const uploaded = await uploadCollectedFollowers(collected);
    return {
      ok: true,
      collectedCount: collected.length,
      savedCount: uploaded?.saved || collected.length,
      platforms: collected.map((c) => c.platform),
      snapshots: collected,
      skipped,
    };
  } catch (err) {
    return {
      ok: false,
      collectedCount: collected.length,
      snapshots: collected,
      skipped,
      error: err instanceof Error ? err.message : "上传粉丝快照至 MeiyeAI 失败",
    };
  }
}
