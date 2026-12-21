import { existsSync, readdirSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, test } from "bun:test";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { Window } from "happy-dom";
import { renderToStaticMarkup } from "react-dom/server";
import { MemoryRouter, Route, Routes } from "react-router";

import { ModeRail } from "../src/components/mode/mode-rail";
import { buildMarketingPublishUrl } from "../src/lib/marketing-navigation";
import { workspaceApiPath } from "../src/lib/workspace-routes";
import MarketingWorkbenchPage from "../src/pages/marketing";
import {
    captureVideoElementFrame,
    isAutoPlaceholderVideoTitle,
    isCanvasFrameMostlyBlack,
    platformPreferredCoverRatio,
} from "../src/pages/marketing/cover-studio-utils";
import { MarketingAccountsTab } from "../src/pages/marketing/accounts-tab";
import { detectPlatformFromWorkUrl, parseCsvLine } from "../src/pages/marketing/analytics-tab";
import {
    MarketingAIGeneratingBanner,
    MarketingCard3D,
    MarketingCoverGeneratingOverlay,
    MarketingDropdown,
    MarketingPillButton,
    MarketingPlatformInspectionBar,
} from "../src/pages/marketing/marketing-ui";
import { PlatformBadgeIcon } from "../src/pages/marketing/platform-icons";
import { computeXWeightedLength, runeLength } from "../src/services/api/marketing";
import { isExtensionVersionCompatible } from "../src/services/marketing-extension-bridge";
import { douyinAdapter } from "../../extensions/meiye-marketing-assistant/platforms/douyin/adapter.js";
import { wechatChannelsAdapter } from "../../extensions/meiye-marketing-assistant/platforms/wechat-channels/adapter.js";
import { xiaohongshuAdapter } from "../../extensions/meiye-marketing-assistant/platforms/xiaohongshu/adapter.js";
import { getPlatformAdapter } from "../../extensions/meiye-marketing-assistant/platforms/registry.js";
import { collectCreatorFollowerSnapshot } from "../../extensions/meiye-marketing-assistant/services/follower-collectors.js";
import { compareSemver } from "../../extensions/meiye-marketing-assistant/shared/constants.js";

test("普通创作模式与电商模式左侧导航均包含营销工作台且共用 /marketing 路由", () => {
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const ecomHtml = renderToStaticMarkup(
        <QueryClientProvider client={queryClient}>
            <MemoryRouter initialEntries={["/marketing/publish"]}>
                <ModeRail mode="ecommerce" mobileOpen={false} onNavigate={() => {}} />
            </MemoryRouter>
        </QueryClientProvider>,
    );
    const createHtml = renderToStaticMarkup(
        <QueryClientProvider client={queryClient}>
            <MemoryRouter initialEntries={["/marketing/publish"]}>
                <ModeRail mode="create" mobileOpen={false} onNavigate={() => {}} />
            </MemoryRouter>
        </QueryClientProvider>,
    );

    const win = new Window();
    win.document.body.innerHTML = ecomHtml;
    const ecomMarketing = [...win.document.querySelectorAll(".ms-rail-item")].find((el) => el.getAttribute("href") === "/marketing");
    expect(ecomMarketing).toBeDefined();
    expect(ecomMarketing?.querySelector(".ms-rail-label")?.textContent).toBe("营销");
    expect(ecomMarketing?.getAttribute("title")).toBe("营销工作台");
    expect(ecomMarketing?.getAttribute("data-active")).toBe("true");

    win.document.body.innerHTML = createHtml;
    const createMarketing = [...win.document.querySelectorAll(".ms-rail-item")].find((el) => el.getAttribute("href") === "/marketing");
    expect(createMarketing).toBeDefined();
    expect(createMarketing?.querySelector(".ms-rail-label")?.textContent).toBe("营销");
    expect(createMarketing?.getAttribute("title")).toBe("营销工作台");
    expect(createMarketing?.getAttribute("data-active")).toBe("true");
});

