<script setup lang="ts">
// Settings > Torrents (docs/TORRENTS.md): the GoonHub integration (torrents:integration), the
// qBittorrent preferences (torrents:client_settings) and the library links (torrents:link:
// linking and backfill, auto-import, inheritance rules, deletion sync). Features add their own
// sections here (policies, disk guard, throttling, previews, tracker index accounts).
const props = defineProps<{ activeSubTab: string }>();
</script>

<template>
    <div class="space-y-5">
        <SettingsTorrentsIntegration v-if="props.activeSubTab === 'integration'" />
        <SettingsTorrentsQBittorrent v-if="props.activeSubTab === 'qbittorrent'" />
        <SettingsTorrentsOperations v-if="props.activeSubTab === 'operations'" />
        <SettingsTorrentsLibrary v-if="props.activeSubTab === 'library'" />
        <SettingsTorrentsSeeding v-if="props.activeSubTab === 'seeding'" />
        <SettingsTorrentsPreviews v-if="props.activeSubTab === 'previews'" />
        <SettingsTorrentsTrackers v-if="props.activeSubTab === 'trackers'" />
    </div>
</template>
