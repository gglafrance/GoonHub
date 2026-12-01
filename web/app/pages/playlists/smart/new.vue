<script setup lang="ts">
import type { SavedSearchFilters } from '~/types/saved_search';

// New smart playlist (docs/SMART_PLAYLISTS.md). The search page's "Smart playlist" button hands
// its current filters through the playlist store (smartDraft).
definePageMeta({ middleware: 'auth' });
useHead({ title: 'New smart playlist' });

const perms = useMyPermissions();
const playlistStore = usePlaylistStore();

const initial = ref<SavedSearchFilters | null>(playlistStore.smartDraft);
playlistStore.smartDraft = null;
const allowed = computed(
    () => perms.has('playlists:smart_create') && perms.has('playlists:create'),
);
</script>

<template>
    <div class="mx-auto max-w-7xl px-4 py-6 sm:px-6">
        <NuxtLink
            to="/playlists"
            class="text-dim mb-4 inline-flex items-center gap-1 text-xs transition-colors
                hover:text-white"
        >
            <Icon name="heroicons:arrow-left" size="14" />
            Back to Playlists
        </NuxtLink>
        <div class="mb-4 flex items-center gap-2">
            <Icon name="heroicons:sparkles" size="18" class="text-lava" />
            <h1 class="text-lg font-semibold text-white">New smart playlist</h1>
        </div>
        <p class="text-dim mb-4 max-w-2xl text-xs">
            A smart playlist picks its videos with search rules and keeps itself up to date. Pick
            the filters and the sort below; the preview shows what it lists for you.
        </p>
        <ErrorAlert v-if="!allowed" message="You are not allowed to create smart playlists." />
        <PlaylistSmartEditor v-else :initial="initial" />
    </div>
</template>
