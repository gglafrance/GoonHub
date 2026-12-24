<script setup lang="ts">
import type { SortOrder, TagSort } from '~/types/settings';

const settingsStore = useSettingsStore();

const appSortOrder = computed({
    get: () => (settingsStore.draft?.default_sort_order ?? 'created_at_desc') as SortOrder,
    set: (v: SortOrder) => {
        if (settingsStore.draft) settingsStore.draft.default_sort_order = v;
    },
});

const sortActors = computed({
    get: () => settingsStore.draft?.sort_preferences?.actors ?? 'name_asc',
    set: (v) => {
        if (settingsStore.draft?.sort_preferences) settingsStore.draft.sort_preferences.actors = v;
    },
});

const sortStudios = computed({
    get: () => settingsStore.draft?.sort_preferences?.studios ?? 'name_asc',
    set: (v) => {
        if (settingsStore.draft?.sort_preferences) settingsStore.draft.sort_preferences.studios = v;
    },
});

const sortMarkers = computed({
    get: () => settingsStore.draft?.sort_preferences?.markers ?? 'label_asc',
    set: (v) => {
        if (settingsStore.draft?.sort_preferences) settingsStore.draft.sort_preferences.markers = v;
    },
});

const sortActorScenes = computed({
    get: () => settingsStore.draft?.sort_preferences?.actor_scenes ?? '',
    set: (v) => {
        if (settingsStore.draft?.sort_preferences)
            settingsStore.draft.sort_preferences.actor_scenes = v;
    },
});

const sortStudioScenes = computed({
    get: () => settingsStore.draft?.sort_preferences?.studio_scenes ?? '',
    set: (v) => {
        if (settingsStore.draft?.sort_preferences)
            settingsStore.draft.sort_preferences.studio_scenes = v;
    },
});

const tagSort = useDraftSetting('default_tag_sort', 'az');
const tagSortOptions: { value: TagSort; label: string }[] = [
    { value: 'az', label: 'Name A-Z' },
    { value: 'za', label: 'Name Z-A' },
    { value: 'most', label: 'Most used' },
    { value: 'least', label: 'Least used' },
];

const actorSortOptions = [
    { value: 'name_asc', label: 'Name A-Z' },
    { value: 'name_desc', label: 'Name Z-A' },
    { value: 'scene_count_desc', label: 'Most videos' },
    { value: 'scene_count_asc', label: 'Fewest videos' },
    { value: 'created_at_desc', label: 'Newest' },
    { value: 'created_at_asc', label: 'Oldest' },
];

const studioSortOptions = [
    { value: 'name_asc', label: 'Name A-Z' },
    { value: 'name_desc', label: 'Name Z-A' },
    { value: 'scene_count_desc', label: 'Most videos' },
    { value: 'scene_count_asc', label: 'Fewest videos' },
    { value: 'created_at_desc', label: 'Newest' },
    { value: 'created_at_asc', label: 'Oldest' },
];

const markerSortOptions = [
    { value: 'label_asc', label: 'Label A-Z' },
    { value: 'label_desc', label: 'Label Z-A' },
    { value: 'count_desc', label: 'Most markers' },
    { value: 'count_asc', label: 'Fewest markers' },
    { value: 'recent', label: 'Recently added' },
    { value: 'oldest', label: 'Oldest' },
];

const entitySceneSortOptions = [
    { value: '', label: 'Newest' },
    { value: 'created_at_asc', label: 'Oldest' },
    { value: 'title_asc', label: 'Title A-Z' },
    { value: 'title_desc', label: 'Title Z-A' },
    { value: 'duration_asc', label: 'Shortest' },
    { value: 'duration_desc', label: 'Longest' },
    { value: 'view_count_desc', label: 'Most viewed' },
    { value: 'view_count_asc', label: 'Least viewed' },
    { value: 'jizz_count_desc', label: 'Most O' },
    { value: 'jizz_count_asc', label: 'Least O' },
    { value: 'last_jizz_desc', label: 'Last O' },
    { value: 'last_jizz_asc', label: 'Oldest O' },
    { value: 'random', label: 'Random' },
];

const allSceneSortOptions: { value: SortOrder; label: string }[] = [
    { value: 'created_at_desc', label: 'Newest' },
    { value: 'created_at_asc', label: 'Oldest' },
    { value: 'title_asc', label: 'Title A-Z' },
    { value: 'title_desc', label: 'Title Z-A' },
    { value: 'duration_asc', label: 'Shortest' },
    { value: 'duration_desc', label: 'Longest' },
    { value: 'size_asc', label: 'Smallest' },
    { value: 'size_desc', label: 'Largest' },
    { value: 'jizz_count_desc', label: 'Most O' },
    { value: 'jizz_count_asc', label: 'Least O' },
    { value: 'last_jizz_desc', label: 'Last O' },
    { value: 'last_jizz_asc', label: 'Oldest O' },
    { value: 'random', label: 'Random' },
];
// Size sorts need files:view_size
const perms = useMyPermissions();
const sceneSortOptions = computed(() => allowedSortOptions(allSceneSortOptions, perms.has));
</script>

<template>
    <SettingsSection>
        <SettingsSelect v-model="appSortOrder" label="Videos" :options="sceneSortOptions" />
        <SettingsSelect v-model="sortActors" label="Actors" :options="actorSortOptions" />
        <SettingsSelect
            v-model="sortActorScenes"
            label="Videos of an actor"
            :options="entitySceneSortOptions"
        />
        <SettingsSelect v-model="sortStudios" label="Studios" :options="studioSortOptions" />
        <SettingsSelect
            v-model="sortStudioScenes"
            label="Videos of a studio"
            :options="entitySceneSortOptions"
        />
        <SettingsSelect v-model="sortMarkers" label="Markers" :options="markerSortOptions" />
        <SettingsSelect
            v-model="tagSort"
            label="Tags"
            hint="In the tag picker."
            :options="tagSortOptions"
        />
    </SettingsSection>
</template>
