<script setup lang="ts">
import type { PlaylistViewItem } from '~/utils/playlistView';

// Queue of the Player view: the items in play order (shuffled or not), the one playing
// highlighted and kept in view, the watched ones marked. Only the rows in view are rendered
// (fixed row height), so a queue of thousands of items stays light.
const props = defineProps<{
    name: string;
    /** Items in playlist order */
    items: PlaylistViewItem[];
    /** Play order: item indexes */
    order: number[];
    currentIndex: number;
    isShuffled: boolean;
    loop: boolean;
}>();

const emit = defineEmits<{
    select: [orderIndex: number];
    toggleShuffle: [];
    toggleLoop: [];
}>();

const ROW_HEIGHT = 64;
const { formatDuration, formatMarkerRange } = useFormatter();

const scroller = ref<HTMLElement | null>(null);
const scrollTop = ref(0);
const viewport = ref(480);

const rows = computed(() =>
    fixedRowWindow(scrollTop.value, viewport.value, props.order.length, ROW_HEIGHT),
);
const visible = computed(() => {
    const out: { orderIndex: number; entry: PlaylistViewItem }[] = [];
    for (let i = rows.value.start; i < rows.value.end; i++) {
        const entry = props.items[props.order[i]!];
        if (entry) out.push({ orderIndex: i, entry });
    }
    return out;
});

const remaining = computed(() =>
    remainingDuration(
        props.items.map((i) => i.item),
        props.order,
        props.currentIndex,
    ),
);

let frame = 0;
const onScroll = () => {
    if (frame) return;
    frame = requestAnimationFrame(() => {
        frame = 0;
        scrollTop.value = scroller.value?.scrollTop ?? 0;
    });
};

let resizeObserver: ResizeObserver | null = null;
onMounted(() => {
    const el = scroller.value;
    if (!el) return;
    viewport.value = el.clientHeight || viewport.value;
    resizeObserver = new ResizeObserver(() => {
        viewport.value = el.clientHeight || viewport.value;
    });
    resizeObserver.observe(el);
});
onBeforeUnmount(() => {
    resizeObserver?.disconnect();
    if (frame) cancelAnimationFrame(frame);
});

// Keep the item playing in view
watch(
    () => [props.currentIndex, props.order.length] as const,
    async () => {
        await nextTick();
        const el = scroller.value;
        if (!el) return;
        const next = scrollToRow(el.scrollTop, el.clientHeight, props.currentIndex, ROW_HEIGHT);
        if (next !== el.scrollTop) {
            el.scrollTop = next;
            scrollTop.value = next;
        }
    },
    { immediate: true },
);
</script>

<template>
    <div class="border-border bg-surface flex min-h-0 flex-col overflow-hidden rounded-xl border">
        <div class="border-border flex items-center justify-between gap-2 border-b px-3 py-2.5">
            <div class="min-w-0">
                <div class="truncate text-xs font-semibold text-white">{{ name }}</div>
                <div class="text-dim font-mono text-[10px]">
                    {{ order.length ? currentIndex + 1 : 0 }} / {{ order.length }}
                    <template v-if="remaining > 0">
                        &middot; {{ formatDuration(remaining) }} left
                    </template>
                </div>
            </div>
            <div class="flex shrink-0 items-center gap-0.5">
                <button
                    type="button"
                    class="rounded p-1.5 transition-colors"
                    :class="isShuffled ? 'text-lava bg-lava/10' : 'text-dim hover:text-white'"
                    :aria-pressed="isShuffled"
                    :title="isShuffled ? 'Shuffle on' : 'Shuffle off'"
                    aria-label="Shuffle"
                    @click="emit('toggleShuffle')"
                >
                    <Icon name="heroicons:arrows-right-left" size="16" />
                </button>
                <button
                    type="button"
                    class="rounded p-1.5 transition-colors"
                    :class="loop ? 'text-lava bg-lava/10' : 'text-dim hover:text-white'"
                    :aria-pressed="loop"
                    :title="loop ? 'Loop the playlist: on' : 'Loop the playlist: off'"
                    aria-label="Loop the playlist"
                    @click="emit('toggleLoop')"
                >
                    <Icon name="heroicons:arrow-path" size="16" />
                </button>
            </div>
        </div>

        <div
            ref="scroller"
            class="min-h-0 flex-1 overflow-y-auto overscroll-contain"
            role="list"
            aria-label="Queue"
            @scroll.passive="onScroll"
        >
            <div :style="{ height: `${rows.padTop}px` }" aria-hidden="true" />
            <button
                v-for="{ orderIndex, entry } in visible"
                :key="entry.item.key"
                type="button"
                role="listitem"
                :aria-current="orderIndex === currentIndex ? 'true' : undefined"
                class="flex w-full items-center gap-2.5 border-l-2 px-2.5 text-left
                    transition-colors"
                :class="
                    orderIndex === currentIndex
                        ? 'bg-lava/10 border-lava'
                        : 'hover:bg-elevated border-transparent'
                "
                :style="{ height: `${ROW_HEIGHT}px` }"
                @click="emit('select', orderIndex)"
            >
                <span
                    class="w-6 shrink-0 text-center font-mono text-[10px]"
                    :class="orderIndex === currentIndex ? 'text-lava font-semibold' : 'text-dim'"
                >
                    <Icon
                        v-if="orderIndex === currentIndex"
                        name="heroicons:play-solid"
                        size="11"
                    />
                    <template v-else>{{ orderIndex + 1 }}</template>
                </span>
                <div class="bg-void relative h-[54px] w-24 shrink-0 overflow-hidden rounded">
                    <img
                        v-if="entry.item.thumbnailUrl"
                        :src="entry.item.thumbnailUrl"
                        class="h-full w-full object-cover"
                        :class="entry.watched && orderIndex !== currentIndex ? 'opacity-60' : ''"
                        alt=""
                        loading="lazy"
                    />
                    <span
                        class="bg-void/90 absolute right-0.5 bottom-0.5 rounded px-1 font-mono
                            text-[9px] text-white"
                    >
                        <template v-if="entry.item.start != null">
                            {{ formatMarkerRange(entry.item.start, entry.item.end) }}
                        </template>
                        <template v-else>{{ formatDuration(entry.item.duration) }}</template>
                    </span>
                </div>
                <div class="min-w-0 flex-1">
                    <div
                        class="line-clamp-2 text-[11px] leading-snug font-medium"
                        :class="orderIndex === currentIndex ? 'text-white' : 'text-white/80'"
                        :title="entry.item.title"
                    >
                        {{ entry.item.title }}
                    </div>
                    <div class="text-dim mt-0.5 flex items-center gap-1 truncate text-[10px]">
                        <Icon
                            v-if="entry.watched"
                            name="heroicons:check-circle"
                            size="11"
                            class="shrink-0 text-emerald-400"
                            title="Watched"
                        />
                        <span class="truncate">
                            {{ entry.item.subtitle || entry.scene?.studio || '' }}
                        </span>
                    </div>
                </div>
            </button>
            <div :style="{ height: `${rows.padBottom}px` }" aria-hidden="true" />
        </div>
    </div>
</template>
