<script setup lang="ts">
/** States of a page of scenes around its table (the slot), then Previous / Next. */
const props = defineProps<{
    list: ReturnType<typeof useHealthSceneList>;
}>();

const { rows, page, totalPages, loading, error, goTo } = props.list;
</script>

<template>
    <div v-if="error" class="text-lava py-4 text-center text-[13px]">{{ error }}</div>
    <div v-else-if="loading && rows.length === 0" class="text-dim py-6 text-center text-[13px]">
        Loading...
    </div>
    <div v-else-if="rows.length === 0" class="text-dim py-6 text-center text-[13px]">No scenes</div>
    <div v-else class="overflow-x-auto" :class="{ 'opacity-60': loading }">
        <slot />
    </div>

    <div
        v-if="totalPages > 1"
        class="border-border mt-3 flex items-center justify-end gap-3 border-t pt-3"
    >
        <button
            :disabled="page <= 1 || loading"
            class="text-dim disabled:hover:text-dim text-[13px] transition-colors hover:text-white
                disabled:opacity-30"
            @click="goTo(page - 1)"
        >
            Previous
        </button>
        <span class="text-dim text-[13px]">{{ page }} / {{ totalPages }}</span>
        <button
            :disabled="page >= totalPages || loading"
            class="text-dim disabled:hover:text-dim text-[13px] transition-colors hover:text-white
                disabled:opacity-30"
            @click="goTo(page + 1)"
        >
            Next
        </button>
    </div>
</template>
