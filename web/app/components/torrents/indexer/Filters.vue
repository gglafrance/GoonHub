<script setup lang="ts">
// Filters panel of Torrents > Search: trackers, source, categories, tags, size, dates,
// seeders and switches. Every change goes to the URL (page 1).
import type { TrackerAccountView, TrackerFacets, TrackerSearchState } from '~/types/trackerIndex';

const props = defineProps<{
    state: TrackerSearchState;
    accounts: TrackerAccountView[];
    facets: TrackerFacets | null;
}>();
const emit = defineEmits<{ update: [patch: Partial<TrackerSearchState>] }>();

const count = computed(() => trackerActiveFilterCount(props.state));
const update = (patch: Partial<TrackerSearchState>) => emit('update', patch);

function reset() {
    const d = defaultTrackerSearchState();
    update({
        trackers: d.trackers,
        source: d.source,
        categories: d.categories,
        tags: d.tags,
        excludeTags: d.excludeTags,
        sizeMin: d.sizeMin,
        sizeMax: d.sizeMax,
        addedAfter: d.addedAfter,
        addedBefore: d.addedBefore,
        minSeeders: d.minSeeders,
        freeleech: d.freeleech,
        hideDead: d.hideDead,
        showExcluded: d.showExcluded,
    });
}

const categoryGroups = computed(() =>
    (props.facets?.categories ?? []).filter(
        (g) => props.state.trackers.length === 0 || props.state.trackers.includes(g.tracker),
    ),
);
const tagSuggestions = computed(() => props.facets?.tags ?? []);
</script>

<template>
    <aside class="glass-panel space-y-4 p-3">
        <div class="flex items-center justify-between">
            <h2 class="text-xs font-semibold text-white">Filters</h2>
            <button
                v-if="count"
                type="button"
                class="text-dim text-[11px] hover:text-white"
                @click="reset"
            >
                Reset ({{ count }})
            </button>
        </div>
        <TorrentsIndexerFiltersTrackers
            :accounts="accounts"
            :selected="state.trackers"
            :source="state.source"
            @update="update"
        />
        <TorrentsIndexerFiltersOptions :state="state" @update="update" />
        <TorrentsIndexerFiltersTags
            label="With all the tags"
            :values="state.tags"
            :suggestions="tagSuggestions"
            @change="update({ tags: $event })"
        />
        <TorrentsIndexerFiltersTags
            label="Without the tags"
            :values="state.excludeTags"
            :suggestions="tagSuggestions"
            exclude
            @change="update({ excludeTags: $event })"
        />
        <TorrentsIndexerFiltersRanges :state="state" @update="update" />
        <TorrentsIndexerFiltersCategories
            v-if="categoryGroups.length"
            :groups="categoryGroups"
            :selected="state.categories"
            @change="update({ categories: $event })"
        />
    </aside>
</template>
