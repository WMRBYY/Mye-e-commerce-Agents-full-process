import { Dropdown } from "antd";
import { CheckCircle2, Columns2, Download, Megaphone, Pencil, RefreshCw, ShieldAlert, Upload, X } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useNavigate } from "react-router";

import { openMarketingPublish } from "@/lib/marketing-navigation";

import { ModelPicker } from "@/components/model-picker";
import {
    buildProjectPromptMentions,
    VideoPromptMediaLightbox,
    VideoPromptMentionChip,
    VideoPromptMentionText,
    type VideoPromptMentionItem,
} from "@/components/video-prompt-mention-text";
import { PublishVideoDialog } from "@/pages/ecommerce/video/publish-video-dialog";
import { ReplicationOutputReview } from "@/pages/ecommerce/video/replication-output-review";
import type { EcommerceVideoState } from "@/pages/ecommerce/video/use-ecommerce-video";
import { logicalModelIDForConfig, modelDisplayName, modelOptionName, resolveModelChannel } from "@/stores/use-config-store";
import { resourceFileUrl } from "@/services/api/resources";
import { downloadVideoReplicationComparison, type VideoReplicationProject } from "@/services/api/video-replication";
import { downloadBrowserMedia } from "@/services/browser-download";
import {
    formatDurationMs,
    formatSpentCredits,
    formatWorkTime,
    isReplacement,
    isWorkDownloadable,
    resolveProjectOutput,
    resolveProjectReferenceVideo,
    resolveWorkFailureReason,
    resolveWorkStageText,
    resolveWorkStatus,
    workKindLabel,
} from "../components/video-work-helpers";

function reviewDimensionLabel(dim: string) {
    switch (dim) {
        case "background":
            return "背景残留";
        case "operation":
            return "操作准确";
        case "product":
            return "商品结构";
        case "continuity":
            return "衔接连贯";
        case "story":
            return "剧情";
        case "sound":
            return "声音";
        default:
            return "画面";
    }
}

function productionModeLabel(mode?: string) {
    if (mode === "real_clip_bg_replace") return "实拍换背景";
    if (mode === "reference_driven") return "参考驱动";
    if (mode === "ai_original") return "AI原创";
    return "";
}

function resolveIssueSegmentIndex(issue: { segmentIndex?: number; start: number; end: number }, shots: VideoReplicationProject["storyboard"] extends { shots: infer S } | undefined ? S : never): number {
    if (issue.segmentIndex && issue.segmentIndex >= 1 && issue.segmentIndex <= shots.length) return issue.segmentIndex;
    if (shots.length === 0) return 0;
    const mid = (issue.start + issue.end) / 2;
    let cursor = 0;
    for (let i = 0; i < shots.length; i++) {
        const dur = Math.max(1, shots[i]?.durationSec || 1);
        if (mid >= cursor && mid <= cursor + dur) return i + 1;
        cursor += dur;
    }
    return shots.length;
}

