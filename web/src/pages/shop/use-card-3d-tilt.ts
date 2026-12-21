import { useCallback, useMemo, useRef, type PointerEvent as ReactPointerEvent } from "react";

export type Card3DTiltOptions = {
    /** Maximum tilt angle in degrees on each axis. */
    maxTilt?: number;
    /** Hover lift / scale multiplier applied via CSS variable. */
    liftScale?: number;
};

type TiltState = {
    raf: number;
    el: HTMLElement | null;
    rx: number;
    ry: number;
    gx: number;
    gy: number;
    active: boolean;
};

const REDUCED_QUERY = "(prefers-reduced-motion: reduce)";

function prefersReducedMotion(): boolean {
    if (typeof window === "undefined" || typeof window.matchMedia !== "function") return false;
    return window.matchMedia(REDUCED_QUERY).matches;
}

/**
 * Zero-rerender pointer-tracked 3D tilt + specular glare handler factory.
 * Writes `--card-rx`, `--card-ry`, `--card-gx`, `--card-gy`, and `--card-hover`
 * directly onto `event.currentTarget.style` inside `requestAnimationFrame`.
 */
export function useCard3DTilt(options: Card3DTiltOptions = {}) {
    const maxTilt = options.maxTilt ?? 7;
    const stateRef = useRef<TiltState>({
        raf: 0,
        el: null,
        rx: 0,
        ry: 0,
        gx: 50,
        gy: 30,
        active: false,
    });

    const flush = useCallback(() => {
        const state = stateRef.current;
        state.raf = 0;
        const el = state.el;
        if (!el) return;
        el.style.setProperty("--card-rx", `${state.rx.toFixed(2)}deg`);
        el.style.setProperty("--card-ry", `${state.ry.toFixed(2)}deg`);
        el.style.setProperty("--card-gx", `${state.gx.toFixed(1)}%`);
        el.style.setProperty("--card-gy", `${state.gy.toFixed(1)}%`);
        el.style.setProperty("--card-hover", state.active ? "1" : "0");
    }, []);

    const schedule = useCallback(() => {
        if (stateRef.current.raf) return;
        if (typeof window === "undefined" || typeof window.requestAnimationFrame !== "function") {
            flush();
            return;
        }
        stateRef.current.raf = window.requestAnimationFrame(flush);
    }, [flush]);

    const onPointerEnter = useCallback(
        (event: ReactPointerEvent<HTMLElement>) => {
            if (event.pointerType === "touch" || prefersReducedMotion()) return;
            const state = stateRef.current;
            state.el = event.currentTarget;
            state.active = true;
            schedule();
        },
        [schedule],
    );

    const onPointerMove = useCallback(
        (event: ReactPointerEvent<HTMLElement>) => {
            if (event.pointerType === "touch" || prefersReducedMotion()) return;
            const el = event.currentTarget;
            const rect = el.getBoundingClientRect();
            if (!rect.width || !rect.height) return;
            const px = Math.min(1, Math.max(0, (event.clientX - rect.left) / rect.width));
            const py = Math.min(1, Math.max(0, (event.clientY - rect.top) / rect.height));
            const state = stateRef.current;
            state.el = el;
            state.rx = (0.5 - py) * 2 * maxTilt;
            state.ry = (px - 0.5) * 2 * maxTilt;
            state.gx = px * 100;
            state.gy = py * 100;
            state.active = true;
            schedule();
        },
        [maxTilt, schedule],
    );

    const onPointerLeave = useCallback(
        (event: ReactPointerEvent<HTMLElement>) => {
            const state = stateRef.current;
            state.el = event.currentTarget;
            state.rx = 0;
            state.ry = 0;
            state.gx = 50;
            state.gy = 30;
            state.active = false;
            schedule();
        },
        [schedule],
    );

    return useMemo(
        () => ({ onPointerEnter, onPointerMove, onPointerLeave }),
        [onPointerEnter, onPointerMove, onPointerLeave],
    );
}

/**
 * Shared event handlers for lists where creating a hook per item is undesirable.
 * Reads `data-tilt-max` if provided (defaults to `maxTilt`).
 */
export function createSharedCard3DTiltHandlers(maxTilt = 6.5) {
    let activeEl: HTMLElement | null = null;
    let rafId = 0;
    let pending: { el: HTMLElement; rx: number; ry: number; gx: number; gy: number; active: boolean } | null = null;

    const flush = () => {
        rafId = 0;
        if (!pending) return;
        const { el, rx, ry, gx, gy, active } = pending;
        el.style.setProperty("--card-rx", `${rx.toFixed(2)}deg`);
        el.style.setProperty("--card-ry", `${ry.toFixed(2)}deg`);
        el.style.setProperty("--card-gx", `${gx.toFixed(1)}%`);
        el.style.setProperty("--card-gy", `${gy.toFixed(1)}%`);
        el.style.setProperty("--card-hover", active ? "1" : "0");
    };

    const enqueue = (el: HTMLElement, rx: number, ry: number, gx: number, gy: number, active: boolean) => {
        pending = { el, rx, ry, gx, gy, active };
        if (rafId) return;
        if (typeof window === "undefined" || typeof window.requestAnimationFrame !== "function") {
            flush();
            return;
        }
        rafId = window.requestAnimationFrame(flush);
    };

    const resetEl = (el: HTMLElement) => {
        el.style.setProperty("--card-rx", "0deg");
        el.style.setProperty("--card-ry", "0deg");
        el.style.setProperty("--card-gx", "50%");
        el.style.setProperty("--card-gy", "28%");
        el.style.setProperty("--card-hover", "0");
    };

    return {
        onPointerEnter(event: ReactPointerEvent<HTMLElement>) {
            if (event.pointerType === "touch" || prefersReducedMotion()) return;
            const el = event.currentTarget;
            if (activeEl && activeEl !== el) resetEl(activeEl);
            activeEl = el;
            enqueue(el, 0, 0, 50, 28, true);
        },
        onPointerMove(event: ReactPointerEvent<HTMLElement>) {
            if (event.pointerType === "touch" || prefersReducedMotion()) return;
            const el = event.currentTarget;
            const rect = el.getBoundingClientRect();
            if (!rect.width || !rect.height) return;
            const customMax = Number(el.dataset.tiltMax);
            const limit = Number.isFinite(customMax) && customMax > 0 ? customMax : maxTilt;
            const px = Math.min(1, Math.max(0, (event.clientX - rect.left) / rect.width));
            const py = Math.min(1, Math.max(0, (event.clientY - rect.top) / rect.height));
            activeEl = el;
            enqueue(el, (0.5 - py) * 2 * limit, (px - 0.5) * 2 * limit, px * 100, py * 100, true);
        },
        onPointerLeave(event: ReactPointerEvent<HTMLElement>) {
            const el = event.currentTarget;
            if (activeEl === el) activeEl = null;
            enqueue(el, 0, 0, 50, 28, false);
        },
    };
}
