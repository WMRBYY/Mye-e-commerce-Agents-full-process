import { Alert, App, Button, Input, Select, Skeleton, Switch } from "antd";
import { ArrowUpRight, Eye, Globe, Image as ImageIcon, Layers3, ListChecks, Megaphone, MessageSquareText, Play, RefreshCw, Save, Sparkles, X } from "lucide-react";
import { useCallback, useEffect, useMemo, useState, type ReactNode } from "react";
import { useNavigate } from "react-router";

import { ModelPicker } from "@/components/model-picker";
import { modelCapabilityConfigFor } from "@/lib/model-capabilities";
import { THINKING_REQUEST_OPTIONS, type ThinkingRequest } from "@/lib/text-thinking";
import { modelCatalogChannels } from "@/lib/user-session";
import { getModelCatalog } from "@/services/api/logical-models";
import {
    getAdminMarketingWorkbenchStatus,
    testAdminMarketingWorkbenchModel,
    updateAdminMarketingWorkbenchSetting,
    type MarketingCustomAPIConfig,
    type MarketingModelRef,
    type MarketingModelSource,
    type MarketingWorkbenchAdminStatus,
    type MarketingWorkbenchSetting,
} from "@/services/api/marketing";
import { encodeChannelModel, modelOptionName } from "@/stores/config-model-options";
import { defaultConfig, resolveModelChannel, selectableModelsByCapability, type AiConfig } from "@/stores/use-config-store";

import { AdminPageFrame } from "./components/admin-shell";
import { AdminStatTile, AdminStatusBadge, configuredSecretText, SettingsSectionCard } from "./components/admin-ui";
import { AdminSegmented } from "./ui/controls";
import "./marketing-workbench.css";

const TEXT_SECTION_ANCHOR = "mwa-text-section";
const COVER_SECTION_ANCHOR = "mwa-cover-section";

const TEXT_CUSTOM_PROTOCOLS = [
    { value: "chat-completion", label: "OpenAI 兼容 Chat Completions (/v1/chat/completions)" },
    { value: "openai-response", label: "OpenAI Responses (/v1/responses)" },
    { value: "claude-api", label: "Anthropic Claude (/v1/messages)" },
];

const COVER_CUSTOM_PROTOCOLS = [
    { value: "openai-image", label: "OpenAI Images 兼容 (/v1/images/generations & edits)" },
    { value: "volcengine-ark-image", label: "火山方舟生图 · Seedream / 豆包图片大模型" },
    { value: "volcengine-jimeng-image", label: "火山引擎 · 即梦生图" },
    { value: "gemini-image", label: "Google Gemini Image 生图" },
    { value: "grok-image", label: "xAI Grok Image 生图" },
];

const COVER_QUALITY_OPTIONS = [
    { value: "auto", label: "模型默认（Auto）" },
    { value: "high", label: "高清画质（High）" },
    { value: "medium", label: "标准均衡（Medium）" },
    { value: "hd", label: "超清细节（HD）" },
    { value: "standard", label: "基础标准（Standard）" },
];

const COVER_RESOLUTION_OPTIONS = [
    { value: "", label: "按目标平台封面比例自动匹配" },
    { value: "1K", label: "1K 标准封面" },
    { value: "2K", label: "2K 高清封面" },
    { value: "4K", label: "4K 超清封面" },
];

const VISION_DISABLED_REASON = "未开启识图：请前往「渠道与模型」打开该文本模型的「能力与参数 → 最多识别图片数 ≥ 1」";

function hasRef(ref?: MarketingModelRef) {
    return Boolean(ref?.channelModelId || ref?.logicalModelId);
}

function pickerValueFromRef(config: AiConfig, ref?: MarketingModelRef): string {
    if (!ref) return "";
    if (ref.channelModelId) {
        for (const channel of config.channels) {
            const cost = channel.modelCosts?.find((item) => item.channelModelId === ref.channelModelId && !item.managedNodeOnly);
            if (cost) return encodeChannelModel(channel.id, cost.model);
        }
    }
    if (ref.logicalModelId) {
        for (const channel of config.channels) {
            const cost = channel.modelCosts?.find((item) => item.logicalModelId === ref.logicalModelId && !item.managedNodeOnly);
            if (cost) return encodeChannelModel(channel.id, cost.model);
        }
    }
    return "";
}

function refFromPickerValue(config: AiConfig, value: string): MarketingModelRef {
    if (!value) return {};
    const channel = resolveModelChannel(config, value);
    const name = modelOptionName(value);
    const cost = channel.modelCosts?.find((item) => item.model === name);
    if (cost?.logicalModelId) {
        return { logicalModelId: cost.logicalModelId };
    }
    if (cost?.channelModelId) {
        return {
            channelModelId: cost.channelModelId,
            channelId: channel.id,
            modelKey: cost.model,
        };
    }
    return {};
}

function Field({ label, hint, extra, full = false, children }: { label: string; hint?: string; extra?: ReactNode; full?: boolean; children: ReactNode }) {
    return (
        <div className={`mwa-field${full ? " is-full" : ""}`}>
            <div className="mwa-field-head">
                <span className="mwa-field-label">{label}</span>
                {extra}
            </div>
            {children}
            {hint ? <span className="mwa-field-hint">{hint}</span> : null}
        </div>
    );
}

function PickerField({ label, hasSelection, clearAriaLabel, onClear, children }: { label: string; hasSelection: boolean; clearAriaLabel: string; onClear: () => void; children: ReactNode }) {
    return (
        <div className="mwa-picker-field">
            <div className="mwa-picker-field-head">
                <span className="mwa-picker-field-label">{label}</span>
                {hasSelection ? (
                    <button type="button" className="mwa-picker-clear" aria-label={clearAriaLabel} onClick={onClear}>
                        <X className="size-3.5" />
                        <span>清除</span>
                    </button>
                ) : null}
            </div>
            {children}
        </div>
    );
}

