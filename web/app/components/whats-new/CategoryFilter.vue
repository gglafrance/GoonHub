<script setup lang="ts">
import type { WhatsNewCategory } from '~/types/whatsNew';

// Category chips of the What's new page: everything, or only the new features, the
// improvements or the fixes (with their counts).
const props = defineProps<{
    counts: Record<WhatsNewCategory, number>;
}>();
const model = defineModel<WhatsNewCategory | null>({ required: true });

const total = computed(() => props.counts.new + props.counts.improved + props.counts.fixed);
const chips = computed(() => [
    { id: null, label: 'All', icon: 'heroicons:squares-2x2', count: total.value },
    ...WHATS_NEW_CATEGORY_ORDER.map((c) => ({
        id: c,
        label: categoryMeta(c).heading,
        icon: categoryMeta(c).icon,
        count: props.counts[c],
    })),
]);
</script>

<template>
    <div
        class="-mx-4 flex gap-1.5 overflow-x-auto px-4 [scrollbar-width:none] sm:mx-0 sm:flex-wrap
            sm:overflow-visible sm:px-0"
        role="group"
        aria-label="Filter by category"
    >
        <button
            v-for="chip in chips"
            :key="chip.label"
            type="button"
            class="inline-flex shrink-0 items-center gap-1.5 rounded-full border px-2.5 py-1
                text-[11px] font-medium transition-colors disabled:cursor-default
                disabled:opacity-40"
            :class="
                model === chip.id
                    ? 'border-lava/40 bg-lava/10 text-white'
                    : 'border-border text-dim hover:border-white/20 hover:text-white'
            "
            :aria-pressed="model === chip.id"
            :disabled="chip.count === 0 && model !== chip.id"
            @click="model = chip.id"
        >
            <Icon :name="chip.icon" size="12" />
            {{ chip.label }}
            <span class="font-mono text-[10px] text-white/40">{{ chip.count }}</span>
        </button>
    </div>
</template>
