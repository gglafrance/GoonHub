<script setup lang="ts">
// Previous / next pages of the index results (the last page is unknown when the count is
// capped).
const props = defineProps<{ page: number; pages: number; capped: boolean; disabled: boolean }>();
const emit = defineEmits<{ page: [page: number] }>();

const go = (p: number) => {
    if (!props.disabled && p >= 1 && (props.capped || p <= props.pages)) emit('page', p);
};
const btn =
    'border-border text-muted rounded-md border px-2 py-1 text-xs hover:text-white disabled:opacity-30';
</script>

<template>
    <nav class="border-border flex items-center justify-center gap-1.5 border-t px-3 py-2">
        <button type="button" :class="btn" :disabled="disabled || page <= 1" @click="go(1)">
            <Icon name="heroicons:chevron-double-left" size="12" />
        </button>
        <button type="button" :class="btn" :disabled="disabled || page <= 1" @click="go(page - 1)">
            <Icon name="heroicons:chevron-left" size="12" />
        </button>
        <span class="text-dim px-2 text-xs tabular-nums">
            Page {{ page }} of {{ pages.toLocaleString('en-US') }}{{ capped ? '+' : '' }}
        </span>
        <button
            type="button"
            :class="btn"
            :disabled="disabled || (!capped && page >= pages)"
            @click="go(page + 1)"
        >
            <Icon name="heroicons:chevron-right" size="12" />
        </button>
    </nav>
</template>
