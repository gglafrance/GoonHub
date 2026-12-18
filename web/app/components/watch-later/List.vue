<script setup lang="ts">
import type { WatchLaterItem } from '~/types/watchLater';

// Rows of the Watch later queue (docs/WATCH_LATER.md): play from a row, drag and drop to
// reorder (move buttons for keyboards and touch screens), remove.
const props = defineProps<{
    items: WatchLaterItem[];
}>();

const emit = defineEmits<{
    play: [index: number];
    move: [from: number, to: number];
    remove: [item: WatchLaterItem];
}>();

const { formatDuration, formatMarkerRange } = useFormatter();
const { dragIndex, overIndex, handlers } = useDragReorder((from, to) => emit('move', from, to));

const thumbnailOf = (item: WatchLaterItem): string | null => {
    if (item.marker?.has_thumbnail) {
        return markerThumbnailUrl(item.marker.id, item.marker.thumbnail_version);
    }
    return item.scene.thumbnail_path ? `/thumbnails/${item.scene.id}` : null;
};

const lengthOf = (item: WatchLaterItem): string => {
    if (item.marker) return formatMarkerRange(item.marker.timestamp, item.marker.end_timestamp);
    return formatDuration(item.scene.duration ?? 0);
};

const last = computed(() => props.items.length - 1);
</script>

<template>
    <div class="space-y-1">
        <div
            v-for="(item, index) in items"
            :key="item.id"
            v-bind="handlers(index)"
            class="border-border bg-surface hover:bg-elevated group flex cursor-pointer items-center
                gap-3 rounded-lg border p-2 transition-all"
            :class="[
                dragIndex === index ? 'opacity-40' : '',
                overIndex === index && dragIndex !== index ? 'border-lava/50' : '',
                item.watched_at ? 'opacity-60' : '',
            ]"
            @click="emit('play', index)"
        >
            <!-- Drag handle and position -->
            <div class="flex w-6 shrink-0 flex-col items-center justify-center">
                <Icon
                    name="heroicons:bars-2"
                    size="14"
                    class="text-dim hidden cursor-grab group-hover:block"
                />
                <span class="text-dim font-mono text-[11px] group-hover:hidden">{{
                    index + 1
                }}</span>
            </div>

            <!-- Thumbnail -->
            <div class="bg-void relative h-12 w-20 shrink-0 overflow-hidden rounded">
                <img
                    v-if="thumbnailOf(item)"
                    :src="thumbnailOf(item)!"
                    class="h-full w-full object-cover"
                    :alt="item.marker?.label || item.scene.title"
                    loading="lazy"
                    draggable="false"
                />
                <div v-else class="flex h-full w-full items-center justify-center">
                    <Icon
                        :name="item.marker ? 'heroicons:bookmark' : 'heroicons:film'"
                        size="16"
                        class="text-dim"
                    />
                </div>
                <div
                    class="bg-void/90 absolute right-0.5 bottom-0.5 rounded px-1 py-px font-mono
                        text-[8px] text-white"
                >
                    {{ lengthOf(item) }}
                </div>
            </div>

            <!-- Title -->
            <div class="min-w-0 flex-1">
                <div class="flex items-center gap-1.5">
                    <template v-if="item.marker">
                        <span
                            class="h-2 w-2 shrink-0 rounded-full"
                            :style="{ backgroundColor: item.marker.color || '#FFFFFF' }"
                        />
                        <span class="truncate text-xs font-medium text-white/90">
                            {{ item.marker.label || 'Marker' }}
                        </span>
                    </template>
                    <span
                        v-else
                        class="truncate text-xs font-medium text-white/90"
                        :title="item.scene.title"
                    >
                        {{ item.scene.title }}
                    </span>
                    <span
                        v-if="item.watched_at"
                        class="bg-emerald/10 text-emerald shrink-0 rounded px-1 py-px text-[9px]
                            font-semibold"
                    >
                        Watched
                    </span>
                </div>
                <div class="text-dim mt-0.5 truncate text-[10px]">
                    <template v-if="item.marker">{{ item.scene.title }} &middot; </template>
                    Added <NuxtTime :datetime="item.added_at" relative />
                </div>
            </div>

            <!-- Move and remove -->
            <div
                class="flex shrink-0 items-center gap-0.5 transition-opacity sm:opacity-0
                    sm:group-hover:opacity-100 sm:focus-within:opacity-100"
                @click.stop
            >
                <button
                    :disabled="index === 0"
                    class="text-dim rounded p-1 transition-colors hover:text-white
                        disabled:opacity-30"
                    title="Move to top"
                    aria-label="Move to top"
                    @click="emit('move', index, 0)"
                >
                    <Icon name="heroicons:chevron-double-up" size="14" />
                </button>
                <button
                    :disabled="index === 0"
                    class="text-dim hidden rounded p-1 transition-colors hover:text-white
                        disabled:opacity-30 sm:block"
                    title="Move up"
                    aria-label="Move up"
                    @click="emit('move', index, index - 1)"
                >
                    <Icon name="heroicons:chevron-up" size="14" />
                </button>
                <button
                    :disabled="index === last"
                    class="text-dim hidden rounded p-1 transition-colors hover:text-white
                        disabled:opacity-30 sm:block"
                    title="Move down"
                    aria-label="Move down"
                    @click="emit('move', index, index + 1)"
                >
                    <Icon name="heroicons:chevron-down" size="14" />
                </button>
                <button
                    :disabled="index === last"
                    class="text-dim rounded p-1 transition-colors hover:text-white
                        disabled:opacity-30"
                    title="Move to bottom"
                    aria-label="Move to bottom"
                    @click="emit('move', index, last)"
                >
                    <Icon name="heroicons:chevron-double-down" size="14" />
                </button>
                <button
                    class="text-dim hover:text-lava rounded p-1 transition-colors"
                    title="Remove from Watch later"
                    aria-label="Remove from Watch later"
                    @click="emit('remove', item)"
                >
                    <Icon name="heroicons:x-mark" size="14" />
                </button>
            </div>
        </div>
    </div>
</template>
