<script setup lang="ts">
import type { PmvSource } from '~/types/pmv';

// Markers by label, tag, actor or studio: the same filters as the markers page.
const emit = defineEmits<{ add: [source: PmvSource] }>();

const { state, activeCount, reset, options, loadOptions } = useMarkerFilters(ref('recent'), true, {
    url: false,
    alwaysEnabled: true,
});
onMounted(() => void loadOptions());

const add = () =>
    emit('add', {
        kind: 'markers',
        labels: [...state.labels],
        marker_tags: [...state.markerTags],
        tags: [...state.tags],
        actors: [...state.actors],
        studio: state.studio,
        ranges_only: state.rangesOnly,
    });
</script>

<template>
    <div class="space-y-2">
        <MarkersFiltersPanel
            :state="state"
            :options="options"
            :active-count="activeCount"
            with-labels
            @reset="reset"
        />
        <button
            type="button"
            class="bg-lava hover:bg-lava-glow rounded-lg px-3 py-1.5 text-xs font-semibold
                text-white"
            @click="add"
        >
            {{ activeCount ? 'Use these markers' : 'Use all my markers' }}
        </button>
    </div>
</template>
