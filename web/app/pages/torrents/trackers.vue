<script setup lang="ts">
// Tracker dashboard (docs/TORRENTS.md, "Seeding policies, trackers and RSS"): statistics per
// tracker host, hit-and-run risk, unregistered/errored torrents and the daily history.
import type { TrackerDashboard } from '~/types/torrentSeeding';

definePageMeta({
    middleware: 'auth',
    permissions: ['torrents:view'],
});
useHead({ title: 'Trackers' });

const api = useApiTorrentSeeding();
const perms = useMyPermissions();
const dash = ref<TrackerDashboard | null>(null);
const loading = ref(true);
const error = ref('');
const days = ref(90);

async function load() {
    error.value = '';
    try {
        dash.value = await api.getTrackers(days.value);
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to load the trackers';
    } finally {
        loading.value = false;
    }
}

onMounted(load);
watch(days, load);
</script>

<template>
    <div class="mx-auto max-w-415 px-4 py-6 sm:px-5">
        <div class="mb-4 flex flex-wrap items-end justify-between gap-3">
            <div>
                <h1 class="text-lg font-bold text-white">Trackers</h1>
                <p v-if="dash" class="text-dim mt-1 text-xs">
                    Seeding rotation {{ dash.rotation_enabled ? 'on' : 'off' }}
                    <template v-if="dash.tracker_checked_at">
                        . Tracker messages read
                        <NuxtTime :datetime="dash.tracker_checked_at" relative />
                    </template>
                </p>
            </div>
            <div class="flex gap-2">
                <NuxtLink
                    v-if="perms.has('torrents:policies')"
                    to="/settings?tab=torrents&subtab=seeding"
                    class="border-border text-muted hover:border-lava/30 rounded-md border px-3 py-1
                        text-xs hover:text-white"
                >
                    Seeding policies
                </NuxtLink>
                <button
                    type="button"
                    class="border-border text-muted hover:border-lava/30 rounded-md border px-3 py-1
                        text-xs hover:text-white"
                    @click="load"
                >
                    Refresh
                </button>
            </div>
        </div>
        <TorrentsPageNav />

        <div v-if="loading" class="text-dim py-10 text-center text-xs">Loading...</div>
        <div
            v-else-if="error"
            class="border-lava/20 bg-lava/5 text-lava rounded-lg border px-3 py-2 text-xs"
        >
            {{ error }}
        </div>
        <div v-else-if="dash" class="space-y-4">
            <p
                v-if="dash.trackers.length === 0"
                class="glass-panel text-dim p-8 text-center text-sm"
            >
                No torrent yet.
            </p>
            <TorrentsTrackersHistory
                v-if="dash.trackers.length"
                v-model:days="days"
                :history="dash.history"
                :retention-days="dash.snapshot_retention_days"
            />
            <TorrentsTrackersCard v-for="t in dash.trackers" :key="t.tracker_host" :tracker="t" />
        </div>
    </div>
</template>
