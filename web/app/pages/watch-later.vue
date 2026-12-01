<script setup lang="ts">
import type { WatchLaterItem } from '~/types/watchLater';
import type { PickedItem, PickerTab } from '~/utils/picker';
import { seededShuffle } from '~/composables/usePlaylistPlayer';

// Watch later queue (docs/WATCH_LATER.md): play all or shuffle (the watch page plays it like a
// playlist), reorder, remove, clear the watched items, add from the search picker.
definePageMeta({ middleware: ['auth'] });
useHead({ title: 'Watch Later' });

const router = useRouter();
const api = useApiWatchLater();
const store = useWatchLaterStore();
const { formatDuration } = useFormatter();

const items = ref<WatchLaterItem[]>([]);
const maxItems = ref(0);
const loading = ref(true);
const error = ref('');
const showClearAll = ref(false);
const showPicker = ref(false);

const queue = computed(() => watchLaterQueueItems(items.value));
const totalDuration = computed(() => watchLaterTotalDuration(queue.value));
const watchedCount = computed(() => items.value.filter((i) => i.watched_at).length);
const pickerTabs = computed<PickerTab[]>(() =>
    store.canQueueMarkers ? ['scenes', 'markers'] : ['scenes'],
);
const pickerExclude = computed(() => ({
    scenes: [...store.sceneIds],
    markers: [...store.markerIds],
}));

let seq = 0;
const load = async () => {
    if (!store.canUse) {
        loading.value = false;
        return;
    }
    const mine = ++seq;
    try {
        const list = await api.fetchWatchLater();
        if (mine !== seq) return;
        items.value = list.items;
        maxItems.value = list.max_items;
        error.value = '';
    } catch (e: unknown) {
        if (mine === seq) error.value = e instanceof Error ? e.message : 'Failed to load the queue';
    } finally {
        if (mine === seq) loading.value = false;
    }
};

onMounted(load);
// The queue changed (this page, a card, another tab or device): reload it
let reloadTimer: ReturnType<typeof setTimeout> | null = null;
watch(
    () => store.version,
    () => {
        if (reloadTimer) clearTimeout(reloadTimer);
        reloadTimer = setTimeout(load, 250);
    },
);
watch(() => store.canUse, load);
onBeforeUnmount(() => {
    if (reloadTimer) clearTimeout(reloadTimer);
});

const play = (index: number, shuffleSeed = 0) => {
    const item = queue.value[index];
    if (!item) return;
    router.push({
        path: `/watch/${item.sceneId}`,
        query: watchLaterItemQuery(item, shuffleSeed ? 0 : index, shuffleSeed),
    });
};

const shuffle = () => {
    if (queue.value.length === 0) return;
    const seed = Math.floor(Math.random() * 0xffffffff) || 1;
    const first = seededShuffle(queue.value.length, seed)[0];
    if (first !== undefined) play(first, seed);
};

const move = async (from: number, to: number) => {
    if (from === to) return;
    const next = moveListItem(items.value, from, to);
    items.value = next;
    seq++;
    try {
        await api.reorderWatchLater(next.map((i) => i.id));
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to reorder';
        await load();
    }
};

const remove = async (item: WatchLaterItem) => {
    items.value = items.value.filter((i) => i.id !== item.id);
    try {
        if (item.marker) await store.remove({ markerIds: [item.marker.id] });
        else await store.remove({ sceneIds: [item.scene.id] });
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to remove';
        await load();
    }
};

const clear = async (watchedOnly: boolean) => {
    showClearAll.value = false;
    try {
        await api.clearWatchLater(watchedOnly);
        await Promise.all([store.refresh(), load()]);
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to clear the queue';
    }
};

const onPicked = async (picked: PickedItem[]) => {
    showPicker.value = false;
    const sceneIds: number[] = [];
    const markerIds: number[] = [];
    for (const p of picked) {
        if (p.kind === 'scene') sceneIds.push(p.scene.id);
        else markerIds.push(p.marker.id);
    }
    if (sceneIds.length + markerIds.length === 0) return;
    try {
        await store.add({ sceneIds, markerIds });
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to add';
    }
};
</script>

<template>
    <div class="mx-auto max-w-5xl px-4 py-6 sm:px-6">
        <div class="mb-5 flex flex-wrap items-end justify-between gap-3">
            <div class="min-w-0">
                <h1 class="flex items-center gap-2 text-lg font-semibold text-white sm:text-xl">
                    <Icon :name="WATCH_LATER_ICON" size="20" class="text-lava" />
                    Watch Later
                </h1>
                <p class="text-dim mt-1 font-mono text-xs">
                    {{ items.length }} item{{ items.length === 1 ? '' : 's' }}
                    <template v-if="totalDuration > 0">
                        &middot; {{ formatDuration(totalDuration) }}
                    </template>
                    <template v-if="maxItems > 0"> &middot; max {{ maxItems }} </template>
                </p>
            </div>
            <WatchLaterActions
                v-if="store.canUse"
                :count="items.length"
                :watched-count="watchedCount"
                @play-all="play(0)"
                @shuffle="shuffle"
                @add="showPicker = true"
                @clear-watched="clear(true)"
                @clear-all="showClearAll = true"
            />
        </div>

        <ErrorAlert v-if="error" :message="error" class="mb-4" />

        <div
            v-if="!store.canUse"
            class="border-border text-dim flex h-32 items-center justify-center rounded-lg border
                border-dashed text-xs"
        >
            Watch later is not available for your account.
        </div>
        <div v-else-if="loading" class="flex justify-center py-16">
            <LoadingSpinner />
        </div>
        <div
            v-else-if="items.length === 0"
            class="border-border flex h-40 flex-col items-center justify-center gap-2 rounded-lg
                border border-dashed px-4 text-center"
        >
            <Icon :name="WATCH_LATER_ICON" size="22" class="text-dim" />
            <p class="text-sm text-white/80">Your queue is empty</p>
            <p class="text-dim max-w-md text-[11px]">
                Hover a scene card and click its clock, press W on the watch page, or select scenes
                and use Watch later. Settings > Player says where new items go.
            </p>
        </div>
        <WatchLaterList v-else :items="items" @play="play" @move="move" @remove="remove" />

        <UiConfirmModal
            :visible="showClearAll"
            title="Clear Watch later?"
            confirm-label="Clear all"
            icon="heroicons:trash"
            @close="showClearAll = false"
            @confirm="clear(false)"
        >
            Every item ({{ items.length }}) leaves the queue. The scenes and markers themselves are
            not touched.
        </UiConfirmModal>

        <LazyPickerModal
            v-if="showPicker"
            :visible="showPicker"
            :tabs="pickerTabs"
            multiple
            :exclude="pickerExclude"
            excluded-label="Queued"
            title="Add to Watch later"
            confirm-label="Add"
            @picked="onPicked"
            @close="showPicker = false"
        />
    </div>
</template>
