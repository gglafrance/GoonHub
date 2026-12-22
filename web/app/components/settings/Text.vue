<script setup lang="ts">
// A text setting.
const model = defineModel<string>({ required: true });
defineProps<{
    label: string;
    hint?: string;
    placeholder?: string;
    type?: 'text' | 'url' | 'password' | 'time';
    autocomplete?: string;
    list?: string;
    mono?: boolean;
    maxlength?: number;
    stack?: boolean;
    disabled?: boolean;
}>();
const id = useId();
</script>

<template>
    <SettingsRow :label="label" :hint="hint" :for="id" :stack="stack" :disabled="disabled">
        <template #hint><slot name="hint" /></template>
        <input
            :id="id"
            v-model="model"
            :type="type ?? 'text'"
            :placeholder="placeholder"
            :autocomplete="autocomplete ?? 'off'"
            :list="list"
            :maxlength="maxlength"
            class="settings-input max-w-full"
            :class="[stack ? 'w-full' : 'w-64', { 'font-mono': mono }]"
        />
        <slot />
    </SettingsRow>
</template>
