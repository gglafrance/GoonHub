import type {
    AnalysisKind,
    AnalysisRun,
    AnalysisRunAction,
    AnalysisRunScope,
} from '~/types/analysis';

/**
 * Administration of an analysis of the fingerprints (docs/TRACKLISTS.md): settings, state and
 * library run. Needs analysis:manage.
 */
export const useApiAnalysis = <Settings, Status>(kind: AnalysisKind) => {
    const { fetchOptions, getAuthHeaders, handleResponse } = useApiCore();

    const send = async (method: string, path: string, body?: unknown) => {
        const response = await fetch(`/api/v1/admin/${kind}${path}`, {
            method,
            headers: getAuthHeaders(),
            body: body === undefined ? undefined : JSON.stringify(body),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    return {
        getSettings: (): Promise<Settings> => send('GET', '/settings'),
        saveSettings: (settings: Partial<Settings>): Promise<Settings> =>
            send('PUT', '/settings', settings),
        getStatus: (): Promise<Status> => send('GET', '/status'),
        startRun: (scope: AnalysisRunScope): Promise<AnalysisRun> =>
            send('POST', '/run', { scope }),
        changeRun: (action: AnalysisRunAction): Promise<AnalysisRun> =>
            send('POST', `/run/${action}`),
        analyzeScene: async (sceneId: number): Promise<void> => {
            await send('POST', `/scenes/${sceneId}/analyze`);
        },
    };
};
