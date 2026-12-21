import { ScriptProgress } from "./script/script-progress";
import { EcommerceVideoResults } from "@/pages/ecommerce/video/video-results";
import { App } from "antd";
import { AnimatePresence, LayoutGroup, motion, useReducedMotion } from "motion/react";
import {
    ArrowUp,
    ArrowUpRight,
    Clapperboard,
    Expand,
    Heart,
    LoaderCircle,
    Play,
    Shrink,
    Sparkles,
} from "lucide-react";
import {
    useCallback,
    useEffect,
    useMemo,
    useRef,
    useState,
    type RefObject,
} from "react";
import { createPortal } from "react-dom";
import { useNavigate } from "react-router";

import { BrandLogoFrame } from "@/components/brand/brand-logo";
import { createCanvasNode } from "@/lib/canvas/canvas-project-domain";
import { getCanvasNodesBounds, viewportForBounds } from "@/lib/canvas/canvas-viewport";
import { useTryOn } from "@/pages/ecommerce/tryon/use-tryon";
import { useEcommerceVideo } from "@/pages/ecommerce/video/use-ecommerce-video";
import { useViralPlan } from "@/pages/ecommerce/video/use-viral-plan";
import {
    CANVAS_TEMPLATE_CATEGORIES,
    canvasTemplateCategoryLabel,
    canvasTemplateMediaUrl,
    listPublicCanvasTemplates,
    type CanvasTemplate,
} from "@/services/api/canvas-templates";
import {
    resourceFileUrl,
    resourceStorageKey,
    uploadResourceFile,
} from "@/services/api/resources";
import { flushCanvasStorePersistence, useCanvasStore } from "@/stores/canvas/use-canvas-store";
import { useAppearanceStore } from "@/stores/use-appearance-store";
import { useUserStore } from "@/stores/use-user-store";
import { CanvasNodeType } from "@/types/canvas";
import "@/pages/ecommerce/composer.css";
import "@/pages/ecommerce/output-gallery.css";
import "@/pages/ecommerce/video/ecommerce-video.css";
import "@/pages/ecommerce/video/viral-plan.css";

import { readShopCanvasProjects, saveShopCanvasProjects } from "./shop-canvas-projects";
import { ShopComposer } from "./shop-composer";
import { SHOP_MARKET, useShopDraftKey, useShopFunction, useShopScope } from "./shop-context";
import { addChatFiles, updateChatDraft } from "./shop-edits";
import { SHOP_IMAGE_FUNCTIONS } from "./shop-functions";
import { ShopHomeImageModal } from "./shop-home-image-modal";
import {
    HOME_IMAGE_CATEGORIES,
    HOME_IMAGE_SHOWCASE,
    HOME_VIDEO_CATEGORIES,
    HOME_VIDEO_SHOWCASE,
    resolveMatchingImageParams,
    showcaseAssetUrl,
    type HomeImageCategory,
    type HomeShowcaseImage,
    type HomeShowcaseVideo,
    type HomeVideoCategory,
} from "./shop-home-showcase-data";
import { ShopHomeVideoTheater } from "./shop-home-video-theater";
import { BRAIN_NAME } from "./script/script-brain";
import { ScriptComposer } from "./script/script-composer";
import { scriptFormat } from "./script-formats";
import { createSharedCard3DTiltHandlers } from "./use-card-3d-tilt";
import "./script/script.css";
import "./shop-home.css";
import "./shop-home-showcase.css";

type HomeMode = "image" | "video";
const MODE_KEY = "meiye.shop.home.mode";
const LIKES_KEY = "meiye.shop.home.likes";

const TOOLS = [
    { key: "chat", hint: "多图对话生成" },
    { key: "outfit", hint: "服装一键试穿" },
    { key: "background", hint: "替换图片场景" },
    { key: "upscale", hint: "提升分辨率" },
    { key: "cutout", hint: "导出透明 PNG" },
    { key: "repaint", hint: "读图后重新绘制" },
    { key: "inpaint", hint: "涂抹指定区域" },
    { key: "detail", hint: "生成商品详情页" },
];

const HERO_PHRASES: Record<HomeMode, ReadonlyArray<{ lead: string; accent: string }>> = {
    image: [
        { lead: "把创意做成", accent: "爆款" },
        { lead: "一键拍高级", accent: "商拍" },
        { lead: "商品图秒变", accent: "大片" },
        { lead: "让商品自带", accent: "质感" },
    ],
    video: [
        { lead: "把创意拍成", accent: "爆款" },
        { lead: "商品图直出", accent: "大片" },
        { lead: "带货视频秒", accent: "成片" },
        { lead: "让镜头替你", accent: "卖货" },
    ],
};

function readMode(): HomeMode {
    try {
        return window.localStorage.getItem(MODE_KEY) === "video" ? "video" : "image";
    } catch {
        return "image";
    }
}

function readLikes(): Set<string> {
    try {
        const raw = window.localStorage.getItem(LIKES_KEY);
        const parsed = raw ? (JSON.parse(raw) as unknown) : [];
        return new Set(Array.isArray(parsed) ? parsed.filter((v): v is string => typeof v === "string") : []);
    } catch {
        return new Set();
    }
}

function saveLikes(set: Set<string>) {
    try {
        window.localStorage.setItem(LIKES_KEY, JSON.stringify([...set]));
    } catch {
        /* 忽略本地存储异常 */
    }
}

function colsForMasonryWidth(width: number): number {
    if (width >= 1120) return 5;
    if (width >= 880) return 4;
    if (width >= 600) return 3;
    return 2;
}

function useMasonryCols() {
    const ref = useRef<HTMLDivElement>(null);
    const [cols, setCols] = useState<number>(() =>
        typeof window === "undefined" ? 4 : colsForMasonryWidth(Math.min(1180, window.innerWidth - 48)),
    );
    useEffect(() => {
        const el = ref.current;
        if (!el || typeof ResizeObserver === "undefined") return;
        const apply = (w: number) => {
            if (w > 0) setCols(colsForMasonryWidth(w));
        };
        apply(el.clientWidth);
        const ro = new ResizeObserver((entries) => {
            const w = entries[0]?.contentRect.width;
            if (w) apply(w);
        });
        ro.observe(el);
        return () => ro.disconnect();
    }, []);
    return { ref, cols };
}

