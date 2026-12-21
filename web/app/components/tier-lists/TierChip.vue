<script setup lang="ts">
import type { Tier } from '~/types/tierLists';

// The name of a tier on its color; without tier, "Not placed".
defineProps<{ tier?: Pick<Tier, 'name' | 'color'> }>();
</script>

<template>
    <span
        v-if="tier"
        class="inline-block max-w-24 min-w-6 shrink-0 truncate rounded px-1.5 py-0.5 text-center
            text-[11px] font-bold"
        :style="{ backgroundColor: tier.color, color: tierTextColor(tier.color) }"
    >
        {{ tier.name }}
    </span>
    <span v-else class="text-dim shrink-0 text-[11px]">Not placed</span>
</template>
