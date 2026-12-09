/**
 * Friends activity feed state (docs/ACTIVITY_FEED.md): the unread count of the Feed entry
 * (GET /social/feed/unread, counted again shortly after each feed:new SSE event, back to 0 on
 * feed:seen from any tab or device) and `fresh`, the feed:new events received since the feed
 * page loaded (its "new activities" pill). Started by the header (HeaderLiveSources) for users
 * with feed:view.
 */
export const useFeedStore = defineStore('feed', () => {
    const unread = ref(0);
    const cap = ref(100);
    // feed:new events since the feed page last (re)loaded its first page
    const fresh = ref(0);

    const perms = useMyPermissions();
    const canView = computed(() => perms.has('feed:view'));

    const unsubscribers: Array<() => void> = [];
    let timer: ReturnType<typeof setTimeout> | null = null;
    let seq = 0;

    async function refresh() {
        if (!canView.value) return;
        const mine = ++seq;
        try {
            const res = await useApiFeed().fetchFeedUnread();
            if (mine !== seq) return;
            unread.value = Math.max(0, res.count);
            cap.value = res.cap || cap.value;
        } catch {
            // the badge keeps its value
        }
    }

    // Several activities often arrive together (a burst of likes): count once
    function refreshSoon() {
        if (timer) clearTimeout(timer);
        timer = setTimeout(() => {
            timer = null;
            refresh();
        }, 1500);
    }

    /** Starts listening (idempotent). */
    function start() {
        if (unsubscribers.length > 0) return;
        unsubscribers.push(
            onSSEEvent(FEED_NEW_SSE_EVENT, () => {
                fresh.value++;
                refreshSoon();
            }),
            onSSEEvent(FEED_SEEN_SSE_EVENT, () => {
                seq++;
                unread.value = 0;
            }),
        );
        refresh();
    }

    function stop() {
        while (unsubscribers.length > 0) unsubscribers.pop()?.();
        if (timer) clearTimeout(timer);
        timer = null;
        unread.value = 0;
        fresh.value = 0;
    }

    /** The feed page shows the latest activities: unread back to 0 everywhere. */
    async function markSeen() {
        seq++;
        unread.value = 0;
        try {
            await useApiFeed().markFeedSeen();
        } catch {
            // counted again at the next event
        }
    }

    /** The feed page loaded its first page: the pill starts again from 0. */
    function resetFresh() {
        fresh.value = 0;
    }

    return { unread, cap, fresh, canView, refresh, start, stop, markSeen, resetFresh };
});
