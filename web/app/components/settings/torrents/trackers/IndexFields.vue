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
</script>

<template>
    <div class="divide-border divide-y">
        <SettingsNumber
            v-model="props.form.interval_seconds"
            label="Pause between requests"
            hint="The longer, the safer for the account. Searches and pages you open go first."
            unit="s"
            :min="1"
            :max="600"
            :step="0.5"
        />
        <SettingsSwitch
            v-model="props.form.index_enabled"
            label="Local index"
            hint="Off, there is no crawl and every search is sent live to the tracker: slower, page by page."
        />
        <SettingsNumber
            v-model="props.form.refresh_minutes"
            label="Refresh every"
            hint="How often the newest torrents are read."
            unit="min"
            :min="5"
            :max="10080"
            :disabled="!form.index_enabled"
        />
        <SettingsSelect
            v-model="props.form.details_mode"
            label="Read details of"
            hint="Tags, full description and pictures. All reads the page of every torrent: it takes weeks, and a tracker may suspend the account for it."
            :options="detailsModes"
            :disabled="!form.index_enabled"
        />
        <SettingsNumber
            v-model="props.form.resync_days"
            label="Full re-read every"
            hint="Finds the removed torrents and updates the seeders. 0 for never."
            unit="days"
            :min="0"
            :max="365"
            :disabled="!form.index_enabled"
        />
    </div>
</template>
