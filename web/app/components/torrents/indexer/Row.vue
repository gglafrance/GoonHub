<script setup lang="ts">
// One result: thumbnail (mouse wheel over it: the other pictures), title, wishlist star,
// tracker, categories, tags (click: filter on the tag), figures, age, freeleech and its
// qBittorrent state (green row when downloaded, progress bar while downloading, live). A click
// opens the details drawer.
import type { TrackerTorrent } from '~/types/trackerIndex';

const props = defineProps<{ torrent: TrackerTorrent; selected: boolean }>();
const emit = defineEmits<{ open: [t: TrackerTorrent]; tag: [tag: string] }>();

const { formatSize } = useFormatter();
const t = computed(() => props.torrent);
const categories = computed(() =>
    [t.value.category_name || t.value.category, ...(t.value.subcategories ?? [])].filter(Boolean),
);
const tags = computed(() => (t.value.tags ?? []).slice(0, 8));
const moreTags = computed(() => Math.max(0, (t.value.tags?.length ?? 0) - tags.value.length));
const line = computed(() => t.value.description.replace(/\s+/g, ' ').trim().slice(0, 220));
const live = useTrackerClientLive();
const client = computed(() => live.clientOf(t.value));
const status = computed(() => (client.value ? trackerClientStatus(client.value) : null));
const rowClass = computed(() => {
    const tint = trackerClientRowClass(status.value);
    return tint || (props.selected ? 'bg-lava/5 border-transparent' : 'border-transparent');
});
</script>

<template>
    <li
        class="group relative flex cursor-pointer gap-3 border-l-2 px-3 py-2 transition-colors
            hover:bg-white/3"
        :class="[rowClass, { 'ring-lava/30 ring-1 ring-inset': selected && status }]"
        tabindex="0"
        @click="emit('open', t)"
        @keydown.enter="emit('open', t)"
    >
        <TorrentsIndexerThumb
            :images="t.images ?? []"
            class="h-24 w-32 sm:h-32 sm:w-48"
            icon-size="18"
        />
        <div class="min-w-0 flex-1">
            <div class="flex items-start gap-2">
                <p
                    class="min-w-0 flex-1 text-xs font-medium break-words text-white
                        group-hover:underline"
                >
                    {{ t.title }}
                </p>
                <span
                    v-if="t.freeleech"
                    class="border-emerald/40 text-emerald shrink-0 rounded-full border px-1.5
                        text-[10px]"
                >
                    Freeleech
                </span>
                <TorrentsIndexerClientBadge
                    v-if="client && status"
                    :client="client"
                    :status="status"
                />
                <TorrentsIndexerWishStar :torrent="t" />
            </div>
            <p class="text-dim mt-0.5 flex flex-wrap items-center gap-x-2 text-[10px]">
                <span class="bg-surface border-border rounded border px-1 text-white/70">
                    {{ t.tracker_name || t.tracker }}
                </span>
                <span v-if="categories.length">{{ categories.join(' / ') }}</span>
                <span class="tabular-nums">{{ formatSize(t.size) }}</span>
                <span class="tabular-nums" title="Seeders / leechers">
                    <span :class="t.seeders > 0 ? 'text-emerald' : 'text-lava'">{{
                        t.seeders
                    }}</span>
                    / {{ t.leechers }}
                </span>
                <span class="tabular-nums" title="Snatched">{{ t.snatched }} snatched</span>
                <NuxtTime v-if="t.added_at" :datetime="t.added_at" relative />
            </p>
            <p v-if="line" class="text-dim mt-0.5 truncate text-[11px]">{{ line }}</p>
            <div v-if="tags.length" class="mt-1 flex flex-wrap gap-1">
                <button
                    v-for="tag in tags"
                    :key="tag"
                    type="button"
                    class="border-border text-muted hover:border-lava/40 hover:text-lava
                        rounded-full border px-1.5 text-[10px]"
                    :title="`Only torrents tagged ${tag}`"
                    @click.stop="emit('tag', tag)"
                >
                    {{ tag }}
                </button>
                <span v-if="moreTags" class="text-dim text-[10px]">+{{ moreTags }}</span>
            </div>
        </div>
        <TorrentsIndexerClientProgress v-if="client && status" :client="client" :status="status" />
    </li>
</template>
