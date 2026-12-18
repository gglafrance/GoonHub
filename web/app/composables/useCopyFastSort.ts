import type {
    CopyFastSortOthers,
    SceneCopyFilters,
    SceneCopyTotals,
    SceneWithCopies,
} from '~/types/duplicates';
import type { FastSortOption, FastSortStats } from '~/utils/copyFastSort';

// A decision waiting for its undo delay before it is sent
interface PendingKeep {
    id: number;
    scene: SceneWithCopies;
    option: FastSortOption;
    others: CopyFastSortOthers;
    timer: ReturnType<typeof setTimeout>;
    deadline: number;
}

// What Undo brings back, the most recent last
type UndoEntry = { kind: 'skip'; scene: SceneWithCopies } | { kind: 'keep'; pendingId: number };

export interface FastSortLogEntry {
    id: number;
    sceneId: number;
    title: string;
    text: string;
    error: boolean;
}

// State of the fast sort of the copies: the queue of scenes (loaded page by page with every
// copy of each scene), the decisions waiting for their undo delay, the session log and totals.
export const useCopyFastSort = (filters: Ref<SceneCopyFilters>) => {
    const { listCopies, keepSceneFile } = useApiDuplicates();
    const { formatSize } = useFormatter();

    const queue = ref<SceneWithCopies[]>([]);
    const seen = new Set<number>();
    const loading = ref(false);
    const exhausted = ref(false);
    const loadError = ref<string | null>(null);
    const totals = ref<SceneCopyTotals>({ scenes: 0, copies: 0, size: 0 });
    const pending = ref<PendingKeep[]>([]);
    const undoStack = ref<UndoEntry[]>([]);
    const log = ref<FastSortLogEntry[]>([]);
    const stats = ref<FastSortStats>({ scenes: 0, files: 0, freed: 0, refused: 0 });
    let nextId = 1;
    let generation = 0;

    const current = computed(() => queue.value[0] ?? null);

    const pushLog = (scene: SceneWithCopies, text: string, error = false) => {
        const entry = {
            id: nextId++,
            sceneId: scene.scene_id,
            title: sceneTitle(scene),
            text,
            error,
        };
        log.value = [entry, ...log.value].slice(0, 50);
    };

    // Loads scenes not seen yet, from the first page on: the scenes already sorted leave the
    // server list, so offsets move; seen scenes are skipped.
    const refill = async () => {
        if (loading.value || exhausted.value) return;
        loading.value = true;
        loadError.value = null;
        const gen = generation;
        try {
            for (let page = 1; page <= 20; page++) {
                const params = buildCopyQuery(filters.value, page, FAST_SORT_PAGE_SIZE);
                params.set('all_copies', 'true');
                const res = await listCopies(params);
                if (gen !== generation) return;
                totals.value = res.totals;
                queue.value = appendUnseen(queue.value, res.data ?? [], seen);
                if (page >= res.pagination.total_pages) {
                    exhausted.value = true;
                    break;
                }
                if (queue.value.length >= FAST_SORT_LOW_WATER * 2) break;
            }
        } catch (e: unknown) {
            if (gen === generation) {
                loadError.value = e instanceof Error ? e.message : 'Failed to load the copies';
            }
        } finally {
            if (gen === generation) loading.value = false;
        }
    };

    const refillIfLow = () => {
        if (queue.value.length < FAST_SORT_LOW_WATER) refill();
    };

    const reset = () => {
        generation++;
        loading.value = false;
        exhausted.value = false;
        queue.value = [];
        undoStack.value = undoStack.value.filter((u) => u.kind === 'keep');
        seen.clear();
        for (const p of pending.value) seen.add(p.scene.scene_id);
        refill();
    };

    const commit = async (id: number) => {
        const p = pending.value.find((x) => x.id === id);
        if (!p) return;
        clearTimeout(p.timer);
        pending.value = pending.value.filter((x) => x.id !== id);
        undoStack.value = undoStack.value.filter((u) => !(u.kind === 'keep' && u.pendingId === id));
        try {
            const res = await keepSceneFile(
                p.scene.scene_id,
                p.option.copyId,
                p.scene.copies.map((c) => c.id),
                p.others,
            );
            stats.value = addKeepResult(stats.value, res);
            pushLog(p.scene, describeKeepResult(res, p.others, formatSize), res.failed.length > 0);
        } catch (e: unknown) {
            // Nothing was done: the scene comes back with fresh data on the next load
            seen.delete(p.scene.scene_id);
            exhausted.value = false;
            pushLog(p.scene, e instanceof Error ? e.message : 'Failed', true);
        }
    };

    // keep sends "keep this file" for the current scene after the undo delay
    const keep = (option: FastSortOption, others: CopyFastSortOthers) => {
        const scene = current.value;
        if (!scene || option.disabledReason) return;
        queue.value = queue.value.slice(1);
        const id = nextId++;
        const timer = setTimeout(() => commit(id), FAST_SORT_UNDO_MS);
        pending.value = [
            ...pending.value,
            { id, scene, option, others, timer, deadline: Date.now() + FAST_SORT_UNDO_MS },
        ];
        undoStack.value = [...undoStack.value, { kind: 'keep', pendingId: id }];
        refillIfLow();
    };

    const skip = () => {
        const scene = current.value;
        if (!scene) return;
        queue.value = queue.value.slice(1);
        undoStack.value = [...undoStack.value, { kind: 'skip', scene }];
        refillIfLow();
    };

    const canUndo = computed(() => undoStack.value.length > 0);

    // undo brings back the last skipped or kept scene (a kept one only before it is sent)
    const undo = () => {
        const last = undoStack.value[undoStack.value.length - 1];
        if (!last) return;
        undoStack.value = undoStack.value.slice(0, -1);
        if (last.kind === 'skip') {
            queue.value = [last.scene, ...queue.value];
            return;
        }
        const p = pending.value.find((x) => x.id === last.pendingId);
        if (!p) return;
        clearTimeout(p.timer);
        pending.value = pending.value.filter((x) => x.id !== p.id);
        queue.value = [p.scene, ...queue.value];
    };

    // flush sends every waiting decision now (leaving the fast sort)
    const flush = () => {
        for (const p of [...pending.value]) commit(p.id);
    };

    watch(filters, reset, { deep: true });
    onMounted(refill);
    onBeforeUnmount(flush);

    return {
        queue,
        current,
        loading,
        exhausted,
        loadError,
        totals,
        pending,
        log,
        stats,
        canUndo,
        keep,
        skip,
        undo,
        flush,
        commit,
        refill,
    };
};

function sceneTitle(scene: SceneWithCopies): string {
    return scene.title || fileName(scene.stored_path);
}
