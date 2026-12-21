import { currentLocale, translate } from "@/i18n";
import { inspectingPreview, isReplacement, previewOutput, replacementVerdict } from "@/pages/ecommerce/video/replication-verdict";
import { canCancelVideoGeneration, isActiveProject, isVideoGenerationStopped, VIDEO_SUBMITTING_STAGE } from "@/pages/ecommerce/video/use-ecommerce-video";
import type { ReplaceKind } from "@/pages/ecommerce/video/video-kinds";
import { resourceFileUrl } from "@/services/api/resources";
import type { VideoReplicationOutput, VideoReplicationProject } from "@/services/api/video-replication";

export type WorkFilterKey = "all" | "queued" | "running" | "done" | "failed";
export type WorkVisualStatus = "queued" | "running" | "done" | "failed";
export type WorkCategoryKey = "all" | "alien-science" | "drama" | "pain-test" | "seed-spoken" | "other";
export type WorkRatioFilterKey = "all" | "9:16" | "16:9";

export const WORK_CATEGORY_META: Record<Exclude<WorkCategoryKey, "all">, { label: string; tip: string }> = {
    "alien-science": { label: "外星人科普", tip: "外星观察员全息扫描、缩微/巨物科普带货作品" },
    drama: { label: "短剧带货", tip: "反转短剧、古装/武侠/宫斗/穿越剧情带货作品" },
    "pain-test": { label: "痛点实测", tip: "痛点演示、红黑榜暴力实测、源头工厂与避坑作品" },
    "seed-spoken": { label: "种草口播", tip: "达人口播、场景种草、开箱体验与好物分享作品" },
    other: { label: "其他创作", tip: "自由创作或未归类视频作品" },
};

export function resolveWorkCategory(project: VideoReplicationProject): Exclude<WorkCategoryKey, "all"> {
    const rawCat = project.parameters.workCategory;
    if (rawCat === "alien-science" || rawCat === "drama" || rawCat === "pain-test" || rawCat === "seed-spoken" || rawCat === "other") {
        return rawCat;
    }
    const choices = project.parameters.viral?.studioChoices;
    if (choices) {
        if (choices.style === "science-commerce" || choices.skill === "science-commerce" || choices.template === "alien-science-commerce" || choices.creative === "alien-science-commerce") {
            return "alien-science";
        }
        for (const id of [choices.template, choices.creative]) {
            if (!id) continue;
            if (["retro-wuxia", "palace-product", "cultivation-object", "ancient-absurd-commerce", "time-crossing", "ceo-drama", "republic-spy", "sweet-gift", "apocalypse-pitch", "story"].includes(id) || /drama|wuxia|palace/i.test(id)) {
                return "drama";
            }
            if (["douyin-hardcore-test", "factory-source-direct", "anti-pitfall-spoken", "immersive-asmr-sell", "red-black-compare"].includes(id)) {
                return "pain-test";
            }
            if (["daily-vlog", "product-pov-talk", "micro-world-real-sell"].includes(id)) {
                return "seed-spoken";
            }
        }
    }
    const format = project.parameters.viral?.format;
    if (format === "drama-commerce") return "drama";
    if (format === "pain-solve" || format === "demo") return "pain-test";
    if (format === "talking-sell" || format === "scene-seed" || format === "lifestyle" || format === "promo" || format === "store-discover") return "seed-spoken";

    // Fallback for historical output projects created before workCategory was persisted.
    const text = `${project.title || ""} ${project.prompt || ""}`;
    if (/外星|星际|观察员|观测员|碳基|全息科普/.test(text)) return "alien-science";
    if (/短剧|武侠|贵妃|宫斗|仙途|修仙|霸总|穿越|甜宠|安抚|民国|神驹|赤影|皇帝|王爷|皇后/.test(text)) return "drama";
    if (/实测|痛点|红黑榜|避坑|工厂|对比|测评|遛娃|演示|除污|刷锅/.test(text)) return "pain-test";
    if (/口播|种草|开箱|好物|vlog|探店|穿搭|囤货/i.test(text)) return "seed-spoken";
    return "other";
}

