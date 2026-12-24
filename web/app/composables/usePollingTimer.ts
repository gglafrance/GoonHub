/**
 * Calls fn at once then every `ms` between start() and stop(), not while the page is hidden
 * (useVisibleInterval); stopped with the component.
 */
export function usePollingTimer(fn: () => void, ms: number) {
    const { start: startInterval, stop } = useVisibleInterval(fn, ms);
    const start = () => {
        stop();
        fn();
        startInterval();
    };
    return { start, stop };
}