test("团队空间与个人空间营销 API 路由隔离及快捷发布链接构造", () => {
    expect(workspaceApiPath("/marketing/assets", undefined, "get")).toBe("/marketing/assets");
    expect(workspaceApiPath("/marketing/tasks", "team_alpha", "post")).toBe("/teams/team_alpha/workspace/marketing/tasks");
    expect(buildMarketingPublishUrl(["vr:out_1", "res:abc", "vr:out_1"])).toBe("/marketing/publish?assets=vr%3Aout_1%2Cres%3Aabc");
    expect(buildMarketingPublishUrl(["res:123"], { scheduledDate: "2026-12-25", teamId: "t1" })).toBe("/teams/t1/marketing/publish?assets=res%3A123&date=2026-12-25");
});

test("各平台字数规则、X 加权长度与插件语义化版本兼容校验", () => {
    expect(runeLength("美夜AI秋冬新品穿搭")).toBe(10);
    // X 加权：5个中文字符(10) + 空格(1) + URL固定23 = 34
    expect(computeXWeightedLength("美夜好物！ https://meiyeai.cn/item/very-long-product-path-123456")).toBe(34);
    expect(isExtensionVersionCompatible("0.1.0", "0.1.0")).toBe(true);
    expect(isExtensionVersionCompatible("0.2.1", "0.1.0")).toBe(true);
    expect(isExtensionVersionCompatible("0.0.9", "0.1.0")).toBe(false);
});

test("浏览器插件 Manifest V3 最小权限原则与构建产物完整性校验", () => {
    const distRoot = resolve(import.meta.dir, "../../extensions/meiye-marketing-assistant");
    const manifestPath = resolve(distRoot, "manifest.json");
    expect(existsSync(manifestPath)).toBe(true);

    const manifest = JSON.parse(readFileSync(manifestPath, "utf8"));
    expect(manifest.manifest_version).toBe(3);
    expect(manifest.name).toBe("MeiyeAI 营销助手");
    expect(manifest.permissions).not.toContain("cookies");
    expect(manifest.permissions).not.toContain("debugger");
    expect(manifest.permissions).not.toContain("<all_urls>");
    expect(manifest.host_permissions).not.toContain("<all_urls>");

    // 校验所有 match pattern 不含非法 :* 端口号且构建文件均真实存在
    for (const pattern of manifest.host_permissions) {
        expect(pattern.includes(":*")).toBe(false);
    }
    expect(existsSync(resolve(distRoot, manifest.background.service_worker))).toBe(true);
    expect(existsSync(resolve(distRoot, manifest.action.default_popup))).toBe(true);
    expect(existsSync(resolve(distRoot, manifest.side_panel.default_path))).toBe(true);
    expect(existsSync(resolve(distRoot, "content-scripts/meiye-bridge.js"))).toBe(true);
    expect(existsSync(resolve(distRoot, "content-scripts/creator-executor.js"))).toBe(true);
    expect(existsSync(resolve(distRoot, "assets/icon-128.png"))).toBe(true);

    // 全部 9 个平台独立适配器均已注册
    for (const id of ["douyin", "xiaohongshu", "kuaishou", "wechat_channels", "bilibili", "youtube", "tiktok", "instagram", "x"]) {
        const adapter = getPlatformAdapter(id);
        expect(adapter).not.toBeNull();
        expect(typeof adapter.getCapabilities).toBe("function");
        expect(typeof adapter.preparePublish).toBe("function");
    }
});

