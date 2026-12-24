import type { WatchProgress } from '~/types/homepage';

// A known progress is read again after this delay (another tab or device may have played on)
const FRESH_MS = 60_000;
// Server cap of GET /history/progress
const MAX_IDS = 200;

/**
 * Watch progress shown at the bottom of the scene cards (setting card_watch_progress): the
 * position of the latest unfinished watch of each scene, null when the scene was not started or
 * was finished. Cards ask for their scene with `request`; the ids asked in the same tick go in
 * one GET /history/progress. A recorded watch invalidates the scene (useApiScenes.recordWatch),
 * leaving the watch page sets it right away (useWatchTracking).
 */
export const useCardProgressStore = defineStore('cardProgress', () => {
    const entries = reactive(new Map<number, WatchProgress | null>());
    const fetchedAt = new Map<number, number>();
    const inFlight = new Set<number>();
    const queued = new Set<number>();
    let flushScheduled = false;

    const get = (id: number): WatchProgress | undefined => entries.get(id) ?? undefined;

    async function load(ids: number[]) {
        ids.forEach((id) => inFlight.add(id));
        try {
            const { progress } = await useApiScenes().getWatchProgress(ids);
            const now = Date.now();
            for (const id of ids) {
                const p = progress[String(id)];
                entries.set(id, p && p.duration > 0 && p.last_position > 0 ? p : null);
                fetchedAt.set(id, now);
            }
        } catch {
            // the cards keep the last known state
        } finally {
            ids.forEach((id) => inFlight.delete(id));
        }
    }

    function flush() {
        flushScheduled = false;
        const ids = [...queued];
        queued.clear();
        for (let i = 0; i < ids.length; i += MAX_IDS) void load(ids.slice(i, i + MAX_IDS));
    }

    /** Asks for the progress of a scene, unless it is known and recent or already asked. */
    function request(id: number) {
        if (!import.meta.client || !id) return;
        const at = fetchedAt.get(id);
        if ((at !== undefined && Date.now() - at < FRESH_MS) || inFlight.has(id)) return;
        queued.add(id);
        if (!flushScheduled) {
            flushScheduled = true;
            setTimeout(flush, 0);
        }
    }

    /** The next request of this scene reads it again (a watch was recorded). */
    function invalidate(id: number) {
        fetchedAt.delete(id);
    }

    /** Sets a scene's progress known locally (null: not in progress). */
    function setLocal(id: number, progress: WatchProgress | null) {
        entries.set(id, progress);
        fetchedAt.set(id, Date.now());
    }

    function reset() {
        entries.clear();
        fetchedAt.clear();
        queued.clear();
    }

    // Progress is per account
    const auth = useAuthStore();
    watch(
        () => auth.user?.id,
        () => reset(),
    );

    return { get, request, invalidate, setLocal, reset };
});
