<script setup lang="ts">
// A text search that found nothing: offer a looser mode or every field
const searchStore = useSearchContext();

const suggestions = computed(() =>
    loosenSuggestions({
        query: searchStore.query,
        mode: searchStore.matchType,
        searchIn: searchStore.searchIn,
    }),
);

const apply = (kind: 'smart' | 'all_fields') => {
    if (kind === 'smart') searchStore.matchType = 'smart';
    else searchStore.searchIn = [];
};
</script>

<template>
    <div v-if="suggestions.length > 0" class="flex flex-wrap items-center justify-center gap-2">
        <button
            v-for="s in suggestions"
            :key="s.kind"
            type="button"
            class="border-border bg-surface hover:border-lava/40 hover:bg-lava/10 rounded-lg border
                px-3 py-1.5 text-xs text-white transition-all"
            @click="apply(s.kind)"
        >
            {{ s.label }}
        </button>
    </div>
</template>
