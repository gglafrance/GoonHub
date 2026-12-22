<script setup lang="ts">
import type { DuplicationConfig } from '~/types/duplicates';

// Settings > Library > Duplicates (duplicates:manage), docs/DUPLICATION_DETECTION.md
const { getConfig, updateConfig } = useApiDuplicates();

const { form, loadError } = useSettingsObject<DuplicationConfig>({
    load: getConfig,
    save: async (config) => {
        await updateConfig(config as unknown as Record<string, unknown>);
        return config;
    },
});
</script>

<template>
    <SettingsNotice v-if="loadError" tone="error" :message="loadError" />
    <SettingsLoading v-else-if="!form" />
    <DuplicatesConfigPanel v-else v-model="form" />
</template>