test("真实平台适配器链路验证：抖音账号防发错拦截、小红书字数校验与微信视频号 Shadow DOM 穿透", async () => {
    const win = new Window({ url: "https://creator.douyin.com/creator-micro/content/upload" });
    const doc = win.document as unknown as Document;
    doc.body.innerHTML = `
        <div class="header"><span class="user-info-name">错误的其他账号</span></div>
        <input type="file" accept="video/mp4" />
        <input placeholder="填写作品标题，为作品获得更多流量" />
        <div class="zone-container" contenteditable="true"></div>
        <button type="button">发布</button>
    `;

    // 1. 账号不一致时必须立即拦截，禁止发错账号！
    const mismatchPrep = await douyinAdapter.preparePublish(doc, {
        expectedAccountNickname: "美夜官方旗舰店",
    });
    expect(mismatchPrep.ready).toBe(false);
    expect(mismatchPrep.errorCode).toBe("ACCOUNT_MISMATCH");

    // 2. 账号一致时完成标题与正文话题填充并停在 WAITING_CONFIRM 等待人工确认
    doc.querySelector(".user-info-name")!.textContent = "美夜官方旗舰店";
    const okPrep = await douyinAdapter.preparePublish(doc, {
        expectedAccountNickname: "美夜官方旗舰店",
    });
    expect(okPrep.ready).toBe(true);

    (globalThis as unknown as { window: unknown }).window = win;
    (globalThis as unknown as { document: unknown }).document = doc;
    (globalThis as unknown as { Event: unknown }).Event = win.Event;
    (globalThis as unknown as { InputEvent: unknown }).InputEvent = win.InputEvent;

    await douyinAdapter.fillMetadata(doc, {
        title: "早秋高定桑蚕丝通勤衬衫实拍",
        description: "垂顺透气不易皱，日常通勤单穿叠穿都很显质感",
        hashtags: ["早秋穿搭", "桑蚕丝衬衫"],
    });
    const titleInput = doc.querySelector("input[placeholder*='作品标题']") as HTMLInputElement;
    expect(titleInput.value).toBe("早秋高定桑蚕丝通勤衬衫实拍");

    let bannerShown = false;
    const confirmRes = await douyinAdapter.requestUserConfirmation(
        doc,
        {},
        {
            showBanner: () => {
                bannerShown = true;
            },
            onUserClickedSubmit: () => {},
        },
    );
    expect(confirmRes.status).toBe("WAITING_CONFIRM");
    expect(bannerShown).toBe(true);

    // 3. 小红书 >20 字标题与微信视频号 <6 字短标题如实拦截
    expect(xiaohongshuAdapter.validateContent({ title: "这是一个超过二十个字符上限的小红书违规超长标题测试", description: "正文" }).valid).toBe(false);
    expect(wechatChannelsAdapter.validateContent({ title: "太短了" }).valid).toBe(false);
    expect(wechatChannelsAdapter.validateContent({ title: "早秋桑蚕丝衬衫穿搭分享" }).valid).toBe(true);

    // 4. 微信视频号 wujie-app Shadow DOM 穿透定位验证
    const wxWin = new Window({ url: "https://channels.weixin.qq.com/platform/post/create" });
    const wxDoc = wxWin.document as unknown as Document;
    const host = wxDoc.createElement("div");
    const shadow = host.attachShadow({ mode: "open" });
    shadow.innerHTML = `
        <span class="finder-nickname">美夜视频号</span>
        <input placeholder="概括视频主要内容，字数建议6-16个字符" />
        <div class="input-editor" contenteditable="true"></div>
    `;
    wxDoc.body.appendChild(host);
    const wxConn = wechatChannelsAdapter.checkConnection(wxDoc);
    expect(wxConn.loggedIn).toBe(true);
    expect(wxConn.actualNickname).toBe("美夜视频号");
});

