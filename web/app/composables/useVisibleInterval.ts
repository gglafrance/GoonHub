/**
 * Polling that only runs while the page is shown: `fn` every `ms` between start() and stop()
 * (called on unmount too). In a hidden tab nothing is asked to the server; a call that was due
 * meanwhile is made as soon as the tab is shown again.
 */
export function useVisibleInterval(fn: () => void, ms: number) {
    let timer: ReturnType<typeof setInterval> | null = null;
    let missed = false;

    const tick = () => {
        missed = document.hidden;
        if (!missed) fn();
    };
    const onVisibility = () => {
        if (document.hidden || !missed) return;
        missed = false;
        fn();
    };

    const stop = () => {
        if (timer === null) return;
        clearInterval(timer);
        timer = null;
        missed = false;
        document.removeEventListener('visibilitychange', onVisibility);
    };
    const start = () => {
        stop();
        timer = setInterval(tick, ms);
        document.addEventListener('visibilitychange', onVisibility);
    };

    onUnmounted(stop);
    return { start, stop };
}
