/**
 * Mouse wheel to step through pictures: one step per notch. Touchpads send many small deltas,
 * summed up to a notch, and a short pause between two steps keeps a fast spin readable.
 * Returns the wheel handler (bind it with `@wheel.prevent`).
 */
export function useWheelStep(step: (direction: 1 | -1) => void, notch = 50, pauseMs = 120) {
    let sum = 0;
    let lockedUntil = 0;
    return (e: WheelEvent) => {
        const delta = Math.abs(e.deltaY) >= Math.abs(e.deltaX) ? e.deltaY : e.deltaX;
        const now = performance.now();
        if (now < lockedUntil) return;
        // deltaMode 1: lines (Firefox), about 40 pixels each
        sum += e.deltaMode === 1 ? delta * 40 : delta;
        if (Math.abs(sum) < notch) return;
        step(sum > 0 ? 1 : -1);
        sum = 0;
        lockedUntil = now + pauseMs;
    };
}
