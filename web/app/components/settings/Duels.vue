<script setup lang="ts">
import type { DuelSettings, DuelSettingsResponse } from '~/types/duels';

// Settings > Duels & tier lists (settings:manage): on/off and limits for the instance
// (docs/DUELS.md, docs/TIER_LISTS.md). Saved with its own button.
const api = useApiDuels();
const store = useDuelsStore();
const { message, error, clearMessages, setMessage, setError } = useSettingsMessage();

type NumberField = Exclude<keyof DuelSettings, 'duels_enabled' | 'tier_lists_enabled'>;
interface Field {
    key: NumberField;
    label: string;
    help: string;
}
const DUEL_FIELDS: Field[] = [
    {
        key: 'max_pool_items',
        label: 'Items compared at most',
        help: 'Size of the selection of one session.',
    },
    {
        key: 'reliable_min_duels',
        label: 'Duels before a rank',
        help: 'An item with fewer duels has no rank.',
    },
    {
        key: 'reliable_max_deviation',
        label: 'Uncertainty allowed for a rank',
        help: 'In rating points: an item starts at 350 and goes down with its duels.',
    },
];
const LIST_FIELDS: Field[] = [
    { key: 'max_lists_per_user', label: 'Lists per account', help: '0: no limit.' },
    { key: 'max_items_per_list', label: 'Items per list', help: '' },
];

const loaded = ref<DuelSettingsResponse | null>(null);
const form = ref<DuelSettings | null>(null);
const saving = ref(false);
const changed = computed(
    () => JSON.stringify(form.value) !== JSON.stringify(loaded.value?.settings),
);

const adopt = (res: DuelSettingsResponse) => {
    loaded.value = res;
    form.value = { ...res.settings };
};
onMounted(async () => {
    try {
        adopt(await api.fetchSettings());
    } catch (e) {
        setError(e, 'Failed to load the settings');
    }
});
async function save() {
    if (!form.value || saving.value) return;
    saving.value = true;
    clearMessages();
    try {
        adopt(await api.saveSettings(form.value));
        setMessage('Settings saved');
        // The nav entries follow at once
        await store.refresh();
    } catch (e) {
        setError(e, 'Failed to save the settings');
    } finally {
        saving.value = false;
    }
}
const reset = () => {
    if (loaded.value) form.value = { ...loaded.value.defaults };
};
</script>

<template>
    <div class="space-y-4">
        <p
            v-if="message"
            class="border-emerald/20 bg-emerald/5 text-emerald rounded-lg border px-3 py-2 text-xs"
        >
            {{ message }}
        </p>
        <UiErrorAlert v-if="error" :message="error" />
        <div v-if="!form && !error" class="flex justify-center py-10"><LoadingSpinner /></div>
        <template v-if="form && loaded">
            <section class="glass-panel space-y-4 p-5">
                <div class="flex items-start gap-4">
                    <div class="flex-1">
                        <h3 class="text-sm font-semibold text-white">Duels</h3>
                        <p class="text-dim mt-0.5 text-xs">
                            Everyone builds their own ranking by choosing between two items.
                        </p>
                    </div>
                    <UiToggle v-model="form.duels_enabled" />
                </div>
                <SettingsDuelsNumber
                    v-for="f in DUEL_FIELDS"
                    :key="f.key"
                    v-model="form[f.key]"
                    :label="f.label"
                    :help="f.help"
                    :bounds="loaded.bounds[f.key]"
                />
            </section>
            <section class="glass-panel space-y-4 p-5">
                <div class="flex items-start gap-4">
                    <div class="flex-1">
                        <h3 class="text-sm font-semibold text-white">Tier lists</h3>
                        <p class="text-dim mt-0.5 text-xs">
                            Turned off, the lists are kept and come back when turned on again.
                        </p>
                    </div>
                    <UiToggle v-model="form.tier_lists_enabled" />
                </div>
                <SettingsDuelsNumber
                    v-for="f in LIST_FIELDS"
                    :key="f.key"
                    v-model="form[f.key]"
                    :label="f.label"
                    :help="f.help"
                    :bounds="loaded.bounds[f.key]"
                />
            </section>
            <div class="flex items-center justify-end gap-3">
                <button type="button" class="text-dim text-xs hover:text-white" @click="reset">
                    Default values
                </button>
                <button
                    type="button"
                    class="bg-lava hover:bg-lava-glow rounded-lg px-4 py-2 text-xs font-semibold
                        text-white disabled:opacity-50"
                    :disabled="!changed || saving"
                    @click="save"
                >
                    {{ saving ? 'Saving...' : 'Save' }}
                </button>
            </div>
        </template>
    </div>
</template>
