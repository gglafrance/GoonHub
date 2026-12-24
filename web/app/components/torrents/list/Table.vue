<script setup lang="ts">
// Dense table of the torrents (cards below md). Only the rows in view are rendered: the list
// holds thousands of torrents. Click a checkbox to select, shift-click for a range.
import type { TorrentListItem } from '~/types/torrents';

const props = defineProps<{ torrents: TorrentListItem[] }>();
const selected = defineModel<Set<number>>('selected', { required: true });

const { isMobile } = useMobileNav();
const perms = useMyPermissions();
const showSize = computed(() => perms.has('files:view_size'));
const rowHeight = computed(() => (isMobile.value ? 84 : 44));

const scroller = ref<HTMLElement | null>(null);
const { start, end, offsetTop, totalHeight } = useVirtualRows(
    scroller,
    () => props.torrents.length,
    rowHeight,
);
const visible = computed(() => props.torrents.slice(start.value, end.value));

let anchor: number | null = null;
function onSelect(id: number, shift: boolean) {
    selected.value = selectRange(
        selected.value,
        props.torrents.map((t) => t.id),
        anchor,
        id,
        shift,
    );
    anchor = id;
}

const allSelected = computed(
    () => props.torrents.length > 0 && props.torrents.every((t) => selected.value.has(t.id)),
);
function toggleAll() {
    selected.value = allSelected.value ? new Set() : new Set(props.torrents.map((t) => t.id));
}
</script>

<template>
    <div class="glass-panel overflow-hidden">
        <div
            v-if="!isMobile"
            class="torrent-grid text-dim border-border border-b px-3 py-2 text-[10px] tracking-wider
                uppercase"
            :class="{ 'with-size': showSize }"
        >
            <input
                type="checkbox"
                class="accent-lava h-3.5 w-3.5"
                :checked="allSelected"
                aria-label="Select every shown torrent"
                @change="toggleAll"
            />
            <span>Name</span>
            <span v-if="showSize" class="text-right">Size</span>
            <span>Progress</span>
            <span>State</span>
            <span class="text-right">Down / Up</span>
            <span class="text-right">ETA</span>
            <span class="text-right">Ratio</span>
            <span class="text-right">Seeds / Peers</span>
        </div>
        <div
            ref="scroller"
            class="overflow-auto"
            :style="{
                height: `calc(100vh - var(--app-header-h, 0px) - var(--app-bottom-nav-h, 0px) - 15rem)`,
                minHeight: '20rem',
            }"
        >
            <div :style="{ height: `${totalHeight}px`, position: 'relative' }">
                <div :style="{ transform: `translateY(${offsetTop}px)` }">
                    <TorrentsListRow
                        v-for="t in visible"
                        :key="t.torrent_id"
                        :torrent="t"
                        :selected="selected.has(t.id)"
                        :mobile="isMobile"
                        :show-size="showSize"
                        :height="rowHeight"
                        @select="onSelect"
                    />
                </div>
            </div>
            <p v-if="torrents.length === 0" class="text-dim py-10 text-center text-xs">
                No torrent matches the filters
            </p>
        </div>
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