/** 首页「视频」输入框：复用自由创作组件，草稿、任务与结果只属于首页。 */
function HomeVideoComposer({ textareaRef }: { textareaRef: RefObject<HTMLTextAreaElement | null> }) {
    const state = useEcommerceVideo({ draftNamespace: "home" });
    const p = useViralPlan(state, true);
    const format = scriptFormat("free");
    useEffect(() => {
        if (state.feature !== "viral") state.setFeature("viral");
    }, [state.feature, state.setFeature]);
    useEffect(() => {
        if (p.options.format === "" && p.options.scene === format.scene) return;
        p.patch({
            format: "",
            scene: format.scene,
            contentType: format.contentType,
            filmingMethod: format.filmingMethod,
            videoStyle: format.videoStyle,
        });
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [p.options.format, p.options.scene]);
    return (
        <>
            <ScriptComposer state={state} p={p} format={format} textareaRef={textareaRef} />
            {p.running ? <ScriptProgress p={p} /> : null}
            {p.error || p.project?.error ? <p role="alert">{p.error || p.project?.error}</p> : null}
            {state.projects.length ? <EcommerceVideoResults state={state} /> : null}
        </>
    );
}

/** 悬停左下角网站 Logo 徽章 */
function HoverBrandPill({ brand }: { brand: string }) {
    return (
        <span className="sh-hover-brand">
            <span className="sh-hover-brand-logo">
                <BrandLogoFrame
                    className="grid place-items-center"
                    logoClassName="size-3.5 object-contain"
                    fallback={<Sparkles className="size-3 text-lime-400" />}
                />
            </span>
            <span className="truncate">{brand}</span>
        </span>
    );
}

/** 平衡瀑布流图片画廊 */
function HomeImageMasonry({
    items,
    brand,
    likedIds,
    onOpen,
}: {
    items: HomeShowcaseImage[];
    brand: string;
    likedIds: ReadonlySet<string>;
    onOpen: (index: number) => void;
}) {
    const reduced = useReducedMotion();
    const { ref, cols } = useMasonryCols();
    const tilt = useMemo(() => createSharedCard3DTiltHandlers(6), []);

    const columns = useMemo(() => {
        const buckets: Array<{ entries: Array<{ item: HomeShowcaseImage; index: number }>; height: number }> =
            Array.from({ length: cols }, () => ({ entries: [], height: 0 }));
        items.forEach((item, index) => {
            let best = buckets[0];
            for (const b of buckets) {
                if (b.height < best.height) best = b;
            }
            best.entries.push({ item, index });
            best.height += item.width > 0 ? item.height / item.width : 1.25;
        });
        return buckets.map((b) => b.entries);
    }, [items, cols]);

    return (
        <div ref={ref} className="sh-masonry">
            {columns.map((col, colIdx) => (
                <div key={colIdx} className="sh-masonry-col">
                    {col.map(({ item, index }) => {
                        const liked = likedIds.has(item.id);
                        return (
                            <motion.button
                                key={item.id}
                                type="button"
                                className="sh-masonry-card"
                                data-tilt-max="6"
                                onClick={() => onOpen(index)}
                                initial={reduced ? false : { opacity: 0, y: 14 }}
                                whileInView={{ opacity: 1, y: 0 }}
                                viewport={{ once: true, margin: "60px" }}
                                transition={{ delay: Math.min((index % 10) * 0.03, 0.24), duration: 0.36 }}
                                {...tilt}
                            >
                                <span
                                    className="sh-masonry-media"
                                    style={{ aspectRatio: `${item.width} / ${item.height}` }}
                                >
                                    <img
                                        src={showcaseAssetUrl(item.imagePath)}
                                        alt={item.title}
                                        width={item.width}
                                        height={item.height}
                                        loading="lazy"
                                    />
                                    <span className="sh-masonry-shade" aria-hidden />
                                    <span className="sh-masonry-top">
                                        <span className="sh-masonry-chip">{item.aspectRatio} · {item.resolution}</span>
                                        <span className="sh-masonry-expand" aria-hidden>
                                            <ArrowUpRight className="size-3.5" />
                                        </span>
                                    </span>
                                    <span className="sh-masonry-bottom">
                                        <span className="sh-masonry-title">{item.title}</span>
                                        <span className="sh-masonry-foot-row">
                                            <HoverBrandPill brand={brand} />
                                            <span className="sh-hover-like">
                                                <Heart
                                                    className="size-3"
                                                    fill={liked ? "#fb7185" : "none"}
                                                    stroke={liked ? "#fb7185" : "currentColor"}
                                                />
                                                {item.likes + (liked ? 1 : 0)}
                                            </span>
                                        </span>
                                    </span>
                                </span>
                            </motion.button>
                        );
                    })}
                </div>
            ))}
        </div>
    );
}

/** 精选电商短剧 / 痛点 / 品牌大片视频卡片（悬停静音预览 + 左下角网站 Logo） */
function HomeVideoCard({
    video,
    index,
    brand,
    liked,
    tilt,
    onOpen,
}: {
    video: HomeShowcaseVideo;
    index: number;
    brand: string;
    liked: boolean;
    tilt: ReturnType<typeof createSharedCard3DTiltHandlers>;
    onOpen: () => void;
}) {
    const reduced = useReducedMotion();
    const previewRef = useRef<HTMLVideoElement>(null);
    const previewSrc = video.sources.find((s) => s.label === "720P")?.path || video.sources[0]?.path;
    const isLong = video.durationSec >= 120;

    return (
        <motion.button
            type="button"
            className="sh-video-card"
            data-tilt-max="6.5"
            onClick={onOpen}
            initial={reduced ? false : { opacity: 0, y: 14 }}
            whileInView={{ opacity: 1, y: 0 }}
            viewport={{ once: true, margin: "40px" }}
            transition={{ delay: Math.min((index % 8) * 0.04, 0.24), duration: 0.36 }}
            onPointerEnter={(e) => {
                tilt.onPointerEnter(e);
                void previewRef.current?.play().catch(() => undefined);
            }}
            onPointerMove={tilt.onPointerMove}
            onPointerLeave={(e) => {
                tilt.onPointerLeave(e);
                if (!previewRef.current) return;
                previewRef.current.pause();
                previewRef.current.currentTime = 0;
            }}
        >
            <span className="sh-video-thumb">
                <img src={showcaseAssetUrl(video.posterPath)} alt={video.title} loading="lazy" />
                {previewSrc ? (
                    <video
                        ref={previewRef}
                        src={showcaseAssetUrl(previewSrc)}
                        muted
                        loop
                        playsInline
                        preload="none"
                    />
                ) : null}
                <span className="sh-video-thumb-shade" aria-hidden />
                <span className="sh-video-cat-pill">
                    <i className="sh-video-cat-dot" aria-hidden />
                    {video.categoryLabel}
                </span>
                <span className={`sh-video-duration${isLong ? " is-long" : ""}`}>
                    {video.durationText}
                </span>
                <span className="sh-video-play-orb" aria-hidden>
                    <Play className="size-4 translate-x-[1px]" fill="currentColor" />
                </span>
                <span className="sh-video-hover-brand">
                    <HoverBrandPill brand={brand} />
                </span>
            </span>
            <span className="sh-video-info">
                <span className="sh-video-info-head">
                    <strong>{video.title}</strong>
                </span>
                <small>{video.description}</small>
                <span className="sh-video-info-meta">
                    <span>{video.date}</span>
                    <span>
                        <Heart
                            className="size-3"
                            fill={liked ? "#fb7185" : "none"}
                            stroke={liked ? "#fb7185" : "currentColor"}
                        />
                        {video.likes + (liked ? 1 : 0)}
                    </span>
                </span>
            </span>
        </motion.button>
    );
}

/** 画布案例卡片（保留原有画布模版功能） */
function CaseCard({ item, index, onOpen }: { item: CanvasTemplate; index: number; onOpen: () => void }) {
    const reduced = useReducedMotion();
    const video = useRef<HTMLVideoElement>(null);
    const cover = canvasTemplateMediaUrl(item.coverThumbUrl || item.coverUrl);
    return (
        <motion.button
            type="button"
            className="sh-case"
            onClick={onOpen}
            initial={reduced ? false : { opacity: 0, y: 12 }}
            whileInView={{ opacity: 1, y: 0 }}
            viewport={{ once: true, margin: "40px" }}
            transition={{ delay: (index % 10) * 0.03, duration: 0.35 }}
            whileTap={reduced ? undefined : { scale: 0.97 }}
            onMouseEnter={() => void video.current?.play().catch(() => undefined)}
            onMouseLeave={() => {
                if (!video.current) return;
                video.current.pause();
                video.current.currentTime = 0;
            }}
        >
            <span className="sh-case-media">
                {cover ? <img src={cover} alt="" loading="lazy" /> : null}
                {item.videoUrl ? (
                    <video ref={video} src={canvasTemplateMediaUrl(item.videoUrl)} muted loop playsInline preload="none" />
                ) : null}
                {item.videoUrl ? (
                    <i className="sh-case-play">
                        <Play className="size-3" />
                    </i>
                ) : null}
                <span className="sh-case-use">一键同款</span>
            </span>
            <span className="sh-case-meta">
                <strong className="truncate">{item.title}</strong>
                <small>
                    <Heart className="size-3" /> {item.likeCount}
                </small>
            </span>
        </motion.button>
    );
}

type FlyTokenState = {
    id: number;
    fromX: number;
    fromY: number;
    toX: number;
    toY: number;
    title: string;
    meta: string;
} | null;

type FlyThumbState = {
    id: number;
    src: string;
    fromX: number;
    fromY: number;
    fromW: number;
    fromH: number;
    toX: number;
    toY: number;
} | null;

type CanvasPortalState = {
    src: string;
    title: string;
} | null;

export default function ShopHome() {
    const navigate = useNavigate();
    const { message } = App.useApp();
    const reduced = useReducedMotion();
    const scope = useShopScope();
    const draftKey = useShopDraftKey();
    const brand = useAppearanceStore((state) => state.appearance.brandName) || "MeiyeAI";
    const features = useUserStore((state) => state.features);
    const { fn, mode: shopMode, chat, allowed, pick } = useShopFunction();
    const tryOn = useTryOn({ scope, fn, market: SHOP_MARKET });

    const [mode, setMode] = useState<HomeMode>(readMode);
    const [phraseIndex, setPhraseIndex] = useState(0);
    const [titleHovered, setTitleHovered] = useState(false);
    const [expanded, setExpanded] = useState(false);
    const [toolTab, setToolTab] = useState<"tools" | "video">("tools");
    const [caseTab, setCaseTab] = useState<"image" | "video" | "canvas">("image");
    const [imageFilter, setImageFilter] = useState<HomeImageCategory>("all");
    const [videoFilter, setVideoFilter] = useState<HomeVideoCategory>("all");
    const [caseFilter, setCaseFilter] = useState("all");
    const [templates, setTemplates] = useState<CanvasTemplate[] | null>(null);
    const [capsule, setCapsule] = useState(false);
    const [likedIds, setLikedIds] = useState<Set<string>>(readLikes);

    // 弹窗 & 高级过渡状态
    const [imageModalIndex, setImageModalIndex] = useState(-1);
    const [videoTheaterIndex, setVideoTheaterIndex] = useState(-1);
    const [busyAction, setBusyAction] = useState<"" | "ref" | "canvas">("");
    const [arrivalGlow, setArrivalGlow] = useState<"" | "same-style">("");
    const [refPulse, setRefPulse] = useState(false);
    const [flyToken, setFlyToken] = useState<FlyTokenState>(null);
    const [flyThumb, setFlyThumb] = useState<FlyThumbState>(null);
    const [canvasPortal, setCanvasPortal] = useState<CanvasPortalState>(null);

    const page = useRef<HTMLDivElement>(null);
    const composer = useRef<HTMLDivElement>(null);
    const videoTextarea = useRef<HTMLTextAreaElement>(null);
    const flyCounter = useRef(0);

    const featureTilt = useMemo(() => createSharedCard3DTiltHandlers(7.5), []);
    const tileTilt = useMemo(() => createSharedCard3DTiltHandlers(9), []);
    const videoCardTilt = useMemo(() => createSharedCard3DTiltHandlers(6.5), []);

    useEffect(() => {
        try {
            window.localStorage.setItem(MODE_KEY, mode);
        } catch {
            /* 不记住也能用 */
        }
    }, [mode]);
    useEffect(() => {
        setPhraseIndex(0);
    }, [mode]);
    useEffect(() => {
        if (reduced || titleHovered) return;
        const list = HERO_PHRASES[mode];
        const timer = window.setInterval(() => {
            setPhraseIndex((current) => (current + 1) % list.length);
        }, 3800);
        return () => window.clearInterval(timer);
    }, [mode, reduced, titleHovered]);
    useEffect(() => {
        const node = page.current;
        if (!node) return;
        let last = node.scrollTop;
        const onScroll = () => {
            const top = node.scrollTop;
            const box = composer.current?.getBoundingClientRect();
            const root = node.getBoundingClientRect();
            const hidden = box ? box.bottom < root.top + 8 : top > 360;
            if (!hidden || top < last - 2) setCapsule(false);
            else if (top > last + 2) setCapsule(true);
            last = top;
        };
        node.addEventListener("scroll", onScroll, { passive: true });
        return () => node.removeEventListener("scroll", onScroll);
    }, []);
    useEffect(() => {
        if (!expanded) return;
        const escape = (event: KeyboardEvent) => {
            if (
                event.key === "Escape" &&
                !(event.target instanceof Element && event.target.closest('[role="dialog"]'))
            ) {
                setExpanded(false);
            }
        };
        document.addEventListener("keydown", escape);
        return () => document.removeEventListener("keydown", escape);
    }, [expanded]);
    useEffect(() => {
        if (templates) return;
        const controller = new AbortController();
        listPublicCanvasTemplates({ pageSize: 100 }, controller.signal)
            .then((list) => setTemplates(list.items || []))
            .catch(() => !controller.signal.aborted && setTemplates([]));
        return () => controller.abort();
    }, [templates]);

    const toggleLike = useCallback((id: string) => {
        setLikedIds((prev) => {
            const next = new Set(prev);
            if (next.has(id)) next.delete(id);
            else next.add(id);
            saveLikes(next);
            return next;
        });
    }, []);

    const focusComposer = () => {
        page.current?.scrollTo({ top: 0, behavior: reduced ? "auto" : "smooth" });
        setCapsule(false);
        window.setTimeout(() => {
            const area =
                mode === "video"
                    ? videoTextarea.current
                    : composer.current?.querySelector<HTMLTextAreaElement>("textarea");
            area?.focus();
        }, 420);
    };

    const runImageTool = (key: string) => {
        if (key === "detail") return navigate("/shop/detail");
        const item = SHOP_IMAGE_FUNCTIONS.find((entry) => entry.key === key);
        if (!item) return;
        if (item.board) {
            navigate("/shop/image");
            message.info(`点开任意一张生成图，在对照台下方的工具条里使用「${item.label}」`);
            return;
        }
        if (!item.fn || (item.fn !== "chat" && !allowed.includes(item.fn))) {
            message.info(`「${item.label}」即将上线`);
            return;
        }
        pick(item.fn);
        setMode("image");
        page.current?.scrollTo({ top: 0, behavior: "smooth" });
    };

    // 过滤后的图片 & 视频 & 画布列表
    const shownImages = useMemo(
        () =>
            imageFilter === "all"
                ? HOME_IMAGE_SHOWCASE
                : HOME_IMAGE_SHOWCASE.filter((item) => item.category === imageFilter),
        [imageFilter],
    );
    const shownVideos = useMemo(
        () =>
            videoFilter === "all"
                ? HOME_VIDEO_SHOWCASE
                : HOME_VIDEO_SHOWCASE.filter((item) => item.category === videoFilter),
        [videoFilter],
    );
    const canvasCases = useMemo(() => (templates || []).filter((item) => !item.ecommerce), [templates]);
    const canvasFilters = useMemo(
        () =>
            CANVAS_TEMPLATE_CATEGORIES.filter((category) =>
                canvasCases.some((item) => item.category === category.key),
            ).map((category) => ({ key: category.key, label: category.label })),
        [canvasCases],
    );
    const shownCanvasCases = canvasCases.filter(
        (item) => caseFilter === "all" || item.category === caseFilter,
    );

    const activeModalImage =
        imageModalIndex >= 0 && imageModalIndex < shownImages.length ? shownImages[imageModalIndex] : null;
    const matchedModalParams = useMemo(() => {
        if (!activeModalImage) return null;
        return resolveMatchingImageParams(
            tryOn.config,
            tryOn.imageModels,
            tryOn.imageModel,
            activeModalImage,
        );
    }, [activeModalImage, tryOn.config, tryOn.imageModels, tryOn.imageModel]);

    const handleCopyText = useCallback(
        (text: string, label: string) => {
            void navigator.clipboard
                ?.writeText(text)
                .then(() => message.success(`已复制${label}`))
                .catch(() => message.warning("复制失败，请手动选中复制"));
        },
        [message],
    );

    /**
     * 做同款：将提示词与匹配参数（模型 / 比例 / 分辨率）以飞入动画同步至首页 AI 输入框；
     * 严格不自动添加参考图，并高亮参考图上传按钮引导用户上传自己的商品图。
     */
    const handleMakeSameStyle = useCallback(
        (item: HomeShowcaseImage, sourceRect: DOMRect | null) => {
            const matched = resolveMatchingImageParams(
                tryOn.config,
                tryOn.imageModels,
                tryOn.imageModel,
                item,
            );
            setImageModalIndex(-1);
            setMode("image");
            pick("chat");
            setCapsule(false);
            page.current?.scrollTo({ top: 0, behavior: reduced ? "auto" : "smooth" });

            const targetBox = composer.current?.getBoundingClientRect();
            const toX = targetBox ? targetBox.left + targetBox.width * 0.45 : window.innerWidth * 0.45;
            const toY = targetBox ? Math.max(88, targetBox.top + 60) : 220;

            if (!reduced && sourceRect) {
                flyCounter.current += 1;
                const fid = flyCounter.current;
                setFlyToken({
                    id: fid,
                    fromX: Math.min(window.innerWidth - 300, Math.max(24, sourceRect.left)),
                    fromY: Math.min(window.innerHeight - 120, Math.max(24, sourceRect.top)),
                    toX,
                    toY,
                    title: `${matched.modelLabel} · ${matched.ratio} · ${matched.resolution}`,
                    meta: item.prompt,
                });
                window.setTimeout(() => {
                    setFlyToken((cur) => (cur?.id === fid ? null : cur));
                }, 600);
            }

            const applyDraft = () => {
                updateChatDraft((current) => ({ ...current, text: item.prompt }), draftKey);
                tryOn.update({
                    ...(matched.imageModel ? { imageModel: matched.imageModel } : {}),
                    ratio: matched.ratio,
                    resolution: matched.resolution,
                });
                setArrivalGlow("same-style");
                setRefPulse(true);
                window.setTimeout(() => setArrivalGlow(""), 1300);
                window.setTimeout(() => setRefPulse(false), 2800);
                composer.current?.querySelector<HTMLTextAreaElement>("textarea")?.focus();
                message.success("已同步同款提示词与参数，请点击左侧「+ 参考图」上传您的商品图");
            };

            window.setTimeout(applyDraft, reduced ? 0 : 280);
        },
        [draftKey, message, pick, reduced, tryOn],
    );

    /** 用作参考图：飞入缩略图动画 + 真正上传并加入对话生图参考图列表 */
    const handleUseAsReference = useCallback(
        async (item: HomeShowcaseImage, sourceRect: DOMRect | null) => {
            if (!useUserStore.getState().user) {
                message.warning("请先登录后再添加参考图");
                return;
            }
            setBusyAction("ref");
            try {
                const resp = await fetch(showcaseAssetUrl(item.imagePath));
                if (!resp.ok) throw new Error("图片读取失败");
                const blob = await resp.blob();
                const file = new File([blob], `${item.id}.webp`, { type: blob.type || "image/webp" });

                setImageModalIndex(-1);
                setMode("image");
                pick("chat");
                setCapsule(false);
                page.current?.scrollTo({ top: 0, behavior: reduced ? "auto" : "smooth" });

                const refTarget = composer.current?.querySelector(".sp-ref-add, .sp-refs")?.getBoundingClientRect();
                if (!reduced && sourceRect && refTarget) {
                    flyCounter.current += 1;
                    const fid = flyCounter.current;
                    setFlyThumb({
                        id: fid,
                        src: showcaseAssetUrl(item.imagePath),
                        fromX: sourceRect.left,
                        fromY: sourceRect.top,
                        fromW: Math.min(260, sourceRect.width),
                        fromH: Math.min(300, sourceRect.height),
                        toX: refTarget.left + refTarget.width / 2 - 28,
                        toY: Math.max(92, refTarget.top + refTarget.height / 2 - 28),
                    });
                    window.setTimeout(() => {
                        setFlyThumb((cur) => (cur?.id === fid ? null : cur));
                    }, 620);
                }

                const skipped = await addChatFiles([file], draftKey);
                if (skipped > 0) {
                    message.warning("参考图数量已达上限，请先移除一张再添加");
                } else {
                    setRefPulse(true);
                    window.setTimeout(() => setRefPulse(false), 2400);
                    message.success("已添加为参考图，可在输入框中输入 @图 引用");
                }
            } catch (error) {
                message.error(error instanceof Error ? error.message : "添加参考图失败，请稍后重试");
            } finally {
                setBusyAction("");
            }
        },
        [draftKey, message, pick, reduced],
    );

    /** 在画布中编辑：传送门过渡动效 + 真实上传资源并创建画布项目与图片节点后跳转 */
    const handleEditInCanvas = useCallback(
        async (item: HomeShowcaseImage) => {
            const userId = useUserStore.getState().user?.id;
            if (!userId) {
                message.warning("请先登录后即可在画布中编辑");
                return;
            }
            setBusyAction("canvas");
            setImageModalIndex(-1);
            setCanvasPortal({ src: showcaseAssetUrl(item.imagePath), title: item.title });
            const start = Date.now();
            try {
                const resp = await fetch(showcaseAssetUrl(item.imagePath));
                if (!resp.ok) throw new Error("素材加载失败");
                const blob = await resp.blob();
                const file = new File([blob], `${item.id}.webp`, { type: blob.type || "image/webp" });
                const resource = await uploadResourceFile(file, "image");

                const newId = crypto.randomUUID();
                const nodeW = item.width >= item.height ? 440 : 340;
                const nodeH = Math.max(200, Math.round((nodeW * item.height) / Math.max(1, item.width)));
                const baseNode = createCanvasNode(
                    CanvasNodeType.Image,
                    { x: 0, y: 0 },
                    {
                        generationMode: CanvasNodeType.Image,
                        prompt: item.prompt,
                        composerContent: item.prompt,
                        manualSize: true,
                        storageKey: resourceStorageKey(resource.id),
                        content: resourceFileUrl(resource.id),
                        status: "success",
                    },
                );
                const node = { ...baseNode, title: item.title, width: nodeW, height: nodeH };
                const bounds = getCanvasNodesBounds([node]);
                const viewport = bounds
                    ? viewportForBounds(
                          bounds,
                          { width: window.innerWidth, height: window.innerHeight },
                          { padding: window.innerWidth < 640 ? 40 : 120, maxScale: 1 },
                      )
                    : undefined;

                const store = useCanvasStore.getState();
                store.createDraftProject(item.title, newId);
                store.updateProject(newId, {
                    nodes: [node],
                    connections: [],
                    ...(viewport ? { viewport } : {}),
                });
                await flushCanvasStorePersistence();
                saveShopCanvasProjects(userId, [
                    { id: newId, name: item.title, updatedAt: new Date().toISOString(), unified: true },
                    ...readShopCanvasProjects(userId),
                ]);

                const elapsed = Date.now() - start;
                if (!reduced && elapsed < 480) {
                    await new Promise((r) => window.setTimeout(r, 480 - elapsed));
                }
                navigate(`/shop/canvas/${newId}`);
            } catch (error) {
                setCanvasPortal(null);
                message.error(error instanceof Error ? error.message : "导入画布失败，请稍后重试");
            } finally {
                setBusyAction("");
            }
        },
        [message, navigate, reduced],
    );

    const handleCreateWithVideoFormat = useCallback(
        (video: HomeShowcaseVideo) => {
            try {
                window.localStorage.setItem("meiye.shop.script.format", video.scriptFormatId);
            } catch {
                /* 忽略存储不可用 */
            }
            setVideoTheaterIndex(-1);
            navigate("/shop/script", { state: { formatId: video.scriptFormatId, starterPrompt: video.prompt } });
        },
        [navigate],
    );

    const composerNode = (
        <div
            ref={composer}
            className="sh-composer"
            data-expanded={expanded || undefined}
            data-arrival={arrivalGlow || undefined}
            data-ref-pulse={refPulse || undefined}
        >
            <button
                type="button"
                className="sh-expand"
                aria-expanded={expanded}
                onClick={() => setExpanded((value) => !value)}
                aria-label={expanded ? "收起输入框" : "放大输入框"}
                title={expanded ? "收起" : "放大"}
            >
                {expanded ? <Shrink className="size-4" aria-hidden /> : <Expand className="size-4" aria-hidden />}
            </button>
            <AnimatePresence mode="wait" initial={false}>
                <motion.div
                    key={mode}
                    className="sh-composer-body"
                    initial={reduced ? false : { opacity: 0, y: 8, filter: "blur(4px)" }}
                    animate={{ opacity: 1, y: 0, filter: "blur(0px)" }}
                    exit={{ opacity: 0, y: -6, filter: "blur(4px)" }}
                    transition={{ duration: 0.25 }}
                >
                    {mode === "image" ? (
                        <ShopComposer
                            managed
                            state={tryOn}
                            allowed={allowed}
                            mode={shopMode}
                            onPickFunction={pick}
                            onSubmitted={() => {
                                message.success("已提交，可在作品中查看生成结果");
                            }}
                        />
                    ) : features.ecommerceVideoEnabled ? (
                        <HomeVideoComposer textareaRef={videoTextarea} />
                    ) : (
                        <div className="sh-disabled">商品视频暂未开放</div>
                    )}
                </motion.div>
            </AnimatePresence>
        </div>
    );

    const activePhrase = HERO_PHRASES[mode][phraseIndex % HERO_PHRASES[mode].length];
    const phraseKey = `${mode}:${phraseIndex}`;

    return (
        <div ref={page} className="sp-page sh-home ms-scope">
            <div className="sh-dots" aria-hidden />
            <section className="sh-hero" data-mode={mode}>
                <div className="sh-hero-halo" aria-hidden />
                <motion.h1
                    className="sh-title"
                    initial={reduced ? false : { opacity: 0, y: 14, filter: "blur(6px)" }}
                    animate={{ opacity: 1, y: 0, filter: "blur(0px)" }}
                    transition={{ duration: 0.52, ease: [0.22, 1, 0.36, 1] }}
                    onMouseEnter={() => setTitleHovered(true)}
                    onMouseLeave={() => setTitleHovered(false)}
                >
                    <span className="sh-title-prefix">
                        <span>用</span>
                        <em className="sh-brand-mark">{brand}</em>
                    </span>
                    <LayoutGroup id="sh-mode">
                        <span className="sh-mode" role="tablist" aria-label="创作类型">
                            {(
                                [
                                    ["image", "生图", Sparkles],
                                    ["video", "视频", Clapperboard],
                                ] as const
                            ).map(([value, label, Icon]) => {
                                const active = mode === value;
                                return (
                                    <motion.button
                                        key={value}
                                        type="button"
                                        role="tab"
                                        aria-selected={active}
                                        data-active={active || undefined}
                                        onClick={() => setMode(value)}
                                        whileTap={reduced ? undefined : { scale: 0.95 }}
                                    >
                                        {active ? (
                                            <motion.i
                                                layoutId="sh-mode-pill"
                                                className="sh-mode-pill"
                                                transition={
                                                    reduced
                                                        ? { duration: 0 }
                                                        : { type: "spring", stiffness: 480, damping: 34 }
                                                }
                                            />
                                        ) : null}
                                        <span className="sh-mode-item">
                                            <motion.span
                                                className="sh-mode-icon"
                                                animate={
                                                    reduced
                                                        ? undefined
                                                        : active
                                                          ? { scale: 1, rotate: 0 }
                                                          : { scale: 0.9, rotate: -6 }
                                                }
                                                transition={{ type: "spring", stiffness: 420, damping: 26 }}
                                            >
                                                <Icon className="size-3.5" aria-hidden />
                                            </motion.span>
                                            <span>{label}</span>
                                        </span>
                                    </motion.button>
                                );
                            })}
                        </span>
                    </LayoutGroup>
                    <span className="sh-title-tail" aria-live="off">
                        <AnimatePresence mode="popLayout" initial={false}>
                            <motion.span
                                key={phraseKey}
                                className="sh-phrase"
                                initial={reduced ? false : { opacity: 0 }}
                                animate={{ opacity: 1 }}
                                exit={
                                    reduced
                                        ? { opacity: 0 }
                                        : {
                                              opacity: 0,
                                              y: -12,
                                              filter: "blur(6px)",
                                              scale: 0.97,
                                              transition: { duration: 0.24, ease: [0.4, 0, 1, 1] },
                                          }
                                }
                            >
                                {[...activePhrase.lead].map((char, index) => (
                                    <motion.span
                                        key={`l-${index}`}
                                        className="sh-phrase-char"
                                        initial={
                                            reduced
                                                ? false
                                                : { opacity: 0, y: 13, filter: "blur(7px)", scale: 0.95 }
                                        }
                                        animate={{ opacity: 1, y: 0, filter: "blur(0px)", scale: 1 }}
                                        transition={{
                                            delay: index * 0.028,
                                            duration: 0.44,
                                            ease: [0.22, 1, 0.36, 1],
                                        }}
                                    >
                                        {char}
                                    </motion.span>
                                ))}
                                <span className="sh-phrase-accent">
                                    {[...activePhrase.accent].map((char, index) => (
                                        <motion.span
                                            key={`a-${index}`}
                                            className="sh-phrase-char is-accent"
                                            initial={
                                                reduced
                                                    ? false
                                                    : { opacity: 0, y: 14, filter: "blur(8px)", scale: 0.92 }
                                            }
                                            animate={{ opacity: 1, y: 0, filter: "blur(0px)", scale: 1 }}
                                            transition={{
                                                delay: (activePhrase.lead.length + index) * 0.03,
                                                duration: 0.48,
                                                ease: [0.22, 1, 0.36, 1],
                                            }}
                                        >
                                            {char}
                                        </motion.span>
                                    ))}
                                </span>
                            </motion.span>
                        </AnimatePresence>
                    </span>
                </motion.h1>
                {expanded ? <div className="sh-composer-slot" /> : composerNode}
            </section>

            {/* 图1：3D 立体推荐工具卡片区 */}
            <section className="sh-tools">
                <LayoutGroup id="sh-tool-tabs">
                    <header>
                        {(
                            [
                                ["tools", "推荐工具"],
                                ["video", "做视频"],
                            ] as const
                        ).map(([value, label]) => {
                            const active = toolTab === value;
                            return (
                                <button
                                    key={value}
                                    type="button"
                                    data-active={active || undefined}
                                    onClick={() => setToolTab(value)}
                                >
                                    <span>{label}</span>
                                    {active ? (
                                        <motion.i
                                            layoutId="sh-tool-tab-line"
                                            className="sh-tool-tab-line"
                                            transition={
                                                reduced
                                                    ? { duration: 0 }
                                                    : { type: "spring", stiffness: 500, damping: 36 }
                                            }
                                        />
                                    ) : null}
                                </button>
                            );
                        })}
                    </header>
                </LayoutGroup>

                <AnimatePresence mode="wait">
                    <motion.div
                        key={toolTab}
                        className="sh-tool-grid"
                        data-video-only={toolTab === "video" || undefined}
                        initial={reduced ? false : { opacity: 0, y: 8 }}
                        animate={{ opacity: 1, y: 0 }}
                        exit={{ opacity: 0 }}
                        transition={{ duration: 0.22 }}
                    >
                        <button
                            type="button"
                            className="sh-feature is-brain"
                            data-tilt-max="7.5"
                            onClick={() => navigate("/shop/script")}
                            {...featureTilt}
                        >
                            <img src="/login-showcase/product.webp" alt="" />
                            <span className="sh-feature-shade" />
                            <span className="sh-feature-top">
                                <span className="sh-feature-chip">AI 全链路</span>
                                <span className="sh-feature-arrow" aria-hidden>
                                    <ArrowUpRight className="size-3.5" />
                                </span>
                            </span>
                            <strong>
                                <i className="sh-feature-spark" />
                                {BRAIN_NAME}
                            </strong>
                            <small>上传商品图，让 AI 识别卖点、写脚本、一键出片</small>
                        </button>

                        <button
                            type="button"
                            className="sh-feature is-replicate"
                            data-tilt-max="7.5"
                            onClick={() => navigate("/shop/video", { state: { videoFeature: "replace" } })}
                            {...featureTilt}
                        >
                            <img src="/login-showcase/video.webp" alt="" />
                            <span className="sh-feature-shade" />
                            <span className="sh-feature-top">
                                <span className="sh-feature-chip">爆款同款</span>
                                <span className="sh-feature-arrow" aria-hidden>
                                    <ArrowUpRight className="size-3.5" />
                                </span>
                            </span>
                            <strong>深度复刻</strong>
                            <small>爆款视频照着拍，商品、人物、背景一起换</small>
                        </button>

                        {toolTab === "tools" ? (
                            <div className="sh-tiles">
                                {TOOLS.map((tile, index) => (
                                    <motion.button
                                        key={tile.key}
                                        type="button"
                                        className="sh-tile"
                                        data-tilt-max="9"
                                        onClick={() => runImageTool(tile.key)}
                                        initial={reduced ? false : { opacity: 0, y: 8 }}
                                        animate={{ opacity: 1, y: 0 }}
                                        transition={{ delay: 0.03 + index * 0.028 }}
                                        whileTap={reduced ? undefined : { scale: 0.96, transition: { duration: 0.12 } }}
                                        {...tileTilt}
                                    >
                                        <span className="sh-tile-cover">
                                            <img
                                                src={`/shop-covers/${tile.key}.webp`}
                                                alt=""
                                                width={112}
                                                height={112}
                                            />
                                        </span>
                                        <span className="sh-tile-copy">
                                            <strong>
                                                {tile.key === "detail"
                                                    ? "详情图"
                                                    : SHOP_IMAGE_FUNCTIONS.find((item) => item.key === tile.key)?.label}
                                            </strong>
                                            <small>{tile.hint}</small>
                                        </span>
                                        <ArrowUpRight className="sh-tile-arrow size-3.5" aria-hidden />
                                    </motion.button>
                                ))}
                            </div>
                        ) : null}
                    </motion.div>
                </AnimatePresence>
            </section>

            {/* 案例画廊：瀑布流图片 + 精细化运营视频 + 画布模版 */}
            <section className="sh-cases">
                <div className="sh-case-body">
                    <div className="sh-case-head">
                        <LayoutGroup id="sh-case-tabs">
                            <div className="sh-case-tabs" role="tablist" aria-label="案例类型">
                                {(
                                    [
                                        ["image", "图片"],
                                        ["video", "视频"],
                                        ["canvas", "画布"],
                                    ] as const
                                ).map(([value, label]) => {
                                    const active = caseTab === value;
                                    return (
                                        <button
                                            key={value}
                                            type="button"
                                            role="tab"
                                            aria-selected={active}
                                            data-active={active || undefined}
                                            onClick={() => {
                                                setCaseTab(value);
                                                setCaseFilter("all");
                                            }}
                                        >
                                            <span>{label}</span>
                                            {active ? (
                                                <motion.i
                                                    layoutId="sh-case-tab-line"
                                                    className="sh-case-tab-line"
                                                    transition={
                                                        reduced
                                                            ? { duration: 0 }
                                                            : { type: "spring", stiffness: 500, damping: 36 }
                                                    }
                                                />
                                            ) : null}
                                        </button>
                                    );
                                })}
                            </div>
                        </LayoutGroup>
                    </div>

                    {/* 图片分类筛选 */}
                    {caseTab === "image" ? (
                        <div className="sh-case-filters">
                            {HOME_IMAGE_CATEGORIES.map((cat) => (
                                <button
                                    key={cat.key}
                                    type="button"
                                    data-active={imageFilter === cat.key || undefined}
                                    onClick={() => setImageFilter(cat.key)}
                                >
                                    {cat.label}
                                </button>
                            ))}
                        </div>
                    ) : null}

                    {/* 视频精细化运营分类筛选（短剧带货 / 痛点解决 / 口播测评 / 场景种草 / 品牌大片） */}
                    {caseTab === "video" ? (
                        <div className="sh-case-filters">
                            {HOME_VIDEO_CATEGORIES.map((cat) => (
                                <button
                                    key={cat.key}
                                    type="button"
                                    data-active={videoFilter === cat.key || undefined}
                                    onClick={() => setVideoFilter(cat.key)}
                                >
                                    {cat.label}
                                </button>
                            ))}
                        </div>
                    ) : null}

                    {/* 画布分类筛选 */}
                    {caseTab === "canvas" && canvasFilters.length ? (
                        <div className="sh-case-filters">
                            {[{ key: "all", label: "全部" }, ...canvasFilters].map((filter) => (
                                <button
                                    key={filter.key}
                                    type="button"
                                    data-active={caseFilter === filter.key || undefined}
                                    onClick={() => setCaseFilter(filter.key)}
                                >
                                    {filter.key === "all"
                                        ? filter.label
                                        : canvasTemplateCategoryLabel(filter.key)}
                                </button>
                            ))}
                        </div>
                    ) : null}

                    {caseTab === "image" ? (
                        <>
                            <HomeImageMasonry
                                items={shownImages}
                                brand={brand}
                                likedIds={likedIds}
                                onOpen={(idx) => setImageModalIndex(idx)}
                            />
                            <p className="sh-case-end">共 {shownImages.length} 组精选开源商业灵感 · 点击查看提示词与同款参数</p>
                        </>
                    ) : caseTab === "video" ? (
                        shownVideos.length ? (
                            <>
                                <div className="sh-video-grid">
                                    {shownVideos.map((vid, idx) => (
                                        <HomeVideoCard
                                            key={vid.id}
                                            video={vid}
                                            index={idx}
                                            brand={brand}
                                            liked={likedIds.has(vid.id)}
                                            tilt={videoCardTilt}
                                            onOpen={() => setVideoTheaterIndex(idx)}
                                        />
                                    ))}
                                </div>
                                <p className="sh-case-end">
                                    共 {shownVideos.length} 部电商带货精选视频（时长 35 秒 — 4 分 22 秒）· 点击进入沉浸影院
                                </p>
                            </>
                        ) : (
                            <p className="sh-case-empty">当前分类暂无视频</p>
                        )
                    ) : templates === null ? (
                        <p className="sh-case-empty">
                            <LoaderCircle className="size-4 animate-spin" />
                        </p>
                    ) : shownCanvasCases.length ? (
                        <>
                            <div className="sh-case-grid">
                                {shownCanvasCases.map((item, index) => (
                                    <CaseCard
                                        key={item.id}
                                        item={item}
                                        index={index}
                                        onOpen={() => navigate(`/works/${encodeURIComponent(item.id)}?from=shop`)}
                                    />
                                ))}
                            </div>
                            <p className="sh-case-end">没有更多了</p>
                        </>
                    ) : (
                        <p className="sh-case-empty">还没有公开的画布模版</p>
                    )}
                </div>
            </section>

            {/* 下滑胶囊 */}
            <AnimatePresence>
                {capsule && !expanded ? (
                    <motion.button
                        type="button"
                        className="sh-capsule"
                        onClick={focusComposer}
                        initial={
                            reduced
                                ? false
                                : { opacity: 0, y: 30, scale: 0.9, filter: "blur(8px)", x: "-50%" }
                        }
                        animate={{ opacity: 1, y: 0, scale: 1, filter: "blur(0px)", x: "-50%" }}
                        exit={{ opacity: 0, y: 24, scale: 0.94, filter: "blur(6px)", x: "-50%" }}
                        transition={{ type: "spring", stiffness: 380, damping: 30 }}
                    >
                        <span className="sh-capsule-spark" aria-hidden />
                        <span className="sh-capsule-text">
                            {mode === "video"
                                ? "描述想要的视频，上传商品图就能出片，输入 @ 引用素材"
                                : chat
                                  ? "描述你要的画面，可上传参考图，输入 @ 引用图片"
                                  : "上传商品图，描述想要的效果"}
                        </span>
                        <span className="sh-capsule-go">
                            <ArrowUp className="size-4" />
                        </span>
                    </motion.button>
                ) : null}
            </AnimatePresence>

            {/* 放大输入框 */}
            <AnimatePresence>
                {expanded ? (
                    <motion.div
                        className="sh-expanded"
                        initial={{ opacity: 0 }}
                        animate={{ opacity: 1 }}
                        exit={{ opacity: 0 }}
                        onPointerDown={(event) => event.target === event.currentTarget && setExpanded(false)}
                    >
                        <motion.div
                            className="sh-expanded-inner"
                            initial={reduced ? false : { scale: 0.94, y: 20 }}
                            animate={{ scale: 1, y: 0 }}
                            transition={{ type: "spring", stiffness: 320, damping: 30 }}
                        >
                            {composerNode}
                        </motion.div>
                    </motion.div>
                ) : null}
            </AnimatePresence>

            {/* 图2 & 图3：图片详情弹窗 */}
            <ShopHomeImageModal
                items={shownImages}
                activeIndex={imageModalIndex}
                likedIds={likedIds}
                resolvedModelLabel={matchedModalParams?.modelLabel || ""}
                resolvedRatio={matchedModalParams?.ratio || ""}
                resolvedResolution={matchedModalParams?.resolution || ""}
                busyAction={busyAction}
                onClose={() => setImageModalIndex(-1)}
                onNavigate={setImageModalIndex}
                onToggleLike={toggleLike}
                onCopyPrompt={(item) => handleCopyText(item.prompt, "图片提示词")}
                onMakeSameStyle={handleMakeSameStyle}
                onUseAsReference={(item, rect) => void handleUseAsReference(item, rect)}
                onEditInCanvas={(item) => void handleEditInCanvas(item)}
            />

            {/* 图4：沉浸式全屏视频影院播放器 */}
            <ShopHomeVideoTheater
                videos={shownVideos}
                activeIndex={videoTheaterIndex}
                likedIds={likedIds}
                onClose={() => setVideoTheaterIndex(-1)}
                onSelectIndex={setVideoTheaterIndex}
                onToggleLike={toggleLike}
                onCopyPrompt={(vid) => handleCopyText(vid.prompt, "分镜脚本提示词")}
                onCreateWithFormat={handleCreateWithVideoFormat}
            />

            {/* 飞入 AI 输入框动画层（做同款） */}
            {typeof document !== "undefined"
                ? createPortal(
                      <>
                          <AnimatePresence>
                              {flyToken ? (
                                  <motion.div
                                      key={flyToken.id}
                                      className="sh-fly-token"
                                      initial={{
                                          left: flyToken.fromX,
                                          top: flyToken.fromY,
                                          opacity: 1,
                                          scale: 1,
                                      }}
                                      animate={{
                                          left: flyToken.toX,
                                          top: flyToken.toY,
                                          opacity: [1, 1, 0],
                                          scale: [1, 0.92, 0.72],
                                      }}
                                      exit={{ opacity: 0 }}
                                      transition={{ duration: 0.52, ease: [0.22, 1, 0.36, 1] }}
                                  >
                                      <strong>
                                          <Sparkles className="size-3.5" />
                                          {flyToken.title}
                                      </strong>
                                      <span>{flyToken.meta}</span>
                                  </motion.div>
                              ) : null}
                          </AnimatePresence>

                          <AnimatePresence>
                              {flyThumb ? (
                                  <motion.img
                                      key={flyThumb.id}
                                      className="sh-fly-thumb"
                                      src={flyThumb.src}
                                      alt=""
                                      initial={{
                                          left: flyThumb.fromX,
                                          top: flyThumb.fromY,
                                          width: flyThumb.fromW,
                                          height: flyThumb.fromH,
                                          opacity: 1,
                                      }}
                                      animate={{
                                          left: flyThumb.toX,
                                          top: flyThumb.toY,
                                          width: 56,
                                          height: 56,
                                          opacity: [1, 1, 0.2],
                                      }}
                                      exit={{ opacity: 0 }}
                                      transition={{ duration: 0.54, ease: [0.22, 1, 0.36, 1] }}
                                  />
                              ) : null}
                          </AnimatePresence>

                          <AnimatePresence>
                              {canvasPortal ? (
                                  <motion.div
                                      key="sh-canvas-portal"
                                      className="sh-canvas-portal"
                                      initial={{ opacity: 0 }}
                                      animate={{ opacity: 1 }}
                                      exit={{ opacity: 0 }}
                                      transition={{ duration: 0.24 }}
                                  >
                                      <div className="sh-canvas-portal-grid" aria-hidden />
                                      <motion.div
                                          className="sh-canvas-portal-frame"
                                          initial={{ scale: 0.88, y: 18, opacity: 0 }}
                                          animate={{ scale: 1, y: 0, opacity: 1 }}
                                          transition={{ type: "spring", stiffness: 320, damping: 28 }}
                                      >
                                          <img src={canvasPortal.src} alt={canvasPortal.title} />
                                          <span className="sh-canvas-portal-scan" aria-hidden />
                                      </motion.div>
                                      <motion.div
                                          className="sh-canvas-portal-label"
                                          initial={{ opacity: 0, y: 8 }}
                                          animate={{ opacity: 1, y: 0 }}
                                          transition={{ delay: 0.08 }}
                                      >
                                          <LoaderCircle className="size-4 animate-spin text-lime-400" />
                                          <span>正在导入画布并打开「{canvasPortal.title}」…</span>
                                      </motion.div>
                                  </motion.div>
                              ) : null}
                          </AnimatePresence>
                      </>,
                      document.body,
                  )
                : null}
        </div>
    );
}
