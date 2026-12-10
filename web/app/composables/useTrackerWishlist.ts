import type { TrackerTorrent, TrackerWishlistItem } from '~/types/trackerIndex';

/**
 * Wishlist star of the tracker torrents (docs/TRACKER_INDEX.md, "Wishlist"): the toggles of this
 * session by result key (`overlay`: item id, -1 while adding, null = removed) over the
 * `wishlisted` / `wishlist_id` of the search, so that the drawer and the rows agree without a new
 * search. Optimistic, rolled back on error.
 */
export function useTrackerWishlist() {
    const api = useApiTrackerIndex();
    const overlay = useState<Record<string, number | null>>('tix-wishlist', () => ({}));
    const error = useState<{ key: string; text: string } | null>('tix-wishlist-error', () => null);

    const set = (key: string, id: number | null) => {
        overlay.value = { ...overlay.value, [key]: id };
    };
    /** Back to what the search said (undefined) or to the previous toggle. */
    const restore = (key: string, before: number | null | undefined) => {
        if (before !== undefined) return set(key, before);
        overlay.value = Object.fromEntries(
            Object.entries(overlay.value).filter(([k]) => k !== key),
        );
    };

    const idOf = (t: Pick<TrackerTorrent, 'key' | 'wishlisted' | 'wishlist_id'>) =>
        wishlistIdOf(t, overlay.value);
    const isWished = (t: Pick<TrackerTorrent, 'key' | 'wishlisted' | 'wishlist_id'>) =>
        idOf(t) !== null;
    const isBusy = (key: string) => overlay.value[key] === -1;

    /** Adds a torrent (note kept by an undo); the item, or null on error. */
    async function add(
        t: Pick<TrackerTorrent, 'key' | 'tracker' | 'external_id'>,
        note = '',
    ): Promise<TrackerWishlistItem | null> {
        const before = overlay.value[t.key];
        set(t.key, -1);
        error.value = null;
        try {
            const item = await api.addToWishlist(t.tracker, t.external_id, note);
            set(t.key, item.id);
            return item;
        } catch (e) {
            restore(t.key, before);
            error.value = { key: t.key, text: e instanceof Error ? e.message : 'Failed' };
            return null;
        }
    }

    /** Removes the item of a torrent; false on error (rolled back). */
    async function remove(key: string, id: number): Promise<boolean> {
        const before = overlay.value[key];
        set(key, null);
        error.value = null;
        try {
            await api.removeFromWishlist(id);
            return true;
        } catch (e) {
            restore(key, before);
            error.value = { key, text: e instanceof Error ? e.message : 'Failed' };
            return false;
        }
    }

    async function toggle(t: TrackerTorrent) {
        if (isBusy(t.key)) return;
        const id = idOf(t);
        if (id === null) await add(t);
        else if (id > 0) await remove(t.key, id);
    }

    return { overlay, error, idOf, isWished, isBusy, add, remove, toggle };
}
