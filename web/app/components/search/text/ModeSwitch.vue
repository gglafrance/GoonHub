<script setup lang="ts">
// The matching mode of the search text: Smart, All words, Exact text (docs/SEARCH.md)
const searchStore = useSearchContext();
</script>

<template>
    <div
        class="border-border bg-surface inline-flex shrink-0 rounded-lg border p-0.5"
        role="radiogroup"
        aria-label="How the words match"
    >
        <button
            v-for="mode in SEARCH_MODES"
            :key="mode.value"
            type="button"
            role="radio"
            :aria-checked="searchStore.matchType === mode.value"
            :title="`${mode.description} E.g. ${mode.example}`"
            class="rounded-md px-2 py-1 text-[11px] font-medium whitespace-nowrap transition-colors"
            :class="
                searchStore.matchType === mode.value
                    ? 'bg-lava/15 text-lava'
                    : 'text-dim hover:bg-white/5 hover:text-white'
            "
            @click="searchStore.matchType = mode.value"
        >
            {{ mode.label }}
        </button>
    </div>
</template>
