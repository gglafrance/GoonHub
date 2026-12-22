<script setup lang="ts">
import type { LibraryMapSettings } from '~/types/libraryMap';

// Settings > Library map (library_map:manage, docs/LIBRARY_MAP.md): on or off for the instance,
// when a scene counts as watched, the size of the maps and expeditions, the smallest zone
// compared between friends.
const api = useApiLibraryMap();
const store = useLibraryMapStore();
const { message, error, clearMessages, setMessage, setError } = useSettingsMessage();

const loading = ref(true);
const saving = ref(false);
const form = ref<LibraryMapSettings | null>(null);
const defaults = ref<LibraryMapSettings | null>(null);

onMounted(async () => {
    try {
        const res = await api.fetchSettings();
        form.value = res.settings;
        defaults.value = res.defaults;
    } catch (e) {
        setError(e, 'Failed to load the settings of the library map');
    } finally {
        loading.value = false;
    }
});

const save = async () => {
    if (!form.value || saving.value) return;
    clearMessages();
    saving.value = true;
    try {
        const res = await api.updateSettings(form.value);
        form.value = res.settings;
        setMessage('Library map settings saved');
        // The Map entry of the header follows at once
        await store.refresh();
    } catch (e) {
        setError(e, 'Failed to save the settings of the library map');
    } finally {
        saving.value = false;
    }
};

const reset = () => {
    if (defaults.value) form.value = { ...defaults.value };
};

type NumberKey = {
    [K in keyof LibraryMapSettings]: LibraryMapSettings[K] extends number ? K : never;
}[keyof LibraryMapSettings];
const fields: { key: NumberKey; label: string; hint: string; min: number; max: number }[] = [
    {
        key: 'watched_min_seconds',
        label: 'Watched after (seconds)',
        hint: 'A scene is explored once watched that long, all sessions together',
        min: 1,
        max: 3600,
    },
    {
        key: 'watched_min_percent',
        label: 'Or after (% of the scene)',
        hint: 'Whichever comes first, for the scenes shorter than that',
        min: 1,
        max: 100,
    },
    {
        key: 'max_zones',
        label: 'Zones on a map',
        hint: 'The smaller ones are grouped; phones show fewer',
        min: 10,
        max: 500,
    },
    {
        key: 'expedition_default',
        label: 'Scenes of an expedition',
        hint: 'Unless the user picks another number',
        min: 1,
        max: 100,
    },
    {
        key: 'expedition_max',
        label: 'Largest expedition',
        hint: 'The most scenes a user can ask for',
        min: 1,
        max: 100,
    },
    {
        key: 'compare_min_scenes',
        label: 'Smallest zone compared (scenes)',
        hint: 'Between friends, a smaller zone says nothing: it could give away what they watched',
        min: 10,
        max: 1000,
    },
];
</script>

<template>
    <div class="space-y-5">
        <div
            v-if="message"
            class="border-emerald/20 bg-emerald/5 text-emerald rounded-lg border px-3 py-2 text-xs"
        >
            {{ message }}
        </div>
        <ErrorAlert v-if="error" :message="error" />
        <div v-if="loading" class="text-dim py-8 text-center text-xs">Loading...</div>
        <form v-else-if="form" class="glass-panel space-y-5 p-5" @submit.prevent="save">
            <div class="flex items-center justify-between gap-4">
                <div>
                    <h3 class="text-sm font-semibold text-white">Library map</h3>
                    <p class="text-dim mt-0.5 text-xs">
                        A map of the library where the parts a user never watched stay in the dark.
                        Off, its page, expeditions, widget and profile block are hidden for everyone
                    </p>
                </div>
                <UiToggle v-model="form.enabled" />
            </div>
            <div class="grid gap-x-6 gap-y-3 md:grid-cols-2">
                <label v-for="f in fields" :key="f.key" class="block text-xs">
                    <span class="text-white">{{ f.label }}</span>
                    <input
                        v-model.number="form[f.key]"
                        type="number"
                        required
                        :min="f.min"
                        :max="f.max"
                        class="border-border bg-surface mt-1 w-full rounded-md border px-2 py-1.5
                            text-xs text-white"
                    />
                    <span class="text-dim mt-0.5 block text-[11px]">{{ f.hint }}</span>
                </label>
            </div>
            <div class="flex items-center justify-between gap-4">
                <div>
                    <div class="text-sm text-white">Count imported views</div>
                    <p class="text-dim mt-0.5 text-xs">
                        Views imported from another application have no watched time: count them as
                        explored
                    </p>
                </div>
                <UiToggle v-model="form.count_imported_views" />
            </div>
            <div class="flex justify-end gap-2">
                <button
                    type="button"
                    class="border-border text-muted rounded-lg border px-3 py-1.5 text-xs
                        hover:text-white"
                    @click="reset"
                >
                    Defaults
                </button>
                <button
                    type="submit"
                    class="bg-lava rounded-lg px-3 py-1.5 text-xs font-semibold text-white
                        disabled:opacity-50"
                    :disabled="saving"
                >
                    {{ saving ? 'Saving...' : 'Save' }}
                </button>
            </div>
        </form>
    </div>
</template>
