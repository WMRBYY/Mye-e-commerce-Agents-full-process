const STORAGE_KEYS = {
  AUTH: "meiye_device_auth_v1",
  TASKS: "meiye_active_tasks_v1",
  SEQ: "meiye_callback_seq_v1",
  UPDATE: "meiye_update_state_v1",
};

/**
 * 读取本地设备授权状态（仅存限权 deviceToken，绝不保存用户网站 Cookie 或平台密码）。
 */
export async function getDeviceAuth() {
  const res = await chrome.storage.local.get(STORAGE_KEYS.AUTH);
  return res[STORAGE_KEYS.AUTH] || null;
}

export async function saveDeviceAuth(auth) {
  await chrome.storage.local.set({ [STORAGE_KEYS.AUTH]: auth });
}

export async function markDeviceAuthExpired() {
  const cur = await getDeviceAuth();
  if (!cur) return;
  await chrome.storage.local.set({
    [STORAGE_KEYS.AUTH]: {
      ...cur,
      deviceToken: "",
      authExpired: true,
    },
  });
}

export async function clearDeviceAuth() {
  await chrome.storage.local.remove([STORAGE_KEYS.AUTH, STORAGE_KEYS.TASKS]);
}

/**
 * 持久化当前扩展已认领的子任务列表，兼容 MV3 Service Worker 随时休眠与重启恢复。
 */
export async function getStoredTasks() {
  const res = await chrome.storage.local.get(STORAGE_KEYS.TASKS);
  return Array.isArray(res[STORAGE_KEYS.TASKS]) ? res[STORAGE_KEYS.TASKS] : [];
}

export async function saveStoredTasks(tasks) {
  // 最多保留最近 50 条任务记录，防止本地存储无限增长
  const trimmed = tasks.slice(0, 50);
  await chrome.storage.local.set({ [STORAGE_KEYS.TASKS]: trimmed });
}

export async function upsertStoredTask(taskPatch) {
  const list = await getStoredTasks();
  const idx = list.findIndex((t) => t.taskItemId === taskPatch.taskItemId);
  if (idx >= 0) {
    list[idx] = { ...list[idx], ...taskPatch, updatedAtLocal: new Date().toISOString() };
  } else {
    list.unshift({ ...taskPatch, updatedAtLocal: new Date().toISOString() });
  }
  await saveStoredTasks(list);
  return idx >= 0 ? list[idx] : list[0];
}

export async function nextCallbackSeq() {
  const res = await chrome.storage.local.get(STORAGE_KEYS.SEQ);
  const next = (Number(res[STORAGE_KEYS.SEQ]) || Date.now()) + 1;
  await chrome.storage.local.set({ [STORAGE_KEYS.SEQ]: next });
  return next;
}

export async function getUpdateState() {
  const res = await chrome.storage.local.get(STORAGE_KEYS.UPDATE);
  return res[STORAGE_KEYS.UPDATE] || null;
}

export async function saveUpdateState(patch) {
  const cur = (await getUpdateState()) || {};
  const next = { ...cur, ...patch };
  await chrome.storage.local.set({ [STORAGE_KEYS.UPDATE]: next });
  return next;
}
