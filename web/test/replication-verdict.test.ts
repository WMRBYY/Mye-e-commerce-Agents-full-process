import { expect, test } from "bun:test";
import type { VideoReplicationOutput, VideoReplicationProject, VideoReplicationQuality } from "@/services/api/video-replication";
import { canDeliverVideo, inspectingPreview, previewOutput, replacementVerdict } from "@/pages/ecommerce/video/replication-verdict";

type Check = VideoReplicationQuality["checks"][number];
const result = (checks: Check[], status = "succeeded") => ({ status, resourceId: status, quality: { passed: status === "succeeded", checks } }) as VideoReplicationOutput;
const item = (name: string, status: Check["status"] = "pass") => ({ name: name + "替换复核", status });
const project: Pick<VideoReplicationProject, "parameters" | "videoType"> = { parameters: { replaceMode: "combination" }, videoType: "product,model,background" };
test("只有本轮基础检查通过的待复核成片可提前预览，不得算作通过", () => {
    const current = { ...result([], "inspecting"), previewReady: true, createdAt: "2026-12-01T02:03:00Z" };
    const view = { status: "composing", outputs: [current, result([], "succeeded")], analysis: { analyzedAt: "2026-12-01T02:02:00Z" } } as VideoReplicationProject;
    expect(inspectingPreview(view)).toBe(current);
    expect(previewOutput(view)).toBeUndefined();
    expect(canDeliverVideo(project, current)).toBe(false);
    for (const patch of [{ resourceId: "" }, { previewReady: false }, { status: "checking" }, { createdAt: "2026-12-01T02:01:00Z" }]) {
        expect(inspectingPreview({ ...view, outputs: [{ ...current, ...patch }] })).toBeUndefined();
    }
    expect(inspectingPreview({ ...view, status: "analyzing" })).toBeUndefined();
});
test("已生成有效视频文件的成片不因自动复核建议而阻断交付，仅拦截损坏文件", () => {
    const ok = [item("商品"), item("模特"), item("背景")];
    expect(canDeliverVideo(project, result(ok))).toBe(true);
    for (const i of [0, 1, 2]) {
        expect(canDeliverVideo(project, result(ok.filter((_, idx) => i !== idx)))).toBe(true);
        for (const status of ["review", "skipped", "warn", "fail"] as const) {
            const checks = ok.slice();
            checks[i] = { ...ok[i], status };
            expect(canDeliverVideo(project, result(checks))).toBe(true);
        }
    }
    const corrupt = result([{ name: "视频文件有效性", status: "fail" }], "quality_failed");
    expect(canDeliverVideo(project, corrupt)).toBe(false);
});
test("历史告警保留定位时间，可播放的复核成片仍可正常交付", () => {
    const issue = { start: 4.4, end: 5.5, evidence: "残留旧商品" };
    const warned = result([{ ...item("商品", "warn"), issues: [issue] }]);
    expect(replacementVerdict(project, warned)?.checks[0].issues).toEqual([issue]);
    const latest = result([item("商品", "fail")], "quality_failed");
    expect(previewOutput({ outputs: [latest, warned] })).toBe(latest);
    expect(canDeliverVideo(project, latest)).toBe(true);
    expect(previewOutput({ outputs: [result([], "checking"), warned] })).toBeUndefined();
});
test("其他复刻类型与爆款策划的有效成片均可交付", () => {
    for (const [target, label] of [
        ["apparel", "服饰"],
        ["face", "人脸"],
        ["model", "模特"],
    ]) {
        const scope = { videoType: target, parameters: { ...project.parameters, dance: target === "model" } };
        expect(canDeliverVideo(scope, result([]))).toBe(true);
        expect(canDeliverVideo(scope, result([item(label)]))).toBe(true);
        expect(canDeliverVideo(scope, result([item(label, "skipped")]))).toBe(true);
    }
    expect(canDeliverVideo({ ...project, parameters: { viralSource: "viral" } }, result([]))).toBe(true);
});
