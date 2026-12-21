import type { VideoReplicationProject } from "@/services/api/video-replication";
import type { ReplicationStageTab } from "./replication-video-stage";

const STORAGE_PREFIX = "meiye:shop-video-stage:v1:";
const VALID_TABS: ReadonlySet<string> = new Set(["source", "result", "compare"]);

export type PersistedReplicationStage = {
    activeProjectId: string | null;
    stageTab: ReplicationStageTab;
    explicitFresh?: boolean;
    projectSnapshot?: VideoReplicationProject | null;
    updatedAt: number;
};

function storageKey(userId: string) {
    return `${STORAGE_PREFIX}${userId}`;
}

export function loadReplicationStage(userId: string): PersistedReplicationStage | null {
    if (!userId || typeof window === "undefined") return null;
    try {
        const raw = window.localStorage.getItem(storageKey(userId));
        if (!raw) return null;
        const parsed = JSON.parse(raw) as Partial<PersistedReplicationStage> | null;
        if (!parsed || typeof parsed !== "object") return null;
        const activeProjectId = typeof parsed.activeProjectId === "string" && parsed.activeProjectId.trim() ? parsed.activeProjectId : null;
        const stageTab: ReplicationStageTab = typeof parsed.stageTab === "string" && VALID_TABS.has(parsed.stageTab) ? (parsed.stageTab as ReplicationStageTab) : activeProjectId ? "result" : "source";
        const explicitFresh = Boolean(parsed.explicitFresh);
        const snapshot = parsed.projectSnapshot && typeof parsed.projectSnapshot === "object" && activeProjectId && parsed.projectSnapshot.id === activeProjectId ? parsed.projectSnapshot : null;
        const updatedAt = typeof parsed.updatedAt === "number" && Number.isFinite(parsed.updatedAt) ? parsed.updatedAt : Date.now();
        return {
            activeProjectId,
            stageTab,
            explicitFresh,
            projectSnapshot: snapshot,
            updatedAt,
        };
    } catch {
        return null;
    }
}

export function saveReplicationStage(userId: string, state: PersistedReplicationStage): void {
    if (!userId || typeof window === "undefined") return;
    const key = storageKey(userId);
    const payload: PersistedReplicationStage = {
        activeProjectId: state.activeProjectId,
        stageTab: VALID_TABS.has(state.stageTab) ? state.stageTab : "source",
        explicitFresh: Boolean(state.explicitFresh),
        projectSnapshot: state.activeProjectId && state.projectSnapshot?.id === state.activeProjectId ? state.projectSnapshot : null,
        updatedAt: typeof state.updatedAt === "number" && Number.isFinite(state.updatedAt) ? state.updatedAt : Date.now(),
    };
    try {
        window.localStorage.setItem(key, JSON.stringify(payload));
    } catch {
        if (!payload.projectSnapshot) return;
        try {
            window.localStorage.setItem(key, JSON.stringify({ ...payload, projectSnapshot: null }));
        } catch {
            // Ignore storage quota / privacy restrictions.
        }
    }
}
