import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import type { VideoReplicationProject } from "../src/services/api/video-replication";
import { loadReplicationStage, saveReplicationStage } from "../src/pages/shop/video/replication-stage-storage";

function createMemoryStorage(options?: { failOnceOnSnapshot?: boolean }) {
    const map = new Map<string, string>();
    let failedOnce = false;
    return {
        getItem(key: string) {
            return map.has(key) ? map.get(key)! : null;
        },
        setItem(key: string, value: string) {
            if (options?.failOnceOnSnapshot && !failedOnce && value.includes("projectSnapshot")) {
                const parsed = JSON.parse(value) as { projectSnapshot?: unknown };
                if (parsed.projectSnapshot) {
                    failedOnce = true;
                    throw new Error("QuotaExceededError");
                }
            }
            map.set(key, value);
        },
        removeItem(key: string) {
            map.delete(key);
        },
        clear() {
            map.clear();
        },
        dump() {
            return Object.fromEntries(map.entries());
        },
    };
}

function makeProject(id: string): VideoReplicationProject {
    return {
        id,
        title: "商品替换 - 测试任务",
        status: "generating",
        stage: "视频生成中: 已完成 0/1 段",
        progress: 35,
        prompt: "",
        error: "",
        paused: false,
        pauseReason: "",
        createdAt: "2026-12-20T05:57:00.000Z",
        updatedAt: "2026-12-20T06:00:00.000Z",
        assets: [],
        runs: [],
        outputs: [],
        parameters: { replaceMode: "product", ratio: "9:16", resolution: "720p" },
    } as unknown as VideoReplicationProject;
}

describe("replication stage persistence", () => {
    const originalWindow = (globalThis as { window?: unknown }).window;
    let storage: ReturnType<typeof createMemoryStorage>;

    beforeEach(() => {
        storage = createMemoryStorage();
        (globalThis as { window?: unknown }).window = { localStorage: storage };
    });

    afterEach(() => {
        if (originalWindow === undefined) delete (globalThis as { window?: unknown }).window;
        else (globalThis as { window?: unknown }).window = originalWindow;
    });

    test("isolates persisted stage state per user and keeps snapshot", () => {
        const p1 = makeProject("proj-a");
        saveReplicationStage("user-1", {
            activeProjectId: "proj-a",
            stageTab: "result",
            explicitFresh: false,
            projectSnapshot: p1,
            updatedAt: 1700000000000,
        });
        saveReplicationStage("user-2", {
            activeProjectId: null,
            stageTab: "source",
            explicitFresh: true,
            projectSnapshot: null,
            updatedAt: 1700000001000,
        });

        expect(loadReplicationStage("user-1")).toEqual({
            activeProjectId: "proj-a",
            stageTab: "result",
            explicitFresh: false,
            projectSnapshot: p1,
            updatedAt: 1700000000000,
        });
        expect(loadReplicationStage("user-2")).toEqual({
            activeProjectId: null,
            stageTab: "source",
            explicitFresh: true,
            projectSnapshot: null,
            updatedAt: 1700000001000,
        });
        expect(loadReplicationStage("user-3")).toBeNull();
        expect(loadReplicationStage("")).toBeNull();
    });

    test("retries saving without snapshot when localStorage quota is exceeded", () => {
        storage = createMemoryStorage({ failOnceOnSnapshot: true });
        (globalThis as { window?: unknown }).window = { localStorage: storage };

        saveReplicationStage("user-quota", {
            activeProjectId: "proj-big",
            stageTab: "result",
            explicitFresh: false,
            projectSnapshot: makeProject("proj-big"),
            updatedAt: 1700000002000,
        });

        expect(loadReplicationStage("user-quota")).toEqual({
            activeProjectId: "proj-big",
            stageTab: "result",
            explicitFresh: false,
            projectSnapshot: null,
            updatedAt: 1700000002000,
        });
    });

    test("sanitizes invalid tabs and mismatched snapshots", () => {
        storage.setItem(
            "meiye:shop-video-stage:v1:user-bad",
            JSON.stringify({
                activeProjectId: "proj-expected",
                stageTab: "unknown-tab",
                projectSnapshot: makeProject("proj-other"),
                explicitFresh: 0,
            }),
        );

        const loaded = loadReplicationStage("user-bad");
        expect(loaded?.activeProjectId).toBe("proj-expected");
        expect(loaded?.stageTab).toBe("result");
        expect(loaded?.projectSnapshot).toBeNull();
        expect(loaded?.explicitFresh).toBe(false);
    });
});
