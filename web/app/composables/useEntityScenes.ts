import type { EntityKind } from '~/types/entity';
import type { Scene, SceneListResponse } from '~/types/scene';
import type { LoadedPages, PageLoadPlan } from '~/utils/infinitePages';

const SORT_OPTIONS = [
    { value: '', label: 'Newest' },
    { value: 'random', label: 'Random' },
    { value: 'created_at_asc', label: 'Oldest' },
    { value: 'title_asc', label: 'Title A-Z' },
    { value: 'title_desc', label: 'Title Z-A' },
    { value: 'duration_asc', label: 'Shortest' },
    { value: 'duration_desc', label: 'Longest' },
    { value: 'size_desc', label: 'Largest' },
    { value: 'size_asc', label: 'Smallest' },
    { value: 'view_count_desc', label: 'Most Viewed' },
    { value: 'view_count_asc', label: 'Least Viewed' },
    { value: 'jizz_count_desc', label: 'Most O' },
    { value: 'jizz_count_asc', label: 'Least O' },
    { value: 'last_jizz_desc', label: 'Last O' },
    { value: 'last_jizz_asc', label: 'Oldest O' },
];

/**
 * The scenes of an actor or studio page: search, sort, pages or infinite scroll (all in the
 * URL) and selection. Shown by EntityScenesPanel; the state stays here when the panel is hidden.
 */
