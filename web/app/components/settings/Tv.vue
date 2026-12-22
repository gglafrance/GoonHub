<script setup lang="ts">
// Settings > TV (docs/TV_CHANNELS.md): the settings of the instance (tv:manage_settings) and its
// channels (tv:manage_channels).
const props = defineProps<{ activeSubTab: string }>();
</script>

<template>
    <SettingsTvGeneral v-if="props.activeSubTab === 'general'" />
    <TvManageManager v-else-if="props.activeSubTab === 'channels'" scope="instance" />
</template>
