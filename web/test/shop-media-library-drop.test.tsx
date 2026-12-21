import { expect, test } from "bun:test";
import { resolve } from "node:path";

test("素材库弹窗拖入上传（MP4 / Windows 无 MIME 的 MOV / 不支持格式 / 音频 WAV / 拖拽高亮）", () => {
    const result = Bun.spawnSync([process.execPath, "test", "./test/fixtures/shop-media-library-drop.harness.tsx"], { cwd: resolve(import.meta.dir, ".."), timeout: 60000 });
    const output = new TextDecoder().decode(result.stdout) + new TextDecoder().decode(result.stderr);
    expect(result.exitCode, output).toBe(0);
    expect(output).toContain("0 fail");
}, 60000);
