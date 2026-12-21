import type {
    MarketingPlatformCapabilities,
    MarketingVideoAsset,
} from "@/services/api/marketing";

const AUTO_PLACEHOLDER_VIDEO_TITLE_RE =
    /^(上传视频|视频素材|未命名视频|本地上传视频|我的视频作品|视频生成作品|时间线渲染成片)(\s+\d{2}-\d{2}\s+\d{2}:\d{2})?$/;

export function isAutoPlaceholderVideoTitle(title?: string | null): boolean {
    const clean = (title || "").trim();
    if (!clean) return true;
    return AUTO_PLACEHOLDER_VIDEO_TITLE_RE.test(clean);
}

export type CoverAspectTab = "3:4" | "16:9";
export type CoverOverlayStyle = "editorial_ctr" | "lime_badge" | "cinema_stroke" | "dark_ribbon";

export type CoverCandidateItem = {
    id: string;
    coverResourceId: string;
    coverUrl: string;
    ratio: CoverAspectTab;
    label: string;
    coverTitle?: string;
    coverSubTag?: string;
    createdAt: number;
};

export function isLandscapeCoverPlatform(
    cap?: Pick<MarketingPlatformCapabilities, "id" | "coverRatios"> | null,
): boolean {
    if (!cap) return false;
    if (cap.coverRatios?.[0] === "16:9") return true;
    return ["bilibili", "youtube", "x"].includes(String(cap.id || "").toLowerCase());
}

export function platformPreferredCoverRatio(
    cap?: Pick<MarketingPlatformCapabilities, "id" | "coverRatios"> | null,
): CoverAspectTab {
    return isLandscapeCoverPlatform(cap) ? "16:9" : "3:4";
}

export function isCanvasFrameMostlyBlack(ctx: CanvasRenderingContext2D, width: number, height: number): boolean {
    if (width <= 0 || height <= 0) return false;
    try {
        const grid = 16;
        const stepX = Math.max(1, Math.floor(width / grid));
        const stepY = Math.max(1, Math.floor(height / grid));
        const lumas: number[] = [];
        let sum = 0;
        const imgData = ctx.getImageData(0, 0, width, height).data;
        for (let y = 0; y < height; y += stepY) {
            for (let x = 0; x < width; x += stepX) {
                const idx = (y * width + x) * 4;
                const luma = 0.299 * imgData[idx] + 0.587 * imgData[idx + 1] + 0.114 * imgData[idx + 2];
                lumas.push(luma);
                sum += luma;
            }
        }
        if (!lumas.length) return false;
        lumas.sort((a, b) => a - b);
        const mean = sum / lumas.length;
        const p95 = lumas[Math.floor((lumas.length - 1) * 0.95)];
        return mean < 12 && p95 < 24;
    } catch {
        return false;
    }
}

export function captureVideoElementFrame(
    videoEl: HTMLVideoElement | null,
    maxEdge = 960,
): { dataUrl: string; isBlack: boolean } {
    if (!videoEl || videoEl.videoWidth <= 0 || videoEl.videoHeight <= 0 || videoEl.readyState < 2) {
        return { dataUrl: "", isBlack: false };
    }
    try {
        const scale = Math.min(1, maxEdge / Math.max(videoEl.videoWidth, videoEl.videoHeight));
        const w = Math.max(2, Math.round(videoEl.videoWidth * scale));
        const h = Math.max(2, Math.round(videoEl.videoHeight * scale));
        const canvas = document.createElement("canvas");
        canvas.width = w;
        canvas.height = h;
        const ctx = canvas.getContext("2d");
        if (!ctx) return { dataUrl: "", isBlack: false };
        ctx.drawImage(videoEl, 0, 0, w, h);
        const isBlack = isCanvasFrameMostlyBlack(ctx, w, h);
        return { dataUrl: canvas.toDataURL("image/jpeg", 0.9), isBlack };
    } catch {
        return { dataUrl: "", isBlack: false };
    }
}

export function captureVideoElementFrameDataUrl(videoEl: HTMLVideoElement | null, maxEdge = 960): string {
    return captureVideoElementFrame(videoEl, maxEdge).dataUrl;
}

