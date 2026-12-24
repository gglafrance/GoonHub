import type { EntityKind } from '~/types/entity';

/**
 * The list of the actors or of the studios: name search, sort and page, kept in the URL.
 *
 * @param fetchPage - Loads a page (the actors add their gender filter)
 */
export const useEntityIndex = <T>(
    kind: EntityKind,
    fetchPage: (
        page: number,
        limit: number,
        query: string,
        sort: string,
    ) => Promise<{ data: T[]; total: number }>,
) => {
    const settingsStore = useSettingsStore();

    const items = ref<T[]>([]) as Ref<T[]>;
    const total = ref(0);
    const currentPage = useUrlPagination();
    const { limit, showSelector, maxLimit, updatePageSize } = usePageSize();
    // Name search, kept in the URL (`q`) once typed (debounced), like the page and the sort
    const urlSearch = useUrlString('q');
    const searchQuery = ref(urlSearch.value);
    const sortOrder = useUrlSort(settingsStore.sortPreferences?.[`${kind}s` as const] || 'name_asc');
    const isLoading = ref(false);
    const error = ref<string | null>(null);

    let searchTimeout: ReturnType<typeof setTimeout> | null = null;

    let lastRequest = 0;
    const load = async (page: number) => {
        const request = ++lastRequest;
        isLoading.value = true;
        error.value = null;
        try {
            const response = await fetchPage(
                page,
                limit.value,
                searchQuery.value,
                sortOrder.value,
            );
            // A newer load replaced this one
            if (request !== lastRequest) return;
            items.value = response.data;
            total.value = response.total;
        } catch (err) {
            if (request !== lastRequest) return;
            error.value = err instanceof Error ? err.message : `Failed to load ${kind}s`;
        } finally {
            if (request === lastRequest) isLoading.value = false;
        }
    };

    /** The page watcher loads the first page when it is not the current one. */
    const reloadFromFirstPage = () => {
        if (currentPage.value === 1) load(1);
        else currentPage.value = 1;
    };

    onMounted(() => load(currentPage.value));

    watch(currentPage, (page) => load(page));

    watch(searchQuery, () => {
        if (searchTimeout) clearTimeout(searchTimeout);
        searchTimeout = setTimeout(() => {
            urlSearch.value = searchQuery.value;
            reloadFromFirstPage();
        }, 300);
    });

    // Browser back/forward, links to this page
    watch(urlSearch, (value) => {
        if (value !== searchQuery.value) searchQuery.value = value;
    });

    watch(sortOrder, reloadFromFirstPage);

    const setPageSize = (size: number) => {
        updatePageSize(size);
        reloadFromFirstPage();
    };

    return {
        items,
        total,
        currentPage,
        limit,
        showSelector,
        maxLimit,
        setPageSize,
        searchQuery,
        sortOrder,
        isLoading,
        error,
        reloadFromFirstPage,
    };
};
