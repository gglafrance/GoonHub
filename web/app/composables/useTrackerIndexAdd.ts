import type { TorrentAddResult, TorrentInspectItem } from '~/types/torrents';
import type { TrackerTorrent } from '~/types/trackerIndex';

/**
 * "Add" of a tracker torrent (docs/TRACKER_INDEX.md): downloads the .torrent server side, then
 * opens the Add dialog with it. On a tracker with a download quota it asks first. Shared state:
 * the drawer button starts it, `TorrentsIndexerAddFlow` (placed after the drawer, so that its
 * dialogs open above it) shows the confirmation and the Add dialog.
 */
export function useTrackerIndexAdd() {
    const api = useApiTrackerIndex();
    const confirming = useState<TrackerTorrent | null>('tix-add-confirm', () => null);
    const busyKey = useState<string>('tix-add-busy', () => '');
    const error = useState<{ key: string; text: string } | null>('tix-add-error', () => null);
    const items = useState<TorrentInspectItem[]>('tix-add-items', () => []);
    const open = useState<boolean>('tix-add-open', () => false);
    /** Key of the result whose .torrent is in the Add dialog */
    const addingKey = useState<string>('tix-add-key', () => '');
    const live = useTrackerClientLive();

    async function download(t: TrackerTorrent) {
        confirming.value = null;
        busyKey.value = t.key;
        error.value = null;
        try {
            const res = await api.inspect(t.tracker, t.external_id);
            items.value = res.items;
            addingKey.value = t.key;
            open.value = true;
        } catch (e) {
            error.value = {
                key: t.key,
                text: trackerApiErrorText(e, 'Failed to download the .torrent'),
            };
        } finally {
            busyKey.value = '';
        }
    }

    function request(t: TrackerTorrent) {
        if (busyKey.value) return;
        error.value = null;
        if (trackerHasDownloadQuota(t.tracker)) confirming.value = t;
        else download(t);
    }

    /** The Add dialog added torrents: the result turns "Downloading 0%" at once, then follows
     * the torrent:updated events. */
    function added(results: TorrentAddResult[]) {
        const r = results.find((x) => x.ok && x.id);
        if (!r?.id || !addingKey.value) return;
        live.markAdded(addingKey.value, {
            id: r.id,
            torrent_id: r.torrent_id ?? '',
            name: r.name ?? '',
            method: 'added',
            progress: 0,
            state: '',
            dlspeed: 0,
        });
    }

    return { confirming, busyKey, error, items, open, request, download, added };
}
