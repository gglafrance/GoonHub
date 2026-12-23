import type {
    TorrentAddItem,
    TorrentAddOptions,
    TorrentAddResult,
    TorrentCategory,
    TorrentConnectionTest,
    TorrentDetail,
    TorrentFilePriority,
    TorrentFilesResponse,
    TorrentInspectItem,
    TorrentIntegrationStatus,
    TorrentListResponse,
    TorrentPieces,
    TorrentPreferences,
    TorrentSettingsResponse,
    TorrentSettingsUpdate,
    TorrentShareLimits,
    TorrentTrackerItem,
} from '~/types/torrents';

/** Simple bulk actions of POST /torrents/<action> ({ids}). */
export type TorrentBulkAction =
    | 'start'
    | 'stop'
    | 'recheck'
    | 'reannounce'
    | 'toggle-sequential'
    | 'toggle-first-last';

/**
 * qBittorrent integration (docs/TORRENTS.md). Errors carry `status` and `body.code`
 * (TORRENTS_DISABLED, QBITTORRENT_UNREACHABLE, TORRENT_UNSAFE, CONFIRM_REQUIRED...).
 * Features add their own composable (useApiTorrent<Feature>.ts).
 */
export const useApiTorrents = () => {
    const { fetchOptions, getAuthHeaders, handleResponse } = useApiCore();

    const get = async <T>(path: string, init: RequestInit = {}): Promise<T> => {
        const response = await fetch(path, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
            ...init,
        });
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
        getStatus: () => get<TorrentIntegrationStatus>(`${base}/status`, LOW_PRIORITY),
        list: (includeRemoved = false) =>
            get<TorrentListResponse>(includeRemoved ? `${base}?include_removed=true` : base),
        getTorrent: (id: number) => get<TorrentDetail>(`${base}/${id}`),
        getFiles: (id: number) => get<TorrentFilesResponse>(`${base}/${id}/files`),
        setFilePriority: (id: number, indexes: number[], priority: TorrentFilePriority) =>
            send<{ ok: boolean }>('PUT', `${base}/${id}/files/priority`, { indexes, priority }),
        getTrackers: (id: number) =>
            get<{ trackers: TorrentTrackerItem[] }>(`${base}/${id}/trackers`),
        getPieces: (id: number) => get<TorrentPieces>(`${base}/${id}/pieces`),
        /** URL of the archived .torrent (torrents:trackers), for a download link. */
        metainfoUrl: (id: number) => `${base}/${id}/metainfo`,

        bulkAction: (action: TorrentBulkAction, ids: number[]) =>
            send<{ ok: boolean }>('POST', `${base}/${action}`, { ids }),
        setCategory: (ids: number[], category: string) =>
            send<{ ok: boolean }>('POST', `${base}/category`, { ids, category }),
        changeTags: (ids: number[], add: string[], remove: string[]) =>
            send<{ ok: boolean }>('POST', `${base}/tags`, { ids, add, remove }),
        setShareLimits: (ids: number[], limits: TorrentShareLimits) =>
            send<{ ok: boolean }>('POST', `${base}/share-limits`, { ids, ...limits }),
        /** Removes torrents from qBittorrent; files kept unless deleteFiles (with confirm). */
        deleteTorrents: (ids: number[], deleteFiles = false, confirm = false) =>
            send<{ ok: boolean }>('POST', `${base}/delete`, {
                ids,
                delete_files: deleteFiles,
                confirm,
            }),

        listCategories: () => get<{ categories: TorrentCategory[] }>(`${base}/category-list`),
        createCategory: (name: string, savePath: string) =>
            send('POST', `${base}/category-list`, { name, save_path: savePath }),
        editCategory: (name: string, savePath: string) =>
            send('PUT', `${base}/category-list`, { name, save_path: savePath }),
        removeCategories: (names: string[]) =>
            send('POST', `${base}/category-list/delete`, { names }),
        listTags: () => get<{ tags: string[] }>(`${base}/tag-list`),
        createTags: (tags: string[]) => send('POST', `${base}/tag-list`, { tags }),
        deleteTags: (tags: string[]) => send('POST', `${base}/tag-list/delete`, { tags }),

        getAddOptions: () => get<TorrentAddOptions>(`${base}/add-options`),
        /** Parses .torrent files and magnet links (multipart: files repeated, magnets). */
        inspect: async (
            files: File[],
            magnets: string[],
        ): Promise<{ items: TorrentInspectItem[] }> => {
            const form = new FormData();
            for (const f of files) form.append('files', f, f.name);
            if (magnets.length) form.append('magnets', magnets.join('\n'));
            const response = await fetch(`${base}/inspect`, {
                method: 'POST',
                body: form,
                ...fetchOptions(),
            });
            return handleResponse(response);
        },
        add: (items: TorrentAddItem[]) =>
            send<{ results: TorrentAddResult[] }>('POST', `${base}/add`, { items }),

        getSettings: () => get<TorrentSettingsResponse>(`${admin}/settings`),
        updateSettings: (body: TorrentSettingsUpdate) =>
            send<TorrentSettingsResponse>('PUT', `${admin}/settings`, body),
        testConnection: (body: { base_url: string; username: string; password: string }) =>
            send<TorrentConnectionTest>('POST', `${admin}/settings/test`, body),
        getPreferences: () => get<TorrentPreferences>(`${admin}/preferences`),
        setPreferences: (preferences: Record<string, unknown>) =>
            send<TorrentPreferences>('PATCH', `${admin}/preferences`, { preferences }),
    };
};
