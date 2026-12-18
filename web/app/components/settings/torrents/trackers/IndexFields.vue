<script setup lang="ts">
// Index settings of an account: index on (off = live search), pause between requests, refresh
// interval, details reading and full re-read.
import type { TrackerDetailsMode, TrackerIndexForm } from '~/types/trackerIndex';

const props = defineProps<{ form: TrackerIndexForm }>();

const detailsModes: { value: TrackerDetailsMode; label: string }[] = [
    { value: 'off', label: 'Off' },
    { value: 'new', label: 'New torrents' },
    { value: 'all', label: 'All (weeks)' },
];

const input =
    'border-border bg-surface focus:border-lava/40 w-full rounded-md border px-2.5 py-1.5 text-xs text-white outline-none';
</script>

<template>
    <div class="space-y-3">
        <div class="flex items-start justify-between gap-3">
            <div>
                <p class="text-xs text-white">Local index</p>
                <p class="text-dim text-[11px]">
                    Off: no crawl, every search is sent live to the tracker (slower, page by page).
                </p>
            </div>
            <UiToggle v-model="props.form.index_enabled" />
        </div>
        <div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <label
                class="text-dim text-[11px]"
                title="Pause of the crawl between two requests. Searches and details you open go first."
            >
                Pause between requests (s)
                <input
                    v-model.number="props.form.interval_seconds"
                    type="number"
                    min="1"
                    max="600"
                    step="0.5"
                    :class="input"
                />
            </label>
            <label class="text-dim text-[11px]" title="How often the newest torrents are read">
                Refresh every (minutes)
                <input
                    v-model.number="props.form.refresh_minutes"
                    type="number"
                    min="5"
                    max="10080"
                    :class="input"
                    :disabled="!form.index_enabled"
                />
            </label>
            <label
                class="text-dim text-[11px]"
                title="The details page brings the tags, the full description and the pictures. All reads every torrent: weeks at 3 s."
            >
                Read details of
                <select
                    v-model="props.form.details_mode"
                    :class="input"
                    :disabled="!form.index_enabled"
                >
                    <option
                        v-for="m in detailsModes"
                        :key="m.value"
                        :value="m.value"
                        class="bg-panel"
                    >
                        {{ m.label }}
                    </option>
                </select>
            </label>
            <label
                class="text-dim text-[11px]"
                title="Read the whole list again after this many days (seeders, removed torrents). 0 = never."
            >
                Full re-read every (days)
                <input
                    v-model.number="props.form.resync_days"
                    type="number"
                    min="0"
                    max="365"
                    :class="input"
                    :disabled="!form.index_enabled"
                />
            </label>
        </div>
    </div>
</template>
