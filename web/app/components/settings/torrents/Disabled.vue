<script setup lang="ts">
// The one thing to say on a page that needs qBittorrent while the integration is off.
defineProps<{ what: string }>();
</script>

<template>
    <SettingsNotice tone="info">
        The qBittorrent integration is off: {{ what }}
        <NuxtLink
            to="/settings?tab=torrents&subtab=integration"
            class="text-white underline underline-offset-2"
        >
            Turn it on
        </NuxtLink>
    </SettingsNotice>
</template>
