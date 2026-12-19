<script setup lang="ts">
import type { MarkerWithScene } from '~/types/marker';

// Actor page: the markers of the scenes this actor appears in (GET /markers/all?actor_id=, on
// scenes still in the library), with its own sort and pagination (the page URL keeps the
// scenes' ones). Hidden when the actor has no marker.
const props = defineProps<{ actorId: number }>();

const PAGE_SIZE = 12;

const { fetchAllMarkers } = useApiMarkers();
const { fetchProcessingConfig } = useApiJobs();
const { observe } = useAnimatedMarkerPreview();
const { sceneGridClass, sceneGridStyle } = useGridDensity();

const sortOptions = [
    { value: 'recent', label: 'Recent' },
    { value: 'oldest', label: 'Oldest' },
    { value: 'label_asc', label: 'A-Z' },
    { value: 'label_desc', label: 'Z-A' },
];

const markers = ref<MarkerWithScene[]>([]);
const total = ref(0);
const page = ref(1);
const sort = ref('recent');
const isLoading = ref(false);
const loaded = ref(false);
const error = ref<string | null>(null);
const animated = ref(false);

// Drops the answers of an earlier actor, page or sort
let requestSeq = 0;

const load = async () => {
    const seq = ++requestSeq;
    isLoading.value = true;
    error.value = null;
    try {
        const res = await fetchAllMarkers(page.value, PAGE_SIZE, sort.value, {
            actor_id: String(props.actorId),
            live_only: 'true',
        });
        if (seq !== requestSeq) return;
        markers.value = res.data;
        total.value = res.pagination.total_items;
    } catch (err) {
        if (seq !== requestSeq) return;
        error.value = err instanceof Error ? err.message : 'Failed to load markers';
    } finally {
        if (seq === requestSeq) {
            isLoading.value = false;
            loaded.value = true;
        }
    }
};

onMounted(async () => {
    load();
    try {
        const config = await fetchProcessingConfig();
        animated.value = config.marker_thumbnail_type === 'animated';
    } catch {
        // Static thumbnails (the processing settings are admin only)
    }
});

watch(
    () => props.actorId,
    () => {
        markers.value = [];
        total.value = 0;
        loaded.value = false;
        if (page.value === 1) load();
        else page.value = 1;
    },
);

watch(page, load);

watch(sort, () => {
    if (page.value === 1) load();
    else page.value = 1;
});

// Shown once loaded with at least one marker (or an error to report)
const visible = computed(() => loaded.value && (total.value > 0 || !!error.value));
</script>

<template>
    <div v-if="visible">
        <div class="mb-4 flex items-center justify-between gap-2">
            <h2 class="text-sm font-semibold tracking-wide text-white uppercase">Markers</h2>
            <div class="flex items-center gap-2">
                <span
                    class="border-border bg-panel text-dim rounded-full border px-2.5 py-0.5
                        font-mono text-[11px]"
                >
                    {{ total }} {{ total === 1 ? 'marker' : 'markers' }}
                </span>
                <UiSortSelect v-model="sort" :options="sortOptions" />
            </div>
        </div>

        <ErrorAlert v-if="error" :message="error" class="mb-4" />

        <div v-else class="relative">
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

            <Pagination v-if="total > PAGE_SIZE" v-model="page" :total="total" :limit="PAGE_SIZE" />
        </div>
    </div>
</template>
