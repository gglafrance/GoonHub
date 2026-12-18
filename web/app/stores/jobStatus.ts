import type { JobStatusData, ActiveJobInfo, JobStatusPhase } from '~/types/jobs';

export const useJobStatusStore = defineStore('jobStatus', () => {
    const status = ref<JobStatusData | null>(null);
    const isConnected = ref(true);
    const lastReconnectedAt = ref<number>(0);

    const totalRunning = computed(() => status.value?.total_running ?? 0);
    const totalQueued = computed(() => status.value?.total_queued ?? 0);
    const totalPending = computed(() => status.value?.total_pending ?? 0);
    const totalFailed = computed(() => status.value?.total_failed ?? 0);
    // Total waiting includes both channel buffer (queued) and DB queue (pending)
    const totalWaiting = computed(() => totalQueued.value + totalPending.value);
    const isActive = computed(() => totalRunning.value > 0 || totalWaiting.value > 0);
    const hasFailed = computed(() => totalFailed.value > 0);
    const activeJobs = computed<ActiveJobInfo[]>(() => status.value?.active_jobs ?? []);
    const byPhase = computed<Record<string, JobStatusPhase>>(() => status.value?.by_phase ?? {});
    const moreCount = computed(() => status.value?.more_count ?? 0);

    // last jobs:status payload applied (raw JSON)
    let lastPayload = '';

    function updateStatus(newStatus: JobStatusData) {
        lastPayload = '';
        status.value = newStatus;
    }

    /**
     * Applies a jobs:status SSE payload (raw JSON). The server sends one every few seconds: the
     * same payload while no job runs is skipped, so the tabs do not re-render for nothing. While
     * jobs run each one is applied (the header popup renders their elapsed time on updates).
     */
    function applyStatusPayload(raw: string) {
        if (raw === lastPayload && !status.value?.active_jobs?.length) return;
        const parsed: JobStatusData = JSON.parse(raw);
        lastPayload = raw;
        status.value = parsed;
    }

    function setConnected(connected: boolean) {
        isConnected.value = connected;
    }

    function markReconnected() {
        lastReconnectedAt.value = Date.now();
    }

    return {
        status,
        isConnected,
        lastReconnectedAt,
        totalRunning,
        totalQueued,
        totalPending,
        totalFailed,
        totalWaiting,
        isActive,
        hasFailed,
        activeJobs,
        byPhase,
        moreCount,
        updateStatus,
        applyStatusPayload,
        setConnected,
        markReconnected,
    };
});