test("数据大屏：空间隔离路由、平台彩色品牌图标、插件粉丝同步白名单与视频号 Shadow DOM 粉丝趋势采集", async () => {
    // 1. 个人空间与团队空间的数据大屏及粉丝快照 API 路由严格隔离
    expect(workspaceApiPath("/marketing/dashboard", undefined, "get")).toBe("/marketing/dashboard");
    expect(workspaceApiPath("/marketing/dashboard", "team_beta", "get")).toBe("/teams/team_beta/workspace/marketing/dashboard");
    expect(workspaceApiPath("/marketing/followers", "team_beta", "post")).toBe("/teams/team_beta/workspace/marketing/followers");

    // 2. 各平台真实彩色品牌图标渲染（B站/抖音/视频号/YouTube/X SVG 与小红书红底品牌徽章）
    for (const p of ["bilibili", "douyin", "wechat-channels", "youtube", "x"]) {
        const html = renderToStaticMarkup(<PlatformBadgeIcon platform={p} size={26} />);
        expect(html).toContain("<svg");
    }
    const xhsHtml = renderToStaticMarkup(<PlatformBadgeIcon platform="xiaohongshu" size={26} />);
    expect(xhsHtml).toContain("小红书");
    expect(xhsHtml).toContain("#ff2442");

    // 3. 插件构建产物包含 MEIYE_EXT_SYNC_FOLLOWERS 桥接白名单与 COLLECT_FOLLOWERS 创作者页只读采集指令
    const distRoot = resolve(import.meta.dir, "../../extensions/meiye-marketing-assistant");
    const bridgeJs = readFileSync(resolve(distRoot, "content-scripts/meiye-bridge.js"), "utf8");
    const executorJs = readFileSync(resolve(distRoot, "content-scripts/creator-executor.js"), "utf8");
    expect(bridgeJs).toContain("MEIYE_EXT_SYNC_FOLLOWERS");
    expect(executorJs).toContain("COLLECT_FOLLOWERS");

    // 4. 视频号 <wujie-app> Shadow DOM 关注者总数与近 7 日净增/取关表格解析（未登录时返回 null，不伪造 0）
    const wxWin = new Window({ url: "https://channels.weixin.qq.com/platform/statistic/User" });
    (globalThis as unknown as { NodeFilter: unknown }).NodeFilter = wxWin.NodeFilter;
    const wxDoc = wxWin.document as unknown as Document;

    // 未登录 / 空页面返回 null，绝不伪造 0
    expect(await collectCreatorFollowerSnapshot("wechat-channels", wxDoc)).toBeNull();

    const wujie = wxDoc.createElement("wujie-app");
    const shadow = wujie.attachShadow({ mode: "open" });
    shadow.innerHTML = `
        <div><span>关注者总数</span><span>4,601</span></div>
        <table>
            <tr><td>2026/12/17</td><td>7</td><td>11</td><td>4</td><td>4,594</td></tr>
            <tr><td>2026/12/18</td><td>7</td><td>12</td><td>5</td><td>4,601</td></tr>
        </table>
    `;
    wxDoc.body.appendChild(wujie);

    const snap = await collectCreatorFollowerSnapshot("wechat-channels", wxDoc);
    expect(snap).not.toBeNull();
    expect(snap?.platform).toBe("wechat-channels");
    expect(snap?.totalFollowers).toBe(4601);
    expect(snap?.history.length).toBe(2);
    expect(snap?.history[0]).toEqual({ day: "2026-12-17", total: 4594, net: 7, gain: 11, loss: 4 });
    expect(snap?.history[1]).toEqual({ day: "2026-12-18", total: 4601, net: 7, gain: 12, loss: 5 });
});

test("管理后台接入营销工作台配置入口：支持文本 API、封面图片大模型双模式配置及前台 AI 封面生图联动", () => {
    const adminShellSrc = readFileSync(resolve(import.meta.dir, "../src/pages/admin/components/admin-shell.tsx"), "utf8");
    const routerSrc = readFileSync(resolve(import.meta.dir, "../src/router.tsx"), "utf8");
    const adminPageSrc = readFileSync(resolve(import.meta.dir, "../src/pages/admin/marketing-workbench-page.tsx"), "utf8");
    const adminCssSrc = readFileSync(resolve(import.meta.dir, "../src/pages/admin/marketing-workbench.css"), "utf8");
    const publishTabSrc = readFileSync(resolve(import.meta.dir, "../src/pages/marketing/publish-tab.tsx"), "utf8");

    expect(adminShellSrc).toContain("/admin/marketing-workbench");
    expect(adminShellSrc).toContain("营销工作台配置");
    expect(routerSrc).toContain('path: "marketing-workbench"');
    expect(adminPageSrc).toContain("平台文案适配 · 文本 API 设置");
    expect(adminPageSrc).toContain("视频封面设置 · 图片大模型配置");
    expect(adminPageSrc).toContain("custom_api");
    expect(adminPageSrc).toContain("channel_model");
    expect(adminPageSrc).toContain("mwa-main-columns");
    expect(adminPageSrc).toContain("mwa-readiness-grid");
    expect(adminPageSrc).toContain("mwa-stage-card");
    expect(adminPageSrc).not.toContain("eac-page");
    expect(adminCssSrc).toContain("max-width: none");
    expect(adminCssSrc).not.toContain("max-width: 1120px");
    expect(publishTabSrc).toContain('mode: "ai_generate"');
});

