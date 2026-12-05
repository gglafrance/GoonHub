<script setup lang="ts">
import type { WatchHistoryEntry, DateGroup, ChartActivityCount } from '~/types/watch';

const { containerClass } = useContentWidth();
const { getUserWatchHistoryByDateRange, getUserWatchHistoryByTimeRange } = useApiScenes();
const { formatDate } = useDateFormatter();

useHead({ title: 'Watch History' });

useSeoMeta({
    title: 'Watch History',
    ogTitle: 'Watch History - GoonHub',
    description: 'Your recently watched scenes',
    ogDescription: 'Your recently watched scenes',
});

// Range kept in the URL (`days`, `mode`, `since`, `until`): Back from a scene, a reload or a
// shared link show the same period
const rangeDays = useUrlQueryRef('days', 30, (raw) => {
    const n = Number(raw);
    return Number.isInteger(n) && n >= 0 ? n : undefined;
});
const rangeMode = useUrlQueryRef<'preset' | 'custom'>('mode', 'preset', (raw) =>
    raw === 'custom' ? 'custom' : undefined,
);
const customSince = useUrlString('since');
const customUntil = useUrlString('until');
// Replaced as a whole, never mutated: no deep reactivity on the up to 2000 entries
const entries = shallowRef<WatchHistoryEntry[]>([]);
// the user's ratings / likes / jizz counts of the listed scenes, for the card badges
const cardData = shallowRef<HistoryCardData>({});
const isLoading = ref(true);

const totalScenes = computed(() => {
    const seen = new Set<number>();
    for (const e of entries.value) {
        if (e.scene) seen.add(e.scene.id);
    }
    return seen.size;
});

const formatDateLabel = (dateKey: string) => {
    const today = new Date();
    const todayKey =
        today.getFullYear() +
        '-' +
        String(today.getMonth() + 1).padStart(2, '0') +
        '-' +
        String(today.getDate()).padStart(2, '0');

    const yesterday = new Date(today);
    yesterday.setDate(yesterday.getDate() - 1);
    const yesterdayKey =
        yesterday.getFullYear() +
        '-' +
        String(yesterday.getMonth() + 1).padStart(2, '0') +
        '-' +
        String(yesterday.getDate()).padStart(2, '0');

    if (dateKey === todayKey) return 'Today';
    if (dateKey === yesterdayKey) return 'Yesterday';

    return formatDate(dateKey, { utc: true });
};

const dateGroups = computed<DateGroup[]>(() => {
    const groups = new Map<string, WatchHistoryEntry[]>();

    for (const entry of entries.value) {
        const d = new Date(entry.watch.watched_at);
        const key =
            d.getFullYear() +
            '-' +
            String(d.getMonth() + 1).padStart(2, '0') +
            '-' +
            String(d.getDate()).padStart(2, '0');

        if (!groups.has(key)) {
            groups.set(key, []);
        }
        groups.get(key)!.push(entry);
    }

    return Array.from(groups.entries()).map(([dateKey, groupEntries]) => ({
        dateKey,
        date: formatDateLabel(dateKey),
        entries: groupEntries,
    }));
});

// The cards render in order, in chunks (the first ones at once), and only the ones near the
// viewport stay mounted (HistoryLazyCard): the page is the same, without a long freeze and a
// huge DOM for a long history
provideNearViewport(1);
const cardCounts = computed(() =>
    dateGroups.value.map((g) => g.entries.filter((e) => e.scene).length),
);
const totalCards = computed(() => cardCounts.value.reduce((sum, n) => sum + n, 0));
const progressive = useProgressiveCount(totalCards, { initial: 48, chunk: 24 });
const groupLimits = computed(() => groupRenderLimits(cardCounts.value, progressive.limit.value));

const chartCounts = computed<ChartActivityCount[]>(() =>
    dateGroups.value.map((g) => ({ dateKey: g.dateKey, count: g.entries.length })),
);

const effectiveRangeDays = computed(() => {
    if (rangeMode.value === 'preset') return rangeDays.value;
    if (!customSince.value || !customUntil.value) return 0;
    const ms = new Date(customUntil.value).getTime() - new Date(customSince.value).getTime();
    return Math.max(0, Math.ceil(ms / (1000 * 60 * 60 * 24)));
});

