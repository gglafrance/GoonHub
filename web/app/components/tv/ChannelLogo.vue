<script setup lang="ts">
import type { TvChannel } from '~/types/tv';

// Mark of a TV channel: its logo, else its icon in its colour (the accent of the theme without
// one).
const props = withDefaults(defineProps<{ channel: TvChannel; size?: number }>(), { size: 36 });

const url = computed(() => channelLogoUrl(props.channel));
const failed = ref(false);
watch(url, () => (failed.value = false));
</script>

<template>
    <span
        class="flex shrink-0 items-center justify-center overflow-hidden rounded-lg bg-white/5"
        :class="{ 'text-lava': !channel.color }"
        :style="{
            width: `${size}px`,
            height: `${size}px`,
            color: channel.color || undefined,
        }"
    >
        <img
            v-if="url && !failed"
            :src="url"
            alt=""
            class="h-full w-full object-contain"
            @error="failed = true"
        />
        <Icon v-else :name="channel.icon || 'heroicons:tv'" :size="String(size * 0.55)" />
    </span>
</template>