export const useEntityScenes = (
    kind: EntityKind,
    entity: Readonly<Ref<{ name: string } | null>>,
    uuid: Readonly<Ref<string>>,
) => {
    const api = useEntityApi(kind);
    const settingsStore = useSettingsStore();
    const perms = useMyPermissions();

    const scenes = ref<Scene[]>([]);
    const total = ref(0);
    const ratings = ref<Record<string, number>>({});
    // The user's likes, jizz counts and watched scenes, for the card badges
    const sidecars = ref(emptyCardSidecars());
    const page = useUrlPagination();
    const limit = computed(() => settingsStore.videosPerPage);
    const isLoading = ref(false);

    // Grid or table (table columns may need fields the loaded scenes lack)
    const { isTable } = useSceneListView(kind, () => load(page.value));

    // Scene selection
    const selectMode = ref(false);
    const selection = useSceneSelection(scenes);
    const { hasSelection, selectionCount, isSelectingAll, clearSelection } = selection;

    const allSelected = computed(() => total.value > 0 && selectionCount.value === total.value);

    /** Every scene of the list, with its search. */
    const selectAllScenes = async () => {
        if (!entity.value) return;
        isSelectingAll.value = true;
        try {
            selection.selectAll(
                await api.fetchAllSceneIDs(
                    uuid.value,
                    entity.value.name,
                    urlQuery.value || undefined,
                ),
            );
        } finally {
            isSelectingAll.value = false;
        }
    };

    // Clear selection when select mode toggled off
    watch(selectMode, (on) => {
        if (!on) clearSelection();
    });
    // A card's hover checkbox turns select mode on, Escape clears the selection
    useCardSelectMode(selectMode, hasSelection, clearSelection);

    const onBulkComplete = () => {
        clearSelection();
        selectMode.value = false;
        load(page.value);
    };

    // Scene search/sort state, kept in the URL (`q`, `sort`, `seed`, `page`) so that Back from a
    // scene, a reload or a shared link show the same scenes in the same order
    // A saved default or a link may hold a size sort the user cannot use (files:view_size): the
    // page default then (the API answers 403 otherwise and the scenes never load)
    const defaultSort = sanitizeSceneSort(
        settingsStore.sortPreferences?.[`${kind}_scenes` as const],
        hasMyPermission,
    );
    const sort = useUrlSort(defaultSort);
    if (!sceneSortAllowed(sort.value, hasMyPermission)) sort.value = defaultSort;
    const { seed, reshuffle: drawNewSeed } = useUrlSeed(sort);
    const urlQuery = useUrlString('q');
    const query = ref(urlQuery.value);
    let searchDebounceTimer: ReturnType<typeof setTimeout> | null = null;

    // Size sorts need files:view_size
    const sortOptions = computed(() => allowedSortOptions(SORT_OPTIONS, perms.has));

    // Table header sort: the newest-first sort is the empty sort of this page
    const onTableSort = (value: string) => {
        sort.value = value === 'created_at_desc' ? '' : value;
    };

    // The page watcher loads the first page when it is not the current one
    const reloadFromFirstPage = () => {
        if (page.value === 1) load(1);
        else page.value = 1;
    };

    const reshuffle = () => {
        drawNewSeed();
        reloadFromFirstPage();
    };

    // Infinite scroll (user setting): pages in the list and the filters they were loaded with
    const loadedPages = ref<LoadedPages>({ first: 0, last: 0 });
    const isLoadingMore = ref(false);
    let lastRequest = 0;

    const runPlan = async (plan: PageLoadPlan) => {
        if (!entity.value) return;
        const request = ++lastRequest;
        const partial = plan.mode !== 'replace';
        try {
            if (partial) isLoadingMore.value = true;
            else isLoading.value = true;
            const name = entity.value.name;
            const responses: SceneListResponse[] = await Promise.all(
                plan.pages.map((p) =>
                    api.fetchScenes(
                        uuid.value,
                        p,
                        limit.value,
                        query.value || undefined,
                        sort.value || undefined,
                        name,
                        sort.value === 'random' ? seed.value : undefined,
                        settingsStore.listFieldsParam,
                    ),
                ),
            );
            // A newer load replaced this one
            if (request !== lastRequest) return;
            scenes.value = mergePageItems(
                scenes.value,
                responses.flatMap((r) => r.data as Scene[]),
                plan.mode,
            );
            total.value = responses[responses.length - 1]?.total ?? 0;
            ratings.value = Object.assign(
                partial ? { ...ratings.value } : {},
                ...responses.map((r) => r.ratings ?? {}),
            );
            sidecars.value = mergeCardSidecars(sidecars.value, responses, partial);
            loadedPages.value = commitPageLoad(loadedPages.value, plan);
        } catch {
            // Ignore scene loading errors
        } finally {
            if (request === lastRequest) {
                isLoading.value = false;
                isLoadingMore.value = false;
            }
        }
    };

    const loadContext = () =>
        JSON.stringify([uuid.value, query.value, sort.value, seed.value, limit.value]);

    /** Loads a page (appended to the list when it is the next one with infinite scroll). */
    const load = (p: number) =>
        runPlan(planPageLoad(loadedPages.value, p, settingsStore.infiniteScroll, loadContext()));

    const { keepPositionWhile } = useInfiniteScrollPosition();
    const hasMore = computed(() => loadedPages.value.last * limit.value < total.value);
    // The page watcher loads it: the URL keeps the last loaded page
    const loadMore = () => {
        if (isLoading.value || isLoadingMore.value) return;
        page.value = loadedPages.value.last + 1;
    };
    const loadPrevious = () =>
        keepPositionWhile(async () => {
            const plan = planPreviousPage(loadedPages.value);
            if (plan) await runPlan(plan);
        });
    watch(
        () => settingsStore.infiniteScroll,
        () => load(page.value),
    );

    const onSearchInput = () => {
        if (searchDebounceTimer) clearTimeout(searchDebounceTimer);
        searchDebounceTimer = setTimeout(() => {
            clearSelection();
            urlQuery.value = query.value;
            reloadFromFirstPage();
        }, 300);
    };

    // Browser back/forward, links to this page
    watch(urlQuery, (value) => {
        if (value !== query.value) {
            query.value = value;
            onSearchInput();
        }
    });

    watch(sort, () => {
        clearSelection();
        reloadFromFirstPage();
    });

    watch(page, (newPage) => {
        load(newPage);
    });

    return {
        kind,
        scenes,
        total,
        ratings,
        sidecars,
        page,
        limit,
        isLoading,
        isTable,
        sort,
        sortOptions,
        onTableSort,
        reshuffle,
        query,
        onSearchInput,
        load,
        loadedPages,
        isLoadingMore,
        hasMore,
        loadMore,
        loadPrevious,
        selectMode,
        selection,
        allSelected,
        selectAllScenes,
        onBulkComplete,
    };
};
