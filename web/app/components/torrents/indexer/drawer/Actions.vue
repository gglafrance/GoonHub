<script setup lang="ts">
// Actions of a tracker torrent: Add (useTrackerIndexAdd: downloads the .torrent server side,
// asks first on a tracker with a download quota, then the Add dialog), wishlist star, Open on
// tracker, Refresh from tracker.
import type { TrackerTorrent } from '~/types/trackerIndex';

const props = defineProps<{ torrent: TrackerTorrent; refreshing: boolean }>();
const emit = defineEmits<{ refresh: [] }>();

const perms = useMyPermissions();
const canAdd = computed(() => perms.has('torrents:add'));
const flow = useTrackerIndexAdd();
const busy = computed(() => flow.busyKey.value === props.torrent.key);
const error = computed(() =>
    flow.error.value?.key === props.torrent.key ? flow.error.value.text : '',
);
const quota = computed(() => trackerHasDownloadQuota(props.torrent.tracker));

const btn =
    'border-border text-muted flex items-center gap-1.5 rounded-md border px-2.5 py-1 text-xs hover:text-white disabled:opacity-40';
</script>

<template>
    <div class="space-y-2">
        <div class="flex flex-wrap items-center gap-2">
            <button
                v-if="canAdd"
                type="button"
                class="bg-lava hover:bg-lava-glow flex items-center gap-1.5 rounded-md px-3 py-1
                    text-xs font-semibold text-white disabled:opacity-40"
                :disabled="!!flow.busyKey.value"
                :title="quota ? 'The download counts against the daily quota of the account' : ''"
                @click="flow.request(torrent)"
            >
                <Icon
                    :name="busy ? 'svg-spinners:90-ring-with-bg' : 'heroicons:arrow-down-tray'"
                    size="13"
                />
                Add
            </button>
            <TorrentsIndexerWishStar :torrent="torrent" label />
            <a
                v-if="torrent.details_url"
                :href="torrent.details_url"
                target="_blank"
                rel="noopener noreferrer"
                :class="btn"
            >
                <Icon name="heroicons:arrow-top-right-on-square" size="13" />
                Open on tracker
            </a>
            <button
                type="button"
                :class="btn"
                :disabled="refreshing"
                title="Read the details page of the tracker again"
                @click="emit('refresh')"
            >
                <Icon
                    :name="refreshing ? 'svg-spinners:90-ring-with-bg' : 'heroicons:arrow-path'"
                    size="13"
                />
                Refresh from tracker
            </button>
        </div>
        <p v-if="error" class="text-lava text-xs">{{ error }}</p>
    </div>
</template>
