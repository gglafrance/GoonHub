import type {
    SeedRunResult,
    TorrentSeedingLogPage,
    TorrentSeedingPolicy,
    TorrentSeedingPolicyInput,
    TorrentSeedingSettings,
    TorrentSeedingSettingsView,
    TorrentSeedingUpdate,
    TorrentSeedingView,
    TrackerDashboard,
} from '~/types/torrentSeeding';

/**
 * Seeding rotation, policies, per-torrent seeding state and tracker dashboard
 * (docs/TORRENTS.md, "Seeding policies, trackers and RSS").
 */
export const useApiTorrentSeeding = () => {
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
    const admin = '/api/v1/admin/torrents/seeding';

    return {
        getTrackers: (days = 90) => get<TrackerDashboard>(`${base}/trackers?days=${days}`),
        preview: () => get<SeedRunResult>(`${base}/seeding/preview`),
        runNow: () => send<SeedRunResult>('POST', `${base}/seeding/run`),
        getLog: (limit = 50, offset = 0, torrentId?: number) =>
            get<TorrentSeedingLogPage>(
                `${base}/seeding/log?limit=${limit}&offset=${offset}` +
                    (torrentId ? `&torrent_id=${torrentId}` : ''),
            ),
        getTorrentSeeding: (id: number) => get<TorrentSeedingView>(`${base}/${id}/seeding`),
        updateTorrentSeeding: (id: number, body: TorrentSeedingUpdate) =>
            send<TorrentSeedingView>('PUT', `${base}/${id}/seeding`, body),

        getSettings: () => get<TorrentSeedingSettingsView>(admin),
        updateSettings: (body: Omit<TorrentSeedingSettings, 'updated_at'>) =>
            send<TorrentSeedingSettingsView>('PUT', admin, body),
        createPolicy: (body: TorrentSeedingPolicyInput) =>
            send<TorrentSeedingPolicy>('POST', `${admin}/policies`, body),
        updatePolicy: (id: number, body: TorrentSeedingPolicyInput) =>
            send<TorrentSeedingPolicy>('PUT', `${admin}/policies/${id}`, body),
        deletePolicy: (id: number) => send<{ ok: boolean }>('DELETE', `${admin}/policies/${id}`),
    };
};
