/**
 * Number of public Goon2gether lobbies (badge of the Together nav link): loaded once from
 * GET /together/public-count, then kept live by the together:public_count SSE event (sent to
 * users with goon2gether:use). Started by the header (HeaderLiveSources) for those users only.
 */
export const useTogetherLobbiesStore = defineStore('togetherLobbies', () => {
    const publicCount = ref(0);
    // the count was loaded or received (its first value is not a lobby opening or closing)
    const known = ref(false);

    let unsubscribe: (() => void) | null = null;

    function setCount(n: unknown) {
        if (typeof n === 'number' && Number.isFinite(n)) {
            publicCount.value = Math.max(0, Math.floor(n));
            known.value = true;
        }
    }

    async function refresh() {
        try {
            const res = await useApiTogether().getPublicCount();
            setCount(res.count);
        } catch {
            // Goon2gether disabled or offline: the badge keeps its value (0 by default)
        }
    }

    /** Starts listening to the count (idempotent). */
    function start() {
        if (unsubscribe) return;
        unsubscribe = onSSEEvent(TOGETHER_PUBLIC_COUNT_EVENT, (e) => setCount(e.data?.count));
        refresh();
    }

    function stop() {
        unsubscribe?.();
        unsubscribe = null;
        publicCount.value = 0;
        known.value = false;
    }

    return { publicCount, known, refresh, start, stop };
});
