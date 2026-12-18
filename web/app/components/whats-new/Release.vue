<script setup lang="ts">
import type { WhatsNewRelease } from '~/types/whatsNew';

// A release: its date, title and counts per category, then its entries grouped by category
// (new, improved, fixed). On the page the new features are cards; `compact` (the window) lists
// everything as rows.
const props = withDefaults(
    defineProps<{
        release: WhatsNewRelease;
        showUnread?: boolean;
        compact?: boolean;
    }>(),
    { showUnread: false, compact: false },
);
const emit = defineEmits<{ navigate: [] }>();

const groups = computed(() => groupByCategory(props.release.entries));
const counts = computed(() =>
    groups.value.map((g) => ({
        category: g.category,
        count: g.entries.length,
        meta: categoryMeta(g.category),
    })),
);
// Everything of the release is new for the user: one mark on the release, not one per entry
const allUnread = computed(() => props.showUnread && releaseAllUnread(props.release));
</script>

<template>
    <section
        :id="releaseAnchor(release.id)"
        class="scroll-mt-[calc(var(--app-header-h,56px)+1rem)]"
    >
        <header
            class="mb-4 flex flex-wrap items-end justify-between gap-x-4 gap-y-2"
            :class="compact ? 'mb-3' : 'border-border border-b pb-3'"
        >
            <div class="min-w-0">
                <p class="text-dim flex items-center gap-1.5 font-mono text-[10px]">
                    <UiFormattedDate :datetime="release.date" utc />
                    <template v-if="release.history">
                        <span aria-hidden="true">·</span>
                        <span>Earlier changes</span>
                    </template>
                </p>
                <h2
                    class="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-1 font-semibold
                        text-white"
                    :class="compact ? 'text-[13px]' : 'text-base'"
                >
                    {{ release.title }}
                    <span
                        v-if="allUnread"
                        class="border-lava/30 bg-lava/10 text-lava rounded-full border px-1.5 py-px
                            text-[9px] font-semibold tracking-wider uppercase"
                    >
                        New for you
                    </span>
                </h2>
            </div>
            <div class="flex flex-wrap gap-1.5">
                <span
                    v-for="c in counts"
                    :key="c.category"
                    class="inline-flex items-center gap-1 rounded-full border px-2 py-0.5
                        text-[10px] font-medium"
                    :class="c.meta.pill"
                >
                    <Icon :name="c.meta.icon" size="11" />
                    {{ c.count }} {{ c.meta.label.toLowerCase() }}
                </span>
            </div>
        </header>

        <div class="space-y-5">
            <WhatsNewCategoryGroup
                v-for="g in groups"
                :key="g.category"
                :category="g.category"
                :entries="g.entries"
                :layout="!compact && g.category === 'new' ? 'cards' : 'rows'"
                :show-unread="showUnread && !allUnread"
                :bare="compact && groups.length === 1"
                @navigate="emit('navigate')"
            />
        </div>
    </section>
</template>
