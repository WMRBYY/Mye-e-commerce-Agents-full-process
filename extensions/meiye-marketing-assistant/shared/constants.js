export const EXTENSION_VERSION = "0.3.1";
export const BRIDGE_CHANNEL_TAG = "MEIYE_MARKETING_BRIDGE_V1";
export const ALARM_POLL_TASKS = "meiye_marketing_poll_tasks";
export const ALARM_CHECK_UPDATE = "meiye_marketing_check_update";
export const DEFAULT_WEB_ORIGIN = "https://meiyeai.cn";

export function parseSemver(version) {
  const clean = String(version || "").trim().replace(/^v/i, "").split("-")[0];
  const parts = clean.split(".").map((n) => Number.parseInt(n, 10) || 0);
  return [parts[0] || 0, parts[1] || 0, parts[2] || 0];
}

export function compareSemver(a, b) {
  const va = parseSemver(a);
  const vb = parseSemver(b);
  for (let i = 0; i < 3; i += 1) {
    if (va[i] > vb[i]) return 1;
    if (va[i] < vb[i]) return -1;
  }
  return 0;
}

export const ALLOWED_WEB_ORIGINS = [
  "https://meiyeai.cn",
  "https://www.meiyeai.cn",
  "http://localhost",
  "http://127.0.0.1",
];

export function isTrustedMeiyeOrigin(origin) {
  if (!origin || typeof origin !== "string") return false;
  try {
    const parsed = new URL(origin);
    if (parsed.protocol === "https:" && (parsed.hostname === "meiyeai.cn" || parsed.hostname === "www.meiyeai.cn")) {
      return true;
    }
    if (parsed.protocol === "http:" && (parsed.hostname === "localhost" || parsed.hostname === "127.0.0.1")) {
      return true;
    }
    return false;
  } catch {
    return false;
  }
}

export const PLATFORM_CREATOR_URLS = {
  douyin: {
    name: "抖音",
    loginUrl: "https://creator.douyin.com/",
    uploadUrl: "https://creator.douyin.com/creator-micro/content/upload",
    manageUrl: "https://creator.douyin.com/creator-micro/content/manage",
  },
  xiaohongshu: {
    name: "小红书",
    loginUrl: "https://creator.xiaohongshu.com/login",
    uploadUrl: "https://creator.xiaohongshu.com/publish/publish?from=menu&target=video",
    manageUrl: "https://creator.xiaohongshu.com/new/note-manager",
  },
  kuaishou: {
    name: "快手",
    loginUrl: "https://cp.kuaishou.com/",
    uploadUrl: "https://cp.kuaishou.com/article/publish/video",
    manageUrl: "https://cp.kuaishou.com/article/manage/video",
  },
  wechat_channels: {
    name: "微信视频号",
    loginUrl: "https://channels.weixin.qq.com/login.html",
    uploadUrl: "https://channels.weixin.qq.com/platform/post/create",
    manageUrl: "https://channels.weixin.qq.com/platform/post/list",
  },
  bilibili: {
    name: "哔哩哔哩",
    loginUrl: "https://passport.bilibili.com/login",
    uploadUrl: "https://member.bilibili.com/platform/upload/video/frame",
    manageUrl: "https://member.bilibili.com/platform/upload-manager/article",
  },
  youtube: {
    name: "YouTube",
    loginUrl: "https://studio.youtube.com/",
    uploadUrl: "https://studio.youtube.com/",
    manageUrl: "https://studio.youtube.com/",
  },
  tiktok: {
    name: "TikTok",
    loginUrl: "https://www.tiktok.com/login",
    uploadUrl: "https://www.tiktok.com/tiktokstudio/upload",
    manageUrl: "https://www.tiktok.com/tiktokstudio/content",
  },
  instagram: {
    name: "Instagram",
    loginUrl: "https://www.instagram.com/accounts/login/",
    uploadUrl: "https://www.instagram.com/",
    manageUrl: "https://www.instagram.com/",
  },
  x: {
    name: "X",
    loginUrl: "https://x.com/i/flow/login",
    uploadUrl: "https://x.com/compose/post",
    manageUrl: "https://x.com/",
  },
};
