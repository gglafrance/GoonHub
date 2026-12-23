import type {
    WatchLaterAddPosition,
    WatchLaterChange,
    WatchLaterList,
    WatchLaterRefs,
} from '~/types/watchLater';

/**
 * Watch later queue of the signed-in user (docs/WATCH_LATER.md).
 */
export const useApiWatchLater = () => {
    const { fetchOptions, getAuthHeaders, handleResponse, handleResponseWithNoContent } =
        useApiCore();

    const fetchWatchLater = async (): Promise<WatchLaterList> => {
        const response = await fetch('/api/v1/watch-later', {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const fetchWatchLaterRefs = async (): Promise<WatchLaterRefs> => {
        const response = await fetch('/api/v1/watch-later/ids', {
            headers: getAuthHeaders(),
            ...fetchOptions(),
            ...LOW_PRIORITY,
        });
        return handleResponse(response);
    };

    /** Queues scenes and markers; no position: the user's setting. */
    const addToWatchLater = async (
        items: { sceneIds?: number[]; markerIds?: number[] },
        position?: WatchLaterAddPosition,
    ): Promise<WatchLaterChange> => {
        const response = await fetch('/api/v1/watch-later', {
            method: 'POST',
            headers: getAuthHeaders(),
            ...fetchOptions(),
            body: JSON.stringify({
                scene_ids: items.sceneIds ?? [],
                marker_ids: items.markerIds ?? [],
                ...(position ? { position } : {}),
            }),
        });
        return handleResponse(response);
    };

    const removeFromWatchLater = async (items: {
        sceneIds?: number[];
        markerIds?: number[];
        itemIds?: number[];
    }): Promise<WatchLaterChange> => {
        const response = await fetch('/api/v1/watch-later/remove', {
            method: 'POST',
            headers: getAuthHeaders(),
            ...fetchOptions(),
            body: JSON.stringify({
                scene_ids: items.sceneIds ?? [],
                marker_ids: items.markerIds ?? [],
                item_ids: items.itemIds ?? [],
            }),
        });
        return handleResponse(response);
    };

    const reorderWatchLater = async (itemIds: number[]): Promise<void> => {
        const response = await fetch('/api/v1/watch-later/order', {
            method: 'PUT',
            headers: getAuthHeaders(),
            ...fetchOptions(),
            body: JSON.stringify({ item_ids: itemIds }),
        });
        await handleResponseWithNoContent(response);
    };

    /** Empties the queue, or only removes the items marked watched. */
    const clearWatchLater = async (watchedOnly: boolean): Promise<{ removed: number }> => {
        const response = await fetch(
            `/api/v1/watch-later${watchedOnly ? '?watched_only=true' : ''}`,
            {
                method: 'DELETE',
                headers: getAuthHeaders(),
                ...fetchOptions(),
            },
        );
        return handleResponse(response);
    };

    /** A queued marker was played to its end (removed or marked watched, user setting). */
    const markWatchLaterMarkerWatched = async (markerId: number): Promise<void> => {
        const response = await fetch(`/api/v1/watch-later/markers/${markerId}/watched`, {
            method: 'POST',
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        await handleResponseWithNoContent(response);
    };

    return {
        fetchWatchLater,
        fetchWatchLaterRefs,
        addToWatchLater,
        removeFromWatchLater,
        reorderWatchLater,
        clearWatchLater,
        markWatchLaterMarkerWatched,
    };
};
