<script setup lang="ts">
// Deletion sync: what happens in qBittorrent when a scene linked to a torrent file is deleted
// from GoonHub. Never a deletion in qBittorrent.
import type { TorrentDeletionSync } from '~/types/torrentLink';

const mode = defineModel<TorrentDeletionSync>({ required: true });

const options: { value: TorrentDeletionSync; label: string; desc: string }[] = [
    { value: 'off', label: 'Nothing', desc: 'qBittorrent is not told anything.' },
    {
        value: 'deselect',
        label: 'Deselect the file (default)',
        desc: 'Set to "Do not download", so that it is not downloaded again.',
    },
    {
        value: 'deselect_stop',
        label: 'Deselect, then stop',
        desc: 'Also stops the torrent once none of its files is selected anymore.',
    },
];
</script>

<template>
    <SettingsSection
        title="Deletion sync"
        description="Nothing is ever deleted in qBittorrent, no torrent and no file. Changes wait and are retried while it is unreachable."
    >
        <SettingsChoice
            v-model="mode"
            label="When a linked scene is deleted from GoonHub"
            :options="options"
        />
    </SettingsSection>
</template>
