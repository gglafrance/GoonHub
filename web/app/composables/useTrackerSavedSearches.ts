import type { TrackerSavedSearch, TrackerSavedSearchInput } from '~/types/trackerIndex';

let inflight: Promise<void> | null = null;

/**
 * Saved searches of Torrents > Search (personal, server side): the URL query of the page under
 * a name, one of them the default applied when the page opens without a query. Shared list.
 */
export function useTrackerSavedSearches() {
    const api = useApiTrackerIndex();
    const searches = useState<TrackerSavedSearch[]>('tix-saved-searches', () => []);
    const loaded = useState<boolean>('tix-saved-loaded', () => false);

    const sorted = computed(() => [...searches.value].sort((a, b) => a.name.localeCompare(b.name)));
    const defaultSearch = computed(() => searches.value.find((s) => s.is_default));

    async function load() {
        searches.value = (await api.savedSearches()).searches ?? [];
        loaded.value = true;
    }

    /** Loads the list once (shared by the page and the Saved control). */
    function ensureLoaded(): Promise<void> {
        if (loaded.value) return Promise.resolve();
        inflight ??= load().finally(() => (inflight = null));
        return inflight;
    }

    /** Creates (no id) or updates a saved search, then reloads the list (the server clears
     * the other defaults). */
    async function save(input: TrackerSavedSearchInput, id?: number): Promise<TrackerSavedSearch> {
        const out = id
            ? await api.updateSavedSearch(id, input)
            : await api.createSavedSearch(input);
        await load();
        return out;
    }

    async function remove(id: number) {
        await api.deleteSavedSearch(id);
        searches.value = searches.value.filter((s) => s.id !== id);
    }

    /** The saved search with this name (not case sensitive). */
    const byName = (name: string) =>
        searches.value.find((s) => s.name.trim().toLowerCase() === name.trim().toLowerCase());

    return { searches, sorted, loaded, defaultSearch, load, ensureLoaded, save, remove, byName };
}