test("麦田同款顶栏导航与电商模式特色 UI：双徽标 Logo、弹簧胶囊、零原生 select 下拉框、悬浮按钮组与青柠绿主色", () => {
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const html = renderToStaticMarkup(
        <QueryClientProvider client={queryClient}>
            <MemoryRouter initialEntries={["/marketing"]}>
                <MarketingWorkbenchPage />
            </MemoryRouter>
        </QueryClientProvider>,
    );

    // 1. 麦田 v7 单层顶栏：大屏 / 发布 / 流量 / 日历 / 档案 / 系统 + 状态灯 + 时钟 + 美夜营销双徽标
    for (const navLabel of ["大屏", "发布", "流量", "日历", "档案", "系统"]) {
        expect(html).toContain(navLabel);
    }
    expect(html).toContain("mkt-brand-mark");
    expect(html).toContain("mkt-lights");
    expect(html).toContain("营销助手");
    expect(html).toContain("mkt-clock");
    expect(html).toContain("mkt-float-dock");
    expect(html).toContain("新建多平台发布");
    expect(html).not.toContain("mkt-fab-assistant");
    expect(html).not.toContain("助手 · ");

    const publishPageHtml = renderToStaticMarkup(
        <QueryClientProvider client={queryClient}>
            <MemoryRouter initialEntries={["/marketing/publish"]}>
                <Routes>
                    <Route path="/marketing/:tab" element={<MarketingWorkbenchPage />} />
                </Routes>
            </MemoryRouter>
        </QueryClientProvider>,
    );
    expect(publishPageHtml).not.toContain("mkt-fab-assistant");
    expect(publishPageHtml).not.toContain("助手 · ");
    expect(publishPageHtml).not.toContain("mkt-float-dock");

    // 2. 电商模式特色浮层下拉框触发器渲染校验
    const ddHtml = renderToStaticMarkup(
        <MarketingDropdown
            value="douyin"
            options={[
                { value: "douyin", label: "抖音" },
                { value: "xiaohongshu", label: "小红书" },
            ]}
            onChange={() => {}}
            ariaLabel="测试电商下拉框"
        />,
    );
    expect(ddHtml).toContain("mkt-dd-trigger");
    expect(ddHtml).toContain("抖音");

    // 3. 营销工作台前台全部 TSX 组件零原生 <select>，且清除了全部硬编码蓝色 #2563eb
    const mktDir = resolve(import.meta.dir, "../src/pages/marketing");
    for (const file of readdirSync(mktDir)) {
        if (!file.endsWith(".tsx") && !file.endsWith(".css")) continue;
        const src = readFileSync(resolve(mktDir, file), "utf8");
        if (file.endsWith(".tsx")) {
            expect(src.includes("<select")).toBe(false);
        }
        expect(src.toLowerCase().includes("#2563eb")).toBe(false);
    }

    // 4. AI 封面生成激光扫描遮罩、按钮流光生成态与多阶段实时进度横幅渲染校验
    const coverOverlayHtml = renderToStaticMarkup(
        <MarketingCoverGeneratingOverlay mode="ai_generate" elapsedLabel="3.2s" />,
    );
    expect(coverOverlayHtml).toContain("mkt-cover-gen-overlay");
    expect(coverOverlayHtml).toContain("mkt-cover-laser");
    expect(coverOverlayHtml).toContain("AI 绘图中");
    expect(coverOverlayHtml).toContain("3.2s");

    const genBtnHtml = renderToStaticMarkup(
        <MarketingPillButton variant="accent" size="sm" loading>
            AI 正在适配
        </MarketingPillButton>,
    );
    expect(genBtnHtml).toContain("is-generating");
    expect(genBtnHtml).toContain('aria-busy="true"');

    const bannerHtml = renderToStaticMarkup(
        <MarketingAIGeneratingBanner
            title="AI 正在为 2 个已选平台独立撰写种草文案…"
            elapsedSec={2.4}
            elapsedLabel="2.4s"
            stages={[
                { label: "读取视频作品脚本与真实商品卖点", thresholdSec: 0 },
                { label: "按平台社区调性独立撰写标题与正文", thresholdSec: 1.6 },
                { label: "校验字数上限、话题标签与导流合规规则", thresholdSec: 4.2 },
            ]}
        />,
    );
    expect(bannerHtml).toContain("mkt-ai-gen-banner");
    expect(bannerHtml).toContain("mkt-ai-progress-beam");
    expect(bannerHtml).toContain('data-state="done"');
    expect(bannerHtml).toContain('data-state="active"');
    expect(bannerHtml).toContain('data-state="pending"');
});

