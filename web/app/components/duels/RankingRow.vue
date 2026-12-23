<script setup lang="ts">
import type { RankingEntry } from '~/types/duels';

// An item of the ranking: its rank once reliable, else a dash and what is missing.
const props = defineProps<{ entry: RankingEntry; minDuels: number }>();
const image = computed(() => rankedItemImage(props.entry.item));
const portrait = computed(() => props.entry.item.type === 'actor');
</script>

<template>
    <li class="flex items-center gap-3 px-3 py-2 transition-colors hover:bg-white/3">
        <span
            class="w-10 shrink-0 text-right font-mono text-sm"
            :class="entry.rank ? 'text-white' : 'text-dim'"
        >
            {{ entry.rank ?? '-' }}
        </span>
        <NuxtLink
            :to="rankedItemLink(entry.item)"
            class="bg-surface shrink-0 overflow-hidden rounded-md"
            :class="portrait ? 'h-12 w-9' : 'h-11 w-19'"
        >
            <img
                v-if="image"
                loading="lazy"
                :src="image"
                alt=""
                class="h-full w-full"
                :class="entry.item.type === 'studio' ? 'object-contain' : 'object-cover'"
            />
            <span v-else class="text-dim flex h-full w-full items-center justify-center">
                <Icon :name="rankedTypeInfo(entry.item.type).icon" size="16" />
            </span>
        </NuxtLink>
        <div class="min-w-0 flex-1">
            <NuxtLink
                :to="rankedItemLink(entry.item)"
                class="hover:text-lava block truncate text-xs font-medium text-white
                    transition-colors"
            >
                {{ entry.item.name || 'Untitled' }}
            </NuxtLink>
            <div class="text-dim truncate text-[11px]">
                <template v-if="rankedItemDetail(entry.item)">
                    {{ rankedItemDetail(entry.item) }} &middot;
                </template>
                {{ entry.wins }}W {{ entry.losses }}L<template v-if="entry.ties">
                    {{ entry.ties }}T</template
                >
            </div>
        </div>
        <div class="shrink-0 text-right">
            <div
                class="font-mono text-xs text-white"
                :title="`Rating ${entry.rating}, give or take ${entry.deviation * 2}`"
            >
                {{ entry.rating }}
                <span class="text-dim text-[10px]">&plusmn;{{ entry.deviation }}</span>
            </div>
            <div v-if="!entry.reliable" class="text-dim text-[10px]">
                {{ rankConfidence(entry, minDuels) }}
            </div>
        </div>
    </li>
</template>
