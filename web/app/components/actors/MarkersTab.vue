<script setup lang="ts">
import type { MarkerWithScene } from '~/types/marker';

// Markers tab of the actor page: the markers of the scenes this actor appears in
// (GET /markers/all?actor_id=, on scenes still in the library). Search, sort and page are kept
// in the URL under their own keys (mq, msort, mseed, mpage), the scenes tab owning q, sort,
// seed and page.
const props = defineProps<{ actorId: number }>();

const { fetchAllMarkers } = useApiMarkers();
const { fetchProcessingConfig } = useApiJobs();
const { observe } = useAnimatedMarkerPreview();
const { sceneGridClass, sceneGridStyle } = useGridDensity();
const settingsStore = useSettingsStore();

const sortOptions = [
    { value: 'recent', label: 'Recent' },
    { value: 'oldest', label: 'Oldest' },
    { value: 'label_asc', label: 'Label A-Z' },
    { value: 'label_desc', label: 'Label Z-A' },
    { value: 'random', label: 'Random' },
];
const isSort = (v: string) => sortOptions.some((o) => o.value === v);
const positiveInt = (raw: string) => {
    const n = Number(raw);
    return Number.isInteger(n) && n > 0 ? n : undefined;
};

const page = useUrlQueryRef('mpage', 1, positiveInt);
const sort = useUrlQueryRef('msort', 'recent', (raw) => (isSort(raw) ? raw : undefined));
const seed = useUrlQueryRef('mseed', 0, positiveInt);
const urlQuery = useUrlString('mq');
const query = ref(urlQuery.value);
const limit = computed(() => settingsStore.videosPerPage);

const markers = ref<MarkerWithScene[]>([]);
const total = ref(0);
const isLoading = ref(true);
const error = ref<string | null>(null);
const animated = ref(false);

// Drops the answers of an earlier actor, page, sort or search
let requestSeq = 0;

const load = async () => {
    const seq = ++requestSeq;
    isLoading.value = true;
    error.value = null;
    const extra: Record<string, string> = {
        actor_id: String(props.actorId),
        live_only: 'true',
    };
    if (urlQuery.value.trim()) extra.q = urlQuery.value.trim();
    if (sort.value === 'random' && seed.value) extra.seed = String(seed.value);
    try {
        const res = await fetchAllMarkers(page.value, limit.value, sort.value, extra);
        if (seq !== requestSeq) return;
        markers.value = res.data;
        total.value = res.pagination.total_items;
    } catch (err) {
        if (seq !== requestSeq) return;
        error.value = err instanceof Error ? err.message : 'Failed to load markers';
    } finally {
        if (seq === requestSeq) isLoading.value = false;
    }
};

/** Back to the first page (reloading when already there). */
const reloadFromStart = () => {
    if (page.value === 1) load();
    else page.value = 1;
};

onMounted(async () => {
    if (sort.value === 'random' && !seed.value) seed.value = newRandomSeed();
    load();
    try {
        const config = await fetchProcessingConfig();
        animated.value = config.marker_thumbnail_type === 'animated';
    } catch {
        // Static thumbnails (the processing settings are admin only)
    }
});

watch(page, load);
watch(limit, reloadFromStart);
watch(
    () => props.actorId,
    () => {
        markers.value = [];
        total.value = 0;
        reloadFromStart();
    },
);

watch(sort, (value) => {
    seed.value = value === 'random' ? newRandomSeed() : 0;
    reloadFromStart();
});

const reshuffle = () => {
    seed.value = newRandomSeed();
    reloadFromStart();
};

let searchTimer: ReturnType<typeof setTimeout> | null = null;
const onSearchInput = () => {
    if (searchTimer) clearTimeout(searchTimer);
    searchTimer = setTimeout(() => {
        urlQuery.value = query.value;
        reloadFromStart();
    }, 300);
};
onBeforeUnmount(() => {
    if (searchTimer) clearTimeout(searchTimer);
});

// Browser back/forward
watch(urlQuery, (value) => {
    if (value !== query.value) {
        query.value = value;
        reloadFromStart();
    }
});

const hasSearch = computed(() => !!urlQuery.value.trim());
</script>

<template>
    <div>
        <!-- Search and sort, laid out like the scenes tab -->
        <div class="mb-4 flex flex-row gap-2 sm:items-center sm:gap-3">
            <div class="relative flex-1">
                <Icon
                    name="heroicons:magnifying-glass"
                    size="16"
                    class="text-dim absolute top-1/2 left-3 -translate-y-1/2"
                />
                <input
                    v-model="query"
                    type="text"
                    placeholder="Search markers or scenes..."
                    class="border-border bg-surface placeholder:text-dim h-10 w-full rounded-lg
                        border py-2 pr-3 pl-9 text-sm text-white transition-colors
                        focus:border-white/20 focus:outline-none"
                    @input="onSearchInput"
                />
            </div>

            <UiSortSelect v-model="sort" :options="sortOptions" />

            <button
                v-if="sort === 'random'"
                class="border-border bg-surface hover:border-lava/40 hover:bg-lava/10 flex h-10 w-10
                    shrink-0 items-center justify-center rounded-lg border transition-all"
                title="Reshuffle"
                @click="reshuffle()"
            >
                <Icon name="heroicons:arrow-path" size="16" class="text-white" />
            </button>
        </div>

        <ErrorAlert v-if="error" :message="error" />

        <div
            v-else-if="isLoading && markers.length === 0"
            class="flex h-32 items-center justify-center"
        >
            <LoadingSpinner label="Loading markers..." />
        </div>

        <div
            v-else-if="markers.length === 0"
            class="border-border flex h-32 flex-col items-center justify-center rounded-xl border
                border-dashed text-center"
        >
            <Icon name="heroicons:bookmark" size="24" class="text-dim" />
            <p class="text-dim mt-2 text-sm">
                {{ hasSearch ? 'No markers match this search' : 'No markers yet' }}
            </p>
            <p v-if="!hasSearch" class="text-dim mt-1 text-xs">
                Markers added on this actor's scenes show up here
            </p>
        </div>

        <div v-else>
            <Pagination v-model="page" position="top" :total="total" :limit="limit" />

            <div
                class="scene-grid grid justify-center transition-opacity"
                :class="[sceneGridClass, isLoading ? 'opacity-60' : '']"
                :style="sceneGridStyle"
            >
                <MarkersMarkerCard
                    v-for="marker in markers"
                    :key="marker.id"
                    :marker="marker"
                    :to="markerWatchUrl(marker)"
                    :animated="animated"
                    :observe="observe"
                >
                    <template #actions>
                        <div class="flex gap-1">
                            <WatchLaterToggle variant="icon" :marker-id="marker.id" />
                            <MosaicAddMenu variant="icon" :sources="markerSources([marker.id])" />
                            <MarkersPlaylistAddButton variant="icon" :marker-ids="[marker.id]" />
                            <ShareButton
                                variant="icon"
                                label="Share marker"
                                :subject="markerShareSubject(marker)"
                            />
                        </div>
                    </template>
                </MarkersMarkerCard>
            </div>

            <Pagination v-model="page" :total="total" :limit="limit" />
        </div>
    </div>
</template>
