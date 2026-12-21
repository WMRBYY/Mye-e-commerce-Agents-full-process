import type { NavigateFunction } from "react-router";

import { workspacePath } from "@/lib/workspace-routes";

export type MarketingQuickPublishContext = {
    sourceHint?: string;
    productName?: string;
    sellingPoints?: string[];
    prompt?: string;
    scriptSummary?: string;
    scheduledDate?: string;
};

/**
 * 统一构造进入「营销工作台 · 多平台发布」的路由地址。
 * 支持单个视频或批量多个视频资产引用（例如 `vr:<outputId>`, `asset:<assetId>`, `drama:<episodeId>`, `clip:<projectId>`, `res:<resourceId>`）。
 */
export function buildMarketingPublishUrl(assetIds: string[], options?: { scheduledDate?: string; teamId?: string }) {
    const uniqueIds = Array.from(new Set(assetIds.map((id) => id.trim()).filter(Boolean)));
    const search = new URLSearchParams();
    if (uniqueIds.length > 0) {
        search.set("assets", uniqueIds.join(","));
    }
    if (options?.scheduledDate) {
        search.set("date", options.scheduledDate);
    }
    const base = workspacePath("/marketing/publish", options?.teamId);
    const qs = search.toString();
    return qs ? `${base}?${qs}` : base;
}

export function openMarketingPublish(navigate: NavigateFunction, assetIds: string[], context?: MarketingQuickPublishContext) {
    const url = buildMarketingPublishUrl(assetIds, { scheduledDate: context?.scheduledDate });
    navigate(url, context ? { state: { marketingContext: context } } : undefined);
}
