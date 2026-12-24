<script setup lang="ts">
// A number picked on a slider, with its value beside it.
const model = defineModel<number>({ required: true });
defineProps<{
    label: string;
    hint?: string;
    min: number;
    max: number;
    step?: number;
    unit?: string;
    disabled?: boolean;
}>();
const id = useId();
</script>

<template>
    <SettingsRow :label="label" :hint="hint" :for="id" :disabled="disabled">
        <template #hint><slot name="hint" /></template>
        <input
            :id="id"
            v-model.number="model"
            type="range"
            :min="min"
            :max="max"
            :step="step ?? 1"
            class="accent-lava h-1.5 w-40 cursor-pointer sm:w-52"
        />
        <output :for="id" class="w-12 text-right text-sm text-white tabular-nums">
            {{ model }}{{ unit }}
        </output>
    </SettingsRow>
</template>
