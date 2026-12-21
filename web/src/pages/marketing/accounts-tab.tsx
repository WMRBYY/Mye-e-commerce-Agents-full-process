import { AnimatePresence } from "motion/react";
import {
    Activity,
    Blocks,
    CheckCircle2,
    Database,
    ExternalLink,
    History,
    Laptop,
    Link2,
    Plus,
    RefreshCw,
    Settings2,
    ShieldAlert,
    ShieldCheck,
    Trash2,
    X,
} from "lucide-react";
import { useEffect, useMemo, useState } from "react";

import {
    MarketingAISpinner,
    MarketingCard3D,
    MarketingDropdown,
    MarketingPillButton,
    MarketingPlatformInspectionBar,
    MarketingStatusChip,
    useMarketingElapsed,
    type MarketingCard3DTone,
    type MarketingDropdownOption,
    type MarketingInspectionItem,
} from "@/pages/marketing/marketing-ui";
import { accountStatusMeta, PlatformBadgeIcon } from "@/pages/marketing/platform-icons";
import {
    connectMarketingAccount,
    deleteMarketingAccount,
    reportMarketingAccountCheck,
    type MarketingAccountView,
    type MarketingDeviceView,
    type MarketingPlatformCapabilities,
} from "@/services/api/marketing";
import { checkPlatformLoginWithExtension, type ExtensionDetectedSnapshot } from "@/services/marketing-extension-bridge";

