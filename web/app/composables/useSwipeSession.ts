import type { SwipeMatch, SwipeProgressEvent, SwipeSession } from '~/types/swipe';

/**
 * A session page (docs/SWIPE_MATCH.md): the session, its matches, and the live changes (progress
 * of the others, people coming and going, end, room). `gone` once the user is no longer in it.
 */
export function useSwipeSession(id: string) {
    const api = useApiSwipe();
    const jobStatus = useJobStatusStore();

    const session = ref<SwipeSession | null>(null);
    const matches = ref<SwipeMatch[]>([]);
    const loading = ref(true);
    const error = ref('');
    const gone = ref('');
    const busy = ref(false);

    let unsubs: (() => void)[] = [];
    let seq = 0;
    let matchSeq = 0;

    async function load() {
        const mine = ++seq;
        try {
            const s = await api.fetchSession(id);
            if (mine !== seq) return;
            session.value = s;
            error.value = '';
        } catch (e: unknown) {
            if (mine !== seq) return;
            if ((e as { status?: number }).status === 404)
                gone.value = 'This session does not exist anymore, or you are not in it.';
            else error.value = e instanceof Error ? e.message : 'Failed to load the session';
        } finally {
            if (mine === seq) loading.value = false;
        }
    }

    async function loadMatches() {
        if (!session.value?.joined) return;
        const mine = ++matchSeq;
        try {
            const list = await api.fetchMatches(id);
            if (mine === matchSeq) matches.value = list;
        } catch {
            // the list stays as it was: loaded again with the next match
        }
    }

    async function refresh() {
        await load();
        await loadMatches();
    }

    /** Runs a change of the session and shows its answer; false (with `error`) when refused. */
    async function run(action: () => Promise<SwipeSession | null>): Promise<boolean> {
        if (busy.value) return false;
        busy.value = true;
        error.value = '';
        try {
            const s = await action();
            seq++;
            if (s) session.value = s;
            return true;
        } catch (e: unknown) {
            error.value = e instanceof Error ? e.message : 'Something went wrong';
            return false;
        } finally {
            busy.value = false;
        }
    }

    function onProgress(data: SwipeProgressEvent) {
        const s = session.value;
        if (!s) return;
        s.cards = data.total;
        const p = s.participants.find((x) => x.id === data.user_id);
        if (p) p.voted = data.voted;
    }

    const isMine = (data: Record<string, unknown> | undefined) => data?.session_id === id;

    onMounted(() => {
        unsubs = [
            onSSEEvent('swipe:progress', (e) => {
                if (isMine(e.data)) onProgress(e.data as unknown as SwipeProgressEvent);
            }),
            onSSEEvent('swipe:match', (e) => {
                if (isMine(e.data)) void loadMatches();
            }),
            onSSEEvent('swipe:session', (e) => {
                if (!isMine(e.data)) return;
                if (e.data?.what === 'deleted') gone.value = 'This session was deleted.';
                else void refresh();
            }),
            onSSEEvent('swipe:removed', (e) => {
                if (isMine(e.data)) gone.value = 'You are no longer in this session.';
            }),
        ];
        void refresh();
    });
    onBeforeUnmount(() => {
        for (const u of unsubs) u();
    });
    watch(() => jobStatus.lastReconnectedAt, refresh);

    return { session, matches, loading, error, gone, busy, load, loadMatches, refresh, run };
}
