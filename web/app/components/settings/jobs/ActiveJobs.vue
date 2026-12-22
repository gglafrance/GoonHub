<script setup lang="ts">
import type { JobHistory } from '~/types/jobs';

const props = defineProps<{
    activeJobs: JobHistory[];
}>();

const emit = defineEmits<{
    reload: [];
}>();

const { formatDuration, phaseLabel, phaseIcon } = useJobFormatting();
const { cancelJob } = useApiJobs();
const jobStatusStore = useJobStatusStore();

const cancellingJobId = ref<string | null>(null);
const expandedPhases = ref<Set<string>>(new Set());

const phaseOrder = [
    'metadata',
    'thumbnail',
    'sprites',
    'animated_thumbnails',
    'fingerprint',
    'integrity',
];

const groupedJobs = computed(() => {
    const groups: Record<string, JobHistory[]> = {};
    for (const job of props.activeJobs) {
        if (!groups[job.phase]) {
            groups[job.phase] = [];
        }
        groups[job.phase]!.push(job);
    }
    return groups;
});

const sortedPhases = computed(() => {
    const phases = Object.keys(groupedJobs.value);
    return phases.sort((a, b) => {
        const ai = phaseOrder.indexOf(a);
        const bi = phaseOrder.indexOf(b);
        return (ai === -1 ? 999 : ai) - (bi === -1 ? 999 : bi);
    });
});

// Expand all phases by default when jobs change
watch(
    () => props.activeJobs,
    () => {
        for (const phase of Object.keys(groupedJobs.value)) {
            expandedPhases.value.add(phase);
        }
    },
    { immediate: true },
);

const phaseQueuedCount = (phase: string): number => {
    const ps = jobStatusStore.byPhase[phase];
    if (!ps) return 0;
    return ps.queued + ps.pending;
};

const togglePhase = (phase: string) => {
    if (expandedPhases.value.has(phase)) {
        expandedPhases.value.delete(phase);
    } else {
        expandedPhases.value.add(phase);
    }
};

const handleCancel = async (job: JobHistory) => {
    if (cancellingJobId.value) return;
    cancellingJobId.value = job.job_id;
    try {
        await cancelJob(job.job_id);
        emit('reload');
    } catch {
        // Non-critical: job may have already completed
    } finally {
        cancellingJobId.value = null;
    }
};
</script>

<template>
    <SettingsSection v-if="activeJobs.length > 0" :title="`Running now (${activeJobs.length})`">
        <div v-for="phase in sortedPhases" :key="phase">
            <button
                type="button"
                class="flex h-11 w-full items-center gap-2.5 px-4 text-left text-sm
                    transition-colors hover:bg-white/3 sm:px-5"
                :aria-expanded="expandedPhases.has(phase)"
                @click="togglePhase(phase)"
            >
                <Icon :name="phaseIcon(phase)" size="16" class="text-dim" />
                <span class="font-medium text-white">{{ phaseLabel(phase) }}</span>
                <span class="text-dim text-[13px]">
                    {{ groupedJobs[phase]?.length ?? 0 }} running<template
                        v-if="phaseQueuedCount(phase) > 0"
                        >, {{ phaseQueuedCount(phase).toLocaleString() }} waiting</template
                    >
                </span>
                <Icon
                    name="heroicons:chevron-down"
                    size="15"
                    class="text-dim ml-auto transition-transform"
                    :class="{ 'rotate-180': expandedPhases.has(phase) }"
                />
            </button>

            <ul v-if="expandedPhases.has(phase)" class="pb-2">
                <li
                    v-for="job in groupedJobs[phase]"
                    :key="job.job_id"
                    class="px-4 py-1.5 text-[13px] sm:px-5 sm:pl-11.5"
                >
                    <div class="flex items-center gap-3">
                        <span class="min-w-0 flex-1 truncate text-white/90">
                            {{ job.scene_title || `Scene #${job.scene_id}` }}
                            <span v-if="job.retry_count > 0" class="text-dim">
                                (retry {{ job.retry_count }}/{{ job.max_retries }})
                            </span>
                        </span>
                        <span v-if="job.progress > 0" class="text-emerald tabular-nums"
                            >{{ job.progress }}%</span
                        >
                        <span class="text-dim tabular-nums">{{
                            formatDuration(job.started_at)
                        }}</span>
                        <button
                            type="button"
                            :disabled="cancellingJobId !== null"
                            class="text-dim hover:text-lava flex h-7 w-7 items-center justify-center
                                rounded-md hover:bg-white/5 disabled:opacity-30"
                            title="Cancel the job"
                            aria-label="Cancel the job"
                            @click.stop="handleCancel(job)"
                        >
                            <Icon
                                :name="
                                    cancellingJobId === job.job_id
                                        ? 'heroicons:arrow-path'
                                        : 'heroicons:x-mark'
                                "
                                size="16"
                                :class="{ 'animate-spin': cancellingJobId === job.job_id }"
                            />
                        </button>
                    </div>
                    <div
                        v-if="job.progress > 0"
                        class="mt-1 h-1 overflow-hidden rounded-full bg-white/8"
                    >
                        <div
                            class="bg-emerald h-full rounded-full transition-all duration-300"
                            :style="{ width: `${job.progress}%` }"
                        />
                    </div>
                </li>
            </ul>
        </div>
    </SettingsSection>
</template>
