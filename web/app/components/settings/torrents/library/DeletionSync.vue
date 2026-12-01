<script setup lang="ts">
// Deletion sync: what happens in qBittorrent when a scene linked to a torrent file is deleted
// from GoonHub. Never a deletion in qBittorrent.
import type { TorrentDeletionSync } from '~/types/torrentLink';

const mode = defineModel<TorrentDeletionSync>({ required: true });

const options: { id: TorrentDeletionSync; label: string; description: string }[] = [
    {
        id: 'off',
        label: 'Off',
        description: 'qBittorrent is not told anything.',
    },
    {
        id: 'deselect',
        label: 'Deselect the file in qBittorrent (default)',
        description: 'The file is set to "Do not download" so that it is not downloaded again.',
    },
    {
        id: 'deselect_stop',
        label: 'Deselect, and stop the torrent when nothing is left',
        description: 'Also stops the torrent once none of its files is selected anymore.',
    },
];
</script>

<template>
    <div class="glass-panel space-y-3 p-5">
        <div>
            <h3 class="text-sm font-semibold text-white">Deletion sync</h3>
            <p class="text-dim mt-0.5 text-[11px]">
                When a scene linked to a torrent file is deleted from GoonHub. Nothing is ever
                deleted in qBittorrent (no torrent, no file). Changes are queued and retried while
                qBittorrent is unreachable.
            </p>
        </div>
        <fieldset class="space-y-1">
            <legend class="sr-only">Deletion sync</legend>
            <label
                v-for="o in options"
                :key="o.id"
                class="hover:bg-panel/60 flex cursor-pointer items-start gap-2 rounded-md p-1.5"
            >
                <input
                    type="radio"
                    name="torrent-deletion-sync"
                    class="accent-lava mt-0.5"
                    :checked="mode === o.id"
                    @change="mode = o.id"
                />
                <span>
                    <span class="block text-xs text-white">{{ o.label }}</span>
                    <span class="text-dim block text-[11px]">{{ o.description }}</span>
                </span>
            </label>
        </fieldset>
    </div>
</template>
