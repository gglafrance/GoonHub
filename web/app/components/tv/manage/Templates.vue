<script setup lang="ts">
import type { TvTemplate } from '~/types/tv';

// Ready-made channels, added in one click and changed like any other.
defineProps<{ templates: TvTemplate[]; disabled: boolean }>();
const emit = defineEmits<{ add: [key: string] }>();
</script>

<template>
    <section>
        <h3 class="mb-2 text-sm font-semibold text-white">Ready-made channels</h3>
        <ul class="grid gap-2 sm:grid-cols-2">
            <li
                v-for="t in templates"
                :key="t.key"
                class="settings-panel flex items-center gap-3 p-3.5"
            >
                <span
                    class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-white/5"
                    :style="{ color: t.color || undefined }"
                >
                    <Icon :name="t.icon" size="20" />
                </span>
                <span class="min-w-0 flex-1">
                    <span class="block text-sm font-semibold text-white">{{ t.name }}</span>
                    <span class="text-dim block text-[13px]">{{ t.description }}</span>
                </span>
                <button
                    type="button"
                    class="settings-button shrink-0"
                    :aria-label="`Add ${t.name}`"
                    :disabled="disabled"
                    @click="emit('add', t.key)"
                >
                    Add
                </button>
            </li>
        </ul>
    </section>
</template>
