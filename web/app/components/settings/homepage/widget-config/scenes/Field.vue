<script setup lang="ts">
// Labelled field of the scene widget config forms.
defineProps<{
    label: string;
    hint?: string;
}>();
</script>

<template>
    <div>
        <label class="mb-1.5 block text-[13px] font-medium text-white">
            {{ label }}
        </label>
        <slot />
        <p v-if="hint" class="text-dim/80 mt-1 text-xs">{{ hint }}</p>
    </div>
</template>
