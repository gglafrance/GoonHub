<script setup lang="ts">
import type { SwipeMatch } from '~/types/swipe';

// A match: opens the video; the box chooses it for "Watch together" and the lists.
defineProps<{ match: SwipeMatch; selected: boolean }>();
defineEmits<{ toggle: [] }>();

const { formatDuration } = useFormatter();
</script>

<template>
    <li class="flex items-center gap-3">
        <input
            type="checkbox"
            class="accent-lava h-4 w-4 shrink-0"
            :checked="selected"
            :aria-label="`Choose ${match.scene.title}`"
            @change="$emit('toggle')"
        />
        <NuxtLink
            :to="`/watch/${match.scene.id}`"
            class="group flex min-w-0 flex-1 items-center gap-3"
        >
            <div class="relative aspect-video w-24 shrink-0 overflow-hidden rounded-md bg-black">
                <img
                    v-if="match.scene.thumbnail_url"
                    :src="match.scene.thumbnail_url"
                    alt=""
                    loading="lazy"
                    class="h-full w-full object-cover"
                />
                <span
                    class="absolute right-1 bottom-1 rounded bg-black/75 px-1 font-mono text-[9px]
                        text-white"
                >
                    {{ formatDuration(match.scene.duration) }}
                </span>
            </div>
            <div class="min-w-0 flex-1">
                <div
                    class="group-hover:text-lava line-clamp-2 text-xs font-medium text-white
                        transition-colors"
                >
                    {{ match.scene.title }}
                </div>
                <div class="text-dim truncate text-[11px]">
                    {{ match.scene.actors.slice(0, 3).join(', ') || match.scene.studio }}
                </div>
                <span
                    v-if="match.super"
                    class="text-lava mt-0.5 inline-flex items-center gap-1 text-[10px]
                        font-semibold"
                >
                    <Icon name="heroicons:star-solid" size="10" />
                    Super liked
                </span>
            </div>
        </NuxtLink>
    </li>
</template>
