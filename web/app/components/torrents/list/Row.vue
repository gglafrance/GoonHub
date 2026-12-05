<script setup lang="ts">
// One torrent of the list: a grid row on desktop, a card on phones (fixed heights: the list is
// windowed).
import type { TorrentListItem } from '~/types/torrents';

const props = defineProps<{
    torrent: TorrentListItem;
    selected: boolean;
    mobile: boolean;
    showSize: boolean;
    height: number;
}>();

const emit = defineEmits<{ select: [id: number, shift: boolean] }>();

const { formatSize } = useFormatter();
const t = computed(() => props.torrent);
const pct = computed(() => Math.floor(t.value.progress * 1000) / 10);
const to = computed(() => (t.value.id ? `/torrents/${t.value.id}` : undefined));

function onCheck(e: MouseEvent) {
    emit('select', t.value.id, e.shiftKey);
}
</script>

<template>
    <div
        v-if="!mobile"
        class="torrent-grid border-border/50 hover:bg-panel/50 border-b px-3 text-xs"
        :class="[{ 'with-size': showSize, 'bg-lava/5': selected }]"
        :style="{ height: `${height}px` }"
    >
        <input
            type="checkbox"
            class="accent-lava h-3.5 w-3.5"
            :checked="selected"
            :aria-label="`Select ${t.name}`"
            @click="onCheck"
        />
        <div class="min-w-0">
            <NuxtLink :to="to" class="block truncate text-white hover:underline" :title="t.name">
                {{ t.name || t.torrent_id }}
            </NuxtLink>
            <div class="text-dim flex gap-1.5 truncate text-[10px]">
                <span v-if="t.category">{{ t.category }}</span>
                <span v-for="tag in t.tags" :key="tag" class="text-muted">#{{ tag }}</span>
                <span v-if="t.tracker_host">{{ t.tracker_host }}</span>
                <span v-if="t.linked_count > 0" class="text-emerald">
                    {{ t.linked_count }}/{{ t.file_count }} linked
                </span>
                <TorrentsPreviewRowIcon :torrent-id="t.id" />
            </div>
        </div>
        <span v-if="showSize" class="text-dim text-right tabular-nums">
            {{ t.size !== undefined ? formatSize(t.size) : '' }}
        </span>
        <div class="flex items-center gap-1.5">
            <span class="bg-border block h-1.5 flex-1 overflow-hidden rounded-full">
                <span
                    class="block h-full rounded-full"
                    :class="t.progress >= 1 ? 'bg-emerald' : 'bg-lava'"
                    :style="{ width: `${pct}%` }"
                />
            </span>
            <span class="text-dim w-10 text-right text-[10px] tabular-nums">{{ pct }}%</span>
        </div>
        <span>
            <span
                class="inline-block truncate rounded-full border px-2 py-px text-[10px]"
                :class="torrentStateClasses(t.state, t.removed)"
            >
                {{ torrentStateLabel(t.state, t.removed) }}
            </span>
        </span>
        <span class="text-dim text-right text-[10px] leading-tight tabular-nums">
            <span class="block">{{ formatSpeed(t.dlspeed) }}</span>
            <span class="block">{{ formatSpeed(t.upspeed) }}</span>
        </span>
        <span class="text-dim text-right tabular-nums">{{ formatEta(t.eta) }}</span>
        <span class="text-dim text-right tabular-nums">{{ formatRatio(t.ratio) }}</span>
        <span class="text-dim text-right tabular-nums">{{ t.num_seeds }} / {{ t.num_leechs }}</span>
    </div>
    <div
        v-else
        class="border-border/50 flex gap-2.5 border-b px-3 py-2 text-xs"
        :class="{ 'bg-lava/5': selected }"
        :style="{ height: `${height}px` }"
    >
        <input
            type="checkbox"
            class="accent-lava mt-0.5 h-4 w-4 shrink-0"
            :checked="selected"
            :aria-label="`Select ${t.name}`"
            @click="onCheck"
        />
        <NuxtLink :to="to" class="min-w-0 flex-1">
            <span class="block truncate text-white">{{ t.name || t.torrent_id }}</span>
            <span class="mt-1 flex items-center gap-2">
                <span
                    class="rounded-full border px-1.5 py-px text-[10px]"
                    :class="torrentStateClasses(t.state, t.removed)"
                >
                    {{ torrentStateLabel(t.state, t.removed) }}
                </span>
                <span class="text-dim text-[10px] tabular-nums">
                    {{ pct }}%<template v-if="showSize && t.size !== undefined">
                        of {{ formatSize(t.size) }}</template
                    >
                </span>
            </span>
            <span class="bg-border mt-1.5 block h-1 overflow-hidden rounded-full">
                <span
                    class="block h-full rounded-full"
                    :class="t.progress >= 1 ? 'bg-emerald' : 'bg-lava'"
                    :style="{ width: `${pct}%` }"
                />
            </span>
            <span class="text-dim mt-1 flex gap-2 text-[10px] tabular-nums">
                <span v-if="t.dlspeed">{{ formatSpeed(t.dlspeed) }} down</span>
                <span v-if="t.upspeed">{{ formatSpeed(t.upspeed) }} up</span>
                <span>ratio {{ formatRatio(t.ratio) }}</span>
                <span v-if="t.category" class="truncate">{{ t.category }}</span>
                <TorrentsPreviewRowIcon :torrent-id="t.id" :link="false" />
            </span>
        </NuxtLink>
    </div>
</template>

<style scoped>
.torrent-grid {
    display: grid;
    grid-template-columns: 1.25rem minmax(0, 1fr) 8rem 8.5rem 7.5rem 4rem 3.5rem 5.5rem;
    align-items: center;
    gap: 0.75rem;
}
.torrent-grid.with-size {
    grid-template-columns: 1.25rem minmax(0, 1fr) 5rem 8rem 8.5rem 7.5rem 4rem 3.5rem 5.5rem;
}
</style>
