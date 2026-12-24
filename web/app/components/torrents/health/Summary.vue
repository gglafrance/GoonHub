<script setup lang="ts">
// One card per health kind with its count; the chosen kind is listed below.
import type { TorrentHealthKind, TorrentHealthSummary } from '~/types/torrentOps';

const props = defineProps<{ summary: TorrentHealthSummary }>();
const kind = defineModel<TorrentHealthKind>('kind', { required: true });

function subtitle(id: TorrentHealthKind): string {
    const s = props.summary;
    if (id === 'missing_files' && s.missing_torrents) {
        return `in ${s.missing_torrents} torrent${s.missing_torrents === 1 ? '' : 's'}`;
    }
    if (id === 'stalled') return `no progress for ${s.stall_minutes} min`;
    if (id === 'orphans') {
        if (!s.orphans) return 'not scanned yet';
        return s.orphans.truncated ? 'partial scan (entry limit)' : 'files of no torrent';
    }
    return '';
}
</script>

<template>
    <div class="mb-4 grid grid-cols-2 gap-2 sm:grid-cols-4 xl:grid-cols-7">
        <button
            v-for="d in TORRENT_HEALTH_KINDS"
            :key="d.id"
            type="button"
            class="glass-panel flex flex-col items-start gap-1 border p-3 text-left
                transition-colors"
            :class="kind === d.id ? 'border-lava/40' : 'border-border hover:border-white/20'"
            :title="d.description"
            @click="kind = d.id"
        >
            <span class="text-dim flex items-center gap-1.5 text-[11px]">
                <Icon :name="d.icon" size="13" />
                {{ d.label }}
            </span>
            <span
                class="text-xl font-semibold tabular-nums"
                :class="healthToneClasses(d.tone, summary.counts[d.id] ?? 0)"
            >
                {{ (summary.counts[d.id] ?? 0).toLocaleString() }}
            </span>
            <span class="text-dim truncate text-[10px]">{{ subtitle(d.id) }}</span>
        </button>
    </div>
</template>
