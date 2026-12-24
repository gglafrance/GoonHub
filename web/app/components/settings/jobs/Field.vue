<script setup lang="ts">
// A small number with its label above, for the rows that hold several (retries, schedule).
const model = defineModel<number>({ required: true });
const props = defineProps<{
    label: string;
    /** Name of the row, for the message of the save bar */
    of: string;
    min: number;
    max: number;
    step?: number;
    unit?: string;
}>();
const id = useId();
const invalid = computed(() => {
    const n: unknown = model.value;
    return typeof n !== 'number' || !Number.isFinite(n) || n < props.min || n > props.max;
});
useSettingsFieldCheck(() =>
    invalid.value
        ? `${props.of}, ${props.label.toLowerCase()}: enter ${props.min} to ${props.max.toLocaleString('en-US')}`
        : '',
);
</script>

<template>
    <div class="min-w-0">
        <label :for="id" class="text-dim mb-1 block text-[13px]">{{ label }}</label>
        <div class="flex items-center gap-2">
            <input
                :id="id"
                v-model.number="model"
                type="number"
                :min="min"
                :max="max"
                :step="step ?? 1"
                :aria-invalid="invalid"
                class="settings-input w-24 min-w-0 text-right tabular-nums"
                :class="{ 'border-lava!': invalid }"
            />
            <span v-if="unit" class="text-dim text-[13px]">{{ unit }}</span>
        </div>
    </div>
</template>
