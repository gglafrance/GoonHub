import type { MaybeRefOrGetter, Ref } from 'vue';

/**
 * Windowing of a long list of fixed-height rows inside a scrollable container: only the rows
 * in view (plus `overscan` above and below) are rendered. The template renders
 * `rows.slice(start, end)` inside a spacer of `totalHeight` px, translated by `offsetTop`.
 */
export function useVirtualRows(
    container: Ref<HTMLElement | null>,
    count: MaybeRefOrGetter<number>,
    rowHeight: MaybeRefOrGetter<number>,
    overscan = 8,
) {
    const scrollTop = ref(0);
    const viewport = ref(600);

    const height = computed(() => Math.max(1, toValue(rowHeight)));
    const total = computed(() => toValue(count));
    const start = computed(() =>
        Math.max(0, Math.floor(scrollTop.value / height.value) - overscan),
    );
    const end = computed(() =>
        Math.min(
            total.value,
            Math.ceil((scrollTop.value + viewport.value) / height.value) + overscan,
        ),
    );
    const offsetTop = computed(() => start.value * height.value);
    const totalHeight = computed(() => total.value * height.value);

    let frame = 0;
    function onScroll() {
        if (frame) return;
        frame = requestAnimationFrame(() => {
            frame = 0;
            if (container.value) scrollTop.value = container.value.scrollTop;
        });
    }

    let observer: ResizeObserver | null = null;
    // the container may appear later (v-if): attach to whichever element is current
    watch(
        container,
        (el, old) => {
            old?.removeEventListener('scroll', onScroll);
            observer?.disconnect();
            observer = null;
            if (!el) return;
            viewport.value = el.clientHeight || 600;
            scrollTop.value = el.scrollTop;
            el.addEventListener('scroll', onScroll, { passive: true });
            observer = new ResizeObserver(() => {
                viewport.value = el.clientHeight || 600;
            });
            observer.observe(el);
        },
        { immediate: true, flush: 'post' },
    );
    onBeforeUnmount(() => {
        container.value?.removeEventListener('scroll', onScroll);
        observer?.disconnect();
        if (frame) cancelAnimationFrame(frame);
    });

    /** Scrolls back to the top (after a filter change). */
    function reset() {
        if (container.value) container.value.scrollTop = 0;
        scrollTop.value = 0;
    }

    return { start, end, offsetTop, totalHeight, reset };
}
