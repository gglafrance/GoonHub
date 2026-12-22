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
                size="16"
                class="text-dim pointer-events-none absolute top-1/2 left-3 -translate-y-1/2"
            />
            <input
                v-model="text"
                type="search"
                placeholder="User, action, resource or IP"
                aria-label="Search the audit log"
                class="settings-input w-full pl-9"
            />
        </div>
        <button
            type="button"
            class="settings-button"
            :class="failuresOnly && 'border-white/30 bg-white/10'"
            :aria-pressed="failuresOnly"
            @click="emit('update:failuresOnly', !failuresOnly)"
        >
            Failures only
        </button>
        <button
            type="button"
            class="settings-button"
            :class="(filtersOpen || filterCount) && 'border-white/30 bg-white/10'"
            :aria-expanded="filtersOpen"
            @click="emit('toggleFilters')"
        >
            <Icon name="heroicons:funnel" size="16" />
            Filters{{ filterCount ? ` (${filterCount})` : '' }}
        </button>
        <button type="button" class="settings-button" @click="emit('refresh')">Refresh</button>
        <slot />
    </div>
</template>
