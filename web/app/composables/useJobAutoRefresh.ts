/**
 * Composable for auto-refresh toggle with localStorage persistence.
 */
export const useJobAutoRefresh = (options: { onRefresh: () => void; intervalMs?: number }) => {
    const autoRefresh = ref(localStorage.getItem('jobs-auto-refresh') === 'true');
    const intervalMs = options.intervalMs ?? 5000;

    const poll = useVisibleInterval(options.onRefresh, intervalMs);

    watch(
        autoRefresh,
        (enabled) => {
            localStorage.setItem('jobs-auto-refresh', String(enabled));
            if (enabled) poll.start();
            else poll.stop();
        },
        { immediate: true },
    );

    const toggle = () => {
        autoRefresh.value = !autoRefresh.value;
    };

    return {
        autoRefresh,
        toggle,
    };
};
