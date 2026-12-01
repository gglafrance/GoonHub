<script setup lang="ts">
// One tracker of the dashboard: counts, transfer totals and ratio (files:view_size), seeding
// time statistics, hit-and-run risk and issues, the announce URLs (torrents:trackers only).
import type { TrackerStats } from '~/types/torrentSeeding';

const props = defineProps<{ tracker: TrackerStats }>();

const { formatSize } = useFormatter();
const perms = useMyPermissions();
const tab = ref<'hnr' | 'issues'>(props.tracker.hnr_risk_count > 0 ? 'hnr' : 'issues');

const t = computed(() => props.tracker);
const stats = computed(() => {
    const out: { label: string; value: string; hint?: string }[] = [
        { label: 'Torrents', value: String(t.value.torrents) },
        { label: 'Seeding now', value: String(t.value.seeding) },
        { label: 'Stopped', value: String(t.value.stopped) },
        { label: 'Downloading', value: String(t.value.downloading) },
        {
            label: 'Ratio',
            value: t.value.ratio == null ? '-' : formatRatio(t.value.ratio),
            hint: 'Uploaded / downloaded of every torrent',
        },
        { label: 'Average ratio', value: formatRatio(t.value.average_ratio) },
    ];
    if (t.value.total_size != null)
        out.push({ label: 'Size', value: formatSize(t.value.total_size) });
    if (t.value.uploaded != null)
        out.push({ label: 'Uploaded', value: formatSize(t.value.uploaded) });
    if (t.value.downloaded != null)
        out.push({ label: 'Downloaded', value: formatSize(t.value.downloaded) });
    out.push(
        { label: 'Seeding time (avg)', value: formatSeedDuration(t.value.seeding_time_avg) },
        { label: 'Seeding time (median)', value: formatSeedDuration(t.value.seeding_time_median) },
        {
            label: 'Past the minimum',
            value: `${t.value.met_minimum} / ${t.value.complete}`,
            hint: 'Complete torrents past the minimum seeding time of their policy',
        },
    );
    return out;
});
</script>

<template>
    <section class="glass-panel space-y-4 p-4">
        <header class="flex flex-wrap items-start justify-between gap-2">
            <div class="min-w-0">
                <h2 class="truncate text-sm font-semibold text-white">
                    {{ t.tracker_host || '(no tracker)' }}
                </h2>
                <p class="text-dim mt-0.5 text-[11px]">
                    {{ t.policy.default ? 'Default policy' : 'Own policy' }}:
                    <template v-if="!t.policy.enabled">rotation off</template>
                    <template v-else>
                        minimum {{ formatMinutes(t.policy.min_seeding_minutes) }}, ratio
                        {{ t.policy.target_ratio || 'none' }}
                        <template v-if="t.policy.max_active">
                            , at most {{ t.policy.max_active }} seeding
                        </template>
                    </template>
                    <span v-if="t.managed"> . {{ t.managed }} managed by the rotation</span>
                </p>
            </div>
            <NuxtLink
                v-if="perms.has('torrents:policies')"
                to="/settings?tab=torrents&subtab=seeding"
                class="text-dim hover:text-lava text-[11px]"
            >
                Edit policies
            </NuxtLink>
        </header>

        <dl class="grid grid-cols-2 gap-x-4 gap-y-2 sm:grid-cols-3 lg:grid-cols-6">
            <div v-for="s in stats" :key="s.label" :title="s.hint">
                <dt class="text-dim text-[10px] tracking-wider uppercase">{{ s.label }}</dt>
                <dd class="text-sm font-medium text-white tabular-nums">{{ s.value }}</dd>
            </div>
        </dl>

        <div>
            <div class="border-border mb-2 flex gap-1 border-b">
                <button
                    v-for="b in [
                        { id: 'hnr', label: `Hit-and-run risk (${t.hnr_risk_count})` },
                        { id: 'issues', label: `Unregistered and errors (${t.issue_count})` },
                    ] as const"
                    :key="b.id"
                    type="button"
                    class="-mb-px border-b-2 px-2 py-1 text-[11px] font-medium"
                    :class="
                        tab === b.id
                            ? 'border-lava text-white'
                            : 'text-dim border-transparent hover:text-white'
                    "
                    @click="tab = b.id"
                >
                    {{ b.label }}
                </button>
            </div>
            <TorrentsTrackersTorrentList
                v-if="tab === 'hnr'"
                :items="t.hnr_risk"
                :total="t.hnr_risk_count"
                mode="hnr"
                empty="Every stopped torrent is past its minimum seeding time."
            />
            <TorrentsTrackersTorrentList
                v-else
                :items="t.issues"
                :total="t.issue_count"
                mode="issues"
                empty="No unregistered or errored torrent (messages are read from running torrents)."
            />
        </div>

        <details v-if="t.urls?.length" class="text-[11px]">
            <summary class="text-dim cursor-pointer hover:text-white">
                Announce URLs ({{ t.urls.length }}, contain passkeys)
            </summary>
            <ul class="mt-1 space-y-0.5">
                <li v-for="u in t.urls" :key="u" class="text-muted font-mono break-all">{{ u }}</li>
            </ul>
        </details>
    </section>
</template>
