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
    <SettingsLoading v-if="loading" :rows="8" />
    <div v-else class="space-y-9">
        <SettingsNotice v-if="error" tone="error" :message="error" />
        <SettingsNotice tone="warning">
            <p>
                A tracker can suspend an account for automated browsing. Check its rules, and keep
                the pause between requests long.
            </p>
            <p class="text-muted mt-1">
                GoonHub only reads pages: it never posts, votes or changes a setting of the account,
                and downloads a .torrent only when you press Add.
            </p>
        </SettingsNotice>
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
    </div>
</template>
