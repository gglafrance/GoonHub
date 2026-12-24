<script setup lang="ts">
import type { TierListCard } from '~/types/tierLists';

// A tier list in a listing: the covers of its best items, how they spread over the tiers, its
// name, owner and audience.
const props = defineProps<{ list: TierListCard }>();
const emit = defineEmits<{ duplicate: []; remove: []; unpublish: [] }>();

const perms = useMyPermissions();
const store = useDuelsStore();
const audience = computed(() => playlistVisibilityOption(props.list.visibility));
// The covers: the best placed items, or those waiting in the tray while nothing is placed
const placed = computed(() => props.list.preview.filter((i) => i.tier !== ''));
const covers = computed(() => {
    const all = (placed.value.length ? placed.value : props.list.preview).filter((i) =>
        rankedItemImage(i),
    );
    // One, two, one big with two or four small ones
    return all.slice(0, all.length >= 5 ? 5 : all.length >= 3 ? 3 : all.length);
});
const tierOf = (key: string) => props.list.tiers.find((t) => t.key === key);
const best = computed(() => tierOf(placed.value[0]?.tier ?? ''));
const shares = computed(() => tierShares(props.list.tiers, props.list.tier_counts ?? {}));
const coverClass = (i: number) => {
    const n = covers.value.length;
    if (n === 1) return 'col-span-4 row-span-2';
    if (n === 2) return 'col-span-2 row-span-2';
    if (i === 0) return 'col-span-2 row-span-2';
    return n === 3 ? 'col-span-2' : '';
};
const action = `text-dim hover:bg-surface-hover flex h-7 w-7 items-center justify-center rounded-md
    transition-colors hover:text-white`;
</script>

<template>
    <div
        class="border-border bg-panel hover:border-lava/30 flex flex-col overflow-hidden rounded-xl
            border transition-colors"
    >
        <NuxtLink
            :to="`/tier-lists/${list.uuid}`"
            class="group bg-void relative block aspect-video overflow-hidden"
            :title="`Open ${list.name}`"
        >
            <div
                v-if="covers.length"
                class="grid h-full w-full grid-cols-4 grid-rows-2 gap-0.5"
                :class="{ 'opacity-45': !placed.length }"
            >
                <span
                    v-for="(item, i) in covers"
                    :key="item.id"
                    class="relative min-h-0 min-w-0 overflow-hidden"
                    :class="coverClass(i)"
                >
                    <img
                        loading="lazy"
                        :src="rankedItemImage(item)!"
                        :alt="item.name"
                        class="absolute inset-0 h-full w-full transition-transform duration-300
                            group-hover:scale-105"
                        :class="
                            item.type === 'studio'
                                ? 'object-contain p-2'
                                : item.type === 'actor'
                                  ? 'object-cover object-top'
                                  : 'object-cover'
                        "
                    />
                    <span
                        v-if="i > 0 && item.tier !== best?.key && tierOf(item.tier)"
                        class="absolute bottom-0 left-0 max-w-full truncate rounded-tr px-1
                            text-[9px] font-bold"
                        :style="{
                            backgroundColor: tierOf(item.tier)!.color,
                            color: tierTextColor(tierOf(item.tier)!.color),
                        }"
                    >
                        {{ tierOf(item.tier)!.name }}
                    </span>
                </span>
            </div>
            <span v-else class="text-dim/50 absolute inset-0 flex items-center justify-center">
                <Icon :name="rankedTypeInfo(list.item_type).icon" size="28" />
            </span>
            <span
                v-if="best"
                class="absolute top-0 left-0 max-w-1/2 truncate rounded-br-lg px-2.5 py-1 text-sm
                    font-bold"
                :style="{ backgroundColor: best.color, color: tierTextColor(best.color) }"
            >
                {{ best.name }}
            </span>
            <span
                v-else-if="covers.length"
                class="absolute inset-x-0 bottom-2 text-center text-[11px] text-white/80"
            >
                Nothing placed yet
            </span>
        </NuxtLink>
        <!-- How the items spread over the tiers -->
        <div class="flex h-1 gap-px">
            <span
                v-for="s in shares"
                :key="s.tier.key"
                class="min-w-0.5"
                :style="{ width: `${s.percent}%`, backgroundColor: s.tier.color }"
                :title="`${s.tier.name}: ${s.count}`"
            />
        </div>
        <div class="flex items-center gap-1 px-3 py-2">
            <div class="min-w-0 flex-1">
                <NuxtLink
                    :to="`/tier-lists/${list.uuid}`"
                    class="hover:text-lava block truncate text-sm font-medium text-white"
                >
                    {{ list.name }}
                </NuxtLink>
                <div class="text-dim flex items-center gap-1.5 truncate text-[11px]">
                    <span>{{ rankedCount(list.item_count, list.item_type) }}</span>
                    <NuxtLink
                        v-if="!list.mine"
                        :to="`/u/${encodeURIComponent(list.owner.username)}`"
                        class="truncate hover:text-white"
                    >
                        &middot; {{ list.owner.username }}
                    </NuxtLink>
                    <span v-else class="flex items-center gap-1" :title="audience.description">
                        &middot; <Icon :name="audience.icon" size="11" /> {{ audience.badge }}
                    </span>
                </div>
            </div>
            <button
                v-if="!list.mine && perms.has('tier_lists:moderate')"
                type="button"
                :class="action"
                title="Make private (moderation)"
                aria-label="Make private"
                @click="emit('unpublish')"
            >
                <Icon name="heroicons:eye-slash" size="14" />
            </button>
            <button
                v-if="store.canCreateTierLists"
                type="button"
                :class="action"
                :title="list.mine ? 'Duplicate' : 'Make my own version'"
                :aria-label="list.mine ? 'Duplicate' : 'Make my own version'"
                @click="emit('duplicate')"
            >
                <Icon name="heroicons:document-duplicate" size="14" />
            </button>
            <button
                v-if="list.mine && store.canCreateTierLists"
                type="button"
                :class="action"
                title="Delete"
                aria-label="Delete"
                @click="emit('remove')"
            >
                <Icon name="heroicons:trash" size="14" />
            </button>
        </div>
    </div>
</template>
