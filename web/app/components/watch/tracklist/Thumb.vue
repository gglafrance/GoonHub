<script setup lang="ts">
import type { TracklistScene } from '~/types/tracklist';

// Thumbnail opening a scene at a time
defineProps<{ scene: TracklistScene; at: number }>();
const { formatDuration } = useFormatter();
</script>

<template>
    <NuxtLink
        :to="sceneAtLink(scene.id, at)"
        class="group/thumb relative aspect-video w-24 shrink-0 overflow-hidden rounded bg-black/50
            sm:w-28"
        :title="`Open at ${formatMarkerTime(at)}`"
    >
        <img
            v-if="scene.thumbnail_path"
            :src="`/thumbnails/${scene.id}?size=sm`"
            class="h-full w-full object-cover"
            :alt="scene.title"
            loading="lazy"
        />
        <span v-else class="flex h-full w-full items-center justify-center">
            <Icon name="heroicons:film" size="18" class="text-dim" />
        </span>
        <span
            class="absolute right-1 bottom-1 rounded bg-black/70 px-1 font-mono text-[9px]
                text-white"
        >
            {{ formatDuration(scene.duration) }}
        </span>
        <span
            class="bg-lava/30 absolute inset-0 flex items-center justify-center opacity-0
                transition-opacity group-hover/thumb:opacity-100"
        >
            <Icon name="heroicons:play-solid" size="16" class="text-white" />
        </span>
    </NuxtLink>
</template>
