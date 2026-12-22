<script setup lang="ts">
// A number of the duel settings, with its bounds.
const model = defineModel<number>({ required: true });
defineProps<{ label: string; help: string; bounds?: { min: number; max: number } }>();
</script>

<template>
    <label class="flex items-center gap-4">
        <span class="min-w-0 flex-1">
            <span class="block text-xs text-white">{{ label }}</span>
            <span class="text-dim block text-[11px]">
                {{ help }}
                <template v-if="bounds">{{ bounds.min }} to {{ bounds.max }}.</template>
            </span>
        </span>
        <input
            v-model.number="model"
            type="number"
            :min="bounds?.min"
            :max="bounds?.max"
            class="border-border bg-void/80 focus:border-lava/40 w-24 rounded-lg border px-3 py-1.5
                text-right text-xs text-white outline-none"
        />
    </label>
</template>
