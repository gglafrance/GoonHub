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
    description: string;
    toggles: { key: BoolKey; label: string }[];
    numbers: {
        key: NumberKey;
        label: string;
        hint?: string;
        unit?: string;
        min: number;
        max: number;
        /** Switch this number depends on */
        needs?: BoolKey;
    }[];
}

const SECTIONS: Section[] = [
    {
        title: 'Health check',
        description:
            'Reads directory listings only, never a file. An interval of 0 checks only when asked from the Health page.',
        toggles: [],
        numbers: [
            {
                key: 'health_interval_minutes',
                min: 0,
                max: 10080,
                label: 'Check the torrents every',
                unit: 'min',
            },
            { key: 'stall_minutes', min: 1, max: 43200, label: 'Stalled after', unit: 'min' },
            {
                key: 'orphan_interval_hours',
                min: 0,
                max: 720,
                label: 'Look for orphan files every',
                unit: 'h',
            },
            {
                key: 'orphan_max_entries',
                min: 1000,
                max: 5000000,
                label: 'Files read by an orphan scan',
            },
            { key: 'health_concurrency', min: 1, max: 32, label: 'Directories read at once' },
        ],
    },
    {
        title: 'Disk space',
        description: 'The Add dialog warns when the selected files do not fit.',
        toggles: [
            { key: 'disk_refuse_add', label: 'Refuse adds that do not fit' },
            {
                key: 'disk_auto_pick',
                label: 'New torrents go to the storage path with the most free space',
            },
        ],
        numbers: [
            {
                key: 'disk_reserve_gib',
                min: 0,
                max: 1048576,
                label: 'Reserve',
                hint: 'Kept free on every mapped storage path.',
                unit: 'GiB',
            },
        ],
    },
    {
        title: 'Disk guard',
        description:
            'Stops the downloading torrents of a storage path, never the seeding ones, tags them goonhub:disk-guard, and starts exactly those again once space is back.',
        toggles: [{ key: 'disk_guard_enabled', label: 'Stop downloads when space runs low' }],
        numbers: [
            {
                key: 'disk_guard_stop_below_gib',
                min: 1,
                max: 1048576,
                label: 'Stop below',
                unit: 'GiB',
                needs: 'disk_guard_enabled',
            },
            {
                key: 'disk_guard_resume_above_gib',
                min: 1,
                max: 1048576,
                label: 'Start again above',
                unit: 'GiB',
                needs: 'disk_guard_enabled',
            },
            {
                key: 'disk_guard_interval_seconds',
                min: 10,
                max: 3600,
                label: 'Check the free space every',
                unit: 's',
                needs: 'disk_guard_enabled',
            },
        ],
    },
];
const NOTIFICATIONS: Section = {
    title: 'Notifications',
    description:
        'For the users who can see the torrents. Discord messages are set in Community > Webhooks.',
    toggles: [
        { key: 'notify_completed', label: 'Torrent completed' },
        { key: 'notify_imported', label: 'Scenes imported from a torrent' },
        { key: 'notify_error', label: 'Torrent in error' },
        { key: 'notify_disk_guard', label: 'Disk guard stopped or started downloads' },
    ],
    numbers: [],
};

const api = useApiTorrentOps();
const throttle = ref<TorrentThrottleStatus | null>(null);
/** Saved, but the speed limits could not be written to qBittorrent */
const warning = ref('');

const keep = (res: TorrentOpsSettingsResponse) => {
    throttle.value = res.throttle;
    return res.settings;
};
const { form, loadError } = useSettingsObject<TorrentOpsConfig>({
    load: async () => keep(await api.getOpsSettings()),
    save: async (value) => {
        warning.value = '';
        const res = await api.updateOpsSettings(value);
        warning.value = res.warning ?? '';
        return keep(res);
    },
    afterSave: () => useTorrentToastsStore().loadSettings(),
});
</script>

<template>
    <SettingsNotice v-if="loadError" tone="error" :message="loadError" />
    <SettingsLoading v-else-if="!form" :rows="8" />
    <div v-else class="space-y-9">
        <SettingsTorrentsOperationsSection
            v-for="s in SECTIONS"
            :key="s.title"
            v-model="form"
            :section="s"
        />
        <SettingsTorrentsOperationsThrottle v-model="form" :status="throttle" :warning="warning" />
        <SettingsTorrentsOperationsSection v-model="form" :section="NOTIFICATIONS" />
    </div>
</template>
