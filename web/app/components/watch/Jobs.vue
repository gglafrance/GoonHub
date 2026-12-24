<script setup lang="ts">
import type { JobHistory } from '~/types/jobs';

const { formatDateTime } = useDateFormatter();

const route = useRoute();
const { triggerScenePhase, fetchJobs, cancelJob } = useApi();

const sceneId = computed(() => parseInt(route.params.id as string));

const triggeringPhase = ref<string | null>(null);
const cancellingJobId = ref<string | null>(null);
const error = ref('');
const message = ref('');
const loading = ref(true);
const sceneJobs = ref<JobHistory[]>([]);

// Force regeneration for animated_thumbnails
const forceEnabled = ref(false);
const forceMarkers = ref(true);
const forcePreviews = ref(true);

const computedForceTarget = computed(() => {
    if (!forceEnabled.value) return undefined;
    if (forceMarkers.value && forcePreviews.value) return 'both';
    if (forceMarkers.value) return 'markers';
    if (forcePreviews.value) return 'previews';
    return undefined;
});

const loadJobs = async () => {
    loading.value = true;
    try {
        const data = await fetchJobs(1, 100);
        const all: JobHistory[] = [...(data.active_jobs || []), ...(data.data || [])];
        sceneJobs.value = all
            .filter((j) => j.scene_id === sceneId.value)
            .sort((a, b) => new Date(b.started_at).getTime() - new Date(a.started_at).getTime());
    } catch {
        // Non-critical, just show empty
    } finally {
        loading.value = false;
    }
};

const triggerPhase = async (phase: string) => {
    triggeringPhase.value = phase;
    error.value = '';
    message.value = '';
    try {
        const ft = phase === 'animated_thumbnails' ? computedForceTarget.value : undefined;
        await triggerScenePhase(sceneId.value, phase, ft);
        message.value = `${phaseLabel(phase)} job submitted`;
        setTimeout(() => {
            message.value = '';
        }, 4000);
        await loadJobs();
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to trigger phase';
    } finally {
        triggeringPhase.value = null;
    }
};

const handleCancel = async (job: JobHistory) => {
    if (cancellingJobId.value) return;
    cancellingJobId.value = job.job_id;
    error.value = '';
    try {
        await cancelJob(job.job_id);
        message.value = `Job cancelled`;
        setTimeout(() => {
            message.value = '';
        }, 4000);
        await loadJobs();
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to cancel job';
    } finally {
        cancellingJobId.value = null;
    }
};

const isCancellable = (status: string): boolean => {
    return status === 'running' || status === 'pending';
};

// The shared labels and colors, except what this tab shows its own way
const jobs = useJobFormatting();
const { formatDuration } = jobs;
const phaseLabel = (phase: string): string =>
    phase === 'integrity' ? 'Integrity (quick)' : jobs.phaseLabel(phase);
const phaseIcon = (phase: string): string =>
    phase === 'animated_thumbnails' ? 'heroicons:play-circle' : jobs.phaseIcon(phase);
const statusClass = (status: string): string =>
    jobs.statusClass(status === 'timed_out' ? 'cancelled' : status);

const formatTime = (dateStr: string): string => formatDateTime(dateStr);

onMounted(() => {
    loadJobs();
});
</script>

