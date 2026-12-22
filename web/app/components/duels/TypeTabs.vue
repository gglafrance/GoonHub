<script setup lang="ts">
import type { RankedType } from '~/types/duels';

// Videos, actors, studios, markers.
const model = defineModel<RankedType>({ required: true });
</script>

<template>
    <div class="flex flex-wrap gap-1.5" role="group" aria-label="Type">
        <button
            v-for="t in RANKED_TYPES"
            :key="t.value"
            type="button"
            class="flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs font-medium
                transition-colors"
            :class="
                model === t.value
                    ? 'border-lava/50 bg-lava/10 text-lava'
                    : 'border-border text-dim hover:text-white'
            "
            :aria-pressed="model === t.value"
            @click="model = t.value"
        >
            <Icon :name="t.icon" size="14" />
            {{ t.label }}
        </button>
    </div>
</template>
