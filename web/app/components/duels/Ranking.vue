<script setup lang="ts">
import type { RankingPage, RankedType } from '~/types/duels';

// The personal ranking of a type (docs/DUELS.md): the items with enough duels and their rank,
// then, when asked, those still uncertain, without a rank. Leads to the star ratings
// conversion, the hidden items and a new tier list.
const type = defineModel<RankedType>('type', { required: true });

const api = useApiDuels();
const store = useDuelsStore();
const LIMIT = 50;

const page = ref(1);
const reliableOnly = ref(true);
const data = ref<RankingPage | null>(null);
const loading = ref(false);
const error = ref('');
const ratingsOpen = ref(false);
const hiddenOpen = ref(false);
const minDuels = computed(() => store.config?.reliable_min_duels ?? 5);
const total = computed(() =>
    data.value ? (reliableOnly.value ? data.value.reliable_total : data.value.total) : 0,
);

let seq = 0;
async function load() {
    const mine = ++seq;
    loading.value = true;
    error.value = '';
    try {
        const res = await api.fetchRanking(type.value, page.value, LIMIT, reliableOnly.value);
        if (mine !== seq) return;
        data.value = res;
    } catch (e) {
        if (mine === seq) error.value = e instanceof Error ? e.message : 'Failed to load';
    } finally {
        if (mine === seq) loading.value = false;
    }
}
watch([type, reliableOnly], () => {
    data.value = null;
    if (page.value === 1) void load();
    else page.value = 1;
});
watch(page, load);
onMounted(load);

const button = `border-border bg-panel text-dim hover:border-border-hover inline-flex items-center
    gap-1.5 rounded-lg border px-3 py-1.5 text-xs font-medium transition-colors hover:text-white
    disabled:opacity-40`;
</script>

<template>
    <div class="space-y-4">
        <div class="flex flex-wrap items-center gap-2">
            <DuelsTypeTabs v-model="type" />
            <div class="ml-auto flex flex-wrap items-center gap-2">
                <NuxtLink
                    v-if="store.canCreateTierLists && (data?.reliable_total ?? 0) > 0"
                    :to="{ path: '/tier-lists', query: { create: type, source: 'ranked' } }"
                    :class="button"
                >
                    <Icon name="heroicons:bars-3-bottom-left" size="14" />
                    Make a tier list
                </NuxtLink>
                <button
                    v-if="type !== 'marker'"
                    type="button"
                    :class="button"
                    :disabled="!data?.reliable_total"
                    @click="ratingsOpen = true"
                >
                    <Icon name="heroicons:star" size="14" />
                    Turn into ratings
                </button>
                <button type="button" :class="button" @click="hiddenOpen = true">
                    <Icon name="heroicons:eye-slash" size="14" />
                    Hidden
                </button>
            </div>
        </div>
        <div class="text-dim flex flex-wrap items-center gap-x-4 gap-y-2 text-xs">
            <span v-if="data">
                {{ data.reliable_total }} ranked, {{ data.total - data.reliable_total }} still
                uncertain
            </span>
            <label class="flex items-center gap-2">
                <UiToggle
                    :model-value="!reliableOnly"
                    @update:model-value="reliableOnly = !$event"
                />
                Show the uncertain ones
            </label>
        </div>

        <UiErrorAlert v-if="error" :message="error" />
        <div v-else-if="!data && loading" class="flex justify-center py-16">
            <LoadingSpinner label="Loading..." />
        </div>
        <div
            v-else-if="data && data.items.length === 0"
            class="border-border text-dim rounded-xl border border-dashed px-4 py-12 text-center
                text-xs"
        >
            <template v-if="data.total > 0">
                No reliable rank yet: an item needs at least {{ minDuels }} duels and a settled
                rating.
            </template>
            <template v-else>No duel yet for this type.</template>
        </div>
        <ol
            v-else-if="data"
            class="divide-border border-border divide-y overflow-hidden rounded-xl border"
            :class="{ 'opacity-60': loading }"
        >
            <DuelsRankingRow
                v-for="entry in data.items"
                :key="entry.item.id"
                :entry="entry"
                :min-duels="minDuels"
            />
        </ol>
        <Pagination v-if="total > LIMIT" v-model="page" :total="total" :limit="LIMIT" />

        <DuelsRatingsModal
            v-if="ratingsOpen"
            :type="type"
            :ranked="data?.reliable_total ?? 0"
            @close="ratingsOpen = false"
        />
        <DuelsHiddenModal v-if="hiddenOpen" :type="type" @close="hiddenOpen = false" />
    </div>
</template>
