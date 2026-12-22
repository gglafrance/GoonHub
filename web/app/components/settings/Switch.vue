<script setup lang="ts">
// A setting that is on or off; the whole row toggles it.
const model = defineModel<boolean>({ required: true });
defineProps<{ label: string; hint?: string; disabled?: boolean }>();
</script>

<template>
    <label
        :data-setting="settingAnchor(label)"
        class="settings-row flex cursor-pointer items-center justify-between gap-6 px-4 py-3.5
            transition-colors hover:bg-white/[0.02] sm:px-5"
        :class="{ 'pointer-events-none opacity-45': disabled }"
    >
        <span class="min-w-0">
            <span class="block text-sm font-medium text-white">
                {{ label }}<slot name="label" />
            </span>
            <span v-if="hint || $slots.hint" class="text-dim mt-0.5 block text-[13px] leading-snug">
                {{ hint }}<slot name="hint" />
            </span>
        </span>
        <UiToggle v-model="model" :disabled="disabled" :aria-label="label" />
    </label>
</template>
