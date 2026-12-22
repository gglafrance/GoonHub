<script setup lang="ts">
import type { PlaylistViewMode } from '~/types/playlist';
import type {
    ContentWidth,
    GridDensity,
    SceneListPage,
    SceneListViewMode,
    SceneTableColumn,
} from '~/types/settings';

const settingsStore = useSettingsStore();
// The size column needs files:view_size
const perms = useMyPermissions();
const columnChoices = computed(() =>
    SCENE_TABLE_COLUMNS.filter((c) => fileFieldAllowed(c.id, perms.has)),
);

const densityOptions: { value: GridDensity; label: string; hint: string }[] = [
    { value: 'compact', label: 'Compact', hint: 'More, smaller cards' },
    { value: 'comfortable', label: 'Comfortable', hint: 'Default' },
    { value: 'large', label: 'Large', hint: 'Fewer, bigger cards' },
];

const appGridDensity = computed({
    get: () => settingsStore.draft?.grid_density ?? 'comfortable',
    set: (v: GridDensity) => {
        if (settingsStore.draft) settingsStore.draft.grid_density = v;
    },
});

const appContentWidth = computed({
    get: () => normalizeContentWidth(settingsStore.draft?.content_width),
    set: (v: ContentWidth) => {
        if (settingsStore.draft) settingsStore.draft.content_width = v;
    },
});

const appInfiniteScroll = computed({
    get: () => settingsStore.draft?.infinite_scroll ?? false,
    set: (v: boolean) => {
        if (settingsStore.draft) settingsStore.draft.infinite_scroll = v;
    },
});

const appCardWatchProgress = computed({
    get: () => settingsStore.draft?.card_watch_progress ?? true,
    set: (v: boolean) => {
        if (settingsStore.draft) settingsStore.draft.card_watch_progress = v;
    },
});

// Library map (docs/LIBRARY_MAP.md)
const libraryMap = useLibraryMapStore();
const appMapShowNames = computed({
    get: () => settingsStore.draft?.library_map_show_names ?? false,
    set: (v: boolean) => {
        if (settingsStore.draft) settingsStore.draft.library_map_show_names = v;
    },
});

const pages: { id: SceneListPage; label: string; hint: string }[] = [
    { id: 'search', label: 'Search', hint: 'Search results' },
    { id: 'actor', label: 'Actor', hint: 'Scenes of an actor' },
    { id: 'studio', label: 'Studio', hint: 'Scenes of a studio' },
    { id: 'explorer', label: 'Explorer', hint: 'Scenes of a folder' },
];

// View the playlist page opens in (docs/PLAYLISTS.md, "Views"); a playlist opened before keeps
// the last view used on it in this browser, a link can name one (?view=)
const playlistView = computed({
    get: (): PlaylistViewMode =>
        parsePlaylistView(settingsStore.draft?.playlist_view) ?? DEFAULT_PLAYLIST_VIEW,
    set: (v: PlaylistViewMode) => {
        if (settingsStore.draft) settingsStore.draft.playlist_view = v;
    },
});

const viewOptions: { value: SceneListViewMode; label: string }[] = [
    { value: 'grid', label: 'Grid' },
    { value: 'table', label: 'Table' },
];

// The draft may come from a session saved before this setting existed
const draftView = () => {
    const draft = settingsStore.draft;
    if (!draft) return null;
    if (!draft.scene_list_view) draft.scene_list_view = defaultSceneListView();
    if (!draft.scene_list_view.pages) draft.scene_list_view.pages = {};
    if (!draft.scene_list_view.columns?.length) {
        draft.scene_list_view.columns = [...DEFAULT_SCENE_TABLE_COLUMNS];
    }
    return draft.scene_list_view;
};

const pageMode = (page: SceneListPage): SceneListViewMode =>
    settingsStore.draft?.scene_list_view?.pages?.[page] ?? 'grid';

const setPageMode = (page: SceneListPage, mode: SceneListViewMode) => {
    const view = draftView();
    if (view) view.pages = { ...view.pages, [page]: mode };
};

