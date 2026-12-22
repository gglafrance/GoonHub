<script setup lang="ts">
import type {
    LibraryMapComparison,
    LibraryMapLevel,
    LibraryMapScene,
    LibraryMapScenePage,
    LibraryMapSceneFilter,
} from '~/types/libraryMap';

// Library map (docs/LIBRARY_MAP.md): the library as a treemap covered by a fog that recedes
// where the user watched the scenes. Its whole state is in the URL: a zone opens as another
// place (its own zones, then its scenes) and the browser's back button comes back.
definePageMeta({ middleware: ['auth'] });
useHead({ title: 'Library map' });

const route = useRoute();
const router = useRouter();
const perms = useMyPermissions();
const store = useLibraryMapStore();
const settingsStore = useSettingsStore();
const authStore = useAuthStore();
const api = useApiLibraryMap();

const PAGE_SIZE = 48;

const state = computed(() => parseMapQuery(route.query));
const showNames = computed(() => settingsStore.libraryMapShowNames);
const asScenes = computed(() => state.value.by === 'scenes');
const grouping = computed(() => (state.value.by === 'scenes' ? null : mapGrouping(state.value.by)));

const go = (patch: Partial<MapState>, replace = false) => {
    const to = { query: mapQuery({ ...state.value, ...patch }) };
    return replace ? router.replace(to) : router.push(to);
};

const groupings = computed(() =>
    mapGroupingsIn(state.value.path)
        .map(mapGrouping)
        .filter((g) => (g.permissions ?? []).every((p) => perms.has(p))),
);

// --- Loading ---

const level = shallowRef<LibraryMapLevel | null>(null);
const scenes = shallowRef<LibraryMapScenePage | null>(null);
const comparison = shallowRef<LibraryMapComparison | null>(null);
const discoveries = ref<LibraryMapScene[]>([]);
/** The state the zones or scenes shown were loaded for */
const shown = shallowRef<MapState | null>(null);
const loading = ref(true);
const error = ref('');
let seq = 0;

const seen = shallowRef<SeenShares>({});
const seenStorageKey = computed(() => `goonhub:library-map:seen:${authStore.user?.id ?? 0}`);
const readSeen = () => {
    try {
        return parseSeenShares(localStorage.getItem(seenStorageKey.value));
    } catch {
        return {};
    }
};

async function load(silent = false) {
    // Leaving the page changes the route too
    if (!store.canUse || route.path !== LIBRARY_MAP_PATH) return;
    const mine = ++seq;
    const s = state.value;
    if (!silent) loading.value = true;
    try {
        if (s.by === 'scenes') {
            const page = await api.fetchScenes(s.path, s.show, s.page, PAGE_SIZE);
            if (mine !== seq) return;
            scenes.value = page;
            level.value = null;
            comparison.value = null;
        } else {
            const query = {
                by: s.by,
                path: s.path,
                size: s.size,
                offset: s.offset,
                limit: mapZoneLimit(window.innerWidth, store.status?.max_zones ?? 120),
            };
            const [next, compared] = await Promise.all([
                api.fetchLevel(query),
                s.friend && store.canCompare
                    ? api.fetchComparison(s.friend, query).catch(() => null)
                    : null,
            ]);
            if (mine !== seq) return;
            // A folder without subfolders: its files
            if (!next.zones.length && next.none?.scenes_only && !s.offset) {
                await go({ by: 'scenes', page: 1, show: '' }, true);
                return;
            }
            // What was lit the last time these zones were on screen
            seen.value = readSeen();
            level.value = next;
            comparison.value = compared;
            scenes.value = null;
            if (!compared) remember(s, next);
        }
        shown.value = s;
        error.value = '';
    } catch (e) {
        if (mine !== seq) return;
        error.value = e instanceof Error ? e.message : 'The map could not be loaded';
        level.value = null;
        scenes.value = null;
    } finally {
        if (mine === seq) loading.value = false;
    }
}

