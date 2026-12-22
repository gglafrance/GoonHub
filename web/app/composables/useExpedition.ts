import type { LibraryMapGrouping } from '~/types/libraryMap';

/**
 * Expeditions into the dark part of the library (docs/LIBRARY_MAP.md): draws the scenes, keeps
 * the expedition in this browser (one at a time) and plays it on the watch page, which ends on
 * the page of what it uncovered.
 */
export const useExpedition = () => {
    const authStore = useAuthStore();
    const router = useRouter();

    const userId = () => authStore.user?.id ?? 0;

    const load = (): StoredExpedition | null => {
        try {
            return parseExpedition(localStorage.getItem(EXPEDITION_STORAGE_KEY), userId());
        } catch {
            return null;
        }
    };

    const play = (expedition: StoredExpedition, index = 0) => {
        const item = expedition.items[index];
        if (!item) return;
        return router.push({ path: `/watch/${item.sceneId}`, query: expeditionItemQuery(index) });
    };

    /**
     * Draws and starts an expedition in a place of the map, or (pick) in one of the dark zones
     * of that place. Throws when nothing is left to explore there.
     */
    const start = async (options: {
        path: readonly string[];
        place: string;
        pick?: LibraryMapGrouping | '';
        count: number;
    }) => {
        const pick = options.pick ?? '';
        const draw = await useApiLibraryMap().drawExpedition(options.path, options.count, pick);
        if (!draw.scenes.length) throw new Error('Nothing left to explore here');
        // The zone picked at random was dark: it is named now that it is about to be explored
        const place = [draw.zone?.name, options.place].filter(Boolean).join(', ');
        const expedition: StoredExpedition = {
            userId: userId(),
            place,
            path: [...options.path],
            pick,
            items: expeditionItems(draw.scenes),
        };
        try {
            localStorage.setItem(EXPEDITION_STORAGE_KEY, JSON.stringify(expedition));
        } catch {
            throw new Error('The expedition could not be saved in this browser');
        }
        await play(expedition);
    };

    return { load, play, start };
};
