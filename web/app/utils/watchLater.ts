// Watch later queue (docs/WATCH_LATER.md): what the watch page plays from it, the query of its
// play mode and the list helpers of its page. Pure functions, tested in
// web/tests/watchLater.test.ts.
import type { WatchLaterItem } from '~/types/watchLater';
import type { PlayQueueHeader, PlaylistQueueItem } from './playlistQueue';
import { markerThumbnailUrl } from './markerThumbnail';

/** SSE event telling the tabs of the user that their queue changed (no data). */
export const WATCH_LATER_SSE_EVENT = 'watch_later:changed';

/** Page of the queue. */
export const WATCH_LATER_PATH = '/watch-later';

/** Value of the watch page `queue` query when it plays the watch later queue. */
export const WATCH_LATER_QUEUE = 'watch-later';

export const WATCH_LATER_ICON = 'heroicons:clock';

/** Header of the queue panels of the watch page while the queue plays. */
export const WATCH_LATER_HEADER: PlayQueueHeader = {
    name: 'Watch later',
    to: WATCH_LATER_PATH,
    icon: WATCH_LATER_ICON,
};

/**
 * The play queue of the watch later items, in queue order: a scene plays whole, a marker from
 * its start, to its end when it has one (else to the end of its scene).
 */
export function watchLaterQueueItems(items: readonly WatchLaterItem[]): PlaylistQueueItem[] {
    return items.map((item) => {
        const sceneDuration = item.scene.duration ?? 0;
        const marker = item.marker;
        if (item.kind === 'marker' && marker) {
            const end =
                marker.end_timestamp !== null && marker.end_timestamp > marker.timestamp
                    ? marker.end_timestamp
                    : null;
            return {
                key: `marker-${marker.id}`,
                kind: 'markers' as const,
                sceneId: item.scene.id,
                markerId: marker.id,
                title: marker.label || 'Marker',
                subtitle: item.scene.title,
                thumbnailUrl: marker.has_thumbnail
                    ? markerThumbnailUrl(marker.id, marker.thumbnail_version)
                    : item.scene.thumbnail_path
                      ? `/thumbnails/${item.scene.id}`
                      : null,
                duration: Math.max(0, (end ?? sceneDuration) - marker.timestamp),
                start: marker.timestamp,
                end,
            };
        }
        return {
            key: `scene-${item.scene.id}`,
            kind: 'scenes' as const,
            sceneId: item.scene.id,
            markerId: null,
            title: item.scene.title,
            subtitle: '',
            thumbnailUrl: item.scene.thumbnail_path ? `/thumbnails/${item.scene.id}` : null,
            duration: sceneDuration,
            start: null,
            end: null,
        };
    });
}

/**
 * Query of the watch page playing an item of the queue: the position in the play order, the
 * shuffle seed, and for a marker the time to start at (`t`, no `end`: the range plays once).
 */
export function watchLaterItemQuery(
    item: Pick<PlaylistQueueItem, 'start'>,
    orderIndex: number,
    shuffleSeed = 0,
): Record<string, string> {
    const query: Record<string, string> = { queue: WATCH_LATER_QUEUE, pos: String(orderIndex) };
    if (shuffleSeed) query.shuffle = String(shuffleSeed);
    if (item.start !== null) query.t = String(Math.floor(item.start));
    return query;
}

/** Whether a watch page query plays the watch later queue. */
export function isWatchLaterQuery(query: Record<string, unknown>): boolean {
    return query.queue === WATCH_LATER_QUEUE;
}

/** The list with the element at `from` moved to `to` (indexes out of range: unchanged copy). */
export function moveListItem<T>(list: readonly T[], from: number, to: number): T[] {
    const next = [...list];
    if (from < 0 || from >= next.length || to < 0 || to >= next.length || from === to) return next;
    const [moved] = next.splice(from, 1);
    if (moved !== undefined) next.splice(to, 0, moved);
    return next;
}

/** Total play time of the queue items, in seconds. */
export function watchLaterTotalDuration(items: readonly PlaylistQueueItem[]): number {
    return items.reduce((sum, item) => sum + item.duration, 0);
}
