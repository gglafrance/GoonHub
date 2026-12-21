<script setup lang="ts">
// A length of videos in minutes, stored in seconds. `inherit`: the value of the instance, used
// when the field is empty (undefined); without it, empty is 0, no limit.
const model = defineModel<number | undefined>();

const props = defineProps<{ label: string; inherit?: number }>();

const minutes = (seconds: number) => Math.round((seconds / 60) * 100) / 100;
const placeholder = computed(() => {
    if (props.inherit === undefined) return 'No limit';
    return props.inherit > 0 ? String(minutes(props.inherit)) : 'No limit';
});
const shown = computed(() => {
    if (model.value === undefined) return '';
    if (model.value === 0 && props.inherit === undefined) return '';
    return String(minutes(model.value));
});

const onChange = (e: Event) => {
    const raw = (e.target as HTMLInputElement).value;
    const value = Number(raw);
    if (raw === '' || !Number.isFinite(value) || value < 0)
        model.value = props.inherit === undefined ? 0 : undefined;
    else model.value = Math.round(value * 60);
};
</script>

<template>
    <label class="text-dim flex flex-col gap-1 text-[11px]">
        {{ label }}
        <span class="flex items-center gap-1">
            <input
                type="number"
                min="0"
                step="any"
                :value="shown"
                :placeholder="placeholder"
                class="border-border bg-surface focus:border-lava/40 w-24 rounded-md border px-2
                    py-1 text-xs text-white outline-none"
                @change="onChange"
            />
            min
        </span>
    </label>
</template>
