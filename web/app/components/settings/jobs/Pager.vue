<script setup lang="ts">
// Page buttons under the job tables.
defineProps<{ page: number; totalPages: number; total: number }>();
defineEmits<{ prev: []; next: [] }>();
</script>

<template>
    <div class="flex flex-wrap items-center justify-between gap-3 text-[13px]">
        <span class="text-dim tabular-nums">
            <slot>{{ total.toLocaleString() }} in total</slot>
        </span>
        <div class="flex items-center gap-2">
            <button
                type="button"
                class="settings-button"
                :disabled="page <= 1"
                @click="$emit('prev')"
            >
                Previous
            </button>
            <span class="text-dim px-1 tabular-nums"
                >{{ page }} / {{ Math.max(1, totalPages) }}</span
            >
            <button
                type="button"
                class="settings-button"
                :disabled="page >= totalPages"
                @click="$emit('next')"
            >
                Next
            </button>
        </div>
    </div>
</template>
