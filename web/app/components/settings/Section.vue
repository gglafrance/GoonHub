<script setup lang="ts">
// A group of settings: its title above, its rows in one panel separated by thin lines. `plain`
// drops the panel and the lines, for content that brings its own (tables, boards, cards).
defineProps<{ title?: string; description?: string; plain?: boolean }>();
</script>

<template>
    <section>
        <header
            v-if="title || $slots.actions"
            class="mb-3 flex flex-wrap items-end justify-between gap-x-4 gap-y-2"
        >
            <div class="min-w-0 flex-1 basis-60">
                <h3 class="text-[15px] font-semibold text-white">{{ title }}</h3>
                <p v-if="description || $slots.description" class="text-dim mt-0.5 text-[13px]">
                    <slot name="description">{{ description }}</slot>
                </p>
            </div>
            <div v-if="$slots.actions" class="flex shrink-0 flex-wrap items-center gap-2">
                <slot name="actions" />
            </div>
        </header>
        <slot v-if="plain" />
        <div v-else class="settings-panel divide-border divide-y">
            <slot />
        </div>
    </section>
</template>
