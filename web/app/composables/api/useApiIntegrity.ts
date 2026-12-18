import type {
    IntegrityFilter,
    IntegrityItem,
    IntegrityList,
    IntegrityMode,
    IntegrityRunRequest,
    IntegrityRunResult,
    IntegritySummary,
} from '~/types/integrity';

/**
 * Integrity check API (docs/INTEGRITY_CHECK.md): results need integrity:view, launching checks
 * integrity:run. The checks only read the media files.
 */
export const useApiIntegrity = () => {
    const { fetchOptions, getAuthHeaders, handleResponse } = useApiCore();

    const getSummary = async (): Promise<IntegritySummary> => {
        const response = await fetch('/api/v1/admin/integrity', {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const listScenes = async (
        filter: IntegrityFilter,
        q: string,
        page = 1,
        limit = 20,
    ): Promise<IntegrityList> => {
        const response = await fetch(
            `/api/v1/admin/integrity/scenes?${integrityQueryString(filter, q, page, limit)}`,
            { headers: getAuthHeaders(), ...fetchOptions() },
        );
        return handleResponse(response);
    };

    const getSceneIntegrity = async (sceneId: number): Promise<IntegrityItem> => {
        const response = await fetch(`/api/v1/scenes/${sceneId}/integrity`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const checkScene = async (sceneId: number, mode: IntegrityMode): Promise<void> => {
        const response = await fetch(`/api/v1/admin/integrity/scenes/${sceneId}/check`, {
            method: 'POST',
            headers: getAuthHeaders(),
            body: JSON.stringify({ mode }),
            ...fetchOptions(),
        });
        await handleResponse(response);
    };

    const runChecks = async (req: IntegrityRunRequest): Promise<IntegrityRunResult> => {
        const response = await fetch('/api/v1/admin/integrity/check', {
            method: 'POST',
            headers: getAuthHeaders(),
            body: JSON.stringify(req),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    return { getSummary, listScenes, getSceneIntegrity, checkScene, runChecks };
};
