<script setup lang="ts">
// Settings > Torrents (docs/TORRENTS.md): the GoonHub integration (torrents:integration) and
// the qBittorrent preferences (torrents:client_settings). Features add their own sections here
// (policies, disk guard, throttling, inheritance rules, deletion sync, previews).
const props = defineProps<{ activeSubTab: string }>();
</script>

<template>
    <div class="space-y-5">
        <SettingsTorrentsIntegration v-if="props.activeSubTab === 'integration'" />
        <SettingsTorrentsQBittorrent v-if="props.activeSubTab === 'qbittorrent'" />
        <SettingsTorrentsOperations v-if="props.activeSubTab === 'operations'" />
    </div>
</template>
