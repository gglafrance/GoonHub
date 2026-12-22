<script setup lang="ts">
import type { TierListItem } from '~/types/tierLists';

// The figures of an item, only the ones it has: the reader's stars and like, the views of a
// video, the videos of an actor or studio. A marker has those of its video, without its stars.
const props = defineProps<{ item: TierListItem; views: boolean }>();
const isMarker = computed(() => props.item.type === 'marker');
const any = computed(() => {
    const i = props.item;
    return !!(i.scene_count || (!isMarker.value && (i.stars || i.liked)) || i.views);
});
</script>

<template>
    <p
        v-if="any"
        class="text-dim flex flex-wrap items-center gap-x-2 text-[11px] whitespace-nowrap
            tabular-nums"
    >
        <span
            v-if="item.stars && !isMarker"
            class="text-lava inline-flex items-center gap-0.5"
            title="Your rating"
        >
            <Icon name="heroicons:star-solid" size="11" /> {{ item.stars }}
        </span>
        <Icon
            v-if="item.liked && !isMarker"
            name="heroicons:heart-solid"
            size="12"
            class="text-lava"
            title="Liked"
        />
        <span v-if="item.scene_count">{{ rankedCount(item.scene_count, 'scene') }}</span>
        <span v-if="views && item.views" class="inline-flex items-center gap-0.5" title="Views">
            <Icon name="heroicons:eye" size="12" /> {{ item.views }}
        </span>
    </p>
</template>
