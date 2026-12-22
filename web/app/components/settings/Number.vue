<script setup lang="ts">
// A number with its bounds and unit. Out of bounds, the field turns red and the save bar waits.
// `nullable`: an empty field is null (the placeholder tells what then applies).
const model = defineModel<number | null | undefined>({ required: true });
const props = defineProps<{
    label: string;
    hint?: string;
    min?: number;
    max?: number;
    step?: number | 'any';
    unit?: string;
    placeholder?: string;
    nullable?: boolean;
    disabled?: boolean;
}>();

const id = useId();
const text = ref<string | number>(model.value ?? '');
watch(model, (v) => {
    const typed = text.value === '' ? null : Number(text.value);
    if ((v ?? null) !== typed) text.value = v ?? '';
});

const format = (n: number) => n.toLocaleString('en-US');
const range = computed(() => {
    const { min, max } = props;
    if (min !== undefined && max !== undefined) return `${format(min)} to ${format(max)}`;
    if (min !== undefined) return `${format(min)} or more`;
    return max === undefined ? '' : `${format(max)} at most`;
});
const invalid = computed(() => {
    if (props.disabled) return false;
    if (text.value === '') return !props.nullable;
    const n = Number(text.value);
    return (
        !Number.isFinite(n) ||
        (props.min !== undefined && n < props.min) ||
        (props.max !== undefined && n > props.max)
    );
});
useSettingsFieldCheck(() =>
    invalid.value ? `${props.label}: enter ${range.value ? range.value : 'a number'}` : '',
);

function onInput(e: Event) {
    text.value = (e.target as HTMLInputElement).value;
    if (text.value === '') model.value = props.nullable ? null : (undefined as never);
    else if (Number.isFinite(Number(text.value))) model.value = Number(text.value);
}
</script>

<template>
    <SettingsRow :label="label" :hint="hint" :for="id" :disabled="disabled">
        <template #hint>
            <slot name="hint" />
            <span v-if="invalid" class="text-lava mt-0.5 block">
                Enter {{ range || 'a number' }}
            </span>
        </template>
        <span
            class="settings-input focus-within:border-lava flex w-28 items-center gap-1.5"
            :class="{ 'border-lava!': invalid }"
        >
            <input
                :id="id"
                :value="text"
                type="number"
                inputmode="decimal"
                :min="min"
                :max="max"
                :step="step ?? 1"
                :placeholder="placeholder"
                :title="range"
                :aria-invalid="invalid"
                class="w-full min-w-0 [appearance:textfield] bg-transparent text-right tabular-nums
                    outline-none [&::-webkit-inner-spin-button]:appearance-none"
                @input="onInput"
            />
            <span v-if="unit" class="text-dim text-[13px] whitespace-nowrap">{{ unit }}</span>
        </span>
    </SettingsRow>
</template>
