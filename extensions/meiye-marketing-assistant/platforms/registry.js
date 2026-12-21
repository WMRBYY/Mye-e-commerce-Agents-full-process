import { bilibiliAdapter } from "./bilibili/adapter.js";
import { douyinAdapter } from "./douyin/adapter.js";
import { instagramAdapter } from "./instagram/adapter.js";
import { kuaishouAdapter } from "./kuaishou/adapter.js";
import { tiktokAdapter } from "./tiktok/adapter.js";
import { wechatChannelsAdapter } from "./wechat-channels/adapter.js";
import { xAdapter } from "./x/adapter.js";
import { xiaohongshuAdapter } from "./xiaohongshu/adapter.js";
import { youtubeAdapter } from "./youtube/adapter.js";

export const PLATFORM_ADAPTERS = {
  douyin: douyinAdapter,
  xiaohongshu: xiaohongshuAdapter,
  kuaishou: kuaishouAdapter,
  wechat_channels: wechatChannelsAdapter,
  bilibili: bilibiliAdapter,
  youtube: youtubeAdapter,
  tiktok: tiktokAdapter,
  instagram: instagramAdapter,
  x: xAdapter,
};

export function getPlatformAdapter(platformId) {
  return PLATFORM_ADAPTERS[platformId] || null;
}