const KIND_LABEL_KEYS: Record<ReplaceKind, string> = {
    model: "model",
    clothing: "clothing",
    face: "face",
    background: "background",
    product: "product",
    "precise-product": "preciseProduct",
    "precise-person": "precisePerson",
    combination: "combination",
};

export const SEGMENT_FAILURE_REASONS: Record<string, string> = {
    review: "模型服务未通过本段内容的安全审核，请检查本段提示词和参考素材。",
    text_review: "本段提示词未通过安全审核，请调整涉及审核的内容。",
    image_review: "本段图片素材未通过安全审核，请检查参考图和上一段尾帧。",
    video_review: "本段参考视频未通过安全审核，请检查参考视频。",
    audio_review: "本段参考音频未通过安全审核，请检查参考音频。",
    output_review: "本段生成视频未通过安全审核，请调整本段描述。",
    portrait: "模型服务因疑似真人形象拒绝生成，请检查肖像素材及授权。",
    tail_frame: "无法读取上一段尾帧，请重试本段。",
    credits: "可用积分不足，请检查余额后重试。",
    temporary: "模型服务暂时不可用，请稍后重试。",
    upstream_result_missing: "上游已完成生成但地址回传异常，点击「找回并继续」可直接取回本段并继续生成。",
    unknown: "模型未能完成本段生成，可调整提示词后重试。",
};

export function segmentBillingNote(failure: NonNullable<NonNullable<VideoReplicationProject["viralRecovery"]>["failure"]>) {
    if (failure.billingStatus === "refunded") return failure.refundCredits ? `本段已退回 ${failure.refundCredits.toLocaleString(currentLocale())} 积分` : "本段费用已退回";
    if (failure.billingStatus === "not_charged") return "本次提交未扣积分";
    if (failure.billingStatus === "settled") return "本段费用已结算";
    return "本段费用正在核对";
}

export function resolveProjectOutput(project: VideoReplicationProject): VideoReplicationOutput | undefined {
    return inspectingPreview(project) || previewOutput(project) || project.outputs?.find((item) => Boolean(item.resourceId));
}

export function resolveWorkStatus(project: VideoReplicationProject): WorkVisualStatus {
    const output = resolveProjectOutput(project);
    if (isVideoGenerationStopped(project)) {
        return isActiveProject(project) ? "running" : output?.resourceId ? "done" : "failed";
    }
    if (isActiveProject(project)) {
        const hasRunningRun = project.runs.some((run) => run.status === "running");
        const hasCompletedSegment = Boolean(project.viralRecovery?.completed?.length);
        if (project.status === "analyzing" || (!hasRunningRun && !hasCompletedSegment && project.status !== "composing" && project.runs.every((run) => run.status === "queued" || run.status === "submitting"))) {
            return project.status === "generating" ? "running" : "queued";
        }
        return "running";
    }
    // 只要已经生成出真实视频文件（output.resourceId 存在），直接归为已完成/生成成功，不再因自动复核警告标为生成失败
    if (output?.resourceId) return "done";
    if (project.status === "failed") return "failed";
    if (project.status === "analyzed" && project.paused && project.execution && !project.execution.approved) return "queued";
    if (project.error) return "failed";
    if (project.parameters.auto && project.paused && project.pauseReason) return "failed";
    return "queued";
}

export function isWorkDownloadable(project: VideoReplicationProject) {
    const output = resolveProjectOutput(project);
    const status = resolveWorkStatus(project);
    return Boolean(output?.resourceId && status === "done");
}

export function workKindLabel(project: VideoReplicationProject) {
    const mode = project.parameters.replaceMode;
    if (project.parameters.viralSource) return "视频创作";
    if (!mode) return translate("ecommerceVideo.results.kind.hot");
    return mode === "model" && project.title.startsWith("跳舞") ? translate("ecommerceVideo.kinds.dance.label") : translate(`ecommerceVideo.results.kind.${KIND_LABEL_KEYS[mode] || "product"}`);
}

export function formatWorkTime(value: string) {
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return "";
    const today = new Date();
    const time = date.toLocaleTimeString(currentLocale(), { hour: "2-digit", minute: "2-digit" });
    return date.toDateString() === today.toDateString() ? `今天 ${time}` : `${date.getMonth() + 1}/${date.getDate()} ${time}`;
}

