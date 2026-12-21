import { AnimatePresence } from "motion/react";
import { ArrowUpRight, BarChart3, CheckCircle2, ExternalLink, FileUp, Filter, Plus, RefreshCw, Sparkles, Trash2, Wand2, X } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useNavigate } from "react-router";

import { workspacePath } from "@/lib/workspace-routes";
import {
    MarketingAIGeneratingBanner,
    MarketingAISpinner,
    MarketingDropdown,
    MarketingPillButton,
    MarketingPillTabs,
    MarketingStatusChip,
    useMarketingElapsed,
    type MarketingDropdownOption,
} from "@/pages/marketing/marketing-ui";
import { formatMetricValue, PlatformBadgeIcon } from "@/pages/marketing/platform-icons";
import {
    deleteMarketingMetric,
    generateMarketingAIReview,
    getMarketingAnalytics,
    listMarketingPublishTasks,
    parseMarketingWorkLink,
    recordMarketingMetricsBatch,
    type MarketingAIReviewAction,
    type MarketingAIReviewResponse,
    type MarketingAnalyticsOverview,
    type MarketingDimensionSummary,
    type MarketingPlatformCapabilities,
    type PublishMetricRecord,
    type PublishTaskItemView,
    type RecordMarketingMetricInput,
} from "@/services/api/marketing";
import { collectCreatorMetricsWithExtension, type ExtensionDetectedSnapshot } from "@/services/marketing-extension-bridge";

function parseOptionalInt(raw: string | undefined): number | null {
    if (raw === undefined) return null;
    const clean = raw.trim().replace(/,/g, "");
    if (!clean || clean === "--" || clean === "-") return null;
    const n = Number.parseInt(clean, 10);
    return Number.isFinite(n) ? n : null;
}

