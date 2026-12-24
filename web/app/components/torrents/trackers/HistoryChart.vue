<script setup lang="ts">
// Line chart of a tracker metric over the days (hand-drawn SVG like the other charts of the
// app, themeable colors): one line per tracker, a legend, a hover readout of the nearest day.
import type { ChartSeries } from '~/utils/torrentSeeding';

const props = defineProps<{
    series: ChartSeries[];
    format: (v: number) => string;
    height?: number;
}>();

const COLORS = [
    'var(--color-lava)',
    'var(--color-emerald)',
    'var(--color-amber-400)',
    'var(--color-sky-400)',
    'var(--color-muted)',
];
const color = (i: number) => COLORS[i % COLORS.length];

const container = ref<HTMLDivElement | null>(null);
const width = ref(600);
const h = computed(() => props.height ?? 140);
const pad = { top: 8, right: 8, bottom: 18, left: 48 };
const hover = ref<string | null>(null);

const days = computed(() => {
    const set = new Set<string>();
    for (const s of props.series) for (const p of s.points) set.add(p.x);
    return [...set].sort();
});
const yMax = computed(() => {
    let m = 0;
    for (const s of props.series) for (const p of s.points) m = Math.max(m, p.y);
    return m > 0 ? m * 1.1 : 1;
});
const innerW = computed(() => Math.max(1, width.value - pad.left - pad.right));
const innerH = computed(() => h.value - pad.top - pad.bottom);
const xOf = (day: string) => {
    const n = days.value.length;
    const i = days.value.indexOf(day);
    return pad.left + (n <= 1 ? innerW.value / 2 : (i / (n - 1)) * innerW.value);
};
const yOf = (v: number) => pad.top + innerH.value - (v / yMax.value) * innerH.value;

const paths = computed(() =>
    props.series.map((s, i) => ({
        key: s.key,
        color: color(i),
        d: s.points
            .map((p, j) => `${j === 0 ? 'M' : 'L'}${xOf(p.x).toFixed(1)},${yOf(p.y).toFixed(1)}`)
            .join(' '),
        single: s.points.length === 1 ? s.points[0] : null,
    })),
);
const ticks = computed(() =>
    [0, 0.5, 1].map((f) => ({ y: yOf(yMax.value * f), v: yMax.value * f })),
);

const hoverValues = computed(() => {
    const day = hover.value;
    if (!day) return [];
    return props.series
        .map((s, i) => ({ label: s.label, color: color(i), p: s.points.find((p) => p.x === day) }))
        .filter((v) => v.p);
});

function onMove(e: MouseEvent) {
    const rect = container.value?.getBoundingClientRect();
    if (!rect || days.value.length === 0) return;
    const x = e.clientX - rect.left - pad.left;
    const n = days.value.length;
    const i = n <= 1 ? 0 : Math.round((x / innerW.value) * (n - 1));
    hover.value = days.value[Math.max(0, Math.min(n - 1, i))] ?? null;
}

const { formatDate } = useDateFormatter();

onMounted(() => {
    if (!container.value) return;
    width.value = container.value.clientWidth;
    const observer = new ResizeObserver((entries) => {
        for (const entry of entries) width.value = entry.contentRect.width;
    });
    observer.observe(container.value);
    onUnmounted(() => observer.disconnect());
});
</script>

<template>
    <div ref="container" class="relative w-full">
        <div
            v-if="days.length === 0"
            class="border-border text-dim flex items-center justify-center rounded-lg border
                border-dashed text-xs"
            :style="{ height: h + 'px' }"
        >
            No history yet (one point per day)
        </div>
        <template v-else>
            <svg
                :width="width"
                :height="h"
                class="block"
                @mousemove="onMove"
                @mouseleave="hover = null"
            >
                <g v-for="t in ticks" :key="t.y">
                    <line
                        :x1="pad.left"
                        :x2="width - pad.right"
                        :y1="t.y"
                        :y2="t.y"
                        stroke="var(--color-border)"
                    />
                    <text
                        :x="pad.left - 6"
                        :y="t.y + 3"
                        text-anchor="end"
                        class="text-[9px]"
                        style="fill: var(--color-dim)"
                    >
                        {{ format(t.v) }}
                    </text>
                </g>
                <text :x="pad.left" :y="h - 4" class="text-[9px]" style="fill: var(--color-dim)">
                    {{ formatDate(days[0]!, { utc: true }) }}
                </text>
                <text
                    :x="width - pad.right"
                    :y="h - 4"
                    text-anchor="end"
                    class="text-[9px]"
                    style="fill: var(--color-dim)"
                >
                    {{ formatDate(days[days.length - 1]!, { utc: true }) }}
                </text>
                <line
                    v-if="hover"
                    :x1="xOf(hover)"
                    :x2="xOf(hover)"
                    :y1="pad.top"
                    :y2="pad.top + innerH"
                    stroke="var(--color-border-hover)"
                />
                <g v-for="p in paths" :key="p.key">
                    <path :d="p.d" fill="none" :stroke="p.color" stroke-width="1.5" />
                    <circle
                        v-if="p.single"
                        :cx="xOf(p.single.x)"
                        :cy="yOf(p.single.y)"
                        r="2.5"
                        :fill="p.color"
                    />
                </g>
            </svg>
            <div
                v-if="hover && hoverValues.length"
                class="bg-panel border-border pointer-events-none absolute top-0 right-2 z-10
                    rounded-md border px-2 py-1 shadow-lg"
            >
                <p class="text-dim text-[9px]">{{ formatDate(hover, { utc: true }) }}</p>
                <p
                    v-for="v in hoverValues"
                    :key="v.label"
                    class="flex items-center gap-1.5 text-[10px] text-white tabular-nums"
                >
                    <span class="h-1.5 w-1.5 rounded-full" :style="{ background: v.color }" />
                    {{ v.label }}: {{ format(v.p!.y) }}
                </p>
            </div>
            <div class="mt-1 flex flex-wrap gap-3">
                <span
                    v-for="(s, i) in series"
                    :key="s.key"
                    class="text-dim flex items-center gap-1.5 text-[10px]"
                >
                    <span class="h-0.5 w-3 rounded" :style="{ background: color(i) }" />
                    {{ s.label }}
                </span>
            </div>
        </template>
    </div>
</template>
