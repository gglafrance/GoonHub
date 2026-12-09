<script setup lang="ts">
import type { IntegrityMode } from '~/types/integrity';

// Quick / Full switch of the integrity checks (docs/INTEGRITY_CHECK.md)
const mode = defineModel<IntegrityMode>({ required: true });
</script>

<template>
    <div
        class="inline-flex items-center rounded-lg border border-white/10 bg-white/5 p-0.5"
        role="radiogroup"
        aria-label="Integrity check mode"
    >
        <button
            v-for="m in INTEGRITY_MODES"
            :key="m.value"
            type="button"
            role="radio"
            :aria-checked="mode === m.value"
            :title="m.hint"
            :class="[
                'rounded-md px-2.5 py-1 text-[11px] font-medium transition-colors',
                mode === m.value ? 'bg-lava/15 text-lava' : 'text-dim hover:text-white',
            ]"
            @click="mode = m.value"
        >
            {{ m.label }}
        </button>
    </div>
</template>
