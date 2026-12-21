import { expect, test } from "bun:test";
import { resolve } from "node:path";

test("灵犀中枢全模板统一 4 步流程与已锁定创作基因 / 自由创作双模式", () => {
    const result = Bun.spawnSync([process.execPath, "test", "./test/fixtures/shop-script-unified-4step.harness.tsx"], { cwd: resolve(import.meta.dir, ".."), timeout: 60000 });
    const output = new TextDecoder().decode(result.stdout) + new TextDecoder().decode(result.stderr);
    expect(result.exitCode, output).toBe(0);
    expect(output).toContain("0 fail");
}, 60000);
