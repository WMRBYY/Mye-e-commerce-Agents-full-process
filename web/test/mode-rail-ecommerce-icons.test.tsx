import { expect, test } from "bun:test";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { Window } from "happy-dom";
import { renderToStaticMarkup } from "react-dom/server";
import { MemoryRouter } from "react-router";

import { CommerceRailIcon } from "../src/components/mode/commerce-rail-icon";
import { ModeRail } from "../src/components/mode/mode-rail";

function parseMarkup(html: string) {
    const win = new Window();
    win.document.body.innerHTML = html;
    return win.document;
}

test("电商侧栏导航与创作模式共用统一的 20px (size-5) 1.6px 线稿图标", () => {
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const ecommerceHtml = renderToStaticMarkup(
        <QueryClientProvider client={queryClient}>
            <MemoryRouter initialEntries={["/shop"]}>
                <ModeRail mode="ecommerce" mobileOpen={false} onNavigate={() => {}} />
            </MemoryRouter>
        </QueryClientProvider>,
    );
    const createHtml = renderToStaticMarkup(
        <QueryClientProvider client={queryClient}>
            <MemoryRouter initialEntries={["/"]}>
                <ModeRail mode="create" mobileOpen={false} onNavigate={() => {}} />
            </MemoryRouter>
        </QueryClientProvider>,
    );

    const ecommerceDoc = parseMarkup(ecommerceHtml);
    const createDoc = parseMarkup(createHtml);

    const ecommerceItems = [...ecommerceDoc.querySelectorAll(".ms-rail-item")];
    expect(ecommerceItems.map((el) => el.querySelector(".ms-rail-label")?.textContent)).toEqual(["首页", "生图", "详情", "画布", "复刻", "短片", "热点", "营销", "作品"]);
    expect(ecommerceItems.map((el) => el.getAttribute("href"))).toEqual(["/shop", "/shop/image", "/shop/detail", "/shop/canvas", "/shop/video", "/shop/script", "/shop/hot", "/marketing", "/shop/works"]);
    expect(ecommerceItems.map((el) => el.getAttribute("aria-label"))).toEqual(["电商首页", "商品生图", "商品详情图", "无限画布", "视频复刻", "视频创作", "爆款热点", "营销工作台", "我的作品"]);
    expect(ecommerceItems[0]?.getAttribute("data-active")).toBe("true");

    const createItems = [...createDoc.querySelectorAll(".ms-rail-item")];
    for (const item of createItems) {
        const label = item.querySelector(".ms-rail-label")?.textContent ?? "";
        expect([...label].length).toBe(2);
        expect((item.getAttribute("aria-label") ?? "").length).toBeGreaterThanOrEqual(2);
    }

    expect(ecommerceDoc.querySelectorAll(".ms-commerce-icon").length).toBe(0);
    const ecommerceSvgs = ecommerceItems.map((el) => el.querySelector(".ms-rail-icon svg"));
    expect(ecommerceSvgs.length).toBe(9);

    for (const svg of ecommerceSvgs) {
        expect(svg).not.toBeNull();
        expect(svg?.getAttribute("class")).toBe("size-5");
        expect(svg?.getAttribute("viewBox")).toBe("0 0 24 24");
        expect(svg?.getAttribute("fill")).toBe("none");
        expect(svg?.getAttribute("stroke")).toBe("currentColor");
        expect(svg?.getAttribute("stroke-width")).toBe("1.6");
        expect(svg?.getAttribute("stroke-linecap")).toBe("round");
        expect(svg?.getAttribute("stroke-linejoin")).toBe("round");
    }

    const iconMarkupByLabel = (doc: ReturnType<typeof parseMarkup>) => new Map([...doc.querySelectorAll(".ms-rail-item")].map((el) => [el.querySelector(".ms-rail-label")?.textContent ?? "", el.querySelector(".ms-rail-icon svg")?.outerHTML ?? ""]));
    const ecommerceIcons = iconMarkupByLabel(ecommerceDoc);
    const createIcons = iconMarkupByLabel(createDoc);

    expect(ecommerceIcons.get("首页")).toBe(createIcons.get("首页"));
    expect(ecommerceIcons.get("画布")).toBe(createIcons.get("画布"));
    if (createIcons.has("作品")) {
        expect(ecommerceIcons.get("作品")).toBe(createIcons.get("作品"));
    }

    const compatSvg = parseMarkup(renderToStaticMarkup(<CommerceRailIcon name="hot" />)).querySelector("svg");
    expect(compatSvg?.getAttribute("class")).toBe("size-5");
    expect(compatSvg?.getAttribute("fill")).toBe("none");
    expect(compatSvg?.getAttribute("stroke-width")).toBe("1.6");
});

test("电商侧栏样式不再覆盖图标尺寸与按钮高度，保持与创作模式一致", async () => {
    const commerceCss = await Bun.file(new URL("../src/components/mode/commerce-rail-icon.css", import.meta.url)).text();
    expect(commerceCss).not.toContain("ms-commerce-icon");
    expect(commerceCss).not.toContain("width: 28px");
    expect(commerceCss).not.toContain("width: 24px");
    expect(commerceCss).not.toContain("min-height: 60px");
    expect(commerceCss).not.toContain("--ms-accent-soft");
});

test("创作首页与侧栏导航升级为极简高级文案与专属冷色强调令牌", async () => {
    const modeShellCss = await Bun.file(new URL("../src/components/mode/mode-shell.css", import.meta.url)).text();
    expect(modeShellCss).toContain('.ms-rail[data-mode="create"]');
    expect(modeShellCss).toContain(".ms-rail-active::before");

    const { zhCN: homeZh } = await import("../src/i18n/messages/areas/home/zh-CN");
    const { zhCN: createZh } = await import("../src/i18n/messages/areas/create/zh-CN");
    expect(createZh.homePage.heroAfterName).toContain("开启今日<em>创作</em>");
    expect(createZh.homePage.heroGuest).toContain("即刻<em>创作</em>");
    expect(homeZh.surface.generate).toBe("创作");
    expect(homeZh.modes.agent.label).toBe("智能策划");
    expect(homeZh.mention.title).toBe("引用主体");
    expect(homeZh.gallery.useTemplate).toBe("复用灵感");
});