/**
 * 读取本地视频元数据并即时抽取一帧非黑屏高清封面（用于上传前 0.2s 秒开预览，绝不阻塞上传）。
 * 返回的 blobUrl 由调用方负责在移除或卸载时 revokeObjectURL。
 */
export function captureLocalVideoMetadataAndPoster(
    file: File,
    maxEdge = 1280,
): Promise<{
    width?: number;
    height?: number;
    durationMs?: number;
    posterDataUrl: string;
    posterSec: number;
    blobUrl: string;
}> {
    return new Promise((resolve) => {
        const blobUrl = URL.createObjectURL(file);
        const video = document.createElement("video");
        video.muted = true;
        video.playsInline = true;
        video.preload = "auto";

        let settled = false;
        let width: number | undefined;
        let height: number | undefined;
        let durationMs: number | undefined;
        let bestDataUrl = "";
        let bestSec = 0;

        const finish = () => {
            if (settled) return;
            settled = true;
            window.clearTimeout(safetyTimer);
            video.onloadedmetadata = null;
            video.onseeked = null;
            video.onerror = null;
            try {
                video.removeAttribute("src");
                video.load();
            } catch {
                // ignore cleanup failure
            }
            resolve({
                width,
                height,
                durationMs,
                posterDataUrl: bestDataUrl,
                posterSec: bestSec,
                blobUrl,
            });
        };

        const safetyTimer = window.setTimeout(finish, 3500);

        let candidates: number[] = [0.1];
        let cursor = 0;

        const tryNextSeek = () => {
            if (settled) return;
            if (cursor >= candidates.length) {
                finish();
                return;
            }
            const targetSec = candidates[cursor++];
            try {
                video.currentTime = targetSec;
            } catch {
                const frame = captureVideoElementFrame(video, maxEdge);
                if (frame.dataUrl && !bestDataUrl) {
                    bestDataUrl = frame.dataUrl;
                    bestSec = targetSec;
                }
                finish();
            }
        };

        video.onseeked = () => {
            if (settled) return;
            const frame = captureVideoElementFrame(video, maxEdge);
            if (frame.dataUrl) {
                bestDataUrl = frame.dataUrl;
                bestSec = Number.isFinite(video.currentTime) ? video.currentTime : 0;
                if (!frame.isBlack) {
                    finish();
                    return;
                }
            }
            tryNextSeek();
        };

        video.onloadedmetadata = () => {
            width = video.videoWidth || undefined;
            height = video.videoHeight || undefined;
            const dur = Number.isFinite(video.duration) && video.duration > 0 ? video.duration : 0;
            durationMs = dur > 0 ? Math.round(dur * 1000) : undefined;
            if (dur > 0.3) {
                const raw = [Math.min(0.4, dur * 0.1), Math.min(1.5, dur * 0.25), Math.min(3.0, dur * 0.45)];
                candidates = raw.filter((v, idx, arr) => v >= 0 && v < dur && arr.findIndex((x) => Math.abs(x - v) < 0.08) === idx);
                if (!candidates.length) candidates = [0.1];
            } else {
                candidates = [0];
            }
            tryNextSeek();
        };

        video.onerror = () => finish();
        video.src = blobUrl;
    });
}

