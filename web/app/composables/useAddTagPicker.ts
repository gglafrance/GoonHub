import type { Tag } from '~/types/tag';

/**
 * "Add tag" button that opens the tag picker: every tag is loaded at the first opening, those
 * already there (`current`) are not offered. A failure goes to `error`, the picker opens anyway.
 */
export const useAddTagPicker = (current: Ref<{ id: number }[]>, error: Ref<string | null>) => {
    const { fetchTags } = useApiTags();

    const allTags = ref<Tag[]>([]);
    const allTagsLoaded = ref(false);
    const loadingAllTags = ref(false);
    const showTagPicker = ref(false);

    const availableTags = computed(() =>
        allTags.value.filter((t) => !current.value.some((c) => c.id === t.id)),
    );

    const loadAllTags = async () => {
        if (allTagsLoaded.value || loadingAllTags.value) return;
        loadingAllTags.value = true;

        try {
            const res = await fetchTags();
            allTags.value = res.data || [];
            allTagsLoaded.value = true;
        } catch (err: unknown) {
            error.value = err instanceof Error ? err.message : 'Failed to load tags';
        } finally {
            loadingAllTags.value = false;
        }
    };

    const onAddTagClick = async () => {
        if (showTagPicker.value) {
            showTagPicker.value = false;
            return;
        }
        await loadAllTags();
        showTagPicker.value = true;
    };

    return { availableTags, loadingAllTags, showTagPicker, onAddTagClick };
};
