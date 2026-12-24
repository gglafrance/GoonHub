<script setup lang="ts">
// The rotation switch (off by default) and its global settings.
import type { TorrentSeedingSettings, TorrentSeedingSettingsView } from '~/types/torrentSeeding';

const props = defineProps<{ view: TorrentSeedingSettingsView }>();
const emit = defineEmits<{ saved: [view: TorrentSeedingSettingsView] }>();

const api = useApiTorrentSeeding();
// The view is loaded once by the page: a changed policy reloads it without touching this form
const { form } = useSettingsObject<TorrentSeedingSettings>({
    load: async () => props.view.settings,
    save: async (value) => {
        const out = await api.updateSettings(value);
        emit('saved', out);
        return out.settings;
    },
});

type NumericKey = Exclude<keyof TorrentSeedingSettings, 'enabled' | 'managed_tag' | 'updated_at'>;
interface Field {
    key: NumericKey;
    label: string;
    unit?: string;
    hint: string;
    min: number;
    max?: number;
}
const LIMITS: Field[] = [
    {
        key: 'max_active',
        label: 'Seeding torrents at most',
        hint: 'Every running complete torrent counts. Keep it at or below the "max active uploads" of qBittorrent.',
        min: 0,
        max: 100_000,
    },
    {
        key: 'interval_seconds',
        label: 'Run every',
        unit: 's',
        hint: 'How often the rotation runs.',
        min: 30,
        max: 86_400,
    },
    {
        key: 'min_active_minutes',
        label: 'Minimum active time',
        unit: 'min',
        hint: 'A torrent the rotation started is not rotated out before.',
        min: 0,
    },
    {
        key: 'max_changes_per_run',
        label: 'Changes per run at most',
        hint: 'Starts, and as many stops.',
        min: 1,
        max: 5000,
    },
];
const HISTORY: Field[] = [
    {
        key: 'tracker_check_minutes',
        label: 'Read tracker messages every',
        unit: 'min',
        hint: 'Of the running torrents: unregistered, errors.',
        min: 1,
    },
    {
        key: 'snapshot_retention_days',
        label: 'Keep tracker history',
        unit: 'days',
        hint: 'Daily statistics per tracker.',
        min: 1,
    },
    {
        key: 'log_retention_days',
        label: 'Keep the activity log',
        unit: 'days',
        hint: 'At most 20,000 entries.',
        min: 1,
    },
];
const lastRun = computed(() => props.view.last_run);
</script>

<template>
    <template v-if="form">
        <SettingsSection
            title="Rotation"
            description="Starts and stops complete torrents so that the ones needing it most seed within the caps: below the minimum seeding time of their tracker first, then below the target ratio."
        >
            <SettingsSwitch
                v-model="form.enabled"
                label="Seeding rotation"
                hint="Only stops torrents it started itself, never one you started or stopped by hand nor a downloading one. Never deletes nor moves anything."
            >
                <template v-if="lastRun" #hint>
                    <span class="mt-1 block" :class="{ 'text-lava': lastRun.error }">
                        Last run <NuxtTime :datetime="lastRun.at" relative />:
                        {{ lastRun.started }} started, {{ lastRun.stopped }} stopped,
                        {{ lastRun.active_after }} seeding<template v-if="lastRun.error"
                            >. {{ lastRun.error }}</template
                        >
                    </span>
                </template>
            </SettingsSwitch>
            <SettingsNumber
                v-for="f in LIMITS"
                :key="f.key"
                v-model="form[f.key]"
                :label="f.label"
                :hint="f.hint"
                :unit="f.unit"
                :min="f.min"
                :max="f.max"
            />
            <SettingsText
                v-model="form.managed_tag"
                label="Tag of the managed torrents"
                hint="Put in qBittorrent on the torrents the rotation started."
                mono
            />
        </SettingsSection>
        <SettingsSection title="Tracker checks and history">
            <SettingsNumber
                v-for="f in HISTORY"
                :key="f.key"
                v-model="form[f.key]"
                :label="f.label"
                :hint="f.hint"
                :unit="f.unit"
                :min="f.min"
                :max="f.max"
            />
        </SettingsSection>
    </template>
</template>
