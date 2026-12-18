import type { TorrentSourceItem } from '~/types/torrentLink';

/**
 * Torrents a scene's files come from (watch page Source tab, docs/TORRENTS.md). Fetched once
 * per scene, only for torrents:view holders while the integration is enabled; the tab shows
 * when there is at least one. Provided by DetailTabs, read by watch/Source.vue.
 */
export interface SceneTorrentSource {
    torrents: Ref<TorrentSourceItem[]>;
    loading: Ref<boolean>;
    error: Ref<string>;
    reload: () => Promise<void>;
}

export const SCENE_TORRENT_SOURCE_KEY = 'sceneTorrentSource';

export function useSceneTorrentSource(sceneId: Ref<number>): SceneTorrentSource {
    const perms = useMyPermissions();
    const torrentsStore = useTorrentsStore();
    const torrents = ref<TorrentSourceItem[]>([]);
    const loading = ref(false);
    const error = ref('');
    const enabled = computed(() => perms.has('torrents:view') && torrentsStore.enabled);
    let seq = 0;
    let lastId = 0;

    async function reload() {
        const id = sceneId.value;
        const mine = ++seq;
        // another scene: never show the torrents of the previous one
        if (id !== lastId) torrents.value = [];
        lastId = id;
        if (!enabled.value || !id) {
            torrents.value = [];
            return;
        }
        loading.value = true;
        try {
            const res = await useApiTorrentLink().getSceneSource(id);
            if (mine !== seq) return;
            torrents.value = res.torrents ?? [];
            error.value = '';
        } catch (e) {
            if (mine !== seq) return;
            torrents.value = [];
            error.value = e instanceof Error ? e.message : 'Failed to load the torrents';
        } finally {
            if (mine === seq) loading.value = false;
        }
    }

    watch([sceneId, enabled], () => reload(), { immediate: true });

    return { torrents, loading, error, reload };
}
