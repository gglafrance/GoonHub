import type { WatchLaterAddPosition, WatchLaterChange } from '~/types/watchLater';

/**
 * Watch later state of the signed-in user (docs/WATCH_LATER.md): which scenes and markers are
 * queued (the "in watch later" state of the cards and buttons) and how many items the queue
 * holds (nav badge). Loaded from GET /watch-later/ids, changed optimistically by the buttons,
 * and reloaded on the watch_later:changed SSE event (any tab or device) and on SSE
 * reconnection. `version` increases on every change: the queue page and the homepage widget
 * reload on it. Started by the header (HeaderLiveSources) for users with watch_later:use.
 */
export const useWatchLaterStore = defineStore('watchLater', () => {
    const sceneIds = ref<ReadonlySet<number>>(new Set());
    const markerIds = ref<ReadonlySet<number>>(new Set());
    const count = ref(0);
    const loaded = ref(false);
    const version = ref(0);

    let unsubscribe: (() => void) | null = null;
    let seq = 0;

    const perms = useMyPermissions();
    // Reading the queue needs scenes:view too; markers need watch_later:markers
    const canUse = computed(() => perms.has('watch_later:use') && perms.has('scenes:view'));
    const canQueueMarkers = computed(() => canUse.value && perms.has('watch_later:markers'));

    const hasScene = (id: number) => sceneIds.value.has(id);
    const hasMarker = (id: number) => markerIds.value.has(id);

    async function refresh() {
        if (!canUse.value) return;
        const mine = ++seq;
        try {
            const refs = await useApiWatchLater().fetchWatchLaterRefs();
            if (mine !== seq) return;
            sceneIds.value = new Set(refs.scene_ids);
            markerIds.value = new Set(refs.marker_ids);
            count.value = refs.count;
            // The first load is not a change (the page and the widget have just loaded)
            if (loaded.value) version.value++;
            loaded.value = true;
        } catch {
            // the cards keep the last known state
        }
    }

    /** Applies a local change right away (the server answer or the SSE event confirms it). */
    function applyLocal(kind: 'scene' | 'marker', ids: readonly number[], queued: boolean) {
        const current = kind === 'scene' ? sceneIds.value : markerIds.value;
        const next = new Set(current);
        let delta = 0;
        for (const id of ids) {
            if (queued && !next.has(id)) {
                next.add(id);
                delta++;
            } else if (!queued && next.delete(id)) {
                delta--;
            }
        }
        if (kind === 'scene') sceneIds.value = next;
        else markerIds.value = next;
        count.value = Math.max(0, count.value + delta);
        seq++;
        version.value++;
    }

    /** Queues scenes and markers (no position: the user's setting). Throws on failure. */
    async function add(
        items: { sceneIds?: number[]; markerIds?: number[] },
        position?: WatchLaterAddPosition,
    ): Promise<WatchLaterChange> {
        const scenes = items.sceneIds ?? [];
        const markers = items.markerIds ?? [];
        applyLocal('scene', scenes, true);
        applyLocal('marker', markers, true);
        try {
            return await useApiWatchLater().addToWatchLater(
                { sceneIds: scenes, markerIds: markers },
                position,
            );
        } catch (e) {
            await refresh();
            throw e;
        }
    }

    /** Takes scenes and markers out of the queue. Throws on failure. */
    async function remove(items: {
        sceneIds?: number[];
        markerIds?: number[];
    }): Promise<WatchLaterChange> {
        const scenes = items.sceneIds ?? [];
        const markers = items.markerIds ?? [];
        applyLocal('scene', scenes, false);
        applyLocal('marker', markers, false);
        try {
            return await useApiWatchLater().removeFromWatchLater({
                sceneIds: scenes,
                markerIds: markers,
            });
        } catch (e) {
            await refresh();
            throw e;
        }
    }

    /** Adds or removes one scene; returns whether it is queued afterwards. */
    async function toggleScene(id: number): Promise<boolean> {
        if (hasScene(id)) {
            await remove({ sceneIds: [id] });
            return false;
        }
        await add({ sceneIds: [id] });
        return true;
    }

    /** Adds or removes one marker; returns whether it is queued afterwards. */
    async function toggleMarker(id: number): Promise<boolean> {
        if (hasMarker(id)) {
            await remove({ markerIds: [id] });
            return false;
        }
        await add({ markerIds: [id] });
        return true;
    }

    /** Loads the state and follows its changes (idempotent). */
    function start() {
        if (unsubscribe || !import.meta.client) return;
        unsubscribe = onSSEEvent(WATCH_LATER_SSE_EVENT, () => refresh());
        refresh();
    }

    function stop() {
        unsubscribe?.();
        unsubscribe = null;
        seq++;
        sceneIds.value = new Set();
        markerIds.value = new Set();
        count.value = 0;
        loaded.value = false;
    }

    return {
        sceneIds,
        markerIds,
        count,
        loaded,
        version,
        canUse,
        canQueueMarkers,
        hasScene,
        hasMarker,
        refresh,
        add,
        remove,
        toggleScene,
        toggleMarker,
        start,
        stop,
    };
});
