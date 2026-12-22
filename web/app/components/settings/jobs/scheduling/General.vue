<script setup lang="ts">
import type { JobScheduleConfig } from '~/types/jobs';

const config = defineModel<JobScheduleConfig>({ required: true });

const browserTimezone = Intl.DateTimeFormat().resolvedOptions().timeZone;

const timezones = computed<string[]>(() => {
    const intl = Intl as unknown as { supportedValuesOf?: (key: string) => string[] };
    const list = intl.supportedValuesOf ? intl.supportedValuesOf('timeZone') : [];
    return list.includes('UTC') ? list : ['UTC', ...list];
});

const crossesMidnight = computed(
    () => config.value.quiet_hours_end < config.value.quiet_hours_start,
);
</script>

<template>
    <SettingsSection title="When jobs run">
        <SettingsRow
            label="Time zone"
            hint="The clock of the quiet hours and of the time windows."
            for="job-schedule-timezone"
        >
            <div class="flex max-w-full flex-wrap items-center gap-2 sm:justify-end">
                <button
                    v-if="browserTimezone && config.timezone !== browserTimezone"
                    type="button"
                    class="settings-button"
                    @click="config.timezone = browserTimezone"
                >
                    Use {{ browserTimezone }}
                </button>
                <input
                    id="job-schedule-timezone"
                    v-model.trim="config.timezone"
                    list="job-schedule-timezones"
                    placeholder="UTC"
                    class="settings-input w-56 max-w-full"
                />
                <datalist id="job-schedule-timezones">
                    <option v-for="tz in timezones" :key="tz" :value="tz" />
                </datalist>
            </div>
        </SettingsRow>
        <SettingsRow
            label="Quiet hours"
            :hint="`When nobody watches: each kind of job can use more workers then.${crossesMidnight ? ' Ends the next day.' : ''}`"
        >
            <input
                v-model="config.quiet_hours_start"
                type="time"
                aria-label="Start of the quiet hours"
                class="settings-input"
            />
            <span class="text-dim text-[13px]">to</span>
            <input
                v-model="config.quiet_hours_end"
                type="time"
                aria-label="End of the quiet hours"
                class="settings-input"
            />
        </SettingsRow>
        <SettingsNumber
            v-model="config.max_concurrent_jobs"
            label="Jobs at once"
            hint="All kinds together. Then the highest priority gets the next free place. 0 is no limit."
            :min="0"
            :max="256"
            unit="jobs"
        />
        <SettingsSwitch
            v-model="config.new_scenes_first"
            label="New videos first"
            hint="Their jobs go before the older ones of the same kind."
        />
        <SettingsNumber
            v-if="config.new_scenes_first"
            v-model="config.new_scenes_window_hours"
            label="A video is new for"
            hint="Counted from the date it was created, also for the imported ones."
            :min="1"
            :max="720"
            unit="hours"
        />
    </SettingsSection>
</template>
