<script setup lang="ts">
import type { JobScheduleConfig, JobScheduleStatus } from '~/types/jobs';

const { fetchJobSchedule, updateJobSchedule } = useApiJobs();

const status = ref<JobScheduleStatus | null>(null);

// Only the effective state is refreshed: the form keeps the changes not saved yet
const refreshStatus = async () => {
    try {
        status.value = (await fetchJobSchedule()).status;
    } catch {
        // keep the last known state
    }
};

let timer: ReturnType<typeof setInterval> | undefined;
let afterSaveTimer: ReturnType<typeof setTimeout> | undefined;

const { form, loadError } = useSettingsObject<JobScheduleConfig>({
    load: async () => {
        const res = await fetchJobSchedule();
        status.value = res.status;
        return res.config;
    },
    save: async (value) => {
        const res = await updateJobSchedule(value);
        status.value = res.status;
        return res.config;
    },
    // The feeder applies the pool sizes on its next tick
    afterSave: () => {
        clearTimeout(afterSaveTimer);
        afterSaveTimer = setTimeout(refreshStatus, 3000);
    },
});

// Phases with a worker pool (fingerprint only with duplicate detection)
const visiblePhases = computed(() => status.value?.phases.map((p) => p.phase) ?? []);
const configuredWorkers = computed(() =>
    Object.fromEntries((status.value?.phases ?? []).map((p) => [p.phase, p.configured_workers])),
);

onMounted(() => (timer = setInterval(refreshStatus, 15000)));
onUnmounted(() => {
    clearInterval(timer);
    clearTimeout(afterSaveTimer);
});
</script>

<template>
    <SettingsNotice v-if="loadError" tone="error" :message="loadError" />
    <SettingsLoading v-else-if="!form" :rows="6" />
    <div v-else class="space-y-9">
        <SettingsJobsSchedulingStatus v-if="status" :status="status" />
        <SettingsJobsSchedulingGeneral v-model="form" />
        <SettingsJobsSchedulingPhases
            v-model="form.phases"
            :visible-phases="visiblePhases"
            :configured-workers="configuredWorkers"
        />
    </div>
</template>
