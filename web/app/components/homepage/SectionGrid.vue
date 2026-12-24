<script setup lang="ts">
import type { SceneListItem } from '~/types/scene';
import type { WatchProgress } from '~/types/homepage';

defineProps<{
    scenes: SceneListItem[];
    watchProgress?: Record<number, WatchProgress>;
    ratings?: Record<number, number>;
    likes?: Record<number, boolean>;
    jizzCounts?: Record<number, number>;
}>();
</script>

<template>
    <HomepageCarousel>
        <div v-for="scene in scenes" :key="scene.id" class="shrink-0">
            <SceneCard
                :scene="scene"
                :progress="watchProgress?.[scene.id]"
                :rating="ratings?.[scene.id]"
                :liked="likes?.[scene.id]"
                :jizz-count="jizzCounts?.[scene.id]"
            />
        </div>
    </HomepageCarousel>
</template>
