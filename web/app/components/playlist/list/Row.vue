<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router';
import type { PlaylistViewItem } from '~/utils/playlistView';

// One row of the List view: position, thumbnail, title and details, and its actions. The owner
// of a playlist with items (not a smart one) moves rows by dragging the handle (or with the
// move buttons, for keyboards and touch screens) and removes them.
const props = defineProps<{
    entry: PlaylistViewItem;
    to: RouteLocationRaw;
    editable: boolean;
    /** Show who added the item (collaborative playlists) */
    showAddedBy?: boolean;
    isFirst: boolean;
    isLast: boolean;
    dropTarget: boolean;
    dragging: boolean;
}>();

const emit = defineEmits<{
    play: [];
    move: [to: 'top' | 'up' | 'down' | 'bottom'];
    remove: [];
}>();

const { formatDuration, formatMarkerRange } = useFormatter();

const details = computed(() => {
    const scene = props.entry.scene;
    if (!scene) return '';
    return [scene.studio, (scene.actors ?? []).join(', ')].filter(Boolean).join(' - ');
});

const iconButton = `text-dim rounded-md p-1.5 transition-colors hover:bg-white/5 hover:text-white
    disabled:pointer-events-none disabled:opacity-30`;
</script>

<template>
    <div
        class="group border-border bg-surface/60 hover:bg-elevated flex items-center gap-2
            rounded-xl border p-2 transition-colors sm:gap-3"
        :class="[
            dropTarget ? 'border-lava/60 ring-lava/30 ring-1' : '',
            dragging ? 'opacity-50' : '',
        ]"
    >
        <!-- Drag handle (owner) -->
        <div
            v-if="editable"
            class="text-dim hidden shrink-0 cursor-grab items-center self-stretch px-0.5
                active:cursor-grabbing sm:flex"
            title="Drag to reorder"
            aria-hidden="true"
        >
            <Icon name="heroicons:bars-3" size="16" />
        </div>

        <span class="text-dim w-7 shrink-0 text-center font-mono text-xs">
            {{ entry.index + 1 }}
        </span>

        <NuxtLink
            :to="to"
            class="bg-void relative aspect-video w-32 shrink-0 overflow-hidden rounded-lg sm:w-44
                lg:w-52"
            draggable="false"
        >
            <img
                v-if="entry.item.thumbnailUrl"
                :src="entry.item.thumbnailUrl"
                :alt="entry.item.title"
                class="h-full w-full object-cover transition-transform duration-300
                    group-hover:scale-[1.03] motion-reduce:transition-none
                    motion-reduce:group-hover:scale-100"
                :class="entry.watched ? 'opacity-70' : ''"
                loading="lazy"
                draggable="false"
            />
            <div v-else class="flex h-full w-full items-center justify-center">
                <Icon
                    :name="entry.marker ? 'heroicons:bookmark' : 'heroicons:play'"
                    size="20"
                    class="text-dim"
                />
            </div>
            <span
                class="bg-void/90 absolute right-1 bottom-1 rounded px-1 py-px font-mono text-[10px]
                    text-white"
            >
                <template v-if="entry.item.start != null">
                    {{ formatMarkerRange(entry.item.start, entry.item.end) }}
                </template>
                <template v-else>{{ formatDuration(entry.item.duration) }}</template>
            </span>
            <span
                v-if="entry.watched"
                class="bg-void/85 absolute top-1 left-1 flex items-center rounded px-1 py-px
                    text-emerald-400"
                title="Watched"
            >
                <Icon name="heroicons:check" size="11" />
            </span>
        </NuxtLink>

        <div class="min-w-0 flex-1">
            <NuxtLink
                :to="to"
                class="line-clamp-2 text-xs leading-snug font-medium text-white/90 transition-colors
                    hover:text-white sm:text-sm"
                :title="entry.item.title"
                draggable="false"
            >
                <span
                    v-if="entry.marker"
                    class="mr-1 inline-block h-2 w-2 rounded-full align-middle"
                    :style="{ backgroundColor: entry.marker.marker.color || 'currentColor' }"
                />
                {{ entry.item.title }}
            </NuxtLink>
            <p v-if="entry.item.subtitle || details" class="text-dim mt-0.5 truncate text-[11px]">
                {{ entry.item.subtitle || details }}
            </p>
            <p
                class="text-dim/80 mt-0.5 flex items-center gap-1.5 font-mono text-[10px]"
                :class="showAddedBy && entry.addedBy ? '' : 'hidden sm:flex'"
            >
                <span class="hidden sm:inline">
                    Added <UiFormattedDate :datetime="entry.addedAt" />
                </span>
                <template v-if="showAddedBy && entry.addedBy">
                    <span class="hidden sm:inline">by</span>
                    <PlaylistCollabAddedBy :user="entry.addedBy" label />
                </template>
            </p>
        </div>

        <!-- Actions: on hover with a pointer, always on touch screens -->
        <div
            class="flex shrink-0 items-center gap-0.5 transition-opacity
                group-focus-within:opacity-100 group-hover:opacity-100
                [@media(hover:hover)]:opacity-0"
        >
            <button
                type="button"
                :class="iconButton"
                title="Play here"
                aria-label="Play here"
                @click="emit('play')"
            >
                <Icon name="heroicons:play" size="15" />
            </button>
            <WatchLaterToggle
                v-if="entry.scene"
                :scene-id="entry.scene.id"
                variant="row"
                class="hidden sm:flex"
            />
            <WatchLaterToggle
                v-else-if="entry.marker"
                :marker-id="entry.marker.marker.id"
                variant="row"
                class="hidden sm:flex"
            />
            <!-- Add to a mosaic (docs/MOSAIC.md) -->
            <MosaicAddMenu
                v-if="entry.scene || entry.marker"
                variant="row"
                :sources="
                    entry.scene
                        ? sceneSources([entry.scene.id])
                        : markerSources([entry.marker!.marker.id])
                "
            />
            <template v-if="editable">
                <button
                    type="button"
                    :class="[iconButton, 'hidden md:block']"
                    :disabled="isFirst"
                    title="Move to top"
                    aria-label="Move to top"
                    @click="emit('move', 'top')"
                >
                    <Icon name="heroicons:chevron-double-up" size="15" />
                </button>
                <button
                    type="button"
                    :class="iconButton"
                    :disabled="isFirst"
                    title="Move up"
                    aria-label="Move up"
                    @click="emit('move', 'up')"
                >
                    <Icon name="heroicons:chevron-up" size="15" />
                </button>
                <button
                    type="button"
                    :class="iconButton"
                    :disabled="isLast"
                    title="Move down"
                    aria-label="Move down"
                    @click="emit('move', 'down')"
                >
                    <Icon name="heroicons:chevron-down" size="15" />
                </button>
                <button
                    type="button"
                    :class="[iconButton, 'hidden md:block']"
                    :disabled="isLast"
                    title="Move to bottom"
                    aria-label="Move to bottom"
                    @click="emit('move', 'bottom')"
                >
                    <Icon name="heroicons:chevron-double-down" size="15" />
                </button>
                <button
                    type="button"
                    :class="[iconButton, 'hover:text-lava']"
                    title="Remove from the playlist"
                    aria-label="Remove from the playlist"
                    @click="emit('remove')"
                >
                    <Icon name="heroicons:x-mark" size="15" />
                </button>
            </template>
        </div>
    </div>
</template>
