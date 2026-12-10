import type {
    TrackerAccountInput,
    TrackerAccountView,
    TrackerCrawlAction,
    TrackerCrawlResult,
    TrackerExclusionInput,
    TrackerExclusionResult,
    TrackerExclusionView,
    TrackerFacets,
    TrackerFile,
    TrackerProxyInput,
    TrackerProxyTestResult,
    TrackerProxyView,
    TrackerSavedSearch,
    TrackerSavedSearchInput,
    TrackerSearchParams,
    TrackerSearchResponse,
    TrackerTestResult,
    TrackerTorrentDetail,
    TrackerWishlistItem,
} from '~/types/trackerIndex';
import type { TorrentInspectItem } from '~/types/torrents';

/**
 * Tracker index (docs/TRACKER_INDEX.md): search of the linked tracker accounts
 * (torrents:indexer; Add also needs torrents:add) and their settings
 * (torrents:indexer_manage). Errors carry `status` and `body.code` (TRACKER_SIGNED_OUT,
 * TRACKER_UNREACHABLE, TRACKER_UNEXPECTED, TRACKER_BAD_CREDENTIALS, TRACKER_RATE_LIMITED, 409
 * download quota).
 */
export const useApiTrackerIndex = () => {
    const { fetchOptions, getAuthHeaders, handleResponse } = useApiCore();

    const get = async <T>(path: string): Promise<T> => {
        const response = await fetch(path, { headers: getAuthHeaders(), ...fetchOptions() });
        return handleResponse(response);
    };

    const send = async <T>(method: string, path: string, body?: unknown): Promise<T> => {
        const response = await fetch(path, {
            method,
            headers: getAuthHeaders(),
            body: body === undefined ? undefined : JSON.stringify(body),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const base = '/api/v1/torrents/indexer';
    const admin = '/api/v1/admin/torrents/indexer';
    const torrentPath = (tracker: string, eid: string) =>
        `${base}/torrents/${encodeURIComponent(tracker)}/${encodeURIComponent(eid)}`;

    return {
        search: (params: TrackerSearchParams) =>
            get<TrackerSearchResponse>(`${base}/search?${trackerSearchQueryString(params)}`),
        facets: () => get<TrackerFacets>(`${base}/facets`),
        status: () => get<{ accounts: TrackerAccountView[] }>(`${base}/status`),
        details: (tracker: string, eid: string, refresh = false) =>
            get<TrackerTorrentDetail>(
                `${torrentPath(tracker, eid)}${refresh ? '?refresh=true' : ''}`,
            ),
        files: (tracker: string, eid: string) =>
            get<{ files: TrackerFile[] | null }>(`${torrentPath(tracker, eid)}/files`),
        /** Downloads the .torrent (counted by the tracker) -> the Add dialog items. */
        inspect: (tracker: string, eid: string) =>
            send<{ items: TorrentInspectItem[] }>('POST', `${torrentPath(tracker, eid)}/inspect`),

        /** Saved searches of the user (personal; 409 duplicate name, 100 at most). */
        savedSearches: () =>
            get<{ searches: TrackerSavedSearch[] | null }>(`${base}/saved-searches`),
        createSavedSearch: (body: TrackerSavedSearchInput) =>
            send<TrackerSavedSearch>('POST', `${base}/saved-searches`, body),
        updateSavedSearch: (id: number, body: TrackerSavedSearchInput) =>
            send<TrackerSavedSearch>('PUT', `${base}/saved-searches/${id}`, body),
        deleteSavedSearch: (id: number) =>
            send<{ ok: boolean }>('DELETE', `${base}/saved-searches/${id}`),

        /** Wishlist of the user (personal). POST of an item already there returns it. */
        wishlist: () => get<{ items: TrackerWishlistItem[] | null }>(`${base}/wishlist`),
        addToWishlist: (tracker: string, externalId: string, note = '') =>
            send<TrackerWishlistItem>('POST', `${base}/wishlist`, {
                tracker,
                external_id: externalId,
                note,
            }),
        updateWishlistNote: (id: number, note: string) =>
            send<{ ok: boolean }>('PATCH', `${base}/wishlist/${id}`, { note }),
        removeFromWishlist: (id: number) =>
            send<{ ok: boolean }>('DELETE', `${base}/wishlist/${id}`),

        accounts: () => get<{ accounts: TrackerAccountView[] }>(`${admin}/accounts`),
        saveAccount: (tracker: string, body: TrackerAccountInput) =>
            send<TrackerAccountView>(
                'PUT',
                `${admin}/accounts/${encodeURIComponent(tracker)}`,
                body,
            ),
        testAccount: (tracker: string, body: TrackerAccountInput) =>
            send<TrackerTestResult>(
                'POST',
                `${admin}/accounts/${encodeURIComponent(tracker)}/test`,
                body,
            ),
        crawl: (tracker: string, action: TrackerCrawlAction, confirm = false) =>
            send<TrackerCrawlResult>(
                'POST',
                `${admin}/accounts/${encodeURIComponent(tracker)}/crawl`,
                { action, confirm },
            ),

        proxies: () => get<{ proxies: TrackerProxyView[] }>(`${admin}/proxies`),
        createProxy: (body: TrackerProxyInput) =>
            send<TrackerProxyView>('POST', `${admin}/proxies`, body),
        updateProxy: (id: number, body: TrackerProxyInput) =>
            send<TrackerProxyView>('PUT', `${admin}/proxies/${id}`, body),
        deleteProxy: (id: number) => send<{ ok: boolean }>('DELETE', `${admin}/proxies/${id}`),
        /** Tests a stored proxy (id, the body overriding it when it has a host) or a new one. */
        testProxy: (body: Partial<TrackerProxyInput> & { id?: number }) =>
            send<TrackerProxyTestResult>('POST', `${admin}/proxies/test`, body),

        exclusions: () => get<{ exclusions: TrackerExclusionView[] }>(`${admin}/exclusions`),
        addExclusion: (body: TrackerExclusionInput) =>
            send<TrackerExclusionResult>('POST', `${admin}/exclusions`, body),
        deleteExclusion: (id: number) =>
            send<{ ok: boolean; revived: number }>('DELETE', `${admin}/exclusions/${id}`),
    };
};
