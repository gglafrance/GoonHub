<script setup lang="ts">
import type { Tracklist } from '~/types/tracklist';

// The parts of a compilation. A very long one has hundreds of them: the excerpts of a same video
// in a row are one line, the lines come by pages, and they can be searched
const PAGE = 50;
const SEARCH_FROM = 15;

const props = defineProps<{ list: Tracklist; canHide: boolean }>();
const emit = defineEmits<{ seek: [time: number]; hide: [segmentIds: number[]] }>();
const getPlayerTime = inject<() => number>('getPlayerTime', () => 0);

const rows = computed(() => tracklistRows(props.list));
const blocks = computed(() => tracklistBlocks(rows.value));
const search = ref('');
const found = computed(() => filterTracklistBlocks(blocks.value, search.value));
const limit = ref(PAGE);
const shown = computed(() => found.value.slice(0, limit.value));
watch([search, () => props.list.scene_id], () => {
    limit.value = PAGE;
});

// The part being played
const active = ref(-1);
const activeRow = computed(() => rows.value[active.value] ?? null);
const { start, stop } = usePollingTimer(() => {
    active.value = activeTracklistRow(rows.value, getPlayerTime());
}, 500);
onMounted(start);
onActivated(start);
onDeactivated(stop);

const root = ref<HTMLElement | null>(null);
const showActive = async () => {
    const row = activeRow.value;
    const index = row ? blocks.value.findIndex((block) => block.rows.includes(row)) : -1;
    if (index < 0) return;
    search.value = '';
    await nextTick(); // the search resets the limit
    limit.value = Math.max(limit.value, Math.ceil((index + 1) / PAGE) * PAGE);
    await nextTick();
    root.value?.children[index]?.scrollIntoView({ behavior: 'smooth', block: 'center' });
};
</script>

<template>
    <div class="space-y-2">
        <div v-if="blocks.length > SEARCH_FROM" class="flex flex-wrap items-center gap-2">
            <input
                v-model="search"
                type="search"
                placeholder="Find a video in this tracklist"
                aria-label="Find a video in this tracklist"
                class="border-border bg-void/80 focus:border-lava/40 focus:ring-lava/20 min-w-0
                    flex-1 rounded-lg border px-3 py-1.5 text-xs text-white transition-all
                    focus:ring-1 focus:outline-none"
            />
            <button
                class="border-border text-dim hover:border-border-hover rounded-lg border px-2
                    py-1.5 transition-colors hover:text-white disabled:opacity-50"
                :disabled="!activeRow"
                @click="showActive"
            >
                Show the part playing
            </button>
        </div>
        <ol ref="root" class="space-y-1.5">
            <li v-for="block in shown" :key="tracklistRowKey(block.rows[0]!)">
                <WatchTracklistRun
                    v-if="block.rows.length > 1"
                    :block="block"
                    :active-row="activeRow"
                    :can-hide="canHide"
                    @seek="emit('seek', $event)"
                    @hide="emit('hide', $event)"
                />
                <WatchTracklistRow
                    v-else
                    :row="block.rows[0]!"
                    :active="block.rows[0] === activeRow"
                    :can-hide="canHide"
                    @seek="emit('seek', $event)"
                    @hide="emit('hide', $event)"
                />
            </li>
        </ol>
        <p v-if="!found.length" class="text-dim py-2 text-center">No video with this title</p>
        <button
            v-if="found.length > shown.length"
            class="border-border text-dim hover:border-border-hover w-full rounded-lg border py-1.5
                transition-colors hover:text-white"
            @click="limit += PAGE"
        >
            Show more ({{ (found.length - shown.length).toLocaleString() }} left)
        </button>
    </div>
</template>
