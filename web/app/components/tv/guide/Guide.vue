<script setup lang="ts">
import type { TvChannel, TvEntry, TvGuideResponse } from '~/types/tv';

// TV guide (docs/TV_CHANNELS.md): one row per channel, time from left to right. The whole range
// scrolls sideways under the column of the channels; only the programmes near the visible part
// are in the page (a channel of short videos has hundreds of them).
defineProps<{ currentId: number | null }>();

const emit = defineEmits<{ tune: [channel: TvChannel] }>();

const PX_PER_MINUTE = 5;
const LEAD_MS = 30 * 60_000;

const tv = useTvStore();
const guide = shallowRef<TvGuideResponse | null>(null);
const loading = ref(false);
const error = ref('');
/** Start asked for, null: now */
const from = ref<number | null>(null);
const selected = shallowRef<{ channel: TvChannel; entry: TvEntry } | null>(null);

const viewers = computed(() => new Map(tv.channels.map((c) => [c.id, c.viewers ?? null])));
const hours = computed(() => tv.status?.guide_hours ?? 12);
const start = computed(() => (guide.value ? new Date(guide.value.from).getTime() : 0));
const end = computed(() => (guide.value ? new Date(guide.value.to).getTime() : 0));
const width = computed(() => ((end.value - start.value) / 60_000) * PX_PER_MINUTE);
const ticks = computed(() => guideTicks(start.value, end.value));
const xOf = (time: number) => ((time - start.value) / 60_000) * PX_PER_MINUTE;
const nowX = computed(() => (tv.time >= start.value && tv.time < end.value ? xOf(tv.time) : null));

// The rows only show which programmes are over or on: they get the last time one started or
// ended, not the clock, which would render every row again each second
const boundaries = computed(() => guideBoundaries(guide.value?.channels ?? []));
const shownAt = computed(() => lastBoundary(boundaries.value, tv.time));

const scrollEl = ref<HTMLElement | null>(null);
const view = ref({ left: 0, right: 2000 });
const readView = () => {
    const el = scrollEl.value;
    if (!el) return;
    // By steps: scrolling renders the rows again once in a while, not at each pixel
    const left = Math.floor(el.scrollLeft / 300) * 300 - 300;
    const right = left + Math.ceil(el.clientWidth / 300) * 300 + 900;
    if (left !== view.value.left || right !== view.value.right) view.value = { left, right };
};

const lead = () => Math.floor((tv.now() - LEAD_MS) / GUIDE_TICK_MS) * GUIDE_TICK_MS;

// Brings the present to the left, or the start of a later range. Kept for later while the guide
// is hidden (small screens show it in a tab)
let toPlace = false;
const place = () => {
    const el = scrollEl.value;
    if (toPlace && el && el.clientWidth > 0) {
        toPlace = false;
        el.scrollLeft = from.value === null ? Math.max(0, xOf(tv.now()) - 40) : 0;
    }
    readView();
};

let seq = 0;
let loadedAt = 0;
async function load(scrollToNow = false) {
    if (!tv.enabled || !tv.status?.guide_enabled) return;
    const mine = ++seq;
    loading.value = true;
    try {
        const res = await useApiTv().fetchTvGuide(new Date(from.value ?? lead()), hours.value);
        if (mine !== seq) return;
        tv.noteClock(res.clock);
        guide.value = res.data;
        error.value = '';
        loadedAt = Date.now();
        toPlace ||= scrollToNow;
        await nextTick();
        place();
    } catch (e) {
        if (mine === seq)
            error.value = e instanceof Error ? e.message : 'The guide could not be loaded';
    } finally {
        if (mine === seq) loading.value = false;
    }
}

const lastStart = computed(() => tv.time + (tv.status?.horizon_hours ?? 0) * 3_600_000);
const canLater = computed(() => end.value > 0 && end.value < lastStart.value);
const later = () => {
    from.value = end.value;
    void load(true);
};
const backToNow = () => {
    from.value = null;
    void load(true);
};

