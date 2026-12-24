<script setup lang="ts">
// Settings > Torrents > Seeding (torrents:policies): the rotation switch and its defaults,
// the policies per tracker, a dry run of the rotation, and its activity log.
import type { TorrentSeedingSettingsView } from '~/types/torrentSeeding';
import type SeedingActivity from '~/components/settings/torrents/seeding/Activity.vue';

const api = useApiTorrentSeeding();
const view = ref<TorrentSeedingSettingsView | null>(null);
const loading = ref(true);
const error = ref('');
/** The integration is off: the settings can be prepared, nothing runs. */
const off = ref(false);
const activity = ref<InstanceType<typeof SeedingActivity> | null>(null);

async function load() {
    try {
        const [settings, status] = await Promise.all([
            api.getSettings(),
            useApiTorrents().getStatus(),
        ]);
        view.value = settings;
        off.value = !status.enabled;
        error.value = '';
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to load the seeding settings';
    } finally {
        loading.value = false;
    }
}

onMounted(load);
</script>

<template>
    <SettingsLoading v-if="loading" :rows="8" />
    <div v-else class="space-y-9">
        <SettingsNotice v-if="error" tone="error" :message="error" />
        <SettingsTorrentsDisabled
            v-if="view && off"
            what="the rotation can be prepared here, nothing runs until it is on."
        />
        <template v-if="view">
            <SettingsTorrentsSeedingRotation :view="view" @saved="view = $event" />
            <SettingsTorrentsSeedingPolicies :view="view" @changed="load" />
            <template v-if="!off">
                <SettingsTorrentsSeedingPreview @ran="activity?.reload()" />
                <SettingsTorrentsSeedingActivity ref="activity" />
            </template>
        </template>
    </div>
</template>
