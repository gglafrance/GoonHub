<script setup lang="ts">
import type { PlaylistDetail } from '~/types/playlist';

// Rules of an existing smart playlist (its owner, docs/SMART_PLAYLISTS.md).
definePageMeta({ middleware: 'auth' });

const route = useRoute();
const api = useApiPlaylists();
const authStore = useAuthStore();

const playlist = ref<PlaylistDetail | null>(null);
const loading = ref(true);
const error = ref('');

useHead({ title: computed(() => (playlist.value ? `Rules of ${playlist.value.name}` : 'Rules')) });

onMounted(async () => {
    try {
        const detail = await api.fetchPlaylist(String(route.params.uuid));
        if (detail.kind !== 'smart' || !detail.smart) {
            error.value = 'This playlist is not a smart playlist.';
        } else if (detail.owner.id !== authStore.user?.id) {
            error.value = 'Only its owner can change the rules of this playlist.';
        } else {
            playlist.value = detail;
        }
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to load the playlist';
    } finally {
        loading.value = false;
    }
});
</script>

<template>
    <div class="mx-auto max-w-7xl px-4 py-6 sm:px-6">
        <NuxtLink
            :to="`/playlists/${route.params.uuid}`"
            class="text-dim mb-4 inline-flex items-center gap-1 text-xs transition-colors
                hover:text-white"
        >
            <Icon name="heroicons:arrow-left" size="14" />
            Back to the playlist
        </NuxtLink>
        <div v-if="loading" class="flex justify-center py-16"><LoadingSpinner /></div>
        <ErrorAlert v-else-if="error" :message="error" />
        <template v-else-if="playlist">
            <div class="mb-4 flex items-center gap-2">
                <Icon name="heroicons:sparkles" size="18" class="text-lava" />
                <h1 class="truncate text-lg font-semibold text-white">
                    Rules of {{ playlist.name }}
                </h1>
            </div>
            <PlaylistSmartEditor :playlist="playlist" />
        </template>
    </div>
</template>
