<script setup lang="ts">
// Seeding time against the minimum (hit-and-run) and the maximum, ratio against the target.
import type { TorrentSeedingView } from '~/types/torrentSeeding';

const props = defineProps<{ view: TorrentSeedingView }>();

const bars = computed(() => {
    const v = props.view;
    const out = [
        {
            label: 'Seeding time',
            value: formatSeedDuration(v.seeding_time),
            target:
                v.min_seeding_time > 0
                    ? `minimum ${formatSeedDuration(v.min_seeding_time)}`
                    : 'no minimum',
            fraction: progressToward(v.seeding_time, v.min_seeding_time),
            done: v.hnr_remaining <= 0,
            note:
                v.hnr_remaining > 0 ? `${formatSeedDuration(v.hnr_remaining)} left` : 'minimum met',
        },
        {
            label: 'Ratio',
            value: formatRatio(v.ratio),
            target: v.target_ratio > 0 ? `target ${v.target_ratio}` : 'no target',
            fraction: progressToward(v.ratio, v.target_ratio),
            done: v.target_ratio <= 0 || v.ratio >= v.target_ratio,
            note:
                v.target_ratio > 0 && v.ratio < v.target_ratio ? 'below the target' : 'target met',
        },
    ];
    if (v.max_seeding_time) {
        out.push({
            label: 'Maximum seeding time',
            value: formatSeedDuration(v.seeding_time),
            target: formatSeedDuration(v.max_seeding_time),
            fraction: progressToward(v.seeding_time, v.max_seeding_time),
            done: v.seeding_time >= v.max_seeding_time,
            note: v.seeding_time >= v.max_seeding_time ? 'reached' : 'not reached',
        });
    }
    return out;
});
</script>

<template>
    <div class="grid gap-3 md:grid-cols-3">
        <div v-for="b in bars" :key="b.label">
            <div class="flex items-baseline justify-between gap-2 text-[11px]">
                <span class="text-dim">{{ b.label }}</span>
                <span class="text-white tabular-nums">{{ b.value }}</span>
            </div>
            <div class="mt-1 h-1.5 overflow-hidden rounded-full bg-white/5">
                <div
                    class="h-full rounded-full"
                    :class="b.done ? 'bg-emerald' : 'bg-amber-400'"
                    :style="{ width: `${Math.round(b.fraction * 100)}%` }"
                />
            </div>
            <div class="text-dim mt-0.5 flex justify-between text-[10px]">
                <span>{{ b.target }}</span>
                <span :class="b.done ? 'text-emerald' : 'text-amber-400'">{{ b.note }}</span>
            </div>
        </div>
    </div>
</template>
