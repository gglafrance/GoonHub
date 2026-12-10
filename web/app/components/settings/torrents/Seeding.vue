<script setup lang="ts">
// Settings > Torrents > Seeding (torrents:policies): the rotation switch and its defaults,
// the policies per tracker, a dry run of the rotation, and its activity log.
import type { TorrentSeedingSettingsView } from '~/types/torrentSeeding';
import type SeedingActivity from '~/components/settings/torrents/seeding/Activity.vue';

const api = useApiTorrentSeeding();
const view = ref<TorrentSeedingSettingsView | null>(null);
const loading = ref(true);
const error = ref('');
const activity = ref<InstanceType<typeof SeedingActivity> | null>(null);

async function load() {
    try {
        view.value = await api.getSettings();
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
    <div class="space-y-5">
        <div v-if="loading" class="text-dim py-8 text-center text-xs">Loading...</div>
        <div
            v-if="error"
            class="border-lava/20 bg-lava/5 text-lava rounded-lg border px-3 py-2 text-xs"
        >
            {{ error }}
        </div>
        <template v-if="view">
            <SettingsTorrentsSeedingRotation :view="view" @saved="view = $event" />
            <SettingsTorrentsSeedingPolicies :view="view" @changed="load" />
            <SettingsTorrentsSeedingPreview @ran="activity?.reload()" />
            <SettingsTorrentsSeedingActivity ref="activity" />
        </template>
    </div>
</template>
