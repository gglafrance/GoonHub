<script setup lang="ts">
// The rotation switch (off by default) and its global settings.
import type { TorrentSeedingSettings, TorrentSeedingSettingsView } from '~/types/torrentSeeding';

const props = defineProps<{ view: TorrentSeedingSettingsView }>();
const emit = defineEmits<{ saved: [view: TorrentSeedingSettingsView] }>();

const api = useApiTorrentSeeding();
const { message, error, clearMessages } = useSettingsMessage();
const form = ref<Omit<TorrentSeedingSettings, 'updated_at'>>({ ...props.view.settings });
const saving = ref(false);

watch(
    () => props.view.settings,
    (s) => (form.value = { ...s }),
);

async function save() {
    clearMessages();
    saving.value = true;
    try {
        const out = await api.updateSettings({ ...form.value });
        message.value = 'Seeding settings saved';
        emit('saved', out);
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to save';
    } finally {
        saving.value = false;
    }
}

type NumericKey = Exclude<keyof TorrentSeedingSettings, 'enabled' | 'managed_tag' | 'updated_at'>;
const fields: { key: NumericKey; label: string; hint: string; min: number }[] = [
    {
        key: 'max_active',
        label: 'Seeding torrents at most',
        hint: 'Every running complete torrent counts, managed or not. Keep it at or below qBittorrent\'s "max active uploads".',
        min: 0,
    },
    {
        key: 'interval_seconds',
        label: 'Run every (seconds)',
        hint: 'How often the rotation runs.',
        min: 30,
    },
    {
        key: 'min_active_minutes',
        label: 'Minimum active time (minutes)',
        hint: 'A torrent the rotation started is not rotated out before.',
        min: 0,
    },
    {
        key: 'max_changes_per_run',
        label: 'Changes per run at most',
        hint: 'Starts (and stops) per run.',
        min: 1,
    },
    {
        key: 'tracker_check_minutes',
        label: 'Read tracker messages every (minutes)',
        hint: 'Of the running torrents (unregistered, errors).',
        min: 1,
    },
    {
        key: 'snapshot_retention_days',
        label: 'Keep tracker history (days)',
        hint: 'Daily statistics per tracker.',
        min: 1,
    },
    {
        key: 'log_retention_days',
        label: 'Keep the activity log (days)',
        hint: 'At most 20000 entries.',
        min: 1,
    },
];
const input =
    'border-border bg-surface focus:border-lava/40 w-full rounded-md border px-2.5 py-1.5 text-xs text-white outline-none';
</script>

<template>
    <div class="glass-panel space-y-4 p-5">
        <div class="flex items-start justify-between gap-3">
            <div>
                <h3 class="text-sm font-semibold text-white">Seeding rotation</h3>
                <p class="text-dim mt-0.5 text-[11px]">
                    Starts and stops complete torrents so that the ones needing it most seed within
                    the caps: below the minimum seeding time of their tracker first, then below the
                    target ratio. It only stops torrents it started itself (tag
                    <code class="text-muted">{{ form.managed_tag }}</code
                    >), never a torrent you started or stopped by hand, never a downloading one, and
                    never deletes nor moves anything.
                </p>
            </div>
            <UiToggle v-model="form.enabled" />
        </div>
        <p
            v-if="view.last_run"
            class="text-dim text-[11px]"
            :class="view.last_run.error ? 'text-lava' : ''"
        >
            Last run <NuxtTime :datetime="view.last_run.at" relative />:
            {{ view.last_run.started }} started, {{ view.last_run.stopped }} stopped,
            {{ view.last_run.active_after }} seeding
            <template v-if="view.last_run.error"> . {{ view.last_run.error }}</template>
        </p>
        <div class="grid gap-3 md:grid-cols-3">
            <label v-for="f in fields" :key="f.key" class="text-dim text-[11px]" :title="f.hint">
                {{ f.label }}
                <input v-model.number="form[f.key]" type="number" :min="f.min" :class="input" />
            </label>
            <label class="text-dim text-[11px]" title="qBittorrent tag of the managed torrents">
                Tag of the managed torrents
                <input v-model="form.managed_tag" :class="input" />
            </label>
        </div>
        <div class="flex items-center justify-end gap-3">
            <span v-if="message" class="text-emerald text-[11px]">{{ message }}</span>
            <span v-if="error" class="text-lava text-[11px]">{{ error }}</span>
            <button
                type="button"
                class="bg-lava hover:bg-lava-glow rounded-lg px-4 py-1.5 text-xs font-semibold
                    text-white disabled:opacity-40"
                :disabled="saving"
                @click="save"
            >
                {{ saving ? 'Saving...' : 'Save' }}
            </button>
        </div>
    </div>
</template>
