import type { TorrentPeek } from '~/types/torrentPreview';

/**
 * The peeks of one torrent by file index, shared by the badges of the Files tab: loaded once
 * per torrent (torrents:preview holders), refreshed every 3 s while a peek runs.
 */
export const useTorrentPeeks = (torrentId: number) => {
    const peeks = useState<Record<string, TorrentPeek>>(`torrent-peeks-${torrentId}`, () => ({}));
    const loaded = useState<boolean>(`torrent-peeks-loaded-${torrentId}`, () => false);
    const perms = useMyPermissions();
    const api = useApiTorrentPreview();

    async function refresh() {
        if (!perms.has('torrents:preview')) return;
        try {
            peeks.value = (await api.peeks(torrentId)).peeks;
        } catch {
            // the badges stay as they were
        }
        loaded.value = true;
    }

    async function ensure() {
        if (!loaded.value) {
            loaded.value = true;
            await refresh();
        }
    }

    async function peek(index: number) {
        const p = await api.peek(torrentId, index);
        peeks.value = { ...peeks.value, [String(index)]: p };
    }

    const running = computed(() => Object.values(peeks.value).some((p) => peekRunning(p)));
    const peekOf = (index: number): TorrentPeek | undefined => peeks.value[String(index)];

    return { ensure, refresh, peek, peekOf, running };
};