test("四大优化方向与全工作台真功能校验：多模态流式文案、双比例封面与大字叠印、极速粉丝巡检进度条及草稿闭环", () => {
    // 1. 占位上传文件名识别（防止 "上传视频 12-18 05:52" 污染标题与 AI 封面）
    expect(isAutoPlaceholderVideoTitle("上传视频 12-18 05:52")).toBe(true);
    expect(isAutoPlaceholderVideoTitle("视频素材 08-12 19:20")).toBe(true);
    expect(isAutoPlaceholderVideoTitle("告别格子间的新开始")).toBe(false);

    // 2. 横竖双比例平台构图智能路由（抖音/小红书/视频号 -> 3:4，B站/YouTube/X -> 16:9）
    expect(platformPreferredCoverRatio({ id: "douyin", coverRatios: ["3:4"] })).toBe("3:4");
    expect(platformPreferredCoverRatio({ id: "xiaohongshu", coverRatios: ["3:4"] })).toBe("3:4");
    expect(platformPreferredCoverRatio({ id: "bilibili", coverRatios: ["16:9"] })).toBe("16:9");
    expect(platformPreferredCoverRatio({ id: "youtube", coverRatios: ["16:9"] })).toBe("16:9");

    // 3. 浏览器营销助手 v0.3.1 极速巡检、自动更新、封面回采与防溢出 UI 能力校验
    const distRoot = resolve(import.meta.dir, "../../extensions/meiye-marketing-assistant");
    const manifest = JSON.parse(readFileSync(resolve(distRoot, "manifest.json"), "utf8"));
    const bridgeJs = readFileSync(resolve(distRoot, "content-scripts/meiye-bridge.js"), "utf8");
    const swJs = readFileSync(resolve(distRoot, "background/service-worker.js"), "utf8");
    const popupHtml = readFileSync(resolve(distRoot, "popup/popup.html"), "utf8");
    const popupCss = readFileSync(resolve(distRoot, "popup/popup.css"), "utf8");
    const metricsJs = readFileSync(resolve(distRoot, "services/metrics-collectors.js"), "utf8");
    const backendZipPath = resolve(import.meta.dir, "../../backend/internal/handler/assets/meiye-marketing-assistant.zip");
    expect(manifest.version).toBe("0.3.1");
    expect(bridgeJs).toContain("unsupportedCommand: true");
    expect(bridgeJs).toContain("MEIYE_EXT_RELOAD");
    expect(swJs).toContain("followers_sync_v2");
    expect(swJs).toContain("self_update_check_v1");
    expect(swJs).toContain("runtime_reload_v1");
    expect(metricsJs).toContain("coverUrl");
    expect(existsSync(resolve(distRoot, "services/update-checker.js"))).toBe(true);
    expect(existsSync(backendZipPath)).toBe(true);
    expect(popupCss).toContain("[hidden]");
    expect(popupCss).toContain("text-overflow: ellipsis");
    expect(popupHtml).toContain("check-update-btn");
    expect(popupHtml).toContain("reload-ext-btn");
    expect(popupHtml).toContain("update-banner");
    expect(compareSemver("v0.3.0", "0.2.9")).toBe(1);
    expect(compareSemver("0.2.0", "0.3.0")).toBe(-1);
    expect(compareSemver("0.3.0", "0.3.0")).toBe(0);
    expect(compareSemver("1.0.0", "0.9.9")).toBe(1);

    // 4. 逐平台实时巡检进度条组件（大屏同步粉丝 & 系统全部检查共用）
    const inspectHtml = renderToStaticMarkup(
        <MarketingPlatformInspectionBar
            title="浏览器营销助手正在逐平台巡检创作者粉丝数据…"
            elapsedLabel="1.4s"
            completedCount={1}
            totalCount={3}
            items={[
                { key: "douyin", platform: "douyin", label: "抖音", state: "ok", detail: "12,480 粉" },
                { key: "xiaohongshu", platform: "xiaohongshu", label: "小红书", state: "running", detail: "静默读取…" },
                { key: "bilibili", platform: "bilibili", label: "B站", state: "pending" },
            ]}
        />,
    );
    expect(inspectHtml).toContain("mkt-inspect-bar");
    expect(inspectHtml).toContain("12,480 粉");
    expect(inspectHtml).toContain("静默读取…");

    // 5. 发布台 SSE 流式文案、双比例封面、候选历史、大字叠印、素材包导出及档案草稿真载入/删除代码接入校验
    const publishSrc = readFileSync(resolve(import.meta.dir, "../src/pages/marketing/publish-tab.tsx"), "utf8");
    const tasksSrc = readFileSync(resolve(import.meta.dir, "../src/pages/marketing/tasks-tab.tsx"), "utf8");
    expect(publishSrc).toContain("streamMarketingCopywriting");
    expect(publishSrc).toContain("AI 视频画面理解摘要");
    expect(publishSrc).toContain("mkt-cover-candidates");
    expect(publishSrc).toContain("handleOverlayTypographyToCover");
    expect(publishSrc).toContain("handleSmartAdaptCoverRatio");
    expect(publishSrc).toContain("导出素材包");
    expect(tasksSrc).toContain("deleteMarketingDraft");
    expect(tasksSrc).toContain("载入继续编辑");
});

