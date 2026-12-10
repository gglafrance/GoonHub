<script setup lang="ts">
// Results of the local index: count (capped at 10,000), rows, pages.
import type { TrackerIndexSection, TrackerTorrent } from '~/types/trackerIndex';

const props = defineProps<{
    section: TrackerIndexSection;
    loading: boolean;
    selectedKey?: string;
}>();
const emit = defineEmits<{ page: [page: number]; open: [t: TrackerTorrent]; tag: [tag: string] }>();

const items = computed(() => props.section.items ?? []);
const pages = computed(() =>
    Math.max(1, Math.ceil(props.section.total / Math.max(1, props.section.per_page))),
);
</script>

<template>
    <section class="glass-panel min-w-0">
        <header class="border-border flex items-center justify-between gap-2 border-b px-3 py-2">
            <h2 class="flex items-center gap-1.5 text-xs font-semibold text-white">
                <Icon name="heroicons:circle-stack" size="13" class="text-emerald" />
                Index
                <span class="text-dim font-normal">
                    {{ trackerTotalLabel(section.total, section.capped) }}
                    result{{ section.total === 1 ? '' : 's' }}
                </span>
            </h2>
            <Icon v-if="loading" name="svg-spinners:90-ring-with-bg" size="13" class="text-dim" />
        </header>
        <p v-if="items.length === 0" class="text-dim px-3 py-8 text-center text-xs">
            Nothing in the index matches this search.
        </p>
        <ul
            v-else
            class="divide-border/50 divide-y transition-opacity"
            :class="{ 'opacity-60': loading }"
        >
            <TorrentsIndexerRow
                v-for="t in items"
                :key="t.key"
                :torrent="t"
                :selected="t.key === selectedKey"
                @open="emit('open', $event)"
                @tag="emit('tag', $event)"
            />
        </ul>
        <TorrentsIndexerPager
            v-if="pages > 1"
            :page="section.page"
            :pages="pages"
            :capped="section.capped"
            :disabled="loading"
            @page="emit('page', $event)"
        />
    </section>
</template>
