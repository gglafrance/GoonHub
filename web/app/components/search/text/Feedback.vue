<script setup lang="ts">
// Under the search box: what the current mode does, how the text was understood (chips, when
// the syntax is used), what was ignored, and a one-click hint (docs/SEARCH.md)
const searchStore = useSearchContext();

const info = computed(() => (searchStore.query.trim() ? searchStore.textQuery : null));
const chips = computed(() => textQueryChips(info.value));
const hint = computed(() => info.value?.hint ?? null);
const ignored = computed(() => info.value?.ignored ?? []);
const mode = computed(() => SEARCH_MODES.find((m) => m.value === searchStore.matchType));

const applyHint = () => {
    const h = hint.value;
    if (!h) return;
    if (h.kind === 'exact') searchStore.matchType = 'exact';
    else if (h.query) searchStore.query = h.query;
};
</script>

<template>
    <div v-if="searchStore.query.trim()" class="flex flex-col gap-1.5">
        <div class="flex flex-wrap items-center gap-1.5 text-[11px]">
            <span v-if="chips.length === 0" class="text-dim">{{ mode?.description }}</span>
            <template v-else>
                <span class="text-dim">Searching for</span>
                <span
                    v-for="(chip, i) in chips"
                    :key="i"
                    class="rounded-full px-2 py-0.5 font-mono"
                    :class="chip.exclude ? 'bg-white/5 text-white/60' : 'bg-lava/10 text-lava'"
                >
                    {{ chip.label }}
                </span>
            </template>
            <span
                v-for="text in ignored"
                :key="'ignored-' + text"
                class="text-dim rounded-full bg-white/5 px-2 py-0.5 line-through"
                title="Ignored: not allowed or too many terms"
            >
                {{ text }}
            </span>
        </div>

        <button
            v-if="hint"
            type="button"
            class="border-lava/30 bg-lava/5 hover:bg-lava/10 flex w-fit max-w-full items-center
                gap-1.5 rounded-lg border px-2.5 py-1 text-left text-[11px] text-white
                transition-colors"
            @click="applyHint"
        >
            <Icon name="heroicons:light-bulb" size="13" class="text-lava shrink-0" />
            <span v-if="hint.kind === 'exact'" class="min-w-0">
                Searching for the exact text
                <span class="font-mono">"{{ hint.text }}"</span>?
                <span class="text-lava font-medium">Switch to Exact text</span>
            </span>
            <span v-else class="min-w-0">
                This leaves out <span class="font-mono">{{ hint.text.slice(1) }}</span
                >. Looking for the text <span class="font-mono">{{ hint.text }}</span
                >?
                <span class="text-lava font-medium">Search {{ hint.query }}</span>
            </span>
        </button>
    </div>
</template>
