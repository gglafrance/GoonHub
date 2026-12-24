<script setup lang="ts">
import type { PlaylistListItem } from '~/types/playlist';

defineProps<{
    playlists: PlaylistListItem[];
}>();
</script>

<template>
    <HomepageCarousel>
        <div v-for="playlist in playlists" :key="playlist.uuid" class="shrink-0">
            <PlaylistCard :playlist="playlist" />
        </div>
    </HomepageCarousel>
</template>
