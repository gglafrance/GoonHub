import type { HiddenSegment, Tracklist, TracklistMarkersResult } from '~/types/tracklist';

/** Tracklists of the compilations (docs/TRACKLISTS.md); the analysis is in useApiAnalysis. */
export const useApiTracklist = () => {
    const { fetchOptions, getAuthHeaders, handleResponse } = useApiCore();

    const send = async (method: string, path: string, body?: unknown) => {
        const response = await fetch(`/api/v1${path}`, {
            method,
            headers: getAuthHeaders(),
            body: body === undefined ? undefined : JSON.stringify(body),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    return {
        getTracklist: (sceneId: number): Promise<Tracklist> =>
            send('GET', `/scenes/${sceneId}/tracklist`),
        createMarkers: (sceneId: number): Promise<TracklistMarkersResult> =>
            send('POST', `/scenes/${sceneId}/tracklist/markers`),
        createPlaylist: (sceneId: number): Promise<{ uuid: string; name: string }> =>
            send('POST', `/scenes/${sceneId}/tracklist/playlist`, {}),
        /** null: decided from the matches */
        setCompilation: async (sceneId: number, value: boolean | null): Promise<void> => {
            await send('PUT', `/scenes/${sceneId}/tracklist/compilation`, {
                is_compilation: value,
            });
        },
        hideSegments: (ids: number[]): Promise<{ changed: number }> =>
            send('POST', '/admin/tracklists/hidden', { segment_ids: ids }),
        restoreSegments: (ids: number[]): Promise<{ changed: number }> =>
            send('POST', '/admin/tracklists/hidden/restore', { segment_ids: ids }),
        listHidden: (
            page: number,
            limit = 20,
        ): Promise<{ data: HiddenSegment[]; pagination: { total_items: number } }> =>
            send('GET', `/admin/tracklists/hidden?page=${page}&limit=${limit}`),
    };
};
