<script setup lang="ts">
import type { LibraryMapSummary } from '~/types/libraryMap';

// What an expedition uncovered (docs/LIBRARY_MAP.md): the watch page comes here after its last
// scene. The expedition is the last one started in this browser.
definePageMeta({ middleware: ['auth'] });
useHead({ title: 'Expedition' });

const store = useLibraryMapStore();
const settingsStore = useSettingsStore();
const { load: loadStored, play, start } = useExpedition();

const expedition = shallowRef<StoredExpedition | null>(null);
const summary = ref<LibraryMapSummary | null>(null);
const loading = ref(true);
const starting = ref(false);
const error = ref('');

let seq = 0;
async function load() {
    if (!store.canExpedition || !expedition.value) {
        loading.value = false;
        return;
    }
    const mine = ++seq;
    try {
        const result = await useApiLibraryMap().fetchSummary(
            expedition.value.items.map((i) => i.sceneId),
        );
        if (mine !== seq) return;
        summary.value = result;
        error.value = '';
    } catch (e) {
        if (mine === seq) error.value = e instanceof Error ? e.message : 'Failed to load';
    } finally {
        if (mine === seq) loading.value = false;
    }
}

onMounted(() => {
    expedition.value = loadStored();
    load();
});
watch(() => store.canExpedition, load);

// The last watch is recorded while this page opens: its event brings the final figures
let timer: ReturnType<typeof setTimeout> | null = null;
watch(
    () => store.version,
    () => {
        if (timer) clearTimeout(timer);
        timer = setTimeout(load, 300);
    },
);
onBeforeUnmount(() => {
    seq++;
    if (timer) clearTimeout(timer);
});

const explored = computed(() => summary.value?.scenes.filter((s) => s.watched).length ?? 0);
const firstLights = computed(() => summary.value?.zones.filter((z) => z.first) ?? []);
const grown = computed(() => summary.value?.zones.filter((z) => !z.first) ?? []);

/** Position of the first scene not watched yet, -1 when the expedition is over. */
const nextIndex = computed(() => {
    const s = summary.value;
    if (!s || !expedition.value) return -1;
    const dark = new Set(s.scenes.filter((e) => !e.watched).map((e) => e.scene.id));
    return expedition.value.items.findIndex((i) => dark.has(i.sceneId));
});

const again = async () => {
    const e = expedition.value;
    if (!e || starting.value) return;
    starting.value = true;
    error.value = '';
    try {
        // Another dark zone when it was picked at random: the place is the one it was drawn from
        await start({
            path: e.path,
            place: e.pick ? '' : e.place,
            pick: e.pick,
            count: e.items.length,
        });
    } catch (err) {
        error.value = err instanceof Error ? err.message : 'The expedition could not start';
    } finally {
        starting.value = false;
    }
};

const zoneLink = (ref: string) => {
    const by = mapRefGrouping(ref);
    return {
        path: LIBRARY_MAP_PATH,
        query: mapQuery({
            ...defaultMapState(),
            path: [ref],
            by: by ? mapGrouping(by).opens : 'scenes',
        }),
    };
};
</script>

<template>
    <div class="mx-auto max-w-6xl px-4 py-6 sm:px-5">
        <NuxtLink
            :to="LIBRARY_MAP_PATH"
            class="text-dim inline-flex items-center gap-1.5 text-xs hover:text-white"
        >
            <Icon name="heroicons:arrow-left" size="12" />
            Library map
        </NuxtLink>

        <div v-if="loading" class="flex h-64 items-center justify-center">
            <LoadingSpinner />
        </div>
        <div
            v-else-if="!expedition || !store.canExpedition"
            class="text-dim flex h-64 flex-col items-center justify-center gap-3 text-sm"
        >
            <Icon :name="LIBRARY_MAP_ICON" size="28" />
            <p>No expedition yet. Start one from the map.</p>
        </div>
        <template v-else>
            <header class="mt-3 flex flex-wrap items-end justify-between gap-3">
                <div class="min-w-0">
                    <h1 class="truncate text-lg font-semibold text-white">
                        {{ expedition.place ? `Expedition: ${expedition.place}` : 'Expedition' }}
                    </h1>
                    <p v-if="summary" class="text-dim mt-1 text-xs">
                        {{ explored }} of {{ scenesText(summary.scenes.length) }} uncovered. You
                        have now explored
                        {{ formatShare(summary.watched.scenes, summary.total.scenes) }} of the
                        library.
                    </p>
                </div>
                <div class="flex gap-2">
                    <button
                        v-if="nextIndex >= 0"
                        type="button"
                        class="border-border hover:border-border-hover h-8 rounded-lg border px-3
                            text-xs font-medium text-white"
                        @click="play(expedition, nextIndex)"
                    >
                        Continue
                    </button>
                    <button
                        type="button"
                        class="bg-lava text-on-lava flex h-8 items-center gap-1.5 rounded-lg px-3
                            text-xs font-semibold hover:opacity-90 disabled:opacity-50"
                        :disabled="starting"
                        @click="again"
                    >
                        <Icon name="heroicons:rocket-launch" size="14" />
                        New expedition
                    </button>
                </div>
            </header>

            <ErrorAlert v-if="error" :message="error" class="mt-4" />

            <template v-if="summary">
                <LibraryMapSceneGrid
                    class="mt-5"
                    :scenes="summary.scenes"
                    :show-names="settingsStore.libraryMapShowNames"
                />
                <section
                    v-for="group in [
                        {
                            title: 'First light',
                            hint: 'Zones you had never entered',
                            zones: firstLights,
                        },
                        { title: 'Fog pushed back', hint: '', zones: grown },
                    ].filter((g) => g.zones.length)"
                    :key="group.title"
                    class="mt-6"
                >
                    <h2 class="text-sm font-semibold text-white">{{ group.title }}</h2>
                    <p v-if="group.hint" class="text-dim text-xs">{{ group.hint }}</p>
                    <ul class="mt-2 flex flex-wrap gap-2">
                        <li v-for="z in group.zones" :key="z.ref">
                            <NuxtLink
                                :to="zoneLink(z.ref)"
                                class="border-border bg-surface hover:border-lava/40 flex
                                    items-center gap-2 rounded-lg border px-2.5 py-1.5 text-xs"
                            >
                                <Icon :name="mapGrouping(z.by).icon" size="13" class="text-lava" />
                                <span class="max-w-48 truncate text-white">{{ z.name }}</span>
                                <span class="text-emerald font-mono">+{{ z.gained }}</span>
                                <span class="text-dim font-mono">
                                    {{ formatShare(z.watched, z.scenes) }}
                                </span>
                            </NuxtLink>
                        </li>
                    </ul>
                </section>
            </template>
        </template>
    </div>
</template>
