<script setup lang="ts">
import type { TierComparison, TierList, TierListCard } from '~/types/tierLists';

// Compares a list with another one of the same type (mine or a friend's): how much they agree,
// and the items both place, the biggest disagreements first.
const props = defineProps<{ list: TierList }>();
const emit = defineEmits<{ close: [] }>();
const api = useApiTierLists();

const others = ref<TierListCard[] | null>(null);
const result = ref<TierComparison | null>(null);
const loading = ref(false);
const error = ref('');
const LIMIT = 60;

onMounted(async () => {
    try {
        const type = props.list.item_type;
        const [mine, shared] = await Promise.all([
            api.fetchTierLists({ scope: 'mine', type, limit: LIMIT }),
            api.fetchTierLists({ scope: 'others', type, limit: LIMIT }),
        ]);
        others.value = [...shared.lists, ...mine.lists].filter((l) => l.uuid !== props.list.uuid);
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to load the lists';
    }
});

async function compare(other: TierListCard) {
    loading.value = true;
    error.value = '';
    try {
        result.value = await api.compareTierLists(props.list.uuid, other.uuid);
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to compare';
    } finally {
        loading.value = false;
    }
}
const ownerOf = (l: { mine: boolean; owner: { username: string } }) =>
    l.mine ? 'You' : l.owner.username;
</script>

<template>
    <DuelsModal
        :title="result ? `${list.name} and ${result.other.name}` : 'Compare with'"
        icon="heroicons:arrows-right-left"
        wide
        @close="emit('close')"
    >
        <UiErrorAlert v-if="error" :message="error" class="mb-3" />
        <div v-if="loading || (!others && !error)" class="flex justify-center py-8">
            <LoadingSpinner />
        </div>
        <template v-else-if="result">
            <div class="mb-4 flex flex-wrap items-end gap-x-6 gap-y-2">
                <div v-if="result.items.length">
                    <div class="font-mono text-2xl text-white">{{ result.agreement }}%</div>
                    <div class="text-dim text-[11px]">
                        agreement on {{ rankedCount(result.items.length, list.item_type) }}
                    </div>
                </div>
                <p v-else class="text-dim text-xs">These lists place nothing in common.</p>
                <p class="text-dim text-[11px]">
                    {{ result.only_list }} only in {{ list.name }}, {{ result.only_other }} only in
                    {{ result.other.name }}
                </p>
                <button
                    type="button"
                    class="text-dim ml-auto text-xs hover:text-white"
                    @click="result = null"
                >
                    Another list
                </button>
            </div>
            <div
                v-if="result.items.length"
                class="text-dim mb-1 flex items-center gap-3 text-[11px]"
            >
                <span class="flex-1">Biggest disagreements first</span>
                <span class="w-24 truncate text-center">{{ ownerOf(result.list) }}</span>
                <span class="w-24 truncate text-center">{{ ownerOf(result.other) }}</span>
            </div>
            <ul class="divide-border divide-y">
                <li
                    v-for="d in result.items"
                    :key="d.item.id"
                    class="flex items-center gap-3 py-1.5"
                >
                    <img
                        v-if="rankedItemImage(d.item)"
                        loading="lazy"
                        :src="rankedItemImage(d.item)!"
                        alt=""
                        class="h-8 w-12 shrink-0 rounded object-cover"
                    />
                    <NuxtLink
                        :to="rankedItemLink(d.item)"
                        class="hover:text-lava min-w-0 flex-1 truncate text-xs text-white"
                    >
                        {{ d.item.name || 'Untitled' }}
                    </NuxtLink>
                    <span class="w-24 text-center"><TierListsTierChip :tier="d.tier" /></span>
                    <span class="w-24 text-center"><TierListsTierChip :tier="d.other_tier" /></span>
                </li>
            </ul>
        </template>
        <p v-else-if="others?.length === 0" class="text-dim py-8 text-center text-xs">
            No other list of {{ rankedTypeInfo(list.item_type).unit }} to compare with.
        </p>
        <div v-else class="space-y-1">
            <button
                v-for="o in others ?? []"
                :key="o.uuid"
                type="button"
                class="flex w-full items-center gap-3 rounded-md px-2 py-2 text-left text-xs
                    hover:bg-white/5"
                @click="compare(o)"
            >
                <span class="min-w-0 flex-1 truncate text-white">{{ o.name }}</span>
                <span class="text-dim shrink-0">
                    {{ ownerOf(o) }} &middot; {{ rankedCount(o.item_count, o.item_type) }}
                </span>
            </button>
        </div>
    </DuelsModal>
</template>
