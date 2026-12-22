<script setup lang="ts">
import type { LibraryMapSettings } from '~/types/libraryMap';

// Settings > Play > Library map (library_map:manage, docs/LIBRARY_MAP.md): on or off for the
// instance, when a scene counts as watched, the size of the maps and expeditions, the smallest
// zone compared between friends.
const api = useApiLibraryMap();
const store = useLibraryMapStore();

const defaults = ref<LibraryMapSettings | null>(null);
const { form, loadError } = useSettingsObject<LibraryMapSettings>({
    load: async () => {
        const res = await api.fetchSettings();
        defaults.value = res.defaults;
        return res.settings;
    },
    save: async (value) => (await api.updateSettings(value)).settings,
    // The Map entry of the header follows at once
    afterSave: () => store.refresh(),
});
const reset = () => {
    if (defaults.value) form.value = { ...defaults.value };
};

type NumberKey = {
    [K in keyof LibraryMapSettings]: LibraryMapSettings[K] extends number ? K : never;
}[keyof LibraryMapSettings];
interface Field {
    key: NumberKey;
    label: string;
    unit?: string;
    hint: string;
    min: number;
    max: number;
}
const WATCHED: Field[] = [
    {
        key: 'watched_min_seconds',
        label: 'Watched after',
        unit: 's',
        hint: 'A scene is explored once watched that long, all sessions together.',
        min: 1,
        max: 3600,
    },
    {
        key: 'watched_min_percent',
        label: 'Or after a part of the scene',
        unit: '%',
        hint: 'Whichever comes first, for the short scenes.',
        min: 1,
        max: 100,
    },
];
const SIZES: Field[] = [
    {
        key: 'max_zones',
        label: 'Zones on a map',
        hint: 'The smaller ones are grouped. Phones show fewer.',
        min: 10,
        max: 500,
    },
    {
        key: 'expedition_default',
        label: 'Scenes of an expedition',
        hint: 'Unless the user picks another number.',
        min: 1,
        max: 100,
    },
    {
        key: 'expedition_max',
        label: 'Largest expedition',
        hint: 'The most scenes a user can ask for.',
        min: 1,
        max: 100,
    },
    {
        key: 'compare_min_scenes',
        label: 'Smallest zone compared',
        unit: 'scenes',
        hint: 'Between friends, a smaller zone says nothing: it could give away what they watched.',
        min: 10,
        max: 1000,
    },
];
</script>

<template>
    <SettingsNotice v-if="loadError" tone="error" :message="loadError" />
    <SettingsLoading v-else-if="!form" />
    <div v-else class="space-y-9">
        <SettingsSection>
            <SettingsSwitch
                v-model="form.enabled"
                label="Library map"
                hint="The parts of the library a user never watched stay in the dark. Off, the page, expeditions, widget and profile block are hidden for everyone."
            />
        </SettingsSection>
        <SettingsSection title="What counts as watched">
            <template #actions>
                <button type="button" class="settings-button" @click="reset">Default values</button>
            </template>
            <SettingsNumber
                v-for="f in WATCHED"
                :key="f.key"
                v-model="form[f.key]"
                :label="f.label"
                :hint="f.hint"
                :unit="f.unit"
                :min="f.min"
                :max="f.max"
                :disabled="!form.enabled"
            />
            <SettingsSwitch
                v-model="form.count_imported_views"
                label="Count imported views"
                hint="Views imported from another application have no watched time: count them as explored."
                :disabled="!form.enabled"
            />
        </SettingsSection>
        <SettingsSection title="Maps and expeditions">
            <SettingsNumber
                v-for="f in SIZES"
                :key="f.key"
                v-model="form[f.key]"
                :label="f.label"
                :hint="f.hint"
                :unit="f.unit"
                :min="f.min"
                :max="f.max"
                :disabled="!form.enabled"
            />
        </SettingsSection>
    </div>
</template>
