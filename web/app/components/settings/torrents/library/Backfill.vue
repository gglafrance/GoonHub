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
    } catch (e) {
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

const btn =
    'border-border text-muted hover:border-lava/30 flex items-center gap-1 rounded-md border px-2.5 py-1 text-[11px] transition-colors hover:text-white disabled:opacity-40';
</script>

<template>
    <div class="border-border bg-surface/40 space-y-3 rounded-lg border p-3">
        <div>
            <p class="text-xs text-white">Backfill</p>
            <p class="text-dim text-[11px]">
                Links the files of every torrent to the library: by path first; a deep pass also
                compares oshash and sampled pieces with library files of the same size (reads parts
                of the files, slower).
            </p>
        </div>
        <div class="flex flex-wrap items-center gap-3 text-[11px]">
            <label class="text-dim flex items-center gap-1.5">
                <input
                    v-model="deep"
                    type="checkbox"
                    class="accent-lava h-3.5 w-3.5"
                    :disabled="status?.running"
                />
                Deep
            </label>
            <label
                class="text-dim flex items-center gap-1.5"
                :class="!deep ? 'opacity-50' : ''"
                title="Examine again the files a previous deep pass found nothing for"
            >
                <input
                    v-model="recheck"
                    type="checkbox"
                    class="accent-lava h-3.5 w-3.5"
                    :disabled="!deep || status?.running"
                />
                Recheck files already examined
            </label>
            <button
                v-if="!status?.running"
                type="button"
                :class="btn"
                :disabled="busy"
                @click="run"
            >
                <Icon name="heroicons:play" size="12" />
                Run
            </button>
            <button v-else type="button" :class="btn" :disabled="busy" @click="cancel">
                <Icon name="heroicons:stop" size="12" />
                Cancel
            </button>
        </div>
        <template v-if="status && ran">
            <div v-if="status.running">
                <div class="text-dim mb-1 flex justify-between text-[11px] tabular-nums">
                    <span class="flex items-center gap-1.5 text-white">
                        <Icon
                            name="heroicons:arrow-path"
                            size="12"
                            class="text-lava animate-spin"
                        />
                        {{ status.deep ? 'Deep backfill' : 'Backfill' }} running
                    </span>
                    <span>
                        {{ status.done_torrents }}/{{ status.total_torrents }} torrents,
                        {{ status.files_checked }} files checked
                    </span>
                </div>
                <div class="bg-border h-1 overflow-hidden rounded-full">
                    <div class="bg-lava h-full transition-all" :style="{ width: `${pct}%` }" />
                </div>
            </div>
            <p v-else class="text-dim text-[11px] tabular-nums">
                {{ status.cancelled ? 'Cancelled' : 'Last run' }}{{ status.deep ? ' (deep)' : '' }}:
                {{ status.done_torrents }}/{{ status.total_torrents }} torrents,
                {{ status.files_checked }} files checked<template v-if="status.finished_at"
                    >, <NuxtTime :datetime="status.finished_at" relative
                /></template>
            </p>
            <div class="flex flex-wrap gap-1.5 text-[11px]">
                <span
                    v-for="m in methods"
                    :key="m.label"
                    class="border-border rounded-full border px-2 py-px"
                >
                    <span class="text-dim">{{ m.label }}</span>
                    <span class="ml-1 text-white tabular-nums">{{ m.count }}</span>
                </span>
                <span class="border-emerald/30 text-emerald rounded-full border px-2 py-px">
                    {{ backfillLinkedTotal(status) }} linked
                </span>
                <span
                    v-if="status.errors"
                    class="border-lava/30 text-lava rounded-full border px-2 py-px"
                >
                    {{ status.errors }} error{{ status.errors === 1 ? '' : 's' }}
                </span>
            </div>
            <p v-if="status.last_error" class="text-lava text-[11px] break-words">
                Last error: {{ status.last_error }}
            </p>
        </template>
        <p v-if="error" class="text-lava text-[11px]">{{ error }}</p>
    </div>
</template>
