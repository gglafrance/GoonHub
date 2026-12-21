import type { Tracklist } from '~/types/tracklist';

/**
 * Tracklist of the watched scene (docs/TRACKLISTS.md), fetched once per scene with
 * tracklist:view. Provided by DetailTabs, read by watch/Tracklist.vue.
 */
export interface SceneTracklist {
    list: Ref<Tracklist | null>;
    loading: Ref<boolean>;
    reload: () => Promise<void>;
}

export const SCENE_TRACKLIST_KEY = 'sceneTracklist';

export function useSceneTracklist(sceneId: Ref<number>): SceneTracklist {
    const perms = useMyPermissions();
    const list = ref<Tracklist | null>(null);
    const loading = ref(false);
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
            // No tab: the tracklist is only an extra of the page
            if (mine === seq) list.value = null;
        } finally {
            if (mine === seq) loading.value = false;
        }
    }

    watch([sceneId, enabled], () => reload(), { immediate: true });

    return { list, loading, reload };
}
