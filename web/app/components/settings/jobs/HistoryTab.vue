<script setup lang="ts">
import type {
    BulkCancelResponse,
    HistoryPurgeResult,
    JobHistory,
    JobListResponse,
    PoolConfig,
} from '~/types/jobs';
import type { Scene } from '~/types/scene';

const { fetchJobs, retryJob, retryAllFailed, retryBatchJobs, clearFailedJobs } = useApiJobs();
const { fetchScene } = useApiScenes();
const { formatDuration, formatTime, statusClass, phaseLabel, phaseIcon } = useJobFormatting();

const route = useRoute();

const loading = ref(false);
const historyJobs = ref<JobHistory[]>([]);
const activeJobs = ref<JobHistory[]>([]);
const poolConfig = ref<PoolConfig>({
    metadata_workers: 0,
    thumbnail_workers: 0,
    sprites_workers: 0,
    animated_thumbnails_workers: 0,
    fingerprint_workers: 0,
    integrity_workers: 0,
    duplication_enabled: false,
});
const error = ref('');
const message = ref('');
const statusFilter = ref('');
const selectedJobId = ref<string | null>(null);
const retryingJobId = ref<string | null>(null);

// Bulk operations
const selectedJobIds = ref<Set<string>>(new Set());
const bulkAction = ref<'retry-all' | 'retry-batch' | 'clear' | null>(null);
const confirmClear = ref(false);

// Scene path cache
const scenePathCache = ref<Map<number, string | null>>(new Map());
const loadingScenePath = ref(false);

const selectedJob = computed(
    () => historyJobs.value.find((j) => j.job_id === selectedJobId.value) ?? null,
);

const isFailedFilter = computed(() => statusFilter.value === 'failed');

const allOnPageSelected = computed(() => {
    if (historyJobs.value.length === 0) return false;
    return historyJobs.value.every((j) => selectedJobIds.value.has(j.job_id));
});

const statusFilters = [
    { value: '', label: 'All' },
    { value: 'failed', label: 'Failed' },
    { value: 'completed', label: 'Completed' },
    { value: 'cancelled', label: 'Cancelled' },
    { value: 'timed_out', label: 'Timed out' },
];

const loadJobs = async (silent = false) => {
    if (!silent) loading.value = true;
    error.value = '';
    try {
        const data: JobListResponse = await fetchJobs(
            page.value,
            limit.value,
            statusFilter.value || undefined,
        );
        historyJobs.value = data.data || [];
        activeJobs.value = data.active_jobs || [];
        poolConfig.value = data.pool_config;
        setTotal(data.total);
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to load jobs';
    } finally {
        loading.value = false;
    }
};

const changeFilter = (status: string) => {
    statusFilter.value = status;
    selectedJobId.value = null;
    selectedJobIds.value.clear();
    confirmClear.value = false;
    page.value = 1;
    loadJobs();
};

const handleRetry = async (jobId: string) => {
    retryingJobId.value = jobId;
    error.value = '';
    message.value = '';
    try {
        await retryJob(jobId);
        message.value = 'Job resubmitted successfully';
        setTimeout(() => {
            message.value = '';
        }, 3000);
        loadJobs(true);
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to retry job';
    } finally {
        retryingJobId.value = null;
    }
};

const toggleSelectAll = () => {
    if (allOnPageSelected.value) {
        historyJobs.value.forEach((j) => selectedJobIds.value.delete(j.job_id));
    } else {
        historyJobs.value.forEach((j) => selectedJobIds.value.add(j.job_id));
    }
};

const toggleSelect = (jobId: string) => {
    if (selectedJobIds.value.has(jobId)) {
        selectedJobIds.value.delete(jobId);
    } else {
        selectedJobIds.value.add(jobId);
    }
};

const showMessage = (msg: string) => {
    message.value = msg;
    setTimeout(() => {
        message.value = '';
    }, 3000);
};

