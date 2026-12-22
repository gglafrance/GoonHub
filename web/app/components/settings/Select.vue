<script setup lang="ts" generic="T extends string | number">
// A choice in a drop-down list (more than four options, or long ones; else SettingsChoice).
const model = defineModel<T>({ required: true });
defineProps<{
    label: string;
    hint?: string;
    options: readonly { value: T; label: string }[];
    disabled?: boolean;
}>();
const id = useId();
</script>

<template>
    <SettingsRow :label="label" :hint="hint" :for="id" :disabled="disabled">
        <template #hint><slot name="hint" /></template>
        <select :id="id" v-model="model" class="settings-select w-56 max-w-full">
            <option v-for="o in options" :key="o.value" :value="o.value">{{ o.label }}</option>
        </select>
        <slot />
    </SettingsRow>
</template>
