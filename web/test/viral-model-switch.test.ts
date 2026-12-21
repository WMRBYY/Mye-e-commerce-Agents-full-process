import { expect, test } from "bun:test";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { apiClient } from "@/services/api/request";
import { retryViralVideoSegment } from "@/services/api/video-replication";
import { prepareViralVideo, stitchVideos, type ViralPrepareInput } from "@/services/api/viral-plan";

test("prepareViralVideo preserves executionMode, audioDelivery, usesFfmpegCompose and stitchReason", async () => {
    const previous = apiClient.defaults.adapter;
    apiClient.defaults.adapter = async (config) => ({
        config,
        status: 200,
        statusText: "OK",
        headers: {},
        data: {
            code: 0,
            data: {
                segments: [{ start: 0, end: 15, seconds: 15, prompt: "展示商品" }],
                actualDuration: 15,
                estimatedCredits: 12,
                autoFit: true,
                adjustments: ["当前模型不支持原生声音，已自动切换为「无声生成画面 + 后期 TTS 配音合成」"],
                executionMode: "image_to_video",
                audioDelivery: "tts_voiceover",
                usesFfmpegCompose: true,
                stitchReason: "后期 TTS 配音合成",
                droppedVoiceCount: 1,
                droppedVideoCount: 0,
            },
        },
    });
    const input: ViralPrepareInput = {
        autoFit: true,
        scriptId: "script-1",
        segments: [],
        voiceResourceIds: [],
        model: "kling-4.0",
        channelId: "system",
        ratio: "9:16",
        resolution: "720p",
        shotSeconds: [15],
        generateAudio: false,
        maxReferenceImages: 1,
        maxReferenceAudios: 0,
        estimatedCredits: 0,
    };
    try {
        const prepared = await prepareViralVideo("proj-1", input);
        expect(prepared.executionMode).toBe("image_to_video");
        expect(prepared.audioDelivery).toBe("tts_voiceover");
        expect(prepared.usesFfmpegCompose).toBe(true);
        expect(prepared.stitchReason).toBe("后期 TTS 配音合成");
        expect(prepared.droppedVoiceCount).toBe(1);
    } finally {
        apiClient.defaults.adapter = previous;
    }
});

test("stitchVideos posts normalized clip payload to /video-replication/stitch", async () => {
    const previous = apiClient.defaults.adapter;
    let calledUrl = "";
    let calledBody: unknown = null;
    apiClient.defaults.adapter = async (config) => {
        calledUrl = config.url || "";
        calledBody = JSON.parse(config.data);
        return { config, status: 200, statusText: "OK", headers: {}, data: { code: 0, data: { id: "render-task-1", status: "queued" } } };
    };
    try {
        const task = await stitchVideos({ clips: [{ resourceId: "clip-a" }, { resourceId: "clip-b" }], ratio: "9:16", resolution: "720p", transition: "fade" });
        expect(task.id).toBe("render-task-1");
        expect(calledUrl).toBe("/video-replication/stitch");
        expect(calledBody).toMatchObject({ ratio: "9:16", resolution: "720p", transition: "fade", clips: [{ resourceId: "clip-a" }, { resourceId: "clip-b" }] });
    } finally {
        apiClient.defaults.adapter = previous;
    }
});

test("retryViralVideoSegment forwards optional model override fields", async () => {
    const previous = apiClient.defaults.adapter;
    let calledBody: unknown = null;
    apiClient.defaults.adapter = async (config) => {
        calledBody = JSON.parse(config.data);
        return { config, status: 200, statusText: "OK", headers: {}, data: { code: 0, data: { id: "proj-1" } } };
    };
    try {
        await retryViralVideoSegment("proj-1", {
            shotId: "seg-2",
            attemptId: "att-1",
            prompt: "重做第二段",
            allowCompleted: true,
            model: "alt-model",
            channelId: "ch-1",
            modelLabel: "Alt Model",
        });
        expect(calledBody).toMatchObject({
            segmentRetry: {
                shotId: "seg-2",
                model: "alt-model",
                channelId: "ch-1",
                modelLabel: "Alt Model",
                allowCompleted: true,
            },
        });
    } finally {
        apiClient.defaults.adapter = previous;
    }
});

test("useViralPlan does not invalidate stories or block assets on target video model switch", () => {
    const src = readFileSync(resolve(import.meta.dir, "../src/pages/ecommerce/video/use-viral-plan.ts"), "utf8");
    expect(src).not.toContain("story.generateAudio === generateAudio");
    expect(src).not.toContain("studioImages.length > limit");
    expect(src).not.toContain("studioVoices.length > maxAudios");
});
