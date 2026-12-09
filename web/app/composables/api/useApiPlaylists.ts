import type {
    PlaylistListItem,
    PlaylistDetail,
    PlaylistListResponse,
    CreatePlaylistInput,
    CreatePlaylistResult,
    UpdatePlaylistInput,
    PlaylistTag,
    PlaylistResume,
    MarkerPlaylistFilter,
    AddPlaylistMarkersResult,
    DuplicatePlaylistResult,
    PlaylistShareUser,
    SmartPlaylistRules,
    SmartPlaylistPreview,
} from '~/types/playlist';

/**
 * Playlist API operations: CRUD, scenes, markers (marker playlists), tags, likes, progress.
 */
export const useApiPlaylists = () => {
    const { fetchOptions, getAuthHeaders, handleResponse, handleResponseWithNoContent } =
        useApiCore();

    const fetchPlaylists = async (
        params: Record<string, string | number | undefined> = {},
    ): Promise<PlaylistListResponse> => {
        const query = new URLSearchParams();
        for (const [key, value] of Object.entries(params)) {
            if (value !== undefined && value !== '') {
                query.set(key, String(value));
            }
        }
        const qs = query.toString();
        const url = `/api/v1/playlists${qs ? `?${qs}` : ''}`;
        const response = await fetch(url, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const fetchPlaylist = async (uuid: string): Promise<PlaylistDetail> => {
        const response = await fetch(`/api/v1/playlists/${uuid}`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const createPlaylist = async (data: CreatePlaylistInput): Promise<CreatePlaylistResult> => {
        const response = await fetch('/api/v1/playlists', {
            method: 'POST',
            headers: getAuthHeaders(),
            body: JSON.stringify(data),
        });
        return handleResponse(response);
    };

    const updatePlaylist = async (
        uuid: string,
        data: UpdatePlaylistInput,
    ): Promise<PlaylistListItem> => {
        const response = await fetch(`/api/v1/playlists/${uuid}`, {
            method: 'PUT',
            headers: getAuthHeaders(),
            body: JSON.stringify(data),
        });
        return handleResponse(response);
    };

    const deletePlaylist = async (uuid: string): Promise<void> => {
        const response = await fetch(`/api/v1/playlists/${uuid}`, {
            method: 'DELETE',
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        await handleResponseWithNoContent(response);
    };

    const addScenes = async (uuid: string, sceneIDs: number[]): Promise<void> => {
        const response = await fetch(`/api/v1/playlists/${uuid}/scenes`, {
            method: 'POST',
            headers: getAuthHeaders(),
            body: JSON.stringify({ scene_ids: sceneIDs }),
        });
        await handleResponseWithNoContent(response);
    };

    const removeScene = async (uuid: string, sceneID: number): Promise<void> => {
        const response = await fetch(`/api/v1/playlists/${uuid}/scenes/${sceneID}`, {
            method: 'DELETE',
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        await handleResponseWithNoContent(response);
    };

    // Reorders and bulk removals send the items version they were made on: a 409
    // (PLAYLIST_VERSION_CONFLICT, error.status) means someone else changed the playlist since
    // (docs/COLLABORATIVE_PLAYLISTS.md)
    const removeScenes = async (
        uuid: string,
        sceneIDs: number[],
        expectedVersion?: number,
    ): Promise<void> => {
        const response = await fetch(`/api/v1/playlists/${uuid}/scenes/remove`, {
            method: 'POST',
            headers: getAuthHeaders(),
            body: JSON.stringify({ scene_ids: sceneIDs, expected_version: expectedVersion }),
        });
        await handleResponse(response);
    };

    const reorderScenes = async (
        uuid: string,
        sceneIDs: number[],
        expectedVersion?: number,
    ): Promise<void> => {
        const response = await fetch(`/api/v1/playlists/${uuid}/scenes/reorder`, {
            method: 'PUT',
            headers: getAuthHeaders(),
            body: JSON.stringify({ scene_ids: sceneIDs, expected_version: expectedVersion }),
        });
        await handleResponse(response);
    };

    // Marker playlists: markers are identified by their marker ID (once per playlist)
    const addMarkers = async (
        uuid: string,
        markerIDs: number[],
    ): Promise<AddPlaylistMarkersResult> => {
        const response = await fetch(`/api/v1/playlists/${uuid}/markers`, {
            method: 'POST',
            headers: getAuthHeaders(),
            body: JSON.stringify({ marker_ids: markerIDs }),
        });
        return handleResponse(response);
    };

    const addMarkersFromFilter = async (
        uuid: string,
        filter: MarkerPlaylistFilter,
    ): Promise<AddPlaylistMarkersResult> => {
        const response = await fetch(`/api/v1/playlists/${uuid}/markers/from-filter`, {
            method: 'POST',
            headers: getAuthHeaders(),
            body: JSON.stringify(filter),
        });
        return handleResponse(response);
    };

    const removeMarker = async (uuid: string, markerID: number): Promise<void> => {
        const response = await fetch(`/api/v1/playlists/${uuid}/markers/${markerID}`, {
            method: 'DELETE',
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        await handleResponseWithNoContent(response);
    };

    const removeMarkers = async (
        uuid: string,
        markerIDs: number[],
        expectedVersion?: number,
    ): Promise<void> => {
        const response = await fetch(`/api/v1/playlists/${uuid}/markers/remove`, {
            method: 'POST',
            headers: getAuthHeaders(),
            body: JSON.stringify({ marker_ids: markerIDs, expected_version: expectedVersion }),
        });
        await handleResponse(response);
    };

    const reorderMarkers = async (
        uuid: string,
        markerIDs: number[],
        expectedVersion?: number,
    ): Promise<void> => {
        const response = await fetch(`/api/v1/playlists/${uuid}/markers/reorder`, {
            method: 'PUT',
            headers: getAuthHeaders(),
            body: JSON.stringify({ marker_ids: markerIDs, expected_version: expectedVersion }),
        });
        await handleResponse(response);
    };

    const fetchPlaylistTags = async (uuid: string): Promise<PlaylistTag[]> => {
        const response = await fetch(`/api/v1/playlists/${uuid}/tags`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const setPlaylistTags = async (uuid: string, tagIDs: number[]): Promise<void> => {
        const response = await fetch(`/api/v1/playlists/${uuid}/tags`, {
            method: 'PUT',
            headers: getAuthHeaders(),
            body: JSON.stringify({ tag_ids: tagIDs }),
        });
        await handleResponseWithNoContent(response);
    };

    const toggleLike = async (uuid: string): Promise<{ liked: boolean }> => {
        const response = await fetch(`/api/v1/playlists/${uuid}/like`, {
            method: 'POST',
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const getLikeStatus = async (uuid: string): Promise<{ liked: boolean }> => {
        const response = await fetch(`/api/v1/playlists/${uuid}/like`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const getProgress = async (uuid: string): Promise<PlaylistResume> => {
        const response = await fetch(`/api/v1/playlists/${uuid}/progress`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    // markerID: the marker played, in a marker playlist (its scene is stored by the server)
    const updateProgress = async (
        uuid: string,
        sceneID: number,
        positionS: number,
        markerID?: number,
    ): Promise<void> => {
        const body: Record<string, number> = { scene_id: sceneID, position_s: positionS };
        if (markerID !== undefined) body.marker_id = markerID;
        const response = await fetch(`/api/v1/playlists/${uuid}/progress`, {
            method: 'PUT',
            headers: getAuthHeaders(),
            body: JSON.stringify(body),
        });
        await handleResponseWithNoContent(response);
    };

    // Sharing (docs/PLAYLISTS.md)
    const duplicatePlaylist = async (uuid: string): Promise<DuplicatePlaylistResult> => {
        const response = await fetch(`/api/v1/playlists/${uuid}/duplicate`, {
            method: 'POST',
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const fetchShares = async (uuid: string): Promise<PlaylistShareUser[]> => {
        const response = await fetch(`/api/v1/playlists/${uuid}/shares`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        const body: { data: PlaylistShareUser[] } = await handleResponse(response);
        return body.data ?? [];
    };

    const setShares = async (uuid: string, userIDs: number[]): Promise<PlaylistShareUser[]> => {
        const response = await fetch(`/api/v1/playlists/${uuid}/shares`, {
            method: 'PUT',
            headers: getAuthHeaders(),
            body: JSON.stringify({ user_ids: userIDs }),
        });
        const body: { data: PlaylistShareUser[] } = await handleResponse(response);
        return body.data ?? [];
    };

    const unpublishPlaylist = async (uuid: string): Promise<{ visibility: string }> => {
        const response = await fetch(`/api/v1/playlists/${uuid}/unpublish`, {
            method: 'POST',
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    // Smart playlists (docs/SMART_PLAYLISTS.md)
    const updateSmartRules = async (
        uuid: string,
        rules: SmartPlaylistRules,
        reshuffle = false,
    ): Promise<void> => {
        const response = await fetch(`/api/v1/playlists/${uuid}/smart`, {
            method: 'PUT',
            headers: getAuthHeaders(),
            body: JSON.stringify({ ...rules, reshuffle }),
        });
        await handleResponse(response);
    };

    const previewSmart = async (
        rules: SmartPlaylistRules,
        seed = 0,
        count = 12,
        signal?: AbortSignal,
    ): Promise<SmartPlaylistPreview> => {
        const response = await fetch('/api/v1/playlists/smart/preview', {
            method: 'POST',
            headers: getAuthHeaders(),
            body: JSON.stringify({ ...rules, seed, count }),
            signal,
        });
        return handleResponse(response);
    };

    return {
        updateSmartRules,
        previewSmart,
        duplicatePlaylist,
        fetchShares,
        setShares,
        unpublishPlaylist,
        fetchPlaylists,
        fetchPlaylist,
        createPlaylist,
        updatePlaylist,
        deletePlaylist,
        addScenes,
        removeScene,
        removeScenes,
        reorderScenes,
        addMarkers,
        addMarkersFromFilter,
        removeMarker,
        removeMarkers,
        reorderMarkers,
        fetchPlaylistTags,
        setPlaylistTags,
        toggleLike,
        getLikeStatus,
        getProgress,
        updateProgress,
    };
};
