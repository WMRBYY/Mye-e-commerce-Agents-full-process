import { useCanvasStore, flushCanvasStorePersistence } from "@/stores/canvas/use-canvas-store";
import { useAssetStore } from "@/stores/use-asset-store";
import { useUserStore } from "@/stores/use-user-store";
import { ApiError } from "@/services/api/request";
import { getRemoteCanvasProject } from "@/services/api/user-data";
import { captureUserSession, assertCurrentUserSession, getActiveUserScope } from "@/lib/user-scope";
import { loadCanvasProjectForEditing, saveRemoteUserDataNow } from "@/services/user-data-sync";
import { localForageStorageForScope } from "@/lib/localforage-storage";
import type { CanvasLayer } from "@/pages/shop/shop-workflow-layer";
import { loadVideoDraft } from "@/pages/ecommerce/video/video-draft";
import { readShopCanvasProjects, saveShopCanvasProjects, shopCanvasProjectLayerKey, type ShopCanvasProject } from "./shop-canvas-projects";
import { cloneWorkflowNodes } from "./shop-canvas-workflows";
import { shopCanvasGeneratedCoverCandidates, shopCanvasUnifiedCoverCandidates, type ShopCanvasProjectCover } from "./shop-canvas-project-cover";
import { recoverCanvasCoverNodes } from "./shop-canvas-cover-recovery";

const MAX_REMOTE_COVER_CONCURRENCY = 3;
const MAX_REMOTE_COVER_CACHE_ENTRIES = 200;
const REMOTE_COVER_HIT_TTL_MS = 5 * 60_000;
const REMOTE_COVER_EMPTY_TTL_MS = 60_000;

type CachedRemoteCovers = { covers: ShopCanvasProjectCover[]; expiresAt: number };

const remoteCoverCache = new Map<string, CachedRemoteCovers>();
const remoteCoverInFlight = new Map<string, Promise<ShopCanvasProjectCover[]>>();
let activeRemoteCoverReads = 0;
const remoteCoverWaiters: Array<() => void> = [];

export function clearRemoteCanvasCoverCache() {
    remoteCoverCache.clear();
    remoteCoverInFlight.clear();
}

async function withRemoteCoverSlot<T>(task: () => Promise<T>): Promise<T> {
    if (activeRemoteCoverReads >= MAX_REMOTE_COVER_CONCURRENCY) {
        await new Promise<void>((resolve) => remoteCoverWaiters.push(resolve));
    }
    activeRemoteCoverReads += 1;
    try {
        return await task();
    } finally {
        activeRemoteCoverReads -= 1;
        const next = remoteCoverWaiters.shift();
        if (next) next();
    }
}

function rememberRemoteCovers(cacheKey: string, covers: ShopCanvasProjectCover[]) {
    while (remoteCoverCache.size >= MAX_REMOTE_COVER_CACHE_ENTRIES) {
        const oldest = remoteCoverCache.keys().next().value;
        if (oldest === undefined) break;
        remoteCoverCache.delete(oldest);
    }
    remoteCoverCache.set(cacheKey, {
        covers,
        expiresAt: Date.now() + (covers.length ? REMOTE_COVER_HIT_TTL_MS : REMOTE_COVER_EMPTY_TTL_MS),
    });
}

function safeLocalStorageGet(key: string): string | null {
    try {
        return typeof localStorage === "undefined" ? null : localStorage.getItem(key);
    } catch {
        return null;
    }
}

function isSameAccountSession(scope: string, userId: string): boolean {
    const activeUser = useUserStore.getState().user?.id;
    if (activeUser) return activeUser === userId;
    return getActiveUserScope() === scope;
}

async function readRemoteCanvasProjectCovers(scope: string, userId: string, project: ShopCanvasProject): Promise<ShopCanvasProjectCover[]> {
    if (!userId || userId === "guest" || !isSameAccountSession(scope, userId)) return [];
    const cacheKey = `${userId}:${project.id}:${project.updatedAt}`;
    const cached = remoteCoverCache.get(cacheKey);
    if (cached && cached.expiresAt > Date.now()) return cached.covers;
    if (cached) remoteCoverCache.delete(cacheKey);

    let pending = remoteCoverInFlight.get(cacheKey);
    if (!pending) {
        pending = withRemoteCoverSlot(async () => {
            if (!isSameAccountSession(scope, userId)) return [];
            try {
                const { project: remote } = await getRemoteCanvasProject(project.id);
                if (!isSameAccountSession(scope, userId)) return [];
                const covers = shopCanvasUnifiedCoverCandidates(remote.nodes, useAssetStore.getState().assets);
                rememberRemoteCovers(cacheKey, covers);
                return covers;
            } catch (error) {
                if (isSameAccountSession(scope, userId) && error instanceof ApiError && (error.status === 404 || error.status === 403)) {
                    rememberRemoteCovers(cacheKey, []);
                }
                return [];
            }
        }).finally(() => {
            if (remoteCoverInFlight.get(cacheKey) === pending) remoteCoverInFlight.delete(cacheKey);
        });
        remoteCoverInFlight.set(cacheKey, pending);
    }

    const covers = await pending;
    return isSameAccountSession(scope, userId) ? covers : [];
}

