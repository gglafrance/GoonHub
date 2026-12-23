import type {
    LibraryMapComparison,
    LibraryMapExpedition,
    LibraryMapGrouping,
    LibraryMapLevel,
    LibraryMapPerson,
    LibraryMapScene,
    LibraryMapSceneFilter,
    LibraryMapScenePage,
    LibraryMapSettings,
    LibraryMapStatus,
    LibraryMapSummary,
} from '~/types/libraryMap';

export interface LibraryMapLevelQuery {
    by: LibraryMapGrouping;
    path: readonly string[];
    size: 'scenes' | 'duration';
    limit: number;
    offset: number;
}

/**
 * Library map (docs/LIBRARY_MAP.md).
 */
export const useApiLibraryMap = () => {
    const { fetchOptions, getAuthHeaders, handleResponse } = useApiCore();

    const request = async <T>(path: string, init: RequestInit = {}): Promise<T> => {
        const response = await fetch(`/api/v1${path}`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
            ...init,
        });
        return handleResponse(response);
    };

    const params = (path: readonly string[], values: Record<string, string | number> = {}) => {
        const q = new URLSearchParams();
        for (const [key, value] of Object.entries(values)) if (value) q.set(key, String(value));
        for (const ref of path) q.append('in', ref);
        const qs = q.toString();
        return qs ? `?${qs}` : '';
    };

    const levelParams = (q: LibraryMapLevelQuery, more: Record<string, number> = {}) =>
        params(q.path, { by: q.by, size: q.size, limit: q.limit, offset: q.offset, ...more });

    const fetchStatus = () => request<LibraryMapStatus>('/library-map/status', LOW_PRIORITY);

    const fetchLevel = (q: LibraryMapLevelQuery) =>
        request<LibraryMapLevel>(`/library-map${levelParams(q)}`);

    const fetchScenes = (
        path: readonly string[],
        show: LibraryMapSceneFilter,
        page: number,
        limit: number,
    ) => request<LibraryMapScenePage>(`/library-map/scenes${params(path, { show, page, limit })}`);

    const fetchDiscoveries = (limit: number) =>
        request<{ scenes: LibraryMapScene[] }>(`/library-map/discoveries${params([], { limit })}`);

    /** Draws scenes never watched in a place, or (pick) in one of its dark zones. */
    const drawExpedition = (
        path: readonly string[],
        count: number,
        pick: LibraryMapGrouping | '' = '',
    ) => request<LibraryMapExpedition>(`/library-map/expedition${params(path, { count, pick })}`);

    const fetchSummary = (sceneIds: readonly number[]) =>
        request<LibraryMapSummary>(`/library-map/expedition/summary?ids=${sceneIds.join(',')}`);

    const fetchPeople = () => request<{ people: LibraryMapPerson[] }>('/library-map/people');

    const fetchComparison = (userId: number, q: LibraryMapLevelQuery) =>
        request<LibraryMapComparison>(`/library-map/compare${levelParams(q, { user_id: userId })}`);

    /** Opens a private room filled with scenes neither user watched. */
    const exploreTogether = (userId: number, path: readonly string[], count: number) =>
        request<{ lobby: { id: string; name: string } }>('/library-map/together', {
            method: 'POST',
            body: JSON.stringify({ user_id: userId, in: path, count }),
        });

    const fetchSettings = () =>
        request<{ settings: LibraryMapSettings; defaults: LibraryMapSettings }>(
            '/admin/library-map/settings',
        );

    const updateSettings = (settings: Partial<LibraryMapSettings>) =>
        request<{ settings: LibraryMapSettings; defaults: LibraryMapSettings }>(
            '/admin/library-map/settings',
            { method: 'PUT', body: JSON.stringify(settings) },
        );

    return {
        fetchStatus,
        fetchLevel,
        fetchScenes,
        fetchDiscoveries,
        drawExpedition,
        fetchSummary,
        fetchPeople,
        fetchComparison,
        exploreTogether,
        fetchSettings,
        updateSettings,
    };
};