<template>
    <div class="space-y-4">
        <!-- Trigger actions -->
        <div class="flex flex-wrap items-center gap-2">
            <span class="text-dim text-[11px]">Run phase:</span>
            <button
                v-for="phase in [
                    'metadata',
                    'thumbnail',
                    'sprites',
                    'animated_thumbnails',
                    'integrity',
                ] as const"
                :key="phase"
                :disabled="triggeringPhase !== null"
                :class="[
                    `flex cursor-pointer items-center gap-1 rounded-lg border px-3 py-1.5
                    text-[11px] font-medium transition-colors disabled:opacity-50`,
                    triggeringPhase === phase
                        ? 'border-lava/30 bg-lava/15 text-lava'
                        : 'border-white/10 bg-white/5 text-white hover:bg-white/10',
                ]"
                @click="triggerPhase(phase)"
            >
                <Icon :name="phaseIcon(phase)" size="12" />
                {{ triggeringPhase === phase ? 'Submitting...' : phaseLabel(phase) }}
            </button>
        </div>

        <!-- Force regeneration options for animated_thumbnails -->
        <div class="flex items-center gap-4 text-[11px]">
            <label class="flex cursor-pointer items-center gap-1.5">
                <input
                    v-model="forceEnabled"
                    type="checkbox"
                    class="accent-lava h-3 w-3 cursor-pointer rounded"
                />
                <span class="text-dim font-medium">Force regenerate</span>
            </label>
            <template v-if="forceEnabled">
                <label class="flex cursor-pointer items-center gap-1.5">
                    <input
                        v-model="forceMarkers"
                        type="checkbox"
                        class="accent-lava h-3 w-3 cursor-pointer rounded"
                    />
                    <span class="text-white/70">Marker clips</span>
                </label>
                <label class="flex cursor-pointer items-center gap-1.5">
                    <input
                        v-model="forcePreviews"
                        type="checkbox"
                        class="accent-lava h-3 w-3 cursor-pointer rounded"
                    />
                    <span class="text-white/70">Scene preview</span>
                </label>
            </template>
        </div>

        <div
            v-if="error"
            class="border-lava/20 bg-lava/5 text-lava rounded-lg border px-3 py-2 text-xs"
        >
            {{ error }}
        </div>

        <div
            v-if="message"
            class="rounded-lg border border-emerald-500/20 bg-emerald-500/5 px-3 py-2 text-xs
                text-emerald-400"
        >
            {{ message }}
        </div>

        <!-- Job history for this scene -->
        <div v-if="loading" class="text-dim py-4 text-center text-[11px]">Loading...</div>

        <div v-else-if="sceneJobs.length === 0" class="text-dim py-4 text-center text-[11px]">
            No job history for this scene
        </div>

        <div v-else class="overflow-x-auto">
            <table class="w-full text-left text-xs">
                <thead>
                    <tr
                        class="text-dim border-border border-b text-[10px] tracking-wider uppercase"
                    >
                        <th class="pr-4 pb-2 font-medium">Phase</th>
                        <th class="pr-4 pb-2 font-medium">Status</th>
                        <th class="pr-4 pb-2 font-medium">Duration</th>
                        <th class="pr-4 pb-2 font-medium">Started</th>
                        <th class="pb-2 font-medium"></th>
                    </tr>
                </thead>
                <tbody>
                    <tr
                        v-for="job in sceneJobs"
                        :key="job.job_id"
                        class="border-border/50 border-b last:border-0"
                    >
                        <td class="py-2 pr-4 text-white">
                            <span class="flex items-center gap-1.5">
                                <Icon :name="phaseIcon(job.phase)" size="12" class="text-dim" />
                                {{ phaseLabel(job.phase) }}
                            </span>
                        </td>
                        <td class="py-2 pr-4">
                            <span
                                class="inline-block rounded-full border px-2 py-0.5 text-[10px]
                                    font-medium"
                                :class="statusClass(job.status)"
                                :title="job.error_message || ''"
                            >
                                {{ job.status }}
                            </span>
                        </td>
                        <td class="text-dim py-2 pr-4 text-[11px]">
                            {{ formatDuration(job.started_at, job.completed_at) }}
                        </td>
                        <td class="text-dim py-2 text-[11px]">
                            {{ formatTime(job.started_at) }}
                        </td>
                        <td class="py-2 text-right">
                            <button
                                v-if="isCancellable(job.status)"
                                :disabled="cancellingJobId !== null"
                                class="text-dim hover:text-lava rounded p-0.5 transition-colors
                                    disabled:opacity-30"
                                title="Cancel job"
                                @click="handleCancel(job)"
                            >
                                <Icon
                                    :name="
                                        cancellingJobId === job.job_id
                                            ? 'heroicons:arrow-path'
                                            : 'heroicons:x-mark'
                                    "
                                    size="12"
                                    :class="{ 'animate-spin': cancellingJobId === job.job_id }"
                                />
                            </button>
                        </td>
                    </tr>
                </tbody>
            </table>
        </div>
    </div>
</template>
