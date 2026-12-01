import type { TorrentImageCount } from '~/types/torrentPreview';

const SUMMARY_TTL_MS = 60_000;

/**
 * Image counts of the torrents (thumbnails icon of the list rows), shared by every row and
 * loaded once a minute at most, only for torrents:preview holders.
 */
export const useTorrentPreviewSummary = () => {
    const counts = useState<Record<string, TorrentImageCount>>(
        'torrent-preview-summary',
        () => ({}),
    );
    const loadedAt = useState<number>('torrent-preview-summary-at', () => 0);
    const loading = useState<boolean>('torrent-preview-summary-loading', () => false);
    const perms = useMyPermissions();
    const api = useApiTorrentPreview();

    async function ensure() {
        if (!perms.has('torrents:preview') || loading.value) return;
        if (Date.now() - loadedAt.value < SUMMARY_TTL_MS) return;
        loading.value = true;
        try {
            counts.value = (await api.summary()).torrents;
            loadedAt.value = Date.now();
        } catch {
            loadedAt.value = Date.now(); // retried after the TTL
        } finally {
            loading.value = false;
        }
    }

    const countOf = (torrentId: number): TorrentImageCount | undefined =>
        counts.value[String(torrentId)];

    return { ensure, countOf };
};
