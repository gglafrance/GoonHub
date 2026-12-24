import type { Tracklist, TracklistSettings, TracklistStatus } from '~/types/tracklist';

/**
 * Tracklist of the watched scene (docs/TRACKLISTS.md), fetched once per scene with
 * tracklist:view. Provided by DetailTabs, read by watch/Tracklist.vue.
 */
export interface SceneTracklist {
    list: Ref<Tracklist | null>;
    loading: Ref<boolean>;
    /** The user asked for the analysis of this scene: its result is shown, even an empty one */
    requested: Ref<boolean>;
    reload: () => Promise<void>;
    /** Queues the analysis; the tracklist is then followed until it is there. */
    analyze: () => Promise<void>;
}

export const SCENE_TRACKLIST_KEY = 'sceneTracklist';

export function useSceneTracklist(sceneId: Ref<number>): SceneTracklist {
    const perms = useMyPermissions();
    // shallow: a long compilation has hundreds of entries
    const list = shallowRef<Tracklist | null>(null);
    const loading = ref(false);
    const requested = ref(false);
    const enabled = computed(() => perms.has('tracklist:view'));
    let seq = 0;

    async function reload() {
        const id = sceneId.value;
        const mine = ++seq;
        if (list.value?.scene_id !== id) list.value = null;
        if (!enabled.value || !id) {
            loading.value = false;
            return;
        }
        loading.value = true;
        try {
            const res = await useApiTracklist().getTracklist(id);
            if (mine === seq) list.value = res;
        } catch {
            // The tracklist is only an extra of the page: no tab, or what was there
        } finally {
            if (mine === seq) loading.value = false;
        }
    }

    async function analyze() {
        const id = sceneId.value;
        await useApiAnalysis<TracklistSettings, TracklistStatus>('tracklists').analyzeScene(id);
        if (sceneId.value !== id) return;
        requested.value = true;
        await reload();
        follow();
    }

    // While the analysis is waiting: often at first (it takes seconds), then now and then (a
    // library run may be busy)
    let timer: ReturnType<typeof setTimeout> | null = null;
    let looks = 0;
    const stop = () => {
        if (timer) clearTimeout(timer);
        timer = null;
    };
    function follow() {
        stop();
        looks = 0;
        next();
    }
    function next() {
        if (list.value?.analysis !== 'pending') return;
        timer = setTimeout(
            async () => {
                timer = null;
                const id = sceneId.value;
                if (!document.hidden) await reload();
                if (!disposed && !timer && sceneId.value === id) next();
            },
            looks++ < 30 ? 2000 : 15000,
        );
    }
    let disposed = false;
    onUnmounted(() => {
        disposed = true;
        stop();
    });

    watch(
        [sceneId, enabled],
        async () => {
            stop();
            requested.value = false;
            const id = sceneId.value;
            await reload();
            if (!disposed && sceneId.value === id) follow();
        },
        { immediate: true },
    );

    return { list, loading, requested, reload, analyze };
}
