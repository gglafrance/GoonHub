<script setup lang="ts">
// Gallery of one torrent (torrents:preview, opened from the thumbnails icon of the list): the
// Previews tab on a page of its own, wider, without the other tabs.
import type { TorrentDetail } from '~/types/torrents';

definePageMeta({
    middleware: 'auth',
    permissions: ['torrents:preview'],
});

const route = useRoute();
const api = useApiTorrents();
const id = computed(() => Number(route.params.id));
const torrent = ref<TorrentDetail | null>(null);
const loading = ref(true);
const error = ref('');

useHead({ title: () => (torrent.value ? `Gallery: ${torrent.value.name}` : 'Gallery') });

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

onMounted(load);
watch(id, () => {
    loading.value = true;
    load();
});
</script>

<template>
    <div class="mx-auto max-w-415 px-4 py-6 sm:px-5">
        <div class="mb-3 flex flex-wrap items-center gap-3 text-xs">
            <NuxtLink
                to="/torrents"
                class="text-dim inline-flex items-center gap-1 hover:text-white"
            >
                <Icon name="heroicons:arrow-left" size="12" />
                Torrents
            </NuxtLink>
            <NuxtLink
                v-if="torrent"
                :to="`/torrents/${torrent.id}`"
                class="text-dim inline-flex items-center gap-1 hover:text-white"
            >
                <Icon name="heroicons:information-circle" size="12" />
                Details
            </NuxtLink>
        </div>
        <div v-if="loading" class="text-dim py-10 text-center text-xs">Loading...</div>
        <div
            v-else-if="error"
            class="border-lava/20 bg-lava/5 text-lava rounded-lg border px-3 py-2 text-xs"
        >
            {{ error }}
        </div>
        <template v-else-if="torrent">
            <h1 class="mb-4 truncate text-base font-semibold text-white" :title="torrent.name">
                {{ torrent.name }}
            </h1>
            <TorrentsTabsPreviews :torrent="torrent" @changed="load" />
        </template>
    </div>
</template>
