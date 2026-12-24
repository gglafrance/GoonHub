const PAGE_SIZE = 25;

/** The pages of scenes of a health panel (library checks, corrupt files). */
export const useHealthSceneList = <T>(
    fetchPage: (
        page: number,
        limit: number,
    ) => Promise<{ data: T[]; pagination: { total_items: number; total_pages: number } }>,
) => {
    const rows = ref<T[]>([]) as Ref<T[]>;
    const page = ref(1);
    const total = ref(0);
    const totalPages = ref(0);
    const loading = ref(false);
    const error = ref('');

    let lastRequest = 0;
    const load = async () => {
        const request = ++lastRequest;
        loading.value = true;
        error.value = '';
        try {
            const data = await fetchPage(page.value, PAGE_SIZE);
            // A newer load replaced this one
            if (request !== lastRequest) return;
            rows.value = data.data;
            total.value = data.pagination.total_items;
            totalPages.value = data.pagination.total_pages;
            // A refresh can shrink the list below the current page
            if (page.value > 1 && page.value > totalPages.value) {
                page.value = Math.max(1, totalPages.value);
                await load();
            }
        } catch (e: unknown) {
            if (request !== lastRequest) return;
            error.value = e instanceof Error ? e.message : 'Failed to load scenes';
        } finally {
            if (request === lastRequest) loading.value = false;
        }
    };

    const goTo = (p: number) => {
        page.value = p;
        return load();
    };

    return { rows, page, total, totalPages, loading, error, load, goTo };
};
