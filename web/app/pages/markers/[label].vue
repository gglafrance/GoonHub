<script setup lang="ts">
import type { MarkerWithScene, SavedMarkerFilterValues } from '~/types/marker';

const route = useRoute();
const { fetchMarkersByLabel } = useApiMarkers();
const { fetchProcessingConfig } = useApiJobs();
const { formatMarkerRange } = useFormatter();
const { observe } = useAnimatedMarkerPreview();
const { sceneGridClass, sceneGridStyle } = useGridDensity();
const { containerClass } = useContentWidth();

// Marker thumbnail type (static or animated)
const markerThumbnailType = ref('static');

const markers = ref<MarkerWithScene[]>([]);
const total = ref(0);
const currentPage = useUrlPagination();
const { limit, showSelector, maxLimit, updatePageSize } = usePageSize();
const isLoading = ref(true);
const error = ref<string | null>(null);

const label = computed(() => decodeURIComponent(route.params.label as string));

// Open in mosaic (docs/MOSAIC.md): the first markers of the page play at once
const mosaicSources = computed(() =>
    markerSources(markers.value.slice(0, MOSAIC_MAX_TILES).map((m) => m.id)),
);

// No sort on this page: markers are listed newest first
const fixedSort = ref('recent');
const {
    enabled: filtersEnabled,
    state: filterState,
    params: filterParams,
    activeCount: filterCount,
    reset: resetFilters,
    options: filterOptions,
    loadOptions: loadFilterOptions,
    snapshot: filterSnapshot,
    applySaved,
} = useMarkerFilters(fixedSort, false);

// "Make a PMV" (docs/PMV.md): the markers listed here
const pmvSource = computed(() =>
    markersPmvSource({
        ...(filtersEnabled.value ? filterSnapshot() : {}),
        labels: [label.value],
    }),
);

const applySavedFilter = (values: SavedMarkerFilterValues) => {
    applySaved(values);
    showFilters.value = true;
    loadFilterOptions();
};
const showFilters = ref(filterCount.value > 0);

const toggleFilters = () => {
    showFilters.value = !showFilters.value;
    if (showFilters.value) loadFilterOptions();
};

const pageTitle = computed(() => label.value || 'Markers');
useHead({ title: pageTitle });

// Dynamic OG metadata
watch(
    [label, total],
    ([l, t]) => {
        if (l) {
            useSeoMeta({
                title: l,
                ogTitle: `${l} - Markers`,
                description: `${l} - ${t} markers on GoonHub`,
                ogDescription: `${l} - ${t} markers on GoonHub`,
            });
        }
    },
    { immediate: true },
);

const loadMarkers = async (page: number) => {
    isLoading.value = true;
    error.value = null;
    try {
        const response = await fetchMarkersByLabel(
            label.value,
            page,
            limit.value,
            filterParams.value,
        );
        markers.value = response.data;
        total.value = response.pagination.total_items;
    } catch (err) {
        error.value = err instanceof Error ? err.message : 'Failed to load markers';
    } finally {
        isLoading.value = false;
    }
};

onMounted(async () => {
    loadMarkers(currentPage.value);
    if (showFilters.value && filtersEnabled.value) loadFilterOptions();
    try {
        const config = await fetchProcessingConfig();
        markerThumbnailType.value = config.marker_thumbnail_type || 'static';
    } catch {
        // Default to static
    }
});

watch(
    () => route.params.label,
    () => {
        currentPage.value = 1;
    },
);

watch(
    () => currentPage.value,
    (newPage) => {
        loadMarkers(newPage);
    },
);

watch(
    () => JSON.stringify(filterParams.value),
    () => {
        if (currentPage.value === 1) loadMarkers(1);
        else currentPage.value = 1;
    },
);

// "Add all to playlist": every marker of this label with the current filters
const playlistFilter = computed(() =>
    markerPlaylistFilter(filterParams.value, { label: label.value }),
);

// Back to the list with its filters, page and scroll position when coming from it
const { backTo } = useNavOrigin();
const goBack = () => backTo('/markers');

definePageMeta({
    middleware: ['auth'],
});
</script>

