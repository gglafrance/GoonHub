<script setup lang="ts">
// A miniature of a section template: its columns at their widths (twelfths).
const props = defineProps<{ template: string; active?: boolean }>();
const widths = computed(() => SECTION_TEMPLATE_WIDTHS[props.template] ?? [12]);
</script>

<template>
    <span class="flex gap-0.5" aria-hidden="true">
        <span
            v-for="(w, i) in widths"
            :key="i"
            class="h-full rounded-[2px] transition-colors"
            :class="active ? 'bg-lava/70' : 'bg-white/25'"
            :style="{ flexGrow: w, flexBasis: 0 }"
        />
    </span>
</template>
