import { beforeEach, describe, expect, test } from "bun:test";
import { isFrontendReturnPath, resolveFrontendReturnTarget, useWorkspaceModeStore } from "../src/stores/use-workspace-mode-store";

describe("workspace frontend return route preservation", () => {
    beforeEach(() => {
        useWorkspaceModeStore.setState({
            mode: "ecommerce",
            lastFrontendPath: "/shop",
            lastFrontendMode: "ecommerce",
        });
    });

    test("rejects admin, auth, share, guide, and external-like paths", () => {
        expect(isFrontendReturnPath("/admin")).toBe(false);
        expect(isFrontendReturnPath("/admin/users")).toBe(false);
        expect(isFrontendReturnPath("/login")).toBe(false);
        expect(isFrontendReturnPath("/register")).toBe(false);
        expect(isFrontendReturnPath("/guide/canvas")).toBe(false);
        expect(isFrontendReturnPath("/share/canvas/abc")).toBe(false);
        expect(isFrontendReturnPath("//evil.com/path")).toBe(false);

        expect(isFrontendReturnPath("/")).toBe(true);
        expect(isFrontendReturnPath("/shop")).toBe(true);
        expect(isFrontendReturnPath("/shop/video")).toBe(true);
        expect(isFrontendReturnPath("/marketing")).toBe(true);
        expect(isFrontendReturnPath("/assets")).toBe(true);
    });

    test("preserves exact ecommerce page and mode across admin navigation", () => {
        const store = useWorkspaceModeStore.getState();
        store.setMode("ecommerce");
        store.rememberFrontendRoute("/shop/video", "ecommerce");

        // Visiting non-frontend routes must never overwrite the remembered page/mode.
        store.rememberFrontendRoute("/admin", "ecommerce");
        store.rememberFrontendRoute("/admin/channels", "ecommerce");

        const target = resolveFrontendReturnTarget(useWorkspaceModeStore.getState());
        expect(target).toEqual({ path: "/shop/video", mode: "ecommerce" });
    });

    test("preserves shared routes like marketing with query string and active mode", () => {
        const store = useWorkspaceModeStore.getState();
        store.setMode("ecommerce");
        store.rememberFrontendRoute("/marketing?tab=publish", "ecommerce");
        store.rememberFrontendRoute("/admin/marketing-workbench");

        const target = resolveFrontendReturnTarget(useWorkspaceModeStore.getState());
        expect(target).toEqual({ path: "/marketing?tab=publish", mode: "ecommerce" });
    });

    test("falls back cleanly to ecommerce home when legacy state has no lastFrontendPath", () => {
        expect(resolveFrontendReturnTarget({ mode: "ecommerce" })).toEqual({ path: "/shop", mode: "ecommerce" });
        expect(resolveFrontendReturnTarget({ mode: "drama" })).toEqual({ path: "/shop", mode: "ecommerce" });
        expect(resolveFrontendReturnTarget({ mode: "create" })).toEqual({ path: "/shop", mode: "ecommerce" });
        expect(resolveFrontendReturnTarget({ mode: "ecommerce", lastFrontendPath: "/admin/users" })).toEqual({ path: "/shop", mode: "ecommerce" });
    });
});