async function resolveProjectGeneratedCovers(scope: string, userId: string, project: ShopCanvasProject): Promise<ShopCanvasProjectCover[]> {
    const storeState = useCanvasStore.getState();
    const localUnified = storeState.openProject(project.id);
    if (localUnified) {
        const unifiedCovers = shopCanvasUnifiedCoverCandidates(localUnified.nodes, useAssetStore.getState().assets);
        if (unifiedCovers.length) return unifiedCovers;
    }

    const storage = localForageStorageForScope(scope);
    const key = shopCanvasProjectLayerKey(userId, project.id);
    const raw = (await Promise.resolve(storage.getItem(key)).catch(() => null)) ?? safeLocalStorageGet(key);
    if (raw) {
        try {
            const nodes: unknown = JSON.parse(raw);
            const recovered = await recoverCanvasCoverNodes(scope, nodes).catch(() => nodes);
            const legacyCovers = shopCanvasGeneratedCoverCandidates(recovered);
            if (legacyCovers.length) return legacyCovers;
        } catch {
            /* Ignore malformed legacy layer snapshot and fall through to cloud lookup. */
        }
    }

    if (storeState.hydrated && userId && userId !== "guest") {
        return readRemoteCanvasProjectCovers(scope, userId, project);
    }
    return [];
}

export async function readCanvasProjectCovers(scope: string, userId: string, project: ShopCanvasProject): Promise<ShopCanvasProjectCover[]> {
    const storage = localForageStorageForScope(scope);
    const [manual, generated] = await Promise.all([
        project.coverKey ? Promise.resolve(storage.getItem(project.coverKey)).catch(() => null) : null,
        resolveProjectGeneratedCovers(scope, userId, project),
    ]);
    return [...(manual ? [{ kind: "custom" as const, src: manual }] : []), ...generated];
}

export async function duplicateCanvasProject(scope: string, userId: string, source: ShopCanvasProject) {
    const storage = localForageStorageForScope(scope);
    if (source.unified) {
        const session = captureUserSession();
        const original = await loadCanvasProjectForEditing(source.id);
        assertCurrentUserSession(session);
        if (!original) throw new Error("无法读取画布，请重新打开项目后再复制");
        const name = source.name + " 副本";
        const id = useCanvasStore.getState().importProject({ ...structuredClone(original), title: name, chatSessions: [], activeChatId: null });
        await flushCanvasStorePersistence();
        assertCurrentUserSession(session);
        const project = { ...source, name, id, updatedAt: new Date().toISOString() };
        saveShopCanvasProjects(userId, [project, ...readShopCanvasProjects(userId)]);
        await saveRemoteUserDataNow(id);
        return project;
    }
    const raw = await storage.getItem(`ecommerce-canvas:shop-canvas:${userId}:${source.id}`);
    const nodes: CanvasLayer[] = JSON.parse(raw || localStorage.getItem(`ecommerce-canvas:shop-canvas:${userId}:${source.id}`) || "[]");
    const saved = await storage.getItem(`shop-canvas-drafts:${source.id}`);
    const drafts = new Map<string, unknown>(JSON.parse(saved || "[]"));
    const snapshot = nodes.map((node) => ({ ...node, config: node.draftKind === "video-replace" ? loadVideoDraft(`${userId}:canvas:${source.id}:${node.id}`) || node.config : drafts.get(node.id) || node.config }));
    const project = { ...source, id: crypto.randomUUID(), name: `${source.name} 副本`, updatedAt: new Date().toISOString() };
    await storage.setItem(`ecommerce-canvas:shop-canvas:${userId}:${project.id}`, JSON.stringify(cloneWorkflowNodes(snapshot)));
    saveShopCanvasProjects(userId, [project, ...readShopCanvasProjects(userId)]);
    return project;
}

/** Store a bounded thumbnail in IndexedDB; metadata in localStorage never contains image bytes. */
export async function saveCanvasCover(scope: string, file: File) {
    if (!["image/png", "image/jpeg", "image/webp"].includes(file.type)) throw new Error("请选择 PNG、JPG 或 WebP 图片");
    if (file.size > 10 * 1024 * 1024) throw new Error("封面图片不能超过 10 MB");
    const bitmap = await createImageBitmap(file);
    try {
        const canvas = document.createElement("canvas");
        const scale = Math.min(1, 960 / Math.max(bitmap.width, bitmap.height));
        canvas.width = Math.max(1, Math.round(bitmap.width * scale));
        canvas.height = Math.max(1, Math.round(bitmap.height * scale));
        const context = canvas.getContext("2d");
        if (!context) throw new Error("无法读取图片，请换一张图片重试");
        context.drawImage(bitmap, 0, 0, canvas.width, canvas.height);
        const coverKey = `shop-canvas-cover:${crypto.randomUUID()}`;
        await localForageStorageForScope(scope).setItem(coverKey, canvas.toDataURL("image/webp", 0.86));
        return coverKey;
    } finally {
        bitmap.close();
    }
}
