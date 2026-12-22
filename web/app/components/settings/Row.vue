<script setup lang="ts">
// One setting: what it is on the left, its control on the right (`stack`: below, for wide
// controls). The label is the anchor the settings search jumps to (utils/settingsSearch.ts).
defineProps<{
    label: string;
    hint?: string;
    /** id of the control */
    for?: string;
    stack?: boolean;
    disabled?: boolean;
}>();
</script>

<template>
    <div
        :data-setting="settingAnchor(label)"
        class="settings-row flex gap-x-4 gap-y-3 px-4 py-3.5 transition-opacity sm:gap-x-6 sm:px-5"
        :class="[
            stack ? 'flex-col' : 'items-center justify-between max-sm:flex-wrap',
            { 'pointer-events-none opacity-45': disabled },
        ]"
        :inert="disabled || undefined"
    >
        <div class="min-w-0" :class="{ 'flex-1 max-sm:basis-40': !stack }">
            <component
                :is="$props.for ? 'label' : 'div'"
                :for="$props.for"
                class="block text-sm font-medium text-white"
            >
                {{ label }}<slot name="label" />
            </component>
            <p v-if="hint || $slots.hint" class="text-dim mt-0.5 text-[13px] leading-snug">
                {{ hint }}<slot name="hint" />
            </p>
        </div>
        <div :class="stack ? 'w-full' : 'flex max-w-full shrink-0 items-center gap-2'">
            <slot />
        </div>
    </div>
</template>
