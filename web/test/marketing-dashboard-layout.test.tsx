import { expect, test } from "bun:test";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";

test("营销数据大屏与全屏看板消除底部大面积留白并按比例撑满视口", () => {
    const dashboardSrc = readFileSync(resolve(import.meta.dir, "../src/pages/marketing/dashboard-tab.tsx"), "utf8");
    const indexSrc = readFileSync(resolve(import.meta.dir, "../src/pages/marketing/index.tsx"), "utf8");
    const cssSrc = readFileSync(resolve(import.meta.dir, "../src/pages/marketing/marketing-workbench.css"), "utf8");

    expect(dashboardSrc).toContain("mkt-board-toolbar");
    expect(dashboardSrc).toContain('className="mkt-board-r2"');
    expect(indexSrc).toContain('className="mkt-main"');

    expect(cssSrc).toContain(".mkt-main {");
    expect(cssSrc).toContain("min-height: 100dvh;");
    expect(cssSrc).toContain("height: 100dvh;");
    expect(cssSrc).toContain("flex: 1.42 1 0;");
    expect(cssSrc).toContain("flex: 1 1 0;");
    expect(cssSrc).toContain(".mkt-board-r2");
    expect(cssSrc).toContain(".mkt-board .mkt-pcard");
});
