import type {
    PmvCut,
    PmvEdit,
    PmvMedia,
    PmvMoment,
    PmvProject,
    PmvRhythm,
    PmvSettings,
    PmvSource,
    PmvStats,
    PmvVisibility,
} from '~/types/pmv';
import { browserPlaysHevc } from '~/utils/playbackPlan';

/** What undo and redo go through. Every change makes a new object. */
interface PmvDraft {
    cuts: PmvCut[];
    sources: PmvSource[];
    settings: PmvSettings;
    rhythm: PmvRhythm;
    /** The rhythm the cuts were made with: they do not follow its corrections by themselves */
    madeWith: PmvRhythm;
}

const SAVE_AFTER_MS = 1200;
const RETRY_MS = 5000;

export type PmvSaveState = 'saved' | 'dirty' | 'saving' | 'error' | 'conflict';

const apiCode = (e: unknown) => (e as { body?: { code?: string } } | null)?.body?.code;
const messageOf = (e: unknown) => (e instanceof Error ? e.message : 'Something went wrong');

/**
 * The PMV editor (docs/PMV.md "Editor"): a draft with undo and redo, saved by itself, and the
 * requests to the generator. The changes of the cuts are the functions of utils/pmvTimeline.ts.
 */
export const usePmvEditor = (uuid: string) => {
    const api = useApiPmv();

    const project = shallowRef<PmvProject | null>(null);
    const media = shallowRef<PmvMedia>({ scenes: {}, markers: {} });
    const history = shallowRef<UndoHistory<PmvDraft> | null>(null);
    const name = ref('');
    const stats = shallowRef<PmvStats | null>(null);
    const loadError = ref('');
    const error = ref('');
    const generating = ref(false);
    const saveState = ref<PmvSaveState>('saved');

    const draft = computed(() => history.value?.present ?? null);
    const cutsStale = computed(() => !!draft.value && draft.value.rhythm !== draft.value.madeWith);
    const duration = computed(() => project.value?.track.duration ?? 0);
    const broken = computed(() =>
        draft.value ? brokenCuts(draft.value.cuts, media.value.scenes) : [],
    );

    // What the server has
    let saved: (PmvDraft & { name: string }) | null = null;
    let version = 0;
    let timer: ReturnType<typeof setTimeout> | null = null;
    let running: Promise<void> | null = null;

    const adopt = (p: PmvProject) => {
        project.value = p;
        media.value = { scenes: p.scenes, markers: p.markers };
        const present: PmvDraft = {
            cuts: p.cuts,
            sources: p.sources,
            settings: p.settings,
            rhythm: p.track.rhythm,
            madeWith: p.track.rhythm,
        };
        history.value = createUndoHistory(present);
        name.value = p.name;
        stats.value = p.stats ?? null;
        saved = { ...present, name: p.name };
        version = p.version;
        saveState.value = 'saved';
        error.value = '';
    };

    const load = async () => {
        loadError.value = '';
        try {
            adopt(await api.fetchProject(uuid));
        } catch (e) {
            loadError.value = messageOf(e);
        }
    };

    const isDirty = () => {
        const d = draft.value;
        return (
            !!d &&
            !!saved &&
            (name.value.trim() !== saved.name ||
                d.cuts !== saved.cuts ||
                d.sources !== saved.sources ||
                d.settings !== saved.settings ||
                d.rhythm !== saved.rhythm)
        );
    };

    const schedule = (after = SAVE_AFTER_MS) => {
        if (saveState.value === 'conflict') return;
        if (!isDirty()) {
            if (!running) saveState.value = 'saved';
            return;
        }
        if (!running && saveState.value !== 'error') saveState.value = 'dirty';
        if (timer) clearTimeout(timer);
        timer = setTimeout(() => void flush(), after);
    };

    const saveOnce = async () => {
        const d = draft.value;
        const p = project.value;
        if (!d || !p || !saved) return;
        const wantedName = name.value.trim() || saved.name;
        if (d.rhythm !== saved.rhythm) {
            await api.updateTrack(p.track.uuid, { rhythm: d.rhythm });
            saved = { ...saved, rhythm: d.rhythm };
        }
        const body = {
            ...(wantedName !== saved.name ? { name: wantedName } : {}),
            ...(d.cuts !== saved.cuts ? { cuts: d.cuts } : {}),
            ...(d.sources !== saved.sources ? { sources: d.sources } : {}),
            ...(d.settings !== saved.settings ? { settings: d.settings } : {}),
        };
        if (!Object.keys(body).length) return;
        const res = await api.updateProject(uuid, { expected_version: version, ...body });
        version = res.version;
        saved = { ...d, name: wantedName };
    };

    /** Saves now what is not saved yet. Resolves to false when it failed. */
    const flush = async (): Promise<boolean> => {
        if (timer) clearTimeout(timer);
        timer = null;
        if (running) await running;
        if (saveState.value === 'conflict') return false;
        if (!isDirty()) return true;
        saveState.value = 'saving';
        let failure: unknown = null;
        running = saveOnce().catch((e) => {
            failure = e ?? new Error('Not saved');
        });
        await running;
        running = null;
        if (failure) {
            const conflict = apiCode(failure) === 'PMV_VERSION_CONFLICT';
            saveState.value = conflict ? 'conflict' : 'error';
            error.value = conflict ? '' : messageOf(failure);
            // Tried again after a network or server error; a refused edit waits for a change
            const status = (failure as { status?: number }).status ?? 0;
            if (!conflict && (status === 0 || status >= 500)) schedule(RETRY_MS);
            return false;
        }
        saveState.value = 'saved';
        error.value = '';
        // An emptied name keeps the old one
        if (!name.value.trim() && saved) name.value = saved.name;
        schedule();
        return true;
    };

    /** A change of the draft: one undo step (those of a group close in time are one). */
    const change = (patch: Partial<PmvDraft>, group?: string) => {
        if (!history.value) return;
        const present = history.value.present;
        const same = (Object.keys(patch) as (keyof PmvDraft)[]).every(
            (k) => patch[k] === present[k],
        );
        if (same) return;
        history.value = pushUndo(history.value, { ...present, ...patch }, { group });
        schedule();
    };
    const setCuts = (cuts: PmvCut[], group?: string) => change({ cuts }, group);

    const undo = () => {
        if (history.value) history.value = undoStep(history.value);
        schedule();
    };
    const redo = () => {
        if (history.value) history.value = redoStep(history.value);
        schedule();
    };

    const learn = (edit: PmvEdit) => {
        media.value = {
            scenes: { ...media.value.scenes, ...edit.scenes },
            markers: { ...media.value.markers, ...edit.markers },
        };
    };

    const requestBody = (d: PmvDraft, cuts: PmvCut[]) => ({
        track_uuid: project.value?.track.uuid ?? '',
        sources: d.sources,
        settings: d.settings,
        cuts,
        hevc: browserPlaysHevc(),
    });

    /** Makes the edit again around the locked cuts; `shuffle` draws another variant. */
    const regenerate = async (shuffle: boolean) => {
        const d = draft.value;
        if (!d || generating.value) return;
        generating.value = true;
        error.value = '';
        // The generator reads the beats the server has
        if (!(await flush())) {
            generating.value = false;
            return;
        }
        const settings = shuffle ? { ...d.settings, seed: randomPmvSeed() } : d.settings;
        try {
            const kept = d.cuts.filter((c) => c.locked && media.value.scenes[c.scene_id]);
            const edit = await api.generate(requestBody({ ...d, settings }, kept));
            learn(edit);
            stats.value = edit.stats;
            change({ cuts: edit.cuts, settings, madeWith: d.rhythm });
        } catch (e) {
            error.value = messageOf(e);
        } finally {
            generating.value = false;
        }
    };

    /** Other excerpts for a cut, best first; `variant` gives the next ones. */
    const alternatives = async (
        index: number,
        variant: number,
        signal?: AbortSignal,
    ): Promise<PmvMoment[]> => {
        const d = draft.value;
        if (!d) return [];
        const edit = await api.fetchAlternatives(
            { ...requestBody(d, d.cuts), index, count: 12, variant },
            signal,
        );
        learn(edit);
        return edit.moments ?? [];
    };

    const replaceWith = (index: number, moment: PmvMoment) => {
        if (!draft.value) return;
        setCuts(replaceExcerpt(draft.value.cuts, index, momentExcerpt(moment), media.value.scenes));
    };

    /** The passages of what the user picked by hand, for a cut. */
    const resolvePicked = async (sceneIds: number[], markerIds: number[]) => {
        const edit = await api.resolveMoments(sceneIds, markerIds);
        learn(edit);
        return edit.moments ?? [];
    };

    /** Replaces the cuts whose scene is gone, keeping every other one. */
    const replaceBroken = async () => {
        const d = draft.value;
        if (!d || !broken.value.length || generating.value) return;
        generating.value = true;
        error.value = '';
        try {
            let cuts = d.cuts;
            for (const [n, i] of broken.value.entries()) {
                const moments = await api.fetchAlternatives({
                    ...requestBody(d, cuts),
                    index: i,
                    count: 1,
                    variant: n,
                });
                learn(moments);
                const best = moments.moments?.[0];
                if (best) cuts = replaceExcerpt(cuts, i, momentExcerpt(best), media.value.scenes);
            }
            setCuts(cuts);
        } catch (e) {
            error.value = messageOf(e);
        } finally {
            generating.value = false;
        }
    };

    /** The rhythm the analysis found, without the corrections. */
    const resetRhythm = () => {
        const analysis = project.value?.track.analysis;
        if (!analysis) return;
        void (async () => {
            try {
                await flush();
                const track = await api.updateTrack(project.value?.track.uuid ?? '', {
                    reset_rhythm: true,
                });
                change({ rhythm: track.rhythm });
                if (saved) saved = { ...saved, rhythm: track.rhythm };
                schedule();
            } catch (e) {
                error.value = messageOf(e);
            }
        })();
    };

    const setVisibility = async (visibility: PmvVisibility) => {
        if (!project.value) return;
        try {
            const res = await api.setVisibility(uuid, visibility);
            project.value = { ...project.value, visibility: res.visibility };
        } catch (e) {
            error.value = messageOf(e);
        }
    };

    watch(name, () => schedule());

    const warnUnsaved = (e: BeforeUnloadEvent) => {
        if (!isDirty() || saveState.value === 'conflict') return;
        void flush();
        e.preventDefault();
    };
    onMounted(() => window.addEventListener('beforeunload', warnUnsaved));
    onBeforeUnmount(() => {
        window.removeEventListener('beforeunload', warnUnsaved);
        void flush().then(() => timer && clearTimeout(timer));
    });

    return {
        project,
        media,
        draft,
        name,
        stats,
        duration,
        broken,
        loadError,
        error,
        generating,
        saveState,
        cutsStale,
        canUndo: computed(() => !!history.value && canUndo(history.value)),
        canRedo: computed(() => !!history.value && canRedo(history.value)),
        load,
        flush,
        change,
        setCuts,
        undo,
        redo,
        regenerate,
        alternatives,
        replaceWith,
        resolvePicked,
        replaceBroken,
        resetRhythm,
        setVisibility,
    };
};

export type PmvEditor = ReturnType<typeof usePmvEditor>;
