import { ALARM_CHECK_UPDATE, ALARM_POLL_TASKS, EXTENSION_VERSION, isTrustedMeiyeOrigin } from "../shared/constants.js";
import { confirmDevicePairing, pingBackendDevice } from "../services/api-client.js";
import { registerBackgroundMediaStreamPort } from "../services/media-streamer.js";
import {
  applyUpdateStateFromPing,
  checkExtensionUpdate,
  syncUpdateBadgeFromCache,
  triggerExtensionUpdate,
} from "../services/update-checker.js";
import {
  cancelLocalTaskItem,
  checkPlatformLoginInBrowser,
  collectMetricsInBrowser,
  handleTaskUpdateFromCreator,
  retryLocalTaskItem,
  syncAndDispatchClaimedTasks,
  syncFollowersInBrowser,
} from "../services/task-runner.js";
import { clearDeviceAuth, getDeviceAuth, getStoredTasks, getUpdateState, saveDeviceAuth } from "../storage/state-store.js";

// 注册云端媒体分片流服务（供 CSP 受限页面回退拉取短时签名视频）
registerBackgroundMediaStreamPort();

function ensurePollingAlarm() {
  chrome.alarms.create(ALARM_POLL_TASKS, {
    periodInMinutes: 0.5,
  });
  chrome.alarms.create(ALARM_CHECK_UPDATE, {
    periodInMinutes: 30,
  });
}

chrome.runtime.onInstalled.addListener(() => {
  ensurePollingAlarm();
  void syncUpdateBadgeFromCache();
  void checkExtensionUpdate({ force: false });
  if (chrome.sidePanel?.setPanelBehavior) {
    chrome.sidePanel.setPanelBehavior({ openPanelOnActionClick: false }).catch(() => undefined);
  }
});

chrome.runtime.onStartup.addListener(() => {
  ensurePollingAlarm();
  void syncUpdateBadgeFromCache();
  void checkExtensionUpdate({ force: false });
  void syncAndDispatchClaimedTasks();
});

chrome.alarms.onAlarm.addListener((alarm) => {
  if (alarm.name === ALARM_POLL_TASKS) {
    void (async () => {
      const auth = await getDeviceAuth();
      if (!auth || !auth.deviceToken || auth.authExpired) return;
      const pingRes = await pingBackendDevice().catch(() => null);
      if (pingRes) {
        void applyUpdateStateFromPing(pingRes, auth.apiOrigin);
      }
      await syncAndDispatchClaimedTasks();
    })();
  }
  if (alarm.name === ALARM_CHECK_UPDATE) {
    void checkExtensionUpdate({ force: false });
  }
});

chrome.notifications.onClicked.addListener(async (notifId) => {
  if (notifId.startsWith("meiye_update_")) {
    chrome.notifications.clear(notifId).catch(() => undefined);
    void triggerExtensionUpdate().catch(() => undefined);
    return;
  }
  if (!notifId.startsWith("meiye_")) return;
  const parts = notifId.split("_");
  const taskItemId = parts[1];
  const tasks = await getStoredTasks();
  const matched = tasks.find((t) => t.taskItemId === taskItemId);
  if (matched?.tabId) {
    chrome.tabs.update(matched.tabId, { active: true }).catch(() => undefined);
  }
});