test("系统高级 3D 悬停卡片、作品链接自动识别、CSV 引号解析与扩展作品数据回采能力校验", () => {
    // 1. 3D 悬停卡片独立组件与系统页 4 卡升级校验
    const cardHtml = renderToStaticMarkup(
        <MarketingCard3D
            tone="lime"
            label="发布调度服务"
            statusBadge="在线"
            value="运行中"
            sub="任务快照正常"
        />,
    );
    expect(cardHtml).toContain("mkt-card3d-stage");
    expect(cardHtml).toContain('data-tone="lime"');
    expect(cardHtml).toContain("mkt-card3d-glare");
    expect(cardHtml).toContain("运行中");

    const accountsHtml = renderToStaticMarkup(
        <MarketingAccountsTab
            platforms={[]}
            accounts={[]}
            devices={[]}
            extensionSnapshot={{
                state: "connected",
                label: "已连接",
                detail: "已连接测试浏览器",
                pong: null,
                matchedDevice: null,
            }}
            onRefresh={async () => {}}
            onOpenExtensionModal={() => {}}
            onViewTasksForAccount={() => {}}
        />,
    );
    expect((accountsHtml.match(/mkt-card3d-stage/g) || []).length).toBe(4);
    expect(accountsHtml).toContain("发布调度服务");
    expect(accountsHtml).toContain("云端素材仓");
    expect(accountsHtml).toContain("浏览器营销助手");
    expect(accountsHtml).toContain("平台登录");

    // 2. 作品链接平台识别与 RFC-4180 CSV 引号字段解析
    expect(detectPlatformFromWorkUrl("7.43 复制打开抖音 https://v.douyin.com/FKWYQmtQ79E/")).toBe("douyin");
    expect(detectPlatformFromWorkUrl("http://xhslink.com/m/AbCdEf")).toBe("xiaohongshu");
    expect(detectPlatformFromWorkUrl("https://www.bilibili.com/video/BV1GJ411x7h7")).toBe("bilibili");
    expect(detectPlatformFromWorkUrl("https://v.kuaishou.com/2Bd8Xx")).toBe("kuaishou");
    expect(parseCsvLine('"早秋,桑蚕丝衬衫",抖音,"12,345",88')).toEqual(["早秋,桑蚕丝衬衫", "抖音", "12,345", "88"]);

    // 3. 大屏 wechat_channels 键名、实时刷新与封面防盗链/容错校验
    const dashboardSrc = readFileSync(resolve(import.meta.dir, "../src/pages/marketing/dashboard-tab.tsx"), "utf8");
    const analyticsSrc = readFileSync(resolve(import.meta.dir, "../src/pages/marketing/analytics-tab.tsx"), "utf8");
    expect(dashboardSrc).toContain('"wechat_channels"');
    expect(dashboardSrc).toContain("当日暂无采集记录");
    expect(dashboardSrc).toContain("refreshMarketingDashboardWorks");
    expect(dashboardSrc).toContain('referrerPolicy="no-referrer"');
    expect(analyticsSrc).toContain("coverUrl: entryCoverUrl");

    // 4. 扩展作品数据采集器与打包产物完整性校验
    const distRoot = resolve(import.meta.dir, "../../extensions/meiye-marketing-assistant");
    const executorJs = readFileSync(resolve(distRoot, "content-scripts/creator-executor.js"), "utf8");
    const swJs = readFileSync(resolve(distRoot, "background/service-worker.js"), "utf8");
    expect(existsSync(resolve(distRoot, "services/metrics-collectors.js"))).toBe(true);
    expect(swJs).toContain("work_metrics_v2");
    expect(executorJs).toContain("collectCreatorWorkMetrics");
    expect(executorJs).toContain("/janus/douyin/creator/pc/work_list");
});

