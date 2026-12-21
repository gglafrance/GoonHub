<script setup lang="ts">
import type { TierListCard } from '~/types/tierLists';

// A tier list in a listing: its first items by tier, its name, owner and audience.
const props = defineProps<{ list: TierListCard }>();
const emit = defineEmits<{ duplicate: []; remove: []; unpublish: [] }>();

const perms = useMyPermissions();
const store = useDuelsStore();
const audience = computed(() => playlistVisibilityOption(props.list.visibility));
// At most four tiers, each with its first items
const rows = computed(() => {
    const groups = itemsByTier(props.list.tiers, props.list.preview);
    return props.list.tiers
        .filter((t) => (groups.get(t.key)?.length ?? 0) > 0)
        .slice(0, 4)
        .map((tier) => ({ tier, items: groups.get(tier.key)! }));
});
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
            class="bg-void flex h-36 flex-col overflow-hidden"
            :title="`Open ${list.name}`"
        >
            <div
                v-for="row in rows"
                :key="row.tier.key"
                class="flex min-h-0 flex-1 gap-0.5 border-b border-black/60 last:border-b-0"
            >
                <span
                    class="flex w-9 shrink-0 items-center justify-center truncate text-xs font-bold"
                    :style="{
                        backgroundColor: row.tier.color,
                        color: tierTextColor(row.tier.color),
                    }"
                >
                    {{ row.tier.name.slice(0, 3) }}
                </span>
                <template v-for="item in row.items" :key="item.id">
                    <img
                        v-if="rankedItemImage(item)"
                        :src="rankedItemImage(item)!"
                        alt=""
                        loading="lazy"
                        class="h-full min-w-0 object-cover"
                    />
                </template>
            </div>
            <span v-if="!rows.length" class="text-dim/50 m-auto">
                <Icon :name="rankedTypeInfo(list.item_type).icon" size="26" />
            </span>
        </NuxtLink>
        <div class="flex items-center gap-1 px-3 py-2">
            <div class="min-w-0 flex-1">
                <NuxtLink
                    :to="`/tier-lists/${list.uuid}`"
                    class="hover:text-lava block truncate text-xs font-medium text-white"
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