const loadData = async () => {
    isLoading.value = true;
    try {
        if (rangeMode.value === 'custom' && customSince.value && customUntil.value) {
            const historyData = await getUserWatchHistoryByTimeRange(
                customSince.value,
                customUntil.value,
                2000,
            );
            entries.value = historyData.entries || [];
            cardData.value = historyCardData(historyData);
            progressive.reset();
        } else {
            const historyData = await getUserWatchHistoryByDateRange(rangeDays.value, 2000);
            entries.value = historyData.entries || [];
            cardData.value = historyCardData(historyData);
            progressive.reset();
        }
    } catch {
        entries.value = [];
        cardData.value = {};
    } finally {
        isLoading.value = false;
    }
};

const scrollToDate = async (dateKey: string) => {
    // a day not rendered yet: render the list down to it first
    const index = dateGroups.value.findIndex((g) => g.dateKey === dateKey);
    if (index >= 0 && groupLimits.value[index] === null) {
        progressive.ensure(groupOffset(cardCounts.value, index) + cardCounts.value[index]!);
        await nextTick();
    }
    const el = document.getElementById('date-' + dateKey);
    if (el) {
        el.scrollIntoView({ behavior: 'smooth' });
    }
};

watch(rangeDays, () => {
    if (rangeMode.value === 'preset') loadData();
});

watch(rangeMode, () => {
    if (rangeMode.value === 'preset') loadData();
});

watch([customSince, customUntil], () => {
    if (rangeMode.value === 'custom' && customSince.value && customUntil.value) {
        loadData();
    }
});

onMounted(() => {
    loadData();
});

definePageMeta({
    middleware: ['auth'],
});
</script>

<template>
    <div class="min-h-screen px-4 py-6 sm:px-5">
        <div :class="containerClass">
            <!-- Header -->
            <div class="mb-6 flex items-center justify-between">
                <div class="flex items-center gap-3">
                    <div
                        class="border-border bg-panel flex h-10 w-10 items-center justify-center
                            rounded-lg border"
                    >
                        <Icon name="heroicons:clock" size="20" class="text-lava" />
                    </div>
                    <div>
                        <h1 class="text-lg font-semibold text-white">Watch History</h1>
                        <p class="text-dim text-xs">Scenes you've watched</p>
                    </div>
                </div>
                <span
                    class="border-border bg-panel text-dim rounded-full border px-2.5 py-0.5
                        font-mono text-[11px]"
                >
                    {{ totalScenes }} scenes
                </span>
            </div>

            <!-- Range Selector -->
            <div class="mb-4">
                <HistoryRangeSelector
                    v-model="rangeDays"
                    v-model:mode="rangeMode"
                    v-model:custom-since="customSince"
                    v-model:custom-until="customUntil"
                />
            </div>

            <!-- Activity Chart -->
            <div class="border-border bg-panel mb-6 rounded-xl border p-3">
                <div class="text-dim mb-2 text-[11px] font-medium tracking-wider uppercase">
                    Activity
                </div>
                <HistoryActivityChart
                    :counts="chartCounts"
                    :range-days="effectiveRangeDays"
                    :is-loading="isLoading"
                    @bar-click="scrollToDate"
                />
            </div>

            <!-- Loading State -->
            <div
                v-if="isLoading && entries.length === 0"
                class="flex h-64 items-center justify-center"
            >
                <LoadingSpinner label="Loading history..." />
            </div>

            <!-- Empty State -->
            <HistoryEmptyState v-else-if="entries.length === 0" />

            <!-- Date-grouped History -->
            <div v-else class="space-y-8">
                <template v-for="(group, index) in dateGroups" :key="group.dateKey">
                    <HistoryDateSection
                        v-if="groupLimits[index] !== null"
                        :date-key="group.dateKey"
                        :date-label="group.date"
                        :entries="group.entries"
                        :entry-count="group.entries.length"
                        :card-data="cardData"
                        :limit="groupLimits[index] ?? undefined"
                    />
                </template>
            </div>
        </div>
    </div>
</template>