/** Keeps the shares now on screen: the next reveal starts from there. */
function remember(s: MapState, l: LibraryMapLevel) {
    const now: SeenShares = {};
    for (const zone of [...l.zones, ...(l.none ? [l.none] : [])]) {
        const share = zoneShare(zone, s.size);
        if (share > 0) now[seenKey(s.path, zone.ref)] = Math.round(share * 10000) / 10000;
    }
    try {
        localStorage.setItem(seenStorageKey.value, JSON.stringify(rememberShares(readSeen(), now)));
    } catch {
        // private browsing or full storage: the reveal plays again
    }
}

const canExpedition = computed(() => store.canExpedition);
const atRoot = computed(() => !state.value.path.length && !asScenes.value);
async function loadDiscoveries() {
    if (!store.canUse || !atRoot.value) return;
    try {
        discoveries.value = (await api.fetchDiscoveries(6)).scenes;
    } catch {
        discoveries.value = [];
    }
}

watch([() => route.fullPath, () => store.canUse], () => load());
watch([atRoot, () => store.canUse], loadDiscoveries);
onMounted(() => {
    load();
    loadDiscoveries();
});

// Something was watched (another tab or device): reload shortly after, once the tab is visible
let timer: ReturnType<typeof setTimeout> | null = null;
let stale = false;
const refresh = () => {
    if (document.hidden) {
        stale = true;
        return;
    }
    stale = false;
    if (timer) clearTimeout(timer);
    timer = setTimeout(() => {
        load(true);
        loadDiscoveries();
    }, 3000);
};
const onVisible = () => {
    if (stale && !document.hidden) refresh();
};
watch(() => store.version, refresh);
onMounted(() => document.addEventListener('visibilitychange', onVisible));
onBeforeUnmount(() => {
    seq++;
    if (timer) clearTimeout(timer);
    document.removeEventListener('visibilitychange', onVisible);
});

// --- What is shown ---

const total = computed(() => level.value?.total ?? scenes.value?.total ?? null);
const watched = computed(() => level.value?.watched ?? scenes.value?.watched ?? null);
const left = computed(() => (total.value ? total.value.scenes - (watched.value?.scenes ?? 0) : 0));

const crumbs = computed(() =>
    mapCrumbs(state.value, level.value?.path ?? scenes.value?.path ?? [], showNames.value),
);
// Name of the place, '' for the whole library and for a zone never entered
const place = computed(() => {
    const name = state.value.path.length ? crumbs.value.at(-1)?.name : '';
    return name && name !== UNKNOWN_NAME ? name : '';
});

const tiles = computed(() =>
    level.value && shown.value
        ? mapTiles(level.value, shown.value, {
              showNames: showNames.value,
              comparison: comparison.value,
          })
        : [],
);
const cappedTiles = computed(() => tiles.value.filter((t) => t.capped));
const placeKey = computed(() => {
    const s = shown.value;
    return s ? JSON.stringify([s.by, s.path, s.offset, s.size]) : '';
});

const noneName = computed(() => level.value?.none?.name ?? '');
const hasNone = computed(() => !!level.value?.none && !level.value.none.scenes_only);

const neglected = computed(() =>
    state.value.offset || comparison.value ? [] : (level.value?.neglected ?? []),
);

// A place opened from under the map: back up to it (query changes keep the scroll position)
const toTop = () => window.scrollTo({ top: 0 });

const SHOW: { id: LibraryMapSceneFilter; label: string }[] = [
    { id: '', label: 'All' },
    { id: 'dark', label: 'In the dark' },
    { id: 'explored', label: 'Explored' },
];

const pill = (active: boolean) =>
    active
        ? 'border-lava/40 bg-lava/10 text-lava'
        : 'border-border text-dim hover:border-border-hover hover:text-white';
</script>