function formatLocalYMD(d: Date): string {
    const pad = (n: number) => String(n).padStart(2, "0");
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

export function parseCsvLine(line: string): string[] {
    const out: string[] = [];
    let cur = "";
    let inQuotes = false;
    for (let i = 0; i < line.length; i += 1) {
        const ch = line[i];
        if (ch === '"') {
            if (inQuotes && line[i + 1] === '"') {
                cur += '"';
                i += 1;
            } else {
                inQuotes = !inQuotes;
            }
        } else if (ch === "," && !inQuotes) {
            out.push(cur.trim());
            cur = "";
        } else {
            cur += ch;
        }
    }
    out.push(cur.trim());
    return out;
}

export function detectPlatformFromWorkUrl(raw: string): string {
    const s = raw.trim().toLowerCase();
    if (!s) return "";
    if (s.includes("douyin.com") || s.includes("iesdouyin.com")) return "douyin";
    if (s.includes("xiaohongshu.com") || s.includes("xhslink.com")) return "xiaohongshu";
    if (s.includes("kuaishou.com") || s.includes("chenzhongtech.com")) return "kuaishou";
    if (s.includes("channels.weixin.qq.com")) return "wechat_channels";
    if (s.includes("bilibili.com") || s.includes("b23.tv") || s.includes("bili2233.cn")) return "bilibili";
    if (s.includes("youtube.com") || s.includes("youtu.be")) return "youtube";
    if (s.includes("tiktok.com")) return "tiktok";
    if (s.includes("instagram.com")) return "instagram";
    if (s.includes("x.com/") || s.includes("twitter.com/")) return "x";
    return "";
}

function looksLikeRecognizableWorkLink(raw: string): boolean {
    const s = raw.trim();
    if (!s) return false;
    if (/https?:\/\/[^\s]+/i.test(s)) return true;
    return /(?:v\.douyin\.com|b23\.tv|xhslink\.com|v\.kuaishou\.com|youtu\.be)\/\S+/i.test(s);
}

function toInputStr(v: number | null | undefined): string {
    return v == null || !Number.isFinite(v) ? "" : String(Math.round(v));
}

function normalizeUrlDedupKey(raw: string | undefined): string {
    if (!raw) return "";
    try {
        const u = new URL(raw.trim());
        const host = u.hostname.toLowerCase().replace(/^www\./, "");
        const path = u.pathname.replace(/\/+$/, "");
        const q = new URLSearchParams();
        if (host.includes("youtube.com") && u.searchParams.get("v")) q.set("v", u.searchParams.get("v")!);
        if (host.includes("bilibili.com") && u.searchParams.get("p") && u.searchParams.get("p") !== "1") q.set("p", u.searchParams.get("p")!);
        const qs = q.toString();
        return qs ? `${host}${path}?${qs}` : `${host}${path}`;
    } catch {
        return raw.trim().toLowerCase().replace(/\/+$/, "");
    }
}

export function MarketingAnalyticsTab({
    platforms,
    extensionSnapshot,
}: {
    platforms: MarketingPlatformCapabilities[];
    extensionSnapshot: ExtensionDetectedSnapshot;
}) {
    const navigate = useNavigate();
    const [rangeDays, setRangeDays] = useState<"7" | "30" | "0">("7");
    const [startDate, setStartDate] = useState("");
    const [endDate, setEndDate] = useState("");
    const [platformFilter, setPlatformFilter] = useState("");
    const [dimensionTab, setDimensionTab] = useState<"platform" | "video" | "product" | "source" | "time">("platform");

    const [overview, setOverview] = useState<MarketingAnalyticsOverview | null>(null);
    const [publishedItems, setPublishedItems] = useState<PublishTaskItemView[]>([]);
    const [loading, setLoading] = useState(false);

    // 手动录入 / 自动识别链接 / CSV 导入 / 插件辅助采集
    const [entryOpen, setEntryOpen] = useState(false);
    const [entryTaskItemId, setEntryTaskItemId] = useState("");
    const [entryAssetId, setEntryAssetId] = useState("");
    const [entryExternalPostId, setEntryExternalPostId] = useState("");
    const [entrySourceType, setEntrySourceType] = useState<"manual_entry" | "creator_assist">("manual_entry");
    const [entryPlatform, setEntryPlatform] = useState("douyin");
    const [entryTitle, setEntryTitle] = useState("");
    const [entryProduct, setEntryProduct] = useState("");
    const [entryCoverUrl, setEntryCoverUrl] = useState("");
    const [entryUrl, setEntryUrl] = useState("");
    const [entryPublishedAt, setEntryPublishedAt] = useState<string | undefined>(undefined);
    const [entryViews, setEntryViews] = useState("");
    const [entryLikes, setEntryLikes] = useState("");
    const [entryComments, setEntryComments] = useState("");
    const [entryFavorites, setEntryFavorites] = useState("");
    const [entryShares, setEntryShares] = useState("");
    const [entryFollowers, setEntryFollowers] = useState("");
    const [savingMetrics, setSavingMetrics] = useState(false);
    const [recognizingLink, setRecognizingLink] = useState(false);
    const [recognizeStatus, setRecognizeStatus] = useState<{ tone: "ok" | "warn" | "err"; text: string } | null>(null);
    const [deletingMetricId, setDeletingMetricId] = useState<string>("");
    const lastRecognizedUrlRef = useRef<string>("");
    const recognizeSeqRef = useRef(0);
    const recognizeTimerRef = useRef<number | null>(null);

    // AI 复盘助手
    const [aiBusy, setAiBusy] = useState<MarketingAIReviewAction | null>(null);
    const [aiReview, setAiReview] = useState<MarketingAIReviewResponse | null>(null);
    const reviewElapsed = useMarketingElapsed(aiBusy !== null);
    const [banner, setBanner] = useState<{ tone: "ok" | "err"; text: string } | null>(null);

    const csvInputRef = useRef<HTMLInputElement>(null);
    const numericRange = Number(rangeDays) as 7 | 30 | 0;

    const loadAnalytics = useCallback(async () => {
        setLoading(true);
        try {
            const [res, tasks] = await Promise.all([
                getMarketingAnalytics({
                    rangeDays: numericRange || undefined,
                    startDate: numericRange === 0 ? startDate || undefined : undefined,
                    endDate: numericRange === 0 ? endDate || undefined : undefined,
                    platform: platformFilter || undefined,
                }),
                listMarketingPublishTasks({ pageSize: 40 }),
            ]);
            setOverview(res);
            const pubItems = tasks.flatMap((t) => t.items).filter((it) => it.status === "PUBLISHED");
            setPublishedItems(pubItems);
        } catch (err) {
            setBanner({ tone: "err", text: err instanceof Error ? err.message : "读取运营数据失败" });
        } finally {
            setLoading(false);
        }
    }, [numericRange, startDate, endDate, platformFilter]);

    useEffect(() => {
        void loadAnalytics();
    }, [loadAnalytics]);

    const resetEntryForm = useCallback(() => {
        if (recognizeTimerRef.current != null) {
            window.clearTimeout(recognizeTimerRef.current);
            recognizeTimerRef.current = null;
        }
        recognizeSeqRef.current += 1;
        lastRecognizedUrlRef.current = "";
        setEntryTaskItemId("");
        setEntryAssetId("");
        setEntryExternalPostId("");
        setEntrySourceType("manual_entry");
        setEntryPlatform("douyin");
        setEntryTitle("");
        setEntryProduct("");
        setEntryCoverUrl("");
        setEntryUrl("");
        setEntryPublishedAt(undefined);
        setEntryViews("");
        setEntryLikes("");
        setEntryComments("");
        setEntryFavorites("");
        setEntryShares("");
        setEntryFollowers("");
        setRecognizeStatus(null);
        setRecognizingLink(false);
    }, []);

    const closeEntryModal = useCallback(() => {
        setEntryOpen(false);
        resetEntryForm();
    }, [resetEntryForm]);

    const handleAutoRecognizeLink = useCallback(
        async (rawInput?: string, opts?: { force?: boolean; hintPlatform?: string; hintTitle?: string }) => {
            const target = (rawInput ?? entryUrl).trim();
            if (!target) {
                setRecognizeStatus({ tone: "warn", text: "请先粘贴作品链接或包含链接的分享文案。" });
                return;
            }
            if (!opts?.force && lastRecognizedUrlRef.current === target) {
                return;
            }
            lastRecognizedUrlRef.current = target;
            const seq = ++recognizeSeqRef.current;

            const guessedPlat = detectPlatformFromWorkUrl(target) || opts?.hintPlatform || entryPlatform;
            if (guessedPlat) setEntryPlatform(guessedPlat);

            setRecognizingLink(true);
            setRecognizeStatus({ tone: "warn", text: "正在自动识别作品平台、标题、商品与真实数据…" });

            try {
                const parsed = await parseMarketingWorkLink({ url: target, platform: guessedPlat });
                if (recognizeSeqRef.current !== seq) return;

                const nextPlat = parsed.platform || guessedPlat;
                if (nextPlat) setEntryPlatform(nextPlat);
                if (parsed.publishedUrl) {
                    setEntryUrl(parsed.publishedUrl);
                    lastRecognizedUrlRef.current = parsed.publishedUrl;
                }
                if (parsed.externalPostId) setEntryExternalPostId(parsed.externalPostId);
                if (parsed.matchedTaskItemId) setEntryTaskItemId(parsed.matchedTaskItemId);
                if (parsed.matchedAssetId) setEntryAssetId(parsed.matchedAssetId);
                if (parsed.publishedAt) setEntryPublishedAt(parsed.publishedAt);
                if (parsed.title) setEntryTitle(parsed.title);
                if (parsed.productName) setEntryProduct(parsed.productName);
                if (parsed.coverUrl) setEntryCoverUrl(parsed.coverUrl);
                if (parsed.views != null) setEntryViews(toInputStr(parsed.views));
                if (parsed.likes != null) setEntryLikes(toInputStr(parsed.likes));
                if (parsed.comments != null) setEntryComments(toInputStr(parsed.comments));
                if (parsed.favorites != null) setEntryFavorites(toInputStr(parsed.favorites));
                if (parsed.shares != null) setEntryShares(toInputStr(parsed.shares));

                const filledFields: string[] = [];
                if (parsed.title) filledFields.push("标题");
                if (parsed.productName) filledFields.push("关联商品");
                if (parsed.views != null) filledFields.push("播放量");
                if (parsed.likes != null) filledFields.push("点赞量");
                if (parsed.comments != null) filledFields.push("评论量");
                if (parsed.favorites != null) filledFields.push("收藏量");
                if (parsed.shares != null) filledFields.push("分享量");

                let gotViews = parsed.views != null;
                let gotTitle = Boolean(parsed.title);
                let creatorSynced = false;

                // 若公开页未返回播放量（例如抖音/小红书）或未拿到标题，且浏览器助手已连接，自动从本人创作者后台静默补采
                if (extensionSnapshot.state === "connected" && (!gotViews || !gotTitle)) {
                    setRecognizeStatus({
                        tone: "warn",
                        text: "公开页已识别部分信息，正在通过浏览器助手静默读取创作者后台播放量与互动数据…",
                    });
                    const extRes = await collectCreatorMetricsWithExtension(nextPlat, {
                        publishedUrl: parsed.publishedUrl || target,
                        title: parsed.title || opts?.hintTitle || entryTitle,
                        openTempTab: true,
                    });
                    if (recognizeSeqRef.current !== seq) return;
                    if (extRes?.ok) {
                        creatorSynced = true;
                        setEntrySourceType("creator_assist");
                        if (extRes.externalPostId) setEntryExternalPostId(extRes.externalPostId);
                        if (extRes.publishedUrl) {
                            setEntryUrl(extRes.publishedUrl);
                            lastRecognizedUrlRef.current = extRes.publishedUrl;
                        }
                        if (extRes.title && !gotTitle) {
                            setEntryTitle(extRes.title);
                            gotTitle = true;
                            filledFields.push("标题");
                        }
                        if (extRes.productName && !parsed.productName) {
                            setEntryProduct(extRes.productName);
                            filledFields.push("关联商品");
                        }
                        if (extRes.coverUrl && !parsed.coverUrl) {
                            setEntryCoverUrl(extRes.coverUrl);
                        }
                        if (extRes.views != null) {
                            setEntryViews(toInputStr(extRes.views));
                            gotViews = true;
                            if (!filledFields.includes("播放量")) filledFields.push("播放量");
                        }
                        if (extRes.likes != null) {
                            setEntryLikes(toInputStr(extRes.likes));
                            if (!filledFields.includes("点赞量")) filledFields.push("点赞量");
                        }
                        if (extRes.comments != null) {
                            setEntryComments(toInputStr(extRes.comments));
                            if (!filledFields.includes("评论量")) filledFields.push("评论量");
                        }
                        if (extRes.favorites != null) {
                            setEntryFavorites(toInputStr(extRes.favorites));
                            if (!filledFields.includes("收藏量")) filledFields.push("收藏量");
                        }
                        if (extRes.shares != null) {
                            setEntryShares(toInputStr(extRes.shares));
                            if (!filledFields.includes("分享量")) filledFields.push("分享量");
                        }
                    }
                }

                if (creatorSynced || (parsed.recognized && gotViews)) {
                    setRecognizeStatus({
                        tone: "ok",
                        text: `已自动识别：${filledFields.join("、") || "基础信息"}${creatorSynced ? "（已通过浏览器助手同步后台真实数据）" : ""}。请核对后点击保存。`,
                    });
                } else if (filledFields.length > 0) {
                    const missingNote = !gotViews ? "；播放量暂未从公开页获取，可保持留空或连接浏览器助手补采" : "";
                    setRecognizeStatus({
                        tone: "warn",
                        text: `已自动识别：${filledFields.join("、")}${missingNote}。`,
                    });
                } else {
                    setRecognizeStatus({
                        tone: "warn",
                        text: parsed.notice || "已识别平台，暂未读取到作品详情，请确认链接公开可见或连接浏览器助手补采。",
                    });
                }
            } catch (err) {
                if (recognizeSeqRef.current !== seq) return;
                setRecognizeStatus({
                    tone: "err",
                    text: err instanceof Error ? err.message : "自动识别作品链接失败，请手动填写或稍后重试。",
                });
            } finally {
                if (recognizeSeqRef.current === seq) {
                    setRecognizingLink(false);
                }
            }
        },
        [entryPlatform, entryTitle, entryUrl, extensionSnapshot.state],
    );

    const scheduleAutoRecognize = useCallback(
        (raw: string) => {
            if (recognizeTimerRef.current != null) {
                window.clearTimeout(recognizeTimerRef.current);
                recognizeTimerRef.current = null;
            }
            const detected = detectPlatformFromWorkUrl(raw);
            if (detected) setEntryPlatform(detected);
            if (!looksLikeRecognizableWorkLink(raw)) return;
            recognizeTimerRef.current = window.setTimeout(() => {
                void handleAutoRecognizeLink(raw);
            }, 500);
        },
        [handleAutoRecognizeLink],
    );

    useEffect(() => {
        return () => {
            if (recognizeTimerRef.current != null) {
                window.clearTimeout(recognizeTimerRef.current);
            }
        };
    }, []);

    const handleSaveManualEntry = async () => {
        if (!entryTitle.trim() && !entryUrl.trim()) {
            setRecognizeStatus({ tone: "err", text: "请至少填写作品链接或视频标题后再保存。" });
            return;
        }
        setSavingMetrics(true);
        setBanner(null);
        try {
            const record: RecordMarketingMetricInput = {
                taskItemId: entryTaskItemId || undefined,
                assetId: entryAssetId || undefined,
                externalPostId: entryExternalPostId || undefined,
                platform: entryPlatform,
                assetTitle: entryTitle.trim() || undefined,
                productName: entryProduct.trim() || undefined,
                coverUrl: entryCoverUrl.trim() || undefined,
                publishedUrl: entryUrl.trim() || undefined,
                publishedAt: entryPublishedAt,
                sourceType: entrySourceType,
                views: parseOptionalInt(entryViews),
                likes: parseOptionalInt(entryLikes),
                comments: parseOptionalInt(entryComments),
                favorites: parseOptionalInt(entryFavorites),
                shares: parseOptionalInt(entryShares),
                followerDelta: parseOptionalInt(entryFollowers),
            };
            await recordMarketingMetricsBatch([record]);
            closeEntryModal();
            setBanner({ tone: "ok", text: "已保存真实作品运营数据（未填写指标保持 NULL 空值，不伪装为 0）。" });
            await loadAnalytics();
        } catch (err) {
            setBanner({ tone: "err", text: err instanceof Error ? err.message : "保存运营数据失败" });
        } finally {
            setSavingMetrics(false);
        }
    };

    const handleOpenRecordForRefresh = (rec: PublishMetricRecord) => {
        resetEntryForm();
        setEntryTaskItemId(rec.taskItemId || "");
        setEntryAssetId(rec.assetId || "");
        setEntryExternalPostId(rec.externalPostId || "");
        setEntryPlatform(rec.platform || "douyin");
        setEntryTitle(rec.assetTitle || "");
        setEntryProduct(rec.productName || "");
        setEntryUrl(rec.publishedUrl || "");
        setEntryPublishedAt(rec.publishedAt);
        setEntryViews(toInputStr(rec.views));
        setEntryLikes(toInputStr(rec.likes));
        setEntryComments(toInputStr(rec.comments));
        setEntryFavorites(toInputStr(rec.favorites));
        setEntryShares(toInputStr(rec.shares));
        setEntryFollowers(toInputStr(rec.followerDelta));
        setEntryOpen(true);
        if (rec.publishedUrl) {
            void handleAutoRecognizeLink(rec.publishedUrl, {
                force: true,
                hintPlatform: rec.platform,
                hintTitle: rec.assetTitle,
            });
        }
    };

    const handleDeleteRecord = async (rec: PublishMetricRecord) => {
        setDeletingMetricId(rec.id);
        setBanner(null);
        try {
            await deleteMarketingMetric(rec.id);
            setBanner({ tone: "ok", text: `已删除作品「${rec.assetTitle || "已登记作品"}」的运营数据记录。` });
            await loadAnalytics();
        } catch (err) {
            setBanner({ tone: "err", text: err instanceof Error ? err.message : "删除运营数据记录失败" });
        } finally {
            setDeletingMetricId("");
        }
    };

    const handleImportCSV = async (file: File) => {
        setSavingMetrics(true);
        setBanner(null);
        try {
            const text = await file.text();
            const lines = text
                .split(/\r?\n/)
                .map((l) => l.trim())
                .filter(Boolean);
            if (lines.length < 2) {
                throw new Error("CSV 文件至少需要表头行与 1 行数据");
            }
            const headers = parseCsvLine(lines[0]).map((h) => h.toLowerCase());
            const findCol = (keywords: string[]) => headers.findIndex((h) => keywords.some((kw) => h.includes(kw)));

            const colPlatform = findCol(["platform", "平台"]);
            const colTitle = findCol(["title", "标题", "作品"]);
            const colProduct = findCol(["product", "商品"]);
            const colUrl = findCol(["url", "链接"]);
            const colDate = findCol(["date", "日期", "时间"]);
            const colViews = findCol(["view", "play", "播放", "阅读", "展现"]);
            const colLikes = findCol(["like", "点赞", "赞"]);
            const colComments = findCol(["comment", "评论"]);
            const colFavs = findCol(["fav", "collect", "收藏"]);
            const colShares = findCol(["share", "分享", "转发"]);
            const colFans = findCol(["fan", "follow", "涨粉", "粉丝"]);

            const batch: RecordMarketingMetricInput[] = [];
            for (let i = 1; i < lines.length; i += 1) {
                const cols = parseCsvLine(lines[i]);
                const rawPlat = (colPlatform >= 0 ? cols[colPlatform] : "") || platformFilter || "douyin";
                const platMap: Record<string, string> = {
                    抖音: "douyin",
                    小红书: "xiaohongshu",
                    快手: "kuaishou",
                    视频号: "wechat_channels",
                    微信视频号: "wechat_channels",
                    b站: "bilibili",
                    哔哩哔哩: "bilibili",
                };
                const normPlat = platMap[rawPlat.toLowerCase()] || platMap[rawPlat] || rawPlat.toLowerCase();
                batch.push({
                    platform: normPlat,
                    assetTitle: colTitle >= 0 ? cols[colTitle] : `导入作品 #${i}`,
                    productName: colProduct >= 0 ? cols[colProduct] : undefined,
                    publishedUrl: colUrl >= 0 ? cols[colUrl] : undefined,
                    metricDate: colDate >= 0 ? cols[colDate]?.slice(0, 10) : undefined,
                    sourceType: "report_import",
                    views: colViews >= 0 ? parseOptionalInt(cols[colViews]) : null,
                    likes: colLikes >= 0 ? parseOptionalInt(cols[colLikes]) : null,
                    comments: colComments >= 0 ? parseOptionalInt(cols[colComments]) : null,
                    favorites: colFavs >= 0 ? parseOptionalInt(cols[colFavs]) : null,
                    shares: colShares >= 0 ? parseOptionalInt(cols[colShares]) : null,
                    followerDelta: colFans >= 0 ? parseOptionalInt(cols[colFans]) : null,
                });
            }
            const res = await recordMarketingMetricsBatch(batch);
            setBanner({ tone: "ok", text: `成功从运营报表导入 ${res.saved} 条真实作品数据。` });
            await loadAnalytics();
        } catch (err) {
            setBanner({ tone: "err", text: err instanceof Error ? err.message : "解析 CSV 运营报表失败" });
        } finally {
            setSavingMetrics(false);
        }
    };

    const handleExtensionSyncPublished = async (item: PublishTaskItemView) => {
        setSavingMetrics(true);
        setBanner(null);
        try {
            const collected = await collectCreatorMetricsWithExtension(item.platform, item.publishedUrl);
            if (!collected || !collected.ok) {
                setBanner({
                    tone: "err",
                    text: collected?.reason || "未从当前浏览器创作者后台读取到可见作品数据，请确保已登录该平台作品管理页或使用报表导入。",
                });
                return;
            }
            await recordMarketingMetricsBatch([
                {
                    taskItemId: item.id,
                    platform: item.platform,
                    assetId: item.assetId,
                    assetTitle: item.assetTitle,
                    publishedUrl: item.publishedUrl,
                    sourceType: "creator_assist",
                    views: collected.views ?? null,
                    likes: collected.likes ?? null,
                    comments: collected.comments ?? null,
                    favorites: collected.favorites ?? null,
                    shares: collected.shares ?? null,
                    followerDelta: null,
                },
            ]);
            setBanner({ tone: "ok", text: `已通过浏览器助手同步 ${item.platformName}「${item.assetTitle}」创作者后台数据。` });
            await loadAnalytics();
        } catch (err) {
            setBanner({ tone: "err", text: err instanceof Error ? err.message : "同步作品数据失败" });
        } finally {
            setSavingMetrics(false);
        }
    };

    const handleRunAIReview = async (action: MarketingAIReviewAction) => {
        setAiBusy(action);
        setBanner(null);
        try {
            const res = await generateMarketingAIReview({
                action,
                rangeDays: numericRange,
                startDate: numericRange === 0 ? startDate || undefined : undefined,
                endDate: numericRange === 0 ? endDate || undefined : undefined,
                platform: platformFilter || undefined,
            });
            setAiReview(res);
        } catch (err) {
            setBanner({ tone: "err", text: err instanceof Error ? err.message : "AI 运营复盘生成失败" });
        } finally {
            setAiBusy(null);
        }
    };

    const activeDimensions: MarketingDimensionSummary[] = !overview
        ? []
        : dimensionTab === "platform"
          ? overview.byPlatform
          : dimensionTab === "video"
            ? overview.byVideo
            : dimensionTab === "product"
              ? overview.byProduct
              : dimensionTab === "source"
                ? overview.byCreationSource
                : overview.byPublishTime;

    const maxDimViews = useMemo(
        () => Math.max(1, ...activeDimensions.map((d) => d.totalViews || 0)),
        [activeDimensions],
    );

    const totalInteractions = useMemo(() => {
        if (!overview) return null;
        const vals = [overview.totalLikes, overview.totalComments, overview.totalFavorites, overview.totalShares];
        if (vals.every((v) => v == null)) return null;
        return vals.reduce<number>((sum, v) => sum + (v || 0), 0);
    }, [overview]);

    const interactionRateText = useMemo(() => {
        if (!overview?.totalViews || totalInteractions == null) return "赞 + 评 + 藏 + 转";
        return `互动率 ${((totalInteractions / overview.totalViews) * 100).toFixed(1)}%`;
    }, [overview?.totalViews, totalInteractions]);

    const topPlatformSummary = useMemo(() => {
        const list = [...(overview?.byPlatform || [])]
            .filter((p) => (p.totalViews || 0) > 0)
            .sort((a, b) => (b.totalViews || 0) - (a.totalViews || 0));
        if (!list.length) return null;
        const top = list[0];
        const share = overview?.totalViews ? Math.round(((top.totalViews || 0) / overview.totalViews) * 100) : 0;
        return { label: top.label, views: top.totalViews || 0, share };
    }, [overview]);

    const sampleCount = useMemo(
        () => overview?.totalRecords ?? (overview?.byPlatform || []).reduce((s, r) => s + (r.recordCount || 0), 0),
        [overview],
    );

    const viewsSampleCount = useMemo(() => {
        const rows = overview?.records || [];
        if (!rows.length) return 0;
        const latest = new Map<string, PublishMetricRecord>();
        for (const r of rows) {
            const key =
                r.taskItemId ||
                `${r.platform}|${r.externalPostId || normalizeUrlDedupKey(r.publishedUrl) || (r.assetTitle || "").trim() || r.id}`;
            const prev = latest.get(key);
            if (!prev || r.metricDate > prev.metricDate || (r.metricDate === prev.metricDate && r.collectedAt > prev.collectedAt)) {
                latest.set(key, r);
            }
        }
        return [...latest.values()].filter((r) => r.views != null).length;
    }, [overview?.records]);

    const filterPlatformOptions: MarketingDropdownOption[] = useMemo(
        () => [
            { value: "", label: "全部平台", textLabel: "全部平台" },
            ...platforms.map((p) => ({
                value: p.id,
                label: p.name,
                textLabel: p.name,
                icon: <PlatformBadgeIcon platform={p.id} size={17} />,
            })),
        ],
        [platforms],
    );

    const entryPlatformOptions: MarketingDropdownOption[] = useMemo(
        () =>
            (platforms.length
                ? platforms
                : [
                      { id: "douyin", name: "抖音" },
                      { id: "xiaohongshu", name: "小红书" },
                      { id: "bilibili", name: "哔哩哔哩" },
                      { id: "wechat_channels", name: "微信视频号" },
                      { id: "kuaishou", name: "快手" },
                      { id: "youtube", name: "YouTube" },
                      { id: "x", name: "X" },
                  ]
            ).map((p) => ({
                value: p.id,
                label: p.name,
                textLabel: p.name,
                icon: <PlatformBadgeIcon platform={p.id} size={17} />,
            })),
        [platforms],
    );

    const taskRecordOptions: MarketingDropdownOption[] = useMemo(
        () => [
            { value: "", label: "不关联特定任务（独立录入）", textLabel: "不关联特定任务（独立录入）" },
            ...publishedItems.map((it) => ({
                value: it.id,
                label: `${it.platformName} · ${it.assetTitle}`,
                textLabel: `${it.platformName} · ${it.assetTitle}`,
                icon: <PlatformBadgeIcon platform={it.platform} size={17} />,
            })),
        ],
        [publishedItems],
    );

    return (
        <div className="flex flex-col gap-5">
            {/* 麦田 v7 流量页标题栏 × 电商模式弹簧胶囊与浮层下拉框 */}
            <div className="mkt-page-head">
                <div>
                    <h1 className="mkt-page-h1">流量</h1>
                    <p className="mkt-page-lead">
                        每一期在每个平台的播放、互动与商品表现。支持助手辅助读取、平台 CSV 报表导入与 AI 复盘。
                    </p>
                </div>

                <div className="flex flex-wrap items-center gap-2">
                    <MarketingPillTabs
                        id="mkt-traffic-range"
                        size="sm"
                        ariaLabel="流量统计时间范围"
                        value={rangeDays}
                        onChange={(next) => {
                            setRangeDays(next);
                            if (next === "0" && (!startDate || !endDate)) {
                                const now = new Date();
                                const start = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 6);
                                if (!startDate) setStartDate(formatLocalYMD(start));
                                if (!endDate) setEndDate(formatLocalYMD(now));
                            }
                        }}
                        items={[
                            { key: "7", label: "近 7 天" },
                            { key: "30", label: "近 30 天" },
                            { key: "0", label: "自定义" },
                        ]}
                    />

                    {numericRange === 0 ? (
                        <div className="flex items-center gap-1.5">
                            <input
                                type="date"
                                className="mkt-input"
                                style={{ height: 32, padding: "0 10px", fontSize: 12 }}
                                value={startDate}
                                onChange={(e) => setStartDate(e.target.value)}
                            />
                            <input
                                type="date"
                                className="mkt-input"
                                style={{ height: 32, padding: "0 10px", fontSize: 12 }}
                                value={endDate}
                                onChange={(e) => setEndDate(e.target.value)}
                            />
                        </div>
                    ) : null}

                    <MarketingDropdown
                        compact
                        tone={platformFilter ? "accent" : "default"}
                        prefixIcon={<Filter className="size-3.5" />}
                        value={platformFilter}
                        options={filterPlatformOptions}
                        onChange={setPlatformFilter}
                        ariaLabel="按平台筛选流量"
                    />

                    <MarketingPillButton variant="subtle" size="sm" onClick={() => csvInputRef.current?.click()}>
                        <FileUp className="size-3.5" />
                        导入 CSV
                    </MarketingPillButton>

                    <MarketingPillButton
                        variant="accent"
                        size="sm"
                        onClick={() => {
                            resetEntryForm();
                            setEntryOpen(true);
                        }}
                    >
                        <Plus className="size-3.5" />
                        登记作品数据
                    </MarketingPillButton>

                    <MarketingPillButton
                        variant="subtle"
                        size="sm"
                        disabled={loading}
                        onClick={() => void loadAnalytics()}
                        aria-label="刷新流量数据"
                    >
                        <RefreshCw className={`size-3.5 ${loading ? "animate-spin" : ""}`} />
                    </MarketingPillButton>
                </div>
            </div>

            <input
                ref={csvInputRef}
                type="file"
                accept=".csv,text/csv"
                hidden
                onChange={(e) => {
                    const file = e.target.files?.[0];
                    e.target.value = "";
                    if (file) void handleImportCSV(file);
                }}
            />

            {banner ? (
                <div
                    className="mkt-subcard text-xs"
                    style={{
                        borderColor: banner.tone === "ok" ? "var(--mkt-accent)" : "color-mix(in srgb, var(--mb-crit) 42%, transparent)",
                        color: banner.tone === "ok" ? "var(--mkt-accent-text)" : "var(--mb-crit)",
                    }}
                >
                    {banner.text}
                </div>
            ) : null}

            {!overview?.hasRealData ? (
                <div className="mkt-panel flex flex-col items-center justify-center gap-3.5 py-14 text-center">
                    <div className="grid size-12 place-items-center rounded-2xl bg-[var(--mkt-accent-soft)] text-[var(--mkt-accent-text)]">
                        <BarChart3 className="size-6" />
                    </div>
                    <div>
                        <strong className="block text-base">还没采到该时间段的真实流量数据</strong>
                        <p className="mx-auto mt-1.5 max-w-xl text-xs leading-relaxed text-[var(--mkt-muted)]">
                            {overview?.emptyStateGuide ||
                                "不展示任何虚拟演示数据。您可通过已连接浏览器助手读取创作者后台、导入各平台导出的 CSV 运营报表，或手动登记真实作品数据。"}
                        </p>
                    </div>
                    <div className="mt-1 flex flex-wrap items-center justify-center gap-2.5">
                        <MarketingPillButton
                            variant="primary"
                            size="sm"
                            onClick={() => {
                                resetEntryForm();
                                setEntryOpen(true);
                            }}
                        >
                            <Plus className="size-4" />
                            登记首条真实作品数据
                        </MarketingPillButton>
                        <MarketingPillButton variant="subtle" size="sm" onClick={() => csvInputRef.current?.click()}>
                            <FileUp className="size-4" />
                            导入平台 CSV 报表
                        </MarketingPillButton>
                    </div>

                    {publishedItems.length > 0 && extensionSnapshot.state === "connected" ? (
                        <div className="mt-4 w-full max-w-xl rounded-2xl border border-[var(--mkt-border)] bg-[var(--mkt-panel-2)] p-3.5 text-left text-xs">
                            <strong className="block text-[var(--mkt-text)]">已确认发布作品（一键由浏览器助手读取后台播放与互动）：</strong>
                            <div className="mt-2.5 flex flex-col gap-2">
                                {publishedItems.slice(0, 4).map((it) => (
                                    <div key={it.id} className="flex items-center justify-between gap-2">
                                        <span className="inline-flex min-w-0 items-center gap-2 truncate text-[var(--mkt-text-2)]">
                                            <PlatformBadgeIcon platform={it.platform} size={18} />
                                            <span className="truncate">
                                                {it.platformName} · {it.assetTitle}
                                            </span>
                                        </span>
                                        <MarketingPillButton
                                            variant="accent"
                                            size="sm"
                                            disabled={savingMetrics}
                                            onClick={() => void handleExtensionSyncPublished(it)}
                                        >
                                            采集该条流量
                                        </MarketingPillButton>
                                    </div>
                                ))}
                            </div>
                        </div>
                    ) : null}
                </div>
            ) : (
                <>
                    {/* 麦田 traffic.jpg 同款 4 大指标磁贴 */}
                    <div className="mkt-g4">
                        <div className="mkt-tile">
                            <div className="mkt-tile-lab">累计播放</div>
                            <div className="mkt-tile-val">{formatMetricValue(overview.totalViews)}</div>
                            <div className="mkt-tile-sub">{sampleCount > 0 ? `${sampleCount} 条已记录作品合计` : "跨平台真实汇总"}</div>
                        </div>

                        <div className="mkt-tile">
                            <div className="mkt-tile-lab">累计互动</div>
                            <div className="mkt-tile-val">{formatMetricValue(totalInteractions)}</div>
                            <div className="mkt-tile-sub">{interactionRateText}</div>
                        </div>

                        <div className="mkt-tile">
                            <div className="mkt-tile-lab">平均单条播放</div>
                            <div className="mkt-tile-val">
                                {overview.totalViews != null && viewsSampleCount > 0
                                    ? formatMetricValue(Math.round(overview.totalViews / viewsSampleCount))
                                    : "--"}
                            </div>
                            <div className="mkt-tile-sub">
                                点赞 {formatMetricValue(overview.totalLikes)} · 收藏 {formatMetricValue(overview.totalFavorites)}
                            </div>
                        </div>

                        <div className="mkt-tile">
                            <div className="mkt-tile-lab">播放最多的平台</div>
                            <div className="mkt-tile-val">{topPlatformSummary ? topPlatformSummary.label : "--"}</div>
                            <div className="mkt-tile-sub">
                                {topPlatformSummary
                                    ? `${formatMetricValue(topPlatformSummary.views)}，占 ${topPlatformSummary.share}%`
                                    : `涨粉变化 ${formatMetricValue(overview.totalFollowerDelta)}`}
                            </div>
                        </div>
                    </div>

                    {/* 麦田同款每期 / 平台明细矩阵（带电商绿内嵌占比细条 .mkt-cellbar） */}
                    <div className="mkt-sec-bar">
                        <h2>表现明细矩阵</h2>
                        <span className="mkt-sec-note">格子里是真实采集数，绿色细条是当前维度的播放占比</span>
                    </div>

                    <div className="mkt-panel flex flex-col gap-4">
                        <div className="flex flex-wrap items-center justify-between gap-2">
                            <MarketingPillTabs
                                id="mkt-traffic-dim"
                                size="sm"
                                tone="accent"
                                ariaLabel="流量对比维度切换"
                                value={dimensionTab}
                                onChange={setDimensionTab}
                                items={[
                                    { key: "platform", label: "不同平台" },
                                    { key: "video", label: "不同视频" },
                                    { key: "product", label: "不同商品" },
                                    { key: "source", label: "创作方式" },
                                    { key: "time", label: "发布时段" },
                                ]}
                            />
                        </div>

                        <div className="mkt-table-wrap">
                            <table className="mkt-table">
                                <thead>
                                    <tr>
                                        <th>维度项</th>
                                        <th className="is-num">作品样本</th>
                                        <th className="is-num">播放</th>
                                        <th className="is-num">赞</th>
                                        <th className="is-num">评论</th>
                                        <th className="is-num">收藏</th>
                                        <th className="is-num">转发</th>
                                        <th className="is-num">互动率</th>
                                        <th className="is-num">涨粉</th>
                                    </tr>
                                </thead>
                                <tbody>
                                    {activeDimensions.map((row) => {
                                        const views = row.totalViews || 0;
                                        const inter =
                                            (row.totalLikes || 0) +
                                            (row.totalComments || 0) +
                                            (row.totalFavorites || 0) +
                                            (row.totalShares || 0);
                                        const rate =
                                            row.totalViews && row.totalViews > 0
                                                ? `${((inter / row.totalViews) * 100).toFixed(1)}%`
                                                : "–";
                                        const barPct = views > 0 ? Math.max(3, Math.round((views / maxDimViews) * 100)) : 0;
                                        return (
                                            <tr key={row.key}>
                                                <td>
                                                    <div className="inline-flex items-center gap-2.5 font-semibold">
                                                        {dimensionTab === "platform" ? (
                                                            <PlatformBadgeIcon platform={row.key} size={22} />
                                                        ) : null}
                                                        <span>{row.label}</span>
                                                    </div>
                                                </td>
                                                <td className="is-num text-[var(--mkt-muted)]">{row.recordCount}</td>
                                                <td className="is-num">
                                                    <b>{formatMetricValue(row.totalViews)}</b>
                                                    <span className="mkt-cellbar">
                                                        <i style={{ width: `${barPct}%` }} />
                                                    </span>
                                                </td>
                                                <td className="is-num">{formatMetricValue(row.totalLikes)}</td>
                                                <td className="is-num">{formatMetricValue(row.totalComments)}</td>
                                                <td className="is-num">{formatMetricValue(row.totalFavorites)}</td>
                                                <td className="is-num">{formatMetricValue(row.totalShares)}</td>
                                                <td className="is-num">{rate}</td>
                                                <td className="is-num">{formatMetricValue(row.followerDelta)}</td>
                                            </tr>
                                        );
                                    })}
                                </tbody>
                            </table>
                        </div>
                    </div>

                    {/* 已登记作品数据明细（支持一键重新识别更新与删除） */}
                    {overview.records?.length > 0 ? (
                        <>
                            <div className="mkt-sec-bar">
                                <h2>已登记作品数据明细</h2>
                                <span className="mkt-sec-note">可点击「重新识别」自动拉取最新数据，或清理误登记记录</span>
                            </div>
                            <div className="mkt-panel">
                                <div className="mkt-table-wrap">
                                    <table className="mkt-table">
                                        <thead>
                                            <tr>
                                                <th>作品 / 商品</th>
                                                <th>平台</th>
                                                <th>统计日期</th>
                                                <th className="is-num">播放</th>
                                                <th className="is-num">赞</th>
                                                <th className="is-num">评论</th>
                                                <th className="is-num">收藏</th>
                                                <th className="is-num">分享</th>
                                                <th className="is-num">操作</th>
                                            </tr>
                                        </thead>
                                        <tbody>
                                            {overview.records.slice(0, 50).map((rec) => (
                                                <tr key={rec.id}>
                                                    <td>
                                                        <div className="max-w-[260px]">
                                                            <div className="truncate font-semibold" title={rec.assetTitle}>
                                                                {rec.assetTitle || "已登记作品"}
                                                            </div>
                                                            {rec.productName ? (
                                                                <div className="truncate text-[11px] text-[var(--mkt-muted)]">
                                                                    商品：{rec.productName}
                                                                </div>
                                                            ) : null}
                                                        </div>
                                                    </td>
                                                    <td>
                                                        <span className="inline-flex items-center gap-2">
                                                            <PlatformBadgeIcon platform={rec.platform} size={20} />
                                                            <span>
                                                                {platforms.find((p) => p.id === rec.platform)?.name || rec.platform}
                                                            </span>
                                                        </span>
                                                    </td>
                                                    <td className="text-xs text-[var(--mkt-muted)]">{rec.metricDate}</td>
                                                    <td className="is-num">{formatMetricValue(rec.views)}</td>
                                                    <td className="is-num">{formatMetricValue(rec.likes)}</td>
                                                    <td className="is-num">{formatMetricValue(rec.comments)}</td>
                                                    <td className="is-num">{formatMetricValue(rec.favorites)}</td>
                                                    <td className="is-num">{formatMetricValue(rec.shares)}</td>
                                                    <td className="is-num">
                                                        <div className="inline-flex items-center gap-1.5">
                                                            <MarketingPillButton
                                                                variant="subtle"
                                                                size="sm"
                                                                onClick={() => handleOpenRecordForRefresh(rec)}
                                                            >
                                                                <Wand2 className="size-3" />
                                                                重新识别
                                                            </MarketingPillButton>
                                                            <MarketingPillButton
                                                                variant="ghost"
                                                                size="sm"
                                                                disabled={deletingMetricId === rec.id}
                                                                onClick={() => void handleDeleteRecord(rec)}
                                                            >
                                                                <Trash2 className="size-3.5" />
                                                                删除
                                                            </MarketingPillButton>
                                                        </div>
                                                    </td>
                                                </tr>
                                            ))}
                                        </tbody>
                                    </table>
                                </div>
                            </div>
                        </>
                    ) : null}

                    {/* 已发布作品清单（麦田 episode.jpg 风格：状态胶囊 + 打开 ↗ + 助手同步） */}
                    {publishedItems.length > 0 ? (
                        <>
                            <div className="mkt-sec-bar">
                                <h2>已发布账号作品</h2>
                                <span className="mkt-sec-note">支持直接打开线上链接或通过浏览器助手回采最新数据</span>
                            </div>
                            <div className="mkt-panel">
                                <div className="mkt-table-wrap">
                                    <table className="mkt-table">
                                        <thead>
                                            <tr>
                                                <th>作品</th>
                                                <th>平台</th>
                                                <th>状态</th>
                                                <th className="is-num">操作</th>
                                            </tr>
                                        </thead>
                                        <tbody>
                                            {publishedItems.slice(0, 12).map((it) => (
                                                <tr key={it.id}>
                                                    <td className="font-semibold">{it.assetTitle}</td>
                                                    <td>
                                                        <span className="inline-flex items-center gap-2">
                                                            <PlatformBadgeIcon platform={it.platform} size={20} />
                                                            <span>{it.platformName}</span>
                                                        </span>
                                                    </td>
                                                    <td>
                                                        <MarketingStatusChip tone="accent" label="已发布" />
                                                    </td>
                                                    <td className="is-num">
                                                        <div className="inline-flex items-center gap-2">
                                                            {extensionSnapshot.state === "connected" ? (
                                                                <MarketingPillButton
                                                                    variant="subtle"
                                                                    size="sm"
                                                                    disabled={savingMetrics}
                                                                    onClick={() => void handleExtensionSyncPublished(it)}
                                                                >
                                                                    采流量
                                                                </MarketingPillButton>
                                                            ) : null}
                                                            {it.publishedUrl ? (
                                                                <a
                                                                    href={it.publishedUrl}
                                                                    target="_blank"
                                                                    rel="noreferrer"
                                                                    className="inline-flex items-center gap-1 text-xs font-semibold text-[var(--mkt-accent-text)] hover:underline"
                                                                >
                                                                    打开
                                                                    <ExternalLink className="size-3" />
                                                                </a>
                                                            ) : null}
                                                        </div>
                                                    </td>
                                                </tr>
                                            ))}
                                        </tbody>
                                    </table>
                                </div>
                            </div>
                        </>
                    ) : null}
                </>
            )}

            {/* AI 运营复盘与下期电商策划助手 */}
            <div className="mkt-sec-bar">
                <h2>复盘与下期电商策划</h2>
                <span className="mkt-sec-note">仅依据已采集真实指标生成，可一键带入电商视频创作工作台</span>
            </div>

            <div className="mkt-panel flex flex-col gap-4">
                <div className="flex flex-wrap items-center justify-between gap-3">
                    <div className="flex items-center gap-2 text-xs text-[var(--mkt-text-2)]">
                        <Sparkles className="size-4 text-[var(--mkt-accent-strong)]" />
                        <span>选择分析方向，自动提炼跨平台流量差异并生成同商品下一期脚本简报：</span>
                    </div>
                    <div className="flex flex-wrap gap-2">
                        {(
                            [
                                { id: "performance_review", label: "分析本期表现" },
                                { id: "next_suggestions", label: "下一期内容建议" },
                                { id: "replan_from_top", label: "按高赞作品重策划" },
                                { id: "same_product_plan", label: "同商品新视频方案" },
                            ] as const
                        ).map((act) => (
                            <MarketingPillButton
                                key={act.id}
                                variant="accent"
                                size="sm"
                                loading={aiBusy === act.id}
                                disabled={!overview?.hasRealData || aiBusy !== null}
                                onClick={() => void handleRunAIReview(act.id)}
                            >
                                {aiBusy === act.id ? <MarketingAISpinner size={14} /> : <Sparkles className="size-3.5" />}
                                {aiBusy === act.id ? `${act.label} · ${reviewElapsed.label}` : act.label}
                            </MarketingPillButton>
                        ))}
                    </div>
                </div>

                <AnimatePresence>
                    {aiBusy !== null ? (
                        <MarketingAIGeneratingBanner
                            title="AI 正在分析已采集的跨平台真实播放与互动数据…"
                            elapsedSec={reviewElapsed.seconds}
                            elapsedLabel={reviewElapsed.label}
                            stages={[
                                { label: "聚合各平台已采集真实作品指标", thresholdSec: 0 },
                                { label: "对比跨平台流量与互动率差异", thresholdSec: 1.8 },
                                { label: "提炼优化建议与下一期电商视频简报", thresholdSec: 4.2 },
                            ]}
                        />
                    ) : null}
                </AnimatePresence>

                {aiReview ? (
                    <div className="mkt-subcard flex flex-col gap-3 text-xs">
                        <div className="flex items-center justify-between text-[var(--mkt-muted)]">
                            <span>基于 {aiReview.basedOnRecords} 条真实作品记录分析</span>
                            <span>模型：{aiReview.modelUsed}</span>
                        </div>
                        <p className="m-0 text-sm leading-relaxed text-[var(--mkt-text)]">{aiReview.summary}</p>
                        {aiReview.highlights?.length ? (
                            <div>
                                <strong className="text-[var(--mkt-text-2)]">核心数据亮点：</strong>
                                <ul className="mt-1 list-disc space-y-1 pl-4 text-[var(--mkt-text-2)]">
                                    {aiReview.highlights.map((h, i) => (
                                        <li key={i}>{h}</li>
                                    ))}
                                </ul>
                            </div>
                        ) : null}
                        {aiReview.recommendations?.length ? (
                            <div>
                                <strong className="text-[var(--mkt-text-2)]">下一步优化建议：</strong>
                                <ul className="mt-1 list-disc space-y-1 pl-4 text-[var(--mkt-text-2)]">
                                    {aiReview.recommendations.map((r, i) => (
                                        <li key={i}>{r}</li>
                                    ))}
                                </ul>
                            </div>
                        ) : null}
                        {aiReview.nextVideoBrief ? (
                            <div className="rounded-2xl border border-[var(--mkt-border)] bg-[var(--mkt-panel)] p-3.5">
                                <div className="flex flex-wrap items-center justify-between gap-2">
                                    <strong className="text-[var(--mkt-accent-text)]">下一期电商视频创作策划简报：</strong>
                                    <MarketingPillButton
                                        variant="primary"
                                        size="sm"
                                        onClick={() =>
                                            navigate(workspacePath("/shop/script"), {
                                                state: { prefillPrompt: aiReview.nextVideoBrief },
                                            })
                                        }
                                    >
                                        带入电商视频创作
                                        <ArrowUpRight className="size-3.5" />
                                    </MarketingPillButton>
                                </div>
                                <p className="mt-1.5 leading-relaxed text-[var(--mkt-text-2)]">{aiReview.nextVideoBrief}</p>
                            </div>
                        ) : null}
                    </div>
                ) : null}
            </div>

            {/* 登记真实作品数据弹窗（粘贴链接自动识别标题、商品与公开/后台数据） */}
            {entryOpen ? (
                <div className="mkt-modal-backdrop" role="dialog" aria-modal="true" aria-label="登记真实作品运营数据">
                    <div className="mkt-modal" style={{ maxWidth: 600 }}>
                        <div className="mkt-modal-head">
                            <h3>登记真实作品运营数据</h3>
                            <MarketingPillButton variant="ghost" size="sm" onClick={closeEntryModal}>
                                <X className="size-4" />
                            </MarketingPillButton>
                        </div>
                        <div className="mkt-modal-body flex flex-col gap-3.5 text-xs">
                            <p className="m-0 text-[var(--mkt-muted)]">
                                粘贴作品链接或分享文案后将自动识别平台、标题、关联商品与真实数据；未统计或平台不公开的指标请留空（系统将以 NULL 空值存储，不会记为 0）。
                            </p>

                            <div>
                                <label className="mb-1 block font-medium text-[var(--mkt-text-2)]">
                                    作品链接 / 分享文案（粘贴后自动识别）
                                </label>
                                <div className="flex items-center gap-2">
                                    <input
                                        type="text"
                                        className="mkt-input flex-1"
                                        value={entryUrl}
                                        onChange={(e) => {
                                            const val = e.target.value;
                                            setEntryUrl(val);
                                            setEntryExternalPostId("");
                                            scheduleAutoRecognize(val);
                                        }}
                                        onPaste={(e) => {
                                            const pasted = e.clipboardData?.getData("text");
                                            if (!pasted) return;
                                            const next = pasted.trim();
                                            if (looksLikeRecognizableWorkLink(next)) {
                                                if (recognizeTimerRef.current != null) {
                                                    window.clearTimeout(recognizeTimerRef.current);
                                                    recognizeTimerRef.current = null;
                                                }
                                                window.setTimeout(() => {
                                                    void handleAutoRecognizeLink(next, { force: true });
                                                }, 0);
                                            }
                                        }}
                                        placeholder="粘贴抖音/小红书/B站/快手作品链接或分享文案，自动识别数据…"
                                    />
                                    <MarketingPillButton
                                        variant="accent"
                                        size="sm"
                                        loading={recognizingLink}
                                        disabled={!entryUrl.trim() || recognizingLink}
                                        onClick={() => void handleAutoRecognizeLink(entryUrl, { force: true })}
                                    >
                                        {recognizingLink ? <MarketingAISpinner size={13} /> : <Wand2 className="size-3.5" />}
                                        {recognizingLink ? "识别中…" : "自动识别"}
                                    </MarketingPillButton>
                                </div>
                            </div>

                            {recognizeStatus ? (
                                <div className="mkt-parse-bar" data-tone={recognizeStatus.tone}>
                                    {recognizingLink ? (
                                        <MarketingAISpinner size={14} />
                                    ) : recognizeStatus.tone === "ok" ? (
                                        <CheckCircle2 className="size-4 shrink-0" />
                                    ) : (
                                        <Sparkles className="size-4 shrink-0" />
                                    )}
                                    <span>{recognizeStatus.text}</span>
                                </div>
                            ) : null}

                            {publishedItems.length > 0 ? (
                                <div>
                                    <label className="mb-1 block text-[var(--mkt-text-2)]">关联已发布任务记录（可选）</label>
                                    <MarketingDropdown
                                        fullWidth
                                        value={entryTaskItemId}
                                        options={taskRecordOptions}
                                        onChange={(id) => {
                                            setEntryTaskItemId(id);
                                            const found = publishedItems.find((p) => p.id === id);
                                            if (found) {
                                                setEntryPlatform(found.platform);
                                                setEntryAssetId(found.assetId || "");
                                                setEntryTitle(found.assetTitle);
                                                setEntryUrl(found.publishedUrl || "");
                                                if (found.publishedUrl) {
                                                    void handleAutoRecognizeLink(found.publishedUrl, {
                                                        force: true,
                                                        hintPlatform: found.platform,
                                                        hintTitle: found.assetTitle,
                                                    });
                                                }
                                            }
                                        }}
                                        ariaLabel="关联已发布任务记录"
                                    />
                                </div>
                            ) : null}

                            <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
                                <div>
                                    <label className="mb-1 block text-[var(--mkt-text-2)]">发布平台</label>
                                    <MarketingDropdown
                                        fullWidth
                                        value={entryPlatform}
                                        options={entryPlatformOptions}
                                        onChange={setEntryPlatform}
                                        ariaLabel="选择发布平台"
                                    />
                                </div>
                                <div>
                                    <label className="mb-1 block text-[var(--mkt-text-2)]">关联商品名称（选填）</label>
                                    <input
                                        type="text"
                                        className="mkt-input"
                                        value={entryProduct}
                                        onChange={(e) => setEntryProduct(e.target.value)}
                                        placeholder="自动识别或手动输入，如：桑蚕丝衬衫"
                                    />
                                </div>
                                <div className="sm:col-span-2">
                                    <label className="mb-1 block text-[var(--mkt-text-2)]">视频标题</label>
                                    <input
                                        type="text"
                                        className="mkt-input"
                                        value={entryTitle}
                                        onChange={(e) => setEntryTitle(e.target.value)}
                                        placeholder="填入作品链接后自动识别，也可手动修改"
                                    />
                                </div>
                            </div>

                            <div className="grid grid-cols-3 gap-2.5">
                                <div>
                                    <label className="mb-1 block text-[var(--mkt-text-2)]">播放量</label>
                                    <input
                                        type="number"
                                        min="0"
                                        className="mkt-input"
                                        placeholder="未采集留空"
                                        value={entryViews}
                                        onChange={(e) => setEntryViews(e.target.value)}
                                    />
                                </div>
                                <div>
                                    <label className="mb-1 block text-[var(--mkt-text-2)]">点赞量</label>
                                    <input
                                        type="number"
                                        min="0"
                                        className="mkt-input"
                                        placeholder="未采集留空"
                                        value={entryLikes}
                                        onChange={(e) => setEntryLikes(e.target.value)}
                                    />
                                </div>
                                <div>
                                    <label className="mb-1 block text-[var(--mkt-text-2)]">评论量</label>
                                    <input
                                        type="number"
                                        min="0"
                                        className="mkt-input"
                                        placeholder="未采集留空"
                                        value={entryComments}
                                        onChange={(e) => setEntryComments(e.target.value)}
                                    />
                                </div>
                                <div>
                                    <label className="mb-1 block text-[var(--mkt-text-2)]">收藏量</label>
                                    <input
                                        type="number"
                                        min="0"
                                        className="mkt-input"
                                        placeholder="未采集留空"
                                        value={entryFavorites}
                                        onChange={(e) => setEntryFavorites(e.target.value)}
                                    />
                                </div>
                                <div>
                                    <label className="mb-1 block text-[var(--mkt-text-2)]">分享量</label>
                                    <input
                                        type="number"
                                        min="0"
                                        className="mkt-input"
                                        placeholder="未采集留空"
                                        value={entryShares}
                                        onChange={(e) => setEntryShares(e.target.value)}
                                    />
                                </div>
                                <div>
                                    <label className="mb-1 block text-[var(--mkt-text-2)]">粉丝变化</label>
                                    <input
                                        type="number"
                                        className="mkt-input"
                                        placeholder="未采集留空"
                                        value={entryFollowers}
                                        onChange={(e) => setEntryFollowers(e.target.value)}
                                    />
                                </div>
                            </div>
                        </div>
                        <div className="mkt-modal-foot">
                            <MarketingPillButton variant="subtle" onClick={closeEntryModal}>
                                取消
                            </MarketingPillButton>
                            <MarketingPillButton
                                variant="primary"
                                size="sm"
                                disabled={savingMetrics || recognizingLink}
                                onClick={() => void handleSaveManualEntry()}
                            >
                                {savingMetrics ? "保存中…" : "保存真实数据"}
                            </MarketingPillButton>
                        </div>
                    </div>
                </div>
            ) : null}
        </div>
    );
}
