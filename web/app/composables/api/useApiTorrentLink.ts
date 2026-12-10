import type {
    TorrentAdoptionPlan,
    TorrentAdoptRequest,
    TorrentBackfillStatus,
    TorrentLibraryFile,
    TorrentLibraryResponse,
    TorrentLinkLevel,
    TorrentLinkSettings,
    TorrentLinkTask,
    TorrentSourceItem,
} from '~/types/torrentLink';

/**
 * Link feature of the qBittorrent integration (docs/TORRENTS.md): torrent files linked to
 * library scenes, verification, adoption, backfill, the scene Source tab and the settings.
 * Errors carry `status` and `body.code` like useApiTorrents (TORRENTS_DISABLED...).
 */
export const useApiTorrentLink = () => {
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

    const base = '/api/v1/torrents';
    const admin = '/api/v1/admin/torrents';

    return {
        getLibrary: (id: number) => get<TorrentLibraryResponse>(`${base}/${id}/library`),
        /** Finds matches: path only, or deep (oshash and sampled pieces on same-size files). */
        runLink: (id: number, deep: boolean) =>
            send<{ task: TorrentLinkTask }>('POST', `${base}/${id}/link/run`, { deep }),
        verifyFiles: (id: number, indexes: number[], level: TorrentLinkLevel) =>
            send<{ task: TorrentLinkTask }>('POST', `${base}/${id}/files/verify`, {
                indexes,
                level,
            }),
        linkFile: (id: number, index: number, sceneId: number) =>
            send<{ file: TorrentLibraryFile }>('POST', `${base}/${id}/files/link`, {
                index,
                scene_id: sceneId,
            }),
        unlinkFiles: (id: number, indexes: number[]) =>
            send<{ unlinked: number }>('POST', `${base}/${id}/files/unlink`, { indexes }),
        /** "Seed what I already have": dry run first, then applied. */
        adopt: (id: number, body: TorrentAdoptRequest) =>
            send<TorrentAdoptionPlan>('POST', `${base}/${id}/adopt`, body),

        getBackfill: () => get<TorrentBackfillStatus>(`${base}/link/backfill`),
        startBackfill: (deep: boolean, recheck: boolean) =>
            send<TorrentBackfillStatus>('POST', `${base}/link/backfill`, { deep, recheck }),
        cancelBackfill: () => send<TorrentBackfillStatus>('POST', `${base}/link/backfill/cancel`),

        getSceneSource: (sceneId: number) =>
            get<{ torrents: TorrentSourceItem[] }>(`${base}/scenes/${sceneId}/source`),

        getSettings: () => get<TorrentLinkSettings>(`${admin}/link-settings`),
        updateSettings: (body: TorrentLinkSettings) =>
            send<TorrentLinkSettings>('PUT', `${admin}/link-settings`, body),
    };
};
