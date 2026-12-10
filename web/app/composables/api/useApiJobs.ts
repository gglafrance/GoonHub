import type {
    BulkCancelPhase,
    BulkCancelResponse,
    FailingActionResult,
    FailingBulkRequest,
    FailingSceneList,
    HistoryPurgeInfo,
    HistoryPurgeResponse,
    JobScheduleConfig,
    JobScheduleResponse,
} from '~/types/jobs';

/**
 * Job-related API operations: history, pool config, processing config, triggers, scheduling.
 */
export const useApiJobs = () => {
    const { fetchOptions, getAuthHeaders, handleResponse } = useApiCore();

    const fetchJobs = async (page: number, limit: number, status?: string) => {
        const params = new URLSearchParams({
            page: page.toString(),
            limit: limit.toString(),
        });
        if (status) params.set('status', status);
        const response = await fetch(`/api/v1/admin/jobs?${params}`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const fetchPoolConfig = async () => {
        const response = await fetch('/api/v1/admin/pool-config', {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const updatePoolConfig = async (config: {
        metadata_workers: number;
        thumbnail_workers: number;
        sprites_workers: number;
        animated_thumbnails_workers: number;
        fingerprint_workers: number;
        integrity_workers?: number;
    }) => {
        const response = await fetch('/api/v1/admin/pool-config', {
            method: 'PUT',
            headers: getAuthHeaders(),
            body: JSON.stringify(config),
        });
        return handleResponse(response);
    };

    const fetchJobSchedule = async (): Promise<JobScheduleResponse> => {
        const response = await fetch('/api/v1/admin/job-schedule', {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const updateJobSchedule = async (config: JobScheduleConfig): Promise<JobScheduleResponse> => {
        const response = await fetch('/api/v1/admin/job-schedule', {
            method: 'PUT',
            headers: getAuthHeaders(),
            body: JSON.stringify(config),
        });
        return handleResponse(response);
    };

    const fetchProcessingConfig = async () => {
        const response = await fetch('/api/v1/admin/processing-config', {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const updateProcessingConfig = async (config: {
        max_frame_dimension_sm: number;
        max_frame_dimension_lg: number;
        frame_quality_sm: number;
        frame_quality_lg: number;
        frame_quality_sprites: number;
        sprites_concurrency: number;
        marker_thumbnail_type: string;
        marker_animated_duration: number;
        scene_preview_enabled: boolean;
        scene_preview_segments: number;
        scene_preview_segment_duration: number;
        marker_preview_crf: number;
        scene_preview_crf: number;
    }) => {
        const response = await fetch('/api/v1/admin/processing-config', {
            method: 'PUT',
            headers: getAuthHeaders(),
            body: JSON.stringify(config),
        });
        return handleResponse(response);
    };

    const fetchTriggerConfig = async () => {
        const response = await fetch('/api/v1/admin/trigger-config', {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const updateTriggerConfig = async (config: {
        phase: string;
        trigger_type: string;
        after_phase?: string | null;
        cron_expression?: string | null;
    }) => {
        const response = await fetch('/api/v1/admin/trigger-config', {
            method: 'PUT',
            headers: getAuthHeaders(),
            body: JSON.stringify(config),
        });
        return handleResponse(response);
    };

    const triggerScenePhase = async (sceneId: number, phase: string, forceTarget?: string) => {
        const params = forceTarget ? `?force_target=${forceTarget}` : '';
        const response = await fetch(`/api/v1/admin/scenes/${sceneId}/process/${phase}${params}`, {
            method: 'POST',
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const triggerBulkPhase = async (
        phase: string,
        mode: string,
        forceTarget?: string,
        sceneIds?: number[],
        includeFailing?: boolean,
    ) => {
        const body: Record<string, unknown> = { phase, mode };
        if (forceTarget) body.force_target = forceTarget;
        if (sceneIds?.length) body.scene_ids = sceneIds;
        // "missing" runs skip the failing scenes unless asked to include them
        if (includeFailing) body.include_failing = true;
        const response = await fetch('/api/v1/admin/jobs/bulk', {
            method: 'POST',
            headers: getAuthHeaders(),
            body: JSON.stringify(body),
        });
        return handleResponse(response);
    };

    const fetchRetryConfig = async () => {
        const response = await fetch('/api/v1/admin/retry-config', {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const updateRetryConfig = async (config: {
        phase: string;
        max_retries: number;
        initial_delay_seconds: number;
        max_delay_seconds: number;
        backoff_factor: number;
    }) => {
        const response = await fetch('/api/v1/admin/retry-config', {
            method: 'PUT',
            headers: getAuthHeaders(),
            body: JSON.stringify(config),
        });
        return handleResponse(response);
    };

    const cancelJob = async (jobID: string) => {
        const response = await fetch(`/api/v1/admin/jobs/${jobID}/cancel`, {
            method: 'POST',
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const retryJob = async (jobID: string) => {
        const response = await fetch(`/api/v1/admin/jobs/${jobID}/retry`, {
            method: 'POST',
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const fetchRecentFailedJobs = async (limit: number = 5) => {
        const params = new URLSearchParams({ limit: limit.toString() });
        const response = await fetch(`/api/v1/admin/jobs/recent-failed?${params}`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const retryAllFailed = async () => {
        const response = await fetch('/api/v1/admin/jobs/retry-all-failed', {
            method: 'POST',
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const retryBatchJobs = async (jobIds: string[]) => {
        const response = await fetch('/api/v1/admin/jobs/retry-batch', {
            method: 'POST',
            headers: getAuthHeaders(),
            body: JSON.stringify({ job_ids: jobIds }),
        });
        return handleResponse(response);
    };

    const clearFailedJobs = async () => {
        const response = await fetch('/api/v1/admin/jobs/failed', {
            method: 'DELETE',
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const cancelJobsBulk = async (
        phase: BulkCancelPhase,
        includeRunning: boolean,
    ): Promise<BulkCancelResponse> => {
        const response = await fetch('/api/v1/admin/jobs/cancel-bulk', {
            method: 'POST',
            headers: getAuthHeaders(),
            body: JSON.stringify({ phase, include_running: includeRunning }),
        });
        return handleResponse(response);
    };

    const fetchHistoryPurge = async (): Promise<HistoryPurgeInfo> => {
        const response = await fetch('/api/v1/admin/jobs/history-purge', {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const purgeHistory = async (): Promise<HistoryPurgeResponse> => {
        const response = await fetch('/api/v1/admin/jobs/history-purge', {
            method: 'POST',
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    // Failing scenes: failures in a row on an unchanged file, skipped by the "missing" runs and
    // the automatic retries. queryString comes from failingQueryString (utils/failingScenes).
    const fetchFailingScenes = async (queryString: string): Promise<FailingSceneList> => {
        const response = await fetch(`/api/v1/admin/jobs/failing?${queryString}`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const retryFailingScene = async (id: number): Promise<{ result: FailingActionResult }> => {
        const response = await fetch(`/api/v1/admin/jobs/failing/${id}/retry`, {
            method: 'POST',
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const clearFailingScene = async (id: number): Promise<{ result: FailingActionResult }> => {
        const response = await fetch(`/api/v1/admin/jobs/failing/${id}/clear`, {
            method: 'POST',
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const bulkFailingScenes = async (
        body: FailingBulkRequest,
    ): Promise<{ result: FailingActionResult }> => {
        const response = await fetch('/api/v1/admin/jobs/failing/bulk', {
            method: 'POST',
            headers: getAuthHeaders(),
            body: JSON.stringify(body),
        });
        return handleResponse(response);
    };

    return {
        fetchFailingScenes,
        retryFailingScene,
        clearFailingScene,
        bulkFailingScenes,
        fetchJobs,
        fetchPoolConfig,
        updatePoolConfig,
        fetchJobSchedule,
        updateJobSchedule,
        fetchProcessingConfig,
        updateProcessingConfig,
        fetchTriggerConfig,
        updateTriggerConfig,
        triggerScenePhase,
        triggerBulkPhase,
        fetchRetryConfig,
        updateRetryConfig,
        cancelJob,
        retryJob,
        fetchRecentFailedJobs,
        retryAllFailed,
        retryBatchJobs,
        clearFailedJobs,
        cancelJobsBulk,
        fetchHistoryPurge,
        purgeHistory,
    };
};
