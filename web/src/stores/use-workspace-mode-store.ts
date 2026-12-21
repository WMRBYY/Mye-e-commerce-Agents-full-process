import { create } from "zustand";
import { persist } from "zustand/middleware";

/** 自部署版使用电商导航。旧浏览器会话中的模式设置会迁回电商。 */
export type WorkspaceMode = "create" | "ecommerce" | "drama";

export const WORKSPACE_MODE_HOME: Record<WorkspaceMode, string> = { create: "/", ecommerce: "/shop", drama: "/drama" };

const VALID: WorkspaceMode[] = ["ecommerce"];
const NON_FRONTEND_PREFIXES = ["/admin", "/login", "/register", "/forgot-password", "/reset-password", "/privacy", "/share", "/works", "/ark-portrait", "/guide"];

export function isFrontendReturnPath(pathname: string): boolean {
    if (!pathname.startsWith("/") || pathname.startsWith("//")) return false;
    return !NON_FRONTEND_PREFIXES.some((prefix) => pathname === prefix || pathname.startsWith(`${prefix}/`));
}

export function resolveFrontendReturnTarget(state: { mode: WorkspaceMode; lastFrontendPath?: string; lastFrontendMode?: WorkspaceMode }): { path: string; mode: WorkspaceMode } {
    const candidate = typeof state.lastFrontendPath === "string" ? state.lastFrontendPath : "";
    const pathnamePart = candidate.split(/[?#]/, 1)[0];
    if (candidate && isFrontendReturnPath(pathnamePart)) {
        const resolvedMode = modeFromPath(pathnamePart) || (state.lastFrontendMode && VALID.includes(state.lastFrontendMode) ? state.lastFrontendMode : "ecommerce");
        return { path: candidate, mode: resolvedMode };
    }
    return { path: WORKSPACE_MODE_HOME.ecommerce, mode: "ecommerce" };
}

type Store = {
    mode: WorkspaceMode;
    lastFrontendPath: string;
    lastFrontendMode: WorkspaceMode;
    setMode: (mode: WorkspaceMode) => void;
    rememberFrontendRoute: (path: string, mode?: WorkspaceMode) => void;
};

export const useWorkspaceModeStore = create<Store>()(
    persist(
        (set) => ({
            mode: "ecommerce",
            lastFrontendPath: "/shop",
            lastFrontendMode: "ecommerce",
            setMode: (mode) => set((state) => (VALID.includes(mode) && state.mode !== mode ? { mode } : state)),
            rememberFrontendRoute: (path, mode) =>
                set((state) => {
                    const pathnamePart = path.split(/[?#]/, 1)[0];
                    if (!isFrontendReturnPath(pathnamePart)) return state;
                    const nextMode = mode && VALID.includes(mode) ? mode : modeFromPath(pathnamePart) || "ecommerce";
                    if (state.lastFrontendPath === path && state.lastFrontendMode === nextMode) return state;
                    return { lastFrontendPath: path, lastFrontendMode: nextMode };
                }),
        }),
        {
            name: "meiye:workspace_mode",
            merge: (persisted, current) => {
                const stored = (persisted || {}) as Partial<Store>;
                const restoredMode: WorkspaceMode = VALID.includes(stored.mode as WorkspaceMode) ? (stored.mode as WorkspaceMode) : "ecommerce";
                const rawPath = typeof stored.lastFrontendPath === "string" ? stored.lastFrontendPath : "";
                const validPath = rawPath && isFrontendReturnPath(rawPath.split(/[?#]/, 1)[0]) ? rawPath : WORKSPACE_MODE_HOME[restoredMode];
                const restoredFrontendMode: WorkspaceMode = VALID.includes(stored.lastFrontendMode as WorkspaceMode) ? (stored.lastFrontendMode as WorkspaceMode) : restoredMode;
                return {
                    ...current,
                    mode: restoredMode,
                    lastFrontendPath: validPath,
                    lastFrontendMode: restoredFrontendMode,
                };
            },
        },
    ),
);

/** 地址明确属于某个模式时返回该模式；共用页面（画布、资产等）返回 null，沿用当前模式。 */
export function modeFromPath(pathname: string): WorkspaceMode | null {
    if (pathname === "/" || pathname === "/shop" || pathname.startsWith("/shop/")) return "ecommerce";
    return null;
}
