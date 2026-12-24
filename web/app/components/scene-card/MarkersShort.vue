<script setup lang="ts">
import type { SceneCardMarker } from '~/types/marker';

// Markers icon shown next to the scene card tags; hovering lists the scene markers.
defineProps<{
    sceneId: number;
    markers: SceneCardMarker[];
    badge?: boolean;
}>();

const { formatMarkerRange } = useFormatter();
</script>

<template>
    <SceneCardCountPopover
        icon="heroicons:bookmark"
        :count="markers.length"
        :badge="badge"
        popover-class="max-h-48 min-w-36"
    >
        <NuxtLink
            v-for="marker in markers"
            :key="marker.id"
            :to="markerWatchUrl({ ...marker, scene_id: sceneId })"
            class="text-dim hover:text-lava flex items-center gap-1.5 rounded px-1.5 py-0.5
                text-[10px] transition-colors hover:bg-white/5"
            @click.stop
        >
            <span
                class="h-1.5 w-1.5 shrink-0 rounded-full"
                :style="{ backgroundColor: marker.color || 'var(--color-lava)' }"
            />
            <span class="min-w-0 flex-1 truncate">
                {{ marker.label || 'No label' }}
            </span>
            <span class="shrink-0 font-mono opacity-60">
                {{ formatMarkerRange(marker.timestamp, marker.end_timestamp) }}
            </span>
        </NuxtLink>
    </SceneCardCountPopover>
</template>
