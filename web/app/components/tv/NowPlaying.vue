<script setup lang="ts">
import type { Scene } from '~/types/scene';
import type { TvChannel, TvEntry } from '~/types/tv';

// Under the TV screen: the video being shown and what can be done with it.
defineProps<{
    channel: TvChannel;
    entry: TvEntry | null;
    scene: Scene | null;
    /** Position in the video, seconds */
    time: number;
    live: boolean;
}>();
</script>

<template>
    <div class="flex flex-wrap items-center gap-x-6 gap-y-2">
        <div class="min-w-0 flex-1 basis-60">
            <p class="text-dim text-[11px]">
                {{ channel.number }} {{ channel.name }}
                <template v-if="entry">, {{ entryTimes(entry) }}</template>
                <template v-if="!live"> (not live)</template>
            </p>
            <h1 class="truncate text-base font-semibold text-white">
                {{ scene?.title || entryTitle(entry) }}
            </h1>
        </div>
        <TvProgrammeActions v-if="scene" :scene-id="scene.id" :at="time" />
    </div>
</template>