const visibleColumns = computed(
    () =>
        new Set<SceneTableColumn>(
            settingsStore.draft?.scene_list_view?.columns?.length
                ? settingsStore.draft.scene_list_view.columns
                : DEFAULT_SCENE_TABLE_COLUMNS,
        ),
);

const toggleColumn = (id: SceneTableColumn) => {
    // The title column always shows
    if (id === 'title') return;
    const view = draftView();
    if (!view) return;
    const next = new Set(visibleColumns.value);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    view.columns = SCENE_TABLE_COLUMNS.map((c) => c.id).filter((c) => next.has(c));
};
</script>

<template>
    <div class="space-y-6">
        <div class="glass-panel p-5">
            <h3 class="mb-5 text-sm font-semibold text-white">Grids & Scrolling</h3>
            <div class="space-y-5">
                <!-- Grid density -->
                <div class="flex items-center justify-between gap-4">
                    <div>
                        <label class="text-sm font-medium text-white"> Grid Density </label>
                        <p class="text-dim mt-0.5 text-xs">
                            Card size and spacing of the scene, actor and studio grids
                        </p>
                    </div>
                    <div class="flex shrink-0 gap-1">
                        <button
                            v-for="opt in densityOptions"
                            :key="opt.value"
                            class="rounded-lg border px-3 py-1.5 text-xs font-medium transition-all"
                            :class="
                                appGridDensity === opt.value
                                    ? 'border-lava bg-lava/10 text-lava'
                                    : `border-border text-muted hover:border-border-hover
                                        hover:text-white`
                            "
                            :title="opt.hint"
                            @click="appGridDensity = opt.value"
                        >
                            {{ opt.label }}
                        </button>
                    </div>
                </div>

                <!-- Content width -->
                <div class="flex items-center justify-between gap-4">
                    <div>
                        <label class="text-sm font-medium text-white"> Content Width </label>
                        <p class="text-dim mt-0.5 text-xs">
                            Width of the scene list pages (search, actor, studio, explorer, history,
                            markers). Wider pages fit more columns at every card size
                        </p>
                    </div>
                    <div class="flex shrink-0 gap-1">
                        <button
                            v-for="opt in CONTENT_WIDTH_OPTIONS"
                            :key="opt.value"
                            class="rounded-lg border px-3 py-1.5 text-xs font-medium transition-all"
                            :class="
                                appContentWidth === opt.value
                                    ? 'border-lava bg-lava/10 text-lava'
                                    : `border-border text-muted hover:border-border-hover
                                        hover:text-white`
                            "
                            :title="opt.hint"
                            @click="appContentWidth = opt.value"
                        >
                            {{ opt.label }}
                        </button>
                    </div>
                </div>

                <!-- Infinite scroll -->
                <div class="flex items-center justify-between gap-4">
                    <div>
                        <label class="text-sm font-medium text-white"> Infinite Scroll </label>
                        <p class="text-dim mt-0.5 text-xs">
                            Load more scenes when reaching the end of a list (search, actor, studio,
                            explorer) instead of page controls
                        </p>
                    </div>
                    <UiToggle v-model="appInfiniteScroll" />
                </div>

                <!-- Watch progress on the cards -->
                <div class="flex items-center justify-between gap-4">
                    <div>
                        <label class="text-sm font-medium text-white"> Watch Progress Bar </label>
                        <p class="text-dim mt-0.5 text-xs">
                            Show how far you got at the bottom of the cards of the scenes you
                            started without finishing
                        </p>
                    </div>
                    <UiToggle v-model="appCardWatchProgress" />
                </div>

                <!-- Names on the library map -->
                <div v-if="libraryMap.canUse" class="flex items-center justify-between gap-4">
                    <div>
                        <label class="text-sm font-medium text-white">
                            Names on the Library Map
                        </label>
                        <p class="text-dim mt-0.5 text-xs">
                            Name the zones and scenes you never watched, instead of showing "???"
                        </p>
                    </div>
                    <UiToggle v-model="appMapShowNames" />
                </div>
            </div>
        </div>

        <div class="glass-panel p-5">
            <h3 class="mb-1 text-sm font-semibold text-white">Playlist Page</h3>
            <p class="text-dim mb-4 text-xs">
                The view a playlist opens in. A playlist you opened before keeps the last view you
                used on it in this browser; the switcher on the playlist page changes it.
            </p>
            <div class="grid gap-2 sm:grid-cols-2 lg:grid-cols-4" role="radiogroup">
                <button
                    v-for="opt in PLAYLIST_VIEW_OPTIONS"
                    :key="opt.value"
                    type="button"
                    role="radio"
                    :aria-checked="playlistView === opt.value"
                    class="flex items-start gap-2.5 rounded-lg border p-3 text-left transition-all"
                    :class="
                        playlistView === opt.value
                            ? 'border-lava bg-lava/10'
                            : 'border-border hover:border-border-hover'
                    "
                    @click="playlistView = opt.value"
                >
                    <Icon
                        :name="opt.icon"
                        size="18"
                        class="mt-0.5 shrink-0"
                        :class="playlistView === opt.value ? 'text-lava' : 'text-dim'"
                    />
                    <span class="min-w-0">
                        <span
                            class="block text-xs font-medium"
                            :class="playlistView === opt.value ? 'text-lava' : 'text-white'"
                        >
                            {{ opt.label }}
                        </span>
                        <span class="text-dim mt-0.5 block text-[11px]">{{ opt.hint }}</span>
                    </span>
                </button>
            </div>
        </div>

        <div class="glass-panel p-5">
            <h3 class="mb-1 text-sm font-semibold text-white">Scene Lists</h3>
            <p class="text-dim mb-5 text-xs">
                Show scenes as a grid of cards or as a table. The toggle next to each list changes
                it too.
            </p>
            <div class="space-y-4">
                <div
                    v-for="page in pages"
                    :key="page.id"
                    class="flex items-center justify-between gap-4"
                >
                    <div>
                        <label class="text-sm font-medium text-white">{{ page.label }}</label>
                        <p class="text-dim mt-0.5 text-xs">{{ page.hint }}</p>
                    </div>
                    <div class="border-border bg-void/50 flex shrink-0 rounded-lg border p-0.5">
                        <button
                            v-for="opt in viewOptions"
                            :key="opt.value"
                            class="rounded-md px-2.5 py-1 text-[11px] font-medium transition-all"
                            :class="
                                pageMode(page.id) === opt.value
                                    ? 'bg-lava/15 text-lava'
                                    : 'text-dim hover:text-white'
                            "
                            @click="setPageMode(page.id, opt.value)"
                        >
                            {{ opt.label }}
                        </button>
                    </div>
                </div>
            </div>

            <div class="border-border mt-6 border-t pt-5">
                <label
                    class="text-dim mb-1.5 block text-[11px] font-medium tracking-wider uppercase"
                >
                    Table Columns
                </label>
                <p class="text-dim mb-3 text-xs">
                    Columns of the scene tables, on every page. Click a sortable header to sort.
                </p>
                <div class="flex flex-wrap gap-1.5">
                    <button
                        v-for="col in columnChoices"
                        :key="col.id"
                        class="rounded-lg border px-3 py-1.5 text-xs font-medium transition-all"
                        :class="[
                            visibleColumns.has(col.id)
                                ? 'border-lava bg-lava/10 text-lava'
                                : `border-border text-muted hover:border-border-hover
                                    hover:text-white`,
                            col.id === 'title' ? 'cursor-default opacity-70' : '',
                        ]"
                        :aria-pressed="visibleColumns.has(col.id)"
                        :title="col.id === 'title' ? 'Always shown' : undefined"
                        @click="toggleColumn(col.id)"
                    >
                        {{ col.label }}
                    </button>
                </div>
            </div>
        </div>
    </div>
</template>
