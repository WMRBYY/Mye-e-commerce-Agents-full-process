/**
 * 只读创作者后台作品数据读取器（仅在用户本人已登录的创作者管理页面执行）。
 * 用于补采平台公开页不返回的指标（如抖音播放量、小红书观看量等）。
 * 不读取或上传任何 Cookie、密码或会话凭据。
 */

function parseCount(raw) {
  if (raw == null) return null;
  if (typeof raw === "number") {
    if (!Number.isFinite(raw) || raw < 0) return null;
    return Math.round(raw);
  }
  const str = String(raw).replace(/,/g, "").trim().replace(/\+$/, "");
  if (!str || str === "-" || str === "--") return null;
  const m = str.match(/^([\d.]+)\s*(万|萬|亿|k|m|w)?$/i);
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

function normText(raw) {
  return String(raw || "")
    .replace(/\s+/g, "")
    .replace(/[，。！？、,.!?;；:："'“”‘’#]/g, "")
    .toLowerCase();
}

export function extractExternalIdFromUrl(platform, rawUrl) {
  const s = String(rawUrl || "").trim();
  if (!s) return "";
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
    if (t) return t;
  }
  if (Array.isArray(item?.anchors)) {
    for (const anc of item.anchors) {
      if (skipTag(anc?.title_tag)) continue;
      const t = String(anc?.title || "").trim();
      if (t) return t;
    }
  }
  return "";
}

function matchItem(list, { externalId, title }, getId, getTitle) {
  if (!Array.isArray(list) || !list.length) return null;
  if (externalId) {
    const byId = list.find((it) => String(getId(it) || "") === externalId);
    if (byId) return byId;
  }
  const targetTitle = normText(title);
  if (targetTitle) {
    const exact = list.find((it) => normText(getTitle(it)) === targetTitle);
    if (exact) return exact;
    const partial = list.find((it) => {
      const candidate = normText(getTitle(it));
      return candidate && (candidate.includes(targetTitle) || targetTitle.includes(candidate));
    });
    if (partial) return partial;
    // 如果明确指定了作品 ID 或标题但列表中未命中，返回 null，避免误填其他作品数据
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
    if (targetId && link?.href && !link.href.includes(targetId)) continue;
    if (targetTitle && !targetId && !normText(text).includes(targetTitle)) continue;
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
        shares,
      };
    }
  }
  return null;
}

export async function collectCreatorWorkMetrics(platform, doc, opts = {}) {
  const norm = String(platform || "").replace(/-/g, "_").toLowerCase();
  const externalId = extractExternalIdFromUrl(norm, opts.publishedUrl);
  const title = String(opts.title || "").trim();

  if (norm === "douyin") {
    const data = await fetch("/janus/douyin/creator/pc/work_list?status=0&count=30&cursor=0", {
      credentials: "include",
    })
      .then((r) => (r.ok ? r.json() : null))
      .catch(() => null);
    const list = Array.isArray(data?.aweme_list) ? data.aweme_list : [];
    const matched = matchItem(
      list,
      { externalId, title },
      (it) => it?.aweme_id,
      (it) => it?.desc,
    );
    if (matched) {
      const st = matched.statistics || {};
      return {
        externalPostId: matched.aweme_id || externalId || "",
        publishedUrl: matched.aweme_id
          ? `https://www.douyin.com/video/${matched.aweme_id}`
          : opts.publishedUrl || "",
        title: String(matched.desc || title || "").trim(),
        productName: pickProductFromDouyinItem(matched),
        coverUrl: String(
          matched.video?.cover?.url_list?.[0] ||
            matched.video?.origin_cover?.url_list?.[0] ||
            matched.video?.dynamic_cover?.url_list?.[0] ||
            "",
        ).trim(),
        views: parseCount(st.play_count),
        likes: parseCount(st.digg_count),
        comments: parseCount(st.comment_count),
        favorites: parseCount(st.collect_count),
        shares: parseCount(st.share_count),
      };
    }
    return fallbackDouyinDomMetrics(doc, opts);
  }

  if (norm === "bilibili") {
    const data = await fetch("/x/web/archives?status=pubed&pn=1&ps=30", {
      credentials: "include",
    })
      .then((r) => (r.ok ? r.json() : null))
      .catch(() => null);
    const list = Array.isArray(data?.data?.arc_audits) ? data.data.arc_audits : [];
    const matched = matchItem(
      list,
      { externalId, title },
      (it) => it?.Archive?.bvid || it?.bvid,
      (it) => it?.Archive?.title || it?.title,
    );
    if (!matched) return null;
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
      shares: parseCount(st.share),
    };
  }

  if (norm === "xiaohongshu") {
    const data = await fetch("/api/galaxy/creator/note/user/posted?tab=0&page=0", {
      credentials: "include",
    })
      .then((r) => (r.ok ? r.json() : null))
      .catch(() => null);
    const list = Array.isArray(data?.data?.notes)
      ? data.data.notes
      : Array.isArray(data?.data?.note_list)
        ? data.data.note_list
        : [];
    const matched = matchItem(
      list,
      { externalId, title },
      (it) => it?.id || it?.note_id,
      (it) => it?.display_title || it?.title,
    );
    if (!matched) return null;
    const noteId = matched.id || matched.note_id || externalId || "";
    return {
      externalPostId: noteId,
      publishedUrl: noteId ? `https://www.xiaohongshu.com/explore/${noteId}` : opts.publishedUrl || "",
      title: String(matched.display_title || matched.title || title || "").trim(),
      coverUrl: String(
        matched.cover?.url ||
          matched.cover_url ||
          matched.images_list?.[0]?.url ||
          "",
      ).trim(),
      views: parseCount(matched.view_count ?? matched.read_count),
      likes: parseCount(matched.likes ?? matched.liked_count),
      comments: parseCount(matched.comments_count ?? matched.comment_count),
      favorites: parseCount(matched.collected_count ?? matched.collect_count),
      shares: parseCount(matched.shared_count ?? matched.share_count),
    };
  }

  return null;
}
