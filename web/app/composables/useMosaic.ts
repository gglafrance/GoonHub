import type { Scene } from '~/types/scene';
import type { MarkerWithScene } from '~/types/marker';
import type { MosaicAudio, MosaicRange, MosaicSource, MosaicTile } from '~/utils/mosaic';
import type { MosaicState } from '~/utils/mosaicCollections';
import type { MosaicLayoutMode } from '~/utils/mosaicLayout';

/** What a tile shows once its source is resolved for the viewer. */
export interface MosaicTileInfo {
    status: 'loading' | 'ready' | 'error';
    scene: Scene | null;
    /** Range a marker or range tile loops over (null: the whole scene) */
    range: MosaicRange | null;
    title: string;
    /** Label and color of a marker tile */
    label: string | null;
    color: string | null;
    error: string;
}

const loadingInfo = (): MosaicTileInfo => ({
    status: 'loading',
    scene: null,
    range: null,
    title: '',
    label: null,
    color: null,
    error: '',
});

/**
 * State of a mosaic (docs/MOSAIC.md): the tiles in order with their sound, the master volume
 * and the focused tile, and the sources resolved for the viewer (a scene or marker the user
 * can't see is an error tile, the API answering as for any other page). Where the state is kept
 * is up to the page: the URL of a draft (useMosaicUrlState), the server for a saved mosaic
 * (useMosaicServerSync), both through snapshot() and applyState().
 */
