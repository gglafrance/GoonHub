<script setup lang="ts">
import type { FeedItem } from '~/types/feed';

// A video, marker or playlist of a feed entry: its thumbnail (16:9), linked to its page, with
// the rating, O count or marker label over it.
const props = defineProps<{ item: FeedItem }>();

const src = computed(() => feedItemThumb(props.item));
const link = computed(() => feedItemLink(props.item) ?? '');
const title = computed(() => feedItemTitle(props.item));
const failed = ref(false);
watch(src, () => (failed.value = false));
</script>

<template>
    <NuxtLink
        :to="link"
        :title="title"
        class="group border-border bg-void relative block aspect-video overflow-hidden rounded-lg
            border"
    >
        <img
            v-if="src && !failed"
            :src="src"
            :alt="title"
            loading="lazy"
            class="h-full w-full object-cover transition-transform duration-300
                group-hover:scale-105"
            @error="failed = true"
        />
        <div v-else class="text-dim flex h-full w-full items-center justify-center">
            <Icon name="heroicons:film" size="18" />
        </div>
        <div
            class="pointer-events-none absolute inset-x-0 bottom-0 bg-linear-to-t from-black/80
                to-transparent px-1.5 pt-4 pb-1"
        >
            <p class="truncate text-[10px] text-white/90">{{ title }}</p>
        </div>
        <span
            v-if="item.rating !== undefined"
            class="absolute top-1 right-1 flex items-center gap-0.5 rounded-full bg-black/70 px-1.5
                py-0.5 font-mono text-[10px] text-amber-300"
        >
            <Icon name="heroicons:star-solid" size="10" />
            {{ feedRatingText(item.rating) }}
        </span>
        <span
            v-else-if="item.count && item.count > 1"
            class="text-lava absolute top-1 right-1 rounded-full bg-black/70 px-1.5 py-0.5 font-mono
                text-[10px]"
        >
            x{{ item.count }}
        </span>
        <span
            v-if="item.marker"
            class="absolute top-1 left-1 h-2 w-2 rounded-full ring-1 ring-black/60"
            :style="{ backgroundColor: item.marker.color || 'var(--color-lava)' }"
        />
    </NuxtLink>
</template>
