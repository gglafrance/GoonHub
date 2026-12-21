<script setup lang="ts">
// Settings of the features computed from the fingerprints (docs/TRACKLISTS.md)
defineProps<{ activeSubTab: string }>();
</script>

<template>
    <SettingsAnalysisTracklists v-if="activeSubTab === 'tracklists'" />
</template>
