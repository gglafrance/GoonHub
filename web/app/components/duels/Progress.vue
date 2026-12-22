<script setup lang="ts">
import type { DuelProgress } from '~/types/duels';

// How settled the ranking of a pool is.
defineProps<{ progress: DuelProgress }>();
</script>

<template>
    <div class="min-w-0">
        <div
            class="bg-border h-1.5 overflow-hidden rounded-full"
            role="progressbar"
            :aria-valuenow="progress.percent"
            aria-valuemin="0"
            aria-valuemax="100"
            aria-label="Ranking settled"
        >
            <div
                class="bg-lava h-full rounded-full transition-[width] duration-500"
                :style="{ width: `${Math.min(100, progress.percent)}%` }"
            />
        </div>
        <div class="text-dim mt-1 flex justify-between gap-3 text-[11px]">
            <span class="truncate">{{ duelProgressText(progress) }}</span>
            <span class="shrink-0 font-mono">{{ progress.settled }}/{{ progress.items }}</span>
        </div>
    </div>
</template>
