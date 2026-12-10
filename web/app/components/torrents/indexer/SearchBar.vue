<script setup lang="ts">
// Search box of Torrents > Search: the text (debounced), its matching mode, the syntax help,
// the sort and its direction, and the Filters button (phones).
import type { TrackerSearchState } from '~/types/trackerIndex';

const props = defineProps<{
    state: TrackerSearchState;
    filterCount: number;
    filtersOpen: boolean;
}>();
const emit = defineEmits<{
    update: [patch: Partial<TrackerSearchState>];
    toggleFilters: [];
}>();

const text = ref(props.state.q);
let timer: ReturnType<typeof setTimeout> | null = null;

watch(
    () => props.state.q,
    (q) => {
        if (q !== text.value.trim()) text.value = q;
    },
);

function commit() {
    if (timer) clearTimeout(timer);
    timer = null;
    if (text.value.trim() !== props.state.q) emit('update', { q: text.value.trim() });
}

function onInput() {
    if (timer) clearTimeout(timer);
    timer = setTimeout(commit, 450);
}

function clear() {
    text.value = '';
    commit();
}

onBeforeUnmount(() => {
    if (timer) clearTimeout(timer);
});

const sortOptions = TRACKER_SORTS;
</script>

<template>
    <div class="flex flex-wrap items-center gap-2">
        <div class="relative min-w-60 flex-1">
            <Icon
                name="heroicons:magnifying-glass"
                size="14"
                class="text-dim pointer-events-none absolute top-1/2 left-3 -translate-y-1/2"
            />
            <input
                v-model="text"
                type="search"
                placeholder='Search titles, tags, studios... e.g. bear -solo tag:outdoor "big party"'
                aria-label="Search the trackers"
                class="border-border bg-surface focus:border-lava/40 w-full rounded-lg border py-2
                    pr-8 pl-9 text-sm text-white outline-none"
                @input="onInput"
                @keydown.enter="commit"
            />
            <button
                v-if="text"
                type="button"
                class="text-dim absolute top-1/2 right-2 -translate-y-1/2 hover:text-white"
                aria-label="Clear the search"
                @click="clear"
            >
                <Icon name="heroicons:x-mark" size="14" />
            </button>
        </div>
        <div
            class="border-border bg-surface inline-flex h-8 shrink-0 items-center rounded-lg border
                p-0.5"
            role="radiogroup"
            aria-label="How the words match"
        >
            <button
                v-for="mode in SEARCH_MODES"
                :key="mode.value"
                type="button"
                role="radio"
                :aria-checked="state.mode === mode.value"
                :title="`${mode.description} E.g. ${mode.example}`"
                class="rounded-md px-2 py-1 text-[11px] font-medium whitespace-nowrap
                    transition-colors"
                :class="
                    state.mode === mode.value
                        ? 'bg-lava/15 text-lava'
                        : 'text-dim hover:bg-white/5 hover:text-white'
                "
                @click="emit('update', { mode: mode.value })"
            >
                {{ mode.label }}
            </button>
        </div>
        <TorrentsIndexerSyntaxHelp />
        <div class="flex shrink-0 items-center gap-1">
            <select
                :value="state.sort"
                aria-label="Sort"
                class="border-border bg-surface focus:border-lava/40 h-8 rounded-lg border px-2
                    text-xs text-white outline-none"
                @change="
                    emit('update', {
                        sort: ($event.target as HTMLSelectElement)
                            .value as TrackerSearchState['sort'],
                    })
                "
            >
                <option v-for="o in sortOptions" :key="o.value" :value="o.value" class="bg-panel">
                    {{ o.label }}
                </option>
            </select>
            <button
                type="button"
                class="border-border bg-surface text-dim flex h-8 w-8 items-center justify-center
                    rounded-lg border hover:text-white"
                :title="state.order === 'asc' ? 'Ascending' : 'Descending'"
                :aria-label="state.order === 'asc' ? 'Ascending order' : 'Descending order'"
                @click="emit('update', { order: state.order === 'asc' ? 'desc' : 'asc' })"
            >
                <Icon
                    :name="
                        state.order === 'asc'
                            ? 'heroicons:bars-arrow-up'
                            : 'heroicons:bars-arrow-down'
                    "
                    size="14"
                />
            </button>
        </div>
        <!-- extra controls of the toolbar (the saved searches), on the same row -->
        <slot />
        <button
            type="button"
            class="border-border bg-surface flex h-8 items-center gap-1.5 rounded-lg border px-2.5
                text-xs lg:hidden"
            :class="filtersOpen ? 'text-lava border-lava/40' : 'text-dim hover:text-white'"
            @click="emit('toggleFilters')"
        >
            <Icon name="heroicons:funnel" size="13" />
            Filters
            <span v-if="filterCount" class="bg-lava/15 text-lava rounded-full px-1.5 text-[10px]">
                {{ filterCount }}
            </span>
        </button>
    </div>
</template>
