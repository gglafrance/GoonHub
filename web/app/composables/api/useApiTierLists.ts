import type { ItemPool } from '~/types/duels';
import type {
    TierComparison,
    TierList,
    TierListCreateBody,
    TierListsPage,
    TierListsQuery,
    TierListUpdateBody,
    TierPlacements,
    TierRefresh,
} from '~/types/tierLists';

/**
 * Tier lists (docs/TIER_LISTS.md): tier_lists:view to read, tier_lists:create to change one's
 * own lists.
 */
export const useApiTierLists = () => {
    const { fetchOptions, getAuthHeaders, handleResponse } = useApiCore();

    const send = async (method: string, path: string, body?: unknown) =>
        handleResponse(
            await fetch(`/api/v1/tier-lists${path}`, {
                method,
                headers: getAuthHeaders(),
                ...fetchOptions(),
                ...(body === undefined ? {} : { body: JSON.stringify(body) }),
            }),
        );
    const list = (uuid: string, rest = '') => `/${encodeURIComponent(uuid)}${rest}`;

    const fetchTierLists = (query: TierListsQuery = {}): Promise<TierListsPage> => {
        const params = new URLSearchParams();
        for (const [key, value] of Object.entries(query)) {
            if (value) params.set(key, String(value));
        }
        const qs = params.toString();
        return send('GET', qs ? `?${qs}` : '');
    };

    const fetchTierList = (uuid: string): Promise<TierList> => send('GET', list(uuid));

    const createTierList = (body: TierListCreateBody): Promise<TierList> => send('POST', '', body);

    /** Saves the fields given; 409 when the list changed since expected_version. */
    const updateTierList = (uuid: string, body: TierListUpdateBody): Promise<TierList> =>
        send('PUT', list(uuid), body);

    const deleteTierList = async (uuid: string): Promise<void> => {
        await send('DELETE', list(uuid));
    };

    const addTierItems = (
        uuid: string,
        what: { item_ids: number[] } | { pool: ItemPool },
    ): Promise<TierPlacements> => send('POST', list(uuid, '/items'), what);

    const removeTierItems = (uuid: string, ids: number[]): Promise<TierPlacements> =>
        send('POST', list(uuid, '/items/remove'), { item_ids: ids });

    /** Puts items in a tier ('': the tray) before another one (0: at the end). */
    const moveTierItems = (
        uuid: string,
        ids: number[],
        tier: string,
        beforeId: number,
    ): Promise<TierPlacements> =>
        send('POST', list(uuid, '/items/move'), { item_ids: ids, tier, before_id: beforeId });

    /** Lets the refresh place items again (no ids: all of them). */
    const unpinTierItems = (uuid: string, ids: number[] = []): Promise<TierPlacements> =>
        send('POST', list(uuid, '/items/unpin'), { item_ids: ids });

    const previewTierRefresh = (uuid: string): Promise<TierRefresh> =>
        send('GET', list(uuid, '/refresh'));

    /** Applies a previewed refresh; 409 when it would change something else by now. */
    const applyTierRefresh = (uuid: string, hash: string): Promise<TierRefresh> =>
        send('POST', list(uuid, '/refresh'), { hash });

    const duplicateTierList = (uuid: string, name = ''): Promise<TierList> =>
        send('POST', list(uuid, '/duplicate'), { name });

    const compareTierLists = (uuid: string, other: string): Promise<TierComparison> =>
        send('GET', list(uuid, `/compare/${encodeURIComponent(other)}`));

    const playlistFromTiers = (
        uuid: string,
        tiers: string[],
        name: string,
    ): Promise<{ uuid: string; name: string }> =>
        send('POST', list(uuid, '/playlist'), { tiers, name });

    /** Moderation (tier_lists:moderate): makes somebody's list private. */
    const unpublishTierList = async (uuid: string): Promise<void> => {
        await send('POST', list(uuid, '/unpublish'), {});
    };

    return {
        fetchTierLists,
        fetchTierList,
        createTierList,
        updateTierList,
        deleteTierList,
        addTierItems,
        removeTierItems,
        moveTierItems,
        unpinTierItems,
        previewTierRefresh,
        applyTierRefresh,
        duplicateTierList,
        compareTierLists,
        playlistFromTiers,
        unpublishTierList,
    };
};
