/**
 * 只读创作者后台粉丝与趋势快照读取器（仅在用户本人已登录的创作者页面执行）。
 * 参考 CzzzzzzJ/mdldm-maitian (MIT License) src/followers.mjs 的创作者页字段映射，
 * 不读取或上传任何 Cookie、密码或会话凭据。
 */

function parseCountText(raw) {
  if (raw == null) return null;
  if (typeof raw === "number" && Number.isFinite(raw)) return Math.round(raw);
  const str = String(raw).replace(/,/g, "").trim();
  const m = str.match(/^([\d.]+)\s*(万|萬|亿|K|M|w)?/i);
  if (!m) return null;
  const unit = (m[2] || "").toLowerCase();
  const mult =
    unit === "万" || unit === "萬" || unit === "w"
      ? 1e4
      : unit === "亿"
        ? 1e8
        : unit === "k"
          ? 1e3
          : unit === "m"
            ? 1e6
            : 1;
  const val = Math.round(parseFloat(m[1]) * mult);
  return Number.isFinite(val) && val >= 0 ? val : null;
}

function formatDayStr(input) {
  const d = input instanceof Date ? input : new Date(input);
  if (Number.isNaN(d.getTime())) return "";
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

function extractWeChatShadowText(doc) {
  const host = doc.querySelector("wujie-app");
  const root = host?.shadowRoot;
  if (!root) return "";
  const walker = doc.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  const parts = [];
  let node = walker.nextNode();
  while (node) {
    const tag = node.parentElement?.tagName || "";
    if (!/^(STYLE|SCRIPT)$/i.test(tag)) {
      const txt = (node.textContent || "").trim().replace(/\s+/g, " ");
      if (txt) parts.push(txt);
    }
    node = walker.nextNode();
  }
  return parts.join(" | ");
}

export async function collectCreatorFollowerSnapshot(platform, doc) {
  const norm = String(platform || "").replace(/_/g, "-").toLowerCase();

  if (norm === "bilibili") {
    const [statRes, graphRes] = await Promise.all([
      fetch("/x/web/index/stat", { credentials: "include" }).then((r) => (r.ok ? r.json() : null)).catch(() => null),
      fetch("/x/web/data/v2/overview/stat/graph?period=2&s_locale=zh_CN&type=fan", { credentials: "include" })
        .then((r) => (r.ok ? r.json() : null))
        .catch(() => null),
    ]);
    const total = parseCountText(statRes?.data?.total_fans);
    if (total == null) return null;
    const todayNet = parseCountText(statRes?.data?.incr_fans);
    const tendency = Array.isArray(graphRes?.data?.tendency) ? graphRes.data.tendency : [];
    const history = tendency
      .map((item) => ({
        day: formatDayStr(Number(item?.date_key) * 1000),
        net: typeof item?.total_inc === "number" ? Math.round(item.total_inc) : null,
      }))
      .filter((h) => h.day && h.net != null);
    return {
      platform: "bilibili",
      totalFollowers: total,
      todayNet: todayNet ?? undefined,
      history,
    };
  }

  if (norm === "douyin") {
    const info = await fetch("/web/api/media/user/info/", { credentials: "include" })
      .then((r) => (r.ok ? r.json() : null))
      .catch(() => null);
    let total = parseCountText(info?.user?.follower_count);
    if (total == null) {
      const m = (doc.body?.innerText || "").match(/粉丝\s*\n?\s*([\d,.]+\s*[万wW亿]?)/);
      total = m ? parseCountText(m[1]) : null;
    }
    if (total == null) return null;
    return { platform: "douyin", totalFollowers: total, history: [] };
  }

  if (norm === "xiaohongshu") {
    const res = await fetch("/api/galaxy/creator/data/fans/overall_new", { credentials: "include" })
      .then((r) => (r.ok ? r.json() : null))
      .catch(() => null);
    const thirty = res?.data?.thirty;
    if (thirty && thirty.fans_count != null) {
      const total = parseCountText(thirty.fans_count);
      const gainMap = Object.fromEntries((thirty.rise_fans_list || []).map((i) => [i.date, parseCountText(i.count)]));
      const lossMap = Object.fromEntries((thirty.leave_fans_list || []).map((i) => [i.date, parseCountText(i.count)]));
      const history = (thirty.fans_list || [])
        .map((i) => ({
          day: formatDayStr(i.date),
          total: parseCountText(i.count),
          gain: gainMap[i.date] ?? undefined,
          loss: lossMap[i.date] ?? undefined,
        }))
        .filter((h) => h.day && h.total != null);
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
    if (total == null) return null;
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
          loss: parseCountText(m[6]) ?? undefined,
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
