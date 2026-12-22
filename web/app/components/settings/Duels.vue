<script setup lang="ts">
import type { DuelSettings, DuelSettingsResponse } from '~/types/duels';

// Settings > Play > Duels & tier lists (settings:manage): on/off and limits for the instance
// (docs/DUELS.md, docs/TIER_LISTS.md).
const api = useApiDuels();
const store = useDuelsStore();

type NumberField = Exclude<keyof DuelSettings, 'duels_enabled' | 'tier_lists_enabled'>;
interface Field {
    key: NumberField;
    label: string;
    hint?: string;
    unit?: string;
}
const DUEL_FIELDS: Field[] = [
    {
        key: 'max_pool_items',
        label: 'Items compared at most',
        hint: 'Size of the selection of one session.',
    },
    {
        key: 'reliable_min_duels',
        label: 'Duels before a rank',
        hint: 'An item with fewer duels has no rank.',
    },
    {
        key: 'reliable_max_deviation',
        label: 'Uncertainty allowed for a rank',
        unit: 'pts',
        hint: 'An item starts at 350 points of uncertainty and goes down with its duels.',
    },
];
const LIST_FIELDS: Field[] = [
    { key: 'max_lists_per_user', label: 'Lists per account', hint: '0 for no limit.' },
    { key: 'max_items_per_list', label: 'Items per list' },
];

const loaded = ref<DuelSettingsResponse | null>(null);
const keep = (res: DuelSettingsResponse) => {
    loaded.value = res;
    return res.settings;
};
const { form, loadError } = useSettingsObject<DuelSettings>({
    load: async () => keep(await api.fetchSettings()),
    save: async (value) => keep(await api.saveSettings(value)),
    // The nav entries follow at once
    afterSave: () => store.refresh(),
});
const reset = () => {
    if (loaded.value) form.value = { ...loaded.value.defaults };
};
</script>

<template>
    <SettingsNotice v-if="loadError" tone="error" :message="loadError" />
    <SettingsLoading v-else-if="!form || !loaded" />
    <div v-else class="space-y-9">
        <SettingsSection title="Duels">
            <template #actions>
                <button type="button" class="settings-button" @click="reset">Default values</button>
            </template>
            <SettingsSwitch
                v-model="form.duels_enabled"
                label="Duels"
                hint="Everyone builds their own ranking by choosing between two items."
            />
            <SettingsNumber
                v-for="f in DUEL_FIELDS"
                :key="f.key"
                v-model="form[f.key]"
                :label="f.label"
                :hint="f.hint"
                :unit="f.unit"
                :min="loaded.bounds[f.key]?.min"
                :max="loaded.bounds[f.key]?.max"
                :disabled="!form.duels_enabled"
            />
        </SettingsSection>
        <SettingsSection title="Tier lists">
            <SettingsSwitch
                v-model="form.tier_lists_enabled"
                label="Tier lists"
                hint="Off, the lists are kept and come back when turned on again."
            />
            <SettingsNumber
                v-for="f in LIST_FIELDS"
                :key="f.key"
                v-model="form[f.key]"
                :label="f.label"
                :hint="f.hint"
                :min="loaded.bounds[f.key]?.min"
                :max="loaded.bounds[f.key]?.max"
                :disabled="!form.tier_lists_enabled"
            />
        </SettingsSection>
    </div>
</template>
