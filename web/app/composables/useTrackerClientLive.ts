import type { TorrentUpdatedEvent } from '~/types/torrents';
import type { TrackerClientLive, TrackerClientMatch, TrackerTorrent } from '~/types/trackerIndex';

/**
 * qBittorrent state of the results of Torrents > Search and of the wishlist items: `in_client` of the search, over it the
 * torrents added from the page (by result key, before the next search) and the live values of
 * the `torrent:updated` events (by GoonHub torrent id). Shared state: the page listens, the rows
 * and the drawer read `clientOf`.
 */
export function useTrackerClientLive() {
    const byId = useState<Record<number, TrackerClientLive>>('tix-client-live', () => ({}));
    const byKey = useState<Record<string, TrackerClientMatch>>('tix-client-added', () => ({}));

    function clientOf(
        t: Pick<TrackerTorrent, 'key' | 'in_client'>,
    ): TrackerClientMatch | undefined {
        const match = byKey.value[t.key] ?? t.in_client;
        return match ? trackerClientWithLive(match, byId.value[match.id]) : undefined;
    }

    function markAdded(key: string, match: TrackerClientMatch) {
        byKey.value = { ...byKey.value, [key]: match };
    }

    /** Listens to torrent:updated for the torrents `ids()` returns; returns the unsubscribe. */
    function listen(ids: () => Set<number>): () => void {
        return onSSEEvent(TORRENT_UPDATED_EVENT, (e) => {
            const wanted = ids();
            // added from the page: also known by their qBittorrent id
            const added = new Map<string, number>();
            for (const m of Object.values(byKey.value)) {
                wanted.add(m.id);
                if (m.torrent_id) added.set(m.torrent_id, m.id);
            }
            const items = ((e.data ?? {}) as TorrentUpdatedEvent).torrents ?? [];
            let next: Record<number, TrackerClientLive> | null = null;
            for (const t of items) {
                const id = wanted.has(t.id) ? t.id : added.get(t.torrent_id);
                if (id === undefined) continue;
                next ??= { ...byId.value };
                next[id] = { progress: t.progress, state: t.state, dlspeed: t.dlspeed };
            }
            if (next) byId.value = next;
        });
    }

    /** Forgets the added torrents and live values (leaving the page). */
    function reset() {
        byId.value = {};
        byKey.value = {};
    }

    return { clientOf, markAdded, listen, reset };
}
