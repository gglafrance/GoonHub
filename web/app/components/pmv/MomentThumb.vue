<script setup lang="ts">
import type { PmvMedia } from '~/types/pmv';

// Picture of an excerpt: its marker (animated under the pointer when it has a preview), or the
// cover of its scene.
const props = defineProps<{ sceneId: number; markerId?: number; media: PmvMedia }>();

const over = ref(false);
const marker = computed(() => (props.markerId ? props.media.markers[props.markerId] : undefined));
const scene = computed(() => props.media.scenes[props.sceneId]);
const src = computed(() =>
    props.markerId && marker.value
        ? markerThumbnailUrl(props.markerId, marker.value.version, false)
        : `/thumbnails/${props.sceneId}?size=sm&v=${scene.value?.version ?? 0}`,
);
</script>

<template>
    <span
        class="bg-void relative block aspect-video overflow-hidden rounded"
        @pointerenter="over = true"
        @pointerleave="over = false"
    >
        <img loading="lazy" :src="src" class="h-full w-full object-cover" alt="" />
        <video
            v-if="over && markerId && marker?.animated"
            :src="markerThumbnailUrl(markerId, marker.version, true)"
            class="absolute inset-0 h-full w-full object-cover"
            muted
            loop
            autoplay
            playsinline
        />
    </span>
</template>
