import { AlertTriangle, CheckCircle2, Clock, Send, ShieldAlert, X } from "lucide-react";

import { PlatformBadgeIcon } from "@/pages/marketing/platform-icons";
import type {
    MarketingAccountView,
    MarketingPlatformCapabilities,
    MarketingVideoAsset,
} from "@/services/api/marketing";
import type { ExtensionDetectedSnapshot } from "@/services/marketing-extension-bridge";

export type PreparedConfirmItem = {
    asset: MarketingVideoAsset;
    platform: MarketingPlatformCapabilities;
    account: MarketingAccountView | null;
    title: string;
    description: string;
    hashtags: string[];
    coverUrl: string;
};

export function PublishConfirmModal({
    open,
    submitting,
    items,
    publishMode,
    scheduledAtLocal,
    timezone,
    extensionSnapshot,
    onClose,
    onConfirm,
}: {
    open: boolean;
    submitting: boolean;
    items: PreparedConfirmItem[];
    publishMode: "immediate" | "scheduled";
    scheduledAtLocal: string;
    timezone: string;
    extensionSnapshot: ExtensionDetectedSnapshot;
    onClose: () => void;
    onConfirm: () => void;
}) {
    if (!open) return null;

    const manualConfirmPlatforms = Array.from(
        new Set(items.filter((it) => it.platform.requiresManualConfirm).map((it) => it.platform.name)),
    );
    const browserAssistCount = items.filter((it) => !it.platform.officialApiConfigured && it.platform.supportsBrowserAssist).length;
    const uniqueVideos = Array.from(new Map(items.map((it) => [it.asset.assetId, it.asset])).values());

    return (
        <div className="mkt-modal-backdrop" role="dialog" aria-modal="true" aria-label="确认创建多平台发布任务">
            <div className="mkt-modal" style={{ maxWidth: 780 }}>
                <div className="mkt-modal-head">
                    <div className="flex items-center gap-2.5">
                        <CheckCircle2 className="size-5 text-[var(--mkt-accent)]" />
                        <h3>确认发布任务清单</h3>
                    </div>
                    <button type="button" className="mkt-btn mkt-btn-ghost" disabled={submitting} onClick={onClose}>
                        <X className="size-4" />
                    </button>
                </div>

                <div className="mkt-modal-body flex flex-col gap-4">
                    {/* 关键汇总参数 */}
                    <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
                        <div className="mkt-subcard">
                            <span className="block text-xs text-[var(--mkt-muted)]">待发布视频</span>
                            <strong className="mt-1 block text-sm">{uniqueVideos.length} 支视频</strong>
                        </div>
                        <div className="mkt-subcard">
                            <span className="block text-xs text-[var(--mkt-muted)]">分发子任务</span>
                            <strong className="mt-1 block text-sm">{items.length} 个平台子任务</strong>
                        </div>
                        <div className="mkt-subcard">
                            <span className="block text-xs text-[var(--mkt-muted)]">发布时间</span>
                            <strong className="mt-1 block text-sm">
                                {publishMode === "scheduled" && scheduledAtLocal ? `${scheduledAtLocal.replace("T", " ")}` : "立即分发"}
                            </strong>
                            <span className="text-[11px] text-[var(--mkt-muted)]">{timezone}</span>
                        </div>
                        <div className="mkt-subcard">
                            <span className="block text-xs text-[var(--mkt-muted)]">预计积分消耗</span>
                            <strong className="mt-1 block text-sm text-[var(--mkt-accent-text)]">0 积分</strong>
                            <span className="text-[11px] text-[var(--mkt-muted)]">任务分发不额外扣费</span>
                        </div>
                    </div>

                    {/* 浏览器助手离线提醒 */}
                    {browserAssistCount > 0 && extensionSnapshot.state !== "connected" ? (
                        <div className="mkt-subcard flex items-start gap-2.5 text-xs" style={{ borderColor: "rgba(245,158,11,0.35)" }}>
                            <ShieldAlert className="mt-0.5 size-4 shrink-0 text-amber-400" />
                            <div>
                                <strong className="text-amber-400">当前浏览器助手状态为「{extensionSnapshot.label}」</strong>
                                <p className="mt-0.5 text-[var(--mkt-text-2)]">
                                    任务创建后将真实保存并进入「等待浏览器助手连接（WAITING_DEVICE）」队列；当您启动并关联 MeiyeAI 营销助手后会自动领取执行，不会伪造发布成功。
                                </p>
                            </div>
                        </div>
                    ) : null}

                    {/* 人工确认平台说明 */}
                    {manualConfirmPlatforms.length > 0 ? (
                        <div className="mkt-subcard flex items-start gap-2.5 text-xs">
                            <AlertTriangle className="mt-0.5 size-4 shrink-0 text-[var(--mkt-accent-text)]" />
                            <div>
                                <strong>需人工最终确认的平台：{manualConfirmPlatforms.join("、")}</strong>
                                <p className="mt-0.5 text-[var(--mkt-text-2)]">
                                    浏览器助手将自动流式拉取云端视频、打开官方创作者页面并填写标题、正文、话题与封面，完成后停在确认环节（<code>WAITING_CONFIRM</code>）提醒您核对并点击最终发布。
                                </p>
                            </div>
                        </div>
                    ) : null}

                    {/* 各视频 × 平台快照核对 */}
                    <div className="flex flex-col gap-2.5">
                        <strong className="text-xs text-[var(--mkt-muted)]">各平台独立任务快照（提交后冻结版本，后续编辑草稿不影响已提交任务）</strong>
                        {items.map((it) => (
                            <div key={`${it.asset.assetId}:${it.platform.id}`} className="mkt-subcard flex flex-col gap-2">
                                <div className="flex flex-wrap items-center justify-between gap-2">
                                    <div className="flex items-center gap-2">
                                        <PlatformBadgeIcon platform={it.platform.id} size={24} />
                                        <strong className="text-sm">{it.platform.name}</strong>
                                        <span className="text-xs text-[var(--mkt-muted)]">· 视频：{it.asset.title}</span>
                                    </div>
                                    <div className="flex flex-wrap items-center gap-1.5">
                                        <span className="mkt-badge">
                                            账号：{it.account ? it.account.nickname : "当前浏览器已登录账号"}
                                        </span>
                                        <span className="mkt-badge" data-tone={it.platform.requiresManualConfirm ? "warn" : "accent"}>
                                            {it.platform.officialApiConfigured
                                                ? "官方授权 API"
                                                : it.platform.supportsBrowserAssist
                                                  ? it.platform.requiresManualConfirm
                                                      ? "浏览器辅助 + 人工确认"
                                                      : "浏览器辅助发布"
                                                  : "素材包导出"}
                                        </span>
                                    </div>
                                </div>

                                <div className="flex gap-3 text-xs">
                                    {it.coverUrl ? (
                                        <img
                                            src={it.coverUrl}
                                            alt="封面预览"
                                            className="h-14 w-12 shrink-0 rounded border border-[var(--mkt-border)] bg-black object-contain"
                                        />
                                    ) : null}
                                    <div className="min-w-0 flex-1 space-y-1">
                                        {it.title ? (
                                            <div className="truncate font-medium text-[var(--mkt-text)]">标题：{it.title}</div>
                                        ) : null}
                                        <div className="line-clamp-2 text-[var(--mkt-text-2)]">{it.description || "（未填写正文）"}</div>
                                        {it.hashtags.length > 0 ? (
                                            <div className="flex flex-wrap gap-1 text-[11px] text-[var(--mkt-accent-text)]">
                                                {it.hashtags.map((tag) => (
                                                    <span key={tag}>#{tag.replace(/^#/, "")}</span>
                                                ))}
                                            </div>
                                        ) : null}
                                    </div>
                                </div>
                            </div>
                        ))}
                    </div>
                </div>

                <div className="mkt-modal-foot justify-between">
                    <span className="flex items-center gap-1.5 text-xs text-[var(--mkt-muted)]">
                        <Clock className="size-3.5" />
                        每个平台独立执行，任一平台异常不会阻塞其他平台
                    </span>
                    <div className="flex items-center gap-2.5">
                        <button type="button" className="mkt-btn" disabled={submitting} onClick={onClose}>
                            返回修改
                        </button>
                        <button type="button" className="mkt-btn-primary is-compact" disabled={submitting} onClick={onConfirm}>
                            <Send className="size-4" />
                            {submitting ? "正在创建发布任务…" : `确认创建并分发（${items.length}）`}
                        </button>
                    </div>
                </div>
            </div>
        </div>
    );
}
