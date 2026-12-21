import { expect, test } from "bun:test";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { renderToStaticMarkup } from "react-dom/server";

import { HomeAmbientBackdrop } from "../src/pages/create/home/home-ambient";
import { HomeSurfaceSwitch } from "../src/pages/create/home/home-hero";

const webRoot = join(import.meta.dir, "..");
const read = (rel: string) => readFileSync(join(webRoot, rel), "utf8");

test("HomeSurfaceSwitch renders both tabs with luminous pill and sheen layer", () => {
    const html = renderToStaticMarkup(<HomeSurfaceSwitch value="generate" onChange={() => {}} />);
    expect(html).toContain('class="home-surface-switch"');
    expect(html).toContain('role="tablist"');
    expect(html).toContain('aria-selected="true"');
    expect(html).toContain("home-surface-pill");
    expect(html).toContain("home-surface-pill-sheen");
    expect(html).toContain("home-surface-label");
});

test("HomeAmbientBackdrop renders glow, drifting orbs, and grid", () => {
    const html = renderToStaticMarkup(<HomeAmbientBackdrop />);
    expect(html).toContain("home-ambient-glow");
    expect(html).toContain("home-ambient-orb is-left");
    expect(html).toContain("home-ambient-orb is-right");
    expect(html).toContain("home-ambient-grid");
});

test("home-jimeng.css fixes dark mode active pill contrast and upgrades floating prompt", () => {
    const css = read("src/pages/create/home/home-jimeng.css");

    // Dark mode active pill uses crisp white text on dark luminous glass, not white-on-light-gray
    expect(css).toMatch(/html\.dark\s+\.home-surface-switch\s+button\.is-active\s*\{[^}]*color:\s*#ffffff;/);
    expect(css).toMatch(/\.home-surface-switch\s+button\.is-active\s*\{[^}]*color:\s*var\(--home-accent\);/);
    expect(css).toContain("@keyframes home-hero-shimmer");
    expect(css).toContain("@keyframes home-pill-sheen");
    expect(css).toContain(".home-surface-pill-sheen");

    // Frosted floating prompt capsule styles
    expect(css).toContain(".creation-home .creation-floating-prompt");
    expect(css).toContain(".creation-home .creation-floating-prompt-icon");
    expect(css).toContain(".creation-home .creation-floating-prompt-expand");

    // Reduced-motion guards
    expect(css).toMatch(/@media\s*\(prefers-reduced-motion:\s*reduce\)\s*\{[^}]*\.home-hero h1 em/s);
    expect(css).toMatch(/@media\s*\(prefers-reduced-motion:\s*reduce\)\s*\{[^}]*\.home-surface-pill-sheen/s);
});

test("home-visuals.css keeps composer interior opaque/clean and masks rim strictly to edge", () => {
    const css = read("src/pages/create/home/home-visuals.css");
    expect(css).toContain("@keyframes home-ambient-breathe");
    expect(css).toContain("@keyframes home-ambient-orb-drift-a");
    expect(css).toContain("@keyframes home-ambient-orb-drift-b");
    expect(css).toContain("@keyframes home-ambient-grid-breathe");
    expect(css).toContain("@keyframes home-rim-rotate");
    expect(css).toContain(".home-composer-rim");
    expect(css).toContain("mask-composite: exclude;");
    expect(css).toContain("-webkit-mask-composite: xor;");
    expect(css).toMatch(/\.home-composer-rim\s*\{[^}]*opacity:\s*0;/);
    expect(css).toMatch(/html\.dark\s+:is\(\.creation-home,\s*\.home-composer-surface\)\s*\{[^}]*--home-composer:\s*var\(--user-surface\);/);
    expect(css).not.toContain("color-mix(in srgb, var(--user-surface) 92%, transparent)");
    expect(css).toMatch(/\.creation-composer-shell\.is-home\s+\.creation-chat-composer::before,\s*\.creation-composer-shell\.is-home\s+\.creation-chat-composer::after\s*\{[^}]*content:\s*none;/);
    expect(css).toContain("creation-composer-shell.is-home:hover");
    expect(css).not.toMatch(/creation-composer-shell\.is-home\s+\.creation-chat-composer[^}]*:hover\s*\{\s*outline-color:/);
    expect(css).toMatch(/@media\s*\(prefers-reduced-motion:\s*reduce\)\s*\{[^}]*\.home-composer-rim::before/s);
});

test("create home page keeps HomeGallery and removes InspirationHall and source notice", () => {
    const src = read("src/pages/create/index.tsx");
    expect(src).toContain("<HomeGallery onUse={useGalleryItem} />");
    expect(src).toContain("creation-floating-prompt-icon");
    expect(src).toContain("creation-floating-prompt-expand");
    expect(src).not.toContain("InspirationHall");
    expect(src).not.toContain("creation-source-notice");
    expect(src).not.toContain("declaredInspirationSources");
    expect(src).not.toContain(".inspiration-video-section");
});

test("home layout bypasses HoverBorderGradient and disables interior spotlight", () => {
    const src = read("src/pages/create/creation-workspace.tsx");
    expect(src).toContain('<span className="home-composer-rim" aria-hidden="true" />');
    expect(src).toContain('spotlightColor={homeLayout ? "transparent" : "color-mix(in srgb, var(--user-ink) 12%, transparent)"}');
    expect(src).toContain('HoverBorderGradient as="div" duration={2.2} containerClassName="creation-composer-shell"');
});
