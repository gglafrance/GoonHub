<script setup lang="ts">
// "Downloaded" / "Downloading 42%" / "Stopped 42%": the qBittorrent torrent of a tracker
// torrent, a link to its page.
import type { TrackerClientMatch } from '~/types/trackerIndex';
import type { TrackerClientStatus } from '~/utils/trackerIndex';

defineProps<{ client: TrackerClientMatch; status: TrackerClientStatus }>();
</script>

<template>
    <NuxtLink
        :to="`/torrents/${client.id}`"
        class="shrink-0 rounded-full border px-1.5 text-[10px] tabular-nums"
        :class="
            status.kind === 'stopped'
                ? 'border-border text-muted hover:text-white'
                : 'border-emerald/40 text-emerald hover:bg-emerald/10'
        "
        :title="`In qBittorrent: ${client.name}`"
        @click.stop
    >
        {{ status.label }}
    </NuxtLink>
</template>
