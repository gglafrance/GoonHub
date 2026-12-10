import type { SavedMosaic } from '~/types/mosaic';
import type { MosaicSource } from '~/utils/mosaic';

export interface MosaicToast {
    id: number;
    text: string;
    /** Name of the mosaic, shown in bold after the text */
    name: string;
    /** Page of the mosaic ("Open"), null for an error */
    to: string | null;
    error: boolean;
    /** A button of the toast (e.g. Undo of the O all), run once then the toast goes */
    action: { label: string; run: () => void } | null;
    /** Icon of the toast (default: the mosaic one) */
    icon: string | null;
}

/**
 * Saved mosaics of the signed-in user (docs/MOSAIC.md): the list behind the hub and the "Add to
 * mosaic" menus (loaded on first use, most recently used first), the adds of the menus and their
 * toasts ("Added to X", Open). Kept up to date by the mosaic:changed SSE event (any tab or
 * device) once loaded. Started by the header (HeaderLiveSources) for users with mosaic:save.
 */
export const useMosaicsStore = defineStore('mosaics', () => {
    const mosaics = ref<SavedMosaic[]>([]);
    const loaded = ref(false);
    const loading = ref(false);
    const error = ref('');
    const maxPerUser = ref(0);
    const maxTiles = ref(MOSAIC_MAX_TILES);
    const toasts = ref<MosaicToast[]>([]);

    const perms = useMyPermissions();
    // Saved mosaics need scenes:view too (the tiles are checked against what the user sees)
    const canSave = computed(
        () => perms.has('mosaic:use') && perms.has('mosaic:save') && perms.has('scenes:view'),
    );
    const canUse = computed(() => perms.has('mosaic:use'));
    const atLimit = computed(
        () => maxPerUser.value > 0 && mosaics.value.length >= maxPerUser.value,
    );
    const sorted = computed(() => sortMosaicsByUse(mosaics.value));

    let unsubscribe: (() => void) | null = null;
    let refreshTimer: ReturnType<typeof setTimeout> | null = null;
    let seq = 0;
    let toastSeq = 0;
    let pending: Promise<void> | null = null;

    async function refresh() {
        if (!canSave.value) return;
        const mine = ++seq;
        loading.value = true;
        try {
            const list = await useApiMosaics().fetchMosaics();
            if (mine !== seq) return;
            mosaics.value = list.mosaics;
            maxPerUser.value = list.max_per_user;
            maxTiles.value = list.max_tiles || MOSAIC_MAX_TILES;
            loaded.value = true;
            error.value = '';
        } catch (e) {
            if (mine === seq) error.value = e instanceof Error ? e.message : 'Failed to load';
        } finally {
            if (mine === seq) loading.value = false;
        }
    }

    /** Loads the list once (the menus call it when they open). */
    function ensureLoaded(): Promise<void> {
        if (loaded.value) return Promise.resolve();
        if (!pending) pending = refresh().finally(() => (pending = null));
        return pending;
    }

    /** Puts a mosaic the API returned in the list (or replaces it). */
    function upsert(m: SavedMosaic) {
        const i = mosaics.value.findIndex((x) => x.uuid === m.uuid);
        if (i < 0) mosaics.value = [m, ...mosaics.value];
        else if (mosaics.value[i]!.version <= m.version) {
            const next = [...mosaics.value];
            next[i] = m;
            mosaics.value = next;
        }
    }

    function forget(uuid: string) {
        mosaics.value = mosaics.value.filter((m) => m.uuid !== uuid);
    }

    function dismissToast(id: number) {
        toasts.value = toasts.value.filter((t) => t.id !== id);
    }

    function toast(text: string, name: string, to: string | null, isError = false) {
        const t: MosaicToast = {
            id: ++toastSeq,
            text,
            name,
            to,
            error: isError,
            action: null,
            icon: null,
        };
        toasts.value = [...toasts.value.slice(-2), t];
        setTimeout(() => dismissToast(t.id), 6000);
    }

    /** A toast of the mosaic page (the O all), optionally with a button (Undo). */
    function notify(
        text: string,
        options: {
            error?: boolean;
            icon?: string;
            action?: { label: string; run: () => void };
            durationMs?: number;
        } = {},
    ) {
        const t: MosaicToast = {
            id: ++toastSeq,
            text,
            name: '',
            to: null,
            error: options.error ?? false,
            action: options.action ?? null,
            icon: options.icon ?? null,
        };
        toasts.value = [...toasts.value.slice(-2), t];
        setTimeout(() => dismissToast(t.id), options.durationMs ?? 6000);
    }

    const errorText = (e: unknown, fallback: string) => {
        if (isMosaicFullError(e)) return `This mosaic is full (${maxTiles.value} tiles)`;
        if (isMosaicLimitError(e)) return 'You have reached the maximum number of mosaics';
        return e instanceof Error && e.message ? e.message : fallback;
    };

    /** Adds sources to a mosaic; toasts the result. Returns whether something was added. */
    async function addTo(uuid: string, sources: readonly MosaicSource[]): Promise<boolean> {
        const name = mosaics.value.find((m) => m.uuid === uuid)?.name ?? 'the mosaic';
        try {
            const res = await useApiMosaics().addMosaicTiles(
                uuid,
                sources.map((s) => sourceTileInput(s)),
            );
            upsert(res.mosaic);
            if (res.added > 0) toast('Added to', res.mosaic.name, mosaicPath(uuid));
            else toast('Already in', res.mosaic.name, mosaicPath(uuid));
            return res.added > 0;
        } catch (e) {
            toast(errorText(e, 'Failed to add to the mosaic'), name, null, true);
            await refresh();
            return false;
        }
    }

    /** Creates a mosaic (with first tiles); toasts it. Returns it, null on failure. */
    async function create(
        sources: readonly MosaicSource[] = [],
        name = '',
        quiet = false,
    ): Promise<SavedMosaic | null> {
        try {
            const m = await useApiMosaics().createMosaic({
                name,
                tiles: sources.map((s) => sourceTileInput(s)),
            });
            upsert(m);
            if (!quiet) toast('Created', m.name, mosaicPath(m.uuid));
            return m;
        } catch (e) {
            toast(errorText(e, 'Failed to create the mosaic'), name, null, true);
            return null;
        }
    }

    async function rename(m: SavedMosaic, name: string): Promise<boolean> {
        try {
            upsert(
                await useApiMosaics().updateMosaic(m.uuid, { expected_version: m.version, name }),
            );
            return true;
        } catch (e) {
            if (isMosaicVersionConflict(e)) {
                // changed elsewhere meanwhile: rename the current version
                try {
                    const fresh = await useApiMosaics().fetchMosaic(m.uuid);
                    upsert(
                        await useApiMosaics().updateMosaic(m.uuid, {
                            expected_version: fresh.version,
                            name,
                        }),
                    );
                    return true;
                } catch {
                    // fall through
                }
            }
            toast(errorText(e, 'Failed to rename the mosaic'), m.name, null, true);
            return false;
        }
    }

    async function duplicate(m: SavedMosaic): Promise<SavedMosaic | null> {
        try {
            const copy = await useApiMosaics().duplicateMosaic(m.uuid);
            upsert(copy);
            return copy;
        } catch (e) {
            toast(errorText(e, 'Failed to duplicate the mosaic'), m.name, null, true);
            return null;
        }
    }

    async function remove(m: SavedMosaic): Promise<boolean> {
        try {
            await useApiMosaics().deleteMosaic(m.uuid);
            forget(m.uuid);
            return true;
        } catch (e) {
            toast(errorText(e, 'Failed to delete the mosaic'), m.name, null, true);
            return false;
        }
    }

    /** Follows the changes made in other tabs and devices (idempotent). */
    function start() {
        if (unsubscribe || !import.meta.client) return;
        unsubscribe = onSSEEvent(MOSAIC_SSE_EVENT, (e) => {
            const change = parseMosaicChanged(e.data);
            if (!change || !loaded.value) return;
            if (change.what === 'deleted') {
                forget(change.uuid);
                return;
            }
            if (refreshTimer) clearTimeout(refreshTimer);
            refreshTimer = setTimeout(() => {
                refreshTimer = null;
                void refresh();
            }, 300);
        });
    }

    function stop() {
        unsubscribe?.();
        unsubscribe = null;
        if (refreshTimer) clearTimeout(refreshTimer);
        refreshTimer = null;
        seq++;
        mosaics.value = [];
        loaded.value = false;
        toasts.value = [];
    }

    return {
        mosaics,
        sorted,
        loaded,
        loading,
        error,
        maxPerUser,
        maxTiles,
        toasts,
        canSave,
        canUse,
        atLimit,
        refresh,
        ensureLoaded,
        upsert,
        forget,
        dismissToast,
        notify,
        addTo,
        create,
        rename,
        duplicate,
        remove,
        start,
        stop,
        // reconnection: reload what is shown
        reconnected: () => {
            if (loaded.value) void refresh();
        },
    };
});
