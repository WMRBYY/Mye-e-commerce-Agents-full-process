import { RailIcon, type RailIconName } from "./mode-icons";
import "./commerce-rail-icon.css";

const RAIL_ICON_MAP = {
    home: "home",
    spark: "image",
    detail: "detail",
    canvas: "canvas",
    video: "video",
    script: "script",
    hot: "hot",
    marketing: "marketing",
    folder: "folder",
} as const satisfies Record<string, RailIconName>;

export type CommerceRailIconName = keyof typeof RAIL_ICON_MAP;

export function CommerceRailIcon({ name }: { name: CommerceRailIconName }) {
    return <RailIcon name={RAIL_ICON_MAP[name]} className="size-5" />;
}

export function CommerceModeGlyph({ className }: { className?: string }) {
    return (
        <svg className={className} viewBox="0 0 24 24" fill="currentColor" aria-hidden="true" focusable="false">
            <path opacity=".55" fill="none" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" d="M8.3 8.6V6.8a3.7 3.7 0 0 1 7.4 0v1.8" />
            <path
                fillRule="evenodd"
                d="M5.5 7.5h13a2 2 0 0 1 2 2.2l-1 8a3.3 3.3 0 0 1-3.2 2.8H7.7a3.3 3.3 0 0 1-3.3-2.8l-.9-8a2 2 0 0 1 2-2.2Zm5.9 3.5a.6.6 0 0 1 1.2 0l.6 1.6c.2.4.5.8.9.9l1.6.6a.6.6 0 0 1 0 1.2l-1.6.6c-.4.2-.7.5-.9.9l-.6 1.6a.6.6 0 0 1-1.2 0l-.6-1.6a1.7 1.7 0 0 0-.9-.9l-1.6-.6a.6.6 0 0 1 0-1.2l1.6-.6c.4-.1.7-.5.9-.9Z"
            />
        </svg>
    );
}
