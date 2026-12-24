<script setup lang="ts">
import type { ItemRank, RankedType } from '~/types/duels';

// The user's own rank of a video, actor or studio, on its page (docs/DUELS.md). Shown only once
// reliable; nothing at all before that, while the duels are off or without duels:use.
const props = defineProps<{ type: RankedType; id: number }>();

const store = useDuelsStore();
const { fetchRank } = useApiDuels();
const rank = ref<ItemRank | null>(null);

let seq = 0;
watch(
    () => [props.type, props.id, store.canDuel] as const,
    async ([type, id, on]) => {
        const mine = ++seq;
        rank.value = null;
        if (!on || !id) return;
        try {
            const res = await fetchRank(type, id);
            if (mine === seq) rank.value = res;
        } catch {
            // no rank: nothing shown
        }
    },
    { immediate: true },
);
</script>

<template>
    <NuxtLink
        v-if="rank?.reliable && rank.rank"
        :to="{ path: '/duels', query: { tab: 'ranking', type } }"
        class="border-border bg-panel text-dim hover:border-lava/30 hover:text-lava inline-flex h-6
            shrink-0 items-center gap-1.5 rounded-md border px-2 text-[11px] font-medium
            transition-all"
        :title="`Your ranking: ${rank.rank} of ${rank.ranked_of}, from ${rank.duels} duels`"
    >
        <Icon name="heroicons:scale" size="12" />
        #{{ rank.rank }}
        <span class="text-dim">of {{ rank.ranked_of }}</span>
    </NuxtLink>
</template>
