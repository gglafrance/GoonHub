import type { SavedMosaic } from '~/types/mosaic';
import type { MosaicState } from '~/utils/mosaicCollections';

// Delay before a change is saved (volume sliders move many times per second)
const SAVE_DELAY_MS = 600;

export type MosaicSyncStatus = 'loading' | 'saved' | 'saving' | 'error' | 'missing';

/**
 * Keeps a saved mosaic (pages/mosaic/[uuid].vue, docs/MOSAIC.md "Saved mosaics") on the server:
 * loads it, saves the page's changes (tiles, order, sound, master volume, big tile, name) a
 * moment after the last one with the version they were made on, and follows the changes made
 * elsewhere (another tab adding a tile from "Add to mosaic", another device) through the
 * mosaic:changed event. A change made meanwhile on both sides is merged
 * (rebaseMosaicState): the tiles that did not change keep playing.
 */
export const useMosaicServerSync = (mosaic: ReturnType<typeof useMosaic>, uuid: string) => {
    const api = useApiMosaics();
    const store = useMosaicsStore();
    const jobStatusStore = useJobStatusStore();

    const status = ref<MosaicSyncStatus>('loading');
    const errorText = ref('');
    const name = ref('');
    // Set when the mosaic was changed elsewhere (the page shows a short notice)
    const changedElsewhere = ref(0);
    let version = 0;
    // Last state both the page and the server agree on
    let base: MosaicState | null = null;
    let saveTimer: ReturnType<typeof setTimeout> | null = null;
    let chain: Promise<void> = Promise.resolve();
    let disposed = false;

    const local = (): MosaicState => ({ name: name.value, ...mosaic.snapshot() });

    const adopt = (m: SavedMosaic) => {
        version = m.version;
        base = savedMosaicState(m);
        store.upsert(m);
    };

    const apply = (state: MosaicState) => {
        name.value = state.name;
        mosaic.applyState(state);
    };

    /** Runs the sync steps one after the other (a save never races a reload). */
    const enqueue = (step: () => Promise<void>) => {
        chain = chain.then(() => (disposed ? undefined : step())).catch(() => {});
        return chain;
    };

    const fail = (e: unknown, fallback: string) => {
        const st = (e as { status?: number } | null)?.status;
        if (st === 404) {
            status.value = 'missing';
            return;
        }
        status.value = 'error';
        errorText.value = e instanceof Error && e.message ? e.message : fallback;
    };

    /** Reads the saved mosaic and merges the page's unsaved changes into it. */
    const syncFromServer = async () => {
        if (!base) return;
        let m: SavedMosaic;
        try {
            m = await api.fetchMosaic(uuid);
        } catch (e) {
            fail(e, 'Failed to reload the mosaic');
            return;
        }
        if (m.version === version) return;
        const server = savedMosaicState(m);
        const merged = rebaseMosaicState(base, local(), server);
        adopt(m);
        changedElsewhere.value++;
        apply(merged);
        if (!sameMosaicState(merged, server)) await save();
        else status.value = 'saved';
    };

    const save = async (attempt = 0): Promise<void> => {
        if (!base || status.value === 'missing') return;
        const sent = local();
        if (sameMosaicState(sent, base)) {
            if (status.value === 'saving') status.value = 'saved';
            return;
        }
        status.value = 'saving';
        try {
            adopt(await api.updateMosaic(uuid, mosaicStateBody(sent, version)));
            status.value = 'saved';
            errorText.value = '';
        } catch (e) {
            if (isMosaicVersionConflict(e) && attempt < 3) {
                await syncFromServer();
                if (!sameMosaicState(local(), base)) await save(attempt + 1);
                return;
            }
            fail(e, 'Failed to save the mosaic');
        }
    };

    const schedule = () => {
        if (saveTimer) clearTimeout(saveTimer);
        saveTimer = setTimeout(() => {
            saveTimer = null;
            void enqueue(() => save());
        }, SAVE_DELAY_MS);
    };

    /** Saves the pending change now (leaving the page). */
    const flush = () => {
        if (!saveTimer) return;
        clearTimeout(saveTimer);
        saveTimer = null;
        void enqueue(() => save());
    };

    const load = async () => {
        status.value = 'loading';
        try {
            const m = await api.fetchMosaic(uuid);
            adopt(m);
            apply(base!);
            status.value = 'saved';
            api.markMosaicOpened(uuid).catch(() => {});
        } catch (e) {
            fail(e, 'Failed to load the mosaic');
        }
    };

    /** Saves the current state again after an error. */
    const retry = () => {
        if (status.value === 'missing') return;
        if (!base) void load();
        else void enqueue(() => save());
    };

    // Changes of the page: saved a moment after the last one
    const signature = computed(() => JSON.stringify(mosaicStateBody(local(), 0)));
    watch(signature, () => {
        if (base && status.value !== 'missing') schedule();
    });

    let unsubscribe: (() => void) | null = null;
    onMounted(() => {
        unsubscribe = onSSEEvent(MOSAIC_SSE_EVENT, (e) => {
            const change = parseMosaicChanged(e.data);
            if (!change || change.uuid !== uuid) return;
            if (change.what === 'deleted') {
                status.value = 'missing';
                return;
            }
            if (change.version > version) {
                // the merge saves the pending local change too
                if (saveTimer) clearTimeout(saveTimer);
                saveTimer = null;
                void enqueue(syncFromServer);
            }
        });
        window.addEventListener('pagehide', flush);
        void load();
    });
    // Events may have been missed while the stream was down
    watch(
        () => jobStatusStore.lastReconnectedAt,
        () => void enqueue(syncFromServer),
    );
    onBeforeUnmount(() => {
        // the pending change is still saved (not the reloads: the page is gone)
        if (saveTimer) {
            clearTimeout(saveTimer);
            saveTimer = null;
            chain = chain.then(() => save()).catch(() => {});
        }
        disposed = true;
        unsubscribe?.();
        window.removeEventListener('pagehide', flush);
    });

    return {
        status,
        errorText,
        name,
        changedElsewhere,
        retry,
        flush,
        rename: (next: string) => {
            const n = next.trim();
            if (n) name.value = n;
        },
    };
};
