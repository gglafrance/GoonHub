import type { Ref } from 'vue';

interface ProgressiveCountOptions {
    /** Items rendered at once (enough to fill the screen). */
    initial: number;
    /** Items added per idle slice after that. */
    chunk: number;
}

/**
 * Renders a long list progressively: `limit` starts at `initial` and grows by `chunk` per idle
 * slice until it covers `total`, so the first items show at once and the page stays responsive
 * while the rest renders. The growth waits for the web fonts (the items are measured).
 */
export function useProgressiveCount(
    total: Ref<number>,
    { initial, chunk }: ProgressiveCountOptions,
) {
    const limit = ref(initial);
    let handle: number | null = null;
    let usesIdle = false;
    let generation = 0;

    const cancel = () => {
        if (handle === null) return;
        if (usesIdle) window.cancelIdleCallback(handle);
        else window.clearTimeout(handle);
        handle = null;
    };

    const schedule = () => {
        cancel();
        if (limit.value >= total.value) return;
        usesIdle = typeof window.requestIdleCallback === 'function';
        handle = usesIdle
            ? window.requestIdleCallback(step, { timeout: 100 })
            : window.setTimeout(step, 16);
    };

    function step() {
        handle = null;
        limit.value = Math.min(total.value, limit.value + chunk);
        schedule();
    }

    /** Starts over from the first items (new data). */
    const reset = () => {
        cancel();
        limit.value = initial;
        const current = ++generation;
        const fonts = typeof document !== 'undefined' ? document.fonts?.ready : undefined;
        if (!fonts) {
            schedule();
            return;
        }
        fonts.then(
            () => {
                if (current === generation) schedule();
            },
            () => {
                if (current === generation) schedule();
            },
        );
    };

    /** Renders at least the first `count` items now. */
    const ensure = (count: number) => {
        if (limit.value >= count) return;
        limit.value = count;
        schedule();
    };

    onBeforeUnmount(() => {
        generation++;
        cancel();
    });

    return { limit, reset, ensure };
}
