import { expect, test } from "bun:test";
import { resolve } from "node:path";

test("成片偏差徽章与授权局部修正交互", () => {
    const result = Bun.spawnSync([process.execPath, "test", "./test/fixtures/shop-output-review-badge.harness.tsx"], { cwd: resolve(import.meta.dir, ".."), timeout: 60000 });
    const output = new TextDecoder().decode(result.stdout) + new TextDecoder().decode(result.stderr);
    expect(result.exitCode, output).toBe(0);
    expect(output).toContain("0 fail");
}, 60000);