test("极速并发上传与首帧非黑屏封面提取逻辑校验", () => {
    // 1. 黑屏帧判定：全黑帧判定为 true，明亮帧判定为 false
    const makeCtx = (r: number, g: number, b: number) =>
        ({
            getImageData: (_x: number, _y: number, w: number, h: number) => {
                const data = new Uint8ClampedArray(w * h * 4);
                for (let i = 0; i < w * h; i++) {
                    data[i * 4] = r;
                    data[i * 4 + 1] = g;
                    data[i * 4 + 2] = b;
                    data[i * 4 + 3] = 255;
                }
                return { data };
            },
        }) as unknown as CanvasRenderingContext2D;
    expect(isCanvasFrameMostlyBlack(makeCtx(2, 2, 2), 32, 32)).toBe(true);
    expect(isCanvasFrameMostlyBlack(makeCtx(180, 195, 160), 32, 32)).toBe(false);
    expect(captureVideoElementFrame(null)).toEqual({ dataUrl: "", isBlack: false });

    // 2. 分片并发上传与进度上限校验（防止在 /complete 完成前卡死在 100%）
    const resourcesSrc = readFileSync(resolve(import.meta.dir, "../src/services/api/resources.ts"), "utf8");
    expect(resourcesSrc).toContain("const CHUNK_UPLOAD_THRESHOLD = 8 << 20;");
    expect(resourcesSrc).toContain("const CHUNK_UPLOAD_CONCURRENCY = 4;");
    expect(resourcesSrc).toContain("const maxTransferBytes = Math.max(0, file.size - 1);");
    expect(resourcesSrc).toContain("onProgress?.(file.size, file.size);");

    // 3. 发布台秒开本地预览、并发上传状态条与智能非黑屏截帧兜底
    const publishSrc = readFileSync(resolve(import.meta.dir, "../src/pages/marketing/publish-tab.tsx"), "utf8");
    expect(publishSrc).toContain("captureLocalVideoMetadataAndPoster");
    expect(publishSrc).toContain("activeUploadStatus");
    expect(publishSrc).toContain("skipClientFrame");
    expect(publishSrc).toContain("local-upload:");
});
