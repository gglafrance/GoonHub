<script setup lang="ts">
// Settings > Torrents > Operations (torrents:policies): health check intervals, disk space
// (reserve, refusal, auto-pick, disk guard), stream-aware throttling and the torrent toasts.
// Automatic actions (disk guard, throttling) are off by default.
import type {
    TorrentOpsConfig,
    TorrentOpsSettingsResponse,
    TorrentThrottleStatus,
} from '~/types/torrentOps';

type NumberKey = {
    [K in keyof TorrentOpsConfig]: TorrentOpsConfig[K] extends number ? K : never;
}[keyof TorrentOpsConfig];
type BoolKey = {
    [K in keyof TorrentOpsConfig]: TorrentOpsConfig[K] extends boolean ? K : never;
}[keyof TorrentOpsConfig];

interface Section {
    title: string;
    hint: string;
    toggles: { key: BoolKey; label: string }[];
    numbers: { key: NumberKey; label: string; unit: string }[];
}

const SECTIONS: Section[] = [
    {
        title: 'Health check',
        hint: 'Directory listings only, never a file read. 0 = only when asked from the Health page.',
        toggles: [],
        numbers: [
            { key: 'health_interval_minutes', label: 'Check every', unit: 'min' },
            { key: 'stall_minutes', label: 'Stalled after', unit: 'min' },
            { key: 'orphan_interval_hours', label: 'Orphan scan every', unit: 'h' },
            { key: 'orphan_max_entries', label: 'Orphan scan limit', unit: 'entries' },
            { key: 'health_concurrency', label: 'Directories at once', unit: '' },
        ],
    },
    {
        title: 'Disk space',
        hint: 'The reserve is kept free on every mapped storage path. The Add dialog warns when the selected files do not fit.',
        toggles: [
            { key: 'disk_refuse_add', label: 'Refuse adds that do not fit' },
            {
                key: 'disk_auto_pick',
                label: 'New torrents go to the storage path with the most free space',
            },
        ],
        numbers: [{ key: 'disk_reserve_gib', label: 'Reserve', unit: 'GiB' }],
    },
    {
        title: 'Disk guard',
        hint: 'Stops the downloading torrents of a storage path (never the seeding ones) when its free space runs low, tags them goonhub:disk-guard, and starts exactly those again once space is back.',
        toggles: [{ key: 'disk_guard_enabled', label: 'Stop downloads when space runs low' }],
        numbers: [
            { key: 'disk_guard_stop_below_gib', label: 'Stop below', unit: 'GiB' },
            { key: 'disk_guard_resume_above_gib', label: 'Start again above', unit: 'GiB' },
            { key: 'disk_guard_interval_seconds', label: 'Check every', unit: 's' },
        ],
    },
    {
        title: 'Notifications',
        hint: 'Live toasts for the users who can see the torrents. Discord messages are set in Settings > Webhooks.',
        toggles: [
            { key: 'notify_completed', label: 'Torrent completed' },
            { key: 'notify_imported', label: 'Scenes imported from a torrent' },
            { key: 'notify_error', label: 'Torrent in error' },
            { key: 'notify_disk_guard', label: 'Disk guard stopped or started downloads' },
        ],
        numbers: [],
    },
];

const api = useApiTorrentOps();
const { message, error, clearMessages } = useSettingsMessage();
const loading = ref(true);
const saving = ref(false);
const form = ref<TorrentOpsConfig | null>(null);
const throttle = ref<TorrentThrottleStatus | null>(null);

function fill(res: TorrentOpsSettingsResponse) {
    form.value = { ...res.settings };
    throttle.value = res.throttle;
}

onMounted(async () => {
    try {
        fill(await api.getOpsSettings());
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to load the settings';
    } finally {
        loading.value = false;
    }
});

async function save() {
    if (!form.value) return;
    clearMessages();
    saving.value = true;
    try {
        const res = await api.updateOpsSettings(form.value);
        fill(res);
        if (res.warning) error.value = res.warning;
        else message.value = 'Settings saved';
        useTorrentToastsStore().loadSettings();
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to save the settings';
    } finally {
        saving.value = false;
    }
}

const input =
    'border-border bg-surface focus:border-lava/40 w-24 rounded-md border px-2 py-1 text-xs text-white outline-none';
</script>

<template>
    <div class="glass-panel space-y-5 p-5">
        <div>
            <h3 class="text-sm font-semibold text-white">Operations</h3>
            <p class="text-dim text-xs">
                Health checks, disk space, the disk guard, throttling while videos play, toasts.
            </p>
        </div>
        <p v-if="loading" class="text-dim text-xs">Loading...</p>
        <template v-else-if="form">
            <section v-for="s in SECTIONS" :key="s.title" class="border-border border-t pt-4">
                <h4 class="text-xs font-semibold text-white">{{ s.title }}</h4>
                <p class="text-dim mb-2 text-[11px]">{{ s.hint }}</p>
                <label
                    v-for="t in s.toggles"
                    :key="t.key"
                    class="mb-1.5 flex items-center gap-2 text-xs text-white"
                >
                    <input v-model="form[t.key]" type="checkbox" class="accent-lava" />
                    {{ t.label }}
                </label>
                <div v-if="s.numbers.length" class="mt-2 flex flex-wrap gap-4">
                    <label
                        v-for="n in s.numbers"
                        :key="n.key"
                        class="text-dim flex flex-col gap-1 text-[11px]"
                    >
                        {{ n.label }}
                        <span class="flex items-center gap-1">
                            <input
                                v-model.number="form[n.key]"
                                type="number"
                                min="0"
                                :class="input"
                            />
                            {{ n.unit }}
                        </span>
                    </label>
                </div>
            </section>
            <SettingsTorrentsOperationsThrottle v-model="form" :status="throttle" />
            <div class="flex items-center gap-3">
                <button
                    type="button"
                    class="bg-lava hover:bg-lava-glow rounded-lg px-4 py-1.5 text-xs font-semibold
                        text-white disabled:opacity-40"
                    :disabled="saving"
                    @click="save"
                >
                    {{ saving ? 'Saving...' : 'Save' }}
                </button>
                <span v-if="message" class="text-emerald text-xs">{{ message }}</span>
                <span v-if="error" class="text-lava text-xs">{{ error }}</span>
            </div>
        </template>
        <p v-else-if="error" class="text-lava text-xs">{{ error }}</p>
    </div>
</template>
