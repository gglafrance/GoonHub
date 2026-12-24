<script setup lang="ts">
// How the server understood the search text, shown when the syntax is used.
import type { TrackerTextQueryView } from '~/types/trackerIndex';

const props = defineProps<{ query: TrackerTextQueryView }>();

const chips = computed(() => {
    if (!props.query.uses_syntax) return [];
    return props.query.clauses.map((c) => {
        const terms = c.terms
            .map((t) => {
                const text = t.quoted || /\s/.test(t.text) ? `"${t.text}"` : t.text;
                return t.field ? `${t.field}: ${text}` : text;
            })
            .join(' or ');
        return { label: c.exclude ? `not ${terms}` : terms, exclude: !!c.exclude };
    });
});
</script>

<template>
    <div v-if="chips.length || query.ignored?.length" class="flex flex-wrap items-center gap-1.5">
        <span class="text-dim text-[11px]">Searching for</span>
        <span
            v-for="(c, i) in chips"
            :key="i"
            class="rounded-full border px-2 py-px text-[11px]"
            :class="
                c.exclude ? 'border-lava/30 text-lava' : 'border-border bg-surface text-white/80'
            "
        >
            {{ c.label }}
        </span>
        <span v-if="query.ignored?.length" class="text-dim text-[11px]">
            (ignored: {{ query.ignored.join(', ') }})
        </span>
    </div>
</template>