export function MarketingAccountsTab({
    platforms,
    accounts,
    devices,
    extensionSnapshot,
    initialAddPlatform,
    onRefresh,
    onOpenExtensionModal,
    onViewTasksForAccount,
}: {
    platforms: MarketingPlatformCapabilities[];
    accounts: MarketingAccountView[];
    devices: MarketingDeviceView[];
    extensionSnapshot: ExtensionDetectedSnapshot;
    initialAddPlatform?: string;
    onRefresh: () => Promise<void>;
    onOpenExtensionModal?: () => void;
    onViewTasksForAccount: (accountId: string, platform: string) => void;
}) {
    const [filterPlatform, setFilterPlatform] = useState<string>("");
    const [addOpen, setAddOpen] = useState(Boolean(initialAddPlatform));
    const [formPlatform, setFormPlatform] = useState<string>(initialAddPlatform || "douyin");
    const [formConnType, setFormConnType] = useState<"browser_assisted" | "official_oauth">("browser_assisted");
    const [formNickname, setFormNickname] = useState("");
    const [formIdentifier, setFormIdentifier] = useState("");
    const [formDeviceId, setFormDeviceId] = useState<string>("");
    const [verifiedPlatform, setVerifiedPlatform] = useState<string>("");
    const [busyId, setBusyId] = useState<string>("");
    const [batchChecking, setBatchChecking] = useState(false);
    const [checkItems, setCheckItems] = useState<MarketingInspectionItem[]>([]);
    const [checkCompleted, setCheckCompleted] = useState(0);
    const checkElapsed = useMarketingElapsed(batchChecking);
    const [submitting, setSubmitting] = useState(false);
    const [message, setMessage] = useState<{ tone: "ok" | "err"; text: string } | null>(null);

    useEffect(() => {
        if (initialAddPlatform) {
            setFormPlatform(initialAddPlatform);
            setAddOpen(true);
        }
    }, [initialAddPlatform]);

    useEffect(() => {
        if (!formDeviceId && extensionSnapshot.matchedDevice) {
            setFormDeviceId(extensionSnapshot.matchedDevice.id);
        }
    }, [extensionSnapshot.matchedDevice, formDeviceId]);

    const activeDevices = useMemo(
        () => devices.filter((d) => d.status !== "revoked" && !d.revokedAt),
        [devices],
    );
    const selectedCap = platforms.find((p) => p.id === formPlatform) || platforms[0];
    const filteredAccounts = filterPlatform ? accounts.filter((a) => a.platform === filterPlatform) : accounts;

    const healthyCount = useMemo(
        () => accounts.filter((a) => a.effectiveStatus === "linked" || a.effectiveStatus === "authorized").length,
        [accounts],
    );

    const handleDetectCurrentBrowserAccount = async () => {
        if (!selectedCap) return;
        setSubmitting(true);
        setMessage(null);
        try {
            const check = await checkPlatformLoginWithExtension(selectedCap.id);
            if (check.ok && check.loggedIn) {
                if (check.actualNickname) setFormNickname(check.actualNickname);
                if (check.actualId) setFormIdentifier(check.actualId);
                setVerifiedPlatform(selectedCap.id);
                setMessage({
                    tone: "ok",
                    text: `已从当前浏览器创作者后台读取到登录账号「${check.actualNickname || check.actualId || selectedCap.name}」（未收集任何 Cookie 或密码）。`,
                });
            } else {
                setVerifiedPlatform("");
                setMessage({
                    tone: "err",
                    text: check.reason || `未检测到 ${selectedCap.name} 登录态，请先点击「打开官方登录页」完成扫码登录，也可手动登记目标账号昵称。`,
                });
            }
        } finally {
            setSubmitting(false);
        }
    };

    const handleConnectSubmit = async () => {
        if (!selectedCap) return;
        if (formConnType === "browser_assisted" && !formNickname.trim()) {
            setMessage({ tone: "err", text: "请输入目标创作者账号昵称（执行发布前将核对实际登录昵称，防止发错账号）" });
            return;
        }
        setSubmitting(true);
        setMessage(null);
        try {
            const res = await connectMarketingAccount({
                platform: selectedCap.id,
                connectionType: formConnType,
                nickname: formNickname.trim(),
                accountIdentifier: formIdentifier.trim() || formNickname.trim(),
                deviceId: formDeviceId || undefined,
                verifiedLoggedIn: verifiedPlatform === selectedCap.id,
            });
            if ("requiresRedirect" in res && res.requiresRedirect) {
                window.location.href = res.authorizationUrl;
                return;
            }
            setAddOpen(false);
            setFormNickname("");
            setFormIdentifier("");
            setVerifiedPlatform("");
            await onRefresh();
            setMessage({ tone: "ok", text: `已成功建立 ${selectedCap.name} 账号关联。` });
        } catch (err) {
            setMessage({ tone: "err", text: err instanceof Error ? err.message : "建立账号关联失败" });
        } finally {
            setSubmitting(false);
        }
    };

    const handleCheckAccountConnection = async (acc: MarketingAccountView) => {
        setBusyId(acc.id);
        setMessage(null);
        try {
            const res = await checkPlatformLoginWithExtension(acc.platform, acc.nickname);
            const updated = await reportMarketingAccountCheck(acc.id, {
                loggedIn: res.loggedIn,
                actualNickname: res.actualNickname,
                actualId: res.actualId,
                avatar: res.avatar,
                reason: res.reason,
            });
            await onRefresh();
            setMessage({
                tone: updated.effectiveStatus === "linked" || updated.effectiveStatus === "authorized" ? "ok" : "err",
                text: `${acc.platformName}「${acc.nickname}」体检结果：${updated.statusReason || accountStatusMeta(updated.effectiveStatus).label}`,
            });
        } catch (err) {
            setMessage({ tone: "err", text: err instanceof Error ? err.message : "检查账号连接失败" });
        } finally {
            setBusyId("");
        }
    };

    const handleCheckAllAccounts = async () => {
        if (!accounts.length) return;
        setBatchChecking(true);
        setMessage(null);
        setCheckCompleted(0);
        setCheckItems(
            accounts.map((acc) => ({
                key: acc.id,
                platform: acc.platform,
                label: `${acc.platformName} · ${acc.nickname}`,
                state: "pending",
            })),
        );
        let okCount = 0;
        let failCount = 0;
        let idx = 0;
        try {
            for (const acc of accounts) {
                setCheckItems((prev) =>
                    prev.map((it) => (it.key === acc.id ? { ...it, state: "running", detail: "核验登录态…" } : it)),
                );
                const res = await checkPlatformLoginWithExtension(acc.platform, acc.nickname);
                const updated = await reportMarketingAccountCheck(acc.id, {
                    loggedIn: res.loggedIn,
                    actualNickname: res.actualNickname,
                    actualId: res.actualId,
                    avatar: res.avatar,
                    reason: res.reason,
                });
                const isOk = updated.effectiveStatus === "linked" || updated.effectiveStatus === "authorized";
                if (isOk) okCount += 1;
                else failCount += 1;
                idx += 1;
                setCheckCompleted(idx);
                setCheckItems((prev) =>
                    prev.map((it) =>
                        it.key === acc.id
                            ? { ...it, state: isOk ? "ok" : "warn", detail: isOk ? "在线正常" : "待重新登录" }
                            : it,
                    ),
                );
            }
            await onRefresh();
            setMessage({
                tone: failCount === 0 ? "ok" : "err",
                text:
                    failCount === 0
                        ? `体检完成：${okCount} 个关联账号全部正常在线。`
                        : `体检完成：${okCount} 个正常，${failCount} 个未登录或需重新核对。`,
            });
        } catch (err) {
            setMessage({ tone: "err", text: err instanceof Error ? err.message : "批量体检失败" });
        } finally {
            setBatchChecking(false);
        }
    };

    const handleUnlink = async (acc: MarketingAccountView) => {
        setBusyId(acc.id);
        setMessage(null);
        try {
            await deleteMarketingAccount(acc.id);
            await onRefresh();
            setMessage({ tone: "ok", text: `已解除「${acc.nickname}」的账号关联。` });
        } catch (err) {
            setMessage({ tone: "err", text: err instanceof Error ? err.message : "解除账号关联失败" });
        } finally {
            setBusyId("");
        }
    };

    const platformFormOptions: MarketingDropdownOption[] = useMemo(
        () =>
            platforms.map((p) => ({
                value: p.id,
                label: p.name,
                textLabel: `${p.name} — ${p.accessBadge}`,
                description: p.accessBadge,
                icon: <PlatformBadgeIcon platform={p.id} size={18} />,
            })),
        [platforms],
    );

    const deviceFormOptions: MarketingDropdownOption[] = useMemo(
        () => [
            {
                value: "",
                label: "不限定单台设备（由当前在线助手执行并核对账号）",
                textLabel: "不限定单台设备（由当前在线助手执行）",
            },
            ...activeDevices.map((d) => ({
                value: d.id,
                label: `${d.deviceName} (${d.browserType})`,
                textLabel: `${d.deviceName} (${d.browserType})`,
                icon: <Laptop className="size-4 text-[var(--mkt-accent-strong)]" />,
            })),
        ],
        [activeDevices],
    );

    const filterDropdownOptions: MarketingDropdownOption[] = useMemo(
        () => [
            { value: "", label: `全部平台 (${accounts.length})`, textLabel: `全部平台 (${accounts.length})` },
            ...platforms.map((p) => {
                const count = accounts.filter((a) => a.platform === p.id).length;
                return {
                    value: p.id,
                    label: `${p.name}${count > 0 ? ` (${count})` : ""}`,
                    textLabel: `${p.name}${count > 0 ? ` (${count})` : ""}`,
                    icon: <PlatformBadgeIcon platform={p.id} size={17} />,
                };
            }),
        ],
        [platforms, accounts],
    );

    return (
        <div className="flex flex-col gap-5">
            {/* 麦田 vSystem 系统页大标题 */}
            <div className="mkt-page-head">
                <div>
                    <h1 className="mkt-page-h1">系统</h1>
                    <p className="mkt-page-lead">
                        营销中控运行状态、浏览器助手配对与各平台创作者账号体检。不保存任何平台密码或会话 Cookie。
                    </p>
                </div>

                <div className="flex flex-wrap items-center gap-2">
                    {onOpenExtensionModal ? (
                        <MarketingPillButton variant="subtle" size="sm" onClick={onOpenExtensionModal}>
                            <Settings2 className="size-3.5" />
                            管理浏览器助手
                        </MarketingPillButton>
                    ) : null}
                    <MarketingPillButton variant="subtle" size="sm" onClick={() => void onRefresh()}>
                        <RefreshCw className="size-3.5" />
                        刷新
                    </MarketingPillButton>
                    <MarketingPillButton variant="primary" size="sm" onClick={() => setAddOpen(true)}>
                        <Plus className="size-4" />
                        新增平台账号
                    </MarketingPillButton>
                </div>
            </div>

            {/* 高级 3D 悬浮倾斜系统健康状态卡片 */}
            {(() => {
                const extTone: MarketingCard3DTone =
                    extensionSnapshot.state === "connected"
                        ? "emerald"
                        : extensionSnapshot.state === "incompatible_version" || extensionSnapshot.state === "auth_expired"
                          ? "danger"
                          : "amber";
                const loginTone: MarketingCard3DTone =
                    accounts.length === 0 ? "amber" : healthyCount === accounts.length ? "emerald" : healthyCount > 0 ? "amber" : "danger";
                const loginBadge =
                    accounts.length === 0 ? "待配置" : healthyCount === accounts.length ? "全部在线" : "需核验";

                return (
                    <div className="mkt-g4">
                        <MarketingCard3D
                            tone="lime"
                            icon={<Activity className="size-4" />}
                            label="发布调度服务"
                            statusBadge="在线"
                            value="运行中"
                            sub="任务快照、幂等防重与多空间隔离正常"
                        />

                        <MarketingCard3D
                            tone="cyan"
                            icon={<Database className="size-4" />}
                            label="云端素材仓"
                            statusBadge="已就绪"
                            value="已挂载"
                            sub="站内电商视频、复刻与短剧成片可直接分发"
                        />

                        <MarketingCard3D
                            tone={extTone}
                            icon={<Blocks className="size-4" />}
                            label="浏览器营销助手"
                            action={
                                onOpenExtensionModal ? (
                                    <button
                                        type="button"
                                        className="rounded-full border border-[var(--mkt-border)] bg-[var(--mkt-soft)] px-2.5 py-0.5 text-[11px] font-semibold text-[var(--mkt-accent-text)] transition hover:border-[var(--mkt-accent)] hover:bg-[var(--mkt-accent-soft)]"
                                        onClick={onOpenExtensionModal}
                                    >
                                        配对设置 ›
                                    </button>
                                ) : undefined
                            }
                            value={extensionSnapshot.label}
                            sub={activeDevices.length > 0 ? `已绑定 ${activeDevices.length} 台浏览器设备` : extensionSnapshot.detail}
                        />

                        <MarketingCard3D
                            tone={loginTone}
                            icon={<ShieldCheck className="size-4" />}
                            label="平台登录"
                            statusBadge={loginBadge}
                            value={accounts.length > 0 ? `${healthyCount}/${accounts.length} 正常` : "待关联"}
                            sub="发布前自动核对实际登录昵称，严禁发错号"
                        />
                    </div>
                );
            })()}

            {/* 麦田 vSystem 平台与账号面板 */}
            <div className="mkt-sec-bar">
                <h2>平台与创作者账号</h2>
                <span className="mkt-sec-note">登录、体检与防发错绑定；扫码登录在您自己的浏览器里完成</span>
            </div>

            <div className="mkt-panel flex flex-col gap-4">
                <div className="flex flex-wrap items-center justify-between gap-2.5">
                    <div className="flex flex-wrap items-center gap-2">
                        <MarketingPillButton
                            variant="primary"
                            size="sm"
                            loading={batchChecking}
                            disabled={batchChecking || accounts.length === 0}
                            onClick={() => void handleCheckAllAccounts()}
                        >
                            {batchChecking ? <MarketingAISpinner size={13} /> : <CheckCircle2 className="size-3.5" />}
                            {batchChecking ? `体检中 ${checkElapsed.label}` : "全部检查"}
                        </MarketingPillButton>

                        <MarketingPillButton variant="accent" size="sm" onClick={() => setAddOpen(true)}>
                            <Plus className="size-3.5" />
                            关联新账号
                        </MarketingPillButton>
                    </div>

                    <MarketingDropdown
                        compact
                        tone={filterPlatform ? "accent" : "default"}
                        value={filterPlatform}
                        options={filterDropdownOptions}
                        onChange={setFilterPlatform}
                        ariaLabel="按平台筛选账号"
                    />
                </div>

                <AnimatePresence>
                    {checkItems.length > 0 ? (
                        <MarketingPlatformInspectionBar
                            title={batchChecking ? "正在通过浏览器营销助手逐个核验创作者后台登录态…" : "最近一次账号登录态巡检明细"}
                            elapsedLabel={batchChecking ? checkElapsed.label : undefined}
                            completedCount={checkCompleted}
                            totalCount={checkItems.length}
                            items={checkItems}
                            onDismiss={!batchChecking ? () => setCheckItems([]) : undefined}
                        />
                    ) : null}
                </AnimatePresence>

                {message ? (
                    <div
                        className="mkt-subcard text-xs"
                        style={{
                            borderColor: message.tone === "ok" ? "var(--mkt-accent)" : "color-mix(in srgb, var(--mb-crit) 42%, transparent)",
                            color: message.tone === "ok" ? "var(--mkt-accent-text)" : "var(--mb-crit)",
                        }}
                    >
                        {message.text}
                    </div>
                ) : null}

                {filteredAccounts.length === 0 ? (
                    <div className="mkt-subcard py-12 text-center">
                        <Link2 className="mx-auto mb-2 size-7 text-[var(--mkt-muted)]" />
                        <strong className="block text-sm">尚未关联任何发布账号</strong>
                        <p className="mt-1 text-xs text-[var(--mkt-muted)]">
                            点击「新增平台账号」登记您的创作者账号昵称与关联设备，发布前系统会自动核对防发错。
                        </p>
                    </div>
                ) : (
                    <div className="flex flex-col">
                        {filteredAccounts.map((acc) => {
                            const statusMeta = accountStatusMeta(acc.effectiveStatus);
                            const isBusy = busyId === acc.id;
                            return (
                                <div key={acc.id} className="mkt-prow justify-between">
                                    <div className="flex min-w-[260px] flex-1 items-center gap-3">
                                        <PlatformBadgeIcon platform={acc.platform} size={34} />
                                        <div className="min-w-0">
                                            <div className="flex flex-wrap items-center gap-2">
                                                {acc.avatar ? (
                                                    <img src={acc.avatar} alt="" className="size-5 rounded-full object-cover" />
                                                ) : null}
                                                <strong className="text-sm">{acc.nickname}</strong>
                                                <span className="text-xs text-[var(--mkt-muted)]">{acc.platformName}</span>
                                                <MarketingStatusChip tone={statusMeta.tone} label={statusMeta.label} />
                                            </div>
                                            <div className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-[var(--mkt-muted)]">
                                                <span>
                                                    {acc.connectionType === "official_oauth" ? "官方开放平台 OAuth" : "浏览器本地创作者登录"}
                                                </span>
                                                <span>设备：{acc.deviceName || "当前空间已配对浏览器"}</span>
                                                <span>
                                                    {acc.lastCheckedAt
                                                        ? `上次检查 ${new Date(acc.lastCheckedAt).toLocaleString("zh-CN")}`
                                                        : "还没检查过"}
                                                </span>
                                            </div>
                                            {acc.statusReason ? (
                                                <div className="mt-1 text-xs text-[var(--mkt-text-2)]">{acc.statusReason}</div>
                                            ) : null}
                                        </div>
                                    </div>

                                    <div className="flex flex-wrap items-center gap-2">
                                        <MarketingPillButton
                                            variant="subtle"
                                            size="sm"
                                            disabled={isBusy}
                                            onClick={() => void handleCheckAccountConnection(acc)}
                                        >
                                            <CheckCircle2 className={`size-3.5 ${isBusy ? "animate-spin" : ""}`} />
                                            检查
                                        </MarketingPillButton>

                                        <a
                                            href={acc.loginUrl}
                                            target="_blank"
                                            rel="noreferrer"
                                            className="mkt-pill-btn is-subtle is-sm"
                                        >
                                            <ExternalLink className="size-3.5" />
                                            {acc.effectiveStatus === "linked" || acc.effectiveStatus === "authorized" ? "打开后台" : "去登录"}
                                        </a>

                                        {acc.connectionType === "official_oauth" ? (
                                            <MarketingPillButton
                                                variant="subtle"
                                                size="sm"
                                                onClick={() => {
                                                    setFormPlatform(acc.platform);
                                                    setFormConnType("official_oauth");
                                                    setAddOpen(true);
                                                }}
                                            >
                                                重新授权
                                            </MarketingPillButton>
                                        ) : null}

                                        <MarketingPillButton
                                            variant="subtle"
                                            size="sm"
                                            onClick={() => onViewTasksForAccount(acc.id, acc.platform)}
                                        >
                                            <History className="size-3.5" />
                                            档案
                                        </MarketingPillButton>

                                        <MarketingPillButton
                                            variant="ghost"
                                            size="sm"
                                            disabled={isBusy}
                                            onClick={() => void handleUnlink(acc)}
                                        >
                                            <Trash2 className="size-3.5" />
                                            解除
                                        </MarketingPillButton>
                                    </div>
                                </div>
                            );
                        })}
                    </div>
                )}
            </div>

            {/* 新增平台账号关联弹窗（全部升级为电商特色 MarketingDropdown） */}
            {addOpen && selectedCap ? (
                <div className="mkt-modal-backdrop" role="dialog" aria-modal="true" aria-label="新增平台账号关联">
                    <div className="mkt-modal" style={{ maxWidth: 620 }}>
                        <div className="mkt-modal-head">
                            <h3>新增平台发布账号</h3>
                            <MarketingPillButton
                                variant="ghost"
                                size="sm"
                                onClick={() => {
                                    setAddOpen(false);
                                    setVerifiedPlatform("");
                                }}
                            >
                                <X className="size-4" />
                            </MarketingPillButton>
                        </div>

                        <div className="mkt-modal-body flex flex-col gap-4">
                            <div>
                                <label className="mb-1.5 block text-xs font-medium text-[var(--mkt-text-2)]">选择目标平台</label>
                                <MarketingDropdown
                                    fullWidth
                                    value={formPlatform}
                                    options={platformFormOptions}
                                    onChange={(next) => {
                                        setFormPlatform(next);
                                        setFormConnType("browser_assisted");
                                        setVerifiedPlatform("");
                                    }}
                                    ariaLabel="选择目标平台"
                                />
                            </div>

                            <div>
                                <label className="mb-1.5 block text-xs font-medium text-[var(--mkt-text-2)]">关联方式</label>
                                <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                                    <button
                                        type="button"
                                        className={`mkt-subcard cursor-pointer text-left ${formConnType === "browser_assisted" ? "border-[var(--mkt-accent)] bg-[var(--mkt-accent-soft)]" : ""}`}
                                        onClick={() => setFormConnType("browser_assisted")}
                                    >
                                        <strong className="block text-xs">浏览器本地创作者登录（推荐）</strong>
                                        <span className="mt-1 block text-[11px] text-[var(--mkt-muted)]">
                                            在您自己的浏览器扫码登录创作者后台，插件仅核对昵称与辅助填表，不上传任何 Cookie。
                                        </span>
                                    </button>
                                    <button
                                        type="button"
                                        className={`mkt-subcard cursor-pointer text-left ${formConnType === "official_oauth" ? "border-[var(--mkt-accent)] bg-[var(--mkt-accent-soft)]" : ""}`}
                                        onClick={() => setFormConnType("official_oauth")}
                                    >
                                        <strong className="block text-xs">
                                            官方开放 API OAuth {selectedCap.officialApiConfigured ? "（已配置）" : "（需申请密钥）"}
                                        </strong>
                                        <span className="mt-1 block text-[11px] text-[var(--mkt-muted)]">{selectedCap.officialApiStatusNote}</span>
                                    </button>
                                </div>
                            </div>

                            {formConnType === "browser_assisted" ? (
                                <>
                                    <div className="flex flex-wrap items-center justify-between gap-2 rounded-2xl border border-[var(--mkt-border)] bg-[var(--mkt-panel-2)] p-3 text-xs">
                                        <span className="text-[var(--mkt-text-2)]">
                                            第 1 步：请确保已在当前浏览器登录 <strong>{selectedCap.name}</strong> 创作者后台
                                        </span>
                                        <div className="flex items-center gap-2">
                                            <a
                                                href={selectedCap.loginUrl}
                                                target="_blank"
                                                rel="noreferrer"
                                                className="mkt-pill-btn is-subtle is-sm"
                                            >
                                                <ExternalLink className="size-3.5" />
                                                打开官方登录页
                                            </a>
                                            <MarketingPillButton
                                                variant="accent"
                                                size="sm"
                                                disabled={submitting}
                                                onClick={() => void handleDetectCurrentBrowserAccount()}
                                            >
                                                自动识别当前登录昵称
                                            </MarketingPillButton>
                                        </div>
                                    </div>

                                    <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                                        <div>
                                            <label className="mb-1 block text-xs font-medium text-[var(--mkt-text-2)]">
                                                目标创作者昵称（必填，防发错核对）
                                            </label>
                                            <input
                                                type="text"
                                                className="mkt-input"
                                                placeholder="例如：美夜官方旗舰店"
                                                value={formNickname}
                                                onChange={(e) => setFormNickname(e.target.value)}
                                            />
                                        </div>
                                        <div>
                                            <label className="mb-1 block text-xs font-medium text-[var(--mkt-text-2)]">
                                                平台账号 ID / 抖音号 / 小红书号（选填）
                                            </label>
                                            <input
                                                type="text"
                                                className="mkt-input"
                                                placeholder="用于同昵称精确区分"
                                                value={formIdentifier}
                                                onChange={(e) => setFormIdentifier(e.target.value)}
                                            />
                                        </div>
                                    </div>

                                    <div>
                                        <label className="mb-1 block text-xs font-medium text-[var(--mkt-text-2)]">绑定执行浏览器设备</label>
                                        <MarketingDropdown
                                            fullWidth
                                            value={formDeviceId}
                                            options={deviceFormOptions}
                                            onChange={setFormDeviceId}
                                            ariaLabel="绑定执行浏览器设备"
                                        />
                                    </div>

                                    <div className="flex items-start gap-2 rounded-2xl border border-[var(--mkt-border)] bg-[var(--mkt-panel-2)] p-3 text-[11.5px] text-[var(--mkt-muted)]">
                                        <ShieldAlert className="mt-0.5 size-4 shrink-0 text-amber-500" />
                                        <span>
                                            多账号说明：同一浏览器 Profile 在同一平台同时只保持一个登录会话。如需绑定同平台副号，请在 Chrome/Edge 新建独立用户目录并分别关联设备，系统已开启昵称核对防止发错号。
                                        </span>
                                    </div>
                                </>
                            ) : null}
                        </div>

                        <div className="mkt-modal-foot">
                            <MarketingPillButton
                                variant="subtle"
                                onClick={() => {
                                    setAddOpen(false);
                                    setVerifiedPlatform("");
                                }}
                            >
                                取消
                            </MarketingPillButton>
                            <MarketingPillButton
                                variant="primary"
                                size="sm"
                                disabled={submitting || (formConnType === "official_oauth" && !selectedCap.officialApiConfigured)}
                                onClick={() => void handleConnectSubmit()}
                            >
                                {submitting
                                    ? "正在连接…"
                                    : formConnType === "official_oauth"
                                      ? "前往官方 OAuth 授权"
                                      : "保存并建立关联"}
                            </MarketingPillButton>
                        </div>
                    </div>
                </div>
            ) : null}
        </div>
    );
}
