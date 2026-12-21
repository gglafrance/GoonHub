<script setup lang="ts">
// neutral: only the criteria that mean the same for everyone (the rules of a TV channel,
// docs/TV_CHANNELS.md): nothing about the user's own activity, no file size
defineProps<{ neutral?: boolean }>();

const searchStore = useSearchContext();
// The size filter needs files:view_size
const perms = useMyPermissions();

const showFilters = ref(true);

const resolutionOptions = [
    { value: '', label: 'Any' },
    { value: '4k', label: '4K' },
    { value: '1440p', label: '1440p' },
    { value: '1080p', label: '1080p' },
    { value: '720p', label: '720p' },
    { value: '480p', label: '480p' },
    { value: '360p', label: '360p' },
];
</script>

<template>
    <aside>
        <div class="mb-3 flex items-center justify-between">
            <h3 class="text-xs font-semibold tracking-wide text-white uppercase">Filters</h3>
            <button
                class="text-dim transition-colors hover:text-white"
                @click="showFilters = !showFilters"
            >
                <Icon
                    :name="showFilters ? 'heroicons:chevron-up' : 'heroicons:chevron-down'"
                    size="14"
                />
            </button>
        </div>

        <div v-show="showFilters" class="space-y-1">
            <!-- Tags -->
            <SearchFiltersFilterTags />

            <!-- Marker Labels -->
            <SearchFiltersFilterMarkerLabels v-if="!neutral" />

            <!-- Actors -->
            <SearchFiltersFilterActors />

            <!-- Studio -->
            <SearchFiltersFilterStudio />

            <!-- Source site -->
            <SearchFiltersFilterSource />

            <!-- Duration -->
            <SearchFiltersFilterDuration />

            <!-- File size -->
            <SearchFiltersFilterSize v-if="!neutral && perms.has('files:view_size')" />

            <!-- Library status -->
            <SearchFiltersFilterStatus :neutral="neutral" />

            <!-- Date Range -->
            <SearchFiltersFilterDateRange />

            <!-- Resolution -->
            <SearchFiltersFilterSelect
                v-model="searchStore.resolution"
                title="Resolution"
                icon="heroicons:tv"
                :options="resolutionOptions"
                default-collapsed
            />

            <!-- Liked -->
            <SearchFiltersFilterLiked v-if="!neutral" />

            <!-- Rating -->
            <SearchFiltersFilterRatingRange v-if="!neutral" />

            <!-- Jizz Count -->
            <SearchFiltersFilterJizzRange v-if="!neutral" />

            <!-- Reset -->
            <button
                v-if="searchStore.hasActiveFilters"
                class="text-lava hover:text-lava/80 w-full rounded-md py-2 text-xs font-medium
                    transition-colors"
                @click="
                    searchStore.resetFilters();
                    searchStore.search();
                "
            >
                Reset All Filters
            </button>
        </div>
    </aside>
</template>
