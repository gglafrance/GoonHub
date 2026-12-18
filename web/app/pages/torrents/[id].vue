<script setup lang="ts">
// One torrent: header (state, progress, speeds, actions) and the tabs of the registry
// utils/torrentTabs.ts (features add theirs there). The tab is in the URL (?tab=).
import type { Component } from 'vue';
import type { TorrentDetail, TorrentUpdatedEvent } from '~/types/torrents';

definePageMeta({
    middleware: 'auth',
    permissions: ['torrents:view'],
});

const route = useRoute();
const router = useRouter();
const api = useApiTorrents();
const perms = useMyPermissions();

const id = computed(() => Number(route.params.id));
const torrent = ref<TorrentDetail | null>(null);
const loading = ref(true);
const error = ref('');

useHead({ title: () => torrent.value?.name ?? 'Torrent' });

async function load() {
    error.value = '';
    try {
        torrent.value = await api.getTorrent(id.value);
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to load the torrent';
    } finally {
        loading.value = false;
    }
}

const tabs = computed(() => visibleTorrentTabs(perms.has));
const activeId = computed(() => {
    const q = typeof route.query.tab === 'string' ? route.query.tab : '';
    return tabs.value.some((t) => t.id === q) ? q : (tabs.value[0]?.id ?? '');
});
const components = new Map<string, Component>();
const activeComponent = computed(() => {
    const tab = tabs.value.find((t) => t.id === activeId.value);
    if (!tab) return null;
    const known = components.get(tab.id);
    if (known) return known;
    const created = defineAsyncComponent(tab.component);
    components.set(tab.id, created);
    return created;
});

function selectTab(tabId: string) {
    router.replace({ query: { ...route.query, tab: tabId } });
}

// live state of this torrent (speeds, progress, state)
let unsubscribe: (() => void) | null = null;
onMounted(() => {
    load();
    unsubscribe = onSSEEvent(TORRENT_UPDATED_EVENT, (e) => {
        const t = torrent.value;
        if (!t) return;
        const map = new Map([[t.torrent_id, t as TorrentDetail]]);
        if (applyTorrentUpdate(map, (e.data ?? {}) as TorrentUpdatedEvent) > 0) {
            torrent.value = map.get(t.torrent_id) as TorrentDetail;
        }
    });
});
onBeforeUnmount(() => unsubscribe?.());
watch(id, () => {
    loading.value = true;
    load();
});
</script>

<template>
    <div class="mx-auto max-w-415 px-4 py-6 sm:px-5">
        <NuxtLink
            to="/torrents"
            class="text-dim mb-3 inline-flex items-center gap-1 text-xs hover:text-white"
        >
            <Icon name="heroicons:arrow-left" size="12" />
            Torrents
        </NuxtLink>
        <TorrentsSlowHint />
        <div v-if="loading" class="text-dim py-10 text-center text-xs">Loading...</div>
        <div
            v-else-if="error"
            class="border-lava/20 bg-lava/5 text-lava rounded-lg border px-3 py-2 text-xs"
        >
            {{ error }}
        </div>
        <template v-else-if="torrent">
            <TorrentsDetailHeader :torrent="torrent" @changed="load" />
            <nav class="border-border mb-4 flex gap-1 overflow-x-auto border-b">
                <button
                    v-for="tab in tabs"
                    :key="tab.id"
                    type="button"
                    class="-mb-px flex shrink-0 items-center gap-1.5 border-b-2 px-3 py-1.5 text-xs
                        font-medium transition-colors"
                    :class="
                        activeId === tab.id
                            ? 'border-lava text-white'
                            : 'text-dim border-transparent hover:text-white'
                    "
                    @click="selectTab(tab.id)"
                >
                    <Icon :name="tab.icon" size="13" />
                    {{ tab.label }}
                </button>
            </nav>
            <component
                :is="activeComponent"
                v-if="activeComponent"
                :key="`${activeId}-${torrent.id}`"
                :torrent="torrent"
                @changed="load"
            />
        </template>
    </div>
</template>
