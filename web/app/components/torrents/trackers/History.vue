<script setup lang="ts">
// History of the trackers (daily snapshots): a metric picker, the period and the chart.
import type { TrackerHistoryPoint } from '~/types/torrentSeeding';
import type { TrackerMetric } from '~/utils/torrentSeeding';

const props = defineProps<{ history: TrackerHistoryPoint[]; retentionDays: number }>();
const days = defineModel<number>('days', { required: true });

const { formatSize } = useFormatter();
const hasSizes = computed(() => props.history.some((p) => p.uploaded != null));
const metrics = computed(() => {
    const out: { id: TrackerMetric; label: string; format: (v: number) => string }[] = [
        { id: 'ratio', label: 'Ratio', format: (v) => v.toFixed(2) },
        { id: 'seeding', label: 'Seeding', format: (v) => String(Math.round(v)) },
        { id: 'hnr_risk', label: 'Hit-and-run risk', format: (v) => String(Math.round(v)) },
        { id: 'torrents', label: 'Torrents', format: (v) => String(Math.round(v)) },
    ];
    if (hasSizes.value) {
        out.splice(1, 0, { id: 'uploaded', label: 'Uploaded', format: (v) => formatSize(v) });
    }
    return out;
});
const metric = ref<TrackerMetric>('ratio');
const current = computed(
    () => metrics.value.find((m) => m.id === metric.value) ?? metrics.value[0]!,
);
const series = computed(() => trackerSeries(props.history, current.value.id));
const periods = computed(() => [30, 90, 365].filter((d) => d <= Math.max(30, props.retentionDays)));
</script>

<template>
    <section class="glass-panel space-y-3 p-4">
        <header class="flex flex-wrap items-center justify-between gap-2">
            <h2 class="text-sm font-semibold text-white">History</h2>
            <div class="flex flex-wrap gap-2">
                <div class="border-border flex rounded-md border">
                    <button
                        v-for="m in metrics"
                        :key="m.id"
                        type="button"
                        class="px-2 py-1 text-[11px]"
                        :class="
                            metric === m.id ? 'bg-lava/10 text-lava' : 'text-dim hover:text-white'
                        "
                        @click="metric = m.id"
                    >
                        {{ m.label }}
                    </button>
                </div>
                <div class="border-border flex rounded-md border">
                    <button
                        v-for="d in periods"
                        :key="d"
                        type="button"
                        class="px-2 py-1 text-[11px]"
                        :class="days === d ? 'bg-lava/10 text-lava' : 'text-dim hover:text-white'"
                        @click="days = d"
                    >
                        {{ d }}d
                    </button>
                </div>
            </div>
        </header>
        <TorrentsTrackersHistoryChart :series="series" :format="current.format" />
    </section>
</template>
