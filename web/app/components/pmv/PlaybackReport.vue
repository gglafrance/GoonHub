<script setup lang="ts">
import type { PmvPlayer } from '~/composables/usePmvPlayer';

// How the last playback went: nothing is hidden when cuts came late (docs/PMV.md).
const props = defineProps<{ player: PmvPlayer }>();
const { stats } = props.player;

const total = computed(() => stats.value.shown + stats.value.missed);
const trouble = computed(() => stats.value.late + stats.value.missed);
const average = computed(() =>
    stats.value.late ? Math.round(stats.value.lateMs / stats.value.late) : 0,
);
</script>

<template>
    <div v-if="total" class="flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px]">
        <span :class="trouble ? 'text-lava' : 'text-emerald'" class="font-medium">
            <template v-if="!trouble">Every cut on the beat ({{ total }})</template>
            <template v-else>
                {{ stats.late }} late, {{ stats.missed }} missed of {{ total }} cuts
            </template>
        </span>
        <span v-if="stats.late" class="text-dim font-mono">
            {{ average }} ms on average, {{ Math.round(stats.worstMs) }} ms at worst
        </span>
    </div>
</template>
