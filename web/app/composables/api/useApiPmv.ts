import type {
    PmvAdminSettings,
    PmvConfig,
    PmvEdit,
    PmvEditBody,
    PmvProject,
    PmvProjectBody,
    PmvProjectItem,
    PmvRhythm,
    PmvTrack,
    PmvTrackItem,
    PmvVisibility,
} from '~/types/pmv';

/** PMV generator (docs/PMV.md, pmv:use). */
export const useApiPmv = () => {
    const { fetchOptions, getAuthHeaders, handleResponse, handleResponseWithNoContent } =
        useApiCore();

    const base = '/api/v1/pmv';
    const project = (uuid: string, rest = '') =>
        `${base}/projects/${encodeURIComponent(uuid)}${rest}`;
    const track = (uuid: string, rest = '') => `${base}/tracks/${encodeURIComponent(uuid)}${rest}`;

    const send = async (method: string, path: string, body?: unknown, signal?: AbortSignal) =>
        fetch(path, {
            method,
            headers: getAuthHeaders(),
            ...fetchOptions(),
            signal,
            ...(body === undefined ? {} : { body: JSON.stringify(body) }),
        });

    const fetchConfig = async (): Promise<PmvConfig> =>
        handleResponse(
            await fetch(`${base}/config`, {
                headers: getAuthHeaders(),
                ...fetchOptions(),
                ...LOW_PRIORITY,
            }),
        );

    const fetchAdminSettings = async (): Promise<PmvAdminSettings> =>
        handleResponse(await send('GET', '/api/v1/admin/pmv/settings'));

    const updateAdminSettings = async (body: PmvAdminSettings): Promise<PmvAdminSettings> =>
        handleResponse(await send('PUT', '/api/v1/admin/pmv/settings', body));

    const fetchTracks = async (): Promise<PmvTrackItem[]> =>
        (await handleResponse(await send('GET', `${base}/tracks`))).tracks;

    const fetchTrack = async (uuid: string): Promise<PmvTrack> =>
        handleResponse(await send('GET', track(uuid)));

    /** Uploads a music (XMLHttpRequest: fetch gives no upload progress). */
    const uploadTrack = (file: File, onProgress?: (percent: number) => void): Promise<PmvTrack> =>
        new Promise((resolve, reject) => {
            const xhr = new XMLHttpRequest();
            xhr.open('POST', `${base}/tracks`);
            xhr.withCredentials = true;
            xhr.upload.onprogress = (e) => {
                if (e.lengthComputable) onProgress?.(Math.round((e.loaded / e.total) * 100));
            };
            xhr.onerror = () => reject(new Error('The upload was interrupted'));
            xhr.onload = () => {
                // Same handling of the errors as the other requests
                const empty = xhr.status === 204;
                handleResponse(
                    new Response(empty ? null : xhr.responseText, {
                        status: xhr.status,
                        headers: { 'Content-Type': 'application/json' },
                    }),
                ).then(resolve, reject);
            };
            const form = new FormData();
            form.append('file', file);
            xhr.send(form);
        });

    const updateTrack = async (
        uuid: string,
        body: { name?: string; rhythm?: PmvRhythm; reset_rhythm?: boolean },
    ): Promise<PmvTrack> => handleResponse(await send('PUT', track(uuid), body));

    const deleteTrack = async (uuid: string): Promise<void> =>
        handleResponseWithNoContent(await send('DELETE', track(uuid)));

    const fetchProjects = async (
        scope: 'mine' | 'shared',
        page: number,
        limit: number,
    ): Promise<{ projects: PmvProjectItem[]; total: number }> =>
        handleResponse(
            await send('GET', `${base}/projects?scope=${scope}&page=${page}&limit=${limit}`),
        );

    const fetchProject = async (uuid: string): Promise<PmvProject> =>
        handleResponse(await send('GET', project(uuid)));

    /** Generates a first edit and saves it: ready to play. */
    const createProject = async (body: PmvEditBody & { name?: string }): Promise<PmvProject> =>
        handleResponse(await send('POST', `${base}/projects`, body));

    /** Autosave; 409 (PMV_VERSION_CONFLICT) when changed since expected_version. */
    const updateProject = async (
        uuid: string,
        body: PmvProjectBody,
    ): Promise<{ version: number; updated_at: string }> =>
        handleResponse(await send('PUT', project(uuid), body));

    const deleteProject = async (uuid: string): Promise<void> =>
        handleResponseWithNoContent(await send('DELETE', project(uuid)));

    const duplicateProject = async (uuid: string): Promise<PmvProject> =>
        handleResponse(await send('POST', project(uuid, '/duplicate')));

    const setVisibility = async (
        uuid: string,
        visibility: PmvVisibility,
    ): Promise<{ visibility: PmvVisibility }> =>
        handleResponse(await send('PUT', project(uuid, '/visibility'), { visibility }));

    const unpublishProject = async (uuid: string): Promise<void> =>
        handleResponseWithNoContent(await send('POST', project(uuid, '/unpublish')));

    /** An edit around the locked cuts; nothing is saved. */
    const generate = async (body: PmvEditBody): Promise<PmvEdit> =>
        handleResponse(await send('POST', `${base}/generate`, body));

    /** Other excerpts for the cut at index; nothing is saved. */
    const fetchAlternatives = async (
        body: PmvEditBody & { index: number; count: number; variant: number },
        signal?: AbortSignal,
    ): Promise<PmvEdit> => handleResponse(await send('POST', `${base}/alternatives`, body, signal));

    /** The passages of scenes and markers chosen by hand. */
    const resolveMoments = async (sceneIds: number[], markerIds: number[]): Promise<PmvEdit> =>
        handleResponse(
            await send('POST', `${base}/resolve`, { scene_ids: sceneIds, marker_ids: markerIds }),
        );

    return {
        fetchConfig,
        fetchAdminSettings,
        updateAdminSettings,
        fetchTracks,
        fetchTrack,
        uploadTrack,
        updateTrack,
        deleteTrack,
        trackAudioUrl: (uuid: string) => track(uuid, '/audio'),
        fetchProjects,
        fetchProject,
        createProject,
        updateProject,
        deleteProject,
        duplicateProject,
        setVisibility,
        unpublishProject,
        projectAudioUrl: (uuid: string) => project(uuid, '/audio'),
        generate,
        fetchAlternatives,
        resolveMoments,
    };
};
