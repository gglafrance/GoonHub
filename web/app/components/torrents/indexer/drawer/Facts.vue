<script setup lang="ts">
// Figures and extra facts of a tracker torrent (studio, starring, running time, resolution,
// info URL...), and when the index saw it.
import type { TrackerTorrent, TrackerTorrentDetail } from '~/types/trackerIndex';

const props = defineProps<{ torrent: TrackerTorrent; detail: TrackerTorrentDetail | null }>();

const { formatSize } = useFormatter();
const live = useTrackerClientLive();
const client = computed(() => live.clientOf(props.torrent));
const status = computed(() => (client.value ? trackerClientStatus(client.value) : null));

const extras = computed(() =>
    Object.entries(props.torrent.extra ?? {})
        .filter(([key, value]) => key !== 'info_url' && value)
        .map(([key, value]) => ({ label: key.replace(/_/g, ' '), value })),
);
/** The info URL, only when it is a web address. */
const infoUrl = computed(() => {
    const u = props.torrent.extra?.info_url ?? '';
    return /^https?:\/\//i.test(u) ? u : '';
});

const row = 'grid grid-cols-[7.5rem_1fr] gap-2 py-1 text-xs';
const key = 'text-dim text-[11px] capitalize';
</script>

<template>
    <dl class="divide-border/50 divide-y">
        <div :class="row">
            <dt :class="key">Size</dt>
            <dd class="text-white/80 tabular-nums">
                {{ formatSize(torrent.size) }}
                <span v-if="!torrent.size_exact" class="text-dim">(rounded)</span>
                <span v-if="torrent.file_count" class="text-dim">
                    · {{ torrent.file_count }} file{{ torrent.file_count === 1 ? '' : 's' }}
                </span>
            </dd>
        </div>
        <div :class="row">
            <dt :class="key">Peers</dt>
            <dd class="text-white/80 tabular-nums">
                <span :class="torrent.seeders > 0 ? 'text-emerald' : 'text-lava'">
                    {{ torrent.seeders }} seeders
                </span>
                · {{ torrent.leechers }} leechers · {{ torrent.snatched }} snatched
                <span v-if="torrent.freeleech" class="text-emerald">· freeleech</span>
            </dd>
        </div>
        <div v-if="torrent.added_at" :class="row">
            <dt :class="key">Added</dt>
            <dd class="text-white/80">
                <UiFormattedDate :datetime="torrent.added_at" time />
                <span class="text-dim"> (<NuxtTime :datetime="torrent.added_at" relative />) </span>
            </dd>
        </div>
        <div v-if="torrent.uploader" :class="row">
            <dt :class="key">Uploader</dt>
            <dd class="text-white/80">{{ torrent.uploader }}</dd>
        </div>
        <div v-for="e in extras" :key="e.label" :class="row">
            <dt :class="key">{{ e.label }}</dt>
            <dd class="break-words text-white/80">{{ e.value }}</dd>
        </div>
        <div v-if="infoUrl" :class="row">
            <dt :class="key">Info</dt>
            <dd class="min-w-0">
                <a
                    :href="infoUrl"
                    target="_blank"
                    rel="noopener noreferrer"
                    class="text-lava block truncate hover:underline"
                >
                    {{ infoUrl }}
                </a>
            </dd>
        </div>
        <div v-if="client && status" :class="row">
            <dt :class="key">qBittorrent</dt>
            <dd class="min-w-0">
                <NuxtLink
                    :to="`/torrents/${client.id}`"
                    class="text-lava block truncate hover:underline"
                >
                    {{ client.name || 'Open the torrent' }}
                </NuxtLink>
                <span
                    class="text-[10px]"
                    :class="status.kind === 'stopped' ? 'text-dim' : 'text-emerald'"
                >
                    {{ status.label }}
                    <template v-if="status.kind !== 'done' && client.dlspeed > 0">
                        · {{ formatSpeed(client.dlspeed) }}
                    </template>
                </span>
                <span class="text-dim text-[10px]">
                    ·
                    {{
                        client.method === 'id'
                            ? 'matched by the tracker id'
                            : client.method === 'added'
                              ? 'added from this page'
                              : 'matched by name and size'
                    }}
                </span>
            </dd>
        </div>
        <div v-if="detail?.details_fetched_at" :class="row">
            <dt :class="key">Details read</dt>
            <dd class="text-dim"><NuxtTime :datetime="detail.details_fetched_at" relative /></dd>
        </div>
        <div v-if="detail?.first_seen_at" :class="row">
            <dt :class="key">Indexed</dt>
            <dd class="text-dim"><NuxtTime :datetime="detail.first_seen_at" relative /></dd>
        </div>
    </dl>
</template>
