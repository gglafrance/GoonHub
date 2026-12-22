<script setup lang="ts">
import type { TracklistBlock, TracklistRow } from '~/utils/tracklist';

// Consecutive excerpts of the same video, one line until it is opened
const props = defineProps<{
    block: TracklistBlock;
    activeRow: TracklistRow | null;
    canHide: boolean;
}>();
const emit = defineEmits<{ seek: [time: number]; hide: [segmentIds: number[]] }>();

const open = ref(false);
const first = computed(() => props.block.entries[0]!);
const active = computed(() => !!props.activeRow && props.block.rows.includes(props.activeRow));
</script>

<template>
    <div
        class="bg-surface rounded-lg border p-2 transition-colors"
        :class="active ? 'border-lava/50 bg-lava/5' : 'border-border hover:border-border-hover'"
        :aria-current="active || undefined"
    >
        <div class="flex gap-3">
            <WatchTracklistThumb :scene="first.scene" :at="first.scene_start" />
            <div class="min-w-0 flex-1 space-y-1">
                <button
                    class="font-mono transition-colors hover:text-white"
                    :class="active ? 'text-lava' : 'text-lava/80'"
                    title="Play this part"
                    @click="emit('seek', block.start)"
                >
                    {{ formatSegmentRange(block.start, block.end) }}
                </button>
                <NuxtLink
                    :to="sceneAtLink(first.scene.id, first.scene_start)"
                    class="hover:text-lava block truncate font-medium text-white transition-colors"
                    :title="first.scene.title"
                >
                    {{ first.scene.title }}
                </NuxtLink>
                <button
                    class="text-dim inline-flex items-center gap-1 transition-colors
                        hover:text-white"
                    :aria-expanded="open"
                    @click="open = !open"
                >
                    <Icon
                        name="heroicons:chevron-right"
                        size="12"
                        class="transition-transform"
                        :class="{ 'rotate-90': open }"
                    />
                    {{ block.entries.length }} excerpts in a row
                </button>
            </div>
        </div>
        <ol v-if="open" class="border-border mt-2 space-y-1.5 border-t pt-2">
            <li v-for="row in block.rows" :key="tracklistRowKey(row)">
                <WatchTracklistRow
                    :row="row"
                    :active="row === activeRow"
                    :can-hide="canHide"
                    @seek="emit('seek', $event)"
                    @hide="emit('hide', $event)"
                />
            </li>
        </ol>
    </div>
</template>
