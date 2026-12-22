/** Calls fn at once then every `ms` between start() and stop(); stopped with the component. */
export function usePollingTimer(fn: () => void, ms: number) {
    let timer: ReturnType<typeof setInterval> | null = null;
    const stop = () => {
        if (timer) clearInterval(timer);
        timer = null;
    };
    const start = () => {
        stop();
        fn();
        timer = setInterval(fn, ms);
    };
    onUnmounted(stop);
    return { start, stop };
}
