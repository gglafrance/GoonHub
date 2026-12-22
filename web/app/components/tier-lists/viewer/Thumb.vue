<script setup lang="ts">
// A row of the side panel of the viewer: a small picture, a name and a line under it.
defineProps<{
    image: string | null;
    name: string;
    detail?: string;
    active?: boolean;
    contain?: boolean;
}>();
</script>

<template>
    <button
        type="button"
        class="flex w-full items-center gap-2.5 rounded-lg p-1 text-left transition-colors"
        :class="active ? 'bg-lava/15' : 'hover:bg-white/5'"
        :aria-current="active || undefined"
    >
        <span class="bg-void relative h-12 w-20 shrink-0 overflow-hidden rounded">
            <img
                v-if="image"
                :src="image"
                alt=""
                loading="lazy"
                class="absolute inset-0 h-full w-full"
                :class="contain ? 'object-contain' : 'object-cover'"
            />
        </span>
        <span class="min-w-0 flex-1">
            <span
                class="line-clamp-2 text-xs leading-snug"
                :class="active ? 'text-lava font-medium' : 'text-white/85'"
            >
                {{ name }}
            </span>
            <span class="text-dim flex items-center gap-1.5 text-[11px] tabular-nums">
                <slot /> {{ detail }}
            </span>
        </span>
    </button>
</template>