export const useMosaic = () => {
    const { fetchScene } = useApiScenes();
    const { fetchAllMarkers } = useApiMarkers();

    const tiles = ref<MosaicTile[]>([]);
    const master = ref(1);
    // smart: every video as big as possible; grid: uniform cells (utils/mosaicLayout.ts)
    const layout = ref<MosaicLayoutMode>(MOSAIC_LAYOUT_DEFAULT);
    const focusUid = ref<number | null>(null);
    const infos = reactive(new Map<string, MosaicTileInfo>());
    // Mix before "mute all" or a solo, restored by toggling them back
    let mixSnapshot: Map<number, MosaicAudio> | null = null;
    let nextUid = 0;

    const focusIndex = computed(() =>
        focusUid.value === null ? -1 : tiles.value.findIndex((t) => t.uid === focusUid.value),
    );
    const full = computed(() => tiles.value.length >= MOSAIC_MAX_TILES);
    const audios = computed(() => tiles.value.map((t) => t.audio));
    const anyAudible = computed(() => audios.value.some((a) => isAudible(a, master.value)));
    const allAudible = computed(
        () => audios.value.length > 0 && audios.value.every((a) => isAudible(a, master.value)),
    );

    const info = (tile: MosaicTile): MosaicTileInfo =>
        infos.get(mosaicSourceKey(tile.source)) ?? loadingInfo();

    // Sources

    const scenePromises = new Map<number, Promise<Scene>>();
    const sceneOf = (id: number) => {
        let p = scenePromises.get(id);
        if (!p) {
            p = fetchScene(id) as Promise<Scene>;
            // a failed request may be tried again (another add, a reload of the tile)
            p.catch(() => scenePromises.delete(id));
            scenePromises.set(id, p);
        }
        return p;
    };

    const fail = (key: string, error: string) =>
        infos.set(key, { ...loadingInfo(), status: 'error', error });

    const errorText = (e: unknown, what: string) => {
        const status = (e as { status?: number } | null)?.status;
        if (status === 404 || status === 403) return `${what} not found or not available`;
        return e instanceof Error ? e.message : `Failed to load the ${what.toLowerCase()}`;
    };

    const resolveScene = async (key: string, sceneId: number, range: MosaicRange | null) => {
        try {
            const scene = await sceneOf(sceneId);
            const r = range && scene.duration > 0 && range.start >= scene.duration ? null : range;
            infos.set(key, {
                ...loadingInfo(),
                status: 'ready',
                scene,
                range: r ? { start: r.start, end: Math.min(r.end, scene.duration || r.end) } : null,
                title: scene.title || `Scene ${scene.id}`,
            });
        } catch (e: unknown) {
            fail(key, errorText(e, 'Scene'));
        }
    };

    const resolveMarker = async (key: string, marker: MarkerWithScene) => {
        try {
            const scene = await sceneOf(marker.scene_id);
            infos.set(key, {
                ...loadingInfo(),
                status: 'ready',
                scene,
                range: markerPlayRange(marker.timestamp, marker.end_timestamp, scene.duration),
                title: scene.title || marker.scene_title || `Scene ${scene.id}`,
                label: marker.label || 'Marker',
                color: marker.color || null,
            });
        } catch (e: unknown) {
            fail(key, errorText(e, 'Scene'));
        }
    };

    // Markers picked in the page are known already: no request to find them again
    const knownMarkers = new Map<number, MarkerWithScene>();

    /** Resolves the sources not resolved yet. */
    const resolve = async () => {
        const markerIds: number[] = [];
        for (const tile of tiles.value) {
            const key = mosaicSourceKey(tile.source);
            if (infos.has(key)) continue;
            infos.set(key, loadingInfo());
            const s = tile.source;
            if (s.kind === 'scene') void resolveScene(key, s.sceneId, null);
            else if (s.kind === 'range')
                void resolveScene(key, s.sceneId, { start: s.start, end: s.end });
            else if (knownMarkers.has(s.markerId))
                void resolveMarker(key, knownMarkers.get(s.markerId)!);
            else markerIds.push(s.markerId);
        }
        if (markerIds.length === 0) return;
        try {
            // Only the markers the user sees come back (own and shared, on live scenes)
            const res = await fetchAllMarkers(1, markerIds.length, 'label_asc', {
                ids: markerIds.join(','),
                live_only: 'true',
            });
            const found = new Map(res.data.map((m) => [m.id, m]));
            for (const id of markerIds) {
                const key = mosaicSourceKey({ kind: 'marker', markerId: id });
                const marker = found.get(id);
                if (!marker) {
                    fail(key, 'Marker not found or not available');
                    continue;
                }
                knownMarkers.set(id, marker);
                void resolveMarker(key, marker);
            }
        } catch (e: unknown) {
            for (const id of markerIds) {
                fail(mosaicSourceKey({ kind: 'marker', markerId: id }), errorText(e, 'Marker'));
            }
        }
    };

    /** Loads a failed tile again. */
    const reloadTile = (tile: MosaicTile) => {
        const key = mosaicSourceKey(tile.source);
        if (infos.get(key)?.status !== 'error') return;
        infos.delete(key);
        void resolve();
    };

    // Whole state (the URL of a draft, the server copy of a saved mosaic)

    /** The state as saved (tiles in order with their sound, master volume, big tile). */
    const snapshot = (): Omit<MosaicState, 'name'> => ({
        sources: tiles.value.map((t) => t.source),
        audios: tiles.value.map((t) => ({ ...t.audio })),
        master: master.value,
        focus: focusIndex.value,
        layout: layout.value,
    });

    /**
     * Replaces the whole state (invalid sources and duplicates dropped, at most
     * MOSAIC_MAX_TILES). Tiles whose source did not change keep their element: they go on
     * playing without a reload.
     */
    const applyState = (state: Omit<MosaicState, 'name'>) => {
        const previous = new Map(tiles.value.map((t) => [mosaicSourceKey(t.source), t.uid]));
        const seen = new Set<string>();
        const next: MosaicTile[] = [];
        state.sources.forEach((source, i) => {
            const key = mosaicSourceKey(source);
            if (seen.has(key) || next.length >= MOSAIC_MAX_TILES) return;
            seen.add(key);
            next.push({
                uid: previous.get(key) ?? ++nextUid,
                source,
                audio: { ...(state.audios[i] ?? newTileAudio(next.length)) },
            });
        });
        const focusKey =
            state.focus >= 0 && state.sources[state.focus]
                ? mosaicSourceKey(state.sources[state.focus]!)
                : null;
        tiles.value = next;
        master.value = Math.min(1, Math.max(0, state.master));
        layout.value = normalizeMosaicLayout(state.layout);
        const focused = focusKey ? next.find((t) => mosaicSourceKey(t.source) === focusKey) : null;
        focusUid.value = focused ? focused.uid : null;
        void resolve();
    };

    // Tiles

    const keys = () => new Set(tiles.value.map((t) => mosaicSourceKey(t.source)));

    /** Adds sources (duplicates and those over the cap left out); returns how many were added. */
    const add = (sources: readonly MosaicSource[], markers: readonly MarkerWithScene[] = []) => {
        for (const m of markers) knownMarkers.set(m.id, m);
        const present = keys();
        let added = 0;
        for (const source of sources) {
            const key = mosaicSourceKey(source);
            if (present.has(key) || tiles.value.length >= MOSAIC_MAX_TILES) continue;
            present.add(key);
            tiles.value.push({ uid: ++nextUid, source, audio: newTileAudio(tiles.value.length) });
            added++;
        }
        void resolve();
        return added;
    };

    /** Replaces the source of a tile (its sound stays). */
    const replace = (uid: number, source: MosaicSource, marker?: MarkerWithScene) => {
        if (marker) knownMarkers.set(marker.id, marker);
        const index = tiles.value.findIndex((t) => t.uid === uid);
        if (index < 0) return;
        const key = mosaicSourceKey(source);
        if (tiles.value.some((t, i) => i !== index && mosaicSourceKey(t.source) === key)) return;
        tiles.value[index] = { uid: ++nextUid, source, audio: tiles.value[index]!.audio };
        if (focusUid.value === uid) focusUid.value = tiles.value[index]!.uid;
        void resolve();
    };

    const remove = (uid: number) => {
        tiles.value = tiles.value.filter((t) => t.uid !== uid);
        if (focusUid.value === uid) focusUid.value = null;
    };

    const clear = () => {
        tiles.value = [];
        focusUid.value = null;
        mixSnapshot = null;
    };

    /** Shuffles the places of the tiles (each keeps its sound). */
    const shuffle = () => {
        tiles.value = shuffled(tiles.value);
    };

    const toggleFocus = (uid: number) => {
        focusUid.value = focusUid.value === uid ? null : uid;
    };

    // Sound

    const setAudio = (uid: number, audio: MosaicAudio) => {
        const tile = tiles.value.find((t) => t.uid === uid);
        if (tile)
            tile.audio = { volume: Math.min(1, Math.max(0, audio.volume)), muted: audio.muted };
    };

    const takeSnapshot = () => {
        mixSnapshot = new Map(tiles.value.map((t) => [t.uid, { ...t.audio }]));
    };

    const restoreSnapshot = () => {
        const snap = mixSnapshot;
        mixSnapshot = null;
        if (!snap) return false;
        for (const tile of tiles.value) {
            const saved = snap.get(tile.uid);
            if (saved) tile.audio = { ...saved };
        }
        return true;
    };

    const applyMix = (next: MosaicAudio[]) => {
        tiles.value.forEach((tile, i) => {
            tile.audio = next[i]!;
        });
    };

    /** Mutes every tile (the mix is remembered), or brings the remembered mix back. */
    const toggleMuteAll = () => {
        if (anyAudible.value) {
            takeSnapshot();
            applyMix(muteAll(audios.value));
            return;
        }
        if (!restoreSnapshot()) applyMix(unmuteAll(audios.value));
        if (master.value === 0) master.value = 1;
    };

    const setAllMuted = (muted: boolean) => {
        if (muted) {
            if (anyAudible.value) takeSnapshot();
            applyMix(muteAll(audios.value));
        } else {
            mixSnapshot = null;
            applyMix(unmuteAll(audios.value));
            if (master.value === 0) master.value = 1;
        }
    };

    const isSoloTile = (uid: number) =>
        isSolo(
            audios.value,
            tiles.value.findIndex((t) => t.uid === uid),
            master.value,
        );

    /** Only this tile is heard; again: the previous mix comes back. */
    const toggleSolo = (uid: number) => {
        const index = tiles.value.findIndex((t) => t.uid === uid);
        if (index < 0) return;
        if (isSolo(audios.value, index, master.value) && restoreSnapshot()) return;
        takeSnapshot();
        applyMix(soloMix(audios.value, index));
        if (master.value === 0) master.value = 1;
    };

    return {
        tiles,
        master,
        layout,
        snapshot,
        applyState,
        focusUid,
        focusIndex,
        full,
        anyAudible,
        allAudible,
        info,
        reloadTile,
        add,
        replace,
        remove,
        clear,
        shuffle,
        toggleFocus,
        setAudio,
        toggleMuteAll,
        setAllMuted,
        isSoloTile,
        toggleSolo,
    };
};
