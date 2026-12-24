<script setup lang="ts">
// Backfill card: links the files of every torrent to library scenes (path first; deep adds
// oshash and sampled pieces; recheck re-examines files a previous deep pass found nothing for).
// Acts at once (no Save), live progress polled every 2 s while it runs.
import type { TorrentBackfillStatus } from '~/types/torrentLink';

const POLL_MS = 2000;

const api = useApiTorrentLink();
const status = ref<TorrentBackfillStatus | null>(null);
const deep = ref(false);
const recheck = ref(false);
const busy = ref(false);
const error = ref('');
/** The integration is off: there is no torrent to link. */
const off = ref(false);

let timer: ReturnType<typeof setTimeout> | null = null;
let alive = true;

function schedule() {
    if (timer) clearTimeout(timer);
    timer = null;
    if (alive && status.value?.running) timer = setTimeout(load, POLL_MS);
}

async function load() {
    try {
        status.value = await api.getBackfill();
        error.value = '';
        off.value = false;
    } catch (e) {
        off.value = (e as { body?: { code?: string } }).body?.code === 'TORRENTS_DISABLED';
        error.value = e instanceof Error ? e.message : 'Failed to load the backfill status';
    }
    schedule();
}

async function act(action: () => Promise<TorrentBackfillStatus>, failed: string) {
    busy.value = true;
    error.value = '';
    try {
        status.value = await action();
    } catch (e) {
        error.value = e instanceof Error ? e.message : failed;
    } finally {
        busy.value = false;
    }
    schedule();
}

const run = () =>
    act(() => api.startBackfill(deep.value, deep.value && recheck.value), 'Failed to start');
const cancel = () => act(() => api.cancelBackfill(), 'Failed to cancel');

onMounted(load);
onBeforeUnmount(() => {
    alive = false;
    if (timer) clearTimeout(timer);
});

const pct = computed(() =>
    status.value ? progressPercent(status.value.done_torrents, status.value.total_torrents) : 0,
);
const methods = computed(() => {
    const l = status.value?.linked;
    if (!l) return [];
    return [
        { label: 'Path', count: l.path },
        { label: 'Pieces', count: l.pieces },
        { label: 'Merkle root', count: l.pieces_root },
        { label: 'oshash', count: l.oshash },
    ];
});
const ran = computed(() => !!status.value && (status.value.running || !!status.value.started_at));
</script>

<template>
    <SettingsRow
        label="Backfill"
        hint="Links the files of every torrent to the library now, by path. A deep pass also compares files of the same size: it reads parts of them and is slower."
        stack
    >
        <SettingsTorrentsDisabled v-if="off" what="there is no torrent to link." />
        <div v-else class="space-y-3 text-[13px]">
            <div class="flex flex-wrap items-center gap-x-4 gap-y-2">
                <button
                    v-if="!status?.running"
                    type="button"
                    class="settings-button"
                    :disabled="busy"
                    @click="run"
                >
                    <Icon name="heroicons:play" size="15" />
                    Run
                </button>
                <button
                    v-else
                    type="button"
                    class="settings-button"
                    :disabled="busy"
                    @click="cancel"
                >
                    <Icon name="heroicons:stop" size="15" />
                    Cancel
                </button>
                <label class="text-muted flex items-center gap-2">
                    <input
                        v-model="deep"
                        type="checkbox"
                        class="accent-lava h-4 w-4"
                        :disabled="status?.running"
                    />
                    Deep pass
                </label>
                <label
                    class="text-muted flex items-center gap-2"
                    :class="{ 'opacity-50': !deep }"
                    title="Examine again the files a previous deep pass found nothing for"
                >
                    <input
                        v-model="recheck"
                        type="checkbox"
                        class="accent-lava h-4 w-4"
                        :disabled="!deep || status?.running"
                    />
                    Recheck files already examined
                </label>
            </div>
            <template v-if="status && ran">
                <div v-if="status.running">
                    <div
                        class="text-dim mb-1.5 flex flex-wrap justify-between gap-x-3 tabular-nums"
                    >
                        <span class="text-white">
                            {{ status.deep ? 'Deep backfill' : 'Backfill' }} running
                        </span>
                        <span>
                            {{ status.done_torrents }}/{{ status.total_torrents }} torrents,
                            {{ status.files_checked }} files checked
                        </span>
                    </div>
                    <div class="bg-border h-1.5 overflow-hidden rounded-full">
                        <div class="bg-lava h-full transition-all" :style="{ width: `${pct}%` }" />
                    </div>
                </div>
                <p v-else class="text-dim tabular-nums">
                    {{ status.cancelled ? 'Cancelled' : 'Last run'
                    }}{{ status.deep ? ' (deep)' : '' }}: {{ status.done_torrents }}/{{
                        status.total_torrents
                    }}
                    torrents, {{ status.files_checked }} files checked<template
                        v-if="status.finished_at"
                        >, <NuxtTime :datetime="status.finished_at" relative
                    /></template>
                </p>
                <p class="text-dim flex flex-wrap gap-x-4 gap-y-1 tabular-nums">
                    <span class="text-emerald">{{ backfillLinkedTotal(status) }} linked</span>
                    <span v-for="m in methods" :key="m.label">
                        {{ m.label }} <span class="text-white">{{ m.count }}</span>
                    </span>
                    <span v-if="status.errors" class="text-lava">
                        {{ status.errors }} error{{ status.errors === 1 ? '' : 's' }}
                    </span>
                </p>
                <p v-if="status.last_error" class="text-lava break-words">
                    Last error: {{ status.last_error }}
                </p>
            </template>
            <p v-if="error" class="text-lava">{{ error }}</p>
        </div>
    </SettingsRow>
</template>
