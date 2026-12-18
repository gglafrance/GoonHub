import type {
    TorrentImageCount,
    TorrentPeek,
    TorrentPreviewSettings,
    TorrentPreviewSettingsUpdate,
    TorrentPreviewView,
} from '~/types/torrentPreview';

/**
 * Torrent previews (docs/TORRENTS.md, "Previews"): images first ("Fetch previews" / "Done
 * previewing"), the gallery, resized images, video peeks. Image and frame URLs are served
 * with the session cookie (plain <img src>).
 */
export const useApiTorrentPreview = () => {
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

    return {
        summary: () =>
            get<{ torrents: Record<string, TorrentImageCount> }>(`${base}/preview-summary`),
        view: (id: number) => get<TorrentPreviewView>(`${base}/${id}/preview`),
        /** Raises the images of the torrent ("Fetch previews"). */
        start: (id: number) => send<TorrentPreviewView>('POST', `${base}/${id}/preview/start`),
        /** Ends the session; `selected` (the files to download) needs torrents:manage, or
         *  being the user who added the torrent in images first mode. */
        done: (id: number, selected?: number[]) =>
            send<TorrentPreviewView>(
                'POST',
                `${base}/${id}/preview/done`,
                selected ? { selected } : {},
            ),
        peeks: (id: number) =>
            get<{ peeks: Record<string, TorrentPeek> }>(`${base}/${id}/preview/peeks`),
        peek: (id: number, index: number) =>
            send<TorrentPeek>('POST', `${base}/${id}/preview/peeks/${index}`),
        /** Cancels a running peek or forgets a finished one (the data on disk is kept). */
        cancelPeek: (id: number, index: number) =>
            send<{ ok: boolean }>('DELETE', `${base}/${id}/preview/peeks/${index}`),
        /** Deletes the partial file of a peek (explicit confirmation). */
        discardPeek: (id: number, index: number) =>
            send<{ ok: boolean }>('POST', `${base}/${id}/preview/peeks/${index}/discard`, {
                confirm: true,
            }),
        getSettings: () => get<TorrentPreviewSettings>('/api/v1/admin/torrents/preview-settings'),
        updateSettings: (body: TorrentPreviewSettingsUpdate) =>
            send<TorrentPreviewSettings>('PUT', '/api/v1/admin/torrents/preview-settings', body),
    };
};
