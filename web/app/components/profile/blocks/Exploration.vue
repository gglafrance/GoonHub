<script setup lang="ts">
import type { ProfileBlock, ProfileExplorationPayload } from '~/types/profile';

// exploration: how much of the library the owner explored (docs/LIBRARY_MAP.md). Overall figures
// only: no zone is named.
const props = defineProps<{ block: ProfileBlock<ProfileExplorationPayload>; owner: boolean }>();

const data = computed(() => props.block.widget);
const tiles = computed(() => {
    const d = data.value;
    if (!d) return [];
    return [
        { label: 'Tags entered', value: d.tags_started, total: d.tags },
        { label: 'Actors entered', value: d.actors_started, total: d.actors },
    ].filter((t) => t.total > 0);
});
</script>

<template>
    <div v-if="data" class="space-y-3">
        <div>
            <div class="flex items-baseline justify-between gap-3">
                <span class="font-mono text-xl font-semibold text-white">
                    {{ formatShare(data.watched, data.scenes) }}
                </span>
                <span class="text-dim text-xs">
                    {{ formatMapCount(data.watched) }} of {{ scenesText(data.scenes) }}
                </span>
            </div>
            <LibraryMapBar class="mt-1.5" :share="data.scenes ? data.watched / data.scenes : 0" />
        </div>
        <div v-if="tiles.length" class="grid grid-cols-2 gap-2">
            <div
                v-for="t in tiles"
                :key="t.label"
                class="border-border rounded-lg border bg-white/[0.02] px-3 py-2"
            >
                <div class="truncate font-mono text-sm font-semibold text-white">
                    {{ formatMapCount(t.value) }}
                    <span class="text-dim font-normal">/ {{ formatMapCount(t.total) }}</span>
                </div>
                <div class="text-dim text-[10px]">{{ t.label }}</div>
            </div>
        </div>
    </div>
</template>
