import { Check, Copy, Download, ExternalLink, Laptop, Link2, RefreshCw, RotateCw, ShieldCheck, Trash2, Unplug, X } from "lucide-react";
import { useEffect, useState } from "react";

import {
    createMarketingDevicePairing,
    getMarketingExtensionLatest,
    revokeMarketingDevice,
    type MarketingDevicePairingTicket,
    type MarketingDeviceView,
    type MarketingExtensionReleaseInfo,
} from "@/services/api/marketing";
import {
    isExtensionVersionCompatible,
    MARKETING_EXTENSION_RECOMMENDED_VERSION,
    openExtensionSidePanel,
    pairExtensionInBrowser,
    reloadMarketingExtension,
    resolveBackendOriginForExtension,
    unlinkExtensionLocally,
    type ExtensionDetectedSnapshot,
} from "@/services/marketing-extension-bridge";

export function ExtensionPairingModal({
    open,
    onClose,
    snapshot,
    devices,
    latestRelease: latestReleaseProp,
    onRefresh,
}: {
    open: boolean;
    onClose: () => void;
    snapshot: ExtensionDetectedSnapshot;
    devices: MarketingDeviceView[];
    latestRelease?: MarketingExtensionReleaseInfo | null;
    onRefresh: () => Promise<void>;
}) {
    const [busy, setBusy] = useState(false);
    const [reloadingExt, setReloadingExt] = useState(false);
    const [fetchedRelease, setFetchedRelease] = useState<MarketingExtensionReleaseInfo | null>(null);
    const [deviceName, setDeviceName] = useState("");
    const [manualTicket, setManualTicket] = useState<MarketingDevicePairingTicket | null>(null);
    const [copiedCode, setCopiedCode] = useState(false);
    const [showInstallGuide, setShowInstallGuide] = useState(snapshot.state === "not_installed");
    const [feedback, setFeedback] = useState<{ type: "ok" | "err"; text: string } | null>(null);

    useEffect(() => {
        if (!open || latestReleaseProp) return;
        let cancelled = false;
        void getMarketingExtensionLatest()
            .then((info) => {
                if (!cancelled) setFetchedRelease(info);
            })
            .catch(() => undefined);
        return () => {
            cancelled = true;
        };
    }, [open, latestReleaseProp]);

    if (!open) return null;

    const release = latestReleaseProp || fetchedRelease;
    const latestVersion = release?.latestVersion || MARKETING_EXTENSION_RECOMMENDED_VERSION;
    const downloadHref = release?.downloadUrl || "/api/marketing/extension/download";
    const packageFileName = release?.packageFileName || `meiye-marketing-assistant-v${latestVersion}.zip`;
    const isExtInstalled = Boolean(snapshot.pong?.installed);
    const hasExtUpdate = Boolean(
        snapshot.pong?.extensionVersion && !isExtensionVersionCompatible(snapshot.pong.extensionVersion, latestVersion),
    );

    const handleReloadExtension = async () => {
        setReloadingExt(true);
        setFeedback(null);
        try {
            const ok = await reloadMarketingExtension();
            if (ok) {
                setFeedback({ type: "ok", text: "已向营销助手发送重载指令，正在刷新扩展状态…" });
                window.setTimeout(() => {
                    void onRefresh();
                    setReloadingExt(false);
                }, 1200);
            } else {
                setFeedback({
                    type: "err",
                    text: "当前安装的旧版扩展尚未内置远程重载指令。请打开 chrome://extensions 点击扩展卡片上的刷新图标即可立即生效（升级至 v0.3.0 后支持一键重载）。",
                });
                setReloadingExt(false);
            }
        } catch {
            setReloadingExt(false);
        }
    };

    const handleOneClickPair = async () => {
        setBusy(true);
        setFeedback(null);
        try {
            const ticket = await createMarketingDevicePairing();
            setManualTicket(ticket);
            const pairRes = await pairExtensionInBrowser({
                pairingCode: ticket.pairingCode,
                deviceName: deviceName.trim() || undefined,
            });
            if (pairRes.ok) {
                setFeedback({ type: "ok", text: `设备「${pairRes.deviceName || "当前浏览器"}」已完成一次性安全关联！` });
                setManualTicket(null);
                await onRefresh();
            } else {
                setFeedback({
                    type: "err",
                    text: `${pairRes.error || "自动配对未收到响应"}。您也可以在浏览器右上角打开 MeiyeAI 营销助手粘贴下方一次性配对码完成关联。`,
                });
            }
        } catch (err) {
            setFeedback({ type: "err", text: err instanceof Error ? err.message : "创建配对凭证失败" });
        } finally {
            setBusy(false);
        }
    };

    const handleGenerateManualCode = async () => {
        setBusy(true);
        setFeedback(null);
        try {
            const ticket = await createMarketingDevicePairing();
            setManualTicket(ticket);
        } catch (err) {
            setFeedback({ type: "err", text: err instanceof Error ? err.message : "创建一次性配对码失败" });
        } finally {
            setBusy(false);
        }
    };

    const handleRevokeDevice = async (dev: MarketingDeviceView) => {
        setBusy(true);
        setFeedback(null);
        try {
            await revokeMarketingDevice(dev.id);
            if (snapshot.pong?.deviceId === dev.id) {
                await unlinkExtensionLocally();
            }
            setFeedback({ type: "ok", text: `已撤销设备「${dev.deviceName}」授权。` });
            await onRefresh();
        } catch (err) {
            setFeedback({ type: "err", text: err instanceof Error ? err.message : "撤销设备失败" });
        } finally {
            setBusy(false);
        }
    };

    const copyText = async (text: string) => {
        try {
            await navigator.clipboard.writeText(text);
            setCopiedCode(true);
            window.setTimeout(() => setCopiedCode(false), 1800);
        } catch {
            // ignore clipboard failure
        }
    };

    return (
        <div className="mkt-modal-backdrop" role="dialog" aria-modal="true" aria-label="MeiyeAI 营销助手设备关联与管理">
            <div className="mkt-modal" style={{ maxWidth: 680 }}>
                <div className="mkt-modal-head">
                    <div className="flex items-center gap-2.5">
                        <ShieldCheck className="size-5 text-[var(--mkt-accent)]" />
                        <h3>MeiyeAI 营销助手（浏览器扩展管理）</h3>
                    </div>
                    <button type="button" className="mkt-btn mkt-btn-ghost" onClick={onClose} aria-label="关闭">
                        <X className="size-4" />
                    </button>
                </div>

                <div className="mkt-modal-body flex flex-col gap-4">
                    {/* 当前状态卡片 */}
                    <div className="mkt-subcard flex flex-wrap items-center justify-between gap-3">
                        <div>
                            <div className="flex items-center gap-2">
                                <span className="text-sm font-semibold">当前浏览器检测状态：</span>
                                <span
                                    className="mkt-badge"
                                    data-tone={
                                        snapshot.state === "connected"
                                            ? "accent"
                                            : snapshot.state === "installed_unpaired" || snapshot.state === "offline"
                                              ? "warn"
                                              : snapshot.state === "not_installed"
                                                ? "neutral"
                                                : "danger"
                                    }
                                >
                                    {snapshot.label}
                                </span>
                                {snapshot.pong?.extensionVersion ? <span className="text-xs text-[var(--mkt-muted)]">v{snapshot.pong.extensionVersion}</span> : null}
                            </div>
                            <p className="mt-1 text-xs text-[var(--mkt-text-2)]">{snapshot.detail}</p>
                        </div>
                        <div className="flex flex-wrap items-center gap-2">
                            <button type="button" className="mkt-btn" disabled={busy} onClick={() => void onRefresh()}>
                                <RefreshCw className={`size-3.5 ${busy ? "animate-spin" : ""}`} />
                                重新检测
                            </button>
                            {isExtInstalled ? (
                                <button type="button" className="mkt-btn" disabled={reloadingExt} onClick={() => void handleReloadExtension()}>
                                    <RotateCw className={`size-3.5 ${reloadingExt ? "animate-spin" : ""}`} />
                                    重载插件
                                </button>
                            ) : null}
                            {snapshot.state === "connected" ? (
                                <button type="button" className="mkt-btn mkt-btn-accent-outline" onClick={() => void openExtensionSidePanel()}>
                                    <ExternalLink className="size-3.5" />
                                    打开侧边进度栏
                                </button>
                            ) : null}
                        </div>
                    </div>

                    {hasExtUpdate ? (
                        <div
                            className="mkt-subcard flex flex-col gap-2.5 text-xs"
                            style={{ borderColor: "var(--mkt-accent)" }}
                        >
                            <div className="flex flex-wrap items-center justify-between gap-2">
                                <strong className="text-[var(--mkt-accent-text)]">
                                    发现新版营销助手 v{latestVersion}（当前 v{snapshot.pong?.extensionVersion}）
                                </strong>
                                <span className="mkt-badge" data-tone="accent">
                                    无需重新配对
                                </span>
                            </div>
                            {release?.highlights?.length ? (
                                <ul className="list-disc space-y-1 pl-4 text-[var(--mkt-text-2)]">
                                    {release.highlights.slice(0, 3).map((item) => (
                                        <li key={item}>{item}</li>
                                    ))}
                                </ul>
                            ) : (
                                <p className="text-[var(--mkt-text-2)]">
                                    新版升级了深曜石玻璃 UI、刷新检查更新与一键重载插件按钮。
                                </p>
                            )}
                            <div className="flex flex-wrap items-center gap-2 pt-0.5">
                                <a
                                    href={downloadHref}
                                    download={packageFileName}
                                    className="mkt-btn-primary is-compact"
                                    style={{ textDecoration: "none" }}
                                >
                                    <Download className="size-3.5" />
                                    下载 v{latestVersion} 升级包 (.zip)
                                </a>
                                <button
                                    type="button"
                                    className="mkt-btn"
                                    disabled={reloadingExt}
                                    onClick={() => void handleReloadExtension()}
                                >
                                    <RotateCw className={`size-3.5 ${reloadingExt ? "animate-spin" : ""}`} />
                                    覆盖后立即重载插件
                                </button>
                            </div>
                        </div>
                    ) : null}

                    {feedback ? (
                        <div
                            className="mkt-subcard text-xs"
                            style={{
                                borderColor: feedback.type === "ok" ? "var(--mkt-accent)" : "rgba(239,68,68,0.4)",
                                color: feedback.type === "ok" ? "var(--mkt-accent-text)" : "#ef4444",
                            }}
                        >
                            {feedback.text}
                        </div>
                    ) : null}

                    {/* 未安装引导（不伪造商店链接，如实预留上架入口并提供开发目录一键加载说明） */}
                    {snapshot.state === "not_installed" || showInstallGuide ? (
                        <div className="mkt-subcard flex flex-col gap-2.5">
                            <div className="flex items-center justify-between">
                                <strong className="text-sm">安装 MeiyeAI 营销助手（兼容 Chrome & Edge）</strong>
                                {snapshot.state !== "not_installed" ? (
                                    <button type="button" className="text-xs text-[var(--mkt-muted)] hover:underline" onClick={() => setShowInstallGuide(false)}>
                                        收起教程
                                    </button>
                                ) : null}
                            </div>
                            <p className="text-xs leading-relaxed text-[var(--mkt-text-2)]">
                                无需安装 Node.js / Python 或运行任何本地命令行服务。只需在浏览器加载扩展并点击一次配对即可接收云端视频发布任务：
                            </p>
                            <ol className="list-decimal space-y-1.5 pl-4 text-xs text-[var(--mkt-text-2)]">
                                <li>点击下方「下载扩展安装包 (.zip)」并解压到本地文件夹。</li>
                                <li>
                                    在 Chrome 打开 <code>chrome://extensions</code>（或 Edge 打开 <code>edge://extensions</code>），开启右上角「开发者模式」。
                                </li>
                                <li>
                                    点击「加载已解压的扩展程序」，选入解压后的扩展目录（本地开发亦可直接选入 <code>extensions/meiye-marketing-assistant/dist</code>）。
                                </li>
                                <li>加载完成后回到本页面，点击上方「重新检测」，再点击「立即关联当前浏览器」即可完成绑定。</li>
                            </ol>
                            <div className="mt-1 flex flex-wrap items-center gap-2 text-xs text-[var(--mkt-muted)]">
                                <a
                                    href={downloadHref}
                                    download={packageFileName}
                                    className="mkt-btn mkt-btn-accent-outline"
                                    style={{ height: 32, textDecoration: "none" }}
                                >
                                    <Download className="size-3.5" />
                                    下载扩展安装包 v{latestVersion} (.zip)
                                </a>
                                <span className="mkt-badge">内置刷新检查更新 & 一键重载插件</span>
                                <span className="mkt-badge">Chrome Web Store：待官方审核上架（预留）</span>
                            </div>
                        </div>
                    ) : (
                        <div className="flex justify-end">
                            <button type="button" className="text-xs text-[var(--mkt-muted)] hover:text-[var(--mkt-text)]" onClick={() => setShowInstallGuide(true)}>
                                查看本地安装与加载教程
                            </button>
                        </div>
                    )}

                    {/* 一次性设备配对区域 */}
                    <div className="mkt-subcard flex flex-col gap-3">
                        <div>
                            <strong className="text-sm">安全关联当前浏览器设备</strong>
                            <p className="mt-0.5 text-xs text-[var(--mkt-muted)]">
                                采用 5 分钟单次有效配对凭证绑定当前用户与工作空间，插件仅获取限权设备令牌（<code>mkd_...</code>），绝不读取您的网站主会话或第三方平台密码。
                            </p>
                        </div>
                        <div className="flex flex-wrap items-center gap-2">
                            <input
                                type="text"
                                className="mkt-input"
                                style={{ maxWidth: 260 }}
                                placeholder="设备备注名（可选，如 运营主电脑 Chrome）"
                                value={deviceName}
                                onChange={(e) => setDeviceName(e.target.value)}
                            />
                            <button type="button" className="mkt-btn-primary is-compact" disabled={busy} onClick={() => void handleOneClickPair()}>
                                <Link2 className="size-4" />
                                {snapshot.state === "connected" ? "重新配对当前浏览器" : "立即关联当前浏览器"}
                            </button>
                            <button type="button" className="mkt-btn" disabled={busy} onClick={() => void handleGenerateManualCode()}>
                                获取手动配对码
                            </button>
                        </div>

                        {manualTicket ? (
                            <div className="mt-1 rounded-lg border border-[var(--mkt-border)] bg-[var(--mkt-panel)] p-3 text-xs">
                                <div className="flex flex-wrap items-center justify-between gap-2">
                                    <div>
                                        <span className="text-[var(--mkt-muted)]">一次性配对码（5 分钟内单次有效）：</span>
                                        <code className="ml-1.5 font-mono text-sm font-bold text-[var(--mkt-accent-text)]">{manualTicket.pairingCode}</code>
                                    </div>
                                    <button type="button" className="mkt-btn" onClick={() => void copyText(manualTicket.pairingCode)}>
                                        {copiedCode ? <Check className="size-3.5" /> : <Copy className="size-3.5" />}
                                        {copiedCode ? "已复制" : "复制配对码"}
                                    </button>
                                </div>
                                <div className="mt-1.5 text-[var(--mkt-muted)]">
                                    服务端地址：<code>{resolveBackendOriginForExtension()}</code>
                                </div>
                            </div>
                        ) : null}
                    </div>

                    {/* 已关联设备列表 */}
                    <div className="flex flex-col gap-2">
                        <strong className="text-sm">当前工作空间已关联设备（{devices.filter((d) => d.status !== "revoked").length}）</strong>
                        {devices.length === 0 ? (
                            <div className="mkt-subcard text-xs text-[var(--mkt-muted)]">暂无已关联的浏览器助手设备。</div>
                        ) : (
                            <div className="flex flex-col gap-2">
                                {devices.map((dev) => (
                                    <div key={dev.id} className="mkt-subcard flex flex-wrap items-center justify-between gap-3">
                                        <div className="flex items-center gap-2.5">
                                            <Laptop className="size-4 text-[var(--mkt-text-2)]" />
                                            <div>
                                                <div className="flex items-center gap-2 text-sm font-medium">
                                                    <span>{dev.deviceName}</span>
                                                    <span
                                                        className="mkt-badge"
                                                        data-tone={dev.status === "connected" ? "accent" : dev.status === "revoked" ? "danger" : "neutral"}
                                                    >
                                                        {dev.status === "connected"
                                                            ? "在线"
                                                            : dev.status === "revoked"
                                                              ? "已撤销"
                                                              : dev.status === "version_incompatible"
                                                                ? "版本不兼容"
                                                                : "离线"}
                                                    </span>
                                                </div>
                                                <div className="mt-0.5 text-xs text-[var(--mkt-muted)]">
                                                    {dev.browserType} · 插件 v{dev.extensionVersion} · 凭证前缀 <code>{dev.tokenPrefix}</code>
                                                    {dev.lastSeenAt ? ` · 最近心跳 ${new Date(dev.lastSeenAt).toLocaleString("zh-CN")}` : ""}
                                                </div>
                                            </div>
                                        </div>
                                        {dev.status !== "revoked" ? (
                                            <button type="button" className="mkt-btn" disabled={busy} onClick={() => void handleRevokeDevice(dev)}>
                                                {snapshot.pong?.deviceId === dev.id ? <Unplug className="size-3.5" /> : <Trash2 className="size-3.5" />}
                                                撤销关联
                                            </button>
                                        ) : null}
                                    </div>
                                ))}
                            </div>
                        )}
                    </div>
                </div>

                <div className="mkt-modal-foot">
                    <button type="button" className="mkt-btn" onClick={onClose}>
                        完成
                    </button>
                </div>
            </div>
        </div>
    );
}
