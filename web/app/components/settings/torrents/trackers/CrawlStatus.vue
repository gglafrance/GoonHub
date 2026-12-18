<script setup lang="ts">
// Crawl of an account: its progress (CrawlProgress) and its controls (refresh now, pause/resume, restart the full read, retry failed details,
// purge the local index after a confirmation).
import type { TrackerAccountView, TrackerCrawlAction } from '~/types/trackerIndex';

const props = defineProps<{ account: TrackerAccountView }>();
const emit = defineEmits<{ changed: [] }>();

const api = useApiTrackerIndex();
const busy = ref<TrackerCrawlAction | ''>('');
const note = ref('');
const error = ref('');
const confirmPurge = ref(false);
const confirmRestart = ref(false);

const crawl = computed(() => props.account.crawl);
const stats = computed(() => props.account.stats);

async function run(action: TrackerCrawlAction) {
    confirmPurge.value = false;
    confirmRestart.value = false;
    busy.value = action;
    note.value = '';
    error.value = '';
    try {
        const res = await api.crawl(props.account.tracker, action, action === 'purge');
        if (action === 'purge') note.value = `${res.deleted ?? 0} torrents removed from the index.`;
        else if (action === 'retry_details') note.value = `${res.reset ?? 0} details queued again.`;
        else note.value = 'Done.';
        emit('changed');
    } catch (e) {
        error.value = trackerApiErrorText(e, 'Failed');
    } finally {
        busy.value = '';
    }
}

const btn =
    'border-border text-muted rounded-md border px-2.5 py-1 text-[11px] hover:text-white disabled:opacity-40';
const n = (v: number | undefined) => (v ?? 0).toLocaleString('en-US');
</script>

<template>
    <div class="border-border space-y-3 border-t pt-4">
        <SettingsTorrentsTrackersCrawlProgress :account="account" />

        <div class="flex flex-wrap items-center gap-2">
            <template v-if="account.index_enabled">
                <button type="button" :class="btn" :disabled="!!busy" @click="run('run_now')">
                    Refresh now
                </button>
                <button
                    type="button"
                    :class="btn"
                    :disabled="!!busy"
                    @click="run(crawl?.paused ? 'resume' : 'pause')"
                >
                    {{ crawl?.paused ? 'Resume' : 'Pause' }}
                </button>
                <button
                    type="button"
                    :class="btn"
                    :disabled="!!busy"
                    @click="confirmRestart = true"
                >
                    Restart full read
                </button>
                <button type="button" :class="btn" :disabled="!!busy" @click="run('retry_details')">
                    Retry failed details
                </button>
            </template>
            <button
                type="button"
                class="border-lava/30 text-lava hover:bg-lava/10 rounded-md border px-2.5 py-1
                    text-[11px] disabled:opacity-40"
                :disabled="!!busy"
                @click="confirmPurge = true"
            >
                Purge index
            </button>
            <span v-if="note" class="text-emerald text-[11px]">{{ note }}</span>
            <span v-if="error" class="text-lava text-[11px]">{{ error }}</span>
        </div>

        <UiConfirmModal
            :visible="confirmPurge"
            :title="`Purge the index of ${account.info.name}?`"
            confirm-label="Purge the index"
            icon="heroicons:trash"
            @close="confirmPurge = false"
            @confirm="run('purge')"
        >
            <p>
                This deletes the local index of this tracker ({{ n(stats?.torrents) }} torrents):
                their titles, descriptions and tags in GoonHub. No file is deleted, nothing changes
                on the tracker nor in qBittorrent.
            </p>
            <p>The crawl reads the whole list again afterwards (hours).</p>
        </UiConfirmModal>
        <UiConfirmModal
            :visible="confirmRestart"
            title="Restart the full read?"
            confirm-label="Restart"
            icon="heroicons:arrow-path"
            @close="confirmRestart = false"
            @confirm="run('restart_backfill')"
        >
            <p>
                The crawl reads the whole list of the tracker again, page by page (hours), to update
                the seeders and find removed torrents. The index stays usable meanwhile.
            </p>
        </UiConfirmModal>
    </div>
</template>