async function loadImageSafeForCanvas(srcUrl: string): Promise<{ img: HTMLImageElement; revoke: () => void }> {
    let objectUrl = "";
    const tryFetch = async (url: string) => {
        const resp = await fetch(url, { credentials: "include" });
        if (resp.ok) {
            const blob = await resp.blob();
            return URL.createObjectURL(blob);
        }
        return "";
    };
    try {
        objectUrl = await tryFetch(srcUrl);
    } catch {
        // TOS 307 redirect may fail CORS; retry same-origin local thumbnail variant when applicable.
    }
    if (!objectUrl && /^\/api\/resources\/[^/?#]+\/file$/i.test(srcUrl)) {
        try {
            objectUrl = await tryFetch(`${srcUrl}?variant=thumbnail`);
        } catch {
            // fallback to direct image load
        }
    }

    const finalSrc = objectUrl || srcUrl;
    return new Promise((resolve, reject) => {
        const img = new Image();
        if (!objectUrl) {
            img.crossOrigin = "anonymous";
        }
        img.onload = () => {
            resolve({
                img,
                revoke: () => {
                    if (objectUrl) URL.revokeObjectURL(objectUrl);
                },
            });
        };
        img.onerror = () => {
            if (objectUrl) URL.revokeObjectURL(objectUrl);
            reject(new Error("读取封面原图失败，请先截取或生成一张封面"));
        };
        img.src = finalSrc;
    });
}

function drawCoverFill(
    ctx: CanvasRenderingContext2D,
    img: HTMLImageElement,
    destW: number,
    destH: number,
) {
    const scale = Math.max(destW / img.naturalWidth, destH / img.naturalHeight);
    const drawW = img.naturalWidth * scale;
    const drawH = img.naturalHeight * scale;
    const dx = (destW - drawW) / 2;
    const dy = (destH - drawH) / 2;
    ctx.drawImage(img, dx, dy, drawW, drawH);
}

function drawRoundedRectPath(
    ctx: CanvasRenderingContext2D,
    x: number,
    y: number,
    w: number,
    h: number,
    r: number,
) {
    const radius = Math.min(r, w / 2, h / 2);
    ctx.beginPath();
    ctx.moveTo(x + radius, y);
    ctx.arcTo(x + w, y, x + w, y + h, radius);
    ctx.arcTo(x + w, y + h, x, y + h, radius);
    ctx.arcTo(x, y + h, x, y, radius);
    ctx.arcTo(x, y, x + w, y, radius);
    ctx.closePath();
}

function canvasToPngFile(canvas: HTMLCanvasElement, fileName: string): Promise<File> {
    return new Promise((resolve, reject) => {
        canvas.toBlob(
            (blob) => {
                if (!blob) {
                    reject(new Error("生成封面图片数据失败"));
                    return;
                }
                resolve(new File([blob], fileName, { type: "image/png" }));
            },
            "image/png",
            0.95,
        );
    });
}

/**
 * 方向 ④：一键将现有封面智能适配为 16:9 横版或 3:4 竖版（高斯模糊环境光延展背景 + 高清居中主体，零生硬黑边）。
 */
export async function renderSmartAdaptedCoverRatioFile(
    sourceUrl: string,
    targetRatio: CoverAspectTab,
): Promise<File> {
    const { img, revoke } = await loadImageSafeForCanvas(sourceUrl);
    try {
        const destW = targetRatio === "16:9" ? 1280 : 960;
        const destH = targetRatio === "16:9" ? 720 : 1280;
        const canvas = document.createElement("canvas");
        canvas.width = destW;
        canvas.height = destH;
        const ctx = canvas.getContext("2d");
        if (!ctx) throw new Error("浏览器不支持 Canvas 2D 绘图");

        const srcRatio = img.naturalWidth / Math.max(1, img.naturalHeight);
        const dstRatio = destW / destH;

        if (Math.abs(srcRatio - dstRatio) < 0.14) {
            drawCoverFill(ctx, img, destW, destH);
        } else {
            // 1. 氛围感模糊背景填充，彻底告别黑边
            ctx.save();
            ctx.filter = "blur(34px) brightness(0.68) saturate(1.18)";
            const bgScale = Math.max(destW / img.naturalWidth, destH / img.naturalHeight) * 1.12;
            const bgW = img.naturalWidth * bgScale;
            const bgH = img.naturalHeight * bgScale;
            ctx.drawImage(img, (destW - bgW) / 2, (destH - bgH) / 2, bgW, bgH);
            ctx.restore();

            // 2. 轻微暗角过渡增强层次
            const grad = ctx.createRadialGradient(
                destW / 2,
                destH / 2,
                Math.min(destW, destH) * 0.25,
                destW / 2,
                destH / 2,
                Math.max(destW, destH) * 0.75,
            );
            grad.addColorStop(0, "rgba(0,0,0,0)");
            grad.addColorStop(1, "rgba(10,11,14,0.34)");
            ctx.fillStyle = grad;
            ctx.fillRect(0, 0, destW, destH);

            // 3. 居中锐利前景主体（带柔和立体投影与圆角裁切）
            const fitScale = Math.min((destW * 0.94) / img.naturalWidth, (destH * 0.94) / img.naturalHeight);
            const fgW = Math.round(img.naturalWidth * fitScale);
            const fgH = Math.round(img.naturalHeight * fitScale);
            const fgX = Math.round((destW - fgW) / 2);
            const fgY = Math.round((destH - fgH) / 2);

            ctx.save();
            ctx.shadowColor = "rgba(0, 0, 0, 0.45)";
            ctx.shadowBlur = 28;
            ctx.shadowOffsetY = 10;
            drawRoundedRectPath(ctx, fgX, fgY, fgW, fgH, 18);
            ctx.fillStyle = "#101114";
            ctx.fill();
            ctx.restore();

            ctx.save();
            drawRoundedRectPath(ctx, fgX, fgY, fgW, fgH, 18);
            ctx.clip();
            ctx.drawImage(img, fgX, fgY, fgW, fgH);
            ctx.restore();
        }

        const tag = targetRatio === "16:9" ? "16x9" : "3x4";
        return await canvasToPngFile(canvas, `meiye-cover-${tag}-${Date.now()}.png`);
    } finally {
        revoke();
    }
}

function splitHeadlineLines(text: string, maxPerLine: number): string[] {
    const clean = text.trim();
    if (!clean) return [];
    const manual = clean
        .split(/\r?\n|\s*[｜|/]\s*/)
        .map((s) => s.trim())
        .filter(Boolean);
    if (manual.length >= 2) {
        return manual.slice(0, 2);
    }
    const chars = Array.from(clean);
    if (chars.length <= maxPerLine) return [clean];
    const mid = Math.ceil(chars.length / 2);
    return [chars.slice(0, mid).join(""), chars.slice(mid, maxPerLine * 2).join("")];
}

/**
 * 方向 ②：一键将 AI 推荐封面大字（或自定义文案）以高 DPI 排版叠印到当前比例封面上。
 */
export async function renderCoverTypographyOverlayFile(
    sourceUrl: string,
    ratio: CoverAspectTab,
    headline: string,
    style: CoverOverlayStyle,
    subTag?: string,
): Promise<File> {
    const cleanText = headline.trim();
    if (!cleanText) {
        throw new Error("请先输入需要叠印到封面的标题文字");
    }
    const { img, revoke } = await loadImageSafeForCanvas(sourceUrl);
    try {
        const destW = ratio === "16:9" ? 1280 : 960;
        const destH = ratio === "16:9" ? 720 : 1280;
        const canvas = document.createElement("canvas");
        canvas.width = destW;
        canvas.height = destH;
        const ctx = canvas.getContext("2d");
        if (!ctx) throw new Error("浏览器不支持 Canvas 2D 绘图");

        drawCoverFill(ctx, img, destW, destH);

        const maxPerLine = ratio === "16:9" ? 11 : 8;
        const lines = splitHeadlineLines(cleanText, maxPerLine);
        const longestLen = Math.max(...lines.map((l) => Array.from(l).length), 1);

        const maxTextW = destW * 0.82;
        const baseFontPx = ratio === "16:9" ? 68 : 76;
        const fontPx = Math.max(38, Math.min(baseFontPx, Math.floor(maxTextW / Math.max(longestLen, 4.5))));
        const lineHeight = Math.round(fontPx * 1.24);
        const fontStack = `"PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", "Noto Sans CJK SC", sans-serif`;
        ctx.font = `900 ${fontPx}px ${fontStack}`;
        ctx.textAlign = "center";
        ctx.textBaseline = "middle";

        // 避开底部平台 UI 遮挡安全区（置于画面偏下黄金视觉焦点 72%~76% 处）
        const blockHeight = lines.length * lineHeight;
        const centerY = ratio === "16:9" ? destH * 0.76 : destH * 0.74;
        const startY = centerY - blockHeight / 2 + lineHeight / 2;

        if (style === "editorial_ctr") {
            // 爆款杂志高定排版：顶部柔焦暗角 + 底部电影级渐变托底 + 青柠高光角标 + 双色视觉层级大字
            const topGrad = ctx.createLinearGradient(0, 0, 0, destH * 0.28);
            topGrad.addColorStop(0, "rgba(10, 12, 16, 0.32)");
            topGrad.addColorStop(1, "rgba(10, 12, 16, 0)");
            ctx.fillStyle = topGrad;
            ctx.fillRect(0, 0, destW, destH * 0.28);

            const btmGrad = ctx.createLinearGradient(0, destH * 0.44, 0, destH);
            btmGrad.addColorStop(0, "rgba(10, 12, 16, 0)");
            btmGrad.addColorStop(0.55, "rgba(10, 12, 16, 0.48)");
            btmGrad.addColorStop(1, "rgba(8, 10, 13, 0.86)");
            ctx.fillStyle = btmGrad;
            ctx.fillRect(0, destH * 0.44, destW, destH * 0.56);

            const edBase = ratio === "16:9" ? 76 : 90;
            const edFontPx = Math.max(46, Math.min(edBase, Math.floor((destW * 0.86) / Math.max(longestLen, 4.4))));
            const edLineH = Math.round(edFontPx * 1.18);
            const edBlockH = lines.length * edLineH;
            const edCenterY = ratio === "16:9" ? destH * 0.76 : destH * 0.77;
            const edStartY = edCenterY - edBlockH / 2 + edLineH / 2;

            // 顶部精致青柠角标胶囊（避开遮挡主体）
            const cleanTag = (subTag || "").trim();
            if (cleanTag) {
                const tagLabel = `✦ ${cleanTag}`;
                const tagFontPx = Math.max(22, Math.round(edFontPx * 0.32));
                ctx.font = `800 ${tagFontPx}px ${fontStack}`;
                const tagW = Math.min(destW * 0.56, ctx.measureText(tagLabel).width + tagFontPx * 1.5);
                const tagH = Math.round(tagFontPx * 1.72);
                const tagX = destW / 2 - tagW / 2;
                const tagY = edStartY - edLineH / 2 - tagH - Math.round(edFontPx * 0.24);

                ctx.save();
                ctx.shadowColor = "rgba(0, 0, 0, 0.45)";
                ctx.shadowBlur = 18;
                ctx.shadowOffsetY = 5;
                drawRoundedRectPath(ctx, tagX, tagY, tagW, tagH, tagH / 2);
                ctx.fillStyle = "#C5F76A";
                ctx.fill();
                ctx.lineWidth = 2;
                ctx.strokeStyle = "rgba(16, 20, 12, 0.35)";
                ctx.stroke();
                ctx.restore();

                ctx.fillStyle = "#10140D";
                ctx.textAlign = "center";
                ctx.textBaseline = "middle";
                ctx.fillText(tagLabel, destW / 2, tagY + tagH / 2 + 1);
            }

            // 主标题：首行纯净高亮白字，第二行（核心钩子）荧光青柠色，电影级立体投影
            ctx.font = `900 ${edFontPx}px ${fontStack}`;
            ctx.textAlign = "center";
            ctx.textBaseline = "middle";
            lines.forEach((line, idx) => {
                const y = edStartY + idx * edLineH;
                const isAccentLine = lines.length >= 2 && idx === lines.length - 1;
                ctx.save();
                ctx.shadowColor = "rgba(0, 0, 0, 0.72)";
                ctx.shadowBlur = 24;
                ctx.shadowOffsetY = 7;
                ctx.lineJoin = "round";
                ctx.lineWidth = Math.max(9, Math.round(edFontPx * 0.16));
                ctx.strokeStyle = "rgba(10, 12, 16, 0.92)";
                ctx.strokeText(line, destW / 2, y);
                ctx.fillStyle = isAccentLine ? "#C5F76A" : "#FFFFFF";
                ctx.fillText(line, destW / 2, y);
                ctx.restore();
            });

            // 精致杂志感收尾光条
            const barW = Math.min(destW * 0.32, 220);
            const barY = edStartY + (lines.length - 1) * edLineH + edFontPx * 0.62;
            const barGrad = ctx.createLinearGradient(destW / 2 - barW / 2, barY, destW / 2 + barW / 2, barY);
            barGrad.addColorStop(0, "rgba(197, 247, 106, 0)");
            barGrad.addColorStop(0.5, "#C5F76A");
            barGrad.addColorStop(1, "rgba(197, 247, 106, 0)");
            ctx.save();
            drawRoundedRectPath(ctx, destW / 2 - barW / 2, barY, barW, 5, 3);
            ctx.fillStyle = barGrad;
            ctx.fill();
            ctx.restore();
        } else if (style === "lime_badge") {
            let widest = 0;
            for (const line of lines) {
                widest = Math.max(widest, ctx.measureText(line).width);
            }
            const padX = Math.round(fontPx * 0.72);
            const padY = Math.round(fontPx * 0.36);
            const boxW = Math.min(destW * 0.9, widest + padX * 2);
            const boxH = blockHeight + padY * 2;
            const boxX = (destW - boxW) / 2;
            const boxY = centerY - boxH / 2;

            ctx.save();
            ctx.shadowColor = "rgba(0, 0, 0, 0.42)";
            ctx.shadowBlur = 24;
            ctx.shadowOffsetY = 8;
            drawRoundedRectPath(ctx, boxX, boxY, boxW, boxH, 22);
            ctx.fillStyle = "#C5F76A";
            ctx.fill();
            ctx.lineWidth = 3;
            ctx.strokeStyle = "#101114";
            ctx.stroke();
            ctx.restore();

            ctx.fillStyle = "#101114";
            lines.forEach((line, idx) => {
                ctx.fillText(line, destW / 2, startY + idx * lineHeight);
            });
        } else if (style === "dark_ribbon") {
            const padY = Math.round(fontPx * 0.42);
            const boxW = destW * 0.88;
            const boxH = blockHeight + padY * 2;
            const boxX = (destW - boxW) / 2;
            const boxY = centerY - boxH / 2;

            ctx.save();
            ctx.shadowColor = "rgba(0, 0, 0, 0.48)";
            ctx.shadowBlur = 26;
            ctx.shadowOffsetY = 8;
            drawRoundedRectPath(ctx, boxX, boxY, boxW, boxH, 20);
            ctx.fillStyle = "rgba(16, 17, 20, 0.84)";
            ctx.fill();
            ctx.lineWidth = 2;
            ctx.strokeStyle = "rgba(197, 247, 106, 0.55)";
            ctx.stroke();
            ctx.restore();

            // 左侧电商荧光青柠能量竖条
            ctx.save();
            drawRoundedRectPath(ctx, boxX + 14, boxY + 14, 7, boxH - 28, 4);
            ctx.fillStyle = "#C5F76A";
            ctx.fill();
            ctx.restore();

            ctx.fillStyle = "#FFFFFF";
            lines.forEach((line, idx) => {
                ctx.fillText(line, destW / 2 + 4, startY + idx * lineHeight);
            });
        } else {
            // cinema_stroke: 电影级底部渐变压暗 + 白字厚黑描边 + 青柠强调下划线
            const grad = ctx.createLinearGradient(0, destH * 0.48, 0, destH);
            grad.addColorStop(0, "rgba(0, 0, 0, 0)");
            grad.addColorStop(1, "rgba(10, 11, 14, 0.72)");
            ctx.fillStyle = grad;
            ctx.fillRect(0, destH * 0.48, destW, destH * 0.52);

            lines.forEach((line, idx) => {
                const y = startY + idx * lineHeight;
                ctx.save();
                ctx.shadowColor = "rgba(0, 0, 0, 0.65)";
                ctx.shadowBlur = 18;
                ctx.shadowOffsetY = 5;
                ctx.lineJoin = "round";
                ctx.lineWidth = Math.max(8, Math.round(fontPx * 0.18));
                ctx.strokeStyle = "#101114";
                ctx.strokeText(line, destW / 2, y);
                ctx.fillStyle = "#FFFFFF";
                ctx.fillText(line, destW / 2, y);
                ctx.restore();
            });

            const lastWidth = Math.min(destW * 0.62, ctx.measureText(lines[lines.length - 1]).width * 0.85);
            const barY = startY + (lines.length - 1) * lineHeight + fontPx * 0.62;
            ctx.save();
            drawRoundedRectPath(ctx, (destW - lastWidth) / 2, barY, lastWidth, 6, 3);
            ctx.fillStyle = "#C5F76A";
            ctx.fill();
            ctx.restore();
        }

        const tag = ratio === "16:9" ? "16x9" : "3x4";
        return await canvasToPngFile(canvas, `meiye-cover-typo-${tag}-${Date.now()}.png`);
    } finally {
        revoke();
    }
}

/**
 * 导出多平台发布素材包（Markdown 清单：含视频直链、3:4 与 16:9 封面链接、AI 画面摘要及各平台独立文案/标签/后台入口）。
 */
export function downloadMarketingMaterialPackage(params: {
    asset: MarketingVideoAsset;
    selectedPlatforms: string[];
    platformMap: Map<string, MarketingPlatformCapabilities>;
    formsByPlatform: Record<
        string,
        {
            title: string;
            description: string;
            hashtags: string[];
            coverUrl: string;
            coverTitle: string;
            recommendedPublishTime: string;
        }
    >;
    visualSummary?: string;
    portraitCoverUrl?: string;
    landscapeCoverUrl?: string;
}) {
    const { asset, selectedPlatforms, platformMap, formsByPlatform, visualSummary, portraitCoverUrl, landscapeCoverUrl } = params;
    const origin = typeof window !== "undefined" ? window.location.origin : "";
    const absUrl = (u?: string) => (!u ? "（未设置）" : /^https?:\/\//i.test(u) ? u : `${origin}${u}`);

    const lines: string[] = [
        `# MeiyeAI 多平台视频分发素材包`,
        ``,
        `- 导出时间：${new Date().toLocaleString("zh-CN")}`,
        `- 视频素材：${asset.title || asset.assetId}（时长 ${Math.round(asset.duration || 0)}s · ${asset.width || 0}×${asset.height || 0}）`,
        `- 视频文件地址：${absUrl(asset.videoUrl)}`,
        `- 竖版 3:4 封面：${absUrl(portraitCoverUrl || asset.coverUrl)}`,
        `- 横版 16:9 封面：${absUrl(landscapeCoverUrl || portraitCoverUrl || asset.coverUrl)}`,
    ];
    if (visualSummary) {
        lines.push(`- AI 视频画面摘要：${visualSummary}`);
    }
    lines.push(``, `---`, ``);

    for (const pid of selectedPlatforms) {
        const cap = platformMap.get(pid);
        const form = formsByPlatform[pid];
        if (!cap || !form) continue;
        const ratio = platformPreferredCoverRatio(cap);
        const tagLine = (form.hashtags || []).map((t) => `#${t.replace(/^#/, "")}`).join(" ");
        lines.push(`## ${cap.name}（推荐封面比例 ${ratio}）`);
        if (cap.creatorUploadUrl) {
            lines.push(`- 官方发布后台：${cap.creatorUploadUrl}`);
        }
        if (form.recommendedPublishTime) {
            lines.push(`- 建议发布时段：${form.recommendedPublishTime}`);
        }
        if (form.coverTitle) {
            lines.push(`- 推荐封面大字：${form.coverTitle}`);
        }
        lines.push(`- 绑定封面链接：${absUrl(form.coverUrl)}`);
        if (form.title) {
            lines.push(``, `### 标题`, form.title);
        }
        lines.push(``, `### 正文与话题`, [form.description, tagLine].filter(Boolean).join("\n\n"), ``, `---`, ``);
    }

    const blob = new Blob([lines.join("\n")], { type: "text/markdown;charset=utf-8" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    const safeName = (asset.title || "marketing-package").replace(/[\\/:*?"<>|\s]+/g, "-").slice(0, 32);
    a.href = url;
    a.download = `MeiyeAI-素材包-${safeName}.md`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    window.setTimeout(() => URL.revokeObjectURL(url), 1500);
}
