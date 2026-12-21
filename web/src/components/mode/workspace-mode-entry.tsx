import { Infinity as InfinityIcon, X } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { BrandLogoFrame } from "@/components/brand/brand-logo";
import { ModeChevron, ModeGlyph, ModeSwitcher } from "@/components/mode/mode-switcher";
import { useUserStore } from "@/stores/use-user-store";
import type { WorkspaceMode } from "@/stores/use-workspace-mode-store";
import "./workspace-mode-entry.css";

const NEW_ACCOUNT_WINDOW_MS = 24 * 60 * 60 * 1000;
const MODE_LABELS: Record<WorkspaceMode, string> = { create: "创作", ecommerce: "电商", drama: "短剧" };
const seenInSession = new Set<string>();

function hasSeenHint(key: string) {
    try {
        return seenInSession.has(key) || localStorage.getItem(key) === "1";
    } catch {
        return seenInSession.has(key);
    }
}

function rememberHint(key: string) {
    seenInSession.add(key);
    try {
        localStorage.setItem(key, "1");
    } catch {
        // Users who block storage still get one prompt per app session.
    }
}

export function WorkspaceModeEntry({ mode, showCreationHint, onOpen }: { mode: WorkspaceMode; showCreationHint: boolean; onOpen: () => void }) {
    const user = useUserStore((state) => state.user);
    const hydrated = useUserStore((state) => state.hydrated);
    const ecommerce = useUserStore((state) => state.features.ecommerceEnabled);
    const [hintOpen, setHintOpen] = useState(false);
    const root = useRef<HTMLDivElement>(null);

    useEffect(() => {
        if (!showCreationHint) {
            setHintOpen(false);
            return;
        }
        if (!hydrated || !user?.id || !user.createdAt || !ecommerce) return;
        const age = Date.now() - Date.parse(user.createdAt);
        if (!Number.isFinite(age) || age < 0 || age >= NEW_ACCOUNT_WINDOW_MS) return;
        const key = `meiye:creation-mode-hint:${user.id}`;
        if (hasSeenHint(key)) return;
        rememberHint(key);
        setHintOpen(true);
    }, [ecommerce, hydrated, showCreationHint, user?.createdAt, user?.id]);

    useEffect(() => {
        if (!hintOpen) return;
        const escape = (event: KeyboardEvent) => {
            if (event.key === "Escape") setHintOpen(false);
        };
        document.addEventListener("keydown", escape);
        return () => document.removeEventListener("keydown", escape);
    }, [hintOpen]);

    return (
        <div className="workspace-mode-entry" ref={root}>
            <ModeSwitcher
                onOpen={() => {
                    setHintOpen(false);
                    onOpen();
                }}
                trigger={(open) => (
                    <span className="creation-mode-trigger" data-open={open || undefined}>
                        {mode === "ecommerce" ? (
                            <ModeGlyph mode={mode} className="creation-mode-commerce-glyph size-5" />
                        ) : (
                            <BrandLogoFrame className="creation-mode-logo" logoClassName="size-5 object-contain" alt="" fallback={<InfinityIcon className="size-4" aria-hidden="true" />} />
                        )}
                        <span>{MODE_LABELS[mode]}</span>
                        <ModeChevron open={open} />
                    </span>
                )}
            />
            {showCreationHint && hintOpen && ecommerce ? (
                <aside className="creation-mode-hint" aria-label="工作区切换提示">
                    <div role="status">
                        <strong>在这里切换工作区</strong>
                        <p>点击「创作」，切换到电商工作区。</p>
                    </div>
                    <button
                        type="button"
                        className="app-workspace-topbar-icon-button"
                        aria-label="关闭工作区切换提示"
                        onClick={() => {
                            setHintOpen(false);
                            root.current?.querySelector<HTMLElement>(".ms-switcher-trigger")?.focus();
                        }}
                    >
                        <X aria-hidden="true" />
                    </button>
                </aside>
            ) : null}
        </div>
    );
}
