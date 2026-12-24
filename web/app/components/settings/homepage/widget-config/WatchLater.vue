<script setup lang="ts">
// Config of the watch_later widget.
const config = defineModel<Record<string, unknown>>({ required: true });

const hideWatched = computed({
    get: () => config.value.hide_watched !== false,
    set: (v: boolean) => (config.value = { ...config.value, hide_watched: v }),
});
</script>

<template>
    <SettingsHomepageWidgetConfigScenesToggleRow
        v-model="hideWatched"
        label="Hide watched items"
        description="Leave out what you watched to the end (kept in the queue when Settings > Player > Remove once watched is off)"
    />
</template>
