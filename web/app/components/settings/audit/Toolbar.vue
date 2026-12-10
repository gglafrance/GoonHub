<script setup lang="ts">
// Search (debounced), failures-only switch, filters panel toggle and refresh of the audit log.
const props = defineProps<{
    query: string;
    filtersOpen: boolean;
    filterCount: number;
    failuresOnly: boolean;
}>();

const emit = defineEmits<{
    'update:query': [value: string];
    'update:failuresOnly': [value: boolean];
    toggleFilters: [];
    refresh: [];
}>();

const text = ref(props.query);
watch(
    () => props.query,
    (v) => {
        if (v !== text.value.trim()) text.value = v;
    },
);

let timer: ReturnType<typeof setTimeout> | undefined;
watch(text, (v) => {
    clearTimeout(timer);
    timer = setTimeout(() => {
        if (v.trim() !== props.query) emit('update:query', v.trim());
    }, 300);
});
onBeforeUnmount(() => clearTimeout(timer));
</script>

<template>
    <div class="flex flex-wrap items-center gap-2">
        <div class="relative min-w-48 flex-1">
            <Icon
                name="heroicons:magnifying-glass"
                size="14"
                class="text-dim pointer-events-none absolute top-1/2 left-2.5 -translate-y-1/2"
            />
            <input
                v-model="text"
                type="search"
                placeholder="Search user, action, resource, IP"
                class="border-border bg-surface w-full rounded-md border py-1.5 pr-2 pl-8 text-xs
                    text-white placeholder:text-white/30 focus:border-white/20 focus:outline-none"
            />
        </div>
        <button
            class="flex items-center gap-1.5 rounded-md border px-2.5 py-1.5 text-[11px] font-medium
                transition-all"
            :class="
                failuresOnly
                    ? 'border-lava/40 text-lava bg-lava/5'
                    : 'border-border text-dim hover:text-white'
            "
            :aria-pressed="failuresOnly"
            @click="emit('update:failuresOnly', !failuresOnly)"
        >
            <Icon name="heroicons:exclamation-triangle" size="13" />
            Failures
        </button>
        <button
            class="flex items-center gap-1.5 rounded-md border px-2.5 py-1.5 text-[11px] font-medium
                transition-all"
            :class="
                filtersOpen || filterCount
                    ? 'border-lava/40 text-lava bg-lava/5'
                    : 'border-border text-dim hover:text-white'
            "
            @click="emit('toggleFilters')"
        >
            <Icon name="heroicons:funnel" size="13" />
            Filters
            <span
                v-if="filterCount"
                class="bg-lava/20 text-lava rounded-full px-1.5 text-[10px] font-semibold"
            >
                {{ filterCount }}
            </span>
        </button>
        <button
            class="border-border text-dim rounded-md border p-1.5 transition-colors
                hover:text-white"
            title="Refresh"
            aria-label="Refresh"
            @click="emit('refresh')"
        >
            <Icon name="heroicons:arrow-path" size="14" />
        </button>
    </div>
</template>
