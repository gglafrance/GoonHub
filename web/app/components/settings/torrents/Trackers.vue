<script setup lang="ts">
// Settings > Torrents > Trackers (torrents:indexer_manage; docs/TRACKER_INDEX.md): one card per
// supported tracker (account, sign-in, connection, index settings, crawl status and control),
// the proxies and the exclusion rules. The status is polled every 5 s while the page is
// visible.
import type { TrackerAccountView, TrackerProxyView } from '~/types/trackerIndex';

const api = useApiTrackerIndex();
const accounts = ref<TrackerAccountView[]>([]);
const proxies = ref<TrackerProxyView[]>([]);
const loading = ref(true);
const error = ref('');

async function loadAccounts() {
    try {
        accounts.value = (await api.accounts()).accounts;
        error.value = '';
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to load the tracker accounts';
    }
}

async function loadProxies() {
    try {
        proxies.value = (await api.proxies()).proxies;
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to load the proxies';
    }
}

function onSaved(view: TrackerAccountView) {
    accounts.value = accounts.value.map((a) => (a.tracker === view.tracker ? view : a));
    loadAccounts();
    loadProxies();
}

let timer: ReturnType<typeof setInterval> | null = null;
onMounted(async () => {
    await Promise.all([loadAccounts(), loadProxies()]);
    loading.value = false;
    timer = setInterval(() => {
        if (!document.hidden) loadAccounts();
    }, 5000);
});
onBeforeUnmount(() => {
    if (timer) clearInterval(timer);
});
</script>

<template>
    <div class="space-y-5">
        <div class="glass-panel p-4">
            <h3 class="text-sm font-semibold text-white">Tracker accounts</h3>
            <p class="text-dim mt-0.5 text-[11px] leading-relaxed">
                Link your accounts on private trackers: GoonHub reads their torrent lists slowly
                (one request every few seconds) into a local index you can search in Torrents >
                Search, or searches the tracker live when the index of an account is off. It only
                reads pages: it never posts, votes or changes a setting of the account, and never
                downloads a .torrent until you press Add. Passwords and cookies stay on the server
                and are never shown again.
            </p>
        </div>
        <div v-if="loading" class="text-dim py-8 text-center text-xs">Loading...</div>
        <div
            v-if="error"
            class="border-lava/20 bg-lava/5 text-lava rounded-lg border px-3 py-2 text-xs"
        >
            {{ error }}
        </div>
        <template v-if="!loading">
            <SettingsTorrentsTrackersAccountCard
                v-for="a in accounts"
                :key="a.tracker"
                :account="a"
                :proxies="proxies"
                @saved="onSaved"
                @changed="loadAccounts"
            />
            <SettingsTorrentsTrackersProxies :proxies="proxies" @changed="loadProxies" />
            <SettingsTorrentsTrackersExclusions :accounts="accounts" />
        </template>
    </div>
</template>
