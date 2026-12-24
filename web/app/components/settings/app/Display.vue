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

const density = useDraftSetting('grid_density', 'comfortable');
const densities: { value: GridDensity; label: string }[] = [
    { value: 'compact', label: 'Compact' },
    { value: 'comfortable', label: 'Comfortable' },
    { value: 'large', label: 'Large' },
];
const contentWidth = computed({
    get: () => normalizeContentWidth(settingsStore.draft?.content_width),
    set: (v: ContentWidth) => {
        if (settingsStore.draft) settingsStore.draft.content_width = v;
    },
});
const infiniteScroll = useDraftSetting('infinite_scroll', false);
const watchProgress = useDraftSetting('card_watch_progress', true);

// Library map (docs/LIBRARY_MAP.md)
const libraryMap = useLibraryMapStore();
const mapShowNames = useDraftSetting('library_map_show_names', false);

const pages: { id: SceneListPage; label: string }[] = [
    { id: 'search', label: 'Search results' },
    { id: 'actor', label: 'Videos of an actor' },
    { id: 'studio', label: 'Videos of a studio' },
    { id: 'explorer', label: 'Videos of a folder' },
];
const viewOptions: { value: SceneListViewMode; label: string; icon: string }[] = [
    { value: 'grid', label: 'Grid', icon: 'heroicons:squares-2x2' },
    { value: 'table', label: 'Table', icon: 'heroicons:table-cells' },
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
    <div class="space-y-9">
        <SettingsSection title="Grids">
            <SettingsChoice
                v-model="density"
                label="Card size"
                hint="For the videos, the actors and the studios."
                :options="densities"
            />
            <SettingsChoice
                v-model="contentWidth"
                label="Page width"
                hint="Wider pages fit more columns on a large screen."
                :options="CONTENT_WIDTH_OPTIONS"
            />
            <SettingsSwitch
                v-model="infiniteScroll"
                label="Infinite scroll"
                hint="The next videos load as you reach the end of the list, without page buttons."
            />
            <SettingsSwitch
                v-model="watchProgress"
                label="Watch progress"
                hint="A bar on the cards of the videos you started and did not finish."
            />
            <SettingsSwitch
                v-if="libraryMap.canUse"
                v-model="mapShowNames"
                label="Names on the library map"
                hint="Name the zones and videos you never watched, instead of ???."
            />
        </SettingsSection>

        <SettingsSection
            title="Grid or table"
            description="Also changed from the button next to each list."
        >
            <SettingsChoice
                v-for="page in pages"
                :key="page.id"
                :model-value="pageMode(page.id)"
                :label="page.label"
                :options="viewOptions"
                @update:model-value="setPageMode(page.id, $event)"
            />
            <SettingsRow label="Table columns" hint="Shown in every table of videos." stack>
                <div class="flex flex-wrap gap-2">
                    <button
                        v-for="col in columnChoices"
                        :key="col.id"
                        type="button"
                        class="flex h-8 items-center gap-1.5 rounded-lg border px-3 text-[13px]
                            font-medium transition-colors"
                        :class="
                            visibleColumns.has(col.id)
                                ? 'border-lava/50 bg-lava/10 text-white'
                                : `border-border text-dim hover:border-border-hover
                                    hover:text-white`
                        "
                        :disabled="col.id === 'title'"
                        :aria-pressed="visibleColumns.has(col.id)"
                        :title="col.id === 'title' ? 'Always shown' : undefined"
                        @click="toggleColumn(col.id)"
                    >
                        <Icon
                            :name="
                                col.id === 'title'
                                    ? 'heroicons:lock-closed'
                                    : visibleColumns.has(col.id)
                                      ? 'heroicons:check'
                                      : 'heroicons:plus'
                            "
                            size="14"
                            :class="{ 'text-lava': visibleColumns.has(col.id) }"
                        />
                        {{ col.label }}
                    </button>
                </div>
            </SettingsRow>
        </SettingsSection>

        <SettingsSection title="Playlists">
            <SettingsChoice
                v-model="playlistView"
                label="Playlists open as"
                hint="A playlist you already opened in this browser keeps its last view."
                :options="PLAYLIST_VIEW_OPTIONS"
            />
        </SettingsSection>
    </div>
</template>
