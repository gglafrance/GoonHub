import type {
    TorrentBulkRequest,
    TorrentBulkResponse,
    TorrentDiskStatus,
    TorrentHealthItems,
    TorrentHealthKind,
    TorrentHealthRepairResponse,
    TorrentHealthSummary,
    TorrentNotifySettings,
    TorrentOpsConfig,
    TorrentOpsSettingsResponse,
    TorrentRepairAction,
} from '~/types/torrentOps';

/**
 * Ops feature of the qBittorrent integration (docs/TORRENTS.md, "Health, bulk actions, disk
 * guard, throttling, notifications"): health page and repairs, bulk endpoint, free space,
 * toast settings, Settings > Torrents > Operations.
 */
export const useApiTorrentOps = () => {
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
        getHealth: () => get<TorrentHealthSummary>(`${base}/health`),
        getHealthItems: (kind: TorrentHealthKind, q: string, offset: number, limit: number) => {
            const params = new URLSearchParams({
                kind,
                offset: String(offset),
                limit: String(limit),
            });
            if (q.trim()) params.set('q', q.trim());
            return get<TorrentHealthItems>(`${base}/health/items?${params}`);
        },
        runHealth: (orphans = false) =>
            send<{ queued: boolean }>('POST', `${base}/health/run`, { orphans }),
        repair: (
            action: TorrentRepairAction,
            kind: TorrentHealthKind,
            keys: string[],
            all = false,
        ) =>
            send<TorrentHealthRepairResponse>('POST', `${base}/health/repair`, {
                action,
                kind,
                keys,
                all,
            }),
        bulk: (req: TorrentBulkRequest) => send<TorrentBulkResponse>('POST', `${base}/bulk`, req),
        getDisk: () => get<TorrentDiskStatus>(`${base}/disk`),
        releaseDiskGuard: (storagePathId?: number) =>
            send<{ started: number }>('POST', `${base}/disk/release`, {
                storage_path_id: storagePathId ?? null,
            }),
        getNotifySettings: () => get<TorrentNotifySettings>(`${base}/notifications`),
        getOpsSettings: () => get<TorrentOpsSettingsResponse>(`${admin}/ops-settings`),
        updateOpsSettings: (settings: TorrentOpsConfig) =>
            send<TorrentOpsSettingsResponse>('PUT', `${admin}/ops-settings`, settings),
    };
};
