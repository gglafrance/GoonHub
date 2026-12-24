<script setup lang="ts">
import type { PmvAdminSettings } from '~/types/pmv';

// Settings > Play > PMV generator (docs/PMV.md "Configuration", pmv:manage).
const { fetchAdminSettings, updateAdminSettings } = useApiPmv();
const pmv = usePmvStore();

type NumberKey = Exclude<keyof PmvAdminSettings, 'enabled'>;
interface Field {
    key: NumberKey;
    label: string;
    unit?: string;
    hint: string;
    min: number;
    max: number;
}
const FIELDS: Field[] = [
    {
        key: 'max_track_mb',
        label: 'Largest music file',
        unit: 'MB',
        hint: 'The file a user sends. A smaller copy is kept.',
        min: 1,
        max: 2000,
    },
    {
        key: 'max_track_minutes',
        label: 'Longest music',
        unit: 'min',
        hint: 'A long music takes longer to analyse and needs more cuts.',
        min: 1,
        max: 60,
    },
    {
        key: 'max_storage_mb_per_user',
        label: 'Music storage per account',
        unit: 'MB',
        hint: '0 for no limit.',
        min: 0,
        max: 1_000_000,
    },
    {
        key: 'max_projects_per_user',
        label: 'PMVs per account',
        hint: '0 for no limit.',
        min: 0,
        max: 100_000,
    },
    {
        key: 'max_cuts_per_project',
        label: 'Cuts per PMV',
        hint: 'The generator cuts less often when a music would need more.',
        min: 10,
        max: 10_000,
    },
];

const { form, loadError } = useSettingsObject<PmvAdminSettings>({
    load: fetchAdminSettings,
    save: updateAdminSettings,
    afterSave: () => pmv.refresh(),
});
</script>

<template>
    <SettingsNotice v-if="loadError" tone="error" :message="loadError" />
    <SettingsLoading v-else-if="!form" />
    <div v-else class="space-y-9">
        <SettingsSection>
            <SettingsSwitch
                v-model="form.enabled"
                label="PMV generator"
                hint="Music videos cut on the beat from the videos of the library. Off, the pages are hidden and nothing is deleted."
            />
        </SettingsSection>
        <SettingsSection
            title="Limits"
            description="Who may make, share and publish PMVs is set with the permissions of the roles."
        >
            <SettingsNumber
                v-for="f in FIELDS"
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