const handleRetryAll = async () => {
    bulkAction.value = 'retry-all';
    error.value = '';
    message.value = '';
    try {
        const result = await retryAllFailed();
        showMessage(result.message || `Retried ${result.retried} failed jobs`);
        selectedJobIds.value.clear();
        loadJobs(true);
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to retry all failed jobs';
    } finally {
        bulkAction.value = null;
    }
};

const handleRetryBatch = async () => {
    if (selectedJobIds.value.size === 0) return;
    bulkAction.value = 'retry-batch';
    error.value = '';
    message.value = '';
    try {
        const result = await retryBatchJobs([...selectedJobIds.value]);
        showMessage(result.message || `Retried ${result.retried} jobs`);
        selectedJobIds.value.clear();
        loadJobs(true);
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to retry selected jobs';
    } finally {
        bulkAction.value = null;
    }
};

const handleClearFailed = async () => {
    if (!confirmClear.value) {
        confirmClear.value = true;
        setTimeout(() => {
            confirmClear.value = false;
        }, 3000);
        return;
    }
    bulkAction.value = 'clear';
    error.value = '';
    message.value = '';
    confirmClear.value = false;
    try {
        const result = await clearFailedJobs();
        showMessage(result.message || `Cleared ${result.deleted} failed jobs`);
        selectedJobIds.value.clear();
        selectedJobId.value = null;
        loadJobs(true);
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to clear failed jobs';
    } finally {
        bulkAction.value = null;
    }
};

const handleBulkCancelled = (result: BulkCancelResponse) => {
    const parts = [`${result.pending_cancelled.toLocaleString()} pending`];
    if (result.queued_skipped > 0) parts.push(`${result.queued_skipped} queued`);
    if (result.running_cancelled > 0) parts.push(`${result.running_cancelled} running`);
    showMessage(`Cancelled ${parts.join(', ')} job(s)`);
    loadJobs(true);
};

const handlePurged = (result: HistoryPurgeResult) => {
    showMessage(`Purged ${result.total.toLocaleString()} old job record(s)`);
    selectedJobId.value = null;
    loadJobs(true);
};

// Fetch scene path when a job is selected
const fetchScenePath = async (sceneId: number) => {
    if (scenePathCache.value.has(sceneId)) return;
    loadingScenePath.value = true;
    try {
        const scene: Scene = await fetchScene(sceneId);
        scenePathCache.value.set(sceneId, scene.stored_path || null);
    } catch {
        scenePathCache.value.set(sceneId, null);
    } finally {
        loadingScenePath.value = false;
    }
};

watch(selectedJob, (job) => {
    if (job && job.error_message) {
        fetchScenePath(job.scene_id);
    }
});

const selectedJobPath = computed(() => {
    if (!selectedJob.value) return null;
    return scenePathCache.value.get(selectedJob.value.scene_id) ?? null;
});

const { pageSizes, page, limit, total, totalPages, prevPage, nextPage, changePageSize, setTotal } =
    useJobPagination({
        onPageChange: () => loadJobs(),
    });

const { autoRefresh: _autoRefresh, toggle: _toggleAutoRefresh } = useJobAutoRefresh({
    onRefresh: () => loadJobs(true),
});

const jobStatusStore = useJobStatusStore();

onMounted(() => {
    const statusFromUrl = route.query.status as string;
    if (statusFromUrl && statusFilters.some((f) => f.value === statusFromUrl)) {
        statusFilter.value = statusFromUrl;
    }
    loadJobs();
});

watch(
    () => jobStatusStore.lastReconnectedAt,
    (val) => {
        if (val > 0) loadJobs(true);
    },
);

// The list is fetched, not streamed: reload it when the live SSE job status changes, or
// finished jobs stay under Active Jobs (and new ones stay out of the history) until a reload
const liveJobsKey = computed(() => {
    const s = jobStatusStore.status;
    if (!s) return '';
    return [
        s.total_running,
        s.total_queued,
        s.total_pending,
        s.total_failed,
        ...jobStatusStore.activeJobs.map((j) => j.job_id),
    ].join(',');
});

watch(liveJobsKey, (key, prev) => {
    if (prev && key !== prev) loadJobs(true);
});
</script>