chrome.runtime.onMessage.addListener((msg, sender, sendResponse) => {
  if (!msg || typeof msg !== "object") return false;

  // 1. 来自创作者页面执行脚本的状态回传
  if (msg.source === "meiye-creator-executor" && msg.type === "CREATOR_TASK_UPDATE") {
    void handleTaskUpdateFromCreator(msg.taskItemId, msg.payload).then(() => sendResponse({ ok: true }));
    return true;
  }

  // 2. 来自受信任 MeiyeAI 网站的通信桥请求
  if (msg.source === "meiye-web-bridge") {
    const tabOrigin = sender.origin || (sender.url ? new URL(sender.url).origin : msg.origin);
    if (!isTrustedMeiyeOrigin(tabOrigin)) {
      sendResponse({ ok: false, error: "拒绝非受信任网页的插件调用" });
      return false;
    }

    if (msg.type === "MEIYE_EXT_PING") {
      void (async () => {
        const [auth, tasks, updateInfo] = await Promise.all([
          getDeviceAuth(),
          getStoredTasks(),
          getUpdateState(),
        ]);
        if (auth?.deviceToken && !auth.authExpired) {
          // 后台异步刷新设备心跳，绝不阻塞前端毫秒级握手探测
          void pingBackendDevice()
            .then((pingRes) => {
              if (pingRes) void applyUpdateStateFromPing(pingRes, auth.apiOrigin);
            })
            .catch(() => undefined);
        }
        sendResponse({
          installed: true,
          extensionVersion: EXTENSION_VERSION,
          capabilities: [
            "followers_sync_v2",
            "fast_login_check_v2",
            "per_platform_progress",
            "work_metrics_v2",
            "self_update_check_v1",
            "runtime_reload_v1",
          ],
          paired: Boolean(auth?.deviceToken && !auth?.authExpired),
          deviceId: auth?.deviceId || "",
          deviceName: auth?.deviceName || "",
          accountLabel: auth?.accountLabel || "",
          workspaceId: auth?.workspaceId || "",
          apiOrigin: auth?.apiOrigin || "",
          authExpired: Boolean(auth?.authExpired),
          activeTaskCount: tasks.filter((t) => !["PUBLISHED", "FAILED", "CANCELLED"].includes(t.status)).length,
          updateInfo: updateInfo || null,
        });
      })();
      return true;
    }

    if (msg.type === "MEIYE_EXT_PAIR") {
      void (async () => {
        try {
          const auth = await confirmDevicePairing({
            apiOrigin: msg.payload?.apiOrigin || tabOrigin,
            webOrigin: msg.payload?.webOrigin || tabOrigin,
            pairingCode: msg.payload?.pairingCode,
            deviceName: msg.payload?.deviceName,
            browserType: msg.payload?.browserType,
          });
          await saveDeviceAuth(auth);
          ensurePollingAlarm();
          chrome.runtime.sendMessage({ type: "LOCAL_AUTH_CHANGED" }).catch(() => undefined);
          void syncAndDispatchClaimedTasks();
          sendResponse({ ok: true, deviceId: auth.deviceId, deviceName: auth.deviceName });
        } catch (err) {
          sendResponse({ ok: false, error: err instanceof Error ? err.message : "设备配对确认失败" });
        }
      })();
      return true;
    }

    if (msg.type === "MEIYE_EXT_SYNC_NOW") {
      void syncAndDispatchClaimedTasks().then((res) => sendResponse(res));
      return true;
    }

    if (msg.type === "MEIYE_EXT_OPEN_SIDEPANEL") {
      void (async () => {
        try {
          if (sender.tab?.windowId && chrome.sidePanel?.open) {
            await chrome.sidePanel.open({ windowId: sender.tab.windowId });
            sendResponse({ ok: true });
          } else {
            sendResponse({ ok: false });
          }
        } catch {
          sendResponse({ ok: false });
        }
      })();
      return true;
    }

    if (msg.type === "MEIYE_EXT_CHECK_PLATFORM_LOGIN") {
      void checkPlatformLoginInBrowser(msg.payload?.platform).then((res) => sendResponse(res));
      return true;
    }

    if (msg.type === "MEIYE_EXT_COLLECT_METRICS") {
      void collectMetricsInBrowser(msg.payload?.platform, {
        publishedUrl: msg.payload?.publishedUrl,
        title: msg.payload?.title,
        openTempTab: msg.payload?.openTempTab !== false,
      }).then((res) => sendResponse(res));
      return true;
    }

    if (msg.type === "MEIYE_EXT_SYNC_FOLLOWERS") {
      void syncFollowersInBrowser(msg.payload?.platforms, Boolean(msg.payload?.openTempTab)).then((res) => sendResponse(res));
      return true;
    }

    if (msg.type === "MEIYE_EXT_UNLINK") {
      void clearDeviceAuth().then(() => {
        chrome.runtime.sendMessage({ type: "LOCAL_AUTH_CHANGED" }).catch(() => undefined);
        sendResponse({ ok: true });
      });
      return true;
    }

    if (msg.type === "MEIYE_EXT_RELOAD") {
      sendResponse({ ok: true, reloading: true });
      setTimeout(() => {
        chrome.runtime.reload();
      }, 120);
      return false;
    }
  }

  // 3. 来自插件自身 Popup 与 SidePanel 的内部管理指令
  if (msg.source === "meiye-extension-ui") {
    if (msg.type === "UI_GET_STATE") {
      void (async () => {
        const [auth, tasks, updateInfo] = await Promise.all([
          getDeviceAuth(),
          getStoredTasks(),
          getUpdateState(),
        ]);
        sendResponse({ ok: true, extensionVersion: EXTENSION_VERSION, auth, tasks, updateInfo: updateInfo || null });
      })();
      return true;
    }

    if (msg.type === "UI_CHECK_UPDATE") {
      void checkExtensionUpdate({ force: true, apiOrigin: msg.payload?.apiOrigin }).then((res) => sendResponse(res));
      return true;
    }

    if (msg.type === "UI_TRIGGER_UPDATE") {
      void triggerExtensionUpdate()
        .then((res) => sendResponse(res))
        .catch((err) => sendResponse({ ok: false, error: err instanceof Error ? err.message : "启动更新失败" }));
      return true;
    }

    if (msg.type === "UI_RELOAD_EXTENSION") {
      sendResponse({ ok: true });
      setTimeout(() => {
        chrome.runtime.reload();
      }, 100);
      return false;
    }

    if (msg.type === "UI_OPEN_EXTENSIONS_PAGE") {
      const isEdge = /Edg\//i.test(navigator.userAgent);
      const url = isEdge ? "edge://extensions" : "chrome://extensions";
      void chrome.tabs.create({ url, active: true }).then(() => sendResponse({ ok: true, url }));
      return true;
    }

    if (msg.type === "UI_OPEN_URL") {
      const rawUrl = String(msg.payload?.url || "").trim();
      const allowedHosts = new Set([
        "meiyeai.cn",
        "www.meiyeai.cn",
        "localhost",
        "127.0.0.1",
        "creator.douyin.com",
        "creator.xiaohongshu.com",
        "cp.kuaishou.com",
        "channels.weixin.qq.com",
        "member.bilibili.com",
        "passport.bilibili.com",
        "studio.youtube.com",
        "www.tiktok.com",
        "www.instagram.com",
        "x.com",
      ]);
      try {
        const parsed = new URL(rawUrl);
        if ((parsed.protocol === "https:" || parsed.protocol === "http:") && allowedHosts.has(parsed.hostname)) {
          void chrome.tabs.create({ url: parsed.toString(), active: true }).then(() => sendResponse({ ok: true }));
        } else {
          sendResponse({ ok: false, error: "不允许打开该地址" });
        }
      } catch {
        sendResponse({ ok: false, error: "无效的地址" });
      }
      return true;
    }

    if (msg.type === "UI_MANUAL_PAIR") {
      void (async () => {
        try {
          const auth = await confirmDevicePairing({
            apiOrigin: msg.payload?.apiOrigin,
            webOrigin: msg.payload?.apiOrigin,
            pairingCode: msg.payload?.pairingCode,
            deviceName: msg.payload?.deviceName,
            browserType: /Edg\//i.test(navigator.userAgent) ? "Microsoft Edge" : "Google Chrome",
          });
          await saveDeviceAuth(auth);
          ensurePollingAlarm();
          void syncAndDispatchClaimedTasks();
          sendResponse({ ok: true, auth });
        } catch (err) {
          sendResponse({ ok: false, error: err instanceof Error ? err.message : "配对失败" });
        }
      })();
      return true;
    }

    if (msg.type === "UI_SYNC_NOW") {
      void syncAndDispatchClaimedTasks().then((res) => sendResponse(res));
      return true;
    }

    if (msg.type === "UI_UNLINK") {
      void clearDeviceAuth().then(() => sendResponse({ ok: true }));
      return true;
    }

    if (msg.type === "UI_CHECK_PLATFORMS") {
      void (async () => {
        const targets = msg.payload?.platforms || ["douyin", "xiaohongshu", "kuaishou", "wechat_channels"];
        const results = {};
        for (const p of targets) {
          results[p] = await checkPlatformLoginInBrowser(p);
        }
        sendResponse({ ok: true, results });
      })();
      return true;
    }

    if (msg.type === "UI_FOCUS_TASK_TAB") {
      void (async () => {
        if (msg.tabId) {
          await chrome.tabs.update(msg.tabId, { active: true }).catch(() => undefined);
        } else if (msg.fallbackUrl) {
          await chrome.tabs.create({ url: msg.fallbackUrl, active: true });
        }
        sendResponse({ ok: true });
      })();
      return true;
    }

    if (msg.type === "UI_RETRY_TASK") {
      void retryLocalTaskItem(msg.taskItemId).then((res) => sendResponse(res));
      return true;
    }

    if (msg.type === "UI_CANCEL_TASK") {
      void cancelLocalTaskItem(msg.taskItemId).then(() => sendResponse({ ok: true }));
      return true;
    }
  }

  return false;
});
