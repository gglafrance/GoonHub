/**
 * The list of a dialog that searches on the server while the user types: loaded when the dialog
 * opens (with the focus on its search field), emptied when it closes.
 *
 * @param visible - Whether the dialog is open
 * @param fetchItems - Loads the items of a search
 * @param failure - Message of a failed load without one
 * @param onClose - Resets what the dialog holds besides the list
 */
export const useDialogSearchList = <T>(
    visible: () => boolean,
    fetchItems: (query: string | undefined) => Promise<{ data?: T[] | null }>,
    failure: string,
    onClose: () => void,
) => {
    const items = ref<T[]>([]) as Ref<T[]>;
    const searchQuery = ref('');
    const searchInputRef = ref<HTMLInputElement | null>(null);
    const loadingItems = ref(false);
    const initialLoad = ref(true);
    const error = ref<string | null>(null);

    // Show skeleton only on first load; subsequent fetches keep the list visible
    const showSkeleton = computed(() => loadingItems.value && initialLoad.value);

    const load = async () => {
        loadingItems.value = true;
        error.value = null;
        try {
            const res = await fetchItems(searchQuery.value || undefined);
            items.value = res.data || [];
            initialLoad.value = false;
        } catch (err) {
            error.value = err instanceof Error ? err.message : failure;
        } finally {
            loadingItems.value = false;
        }
    };

    let searchTimeout: ReturnType<typeof setTimeout> | null = null;
    watch(searchQuery, () => {
        if (searchTimeout) clearTimeout(searchTimeout);
        searchTimeout = setTimeout(load, 300);
    });

    watch(
        visible,
        (open) => {
            if (open) {
                load();
                nextTick(() => searchInputRef.value?.focus());
            } else {
                searchQuery.value = '';
                error.value = null;
                initialLoad.value = true;
                items.value = [];
                onClose();
            }
        },
        { immediate: true },
    );

    return { items, searchQuery, searchInputRef, loadingItems, showSkeleton, error, load };
};
