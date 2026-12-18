<script setup lang="ts">
import type { SmartPlaylistLimits } from '~/types/playlist';

const perms = useMyPermissions();
const { getAppSettings, updateAppSettings } = useApiAdmin();

const props = defineProps<{
    activeSubTab: string;
}>();

const canManageSettings = computed(() => perms.has('settings:manage'));

// Admin app settings state (lives here so it survives sub-tab switches)
const serveOGMetadata = ref(true);
const originalServeOGMetadata = ref(true);
const trashRetentionDays = ref(7);
const transcodingEnabled = ref(true);
const originalTranscodingEnabled = ref(true);
// Cap of the smart playlists ('' = the config default) and where it comes from
const smartMaxItems = ref<string | number>('');
const originalSmartMaxItems = ref<number | null>(null);
const smartLimits = ref<SmartPlaylistLimits | null>(null);

const smartMaxItemsValue = (): number | null => parseSmartPlaylistCap(smartMaxItems.value);

const loadAppSettings = async () => {
    if (!canManageSettings.value || props.activeSubTab !== 'advanced') return;
    try {
        const data = await getAppSettings();
        serveOGMetadata.value = data.serve_og_metadata;
        originalServeOGMetadata.value = data.serve_og_metadata;
        trashRetentionDays.value = data.trash_retention_days;
        transcodingEnabled.value = data.transcoding_enabled ?? true;
        originalTranscodingEnabled.value = transcodingEnabled.value;
        applySmartSettings(data);
    } catch {
        // Silently fail - default values are already set
    }
};

function applySmartSettings(data: {
    smart_playlist_max_items?: number | null;
    smart_playlist_limits?: SmartPlaylistLimits;
}) {
    originalSmartMaxItems.value = data.smart_playlist_max_items ?? null;
    smartMaxItems.value = originalSmartMaxItems.value ?? '';
    smartLimits.value = data.smart_playlist_limits ?? null;
}

const hasUnsavedAppSettings = computed(() => {
    if (!canManageSettings.value) return false;
    return (
        serveOGMetadata.value !== originalServeOGMetadata.value ||
        transcodingEnabled.value !== originalTranscodingEnabled.value ||
        smartMaxItemsValue() !== originalSmartMaxItems.value
    );
});

const saveAppSettings = async () => {
    const updated = await updateAppSettings({
        serve_og_metadata: serveOGMetadata.value,
        trash_retention_days: trashRetentionDays.value,
        transcoding_enabled: transcodingEnabled.value,
        smart_playlist_max_items: smartMaxItemsValue(),
    });
    originalServeOGMetadata.value = serveOGMetadata.value;
    originalTranscodingEnabled.value = transcodingEnabled.value;
    if (updated) applySmartSettings(updated);
};

defineExpose({ hasUnsavedAppSettings, saveAppSettings });

onMounted(() => {
    loadAppSettings();
});
</script>

<template>
    <div class="space-y-6">
        <SettingsAppGeneral v-if="props.activeSubTab === 'general'" />
        <SettingsAppDisplay v-if="props.activeSubTab === 'display'" />
        <SettingsAppSortDefaults v-if="props.activeSubTab === 'sort-defaults'" />
        <SettingsAppCardTemplate v-if="props.activeSubTab === 'card-template'" />
        <SettingsAppSearch v-if="props.activeSubTab === 'search'" />
        <SettingsAppAdvanced
            v-if="props.activeSubTab === 'advanced'"
            v-model:serve-og-metadata="serveOGMetadata"
            v-model:transcoding-enabled="transcodingEnabled"
            v-model:smart-max-items="smartMaxItems"
            :smart-limits="smartLimits"
        />
    </div>
</template>