/**
 * 营销工作台后台配置页（/admin/marketing-workbench）
 * 采用 100% 全宽响应式双栏工作区布局，消除宽屏右侧留白与单行多列控件挤压，
 * 同时支持「绑定站点渠道与模型」与「独立自定义文本 API / 封面图片大模型 API」双模式。
 */
export default function MarketingWorkbenchAdminPage() {
    const navigate = useNavigate();
    const { message } = App.useApp();

    const [status, setStatus] = useState<MarketingWorkbenchAdminStatus | null>(null);
    const [setting, setSetting] = useState<MarketingWorkbenchSetting | null>(null);
    const [pickerConfig, setPickerConfig] = useState<AiConfig>(() => ({ ...defaultConfig, channels: [] }));
    const [catalogLoaded, setCatalogLoaded] = useState(false);

    const [loading, setLoading] = useState(true);
    const [saving, setSaving] = useState(false);
    const [testingTarget, setTestingTarget] = useState<"text" | "vision" | "cover" | null>(null);
    const [testFeedback, setTestFeedback] = useState<Record<string, { ok: boolean; text: string }>>({});
    const [dirty, setDirty] = useState(false);
    const [loadError, setLoadError] = useState("");

    const load = useCallback(async () => {
        setLoading(true);
        try {
            const [adminStatus, catalog] = await Promise.all([getAdminMarketingWorkbenchStatus(), getModelCatalog().catch(() => null)]);
            setStatus(adminStatus);
            setSetting(adminStatus.setting);
            if (catalog && catalog.source === "system") {
                setPickerConfig({ ...defaultConfig, channels: modelCatalogChannels(catalog) });
                setCatalogLoaded(true);
            }
            setDirty(false);
            setLoadError("");
        } catch (cause) {
            setLoadError(cause instanceof Error ? cause.message : "读取营销工作台后台配置失败");
        } finally {
            setLoading(false);
        }
    }, []);

    useEffect(() => {
        void load();
    }, [load]);

    const catalogCounts = useMemo(() => {
        if (!catalogLoaded) return { text: 0, vision: 0, image: 0 };
        const textList = selectableModelsByCapability(pickerConfig, "text");
        const visionList = textList.filter((val) => (modelCapabilityConfigFor(pickerConfig, val).text?.references.maxImages || 0) > 0);
        const imageList = selectableModelsByCapability(pickerConfig, "image");
        return { text: textList.length, vision: visionList.length, image: imageList.length };
    }, [catalogLoaded, pickerConfig]);

    const visionDisabledReason = useCallback((val: string) => ((modelCapabilityConfigFor(pickerConfig, val).text?.references.maxImages || 0) > 0 ? "" : VISION_DISABLED_REASON), [pickerConfig]);

    const patchSetting = (patch: Partial<MarketingWorkbenchSetting>) => {
        setSetting((cur) => (cur ? { ...cur, ...patch } : cur));
        setDirty(true);
    };

    const patchText = (patch: Partial<MarketingWorkbenchSetting["text"]>) => {
        setSetting((cur) => (cur ? { ...cur, text: { ...cur.text, ...patch } } : cur));
        setDirty(true);
    };

    const patchTextCustom = (patch: Partial<MarketingCustomAPIConfig>) => {
        setSetting((cur) =>
            cur
                ? {
                      ...cur,
                      text: {
                          ...cur.text,
                          customApi: { ...cur.text.customApi, ...patch },
                      },
                  }
                : cur,
        );
        setDirty(true);
    };

    const patchCover = (patch: Partial<MarketingWorkbenchSetting["cover"]>) => {
        setSetting((cur) => (cur ? { ...cur, cover: { ...cur.cover, ...patch } } : cur));
        setDirty(true);
    };

    const patchCoverCustom = (patch: Partial<MarketingCustomAPIConfig>) => {
        setSetting((cur) =>
            cur
                ? {
                      ...cur,
                      cover: {
                          ...cur.cover,
                          customApi: { ...cur.cover.customApi, ...patch },
                      },
                  }
                : cur,
        );
        setDirty(true);
    };

    const handleSave = async () => {
        if (!setting) return;
        setSaving(true);
        try {
            const next = await updateAdminMarketingWorkbenchSetting({ ...setting, version: 1 });
            setStatus(next);
            setSetting(next.setting);
            setDirty(false);
            message.success("营销工作台配置已保存，前台多平台文案与封面生图立即生效");
        } catch (cause) {
            message.error(cause instanceof Error ? cause.message : "保存营销工作台配置失败");
        } finally {
            setSaving(false);
        }
    };

    const handleTest = async (target: "text" | "vision" | "cover") => {
        if (!setting) return;
        setTestingTarget(target);
        setTestFeedback((prev) => {
            const next = { ...prev };
            delete next[target];
            return next;
        });
        try {
            const res = await testAdminMarketingWorkbenchModel({ target, setting });
            setTestFeedback((prev) => ({
                ...prev,
                [target]: { ok: true, text: res.detail },
            }));
            message.success(res.detail);
        } catch (cause) {
            const errText = cause instanceof Error ? cause.message : "连通性测试未通过";
            setTestFeedback((prev) => ({
                ...prev,
                [target]: { ok: false, text: errText },
            }));
            message.error(errText);
        } finally {
            setTestingTarget(null);
        }
    };

    const scrollToAnchor = (id: string) => {
        document.getElementById(id)?.scrollIntoView({
            block: "start",
            behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth",
        });
    };

    const togglePlatformEnabled = (platformId: string, enabled: boolean) => {
        if (!setting) return;
        const currentDisabled = new Set(setting.disabledPlatforms || []);
        if (enabled) {
            currentDisabled.delete(platformId);
        } else {
            currentDisabled.add(platformId);
        }
        patchSetting({ disabledPlatforms: Array.from(currentDisabled) });
    };

    const readiness = status?.readiness;
    const stats = status?.stats;
    const platforms = status?.platforms || [];

    const missingCount = useMemo(() => {
        if (!readiness || !setting) return 0;
        let count = 0;
        if (setting.copywritingEnabled && !readiness.textReady) count += 1;
        if (setting.coverGenerationEnabled && !readiness.coverImageReady) count += 1;
        return count;
    }, [readiness, setting]);

    const textPrimaryPicker = setting ? pickerValueFromRef(pickerConfig, setting.text.model) : "";
    const textFallbackPicker = setting ? pickerValueFromRef(pickerConfig, setting.text.fallback) : "";
    const visionPrimaryPicker = setting ? pickerValueFromRef(pickerConfig, setting.text.visionModel) : "";
    const visionFallbackPicker = setting ? pickerValueFromRef(pickerConfig, setting.text.visionFallback) : "";
    const coverPrimaryPicker = setting ? pickerValueFromRef(pickerConfig, setting.cover.model) : "";
    const coverFallbackPicker = setting ? pickerValueFromRef(pickerConfig, setting.cover.fallback) : "";

    const textPrimaryMissing = Boolean(setting && catalogLoaded && hasRef(setting.text.model) && !textPrimaryPicker);
    const coverPrimaryMissing = Boolean(setting && catalogLoaded && hasRef(setting.cover.model) && !coverPrimaryPicker);

    const saveFooter = (extraActions?: ReactNode) => (
        <>
            <span className="mwa-save-state">
                {loadError
                    ? `读取失败：${loadError}`
                    : dirty
                      ? "有未保存的修改"
                      : setting?.defaultsApplied
                        ? "当前使用默认自动回退策略"
                        : setting?.updatedAt
                          ? `上次保存：${new Date(setting.updatedAt).toLocaleString("zh-CN", { hour12: false })}`
                          : "以服务端当前配置为准"}
            </span>
            <div className="mwa-save-actions">
                {extraActions}
                <Button type="primary" icon={<Save className="size-4" />} loading={saving} disabled={!setting || !dirty} onClick={() => void handleSave()}>
                    保存配置
                </Button>
            </div>
        </>
    );

    return (
        <AdminPageFrame
            title="营销工作台配置"
            description="遵循上游阶段模型与渠道体系，统一配置多平台营销工作台的文本 API（适配各平台文案与封面识图）及图片大模型（AI 生成高转化视频封面）。"
            actions={
                <>
                    <Button icon={<ArrowUpRight className="size-4" />} onClick={() => navigate("/marketing")}>
                        打开前台工作台
                    </Button>
                    <Button icon={<RefreshCw className="size-4" />} loading={loading} onClick={() => void load()}>
                        刷新
                    </Button>
                    <Button type="primary" icon={<Save className="size-4" />} loading={saving} disabled={!setting || !dirty} onClick={() => void handleSave()}>
                        保存配置
                    </Button>
                </>
            }
            scroll
        >
            {loading && !setting ? (
                <div className="admin-settings-stack mwa-page">
                    <Skeleton active paragraph={{ rows: 10 }} />
                </div>
            ) : !setting ? (
                <Alert type="error" showIcon message="无法加载营销工作台配置" description={loadError || "请检查管理员会话后刷新重试"} />
            ) : (
                <div className="admin-settings-stack mwa-page">
                    {/* 顶部四项全宽核心运行指标 */}
                    {stats ? (
                        <div className="mwa-stats-grid">
                            <AdminStatTile label="累计分发主任务" value={stats.totalTasks} detail={`共 ${stats.totalTaskItems} 个平台子任务`} />
                            <AdminStatTile
                                label="已成功发布"
                                value={stats.publishedItems}
                                detail={stats.failedItems ? `失败 ${stats.failedItems} 项` : "暂无失败记录"}
                                trend={stats.publishedItems > 0 ? { value: "运行正常", tone: "success" } : undefined}
                            />
                            <AdminStatTile label="已关联社媒账号" value={stats.connectedAccounts} detail="含国内与海外创作者账号" />
                            <AdminStatTile label="在线浏览器助手" value={stats.activeDevices} detail="已配对活跃扩展设备" />
                        </div>
                    ) : null}

                    {/* 1. 上线检查与功能开放（全宽 2x2 舒展网格） */}
                    <SettingsSectionCard
                        className="mwa-section"
                        layout="stacked"
                        icon={<ListChecks className="size-4" aria-hidden="true" />}
                        title="上线检查与功能开关"
                        description="核对「多平台文案适配」与「AI 视频封面生图」所需的模型或 API 就绪状态；关闭开关后前台立即停止对应 AI 调用。"
                        status={!setting.enabled ? <AdminStatusBadge label="已关闭" tone="neutral" /> : <AdminStatusBadge label={missingCount ? `还差 ${missingCount} 项` : "可以使用"} tone={missingCount ? "warning" : "success"} />}
                        footer={saveFooter()}
                    >
                        <ul className="mwa-readiness-grid">
                            <li className="mwa-readiness-item">
                                <span className="mwa-readiness-icon">
                                    <Megaphone className="size-4" aria-hidden="true" />
                                </span>
                                <div className="mwa-readiness-copy">
                                    <strong>开放营销工作台</strong>
                                    <span>允许前台用户使用多平台营销工作台的 AI 策划、文案适配与封面生成能力。</span>
                                </div>
                                <div className="mwa-inline-actions">
                                    <AdminStatusBadge label={setting.enabled ? "已开放" : "未开放"} tone={setting.enabled ? "success" : "neutral"} />
                                    <Switch aria-label="开放营销工作台" checked={setting.enabled} onChange={(enabled) => patchSetting({ enabled })} />
                                </div>
                            </li>

                            <li className="mwa-readiness-item">
                                <span className="mwa-readiness-icon">
                                    <MessageSquareText className="size-4" aria-hidden="true" />
                                </span>
                                <div className="mwa-readiness-copy">
                                    <strong>平台文案适配（文本 API / 模型）</strong>
                                    <span>{readiness?.textDetail || "用于抖音、小红书、视频号、YouTube、TikTok 等多平台标题、正文与话题适配。"}</span>
                                </div>
                                <div className="mwa-inline-actions">
                                    <AdminStatusBadge label={!setting.copywritingEnabled ? "已停用" : readiness?.textReady ? "已就绪" : "待配置"} tone={!setting.copywritingEnabled ? "neutral" : readiness?.textReady ? "success" : "warning"} />
                                    <Button size="small" onClick={() => scrollToAnchor(TEXT_SECTION_ANCHOR)}>
                                        去配置
                                    </Button>
                                    <Switch aria-label="启用平台文案适配" checked={setting.copywritingEnabled} disabled={!setting.enabled} onChange={(copywritingEnabled) => patchSetting({ copywritingEnabled })} />
                                </div>
                            </li>

                            <li className="mwa-readiness-item">
                                <span className="mwa-readiness-icon">
                                    <Eye className="size-4" aria-hidden="true" />
                                </span>
                                <div className="mwa-readiness-copy">
                                    <strong>封面与商品多模态识图（可选）</strong>
                                    <span>{readiness?.visionDetail || "前台勾选「启用多模态封面帧视觉理解」时读取真实封面与商品外观细节。"}</span>
                                </div>
                                <div className="mwa-inline-actions">
                                    <AdminStatusBadge label={readiness?.visionReady ? "支持识图" : "纯文本模式"} tone={readiness?.visionReady ? "success" : "info"} />
                                    <Button size="small" onClick={() => scrollToAnchor(TEXT_SECTION_ANCHOR)}>
                                        去查看
                                    </Button>
                                </div>
                            </li>

                            <li className="mwa-readiness-item">
                                <span className="mwa-readiness-icon">
                                    <ImageIcon className="size-4" aria-hidden="true" />
                                </span>
                                <div className="mwa-readiness-copy">
                                    <strong>AI 视频封面生成（图片大模型）</strong>
                                    <span>{readiness?.coverDetail || "前台点击「AI生成封面」时，先生成封面大字与构图提示词，再调用图片大模型按平台比例生成高清封面。"}</span>
                                </div>
                                <div className="mwa-inline-actions">
                                    <AdminStatusBadge
                                        label={!setting.coverGenerationEnabled ? "已停用" : readiness?.coverImageReady ? "已就绪" : "待配置"}
                                        tone={!setting.coverGenerationEnabled ? "neutral" : readiness?.coverImageReady ? "success" : "warning"}
                                    />
                                    <Button size="small" onClick={() => scrollToAnchor(COVER_SECTION_ANCHOR)}>
                                        去配置
                                    </Button>
                                    <Switch aria-label="启用 AI 封面图片大模型" checked={setting.coverGenerationEnabled} disabled={!setting.enabled} onChange={(coverGenerationEnabled) => patchSetting({ coverGenerationEnabled })} />
                                </div>
                            </li>
                        </ul>
                    </SettingsSectionCard>

                    {/* 2 & 3. 宽屏并排双栏核心工作区：左「文本 API 设置」、右「视频封面 · 图片大模型配置」 */}
                    <div className="mwa-main-columns">
                        {/* 左栏：平台文案适配 · 文本与多模态 API 配置 */}
                        <div id={TEXT_SECTION_ANCHOR} className="mwa-col">
                            <SettingsSectionCard
                                className="mwa-section"
                                layout="stacked"
                                icon={<MessageSquareText className="size-4" aria-hidden="true" />}
                                title="平台文案适配 · 文本 API 设置"
                                description="配置前台「AI 一键适配全部已选平台 / 适配此平台文案」及「封面标题构图策划」调用的文本大模型。支持直接绑定站点渠道模型，或填写专属文本 API。"
                                status={<AdminStatusBadge label={setting.text.source === "custom_api" ? "独立文本 API" : "站点渠道与模型"} tone={readiness?.textReady ? "success" : "warning"} />}
                                footer={saveFooter(
                                    <>
                                        <Button icon={<Play className="size-3.5" />} loading={testingTarget === "text"} onClick={() => void handleTest("text")}>
                                            测试文本 API
                                        </Button>
                                        <Button icon={<Eye className="size-3.5" />} loading={testingTarget === "vision"} onClick={() => void handleTest("vision")}>
                                            测试识图能力
                                        </Button>
                                    </>,
                                )}
                            >
                                <div className="mwa-body">
                                    <div className="mwa-source-bar">
                                        <AdminSegmented<MarketingModelSource>
                                            ariaLabel="文本模型接入方式"
                                            value={setting.text.source}
                                            onChange={(source) => patchText({ source })}
                                            options={[
                                                { value: "channel_model", label: "绑定站点渠道与模型（上游标准）" },
                                                { value: "custom_api", label: "独立自定义文本 API" },
                                            ]}
                                        />
                                        <div className="mwa-inline-actions">
                                            {setting.text.source === "channel_model" ? (
                                                <>
                                                    <span className="mwa-source-hint">{catalogLoaded ? `目录共 ${catalogCounts.text} 个文本模型（${catalogCounts.vision} 个支持识图）` : ""}</span>
                                                    <Button size="small" icon={<ArrowUpRight className="size-3.5" />} iconPlacement="end" onClick={() => navigate("/admin/channels")}>
                                                        去渠道与模型
                                                    </Button>
                                                </>
                                            ) : (
                                                <span className="mwa-source-hint">API Key 经服务端 AES-GCM 加密落库，不在公开目录暴露</span>
                                            )}
                                        </div>
                                    </div>

                                    {testFeedback.text ? <Alert type={testFeedback.text.ok ? "success" : "error"} showIcon closable message={`文本 API 测试：${testFeedback.text.text}`} /> : null}
                                    {testFeedback.vision ? <Alert type={testFeedback.vision.ok ? "success" : "warning"} showIcon closable message={`多模态识图测试：${testFeedback.vision.text}`} /> : null}

                                    {setting.text.source === "channel_model" ? (
                                        <ol className="mwa-stage-list">
                                            <li className="mwa-stage-card">
                                                <div className="mwa-stage-head">
                                                    <div className="mwa-stage-title-group">
                                                        <span className="mwa-stage-index">1</span>
                                                        <div className="mwa-stage-label">
                                                            <strong>平台文案适配主模型</strong>
                                                            <small>{textPrimaryMissing ? "原保存的模型已停用或下架，请重新选择" : "负责多平台标题、正文、话题标签与封面字构图策划；留空时自动沿用电商 Agent 策划模型"}</small>
                                                        </div>
                                                    </div>
                                                    <div className="mwa-stage-extra">
                                                        <span className="mwa-stage-extra-label">思考等级</span>
                                                        <Select
                                                            style={{ width: 148 }}
                                                            aria-label="平台文案思考等级"
                                                            value={(setting.text.thinkingLevel || "auto") as ThinkingRequest}
                                                            options={THINKING_REQUEST_OPTIONS}
                                                            onChange={(thinkingLevel) => patchText({ thinkingLevel })}
                                                        />
                                                    </div>
                                                </div>

                                                <div className="mwa-stage-pickers">
                                                    <PickerField label="主模型" hasSelection={hasRef(setting.text.model)} clearAriaLabel="清除平台文案主模型" onClear={() => patchText({ model: {}, fallback: {} })}>
                                                        <ModelPicker
                                                            config={pickerConfig}
                                                            catalogSource="provided"
                                                            capability="text"
                                                            value={textPrimaryPicker}
                                                            fullWidth
                                                            showSelectedPrice={false}
                                                            className="creation-model-picker"
                                                            placeholder="选择文案主模型（留空默认沿用电商 Agent 模型）"
                                                            onChange={(val) => {
                                                                const nextRef = refFromPickerValue(pickerConfig, val);
                                                                const clearFb = val && val === textFallbackPicker;
                                                                patchText({
                                                                    model: nextRef,
                                                                    ...(clearFb ? { fallback: {} } : {}),
                                                                });
                                                            }}
                                                        />
                                                    </PickerField>

                                                    <PickerField label="备用模型（主模型异常时自动切换）" hasSelection={hasRef(setting.text.fallback)} clearAriaLabel="清除平台文案备用模型" onClear={() => patchText({ fallback: {} })}>
                                                        <ModelPicker
                                                            config={pickerConfig}
                                                            catalogSource="provided"
                                                            capability="text"
                                                            value={textFallbackPicker}
                                                            fullWidth
                                                            showSelectedPrice={false}
                                                            className="creation-model-picker"
                                                            placeholder="可选：选择文案备用模型"
                                                            modelDisabledReason={(val) => (val === textPrimaryPicker ? "已是主模型" : "")}
                                                            onChange={(val) => patchText({ fallback: refFromPickerValue(pickerConfig, val) })}
                                                        />
                                                    </PickerField>
                                                </div>
                                            </li>

                                            <li className="mwa-stage-card">
                                                <div className="mwa-stage-head">
                                                    <div className="mwa-stage-title-group">
                                                        <span className="mwa-stage-index">2</span>
                                                        <div className="mwa-stage-label">
                                                            <strong>封面与商品视觉识图模型（可选）</strong>
                                                            <small>前台开启「多模态封面帧视觉理解」时读取真实封面与商品外观细节；留空则自动复用上方支持识图的文案模型</small>
                                                        </div>
                                                    </div>
                                                </div>

                                                <div className="mwa-stage-pickers">
                                                    <PickerField label="识图主模型（可选）" hasSelection={hasRef(setting.text.visionModel)} clearAriaLabel="清除视觉识图主模型" onClear={() => patchText({ visionModel: {}, visionFallback: {} })}>
                                                        <ModelPicker
                                                            config={pickerConfig}
                                                            catalogSource="provided"
                                                            capability="text"
                                                            value={visionPrimaryPicker}
                                                            fullWidth
                                                            showSelectedPrice={false}
                                                            className="creation-model-picker"
                                                            placeholder="可选：单独指定支持看图的文本模型"
                                                            modelDisabledReason={visionDisabledReason}
                                                            onChange={(val) => {
                                                                const nextRef = refFromPickerValue(pickerConfig, val);
                                                                const clearFb = val && val === visionFallbackPicker;
                                                                patchText({
                                                                    visionModel: nextRef,
                                                                    ...(clearFb ? { visionFallback: {} } : {}),
                                                                });
                                                            }}
                                                        />
                                                    </PickerField>

                                                    <PickerField label="识图备用模型（可选）" hasSelection={hasRef(setting.text.visionFallback)} clearAriaLabel="清除视觉识图备用模型" onClear={() => patchText({ visionFallback: {} })}>
                                                        <ModelPicker
                                                            config={pickerConfig}
                                                            catalogSource="provided"
                                                            capability="text"
                                                            value={visionFallbackPicker}
                                                            fullWidth
                                                            showSelectedPrice={false}
                                                            className="creation-model-picker"
                                                            placeholder="可选：选择识图备用模型"
                                                            modelDisabledReason={(val) => (val === visionPrimaryPicker ? "已是识图主模型" : visionDisabledReason(val))}
                                                            onChange={(val) => patchText({ visionFallback: refFromPickerValue(pickerConfig, val) })}
                                                        />
                                                    </PickerField>
                                                </div>
                                            </li>
                                        </ol>
                                    ) : (
                                        <div className="mwa-form-grid">
                                            <Field label="接口协议" hint="支持标准 OpenAI 兼容网关（如 DeepSeek、火山方舟 OpenAI 兼容、NewAPI、OpenRouter）及 Claude 原生接口">
                                                <Select value={setting.text.customApi.protocol || "chat-completion"} options={TEXT_CUSTOM_PROTOCOLS} onChange={(protocol) => patchTextCustom({ protocol })} />
                                            </Field>
                                            <Field label="API Base URL" hint="例如 https://api.openai.com/v1 或 https://ark.cn-beijing.volces.com/api/v3">
                                                <Input value={setting.text.customApi.baseUrl || ""} placeholder="https://api.openai.com/v1" onChange={(e) => patchTextCustom({ baseUrl: e.target.value })} />
                                            </Field>
                                            <Field
                                                label="API Key"
                                                hint="仅保存在后端加密配置中，不会下发给浏览器客户端"
                                                extra={
                                                    setting.text.customApi.hasApiKey && !setting.text.customApi.clearApiKey ? (
                                                        <Button size="small" type="link" danger onClick={() => patchTextCustom({ apiKey: "", clearApiKey: true })}>
                                                            清除已存密钥
                                                        </Button>
                                                    ) : null
                                                }
                                            >
                                                <Input.Password
                                                    value={setting.text.customApi.apiKey || ""}
                                                    placeholder={setting.text.customApi.hasApiKey && !setting.text.customApi.clearApiKey ? `${configuredSecretText}（${setting.text.customApi.maskedApiKey || "已加密"}）` : "输入文本 API Key"}
                                                    onChange={(e) => patchTextCustom({ apiKey: e.target.value, clearApiKey: false })}
                                                />
                                            </Field>
                                            <Field label="文案模型名称（Model ID）" hint="例如 gpt-4.1、deepseek-chat、doubao-seed-1-6-250615、gemini-2.5-flash">
                                                <Input value={setting.text.customApi.model || ""} placeholder="例如 gpt-4.1 或 deepseek-chat" onChange={(e) => patchTextCustom({ model: e.target.value })} />
                                            </Field>
                                            <Field label="独立多模态识图模型 ID（可选）" hint="若上方主模型本身支持看图可留空；若主模型为纯文本模型（如 deepseek-chat），可在此填多模态模型 ID">
                                                <Input value={setting.text.customApi.visionModel || ""} placeholder="留空则默认共用上方文案模型 ID" onChange={(e) => patchTextCustom({ visionModel: e.target.value })} />
                                            </Field>
                                            <Field label="思考等级" hint="仅对支持推理档位控制的模型生效">
                                                <Select value={(setting.text.thinkingLevel || "auto") as ThinkingRequest} options={THINKING_REQUEST_OPTIONS} onChange={(thinkingLevel) => patchText({ thinkingLevel })} />
                                            </Field>
                                            <div className="mwa-field is-full">
                                                <div className="mwa-switch-row">
                                                    <div>
                                                        <strong>支持多模态图片输入（封面/商品图视觉卖点识别）</strong>
                                                        <span>开启后，前台勾选「启用多模态封面帧视觉理解」时会将封面或商品缩略图一并传入该接口。</span>
                                                    </div>
                                                    <Switch checked={Boolean(setting.text.customApi.supportsVision)} onChange={(supportsVision) => patchTextCustom({ supportsVision })} />
                                                </div>
                                            </div>
                                        </div>
                                    )}

                                    <Field full label="平台文案补充规范（可选）" hint="附加在营销文案系统提示词末尾，对全站所有用户生效。可用于统一品牌禁用词、行业合规要求或行文口吻。">
                                        <Input.TextArea
                                            value={setting.text.systemPromptAppend || ""}
                                            maxLength={2000}
                                            autoSize={{ minRows: 2, maxRows: 6 }}
                                            placeholder="例如：严格遵循化妆品/服饰广告合规，禁止出现绝对化用语，国内平台优先突出场景痛点与穿搭质感。"
                                            onChange={(e) => patchText({ systemPromptAppend: e.target.value })}
                                        />
                                    </Field>
                                </div>
                            </SettingsSectionCard>
                        </div>

                        {/* 右栏：视频封面设置 · 图片大模型配置 */}
                        <div id={COVER_SECTION_ANCHOR} className="mwa-col">
                            <SettingsSectionCard
                                className="mwa-section"
                                layout="stacked"
                                icon={<Layers3 className="size-4" aria-hidden="true" />}
                                title="视频封面设置 · 图片大模型配置"
                                description="配置前台营销工作台点击「AI生成封面」时调用的图片生成大模型。系统会先按当前平台封面比例（如小红书/抖音 3:4、YouTube/B站 16:9、TikTok 9:16）策划构图提示词，再调用此处配置的图片大模型直出高清封面。"
                                status={<AdminStatusBadge label={setting.cover.source === "custom_api" ? "独立图片大模型 API" : "站点渠道与模型"} tone={readiness?.coverImageReady ? "success" : "warning"} />}
                                footer={saveFooter(
                                    <Button icon={<Sparkles className="size-3.5" />} loading={testingTarget === "cover"} onClick={() => void handleTest("cover")}>
                                        测试图片大模型生图
                                    </Button>,
                                )}
                            >
                                <div className="mwa-body">
                                    <div className="mwa-source-bar">
                                        <AdminSegmented<MarketingModelSource>
                                            ariaLabel="封面图片大模型接入方式"
                                            value={setting.cover.source}
                                            onChange={(source) => patchCover({ source })}
                                            options={[
                                                { value: "channel_model", label: "绑定站点渠道与模型（上游标准）" },
                                                { value: "custom_api", label: "独立自定义图片大模型 API" },
                                            ]}
                                        />
                                        <div className="mwa-inline-actions">
                                            {setting.cover.source === "channel_model" ? (
                                                <>
                                                    <span className="mwa-source-hint">{catalogLoaded ? `目录共 ${catalogCounts.image} 个生成式图片大模型` : ""}</span>
                                                    <Button size="small" icon={<ArrowUpRight className="size-3.5" />} iconPlacement="end" onClick={() => navigate("/admin/channels")}>
                                                        去渠道与模型
                                                    </Button>
                                                </>
                                            ) : (
                                                <span className="mwa-source-hint">支持 OpenAI Images、火山方舟 Seedream、即梦、Gemini Image 与 Grok Image</span>
                                            )}
                                        </div>
                                    </div>

                                    {testFeedback.cover ? <Alert type={testFeedback.cover.ok ? "success" : "error"} showIcon closable message={`封面图片大模型测试：${testFeedback.cover.text}`} /> : null}

                                    {setting.cover.source === "channel_model" ? (
                                        <>
                                            {catalogLoaded && catalogCounts.image === 0 ? (
                                                <Alert
                                                    type="warning"
                                                    showIcon
                                                    message="当前站点目录还没有已启用的生成式图片模型"
                                                    description="画布抠图/消除等工具节点不参与封面文生图。请前往「渠道与模型」启用图片生成大模型（如 Seedream、GPT Image、Gemini Image、即梦等），或切换到「独立自定义图片大模型 API」直接填写密钥。"
                                                    action={
                                                        <Button size="small" icon={<ArrowUpRight className="size-3.5" />} iconPlacement="end" onClick={() => navigate("/admin/channels")}>
                                                            去渠道管理
                                                        </Button>
                                                    }
                                                />
                                            ) : null}

                                            <ol className="mwa-stage-list">
                                                <li className="mwa-stage-card">
                                                    <div className="mwa-stage-head">
                                                        <div className="mwa-stage-title-group">
                                                            <span className="mwa-stage-index">1</span>
                                                            <div className="mwa-stage-label">
                                                                <strong>AI 封面生成图片大模型</strong>
                                                                <small>{coverPrimaryMissing ? "原保存的图片模型已停用或下架，请重新选择" : "按目标发布平台比例直出高清视频封面；主模型异常时自动切换备用图片模型"}</small>
                                                            </div>
                                                        </div>
                                                    </div>

                                                    <div className="mwa-stage-pickers">
                                                        <PickerField label="封面生图主模型" hasSelection={hasRef(setting.cover.model)} clearAriaLabel="清除封面生图主模型" onClear={() => patchCover({ model: {}, fallback: {} })}>
                                                            <ModelPicker
                                                                config={pickerConfig}
                                                                catalogSource="provided"
                                                                capability="image"
                                                                value={coverPrimaryPicker}
                                                                fullWidth
                                                                showSelectedPrice={false}
                                                                className="creation-model-picker"
                                                                placeholder="选择封面生图主模型（留空默认取站点可用生图模型）"
                                                                onChange={(val) => {
                                                                    const nextRef = refFromPickerValue(pickerConfig, val);
                                                                    const clearFb = val && val === coverFallbackPicker;
                                                                    patchCover({
                                                                        model: nextRef,
                                                                        ...(clearFb ? { fallback: {} } : {}),
                                                                    });
                                                                }}
                                                            />
                                                        </PickerField>

                                                        <PickerField label="备用图片大模型（可选）" hasSelection={hasRef(setting.cover.fallback)} clearAriaLabel="清除封面生图备用模型" onClear={() => patchCover({ fallback: {} })}>
                                                            <ModelPicker
                                                                config={pickerConfig}
                                                                catalogSource="provided"
                                                                capability="image"
                                                                value={coverFallbackPicker}
                                                                fullWidth
                                                                showSelectedPrice={false}
                                                                className="creation-model-picker"
                                                                placeholder="可选：选择备用图片大模型"
                                                                modelDisabledReason={(val) => (val === coverPrimaryPicker ? "已是封面主模型" : "")}
                                                                onChange={(val) => patchCover({ fallback: refFromPickerValue(pickerConfig, val) })}
                                                            />
                                                        </PickerField>
                                                    </div>
                                                </li>
                                            </ol>
                                        </>
                                    ) : (
                                        <div className="mwa-form-grid">
                                            <Field label="生图接口协议" hint="选择上游图片大模型的真实调用协议">
                                                <Select value={setting.cover.customApi.protocol || "openai-image"} options={COVER_CUSTOM_PROTOCOLS} onChange={(protocol) => patchCoverCustom({ protocol })} />
                                            </Field>
                                            <Field label="API Base URL" hint="例如 https://api.openai.com/v1 或 https://ark.cn-beijing.volces.com/api/v3">
                                                <Input value={setting.cover.customApi.baseUrl || ""} placeholder="https://api.openai.com/v1" onChange={(e) => patchCoverCustom({ baseUrl: e.target.value })} />
                                            </Field>
                                            <Field
                                                label="API Key / Access Key"
                                                hint="仅保存在后端加密配置中"
                                                extra={
                                                    setting.cover.customApi.hasApiKey && !setting.cover.customApi.clearApiKey ? (
                                                        <Button size="small" type="link" danger onClick={() => patchCoverCustom({ apiKey: "", clearApiKey: true })}>
                                                            清除已存密钥
                                                        </Button>
                                                    ) : null
                                                }
                                            >
                                                <Input.Password
                                                    value={setting.cover.customApi.apiKey || ""}
                                                    placeholder={setting.cover.customApi.hasApiKey && !setting.cover.customApi.clearApiKey ? `${configuredSecretText}（${setting.cover.customApi.maskedApiKey || "已加密"}）` : "输入图片大模型 API Key"}
                                                    onChange={(e) => patchCoverCustom({ apiKey: e.target.value, clearApiKey: false })}
                                                />
                                            </Field>
                                            <Field label="图片大模型名称（Model ID）" hint="例如 gpt-image-1、doubao-seedream-3-0-t2i-250415、gemini-2.5-flash-image">
                                                <Input value={setting.cover.customApi.model || ""} placeholder="例如 gpt-image-1 或 doubao-seedream-3-0-t2i-250415" onChange={(e) => patchCoverCustom({ model: e.target.value })} />
                                            </Field>
                                            {setting.cover.customApi.protocol === "volcengine-jimeng-image" ? (
                                                <Field
                                                    full
                                                    label="Secret Key（火山即梦 AK/SK 协议必填）"
                                                    extra={
                                                        setting.cover.customApi.hasSecretKey && !setting.cover.customApi.clearSecretKey ? (
                                                            <Button size="small" type="link" danger onClick={() => patchCoverCustom({ secretKey: "", clearSecretKey: true })}>
                                                                清除 Secret Key
                                                            </Button>
                                                        ) : null
                                                    }
                                                >
                                                    <Input.Password
                                                        value={setting.cover.customApi.secretKey || ""}
                                                        placeholder={
                                                            setting.cover.customApi.hasSecretKey && !setting.cover.customApi.clearSecretKey ? `${configuredSecretText}（${setting.cover.customApi.maskedSecret || "已加密"}）` : "输入火山引擎 Secret Key"
                                                        }
                                                        onChange={(e) => patchCoverCustom({ secretKey: e.target.value, clearSecretKey: false })}
                                                    />
                                                </Field>
                                            ) : null}
                                        </div>
                                    )}

                                    <div className="mwa-form-grid">
                                        <Field label="默认封面画质档位" hint="若所选图片大模型支持 quality 参数则自动应用，否则使用模型默认档位">
                                            <Select value={setting.cover.quality || "auto"} options={COVER_QUALITY_OPTIONS} onChange={(quality) => patchCover({ quality })} />
                                        </Field>
                                        <Field label="默认封面分辨率" hint="支持分辨率档位的图片模型（如 Gemini Image / Seedream）将优先按此规格输出">
                                            <Select value={setting.cover.resolution || ""} options={COVER_RESOLUTION_OPTIONS} onChange={(resolution) => patchCover({ resolution })} />
                                        </Field>
                                        <div className="mwa-field is-full">
                                            <div className="mwa-switch-row">
                                                <div>
                                                    <strong>自动携带商品图 / 视频当前帧作为生图视觉参考（图生图垫图）</strong>
                                                    <span>开启后，若视频关联了商品实拍图或已有预览帧、且所选图片大模型支持参考图输入，将自动传入以保持商品外观一致；仅支持文生图的模型会自动退回纯提示词生图。</span>
                                                </div>
                                                <Switch checked={setting.cover.useReferenceImage} onChange={(useReferenceImage) => patchCover({ useReferenceImage })} />
                                            </div>
                                        </div>
                                        <Field full label="封面视觉风格补充提示词（可选）" hint="附加在每次 AI 生成封面的构图提示词后，统一控制全站营销封面的光影质感与构图要求。">
                                            <Input.TextArea
                                                value={setting.cover.stylePrompt || ""}
                                                maxLength={1000}
                                                autoSize={{ minRows: 2, maxRows: 5 }}
                                                placeholder="例如：高对比度电商商业摄影光影，商品主体清晰居中，上方预留干净标题排版区，无杂乱水印。"
                                                onChange={(e) => patchCover({ stylePrompt: e.target.value })}
                                            />
                                        </Field>
                                    </div>
                                </div>
                            </SettingsSectionCard>
                        </div>
                    </div>

                    {/* 4. 分发平台开放控制（全宽自适应多列网格） */}
                    {platforms.length > 0 ? (
                        <SettingsSectionCard
                            className="mwa-section"
                            layout="stacked"
                            icon={<Globe className="size-4" aria-hidden="true" />}
                            title="分发平台开放管理"
                            description="控制前台营销工作台展示哪些国内外内容平台。关闭某个平台后，前台不再展示该平台卡片，已保存的历史发布记录不受影响。"
                            status={<AdminStatusBadge label={`已开放 ${platforms.length - (setting.disabledPlatforms?.length || 0)} / ${platforms.length}`} tone="info" />}
                            footer={saveFooter()}
                        >
                            <div className="mwa-platforms-grid">
                                {platforms.map((plat) => {
                                    const enabled = !(setting.disabledPlatforms || []).includes(plat.id);
                                    return (
                                        <div key={plat.id} className={`mwa-platform-card${enabled ? "" : " is-disabled"}`}>
                                            <div className="mwa-platform-meta">
                                                <div className="mwa-platform-title">
                                                    <span>{plat.name}</span>
                                                    <AdminStatusBadge label={plat.region === "domestic" ? "国内" : "海外"} tone={plat.region === "domestic" ? "info" : "neutral"} />
                                                </div>
                                                <div className="mwa-platform-sub">
                                                    封面比例：{plat.coverRatios.join(" / ") || "默认"} · 话题 ≤{plat.limits.maxHashtags} 个
                                                </div>
                                            </div>
                                            <Switch aria-label={`开放${plat.name}`} checked={enabled} onChange={(checked) => togglePlatformEnabled(plat.id, checked)} />
                                        </div>
                                    );
                                })}
                            </div>
                        </SettingsSectionCard>
                    ) : null}
                </div>
            )}
        </AdminPageFrame>
    );
}
