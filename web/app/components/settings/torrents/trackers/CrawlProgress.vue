<script setup lang="ts">
// What the crawl of an account does: activity, refreshes, the full read progress (indexed of
// the tracker's total, pages), details read and queued, the last error.
import type { TrackerAccountView } from '~/types/trackerIndex';

const props = defineProps<{ account: TrackerAccountView }>();

const crawl = computed(() => props.account.crawl);
const stats = computed(() => props.account.stats);
const progress = computed(() => trackerCrawlProgress(props.account));
const n = (v: number | undefined) => (v ?? 0).toLocaleString('en-US');
</script>

<template>
    <div class="space-y-3">
        <div v-if="!account.index_enabled" class="text-dim text-[11px]">
            The local index is off: searches go live to the tracker.
            <template v-if="stats && stats.torrents > 0">
                {{ n(stats.torrents) }} torrents are still in the index.
            </template>
        </div>
        <template v-else>
            <div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px]">
                <span class="flex items-center gap-1.5 text-white">
                    <span
                        class="h-1.5 w-1.5 rounded-full"
                        :class="
                            crawl?.paused
                                ? 'bg-amber-400'
                                : crawl?.running
                                  ? 'bg-emerald'
                                  : 'bg-border'
                        "
                    />
                    {{ crawl?.paused ? 'Paused' : crawl?.activity || 'Not running' }}
                </span>
                <span v-if="crawl?.last_refresh_at" class="text-dim">
                    Last refresh <NuxtTime :datetime="crawl.last_refresh_at" relative /> ({{
                        crawl.last_refresh_new
                    }}
                    new)
                </span>
                <span v-if="crawl?.next_refresh_at" class="text-dim">
                    · next <NuxtTime :datetime="crawl.next_refresh_at" relative />
                </span>
            </div>
            <div class="space-y-1">
                <div class="text-dim flex justify-between text-[11px]">
                    <span>
                        {{ crawl?.backfill_done ? 'Full read done' : 'Full read' }}:
                        {{ n(progress.indexed) }}
                        <template v-if="progress.total">of {{ n(progress.total) }}</template>
                        torrents · {{ n(crawl?.backfill_pages) }} pages
                    </span>
                    <span v-if="progress.percent !== null" class="tabular-nums">
                        {{ progress.percent }}%
                    </span>
                </div>
                <div class="bg-border h-1.5 overflow-hidden rounded-full">
                    <div
                        class="h-full rounded-full transition-all"
                        :class="crawl?.backfill_done ? 'bg-emerald' : 'bg-lava'"
                        :style="{ width: `${progress.percent ?? 0}%` }"
                    />
                </div>
                <p class="text-dim text-[11px]">
                    {{ n(stats?.with_details) }} with details ·
                    {{ n(stats?.details_queued) }} details queued ·
                    {{ n(stats?.excluded) }} excluded
                </p>
            </div>
            <p v-if="crawl?.last_error" class="text-lava text-[11px]">
                {{ crawl.last_error }}
                <template v-if="crawl.last_error_at">
                    (<NuxtTime :datetime="crawl.last_error_at" relative />)
                </template>
            </p>
        </template>
    </div>
</template>
