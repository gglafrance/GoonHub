<script setup lang="ts">
import type { PlaylistViewItem } from '~/utils/playlistView';

// Gallery view of the playlist page: big cards with their number. Scenes are the usual scene
// cards (card template, preview and scrubber on hover, file info only with the permissions),
// markers play their animated clip on hover. A card opens the watch page in the playlist.
// Rendered by steps (useIncrementalList) for big playlists.
const props = defineProps<{
    uuid: string;
    items: PlaylistViewItem[];
}>();

const count = computed(() => props.items.length);
const { limit, hasMore, more } = useIncrementalList(count, 36);
const shown = computed(() => props.items.slice(0, limit.value));
const isMarkers = computed(() => props.items[0]?.marker != null);

const linkQuery = (entry: PlaylistViewItem) =>
    playlistItemQuery(props.uuid, entry.item, entry.index);
</script>

<template>
    <div>
        <div
            v-if="items.length"
            class="grid grid-cols-1 gap-x-4 gap-y-6 min-[1800px]:grid-cols-4 sm:grid-cols-2
                xl:grid-cols-3"
        >
            <template v-for="entry in shown" :key="entry.item.key">
                <PlaylistGalleryMarkerCard
                    v-if="entry.marker"
                    :entry="entry.marker"
                    :position="entry.index + 1"
                    :watched="entry.watched"
                    :to="{ path: `/watch/${entry.item.sceneId}`, query: linkQuery(entry) }"
                />
                <div v-else-if="entry.scene" class="relative">
                    <SceneCard
                        :scene="entry.scene"
                        :completed="entry.watched"
                        :link-query="linkQuery(entry)"
                        fluid
                    />
                    <span
                        class="bg-lava pointer-events-none absolute -top-2 -left-2 z-40 flex h-6
                            min-w-6 items-center justify-center rounded-full px-1.5 font-mono
                            text-[10px] font-bold text-white shadow-lg shadow-black/40"
                        :aria-label="`Item ${entry.index + 1}`"
                    >
                        {{ entry.index + 1 }}
                    </span>
                </div>
            </template>
        </div>
        <SceneListInfiniteLoader
            v-if="items.length > 36"
            :has-more="hasMore"
            :loading="false"
            :total="items.length"
            :noun="isMarkers ? 'marker' : 'video'"
            @load-more="more"
        />
    </div>
</template>
