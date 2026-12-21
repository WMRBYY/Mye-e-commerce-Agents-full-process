import { Check, Film, RefreshCw, Search, X } from "lucide-react";
import { useEffect, useMemo, useState } from "react";

import { MarketingPillButton, MarketingPillTabs } from "@/pages/marketing/marketing-ui";
import { formatBytes, formatDuration } from "@/pages/marketing/platform-icons";
import { listMarketingAssets, type MarketingVideoAsset } from "@/services/api/marketing";

const SOURCE_FILTERS = [
    { id: "", label: "全部来源" },
    { id: "video_replication", label: "视频复刻" },
    { id: "video_creation", label: "视频创作" },
    { id: "lingxi_hub", label: "灵犀中枢" },
    { id: "viral_video", label: "爆款视频" },
    { id: "video_generation", label: "普通视频生成" },
    { id: "canvas_video", label: "无限画布" },
    { id: "drama_final", label: "AI短剧成片" },
    { id: "timeline_render", label: "时间线渲染" },
    { id: "works_library", label: "历史作品" },
    { id: "local_upload", label: "本地上传" },
];

export function AssetPickerModal({
    open,
    onClose,
    initialSelectedIds,
    onConfirm,
}: {
    open: boolean;
    onClose: () => void;
    initialSelectedIds: string[];
    onConfirm: (assets: MarketingVideoAsset[]) => void;
}) {
    const [sourceType, setSourceType] = useState("");
    const [keyword, setKeyword] = useState("");
    const [loading, setLoading] = useState(false);
    const [assets, setAssets] = useState<MarketingVideoAsset[]>([]);
    const [selectedMap, setSelectedMap] = useState<Map<string, MarketingVideoAsset>>(new Map());
    const [error, setError] = useState("");

    const loadAssets = async (src: string, q: string) => {
        setLoading(true);
        setError("");
        try {
            const list = await listMarketingAssets({ sourceType: src || undefined, q: q.trim() || undefined, pageSize: 120 });
            setAssets(list);
            setSelectedMap((prev) => {
                if (prev.size > 0) return prev;
                const next = new Map<string, MarketingVideoAsset>();
                for (const item of list) {
                    if (initialSelectedIds.includes(item.assetId)) {
                        next.set(item.assetId, item);
                    }
                }
                return next;
            });
        } catch (err) {
            setError(err instanceof Error ? err.message : "读取视频作品列表失败");
        } finally {
            setLoading(false);
        }
    };

    useEffect(() => {
        if (!open) return;
        setSelectedMap(new Map());
        void loadAssets(sourceType, keyword);
    }, [open, sourceType]);

    const filteredAssets = useMemo(() => {
        const kw = keyword.trim().toLowerCase();
        if (!kw) return assets;
        return assets.filter(
            (a) =>
                a.title.toLowerCase().includes(kw) ||
                a.productInfo?.name?.toLowerCase().includes(kw) ||
                a.sourceLabel.toLowerCase().includes(kw),
        );
    }, [assets, keyword]);

    if (!open) return null;

    const toggleAsset = (asset: MarketingVideoAsset) => {
        setSelectedMap((prev) => {
            const next = new Map(prev);
            if (next.has(asset.assetId)) {
                next.delete(asset.assetId);
            } else {
                next.set(asset.assetId, asset);
            }
            return next;
        });
    };

    return (
        <div className="mkt-modal-backdrop" role="dialog" aria-modal="true" aria-label="从我的作品选择发布视频">
            <div className="mkt-modal" style={{ maxWidth: 920 }}>
                <div className="mkt-modal-head">
                    <div>
                        <h3>从站内作品选择视频（支持单选与批量加入发布计划）</h3>
                        <p className="mt-0.5 text-xs text-[var(--mkt-muted)]">
                            直接关联现有云端视频与商品策划信息，无需手动下载或重复上传。
                        </p>
                    </div>
                    <button type="button" className="mkt-btn mkt-btn-ghost" onClick={onClose} aria-label="关闭">
                        <X className="size-4" />
                    </button>
                </div>

                <div className="mkt-modal-body flex flex-col gap-4">
                    <div className="flex flex-wrap items-center justify-between gap-2.5">
                        <div className="relative min-w-[240px] flex-1">
                            <Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-[var(--mkt-muted)]" />
                            <input
                                type="text"
                                className="mkt-input"
                                style={{ paddingLeft: 34 }}
                                placeholder="搜索视频标题、商品名称或创作提示词…"
                                value={keyword}
                                onChange={(e) => setKeyword(e.target.value)}
                            />
                        </div>
                        <button type="button" className="mkt-btn" disabled={loading} onClick={() => void loadAssets(sourceType, keyword)}>
                            <RefreshCw className={`size-3.5 ${loading ? "animate-spin" : ""}`} />
                            刷新列表
                        </button>
                    </div>

                    <MarketingPillTabs
                        id="mkt-asset-picker-source"
                        size="sm"
                        tone="accent"
                        ariaLabel="视频作品来源筛选"
                        value={sourceType}
                        onChange={setSourceType}
                        items={SOURCE_FILTERS.map((f) => ({ key: f.id, label: f.label }))}
                    />

                    {error ? <div className="mkt-subcard text-xs text-red-400">{error}</div> : null}

                    {loading ? (
                        <div className="py-16 text-center text-sm text-[var(--mkt-muted)]">正在读取当前工作空间的已完成视频资产…</div>
                    ) : filteredAssets.length === 0 ? (
                        <div className="py-16 text-center">
                            <Film className="mx-auto mb-2 size-8 text-[var(--mkt-muted)]" />
                            <p className="text-sm text-[var(--mkt-text-2)]">暂无符合筛选条件的已完成视频作品</p>
                            <p className="mt-1 text-xs text-[var(--mkt-muted)]">您可以在视频复刻、视频创作、画布或作品中心生成视频，或直接本地上传。</p>
                        </div>
                    ) : (
                        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
                            {filteredAssets.map((item) => {
                                const selected = selectedMap.has(item.assetId);
                                return (
                                    <div
                                        key={item.assetId}
                                        role="button"
                                        tabIndex={0}
                                        onClick={() => toggleAsset(item)}
                                        onKeyDown={(e) => {
                                            if (e.key === "Enter" || e.key === " ") {
                                                e.preventDefault();
                                                toggleAsset(item);
                                            }
                                        }}
                                        className="mkt-platform-card"
                                        data-selected={selected || undefined}
                                        style={{ padding: 10 }}
                                    >
                                        <div
                                            className="relative flex aspect-video w-full items-center justify-center overflow-hidden rounded-lg bg-[#0b0c0f]"
                                            style={{ border: "1px solid var(--mkt-border)" }}
                                        >
                                            {item.coverUrl ? (
                                                <img src={item.coverUrl} alt={item.title} className="h-full w-full object-contain" loading="lazy" />
                                            ) : (
                                                <video src={item.videoUrl} preload="metadata" muted className="h-full w-full object-contain" />
                                            )}
                                            <span className="absolute left-2 top-2 rounded bg-black/75 px-1.5 py-0.5 text-[11px] text-white">
                                                {item.sourceLabel}
                                            </span>
                                            {item.duration > 0 ? (
                                                <span className="absolute bottom-1.5 right-1.5 rounded bg-black/75 px-1.5 py-0.5 text-[11px] text-white">
                                                    {formatDuration(item.duration)}
                                                </span>
                                            ) : null}
                                            {selected ? (
                                                <span
                                                    className="absolute right-2 top-2 grid size-6 place-items-center rounded-full"
                                                    style={{ background: "var(--mkt-accent)", color: "var(--mkt-primary-fg)" }}
                                                >
                                                    <Check className="size-3.5" strokeWidth={2.6} />
                                                </span>
                                            ) : null}
                                        </div>
                                        <div className="min-w-0">
                                            <div className="truncate text-xs font-semibold text-[var(--mkt-text)]" title={item.title}>
                                                {item.title || "未命名视频作品"}
                                            </div>
                                            <div className="mt-1 flex items-center justify-between text-[11px] text-[var(--mkt-muted)]">
                                                <span>{item.width && item.height ? `${item.width}×${item.height}` : "原始比例"}</span>
                                                <span>{formatBytes(item.fileSize)}</span>
                                            </div>
                                            {item.productInfo?.name ? (
                                                <div className="mt-1 truncate text-[11px] text-[var(--mkt-accent-text)]">商品：{item.productInfo.name}</div>
                                            ) : null}
                                        </div>
                                    </div>
                                );
                            })}
                        </div>
                    )}
                </div>

                <div className="mkt-modal-foot justify-between">
                    <span className="text-xs text-[var(--mkt-text-2)]">
                        已选择 <strong>{selectedMap.size}</strong> 个视频{selectedMap.size > 1 ? "（进入工作台后可分别编辑每条视频的各平台文案）" : ""}
                    </span>
                    <div className="flex items-center gap-2">
                        <MarketingPillButton variant="subtle" onClick={onClose}>
                            取消
                        </MarketingPillButton>
                        <MarketingPillButton
                            variant="primary"
                            size="sm"
                            disabled={selectedMap.size === 0}
                            onClick={() => {
                                onConfirm(Array.from(selectedMap.values()));
                                onClose();
                            }}
                        >
                            加入营销工作台（{selectedMap.size}）
                        </MarketingPillButton>
                    </div>
                </div>
            </div>
        </div>
    );
}
