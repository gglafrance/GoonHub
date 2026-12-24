<script setup lang="ts">
// Live state of the integration in Settings > Torrents.
import type { TorrentIntegrationStatus } from '~/types/torrents';

const props = defineProps<{ status: TorrentIntegrationStatus }>();
const look = computed(() => {
    if (!props.status.enabled) return { label: 'Off', dot: 'bg-white/30' };
    if (props.status.connected) return { label: 'Connected', dot: 'bg-emerald' };
    return { label: 'Not connected', dot: 'bg-lava' };
});
</script>

<template>
    <SettingsRow label="Status">
        <template #hint>
            <template v-if="status.version">
                qBittorrent {{ status.version }} (WebAPI {{ status.webapi_version }})
            </template>
            <template v-if="status.enabled"> · {{ status.torrent_count }} torrents</template>
            <template v-if="status.last_sync_at">
                · synced <NuxtTime :datetime="status.last_sync_at" relative />
            </template>
            <span v-if="status.error" class="text-lava block">{{ status.error }}</span>
        </template>
        <span class="flex items-center gap-2 text-sm text-white">
            <span class="h-2 w-2 rounded-full" :class="look.dot" />
            {{ look.label }}
        </span>
    </SettingsRow>
</template>
