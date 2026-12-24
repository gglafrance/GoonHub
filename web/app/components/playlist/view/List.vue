<script setup lang="ts">
import type { PlaylistViewItem } from '~/utils/playlistView';

// List view of the playlist page (YouTube playlist page style): one rich row per item. The
// owner (and the collaborators) of a scene or marker playlist reorders by dragging a row (useDragReorder) or with the
// move buttons, and removes items. Rendered by steps for big playlists.
const props = defineProps<{
    uuid: string;
    items: PlaylistViewItem[];
    editable: boolean;
    /** Show who added each item (collaborative playlists) */
    showAddedBy?: boolean;
}>();

const emit = defineEmits<{
    play: [index: number];
    reorder: [ids: number[]];
    remove: [id: number];
}>();

const count = computed(() => props.items.length);
const { limit, hasMore, more } = useIncrementalList(count, 60);
const shown = computed(() => props.items.slice(0, limit.value));
const isMarkers = computed(() => props.items[0]?.marker != null);

const ids = () => props.items.map((i) => i.id);
const moveTo = (from: number, to: number) => {
    if (from === to) return;
    emit('reorder', moveId(ids(), from, to));
};
const { dragIndex, overIndex, handlers } = useDragReorder(moveTo);

const onMove = (index: number, where: 'top' | 'up' | 'down' | 'bottom') => {
    const last = props.items.length - 1;
    const target =
        where === 'top' ? 0 : where === 'bottom' ? last : where === 'up' ? index - 1 : index + 1;
    if (target >= 0 && target <= last) moveTo(index, target);
};

const link = (entry: PlaylistViewItem) => ({
    path: `/watch/${entry.item.sceneId}`,
    query: playlistItemQuery(props.uuid, entry.item, entry.index),
});
</script>

<template>
    <div>
        <ol class="space-y-2">
            <li
                v-for="entry in shown"
                :key="entry.item.key"
                v-bind="editable ? handlers(entry.index) : {}"
            >
                <PlaylistListRow
                    :entry="entry"
                    :to="link(entry)"
                    :editable="editable"
                    :show-added-by="showAddedBy"
                    :is-first="entry.index === 0"
                    :is-last="entry.index === items.length - 1"
                    :drop-target="overIndex === entry.index && dragIndex !== entry.index"
                    :dragging="dragIndex === entry.index"
                    @play="emit('play', entry.index)"
                    @move="(where) => onMove(entry.index, where)"
                    @remove="emit('remove', entry.id)"
                />
            </li>
        </ol>
        <SceneListInfiniteLoader
            v-if="items.length > 60"
            :has-more="hasMore"
            :loading="false"
            :total="items.length"
            :noun="isMarkers ? 'marker' : 'video'"
            @load-more="more"
        />
    </div>
</template>