export function formatDurationSeconds(seconds?: number) {
    if (!seconds || !Number.isFinite(seconds) || seconds <= 0) return "";
    const total = Math.round(seconds);
    return `${String(Math.floor(total / 60)).padStart(2, "0")}:${String(total % 60).padStart(2, "0")}`;
}

export function formatDurationMs(ms?: number) {
    if (!ms || !Number.isFinite(ms) || ms <= 0) return "";
    return formatDurationSeconds(ms / 1000);
}

export function resolveProjectAspect(project: VideoReplicationProject): { ratioText: string; cssAspect: string; isLandscape: boolean } {
    const ratio = project.parameters.ratio || "9:16";
    const [w, h] = ratio.split(":").map(Number);
    if (w > 0 && h > 0) {
        return { ratioText: ratio, cssAspect: `${w} / ${h}`, isLandscape: w / h >= 1.2 };
    }
    const refVideo = project.assets.find((asset) => asset.category === "reference_video" && asset.width > 0 && asset.height > 0);
    if (refVideo) {
        return { ratioText: `${refVideo.width}:${refVideo.height}`, cssAspect: `${refVideo.width} / ${refVideo.height}`, isLandscape: refVideo.width / refVideo.height >= 1.2 };
    }
    return { ratioText: "9:16", cssAspect: "9 / 16", isLandscape: false };
}

export function resolveProjectPosterImage(project: VideoReplicationProject): string {
    if (project.coverResourceId) return resourceFileUrl(project.coverResourceId);
    const imageAsset = project.assets.find((asset) => asset.resourceId && asset.category.endsWith("_image"));
    return imageAsset ? resourceFileUrl(imageAsset.resourceId) : "";
}

export function resolveProjectReferenceVideo(project: VideoReplicationProject) {
    return project.assets.find((asset) => asset.category === "reference_video" && asset.isPrimary) || project.assets.find((asset) => asset.category === "reference_video");
}

export function resolveWorkStageText(project: VideoReplicationProject): string {
    const status = resolveWorkStatus(project);
    if (status === "done") return "生成成功";
    if (status === "failed") {
        const segFailure = project.viralRecovery?.failure;
        if (segFailure) return `第 ${segFailure.number} 段未完成`;
        if (isVideoGenerationStopped(project)) return "已停止生成";
        return "未完成";
    }
    const recovery = project.viralRecovery;
    if (project.status === "composing") return project.stage || "正在合成成片";
    if (recovery && recovery.total > 1) {
        const done = recovery.completed?.length || 0;
        return `${project.stage && project.stage !== "完整视频已完成" ? project.stage : "正在生成视频"} · ${done}/${recovery.total} 段`;
    }
    if (project.paused && project.execution && !project.execution.approved) return "方案已就绪，正在提交生成";
    if (project.stage && project.stage !== VIDEO_SUBMITTING_STAGE && project.stage !== "完整视频已完成") {
        return /等待确认/.test(project.stage) ? "方案已就绪，正在提交生成" : project.stage;
    }
    return status === "queued" ? "排队准备中" : "正在生成视频";
}

export function resolveWorkFailureReason(project: VideoReplicationProject): string {
    const segFailure = project.viralRecovery?.failure;
    if (segFailure) {
        const base = SEGMENT_FAILURE_REASONS[segFailure.reason] ?? SEGMENT_FAILURE_REASONS.unknown;
        return `${base}（${segmentBillingNote(segFailure)}）`;
    }
    const output = previewOutput(project);
    const verdict = output ? replacementVerdict(project, output) : undefined;
    if (verdict) return typeof verdict === "string" ? verdict : "替换效果未通过自动质检，可查看核对详情";
    if (isVideoGenerationStopped(project)) return project.pauseReason || "任务已手动停止";
    return project.error || project.pauseReason || output?.error || "生成未完成，请检查素材或重试";
}

export function formatSpentCredits(credits?: number) {
    if (!credits || credits <= 0) return "";
    return `${credits.toLocaleString(currentLocale(), { maximumFractionDigits: 2 })} 积分`;
}

export { canCancelVideoGeneration, inspectingPreview, isActiveProject, isReplacement, isVideoGenerationStopped, previewOutput, replacementVerdict };
