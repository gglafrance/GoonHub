import type { JizzBulkResult } from '~/types/scene';
import type { MosaicTile } from '~/utils/mosaic';

const JIZZ_ICON = 'fluent-emoji-high-contrast:sweat-droplets';
// The Undo of an O all stays this long
const UNDO_TOAST_MS = 8000;

/**
 * The O of the mosaic (docs/MOSAIC.md, "O"): "O all" records one O on each distinct scene of the
 * tiles in one request (tiles in error are left out and the toast says so), with Undo in its
 * toast; the O button of a tile adds one to its scene like the watch page. The counts returned
 * show on the tiles' O buttons. Needs scenes:view (the bulk route does).
 */
export const useMosaicJizz = (mosaic: ReturnType<typeof useMosaic>) => {
    const perms = useMyPermissions();
    const store = useMosaicsStore();
    const { incrementJizzed, jizzScenesBulk, undoJizzScenesBulk } = useApiScenes();

    const counts = reactive(new Map<number, number>());
    const busy = ref(false);
    const canJizz = computed(() => perms.has('scenes:view'));

    const targets = computed(() =>
        mosaicJizzTargets(
            mosaic.tiles.value.map((t) => {
                const info = mosaic.info(t);
                return { status: info.status, sceneId: info.scene?.id ?? null };
            }),
        ),
    );

    const sceneOf = (tile: MosaicTile) => mosaic.info(tile).scene?.id ?? null;
    const countOf = (tile: MosaicTile): number | null => {
        const id = sceneOf(tile);
        return id ? (counts.get(id) ?? null) : null;
    };

    const applyCounts = (res: JizzBulkResult) => {
        for (const c of res.counts) counts.set(c.scene_id, c.count);
    };

    const errorText = (e: unknown, fallback: string) =>
        e instanceof Error && e.message ? e.message : fallback;

    const undo = async (res: JizzBulkResult) => {
        try {
            const back = await undoJizzScenesBulk(res.applied, res.jizzed_at);
            applyCounts(back);
            const n = back.applied.length;
            store.notify(`O removed from ${n} video${n === 1 ? '' : 's'}`, { icon: JIZZ_ICON });
        } catch (e) {
            store.notify(errorText(e, 'Failed to undo the O'), { error: true });
        }
    };

    /** One O on each distinct scene of the mosaic, with Undo in the toast. */
    const jizzAll = async () => {
        if (busy.value || !canJizz.value) return;
        const { sceneIds, unavailable } = targets.value;
        if (sceneIds.length === 0) {
            store.notify('No video to add an O to', { error: true });
            return;
        }
        busy.value = true;
        try {
            const res = await jizzScenesBulk(sceneIds);
            applyCounts(res);
            const leftOut = unavailable + res.skipped.length;
            store.notify(mosaicJizzToastText(res.applied.length, leftOut), {
                icon: JIZZ_ICON,
                durationMs: UNDO_TOAST_MS,
                action:
                    res.applied.length > 0
                        ? { label: 'Undo', run: () => void undo(res) }
                        : undefined,
            });
        } catch (e) {
            store.notify(errorText(e, 'Failed to add the O'), { error: true });
        } finally {
            busy.value = false;
        }
    };

    /** One O on the scene of a tile (the watch page O). */
    const jizzTile = async (tile: MosaicTile) => {
        const id = sceneOf(tile);
        if (!id || !canJizz.value) return;
        try {
            // the count shown is the server's (the tile does not know the previous one)
            const res = (await incrementJizzed(id)) as { count: number };
            counts.set(id, res.count);
        } catch (e) {
            store.notify(errorText(e, 'Failed to add the O'), { error: true });
        }
    };

    return { canJizz, targets, busy, jizzAll, jizzTile, countOf };
};
