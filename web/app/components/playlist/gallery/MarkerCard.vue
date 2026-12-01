<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router';
import type { PlaylistMarkerEntry } from '~/types/playlist';

// A marker of a marker playlist in the Gallery view: a big thumbnail that plays the marker's
// animated clip on hover (when it has one), its range, label and scene.
const props = defineProps<{
    entry: PlaylistMarkerEntry;
    position: number;
    watched: boolean;
    to: RouteLocationRaw;
}>();

const { formatMarkerRange } = useFormatter();
const hovering = ref(false);
const marker = computed(() => props.entry.marker);
const thumbnail = computed(() =>
    marker.value.has_thumbnail
        ? markerThumbnailUrl(marker.value.id, marker.value.thumbnail_version)
        : null,
);
const clip = computed(() =>
    marker.value.has_animated_thumbnail
        ? markerThumbnailUrl(marker.value.id, marker.value.thumbnail_version, true)
        : null,
);
</script>

<template>
    <NuxtLink
        :to="to"
        class="group border-border bg-surface hover:border-border-hover hover:bg-elevated block
            overflow-hidden rounded-lg border transition-all duration-200"
        @mouseenter="hovering = true"
        @mouseleave="hovering = false"
        @focus="hovering = true"
        @blur="hovering = false"
    >
        <div class="bg-void relative aspect-video w-full overflow-hidden">
            <img
                v-if="thumbnail"
                :src="thumbnail"
                :alt="entry.marker.label || entry.scene.title"
                class="h-full w-full object-cover transition-transform duration-300
                    group-hover:scale-[1.03] motion-reduce:transition-none
                    motion-reduce:group-hover:scale-100"
                loading="lazy"
            />
            <div v-else class="flex h-full w-full items-center justify-center">
                <Icon name="heroicons:bookmark" size="28" class="text-dim" />
            </div>
            <video
                v-if="hovering && clip"
                :src="clip"
                autoplay
                muted
                loop
                playsinline
                preload="auto"
                class="absolute inset-0 h-full w-full object-cover motion-reduce:hidden"
            />
            <span
                class="bg-void/85 absolute top-1.5 left-1.5 rounded px-1.5 py-0.5 font-mono
                    text-[10px] font-semibold text-white backdrop-blur-sm"
            >
                {{ position }}
            </span>
            <span
                v-if="watched"
                class="bg-void/85 absolute top-1.5 right-1.5 flex items-center gap-1 rounded px-1.5
                    py-0.5 text-[10px] text-emerald-400 backdrop-blur-sm"
                title="You watched its scene to the end"
            >
                <Icon name="heroicons:check" size="11" />
            </span>
            <span
                class="bg-void/85 absolute right-1.5 bottom-1.5 rounded px-1.5 py-0.5 font-mono
                    text-[10px] text-white"
            >
                {{ formatMarkerRange(entry.start, entry.end) }}
            </span>
        </div>
        <div class="p-3">
            <div class="flex items-center gap-1.5">
                <span
                    class="h-2 w-2 shrink-0 rounded-full"
                    :style="{ backgroundColor: entry.marker.color || 'currentColor' }"
                />
                <span class="truncate text-xs font-medium text-white/90 group-hover:text-white">
                    {{ entry.marker.label || 'Marker' }}
                </span>
            </div>
            <div class="text-dim mt-1 truncate text-[11px]" :title="entry.scene.title">
                {{ entry.scene.title }}
            </div>
        </div>
    </NuxtLink>
</template>
