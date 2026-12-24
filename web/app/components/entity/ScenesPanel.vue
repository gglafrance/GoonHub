<script setup lang="ts">
/** Search, sort, list and selection toolbar of the scenes of an actor or a studio. */
const props = defineProps<{
    list: ReturnType<typeof useEntityScenes>;
}>();

const settingsStore = useSettingsStore();
const {
    kind,
    scenes,
    total,
    ratings,
    sidecars,
    page,
    limit,
    isLoading,
    isTable,
    sort,
    sortOptions,
    onTableSort,
    reshuffle,
    query,
    onSearchInput,
    loadedPages,
    isLoadingMore,
    hasMore,
    loadMore,
    loadPrevious,
    selectMode,
    allSelected,
    selectAllScenes,
    onBulkComplete,
} = props.list;
const {
    hasSelection,
    selectionCount,
    isSelectingAll,
    allPageScenesSelected,
    toggleSceneSelection,
    selectAllOnPage,
    dragSelect,
    clearSelection,
    isSceneSelected,
    getSelectedSceneIDs,
} = props.list.selection;
</script>

<template>
    <!-- Search and Sort Controls -->
    <div class="mb-4 flex flex-row gap-2 sm:items-center sm:gap-3">
        <!-- Search Input -->
        <div class="relative flex-1">
            <Icon
                name="heroicons:magnifying-glass"
                size="16"
                class="text-dim absolute top-1/2 left-3 -translate-y-1/2"
            />
            <input
                v-model="query"
                type="text"
                placeholder="Search scenes..."
                class="border-border bg-surface placeholder:text-dim h-10 w-full rounded-lg border
                    py-2 pr-3 pl-9 text-sm text-white transition-colors focus:border-white/20
                    focus:outline-none"
                @input="onSearchInput"
            />
        </div>

        <!-- Sort Dropdown -->
        <UiSortSelect v-model="sort" :options="sortOptions" />

        <button
            v-if="sort === 'random'"
            class="border-border bg-surface hover:border-lava/40 hover:bg-lava/10 flex h-10 w-10
                shrink-0 items-center justify-center rounded-lg border transition-all"
            title="Reshuffle"
            @click="reshuffle"
        >
            <Icon name="heroicons:arrow-path" size="16" class="text-white" />
        </button>

        <!-- Select mode toggle -->
        <SceneSelectionControls
            :select-mode="selectMode"
            :has-selection="hasSelection"
            :is-selecting-all="isSelectingAll"
            :all-page-scenes-selected="allPageScenesSelected"
            :all-scenes-selected="allSelected"
            :total-scenes="total"
            tall
            hide-actions-mobile
            @update:select-mode="selectMode = $event"
            @deselect-all="clearSelection()"
            @select-page="selectAllOnPage()"
            @select-all="selectAllScenes()"
        />

        <!-- Grid / table -->
        <SceneTableViewControls :page="kind" tall />
    </div>

    <div v-if="isLoading" class="flex h-32 items-center justify-center">
        <LoadingSpinner label="Loading scenes..." />
    </div>

    <div
        v-else-if="scenes.length === 0"
        class="border-border flex h-32 flex-col items-center justify-center rounded-xl border
            border-dashed text-center"
    >
        <Icon name="heroicons:film" size="24" class="text-dim" />
        <p class="text-dim mt-2 text-sm">No scenes found</p>
    </div>

    <div v-else>
        <Pagination
            v-if="!settingsStore.infiniteScroll"
            v-model="page"
            position="top"
            :total="total"
            :limit="limit"
        />
        <SceneListLoadPrevious
            v-else-if="loadedPages.first > 1"
            :first-page="loadedPages.first"
            :loading="isLoadingMore"
            @load-previous="loadPrevious"
        />

        <SceneCollection
            :scenes="scenes"
            :ratings="ratings"
            :likes="sidecars.likes"
            :jizz-counts="sidecars.jizzCounts"
            :watched="sidecars.watched"
            :table="isTable"
            :select-mode="selectMode"
            :is-scene-selected="isSceneSelected"
            :sort="sort"
            default-sort="created_at_desc"
            @toggle-selection="toggleSceneSelection"
            @drag-select="(ids, additive) => dragSelect(ids, additive)"
            @sort="onTableSort"
        />
        <SceneListInfiniteLoader
            v-if="settingsStore.infiniteScroll"
            :has-more="hasMore"
            :loading="isLoadingMore"
            :total="total"
            @load-more="loadMore"
        />
        <Pagination v-else v-model="page" :total="total" :limit="limit" />
    </div>

    <!-- Bulk Toolbar -->
    <BulkToolbar
        v-if="hasSelection"
        :scene-ids="getSelectedSceneIDs()"
        :selection-count="selectionCount"
        :scenes="scenes"
        @clear-selection="clearSelection()"
        @complete="onBulkComplete"
    />
</template>
