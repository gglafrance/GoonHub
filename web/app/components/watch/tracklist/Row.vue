<script setup lang="ts">
import type { TracklistRow } from '~/utils/tracklist';

// A line of the tracklist: an excerpt, or a passage found in no other video
defineProps<{ row: TracklistRow; active: boolean; canHide: boolean }>();
const emit = defineEmits<{ seek: [time: number]; hide: [segmentIds: number[]] }>();
</script>

<template>
    <WatchTracklistEntry
        v-if="row.kind === 'entry'"
        :entry="row.entry"
        :active="active"
        :can-hide="canHide"
        @seek="emit('seek', $event)"
        @hide="emit('hide', $event)"
    />
    <button
        v-else
        class="border-border text-dim hover:border-border-hover flex w-full items-center gap-3
            rounded-lg border border-dashed px-2 py-1.5 text-left transition-colors
            hover:text-white"
        :class="{ 'border-lava/40 text-white': active }"
        title="Nothing in the library matches here. It may hold several parts"
        @click="emit('seek', row.start)"
    >
        <span class="font-mono">{{ formatSegmentRange(row.start, row.end) }}</span>
        <span>Not identified</span>
    </button>
</template>
