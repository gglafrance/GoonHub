<script setup lang="ts">
import type { ProfileBlock, ProfileTierListsPayload } from '~/types/profile';

// tier_lists: the owner's tier lists that the viewer may see, each by its own audience (profile
// block, docs/TIER_LISTS.md): the first items of the best tiers.
const props = defineProps<{ block: ProfileBlock<ProfileTierListsPayload>; owner: boolean }>();
const items = computed(() =>
    (props.block.widget?.items ?? []).map((list) => ({
        ...list,
        rows: list.tiers
            .map((tier) => ({ tier, images: list.images.filter((i) => i.tier === tier.key) }))
            .filter((r) => r.images.length > 0)
            .slice(0, 3),
    })),
);
</script>

<template>
    <div class="grid grid-cols-[repeat(auto-fill,minmax(14rem,1fr))] gap-3">
        <NuxtLink
            v-for="l in items"
            :key="l.uuid"
            :to="`/tier-lists/${l.uuid}`"
            class="border-border hover:border-border-hover block overflow-hidden rounded-lg border
                bg-white/2 transition-all"
        >
            <div class="flex h-27 flex-col overflow-hidden bg-black/40">
                <div
                    v-for="row in l.rows"
                    :key="row.tier.key"
                    class="flex min-h-0 flex-1 gap-0.5 border-b border-black/60 last:border-b-0"
                >
                    <span
                        class="flex w-8 shrink-0 items-center justify-center text-[11px] font-bold"
                        :style="{
                            backgroundColor: row.tier.color,
                            color: tierTextColor(row.tier.color),
                        }"
                    >
                        {{ row.tier.name.slice(0, 3) }}
                    </span>
                    <img
                        v-for="(image, i) in row.images"
                        :key="i"
                        :src="image.url"
                        :alt="image.name"
                        loading="lazy"
                        class="h-full min-w-0 object-cover"
                    />
                </div>
                <span v-if="!l.rows.length" class="text-dim/40 m-auto">
                    <Icon :name="rankedTypeInfo(l.item_type).icon" size="22" />
                </span>
            </div>
            <div class="flex items-center gap-2 px-2 py-1.5 text-[11px]">
                <span class="min-w-0 flex-1 truncate font-medium text-white">{{ l.name }}</span>
                <span class="text-dim shrink-0">{{ rankedCount(l.item_count, l.item_type) }}</span>
            </div>
        </NuxtLink>
    </div>
</template>