export function VideoWorkDetailModal({ project, state, open, onClose, onEdit }: { project: VideoReplicationProject | null; state: EcommerceVideoState; open: boolean; onClose: () => void; onEdit: (project: VideoReplicationProject) => void }) {
    const navigate = useNavigate();
    const videoRef = useRef<HTMLVideoElement>(null);
    const [publishing, setPublishing] = useState(false);
    const [reviewOpen, setReviewOpen] = useState(false);
    const [downloading, setDownloading] = useState<"video" | "comparison" | null>(null);
    const [downloadError, setDownloadError] = useState("");
    const [selectedSegment, setSelectedSegment] = useState<number>(0);
    const [previewMedia, setPreviewMedia] = useState<VideoPromptMentionItem | null>(null);
    const [fixingIssueIdx, setFixingIssueIdx] = useState<number | null>(null);
    const [fixPrompt, setFixPrompt] = useState("");
    const [fixModel, setFixModel] = useState("");
    const [fixSubmitting, setFixSubmitting] = useState(false);
    const [fixError, setFixError] = useState("");
    const abortRef = useRef<AbortController | null>(null);
    const mentions = useMemo(() => buildProjectPromptMentions(project), [project]);

    useEffect(() => {
        setSelectedSegment(0);
        setDownloadError("");
        setPreviewMedia(null);
        setFixingIssueIdx(null);
        setFixPrompt("");
        setFixModel("");
        setFixError("");
        setFixSubmitting(false);
    }, [project?.id, open]);

    useEffect(() => {
        if (!open) {
            videoRef.current?.pause();
            abortRef.current?.abort();
        }
    }, [open]);

    useEffect(() => {
        if (!open) return;
        const onKeyDown = (event: KeyboardEvent) => {
            if (event.key === "Escape" && !publishing && !reviewOpen && !previewMedia) {
                event.preventDefault();
                onClose();
            }
        };
        document.addEventListener("keydown", onKeyDown);
        return () => document.removeEventListener("keydown", onKeyDown);
    }, [open, onClose, publishing, reviewOpen, previewMedia]);

    if (!open || !project) return null;

    const output = resolveProjectOutput(project);
    const status = resolveWorkStatus(project);
    const referenceVideo = resolveProjectReferenceVideo(project);
    const completedSegments = project.viralRecovery?.completed || [];
    const activeSegmentObj = selectedSegment > 0 ? completedSegments.find((seg) => seg.number === selectedSegment) : undefined;
    const activeVideoResourceId = activeSegmentObj?.resourceId || output?.resourceId || referenceVideo?.resourceId || "";
    const downloadable = isWorkDownloadable(project) && Boolean(output?.resourceId);
    const imageAssets = project.assets.filter((asset) => asset.resourceId && asset.category.endsWith("_image"));
    const audioAssets = project.assets.filter((asset) => asset.resourceId && asset.category === "voice_audio");
    const creativeCheck = output?.quality?.creative;
    const shots = project.storyboard?.shots || [];
    const viralScripts = project.analysis?.viral?.batches?.flatMap((batch) => batch.scripts) || [];
    const latestScript = viralScripts.at(-1);

    const handleDownload = async (mode: "video" | "comparison") => {
        if (!downloadable || !output || downloading) return;
        const controller = new AbortController();
        abortRef.current = controller;
        setDownloading(mode);
        setDownloadError("");
        try {
            if (mode === "video") {
                await downloadBrowserMedia({
                    storageKey: `resource:${output.resourceId}`,
                    fileName: `${(project.title || "视频作品").replace(/[\\/:*?"<>|]/g, "-")}.mp4`,
                });
            } else {
                await downloadVideoReplicationComparison(project.id, output.id, controller.signal);
            }
        } catch (error) {
            if (!controller.signal.aborted) {
                setDownloadError(error instanceof Error ? error.message : "视频下载失败，请稍后重试");
            }
        } finally {
            abortRef.current = null;
            setDownloading(null);
        }
    };

    const specs = [
        project.parameters.modelLabel || project.parameters.model,
        project.parameters.ratio,
        project.parameters.resolution ? project.parameters.resolution.toUpperCase() : "",
        output?.durationMs ? formatDurationMs(output.durationMs) : project.parameters.targetSeconds ? `${project.parameters.targetSeconds}秒` : "",
        project.parameters.generateAudio ? "有声" : "静音",
    ].filter(Boolean);

    return createPortal(
        <>
            <div className="swb-drawer-scrim" onClick={onClose} aria-hidden="true" />
            <div
                role="dialog"
                aria-modal="true"
                aria-label={project.title || "视频作品详情"}
                className="swb-scope"
                style={{
                    position: "fixed",
                    inset: 0,
                    zIndex: 1170,
                    display: "grid",
                    placeItems: "center",
                    padding: 24,
                    pointerEvents: "none",
                }}
            >
                <div className="swb-detail-modal" style={{ width: "min(1260px, calc(100vw - 36px))", pointerEvents: "auto", border: "1px solid var(--swb-border-strong)" }}>
                    <div className="swb-detail-player">
                        {activeVideoResourceId ? (
                            <div className="swb-detail-video-stage">
                                <video ref={videoRef} key={activeVideoResourceId} src={resourceFileUrl(activeVideoResourceId)} controls autoPlay playsInline preload="metadata" />
                            </div>
                        ) : (
                            <div className="swb-empty-state">
                                <strong>{resolveWorkStageText(project)}</strong>
                                {status === "failed" ? <span>{resolveWorkFailureReason(project)}</span> : null}
                            </div>
                        )}

                        {completedSegments.length > 1 ? (
                            <div style={{ display: "flex", gap: 6, flexWrap: "wrap", marginTop: 12 }}>
                                <button type="button" className={`swb-btn${selectedSegment === 0 ? " is-active" : ""}`} disabled={!output?.resourceId} onClick={() => setSelectedSegment(0)}>
                                    完整成片
                                </button>
                                {completedSegments.map((seg) => (
                                    <button key={seg.number} type="button" className={`swb-btn${selectedSegment === seg.number ? " is-active" : ""}`} onClick={() => setSelectedSegment(seg.number)}>
                                        第 {seg.number} 段
                                    </button>
                                ))}
                            </div>
                        ) : null}
                    </div>

                    <div className="swb-detail-info">
                        <header className="swb-detail-head">
                            <div style={{ minWidth: 0 }}>
                                <h3>{project.title || workKindLabel(project)}</h3>
                                <small>
                                    {workKindLabel(project)} · {formatWorkTime(project.createdAt)}
                                    {project.spentCredits > 0 ? ` · 消耗 ${formatSpentCredits(project.spentCredits)}` : ""}
                                </small>
                            </div>
                            <button type="button" className="swb-icon-btn" aria-label="关闭详情" onClick={onClose}>
                                <X className="size-4" />
                            </button>
                        </header>

                        <div className="swb-detail-body">
                            <div className="swb-detail-block">
                                <h4>任务状态与生成参数</h4>
                                <div className="swb-detail-specs">
                                    <span className="swb-status-pill" data-status={status}>
                                        {resolveWorkStageText(project)}
                                    </span>
                                    {specs.map((item) => (
                                        <span key={item}>{item}</span>
                                    ))}
                                    {project.spentCredits > 0 ? <span>{formatSpentCredits(project.spentCredits)}</span> : null}
                                </div>
                            </div>

                            {status === "failed" ? (
                                <div className="swb-detail-block">
                                    <h4>失败原因</h4>
                                    <p style={{ color: "var(--swb-danger)" }}>{resolveWorkFailureReason(project)}</p>
                                </div>
                            ) : null}

                            {project.prompt ? (
                                <div className="swb-detail-block">
                                    <h4>原始创作提示词</h4>
                                    <p>
                                        <VideoPromptMentionText text={project.prompt} lookup={mentions.lookup} onPreview={setPreviewMedia} />
                                    </p>
                                </div>
                            ) : null}

                            {mentions.orderedImages.length > 0 || mentions.orderedVideos.length > 0 || mentions.orderedAudios.length > 0 ? (
                                <div className="swb-detail-block">
                                    <h4>参考素材</h4>
                                    {mentions.orderedImages.length > 0 ? (
                                        <div className="swb-detail-thumbs">
                                            {mentions.orderedImages.map((item) => (
                                                <button
                                                    key={item.assetId || item.label}
                                                    type="button"
                                                    className="swb-detail-thumb-btn"
                                                    title={item.name ? `${item.label} · ${item.name}` : item.label}
                                                    aria-label={`预览 ${item.name ? `${item.label} · ${item.name}` : item.label}`}
                                                    onClick={() => setPreviewMedia(item)}
                                                >
                                                    <img
                                                        src={item.thumbUrl || item.mediaUrl}
                                                        alt={item.name || item.label}
                                                        loading="lazy"
                                                        onError={(event) => {
                                                            if (item.mediaUrl && event.currentTarget.src !== new URL(item.mediaUrl, window.location.origin).href) {
                                                                event.currentTarget.src = item.mediaUrl;
                                                            }
                                                        }}
                                                    />
                                                    <span className="swb-detail-thumb-badge">{item.label}</span>
                                                </button>
                                            ))}
                                        </div>
                                    ) : null}
                                    {mentions.orderedVideos.length > 0 || mentions.orderedAudios.length > 0 ? (
                                        <div className="swb-detail-media-chips" style={{ marginTop: mentions.orderedImages.length > 0 ? 8 : 0 }}>
                                            {mentions.orderedVideos.map((video) => (
                                                <VideoPromptMentionChip key={video.assetId || video.label} item={video} onPreview={setPreviewMedia} />
                                            ))}
                                            {mentions.orderedAudios.map((audio) => (
                                                <VideoPromptMentionChip key={audio.assetId || audio.label} item={audio} onPreview={setPreviewMedia} />
                                            ))}
                                        </div>
                                    ) : null}
                                </div>
                            ) : null}

                            {latestScript ? (
                                <div className="swb-detail-block">
                                    <h4>剧本与分镜信息</h4>
                                    <p style={{ fontWeight: 500, marginBottom: 8 }}>{latestScript.title}</p>
                                    {latestScript.shots?.length ? (
                                        <ul className="swb-detail-shots">
                                            {latestScript.shots.map((shot, idx) => (
                                                <li key={idx}>
                                                    <strong>
                                                        镜头 {idx + 1} · {shot.start}–{shot.end}s
                                                    </strong>
                                                    <div>
                                                        <VideoPromptMentionText text={shot.visual} lookup={mentions.lookup} onPreview={setPreviewMedia} />
                                                    </div>
                                                    {shot.voiceover ? (
                                                        <div style={{ color: "var(--swb-text-2)", marginTop: 3 }}>
                                                            台词：<VideoPromptMentionText text={shot.voiceover} lookup={mentions.lookup} onPreview={setPreviewMedia} />
                                                        </div>
                                                    ) : null}
                                                </li>
                                            ))}
                                        </ul>
                                    ) : null}
                                </div>
                            ) : shots.length > 0 ? (
                                <div className="swb-detail-block">
                                    <h4>分镜信息（{shots.length} 镜）</h4>
                                    <ul className="swb-detail-shots">
                                        {shots.map((shot, idx) => (
                                            <li key={shot.id || idx}>
                                                <strong style={{ display: "flex", alignItems: "center", gap: 6, flexWrap: "wrap" }}>
                                                    <span>{[`镜头 ${idx + 1}`, shot.durationSec ? `${shot.durationSec}s` : "", shot.title || ""].filter(Boolean).join(" · ")}</span>
                                                    {productionModeLabel(shot.productionMode) ? (
                                                        <span
                                                            style={{
                                                                fontSize: 11,
                                                                fontWeight: 500,
                                                                padding: "1px 6px",
                                                                borderRadius: 999,
                                                                border: "1px solid var(--swb-border-strong)",
                                                                color: shot.productionMode === "real_clip_bg_replace" ? "var(--swb-accent)" : "var(--swb-text-2)",
                                                            }}
                                                        >
                                                            {productionModeLabel(shot.productionMode)}
                                                        </span>
                                                    ) : null}
                                                </strong>
                                                <div>
                                                    <VideoPromptMentionText text={shot.action || shot.scene || shot.prompt || ""} lookup={mentions.lookup} onPreview={setPreviewMedia} />
                                                </div>
                                                {shot.voiceover ? (
                                                    <div style={{ color: "var(--swb-text-2)", marginTop: 3 }}>
                                                        台词：<VideoPromptMentionText text={shot.voiceover} lookup={mentions.lookup} onPreview={setPreviewMedia} />
                                                    </div>
                                                ) : null}
                                            </li>
                                        ))}
                                    </ul>
                                </div>
                            ) : null}

                            {creativeCheck ? (
                                <div className="swb-detail-block">
                                    <h4>成片核对详情</h4>
                                    <div style={{ display: "flex", alignItems: "center", gap: 6, marginBottom: 6, fontSize: 13 }}>
                                        {creativeCheck.status === "passed" ? <CheckCircle2 className="size-4" style={{ color: "var(--swb-accent)" }} /> : <ShieldAlert className="size-4" style={{ color: "var(--swb-warn)" }} />}
                                        <strong>{creativeCheck.status === "passed" ? "成片内容检查通过" : creativeCheck.status === "deviated" ? "发现待核对片段" : "成片内容待核实"}</strong>
                                    </div>
                                    <p style={{ color: "var(--swb-text-2)" }}>
                                        <VideoPromptMentionText text={creativeCheck.detail} lookup={mentions.lookup} onPreview={setPreviewMedia} />
                                    </p>
                                    {creativeCheck.issues?.length ? (
                                        <ul className="swb-detail-shots" style={{ marginTop: 8 }}>
                                            {creativeCheck.issues.map((issue, index) => {
                                                const isCritical = issue.severity === "critical" || (!issue.severity && (issue.dimension === "product" || issue.dimension === "operation" || issue.dimension === "background"));
                                                const segNum = resolveIssueSegmentIndex(issue, shots);
                                                const targetShot = segNum > 0 ? shots[segNum - 1] : undefined;
                                                const isFixing = fixingIssueIdx === index;
                                                return (
                                                    <li key={index}>
                                                        <strong style={{ display: "flex", alignItems: "center", gap: 6, flexWrap: "wrap" }}>
                                                            <span>
                                                                {issue.start}–{issue.end} 秒 · {reviewDimensionLabel(issue.dimension)}
                                                            </span>
                                                            <span
                                                                style={{
                                                                    fontSize: 11,
                                                                    fontWeight: 500,
                                                                    padding: "1px 6px",
                                                                    borderRadius: 999,
                                                                    border: `1px solid ${isCritical ? "color-mix(in srgb, var(--swb-danger) 50%, transparent)" : "color-mix(in srgb, var(--swb-warn) 50%, transparent)"}`,
                                                                    color: isCritical ? "var(--swb-danger)" : "var(--swb-warn)",
                                                                }}
                                                            >
                                                                {isCritical ? "严重偏差" : "建议优化"}
                                                            </span>
                                                        </strong>
                                                        <div>
                                                            策划：<VideoPromptMentionText text={issue.expected} lookup={mentions.lookup} onPreview={setPreviewMedia} />
                                                        </div>
                                                        <div>
                                                            成片：<VideoPromptMentionText text={issue.observed} lookup={mentions.lookup} onPreview={setPreviewMedia} />
                                                        </div>
                                                        <div style={{ color: "var(--swb-text-2)" }}>
                                                            建议：<VideoPromptMentionText text={issue.suggestion} lookup={mentions.lookup} onPreview={setPreviewMedia} />
                                                        </div>
                                                        {status === "done" && creativeCheck.status === "deviated" && targetShot ? (
                                                            <div style={{ marginTop: 8 }}>
                                                                {!isFixing ? (
                                                                    <button
                                                                        type="button"
                                                                        className="swb-btn"
                                                                        style={{ height: 28, fontSize: 12 }}
                                                                        onClick={() => {
                                                                            setFixingIssueIdx(index);
                                                                            setFixError("");
                                                                            const basePrompt = (targetShot.prompt || "").trim();
                                                                            setFixPrompt(issue.suggestion ? `${basePrompt}\n修正要求：${issue.suggestion}`.trim() : basePrompt);
                                                                        }}
                                                                    >
                                                                        <RefreshCw className="size-3" />
                                                                        <span>局部修正重做第 {segNum} 段</span>
                                                                    </button>
                                                                ) : (
                                                                    <div style={{ display: "flex", flexDirection: "column", gap: 6, padding: 8, borderRadius: 8, border: "1px solid var(--swb-border-strong)", background: "rgba(255,255,255,0.03)" }}>
                                                                        <textarea
                                                                            aria-label={`第 ${segNum} 段修正提示词`}
                                                                            rows={4}
                                                                            value={fixPrompt}
                                                                            disabled={fixSubmitting}
                                                                            onChange={(e) => setFixPrompt(e.target.value)}
                                                                            style={{ width: "100%", borderRadius: 6, padding: 8, fontSize: 12, background: "transparent", border: "1px solid var(--swb-border)", color: "var(--swb-text)" }}
                                                                        />
                                                                        <div style={{ display: "flex", alignItems: "center", gap: 6, flexWrap: "wrap" }}>
                                                                            <small style={{ color: "var(--swb-text-2)", fontSize: 11.5 }}>可选换模型重跑该段：</small>
                                                                            <ModelPicker
                                                                                config={state.config}
                                                                                capability="video"
                                                                                value={fixModel || state.selectedModel}
                                                                                onChange={setFixModel}
                                                                                modelFilter={state.systemModel}
                                                                                closeOnSelect
                                                                                className="creation-model-picker"
                                                                                variant="creation"
                                                                                showSelectedPrice={false}
                                                                                showOptionPrices
                                                                                placeholder="沿用原模型"
                                                                            />
                                                                        </div>
                                                                        <small style={{ color: "var(--swb-text-2)", fontSize: 11.5 }}>
                                                                            仅重做第 {segNum} 段，按单段计费，未确认不扣费（完成后自动重新拼接）
                                                                        </small>
                                                                        {fixError ? (
                                                                            <p role="alert" style={{ margin: 0, fontSize: 12, color: "var(--swb-danger)" }}>
                                                                                {fixError}
                                                                            </p>
                                                                        ) : null}
                                                                        <div style={{ display: "flex", gap: 6 }}>
                                                                            <button
                                                                                type="button"
                                                                                className="swb-btn is-active"
                                                                                style={{ height: 28, fontSize: 12 }}
                                                                                disabled={fixSubmitting || !fixPrompt.trim()}
                                                                                onClick={async () => {
                                                                                    if (fixSubmitting) return;
                                                                                    setFixSubmitting(true);
                                                                                    setFixError("");
                                                                                    try {
                                                                                        const chosenModel = fixModel || "";
                                                                                        const logicalModelId = chosenModel ? logicalModelIDForConfig({ ...state.config, model: chosenModel }) || undefined : undefined;
                                                                                        await state.retrySegment(project, fixPrompt.trim(), {
                                                                                            shotId: targetShot.id,
                                                                                            attemptId: `fix-${targetShot.id}-${Date.now()}`,
                                                                                            allowCompleted: true,
                                                                                            ...(chosenModel
                                                                                                ? {
                                                                                                      model: modelOptionName(chosenModel),
                                                                                                      logicalModelId,
                                                                                                      channelId: logicalModelId ? undefined : resolveModelChannel(state.config, chosenModel)?.id,
                                                                                                      modelLabel: modelDisplayName(state.config, chosenModel),
                                                                                                  }
                                                                                                : {}),
                                                                                        });
                                                                                        onClose();
                                                                                    } catch (err) {
                                                                                        setFixError(err instanceof Error ? err.message : "局部修正提交失败，请稍后重试");
                                                                                    } finally {
                                                                                        setFixSubmitting(false);
                                                                                    }
                                                                                }}
                                                                            >
                                                                                <span>{fixSubmitting ? "提交中…" : "确认局部修正"}</span>
                                                                            </button>
                                                                            <button type="button" className="swb-btn" style={{ height: 28, fontSize: 12 }} disabled={fixSubmitting} onClick={() => setFixingIssueIdx(null)}>
                                                                                取消
                                                                            </button>
                                                                        </div>
                                                                    </div>
                                                                )}
                                                            </div>
                                                        ) : null}
                                                    </li>
                                                );
                                            })}
                                        </ul>
                                    ) : null}
                                </div>
                            ) : null}

                            {downloadError ? (
                                <p role="alert" style={{ margin: 0, fontSize: 12.5, color: "var(--swb-danger)" }}>
                                    {downloadError}
                                </p>
                            ) : null}
                        </div>

                        <footer className="swb-detail-foot">
                            {output && isReplacement(project) ? (
                                <button type="button" className="swb-btn" onClick={() => setReviewOpen(true)}>
                                    核对替换效果
                                </button>
                            ) : null}
                            {status === "done" && output ? (
                                <>
                                    <button
                                        type="button"
                                        className="swb-btn"
                                        style={{
                                            background: "var(--swb-accent-soft)",
                                            borderColor: "color-mix(in srgb, var(--swb-accent) 42%, transparent)",
                                            color: "var(--swb-accent)",
                                            fontWeight: 600,
                                        }}
                                        onClick={() => {
                                            onClose();
                                            openMarketingPublish(
                                                navigate,
                                                [output.id ? `vr:${output.id}` : `res:${output.resourceId}`],
                                                { productName: project.title, prompt: project.prompt },
                                            );
                                        }}
                                    >
                                        <Megaphone className="size-3.5" />
                                        <span>多平台发布</span>
                                    </button>
                                    <button type="button" className="swb-btn" onClick={() => setPublishing(true)}>
                                        <Upload className="size-3.5" />
                                        <span>上传作品</span>
                                    </button>
                                </>
                            ) : null}
                            <button
                                type="button"
                                className="swb-btn"
                                onClick={() => {
                                    onEdit(project);
                                    onClose();
                                }}
                            >
                                <Pencil className="size-3.5" />
                                <span>编辑重做</span>
                            </button>
                            <button type="button" className="swb-btn" disabled={status === "running" || status === "queued"} onClick={() => void state.regenerate(project)}>
                                <RefreshCw className="size-3.5" />
                                <span>再次生成</span>
                            </button>
                            {downloadable ? (
                                referenceVideo?.resourceId ? (
                                    <Dropdown
                                        trigger={["click"]}
                                        menu={{
                                            items: [
                                                { key: "video", label: "下载成片视频", icon: <Download className="size-3.5" /> },
                                                { key: "comparison", label: "下载原片对比视频", icon: <Columns2 className="size-3.5" /> },
                                            ],
                                            onClick: ({ key }) => void handleDownload(key === "comparison" ? "comparison" : "video"),
                                        }}
                                    >
                                        <button type="button" className="swb-primary-btn" style={{ height: 38, padding: "0 16px", fontSize: 13.5 }} disabled={Boolean(downloading)}>
                                            <Download className="size-4" />
                                            <span>{downloading ? "准备下载…" : "下载视频"}</span>
                                        </button>
                                    </Dropdown>
                                ) : (
                                    <button type="button" className="swb-primary-btn" style={{ height: 38, padding: "0 16px", fontSize: 13.5 }} disabled={Boolean(downloading)} onClick={() => void handleDownload("video")}>
                                        <Download className="size-4" />
                                        <span>{downloading ? "准备下载…" : "下载视频"}</span>
                                    </button>
                                )
                            ) : null}
                        </footer>
                    </div>
                </div>
            </div>

            {reviewOpen && output ? (
                <ReplicationOutputReview
                    key={output.resourceId}
                    project={project}
                    output={output}
                    onEditPart={async (part) => {
                        if (await state.edit(project, part)) {
                            setReviewOpen(false);
                            onClose();
                        }
                    }}
                    onClose={() => setReviewOpen(false)}
                />
            ) : null}

            {publishing && output && status === "done" ? (
                <PublishVideoDialog
                    source={{
                        resourceId: output.resourceId,
                        title: project.title,
                        model: project.parameters.modelLabel || project.parameters.model,
                        prompt: project.prompt,
                        references: imageAssets.map((asset) => asset.resourceId),
                        referenceVideoId: referenceVideo?.resourceId,
                        referenceCategories: imageAssets.map((asset) => asset.category),
                        replaceMode: project.parameters.replaceMode,
                    }}
                    onClose={() => setPublishing(false)}
                />
            ) : null}

            <VideoPromptMediaLightbox item={previewMedia} onClose={() => setPreviewMedia(null)} />
        </>,
        document.body,
    );
}