<template>
    <div class="mx-auto max-w-[1920px] px-4 py-4 sm:px-5">
        <div
            v-if="!store.canUse"
            class="text-dim flex h-64 flex-col items-center justify-center gap-2 text-sm"
        >
            <LoadingSpinner v-if="store.allowed && !store.status" />
            <template v-else>
                <Icon :name="LIBRARY_MAP_ICON" size="28" />
                {{
                    store.allowed
                        ? 'The library map is turned off on this server.'
                        : 'The library map is not available for your account.'
                }}
            </template>
        </div>

        <template v-else>
            <header class="mb-3 flex flex-wrap items-center gap-x-4 gap-y-2">
                <nav aria-label="Place on the map" class="min-w-0 flex-1 basis-60">
                    <ol class="flex flex-wrap items-center gap-1 text-sm">
                        <li
                            v-for="(c, i) in crumbs"
                            :key="i"
                            class="flex min-w-0 items-center gap-1"
                        >
                            <Icon
                                v-if="i"
                                name="heroicons:chevron-right"
                                size="12"
                                class="text-dim shrink-0"
                            />
                            <component
                                :is="i === crumbs.length - 1 ? 'h1' : 'span'"
                                class="min-w-0 font-semibold"
                            >
                                <NuxtLink
                                    :to="{ query: mapQuery(c.state) }"
                                    class="hover:text-lava flex min-w-0 items-center gap-1.5"
                                    :class="i === crumbs.length - 1 ? 'text-white' : 'text-muted'"
                                    :aria-current="i === crumbs.length - 1 ? 'page' : undefined"
                                >
                                    <Icon :name="c.icon" size="14" class="shrink-0" />
                                    <span class="max-w-56 truncate">{{ c.name }}</span>
                                </NuxtLink>
                            </component>
                        </li>
                    </ol>
                    <p
                        v-if="total && watched"
                        class="text-dim mt-1 flex items-center gap-2 text-xs"
                    >
                        <LibraryMapBar
                            :share="total.scenes ? watched.scenes / total.scenes : 0"
                            class="w-24 shrink-0"
                        />
                        <span>
                            <span class="font-mono text-white">
                                {{ formatShare(watched.scenes, total.scenes) }}
                            </span>
                            explored, {{ formatMapCount(watched.scenes) }} of
                            {{ scenesText(total.scenes) }}
                        </span>
                    </p>
                </nav>
                <div class="flex items-center gap-2">
                    <button
                        type="button"
                        class="border-border text-muted hover:border-border-hover flex h-8
                            items-center gap-1.5 rounded-lg border px-2.5 text-xs hover:text-white"
                        :aria-pressed="showNames"
                        :title="
                            showNames
                                ? 'Hide the names of what you never watched'
                                : 'Show the names of what you never watched'
                        "
                        @click="settingsStore.setLibraryMapShowNames(!showNames)"
                    >
                        <Icon
                            :name="showNames ? 'heroicons:eye' : 'heroicons:eye-slash'"
                            size="14"
                        />
                        <span class="hidden sm:inline">Names</span>
                    </button>
                    <LibraryMapExpedition
                        v-if="canExpedition"
                        :path="state.path"
                        :place="place"
                        :by="state.by === 'scenes' ? '' : state.by"
                        :left="left"
                    />
                </div>
            </header>

            <!-- What the zones are, and how they are drawn -->
            <div class="mb-3 flex flex-wrap items-center gap-x-4 gap-y-2">
                <div
                    class="-mx-4 flex max-w-[100vw] gap-1.5 overflow-x-auto px-4 sm:mx-0
                        sm:flex-wrap sm:px-0"
                    role="group"
                    aria-label="Group by"
                >
                    <button
                        v-for="g in groupings"
                        :key="g.id"
                        type="button"
                        class="flex h-8 shrink-0 items-center gap-1.5 rounded-lg border px-2.5
                            text-xs font-medium"
                        :class="pill(state.by === g.id)"
                        :aria-pressed="state.by === g.id"
                        @click="go({ by: g.id, offset: 0 })"
                    >
                        <Icon :name="g.icon" size="13" />
                        {{ g.label }}
                    </button>
                    <button
                        type="button"
                        class="flex h-8 shrink-0 items-center gap-1.5 rounded-lg border px-2.5
                            text-xs font-medium"
                        :class="pill(asScenes)"
                        :aria-pressed="asScenes"
                        @click="go({ by: 'scenes', page: 1, show: '' })"
                    >
                        <Icon name="heroicons:film" size="13" />
                        Scenes
                    </button>
                </div>

                <div v-if="asScenes" class="flex gap-1.5" role="group" aria-label="Show">
                    <button
                        v-for="s in SHOW"
                        :key="s.id"
                        type="button"
                        class="h-8 rounded-lg border px-2.5 text-xs font-medium"
                        :class="pill(state.show === s.id)"
                        :aria-pressed="state.show === s.id"
                        @click="go({ show: s.id, page: 1 })"
                    >
                        {{ s.label }}
                    </button>
                </div>
                <div v-else class="flex flex-wrap items-center gap-1.5 md:ml-auto">
                    <button
                        v-if="hasNone"
                        type="button"
                        class="h-8 rounded-lg border px-2.5 text-xs font-medium"
                        :class="pill(!state.hideNone)"
                        :aria-pressed="!state.hideNone"
                        :title="`Show the scenes of &quot;${noneName}&quot; on the map`"
                        @click="go({ hideNone: !state.hideNone }, true)"
                    >
                        {{ noneName }}
                    </button>
                    <div
                        class="border-border flex rounded-lg border p-0.5"
                        role="group"
                        aria-label="Zone size"
                    >
                        <button
                            v-for="s in [
                                { id: 'scenes' as const, label: 'By scenes' },
                                { id: 'duration' as const, label: 'By duration' },
                            ]"
                            :key="s.id"
                            type="button"
                            class="rounded-md px-2 py-1 text-[11px] font-medium"
                            :class="
                                state.size === s.id
                                    ? 'bg-lava/15 text-lava'
                                    : 'text-dim hover:text-white'
                            "
                            :aria-pressed="state.size === s.id"
                            @click="go({ size: s.id, offset: 0 }, true)"
                        >
                            {{ s.label }}
                        </button>
                    </div>
                    <div
                        class="border-border flex rounded-lg border p-0.5"
                        role="group"
                        aria-label="View"
                    >
                        <button
                            v-for="v in [
                                { id: 'map' as const, icon: 'heroicons:map', label: 'Map' },
                                {
                                    id: 'list' as const,
                                    icon: 'heroicons:list-bullet',
                                    label: 'List',
                                },
                            ]"
                            :key="v.id"
                            type="button"
                            class="flex items-center gap-1 rounded-md px-2 py-1 text-[11px]
                                font-medium"
                            :class="
                                state.view === v.id
                                    ? 'bg-lava/15 text-lava'
                                    : 'text-dim hover:text-white'
                            "
                            :aria-pressed="state.view === v.id"
                            @click="go({ view: v.id }, true)"
                        >
                            <Icon :name="v.icon" size="12" />
                            {{ v.label }}
                        </button>
                    </div>
                </div>
            </div>

            <LibraryMapFriend
                v-if="store.canCompare && !asScenes"
                class="mb-3"
                :friend="state.friend"
                :comparison="comparison"
                :path="state.path"
                @select="(id) => go({ friend: id }, true)"
            />

            <ErrorAlert v-if="error" :message="error" class="mb-3" />

            <!-- Scenes -->
            <template v-if="asScenes">
                <div v-if="!scenes && loading" class="flex h-64 items-center justify-center">
                    <LoadingSpinner label="Loading the scenes..." />
                </div>
                <template v-else-if="scenes">
                    <p v-if="!scenes.scenes.length" class="text-dim py-16 text-center text-sm">
                        {{
                            state.show === 'dark'
                                ? 'Nothing left in the dark here.'
                                : state.show === 'explored'
                                  ? 'Nothing explored here yet.'
                                  : 'No scenes here.'
                        }}
                    </p>
                    <Pagination
                        v-if="scenes.matching > PAGE_SIZE"
                        class="mb-4"
                        position="top"
                        :model-value="state.page"
                        :total="scenes.matching"
                        :limit="PAGE_SIZE"
                        @update:model-value="(page) => go({ page })"
                    />
                    <LibraryMapSceneGrid
                        :scenes="scenes.scenes"
                        :show-names="showNames"
                        :class="loading ? 'opacity-60' : ''"
                    />
                    <Pagination
                        v-if="scenes.matching > PAGE_SIZE"
                        class="mt-5"
                        :model-value="state.page"
                        :total="scenes.matching"
                        :limit="PAGE_SIZE"
                        @update:model-value="(page) => go({ page })"
                    />
                </template>
            </template>

            <!-- Zones -->
            <template v-else-if="grouping">
                <div v-if="!level && loading" class="flex h-64 items-center justify-center">
                    <LoadingSpinner label="Drawing the map..." />
                </div>
                <template v-else-if="level">
                    <p v-if="!tiles.length" class="text-dim py-16 text-center text-sm">
                        No {{ grouping.many }} here.
                    </p>
                    <LibraryMapTreemap
                        v-else-if="state.view === 'map'"
                        class="h-[clamp(20rem,calc(100dvh-var(--app-header-h)-var(--app-bottom-nav-h)-14rem),64rem)]"
                        :class="loading ? 'opacity-60' : ''"
                        :tiles="tiles"
                        :place-key="placeKey"
                        :seen="seen"
                        :label="`Map of the ${grouping.many}. Arrow keys move between zones, plus and minus zoom.`"
                    />
                    <LibraryMapZoneList
                        v-else
                        :tiles="tiles"
                        :show-names="showNames"
                        :size="state.size"
                        :zone-heading="grouping.label"
                    />

                    <div class="text-dim mt-2 space-y-1 text-[11px]">
                        <p>
                            {{ formatMapCount(level.zones_started) }} of
                            {{ formatMapCount(level.zones_total) }}
                            {{ level.zones_total === 1 ? grouping.one : grouping.many }} started,
                            {{ formatMapCount(level.zones_done) }} fully explored.
                            <NuxtLink
                                v-if="state.offset"
                                :to="{ query: mapQuery({ ...state, offset: 0 }) }"
                                class="text-lava hover:underline"
                            >
                                Back to the largest
                            </NuxtLink>
                        </p>
                        <p v-if="level.overlaps">
                            Zones overlap: a scene with several {{ grouping.many }} is in each of
                            them, so their figures do not add up to the total.
                        </p>
                        <p v-if="cappedTiles.length && state.view === 'map'">
                            Drawn smaller than to scale, to leave room for the others:
                            {{ cappedTiles.map((t) => t.label).join(', ') }}.
                        </p>
                        <p v-if="store.status">
                            A scene is explored after {{ store.status.watched_min_seconds }} seconds
                            or {{ store.status.watched_min_percent }}% of it watched, whichever is
                            shorter.
                        </p>
                    </div>

                    <section v-if="neglected.length && level.total.scenes > 50" class="mt-6">
                        <h2 class="mb-2 text-sm font-semibold text-white">
                            Largest zones still in the dark
                        </h2>
                        <ul class="grid gap-2 sm:grid-cols-2 xl:grid-cols-5">
                            <li v-for="z in neglected" :key="z.ref">
                                <NuxtLink
                                    :to="{ query: mapQuery(openMapZone(state, z)) }"
                                    class="border-border bg-surface hover:border-lava/40 block
                                        rounded-lg border px-3 py-2.5"
                                    @click="toTop"
                                >
                                    <span
                                        class="block truncate text-xs font-medium"
                                        :class="
                                            zoneNamed(z, showNames)
                                                ? 'text-white'
                                                : 'text-dim tracking-widest'
                                        "
                                    >
                                        {{ zoneLabel(z, showNames) }}
                                    </span>
                                    <span class="text-dim mt-0.5 block text-[11px]">
                                        {{ formatShare(z.watched, z.scenes) }} of
                                        {{ scenesText(z.scenes) }}
                                    </span>
                                </NuxtLink>
                            </li>
                        </ul>
                    </section>

                    <section v-if="atRoot && discoveries.length" class="mt-6">
                        <h2 class="mb-2 text-sm font-semibold text-white">Recent discoveries</h2>
                        <LibraryMapSceneGrid :scenes="discoveries" :show-names="showNames" />
                    </section>
                </template>
            </template>
        </template>
    </div>
</template>
