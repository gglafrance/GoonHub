<script setup lang="ts">
// Live state of the integration in Settings > Torrents.
import type { TorrentIntegrationStatus } from '~/types/torrents';

defineProps<{ status: TorrentIntegrationStatus | null }>();
</script>

<template>
    <div v-if="status" class="flex flex-wrap items-center gap-2 text-[11px]">
        <span
            class="rounded-full border px-2 py-0.5"
            :class="
                !status.enabled
                    ? 'border-border text-dim'
                    : status.connected
                      ? 'border-emerald/30 bg-emerald/10 text-emerald'
                      : 'border-lava/30 bg-lava/10 text-lava'
            "
        >
            {{ !status.enabled ? 'Disabled' : status.connected ? 'Connected' : 'Not connected' }}
        </span>
        <span v-if="status.version" class="text-dim">
            qBittorrent {{ status.version }} (WebAPI {{ status.webapi_version }})
        </span>
        <span v-if="status.enabled" class="text-dim">{{ status.torrent_count }} torrents</span>
        <span v-if="status.last_sync_at" class="text-dim">
            synced <NuxtTime :datetime="status.last_sync_at" relative />
        </span>
        <span v-if="status.error" class="text-lava">{{ status.error }}</span>
    </div>
</template>
