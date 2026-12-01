<script setup lang="ts">
// Rotation log entries (of one torrent, or of every torrent with names shown).
import type { TorrentSeedingLogEntry } from '~/types/torrentSeeding';

withDefaults(
    defineProps<{ entries: TorrentSeedingLogEntry[]; showNames?: boolean; title?: string }>(),
    {
        showNames: false,
        title: 'Rotation log',
    },
);

const ACTIONS: Record<string, { label: string; cls: string }> = {
    start: { label: 'Started', cls: 'text-emerald' },
    stop: { label: 'Stopped', cls: 'text-amber-400' },
    override: { label: 'Change', cls: 'text-muted' },
    error: { label: 'Error', cls: 'text-lava' },
};

function reasonText(reason: string): string {
    if (reason.startsWith('user: ')) return `by a user: ${reason.slice(6)}`;
    return seedReasonLabel(reason);
}
</script>

<template>
    <section class="glass-panel p-4">
        <h3 class="mb-2 text-sm font-semibold text-white">{{ title }}</h3>
        <p v-if="entries.length === 0" class="text-dim text-[11px]">Nothing yet.</p>
        <ul v-else class="divide-border/50 divide-y">
            <li
                v-for="e in entries"
                :key="e.id"
                class="flex flex-wrap items-baseline gap-x-2 py-1.5 text-[11px]"
            >
                <span class="text-dim w-28 shrink-0 tabular-nums">
                    <NuxtTime :datetime="e.created_at" relative />
                </span>
                <span
                    class="w-14 shrink-0 font-medium"
                    :class="ACTIONS[e.action]?.cls ?? 'text-muted'"
                >
                    {{ ACTIONS[e.action]?.label ?? e.action }}
                </span>
                <NuxtLink
                    v-if="showNames && e.torrent_id"
                    :to="`/torrents/${e.torrent_id}?tab=seeding`"
                    class="max-w-80 truncate text-white hover:underline"
                    :title="e.torrent_name"
                >
                    {{ e.torrent_name }}
                </NuxtLink>
                <span v-else-if="showNames" class="max-w-80 truncate text-white">{{
                    e.torrent_name
                }}</span>
                <span class="text-dim min-w-0 flex-1">{{ reasonText(e.reason) }}</span>
            </li>
        </ul>
    </section>
</template>
