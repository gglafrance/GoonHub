import type { Ref } from 'vue';

/**
 * A long list rendered by steps: the first `step` items, then `step` more each time the end of
 * the list comes near (SceneListInfiniteLoader calls `more`). The playlist page holds every item
 * of a playlist at once; only the rendered ones load their thumbnails.
 */
export function useIncrementalList(count: Ref<number>, step = 48) {
    const limit = ref(step);
    const hasMore = computed(() => limit.value < count.value);
    const more = () => {
        if (hasMore.value) limit.value = Math.min(count.value, limit.value + step);
    };
    /** Renders at least the first `n` items (an item to show further down the list). */
    const ensure = (n: number) => {
        if (n > limit.value) limit.value = Math.ceil(n / step) * step;
    };
    return { limit, hasMore, more, ensure };
}