<template>
    <div class="space-y-9">
        <SettingsNotice v-if="error" tone="error" :message="error" />
        <SettingsNotice v-if="message" tone="success" :message="message" />

        <!-- Live via SSE -->
        <SettingsJobsQueueStatus :pool-config="poolConfig" @cancelled="handleBulkCancelled" />

        <SettingsJobsActiveJobs :active-jobs="activeJobs" @reload="loadJobs(true)" />

        <SettingsSection title="Latest jobs" plain>
            <div class="mb-3 flex flex-wrap items-center justify-between gap-3">
                <UiSegmented
                    :model-value="statusFilter"
                    :options="statusFilters"
                    label="Status"
                    @update:model-value="changeFilter"
                />
                <div
                    v-if="isFailedFilter && historyJobs.length > 0"
                    class="flex flex-wrap items-center gap-2"
                >
                    <button
                        v-if="selectedJobIds.size > 0"
                        type="button"
                        :disabled="bulkAction !== null"
                        class="settings-button"
                        @click="handleRetryBatch"
                    >
                        {{
                            bulkAction === 'retry-batch'
                                ? 'Retrying…'
                                : `Retry the ${selectedJobIds.size} selected`
                        }}
                    </button>
                    <button
                        type="button"
                        :disabled="bulkAction !== null"
                        class="settings-button"
                        @click="handleRetryAll"
                    >
                        {{ bulkAction === 'retry-all' ? 'Retrying…' : 'Retry all failed' }}
                    </button>
                    <button
                        type="button"
                        :disabled="bulkAction !== null"
                        :class="confirmClear ? 'settings-button-danger' : 'settings-button'"
                        @click="handleClearFailed"
                    >
                        {{
                            bulkAction === 'clear'
                                ? 'Clearing…'
                                : confirmClear
                                  ? 'Click again to clear'
                                  : 'Clear failed'
                        }}
                    </button>
                </div>
            </div>

            <div class="settings-panel">
                <p v-if="loading" class="text-dim py-10 text-center text-[13px]">Loading…</p>
                <p
                    v-else-if="historyJobs.length === 0"
                    class="text-dim py-10 text-center text-[13px]"
                >
                    {{ statusFilter ? 'No job with this status.' : 'No job yet.' }}
                </p>
                <div v-else class="overflow-x-auto">
                    <table class="w-full text-left text-[13px]">
                        <thead>
                            <tr class="text-dim border-border border-b whitespace-nowrap">
                                <th v-if="isFailedFilter" class="w-8 py-2.5 pl-4">
                                    <input
                                        type="checkbox"
                                        :checked="allOnPageSelected"
                                        aria-label="Select the page"
                                        class="accent-lava block h-4 w-4 cursor-pointer"
                                        @change="toggleSelectAll"
                                    />
                                </th>
                                <th class="px-4 py-2.5 font-medium">Video</th>
                                <th class="py-2.5 pr-4 font-medium">Job</th>
                                <th class="py-2.5 pr-4 font-medium">Status</th>
                                <th class="py-2.5 pr-4 text-right font-medium">Retries</th>
                                <th class="py-2.5 pr-4 text-right font-medium">Duration</th>
                                <th class="py-2.5 pr-4 font-medium">Started</th>
                                <th class="py-2.5 pr-4" />
                            </tr>
                        </thead>
                        <tbody>
                            <template v-for="job in historyJobs" :key="job.job_id">
                                <tr
                                    class="border-border h-11 border-b last:border-0"
                                    :class="[
                                        job.error_message && 'cursor-pointer hover:bg-white/3',
                                        selectedJobId === job.job_id && 'bg-white/3',
                                    ]"
                                    @click="
                                        selectedJobId =
                                            selectedJobId === job.job_id ? null : job.job_id
                                    "
                                >
                                    <td v-if="isFailedFilter" class="pl-4">
                                        <input
                                            type="checkbox"
                                            :checked="selectedJobIds.has(job.job_id)"
                                            aria-label="Select the job"
                                            class="accent-lava block h-4 w-4 cursor-pointer"
                                            @click.stop="toggleSelect(job.job_id)"
                                        />
                                    </td>
                                    <td class="max-w-64 min-w-40 truncate px-4 text-white">
                                        {{ job.scene_title || `Scene #${job.scene_id}` }}
                                    </td>
                                    <td class="text-dim pr-4 whitespace-nowrap">
                                        <span class="flex items-center gap-1.5">
                                            <Icon :name="phaseIcon(job.phase)" size="15" />
                                            {{ phaseLabel(job.phase) }}
                                        </span>
                                    </td>
                                    <td class="pr-4 whitespace-nowrap">
                                        <span
                                            class="inline-block rounded-md border px-1.5 py-px
                                                text-xs font-medium"
                                            :class="statusClass(job.status)"
                                            :title="job.error_message || ''"
                                        >
                                            {{ job.status.replace('_', ' ') }}
                                        </span>
                                    </td>
                                    <td
                                        class="pr-4 text-right tabular-nums"
                                        :class="
                                            job.max_retries > 0 &&
                                            job.retry_count >= job.max_retries
                                                ? 'text-lava'
                                                : 'text-dim'
                                        "
                                    >
                                        {{
                                            job.max_retries > 0
                                                ? `${job.retry_count}/${job.max_retries}`
                                                : ''
                                        }}
                                    </td>
                                    <td
                                        class="text-dim pr-4 text-right whitespace-nowrap
                                            tabular-nums"
                                    >
                                        {{
                                            job.completed_at || job.status === 'running'
                                                ? formatDuration(job.started_at, job.completed_at)
                                                : ''
                                        }}
                                    </td>
                                    <td class="text-dim pr-4 whitespace-nowrap tabular-nums">
                                        {{ formatTime(job.started_at) }}
                                    </td>
                                    <td class="pr-3 text-right">
                                        <button
                                            v-if="job.status === 'failed'"
                                            type="button"
                                            :disabled="retryingJobId !== null"
                                            class="settings-button h-7 px-2.5"
                                            @click.stop="handleRetry(job.job_id)"
                                        >
                                            {{
                                                retryingJobId === job.job_id ? 'Retrying…' : 'Retry'
                                            }}
                                        </button>
                                    </td>
                                </tr>
                                <tr
                                    v-if="selectedJobId === job.job_id && job.error_message"
                                    class="border-border border-b bg-white/3 last:border-0"
                                >
                                    <td :colspan="isFailedFilter ? 8 : 7" class="px-4 pt-1 pb-4">
                                        <code
                                            class="text-lava block text-xs break-all
                                                whitespace-pre-wrap"
                                            >{{ job.error_message }}</code
                                        >
                                        <p class="text-dim mt-2 font-mono text-xs break-all">
                                            {{
                                                loadingScenePath
                                                    ? 'Loading the file path…'
                                                    : selectedJobPath
                                            }}
                                        </p>
                                        <NuxtLink
                                            :to="`/watch/${job.scene_id}`"
                                            class="mt-2 inline-block text-white underline
                                                underline-offset-2"
                                        >
                                            Open the video
                                        </NuxtLink>
                                    </td>
                                </tr>
                            </template>
                        </tbody>
                    </table>
                </div>
            </div>

            <SettingsJobsPager
                v-if="total > 0"
                class="mt-3"
                :page="page"
                :total-pages="totalPages"
                :total="total"
                @prev="prevPage"
                @next="nextPage"
            >
                <label class="flex items-center gap-2">
                    <select
                        :value="limit"
                        aria-label="Jobs per page"
                        class="settings-select"
                        @change="changePageSize(Number(($event.target as HTMLSelectElement).value))"
                    >
                        <option v-for="size in pageSizes" :key="size" :value="size">
                            {{ size }}
                        </option>
                    </select>
                    of {{ total.toLocaleString() }}
                </label>
            </SettingsJobsPager>
        </SettingsSection>

        <SettingsJobsHistoryPurge @purged="handlePurged" />
    </div>
</template>