// The range moves on with the time
watch(
    () => Math.floor(tv.time / GUIDE_TICK_MS),
    () => {
        if (from.value === null && loadedAt > 0) void load();
    },
);
watch(
    () => tv.version,
    () => void load(),
);

let observer: ResizeObserver | null = null;
watch(scrollEl, (el) => {
    observer?.disconnect();
    observer = null;
    if (!el) return;
    observer = new ResizeObserver(place);
    observer.observe(el);
});
onMounted(() => void load(true));
onBeforeUnmount(() => {
    seq++;
    observer?.disconnect();
});

const day = computed(() =>
    guide.value
        ? new Date(start.value).toLocaleDateString([], {
              weekday: 'long',
              day: 'numeric',
              month: 'long',
          })
        : '',
);
</script>

<template>
    <section aria-label="TV guide" class="space-y-2">
        <div class="flex items-center gap-2">
            <h2 class="text-sm font-semibold text-white">Guide</h2>
            <span class="text-dim text-xs">{{ day }}</span>
            <LoadingSpinner v-if="loading && !guide" class="ml-2" />
            <div class="ml-auto flex gap-1.5">
                <button
                    v-if="from !== null"
                    type="button"
                    class="border-border hover:border-border-hover rounded-lg border px-2.5 py-1
                        text-xs text-white/80 hover:text-white"
                    @click="backToNow"
                >
                    Now
                </button>
                <button
                    v-if="canLater"
                    type="button"
                    class="border-border hover:border-border-hover flex items-center gap-1
                        rounded-lg border px-2.5 py-1 text-xs text-white/80 hover:text-white"
                    @click="later"
                >
                    Later
                    <Icon name="heroicons:chevron-right" size="13" />
                </button>
            </div>
        </div>
        <ErrorAlert v-if="error" :message="error" />

        <div
            v-if="guide && guide.channels.length"
            ref="scrollEl"
            class="border-border bg-surface relative overflow-x-auto overscroll-x-contain rounded-xl
                border"
            @scroll.passive="readView"
        >
            <div class="relative" :style="{ width: `calc(var(--tv-guide-col) + ${width}px)` }">
                <div class="border-border flex h-7 border-b">
                    <div
                        class="bg-surface border-border sticky left-0 z-20 w-[var(--tv-guide-col)]
                            shrink-0 border-r"
                    />
                    <div class="relative flex-1">
                        <span
                            v-for="t in ticks"
                            :key="t"
                            class="text-dim border-border absolute inset-y-0 flex items-center
                                border-l pl-1.5 text-[11px] tabular-nums"
                            :style="{ left: `${xOf(t)}px` }"
                        >
                            {{ formatAirTime(t) }}
                        </span>
                    </div>
                </div>
                <TvGuideRow
                    v-for="c in guide.channels"
                    :key="c.id"
                    :channel="c"
                    :from="start"
                    :to="end"
                    :px-per-minute="PX_PER_MINUTE"
                    :view="view"
                    :now="shownAt"
                    :current="c.id === currentId"
                    :viewers="viewers.get(c.id) ?? null"
                    :selected="selected?.channel.id === c.id ? selected.entry : null"
                    @tune="emit('tune', c)"
                    @select="selected = { channel: c, entry: $event }"
                />
                <div
                    v-if="nowX !== null"
                    class="bg-lava pointer-events-none absolute inset-y-0 z-10 w-px"
                    :style="{ left: `calc(var(--tv-guide-col) + ${nowX}px)` }"
                />
            </div>
        </div>

        <TvGuideProgramme
            v-if="selected"
            :channel="selected.channel"
            :entry="selected.entry"
            :now="tv.time"
            @tune="emit('tune', selected.channel)"
            @close="selected = null"
        />
    </section>
</template>

<style scoped>
section {
    --tv-guide-col: 3.5rem;
}

@media (min-width: 640px) {
    section {
        --tv-guide-col: 11rem;
    }
}
</style>
