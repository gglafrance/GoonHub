import type { ReplayHeatmap, ReplayHeatmapRecordResult } from '~/types/watch';
import type { WatchProgress } from '~/types/homepage';
import type {
    JizzBulkResult,
    SceneAlternativeTitlesResponse,
    SceneCopiesResponse,
    SourceSiteOption,
} from '~/types/scene';
import type { SimilarScenesResponse } from '~/types/duplicates';

/**
 * Scene-related API operations: CRUD, search, streaming, filters, interactions.
 */
export const useApiScenes = () => {
    const { fetchOptions, getAuthHeaders, handleResponse, handleResponseWithNoContent } =
        useApiCore();

    const uploadScene = async (file: File, title?: string) => {
        const formData = new FormData();
        formData.append('scene', file);
        if (title) {
            formData.append('title', title);
        }

        const response = await fetch('/api/v1/scenes', {
            method: 'POST',
            body: formData,
            ...fetchOptions(),
        });

        return handleResponse(response);
    };

    const fetchScenes = async (page: number, limit: number) => {
        const params = new URLSearchParams({
            page: page.toString(),
            limit: limit.toString(),
        });

        const settingsStore = useSettingsStore();
        if (settingsStore.cardFieldsParam) {
            params.set('card_fields', settingsStore.cardFieldsParam);
        }

        // Size filters and sorts need files:view_size (403 otherwise)
        stripRestrictedSceneParams(params, hasMyPermission);

        const response = await fetch(`/api/v1/scenes?${params}`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });

        return handleResponse(response);
    };

    const searchScenes = async (searchParams: Record<string, string | number | undefined>) => {
        const params = new URLSearchParams();
        for (const [key, value] of Object.entries(searchParams)) {
            if (value !== undefined && value !== '' && value !== 0) {
                params.set(key, String(value));
            }
        }

        // Scene list pages: card fields plus the scene table fields
        const settingsStore = useSettingsStore();
        if (settingsStore.listFieldsParam) {
            params.set('card_fields', settingsStore.listFieldsParam);
        }

        // Size filters and sorts need files:view_size (403 otherwise)
        stripRestrictedSceneParams(params, hasMyPermission);

        const response = await fetch(`/api/v1/scenes?${params}`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });

        return handleResponse(response);
    };

    const fetchAllSearchSceneIDs = async (
        searchParams: Record<string, string | number | undefined>,
    ): Promise<number[]> => {
        const allIds: number[] = [];
        let currentPage = 1;
        const pageLimit = 100;
        let hasMore = true;

        while (hasMore) {
            const params = new URLSearchParams();
            for (const [key, value] of Object.entries(searchParams)) {
                if (value !== undefined && value !== '' && value !== 0) {
                    params.set(key, String(value));
                }
            }
            params.set('page', String(currentPage));
            params.set('limit', String(pageLimit));

            // Size filters and sorts need files:view_size (403 otherwise)
            stripRestrictedSceneParams(params, hasMyPermission);

            const response = await fetch(`/api/v1/scenes?${params}`, {
                headers: getAuthHeaders(),
                ...fetchOptions(),
            });
            const result = await handleResponse(response);
            const sceneIds = result.data.map((scene: { id: number }) => scene.id);
            allIds.push(...sceneIds);
            hasMore = result.data.length === pageLimit && allIds.length < result.total;
            currentPage++;
        }
        return allIds;
    };

    const fetchFilterOptions = async () => {
        const response = await fetch('/api/v1/scenes/filters', {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    // Sites scenes come from, with their scene counts, most scenes first
    const fetchSourceSites = async (): Promise<{ sites: SourceSiteOption[] }> => {
        const response = await fetch('/api/v1/scenes/source-sites', {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const fetchScene = async (id: number) => {
        const response = await fetch(`/api/v1/scenes/${id}`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });

        return handleResponse(response);
    };

    // sourceUrl: undefined leaves the source as it is, '' clears it
    const updateSceneDetails = async (
        sceneId: number,
        title: string,
        description: string,
        releaseDate?: string | null,
        sourceUrl?: string,
    ) => {
        const payload: Record<string, unknown> = { title, description };
        if (releaseDate !== undefined) {
            payload.release_date = releaseDate;
        }
        if (sourceUrl !== undefined) {
            payload.source_url = sourceUrl;
        }
        const response = await fetch(`/api/v1/scenes/${sceneId}/details`, {
            method: 'PUT',
            headers: getAuthHeaders(),
            body: JSON.stringify(payload),
        });
        return handleResponse(response);
    };

    const extractThumbnail = async (sceneId: number, timecode: number) => {
        const response = await fetch(`/api/v1/scenes/${sceneId}/thumbnail`, {
            method: 'PUT',
            headers: getAuthHeaders(),
            body: JSON.stringify({ timecode }),
        });
        return handleResponse(response);
    };

    const uploadThumbnail = async (sceneId: number, file: File) => {
        const formData = new FormData();
        formData.append('thumbnail', file);

        const response = await fetch(`/api/v1/scenes/${sceneId}/thumbnail/upload`, {
            method: 'POST',
            body: formData,
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    // Scene interactions
    const fetchSceneInteractions = async (sceneId: number) => {
        const response = await fetch(`/api/v1/scenes/${sceneId}/interactions`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const fetchSceneRating = async (sceneId: number) => {
        const response = await fetch(`/api/v1/scenes/${sceneId}/rating`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const setSceneRating = async (sceneId: number, rating: number) => {
        const response = await fetch(`/api/v1/scenes/${sceneId}/rating`, {
            method: 'PUT',
            headers: getAuthHeaders(),
            body: JSON.stringify({ rating }),
        });
        return handleResponse(response);
    };

    const deleteSceneRating = async (sceneId: number) => {
        const response = await fetch(`/api/v1/scenes/${sceneId}/rating`, {
            method: 'DELETE',
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        await handleResponseWithNoContent(response);
    };

    const fetchSceneLike = async (sceneId: number) => {
        const response = await fetch(`/api/v1/scenes/${sceneId}/like`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const toggleSceneLike = async (sceneId: number) => {
        const response = await fetch(`/api/v1/scenes/${sceneId}/like`, {
            method: 'POST',
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const fetchJizzedCount = async (sceneId: number) => {
        const response = await fetch(`/api/v1/scenes/${sceneId}/jizzed`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const incrementJizzed = async (sceneId: number) => {
        const response = await fetch(`/api/v1/scenes/${sceneId}/jizzed`, {
            method: 'POST',
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    /** One O on each scene (the "O all" of a mosaic); scenes gone or trashed are skipped. */
    const jizzScenesBulk = async (sceneIds: number[]): Promise<JizzBulkResult> => {
        const response = await fetch('/api/v1/scenes/jizzed/bulk', {
            method: 'POST',
            headers: getAuthHeaders(),
            ...fetchOptions(),
            body: JSON.stringify({ scene_ids: sceneIds }),
        });
        return handleResponse(response);
    };

    /** Removes exactly the O of a bulk O (named by its jizzed_at). */
    const undoJizzScenesBulk = async (
        sceneIds: number[],
        jizzedAt: string,
    ): Promise<JizzBulkResult> => {
        const response = await fetch('/api/v1/scenes/jizzed/bulk/undo', {
            method: 'POST',
            headers: getAuthHeaders(),
            ...fetchOptions(),
            body: JSON.stringify({ scene_ids: sceneIds, jizzed_at: jizzedAt }),
        });
        return handleResponse(response);
    };

    // Watch tracking
    const recordWatch = async (
        sceneId: number,
        duration: number,
        position: number,
        completed: boolean,
        // Goon2gether: the server keeps the previous resume position
        keepResume = false,
    ) => {
        const response = await fetch(`/api/v1/scenes/${sceneId}/watch`, {
            method: 'POST',
            headers: getAuthHeaders(),
            body: JSON.stringify({
                duration,
                position,
                completed,
                ...(keepResume ? { keep_resume: true } : {}),
            }),
        });
        const result = await handleResponse(response);
        // The card progress bar of this scene is read again next time it shows
        if (!keepResume) useCardProgressStore().invalidate(sceneId);
        return result;
    };

    const getResumePosition = async (sceneId: number) => {
        const response = await fetch(`/api/v1/scenes/${sceneId}/resume`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const getReplayHeatmap = async (sceneId: number): Promise<ReplayHeatmap> => {
        const response = await fetch(`/api/v1/scenes/${sceneId}/heatmap`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    // Reports played [start, end] ranges (seconds); keepalive lets it finish while the page
    // is being left. Returns the updated heatmap.
    const recordReplayHeatmap = async (
        sceneId: number,
        ranges: [number, number][],
        duration: number,
        keepalive = false,
    ): Promise<ReplayHeatmapRecordResult> => {
        const response = await fetch(`/api/v1/scenes/${sceneId}/heatmap`, {
            method: 'POST',
            headers: getAuthHeaders(),
            body: JSON.stringify({ ranges, duration }),
            keepalive,
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const getSceneWatchHistory = async (sceneId: number, limit = 10) => {
        const params = new URLSearchParams({ limit: limit.toString() });
        const response = await fetch(`/api/v1/scenes/${sceneId}/history?${params}`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const getUserWatchHistory = async (page = 1, limit = 20) => {
        const params = new URLSearchParams({
            page: page.toString(),
            limit: limit.toString(),
        });
        const response = await fetch(`/api/v1/history?${params}`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const getUserWatchHistoryByDateRange = async (rangeDays = 30, limit = 2000) => {
        const params = new URLSearchParams({
            range: rangeDays.toString(),
            limit: limit.toString(),
        });
        // what the user's card template shows (tags, actors, rating, likes...), like the lists
        const historySettings = useSettingsStore();
        if (historySettings.cardFieldsParam) {
            params.set('card_fields', historySettings.cardFieldsParam);
        }
        const response = await fetch(`/api/v1/history/by-date?${params}`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const getDailyActivity = async (rangeDays = 30) => {
        const params = new URLSearchParams({
            range: rangeDays.toString(),
        });
        const response = await fetch(`/api/v1/history/activity?${params}`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    // Progress of the scenes watched partway among ids (at most 200): card progress bars
    const getWatchProgress = async (
        ids: readonly number[],
    ): Promise<{ progress: Record<string, WatchProgress> }> => {
        const params = new URLSearchParams({ ids: ids.join(',') });
        const response = await fetch(`/api/v1/history/progress?${params}`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const getUserWatchHistoryByTimeRange = async (since: string, until: string, limit = 2000) => {
        const params = new URLSearchParams({
            since,
            until,
            limit: limit.toString(),
        });
        // what the user's card template shows (tags, actors, rating, likes...), like the lists
        const historySettings = useSettingsStore();
        if (historySettings.cardFieldsParam) {
            params.set('card_fields', historySettings.cardFieldsParam);
        }
        const response = await fetch(`/api/v1/history/by-date?${params}`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const fetchRelatedScenes = async (sceneId: number, limit = 12) => {
        const params = new URLSearchParams({ limit: limit.toString() });
        // what the user's card template shows (tags, actors, rating, likes...), like the lists
        const settingsStore = useSettingsStore();
        if (settingsStore.cardFieldsParam) {
            params.set('card_fields', settingsStore.cardFieldsParam);
        }
        const response = await fetch(`/api/v1/scenes/${sceneId}/related?${params}`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    // Scenes sharing the duplicate group (fingerprint match) of a scene
    const fetchSimilarScenes = async (sceneId: number): Promise<SimilarScenesResponse> => {
        const response = await fetch(`/api/v1/scenes/${sceneId}/similar`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    // Files recognised by the library scan as copies of the scene (read-only)
    const fetchSceneCopies = async (sceneId: number): Promise<SceneCopiesResponse> => {
        const response = await fetch(`/api/v1/scenes/${sceneId}/copies`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    // Names of the deleted copies of the scene (files:view_paths)
    const fetchSceneAlternativeTitles = async (
        sceneId: number,
    ): Promise<SceneAlternativeTitlesResponse> => {
        const response = await fetch(`/api/v1/scenes/${sceneId}/alternative-titles`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const deleteScene = async (sceneId: number, permanent = false) => {
        const response = await fetch(`/api/v1/scenes/${sceneId}`, {
            method: 'DELETE',
            headers: { ...getAuthHeaders(), 'Content-Type': 'application/json' },
            body: JSON.stringify({ permanent }),
            ...fetchOptions(),
        });

        if (permanent) {
            return handleResponseWithNoContent(response);
        }
        return handleResponse(response);
    };

    return {
        uploadScene,
        fetchScenes,
        searchScenes,
        fetchAllSearchSceneIDs,
        fetchFilterOptions,
        fetchSourceSites,
        fetchScene,
        updateSceneDetails,
        extractThumbnail,
        uploadThumbnail,
        fetchSceneInteractions,
        fetchSceneRating,
        setSceneRating,
        deleteSceneRating,
        fetchSceneLike,
        toggleSceneLike,
        fetchJizzedCount,
        incrementJizzed,
        jizzScenesBulk,
        undoJizzScenesBulk,
        recordWatch,
        getResumePosition,
        getReplayHeatmap,
        recordReplayHeatmap,
        getSceneWatchHistory,
        getUserWatchHistory,
        getUserWatchHistoryByDateRange,
        getUserWatchHistoryByTimeRange,
        getDailyActivity,
        getWatchProgress,
        fetchRelatedScenes,
        fetchSimilarScenes,
        fetchSceneCopies,
        fetchSceneAlternativeTitles,
        deleteScene,
    };
};
