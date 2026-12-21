import { http } from "./request";
import type { VideoReplicationRegion } from "./video-replication";

export type TargetPrompt = { frameMs: number; point?: { x: number; y: number }; box?: VideoReplicationRegion };
export type TargetFrame = { frameMs: number; polygons: number[][][]; box?: VideoReplicationRegion };
export type TargetTracking = {
    id: string;
    resourceId: string;
    kind: "product" | "person";
    status: "running" | "succeeded" | "failed";
    progress: number;
    phase?: string;
    processedFrames?: number;
    totalFrames?: number;
    error?: string;
    previewResourceId?: string;
    fps: number;
    startMs: number;
    endMs: number;
    prompts: TargetPrompt[];
    frames?: TargetFrame[];
};

export type LiveTargetFrameResult = {
    frame: TargetFrame | undefined;
    livePreview: boolean;
};

export type TrackingCoverageSegment = {
    startPct: number;
    widthPct: number;
    detected: boolean;
};

export const startTargetTracking = (input: { resourceId: string; kind: "product" | "person"; startMs: number; endMs: number; prompts: TargetPrompt[] }, signal?: AbortSignal) =>
    http.post<TargetTracking>("/video-replication/target-tracking", input, { signal });
export const getTargetTracking = (id: string, signal?: AbortSignal) => http.get<TargetTracking>(`/video-replication/target-tracking/${encodeURIComponent(id)}`, { signal });

/** Match backend requireVideoTargetTracking's 600ms endMs slack for untrimmed ffprobe vs browser <video>.duration drift. */
export function matchesTargetTrackingRange(
    region: { startMs?: number; endMs?: number } | null | undefined,
    trim: { startMs: number; endMs: number } | null | undefined,
    videoDurationMs?: number,
): boolean {
    if (!region || region.startMs == null || region.endMs == null) return false;
    const expectedStart = trim?.startMs || 0;
    const expectedEnd = trim?.endMs || videoDurationMs || 0;
    if (expectedEnd <= expectedStart) return false;
    const startTol = 20;
    const endTol = trim?.endMs ? 20 : 600;
    return Math.abs(region.startMs - expectedStart) <= startTol && Math.abs(region.endMs - expectedEnd) <= endTol;
}

/** Snap to the nearest decoded frame within one frame interval; never stretch a mask across a tracking gap. */
export function targetFrameAt(track: TargetTracking | null, timeMs: number): TargetFrame | undefined {
    if (!track || track.status === "failed" || !track.frames?.length || !track.fps) return undefined;
    if (timeMs < track.startMs - 2 || timeMs > track.endMs + 2) return undefined;
    const t = Math.max(track.startMs, Math.min(track.endMs, timeMs));
    const frames = track.frames;
    let low = 0;
    let high = frames.length - 1;
    while (low <= high) {
        const mid = (low + high) >>> 1;
        if (frames[mid].frameMs <= t) low = mid + 1;
        else high = mid - 1;
    }
    const prev = high >= 0 ? frames[high] : undefined;
    const next = low < frames.length ? frames[low] : undefined;
    const frameStep = 1000 / track.fps + 2;
    let candidate: TargetFrame | undefined;
    if (prev && next) {
        candidate = Math.abs(prev.frameMs - t) <= Math.abs(next.frameMs - t) ? prev : next;
    } else {
        candidate = prev || next;
    }
    return candidate && Math.abs(candidate.frameMs - t) <= frameStep ? candidate : undefined;
}

/** Resolve exact frame when complete; while running, surface nearest/latest streamed keyframe for live feedback. */
export function resolveLiveTargetFrame(track: TargetTracking | null, timeMs: number): LiveTargetFrameResult {
    if (!track || track.status === "failed" || !track.frames?.length) {
        return { frame: undefined, livePreview: false };
    }
    const exact = targetFrameAt(track, timeMs);
    if (exact) return { frame: exact, livePreview: false };
    if (track.status !== "running") return { frame: undefined, livePreview: false };

    let nearest: TargetFrame | undefined;
    let nearestDiff = Number.POSITIVE_INFINITY;
    let latestWithBox: TargetFrame | undefined;
    for (const item of track.frames) {
        if (!item.box) continue;
        latestWithBox = item;
        const diff = Math.abs(item.frameMs - timeMs);
        if (diff <= 1500 && diff < nearestDiff) {
            nearestDiff = diff;
            nearest = item;
        }
    }
    const preview = nearest || latestWithBox;
    return preview ? { frame: preview, livePreview: true } : { frame: undefined, livePreview: false };
}

/** Merge contiguous detected/missing frames into compact timeline heatbar segments. */
export function buildTrackingCoverageSegments(track: TargetTracking | null, startMs: number, endMs: number): TrackingCoverageSegment[] {
    const duration = endMs - startMs;
    if (!track?.frames?.length || duration <= 0) return [];
    const frames = track.frames;
    const frameMsStep = track.fps > 0 ? 1000 / track.fps : duration / frames.length;
    const segments: TrackingCoverageSegment[] = [];

    for (let i = 0; i < frames.length; i++) {
        const frame = frames[i];
        const segStart = Math.max(startMs, Math.min(endMs, frame.frameMs));
        const rawEnd = i + 1 < frames.length ? Math.min(frames[i + 1].frameMs, frame.frameMs + frameMsStep * 1.5) : Math.min(endMs, frame.frameMs + frameMsStep);
        const segEnd = Math.max(segStart, Math.min(endMs, rawEnd));
        if (segEnd <= segStart) continue;
        const detected = Boolean(frame.box);
        const startPct = ((segStart - startMs) / duration) * 100;
        const endPct = ((segEnd - startMs) / duration) * 100;
        const last = segments[segments.length - 1];
        if (last && last.detected === detected && Math.abs(last.startPct + last.widthPct - startPct) < 0.35) {
            last.widthPct = Math.min(100 - last.startPct, endPct - last.startPct);
        } else {
            segments.push({
                startPct,
                widthPct: Math.min(100 - startPct, endPct - startPct),
                detected,
            });
        }
    }
    return segments;
}