<template>
    <div class="min-h-screen px-4 py-6 sm:px-5">
        <div :class="containerClass">
            <!-- Back Button -->
            <button
                class="text-dim hover:text-lava mb-4 flex items-center gap-1 text-sm
                    transition-colors"
                @click="goBack"
            >
                <Icon name="heroicons:arrow-left" size="16" />
                Back to Markers
            </button>

            <!-- Header -->
            <div class="mb-4">
                <div class="flex items-center justify-between">
                    <h1 class="text-lg font-semibold text-white">{{ label }}</h1>
                    <div class="flex items-center gap-2">
                        <MarkersFiltersToggle
                            v-if="filtersEnabled"
                            class="py-1"
                            :open="showFilters"
                            :active-count="filterCount"
                            @toggle="toggleFilters"
                        />
                        <MarkersFiltersSavedMenu
                            v-if="filtersEnabled"
                            :snapshot="filterSnapshot"
                            @apply="applySavedFilter"
                        />
                        <MosaicOpenButton
                            :sources="mosaicSources"
                            button-class="border-border bg-panel text-dim hover:border-lava/30 flex
                                items-center gap-1.5 rounded-lg border px-2.5 py-1.5 text-[11px]
                                font-medium transition-all hover:text-white"
                        />
                        <PmvMakeButton
                            v-if="total > 0"
                            :source="pmvSource"
                            button-class="border-border bg-panel text-dim hover:border-lava/30 flex
                                items-center gap-1.5 rounded-lg border px-2.5 py-1.5 text-[11px]
                                font-medium transition-all hover:text-white"
                            compact-label
                        />
                        <MarkersPlaylistAddButton
                            v-if="total > 0"
                            :filter="playlistFilter"
                            :count="total"
                            label="Add all to playlist"
                        />
                        <span
                            class="border-border bg-panel text-dim rounded-full border px-2.5 py-0.5
                                font-mono text-[11px]"
                        >
                            {{ total }} markers
                        </span>
                    </div>
                </div>

                <!-- Advanced filters (setting "Advanced Marker Filters") -->
                <MarkersFiltersPanel
                    v-if="filtersEnabled && showFilters"
                    class="mt-3"
                    :state="filterState"
                    :options="filterOptions"
                    :active-count="filterCount"
                    @reset="resetFilters"
                />
            </div>

            <!-- Label Tag Manager -->
            <MarkersLabelTagManager :label="label" class="mb-6" />

            <!-- Error -->
            <ErrorAlert v-if="error" :message="error" class="mb-4" />

            <!-- Loading State -->
            <div
                v-if="isLoading && markers.length === 0"
                class="flex h-64 items-center justify-center"
            >
                <LoadingSpinner label="Loading markers..." />
            </div>

            <!-- Empty State -->
            <div
                v-else-if="markers.length === 0"
                class="border-border flex h-64 flex-col items-center justify-center rounded-xl
                    border border-dashed text-center"
            >
                <div
                    class="bg-panel border-border flex h-10 w-10 items-center justify-center
                        rounded-lg border"
                >
                    <Icon name="heroicons:bookmark" size="20" class="text-dim" />
                </div>
                <p class="text-muted mt-3 text-sm">No markers found</p>
            </div>

            <!-- Markers Grid -->
            <div v-else>
                <Pagination
                    v-model="currentPage"
                    position="top"
                    :total="total"
                    :limit="limit"
                    :show-page-size-selector="showSelector"
                    :max-limit="maxLimit"
                    @update:limit="
                        (v: number) => {
                            updatePageSize(v);
                            if (currentPage === 1) loadMarkers(1);
                            else currentPage = 1;
                        }
                    "
                />

                <div
                    class="scene-grid grid justify-center"
                    :class="sceneGridClass"
                    :style="sceneGridStyle"
                >
                    <NuxtLink
                        v-for="marker in markers"
                        :key="marker.id"
                        :to="markerWatchUrl(marker)"
                        class="group relative block overflow-hidden rounded-lg transition-transform
                            duration-200"
                    >
                        <!-- Thumbnail -->
                        <div class="relative aspect-video w-full overflow-hidden bg-black/40">
                            <MarkersTagsBadge :tags="marker.tags" :label="marker.label" />

                            <!-- Add to a marker playlist -->
                            <div
                                class="absolute top-1.5 right-1.5 z-10 flex gap-1 opacity-0
                                    transition-opacity group-hover:opacity-100
                                    focus-within:opacity-100"
                            >
                                <WatchLaterToggle variant="icon" :marker-id="marker.id" />
                                <MosaicAddMenu
                                    variant="icon"
                                    :sources="markerSources([marker.id])"
                                />
                                <MarkersPlaylistAddButton
                                    variant="icon"
                                    :marker-ids="[marker.id]"
                                />
                                <ShareButton
                                    variant="icon"
                                    label="Share marker"
                                    :subject="markerShareSubject(marker)"
                                />
                            </div>
                            <video
                                v-if="
                                    markerThumbnailType === 'animated' &&
                                    marker.animated_thumbnail_path
                                "
                                :ref="(el) => observe(el as HTMLVideoElement)"
                                :src="markerThumbnailUrl(marker.id, marker.updated_at, true)"
                                muted
                                loop
                                playsinline
                                preload="none"
                                class="h-full w-full object-contain transition-transform
                                    duration-300 group-hover:scale-105"
                            />
                            <img
                                v-else
                                loading="lazy"
                                :src="markerThumbnailUrl(marker.id, marker.updated_at)"
                                :alt="marker.scene_title"
                                class="h-full w-full object-cover transition-transform duration-300
                                    group-hover:scale-105"
                            />

                            <!-- Gradient overlay -->
                            <div
                                class="pointer-events-none absolute inset-0 bg-linear-to-t
                                    from-black/80 via-black/20 to-transparent"
                            />

                            <!-- Timestamp badge -->
                            <div
                                class="absolute right-1.5 bottom-1.5 rounded bg-black/80 px-1.5
                                    py-0.5 text-[10px] font-semibold text-white/90 tabular-nums
                                    backdrop-blur-sm"
                            >
                                {{ formatMarkerRange(marker.timestamp, marker.end_timestamp) }}
                            </div>
                        </div>

                        <!-- Info -->
                        <div class="border-border bg-surface border-t px-2 py-1.5">
                            <p
                                class="truncate text-xs font-medium text-white
                                    group-hover:text-white"
                            >
                                {{ marker.scene_title }}
                            </p>
                            <NuxtTime
                                :datetime="marker.created_at"
                                class="text-dim mt-0.5 text-[10px]"
                                relative
                            />
                        </div>
                    </NuxtLink>
                </div>

                <Pagination
                    v-model="currentPage"
                    :total="total"
                    :limit="limit"
                    :show-page-size-selector="showSelector"
                    :max-limit="maxLimit"
                    @update:limit="
                        (v: number) => {
                            updatePageSize(v);
                            if (currentPage === 1) loadMarkers(1);
                            else currentPage = 1;
                        }
                    "
                />
            </div>
        </div>
    </div>
</template>
