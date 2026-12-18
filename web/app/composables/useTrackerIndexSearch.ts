import type {
    TrackerLiveSection,
    TrackerSearchParams,
    TrackerSearchResponse,
    TrackerSearchState,
} from '~/types/trackerIndex';

/**
 * State of Torrents > Search (docs/TRACKER_INDEX.md): the search lives in the URL query (Back
 * and Forward restore it), every change of the query runs the search. A page change only asks
 * the index again (the live sections stay); "Load more" of a live section asks that tracker
 * only, with its `next` cursor. `beforeFirst` runs before the first search (e.g. applies the
 * default saved search): when it returns true it changed the URL, which runs the search.
 */
export function useTrackerIndexSearch(opts: { beforeFirst?: () => Promise<boolean> } = {}) {
    const route = useRoute();
    const router = useRouter();
    const api = useApiTrackerIndex();

    const state = computed(() => trackerStateFromQuery(route.query));
    const result = ref<TrackerSearchResponse | null>(null);
    const live = ref<TrackerLiveSection[]>([]);
    const loading = ref(false);
    const error = ref('');
    const loadingMore = ref<Record<string, boolean>>({});

    let seq = 0;
    let lastKey = '';

    /** Changes the search; any change but the page goes back to page 1. */
    function update(patch: Partial<TrackerSearchState>, opts: { replace?: boolean } = {}) {
        const next: TrackerSearchState = { ...state.value, ...patch };
        if (!('page' in patch)) next.page = 1;
        const query = trackerStateToQuery(next);
        if (opts.replace) router.replace({ query });
        else router.push({ query });
    }

    async function run() {
        const s = state.value;
        const key = JSON.stringify({ ...s, page: 1 });
        const pageOnly = result.value !== null && key === lastKey;
        lastKey = key;
        let params: TrackerSearchParams = { ...s, perPage: TRACKER_PER_PAGE };
        if (pageOnly && result.value) {
            const indexed = result.value.accounts
                .filter((a) => a.mode === 'index')
                .map((a) => a.tracker);
            if (indexed.length === 0) return;
            params = { ...params, trackers: indexed };
        }
        const id = ++seq;
        loading.value = true;
        error.value = '';
        try {
            const res = await api.search(params);
            if (id !== seq) return;
            if (pageOnly && result.value) {
                result.value = { ...result.value, index: res.index };
            } else {
                result.value = res;
                live.value = res.live ?? [];
            }
        } catch (e) {
            if (id === seq) error.value = trackerApiErrorText(e, 'The search failed');
        } finally {
            if (id === seq) loading.value = false;
        }
    }

    /** Replaces the whole search (a saved search), page 1. */
    function applyQuery(query: Record<string, string>) {
        router.push({ query });
    }

    async function loadMore(tracker: string) {
        const sec = live.value.find((l) => l.tracker === tracker);
        if (!sec?.next || loadingMore.value[tracker]) return;
        loadingMore.value = { ...loadingMore.value, [tracker]: true };
        let next: TrackerLiveSection;
        try {
            const res = await api.search({
                ...state.value,
                trackers: [tracker],
                page: 1,
                perPage: TRACKER_PER_PAGE,
                cursor: { [tracker]: sec.next },
            });
            const got = res.live?.find((l) => l.tracker === tracker);
            next = got
                ? {
                      ...got,
                      items: [...(sec.items ?? []), ...(got.items ?? [])],
                      filtered: sec.filtered + got.filtered,
                  }
                : { ...sec, next: undefined };
        } catch (e) {
            next = { ...sec, error: trackerApiErrorText(e, 'Failed to load more'), code: '' };
        }
        live.value = live.value.map((l) => (l.tracker === tracker ? next : l));
        loadingMore.value = { ...loadingMore.value, [tracker]: false };
    }

    // the page's own route only (not the next page while leaving)
    const path = route.path;
    watch(
        () => route.query,
        () => {
            if (route.path === path) run();
        },
    );
    onMounted(async () => {
        const changed = opts.beforeFirst ? await opts.beforeFirst().catch(() => false) : false;
        if (!changed) run();
    });

    return {
        state,
        result,
        live,
        loading,
        error,
        loadingMore,
        update,
        applyQuery,
        loadMore,
        reload: run,
    };
}
