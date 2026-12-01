<script setup lang="ts">
import type { WhatsNewCategory, WhatsNewEntry } from '~/types/whatsNew';

// The entries of one category inside a release, under a small heading: a grid of cards (new
// features on the page) or a list of rows in one panel (improvements, fixes, the window).
const props = withDefaults(
    defineProps<{
        category: WhatsNewCategory;
        entries: WhatsNewEntry[];
        layout?: 'cards' | 'rows';
        showUnread?: boolean;
        /** Hide the heading (a release with a single category in the window) */
        bare?: boolean;
    }>(),
    { layout: 'rows', showUnread: false, bare: false },
);
const emit = defineEmits<{ navigate: [] }>();

const meta = computed(() => categoryMeta(props.category));
</script>

<template>
    <section>
        <h3
            v-if="!bare"
            class="mb-2 flex items-center gap-1.5 text-[10px] font-semibold tracking-wider
                text-white/45 uppercase"
        >
            <Icon :name="meta.icon" size="12" />
            {{ meta.heading }}
            <span class="font-mono text-white/30">{{ entries.length }}</span>
        </h3>

        <div v-if="layout === 'cards'" class="grid gap-3 sm:grid-cols-2">
            <WhatsNewEntry
                v-for="entry in entries"
                :key="entry.id"
                :entry="entry"
                variant="card"
                :show-unread="showUnread"
                @navigate="emit('navigate')"
            />
        </div>
        <div
            v-else
            class="border-border bg-panel/40 divide-border divide-y rounded-xl border px-3.5"
        >
            <WhatsNewEntry
                v-for="entry in entries"
                :key="entry.id"
                :entry="entry"
                variant="row"
                :show-unread="showUnread"
                @navigate="emit('navigate')"
            />
        </div>
    </section>
</template>
