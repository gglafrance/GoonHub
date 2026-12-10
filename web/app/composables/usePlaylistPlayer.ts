import type { PlaylistDetail } from '~/types/playlist';
import type { PlaylistAutoAdvance } from '~/types/settings';
import type { PlayQueueHeader, PlaylistQueueItem } from '~/utils/playlistQueue';

// Mulberry32 seeded PRNG — deterministic random from a 32-bit seed
function mulberry32(seed: number): () => number {
    return () => {
        seed |= 0;
        seed = (seed + 0x6d2b79f5) | 0;
        let t = Math.imul(seed ^ (seed >>> 15), 1 | seed);
        t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
        return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
    };
}

export function seededShuffle(length: number, seed: number): number[] {
    const rng = mulberry32(seed);
    const indices = Array.from({ length }, (_, i) => i);
    for (let i = indices.length - 1; i > 0; i--) {
        const j = Math.floor(rng() * (i + 1));
        const a = indices[i];
        const b = indices[j];
        if (a === undefined || b === undefined) continue;
        indices[i] = b;
        indices[j] = a;
    }
    return indices;
}

// Play order of a playlist (scenes or markers, see utils/playlistQueue), or of another queue of
// items (Watch later, loadQueue): current item, next/previous, shuffle and the auto-advance
// countdown
export const usePlaylistPlayer = () => {
    const settingsStore = useSettingsStore();
    const api = useApiPlaylists();

    const playlist = ref<PlaylistDetail | null>(null);
    // A queue that is not a playlist (Watch later): its items and header, no resume point saved
    const queue = shallowRef<{ header: PlayQueueHeader; items: PlaylistQueueItem[] } | null>(null);
    const currentIndex = ref(0);
    const isShuffled = ref(false);
    const shuffleOrder = ref<number[]>([]);
    // Loop: the last item is followed by the first (the playlist page player)
    const loop = ref(false);
    const showCountdown = ref(false);
    const countdownRemaining = ref(0);
    const isLoading = ref(false);

    let countdownTimer: ReturnType<typeof setInterval> | null = null;
    let onNavigateCallback: ((entry: PlaylistQueueItem, index: number) => void) | null = null;

    // Queue items in playlist order (scenes, or markers with their range)
    const items = computed<PlaylistQueueItem[]>(() => {
        if (queue.value) return queue.value.items;
        return playlist.value ? playlistQueueItems(playlist.value) : [];
    });
    const isMarkerPlaylist = computed(() => playlist.value?.kind === 'markers');
    const hasQueue = computed(() => !!playlist.value || !!queue.value);
    // Name, link and icon of what is played (the queue panels of the watch page)
    const header = computed<PlayQueueHeader | null>(() => {
        if (queue.value) return queue.value.header;
        if (!playlist.value) return null;
        return {
            name: playlist.value.name,
            to: `/playlists/${playlist.value.uuid}`,
            icon: playlist.value.kind === 'markers' ? 'heroicons:bookmark' : null,
        };
    });

    const effectiveOrder = computed<number[]>(() => {
        if (!hasQueue.value) return [];
        const len = items.value.length;
        if (isShuffled.value && shuffleOrder.value.length === len) {
            return shuffleOrder.value;
        }
        return Array.from({ length: len }, (_, i) => i);
    });

    const itemAt = (orderIndex: number): PlaylistQueueItem | null => {
        const idx = effectiveOrder.value[orderIndex];
        if (idx === undefined) return null;
        return items.value[idx] ?? null;
    };

    // Order index after the current one (the first one again at the end when looping)
    const nextIndex = computed<number | null>(() =>
        nextOrderIndex(currentIndex.value, effectiveOrder.value.length, loop.value),
    );

    const currentItem = computed<PlaylistQueueItem | null>(() => itemAt(currentIndex.value));
    const nextItem = computed<PlaylistQueueItem | null>(() =>
        nextIndex.value === null ? null : itemAt(nextIndex.value),
    );
    const previousItem = computed<PlaylistQueueItem | null>(() =>
        currentIndex.value > 0 ? itemAt(currentIndex.value - 1) : null,
    );

    const hasNext = computed(() => nextIndex.value !== null);
    const hasPrevious = computed(() => currentIndex.value > 0);

    const autoAdvanceMode = computed<PlaylistAutoAdvance>(
        () => settingsStore.settings?.playlist_auto_advance ?? 'countdown',
    );
    const countdownSeconds = computed(
        () => settingsStore.settings?.playlist_countdown_seconds ?? 5,
    );

    const loadPlaylist = async (uuid: string, startIndex = 0) => {
        isLoading.value = true;
        try {
            const detail = await api.fetchPlaylist(uuid);
            queue.value = null;
            playlist.value = detail;
            currentIndex.value = startIndex;
            isShuffled.value = false;
            shuffleOrder.value = [];
        } finally {
            isLoading.value = false;
        }
    };

    // Items of the playlist as of the last setPlaylist: the current index points into them
    // until the next call, even when the playlist object was edited in place meanwhile
    let snapshot: PlaylistQueueItem[] = [];

    /**
     * Plays a playlist already loaded (the playlist page); call it again each time its items
     * change. A new version of the same playlist (reordered, items removed) keeps the item being
     * played when it is still there, and the shuffle (redrawn when the item count changed).
     */
    const setPlaylist = (detail: PlaylistDetail) => {
        const previous = playlist.value;
        const prevOrder =
            isShuffled.value && shuffleOrder.value.length === snapshot.length
                ? shuffleOrder.value
                : null;
        const keepKey = itemKeyAt(snapshot, prevOrder, currentIndex.value);
        const next = playlistQueueItems(detail);
        snapshot = next;
        queue.value = null;
        playlist.value = detail;
        if (!previous || previous.uuid !== detail.uuid) {
            currentIndex.value = 0;
            isShuffled.value = false;
            shuffleOrder.value = [];
            return;
        }
        if (isShuffled.value && shuffleOrder.value.length !== next.length) {
            shuffleOrder.value = seededShuffle(next.length, shuffleSeed.value || 1);
        }
        const orderIndex = orderIndexOfKey(next, effectiveOrder.value, keepKey);
        currentIndex.value =
            orderIndex >= 0
                ? orderIndex
                : Math.min(currentIndex.value, Math.max(0, next.length - 1));
    };

    /** Plays a queue that is not a playlist (Watch later), from startIndex. */
    const loadQueue = (
        next: { header: PlayQueueHeader; items: PlaylistQueueItem[] },
        startIndex = 0,
    ) => {
        playlist.value = null;
        queue.value = next;
        currentIndex.value = startIndex;
        isShuffled.value = false;
        shuffleOrder.value = [];
    };

    const goToNext = (): PlaylistQueueItem | null => {
        if (nextIndex.value === null) return null;
        currentIndex.value = nextIndex.value;
        cancelCountdown();
        return currentItem.value;
    };

    const goToPrevious = (): PlaylistQueueItem | null => {
        if (!hasPrevious.value) return null;
        currentIndex.value--;
        cancelCountdown();
        return currentItem.value;
    };

    const goToItem = (index: number): PlaylistQueueItem | null => {
        if (!hasQueue.value || index < 0 || index >= effectiveOrder.value.length) return null;
        currentIndex.value = index;
        cancelCountdown();
        return currentItem.value;
    };

    const shuffleSeed = ref<number>(0);

    const shuffleWithSeed = (seed: number, startIndex = 0) => {
        if (!hasQueue.value) return;
        shuffleSeed.value = seed;
        shuffleOrder.value = seededShuffle(items.value.length, seed);
        isShuffled.value = true;
        currentIndex.value = startIndex;
    };

    const shuffle = () => {
        const seed = Math.floor(Math.random() * 0xffffffff);
        shuffleWithSeed(seed);
    };

    const unshuffle = () => {
        isShuffled.value = false;
        shuffleOrder.value = [];
        shuffleSeed.value = 0;
    };

    const startCountdown = () => {
        if (!hasNext.value) return;
        cancelCountdown();
        countdownRemaining.value = countdownSeconds.value;
        showCountdown.value = true;

        countdownTimer = setInterval(() => {
            countdownRemaining.value--;
            if (countdownRemaining.value <= 0) {
                cancelCountdown();
                const entry = goToNext();
                if (entry && onNavigateCallback) {
                    onNavigateCallback(entry, currentIndex.value);
                }
            }
        }, 1000);
    };

    const cancelCountdown = () => {
        showCountdown.value = false;
        countdownRemaining.value = 0;
        if (countdownTimer) {
            clearInterval(countdownTimer);
            countdownTimer = null;
        }
    };

    // End of the current item. A scene follows the auto-advance setting; a marker range goes on
    // to the next item at once (a countdown between short clips would break the compilation),
    // unless the setting is manual. A marker without an end (Watch later) plays like a scene.
    const onSceneEnd = (): PlaylistQueueItem | null => {
        if (!hasNext.value) return null;

        if (currentItem.value?.end != null) {
            return autoAdvanceMode.value === 'manual' ? null : goToNext();
        }

        switch (autoAdvanceMode.value) {
            case 'instant':
                return goToNext();
            case 'countdown':
                startCountdown();
                return null;
            case 'manual':
            default:
                return null;
        }
    };

    const onNavigate = (cb: (entry: PlaylistQueueItem, index: number) => void) => {
        onNavigateCallback = cb;
    };

    // Resume point of the playlist: the item played (its marker in a marker playlist) and the
    // time in its scene
    const saveProgress = async (item: PlaylistQueueItem, positionS: number) => {
        if (!playlist.value) return;
        try {
            await api.updateProgress(
                playlist.value.uuid,
                item.sceneId,
                Math.max(0, positionS),
                item.markerId ?? undefined,
            );
        } catch {
            // Non-critical
        }
    };

    onUnmounted(() => {
        cancelCountdown();
    });

    return {
        playlist,
        header,
        loop,
        hasQueue,
        currentIndex,
        isShuffled,
        shuffleSeed,
        showCountdown,
        countdownRemaining,
        isLoading,
        items,
        isMarkerPlaylist,
        currentItem,
        nextItem,
        nextIndex,
        previousItem,
        hasNext,
        hasPrevious,
        effectiveOrder,
        loadPlaylist,
        setPlaylist,
        loadQueue,
        goToNext,
        goToPrevious,
        goToItem,
        shuffle,
        shuffleWithSeed,
        unshuffle,
        startCountdown,
        cancelCountdown,
        onSceneEnd,
        onNavigate,
        saveProgress,
    };
};
