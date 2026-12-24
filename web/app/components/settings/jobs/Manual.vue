<script setup lang="ts">
import type { ScanHistory, ScanStatus } from '~/types/scan';
import type { BulkJobResponse, PoolConfig } from '~/types/jobs';
import type { IntegrityMode } from '~/types/integrity';

const { startScan, cancelScan, getScanStatus, getScanHistory, triggerBulkPhase } = useApi();
const { fetchPoolConfig } = useApiJobs();
const { message, error, clearMessages } = useSettingsMessage();
const { phaseLabel, phaseIcon } = useJobFormatting();

// Duplication feature flag
const duplicationEnabled = ref(false);

type BulkPhase =
    | 'metadata'
    | 'thumbnail'
    | 'sprites'
    | 'animated_thumbnails'
    | 'fingerprint'
    | 'integrity';

const availablePhases = computed<BulkPhase[]>(() => {
    const phases: BulkPhase[] = ['metadata', 'thumbnail', 'sprites', 'animated_thumbnails'];
    if (duplicationEnabled.value) {
        phases.push('fingerprint');
    }
    phases.push('integrity');
    return phases;
});

// Mode of the integrity check runs (read only; docs/INTEGRITY_CHECK.md)
const integrityMode = ref<IntegrityMode>('quick');

// Scan state
const scanLoading = ref(false);
const scanStatus = ref<ScanStatus>({ running: false });
const scanHistory = ref<ScanHistory[]>([]);
const scanHistoryTotal = ref(0);
const scanHistoryPage = ref(1);

// Bulk job state
const bulkLoading = ref<Record<string, boolean>>({
    metadata: false,
    thumbnail: false,
    sprites: false,
    animated_thumbnails: false,
    fingerprint: false,
    integrity: false,
});
const bulkResults = ref<Record<string, BulkJobResponse | null>>({
    metadata: null,
    thumbnail: null,
    sprites: null,
    animated_thumbnails: null,
    fingerprint: null,
    integrity: null,
});

const scanStore = useScanStore();

const loadScanStatus = async () => {
    try {
        scanStatus.value = await getScanStatus();
    } catch (e: unknown) {
        console.error('Failed to load scan status:', e);
    }
};

const loadScanHistory = async () => {
    try {
        const data = await getScanHistory(scanHistoryPage.value, 5);
        scanHistory.value = data.data;
        scanHistoryTotal.value = data.total;
    } catch (e: unknown) {
        console.error('Failed to load scan history:', e);
    }
};

const handleStartScan = async () => {
    scanLoading.value = true;
    clearMessages();
    try {
        const scan = await startScan();
        scanStatus.value = { running: true, current_scan: scan };
        message.value = 'Library scan started';
        scanStore.reset();
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to start scan';
    } finally {
        scanLoading.value = false;
    }
};

const handleCancelScan = async () => {
    scanLoading.value = true;
    clearMessages();
    try {
        await cancelScan();
        message.value = 'Scan cancelled';
        await loadScanStatus();
        await loadScanHistory();
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to cancel scan';
    } finally {
        scanLoading.value = false;
    }
};

// Phase awaiting confirmation before an "All" run
const confirmPhase = ref<BulkPhase | null>(null);

const confirmBulkAll = () => {
    const phase = confirmPhase.value;
    confirmPhase.value = null;
    if (phase) handleBulkJob(phase, 'all');
};

const handleBulkJob = async (phase: BulkPhase, mode: 'missing' | 'all') => {
    bulkLoading.value[phase] = true;
    bulkResults.value[phase] = null;
    clearMessages();
    try {
        // Animated thumbnails skip existing output unless forced; integrity carries its mode
        let forceTarget: string | undefined;
        if (phase === 'animated_thumbnails' && mode === 'all') forceTarget = 'both';
        if (phase === 'integrity') forceTarget = integrityMode.value;
        const result = await triggerBulkPhase(phase, mode, forceTarget);
        bulkResults.value[phase] = result;
        const failing = result.skipped_failing
            ? `, ${result.skipped_failing} failing skipped (see the Failing tab)`
            : '';
        message.value = `${phaseLabel(phase)} jobs queued: ${result.submitted} submitted, ${result.skipped} skipped${failing}`;
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : `Failed to start ${phase} jobs`;
    } finally {
        bulkLoading.value[phase] = false;
    }
};

onMounted(async () => {
    await Promise.all([
        loadScanStatus(),
        loadScanHistory(),
        fetchPoolConfig()
            .then((cfg: PoolConfig) => {
                duplicationEnabled.value = cfg.duplication_enabled;
            })
            .catch(() => {}),
    ]);
});

watch(
    () => scanStore.progress,
    (data) => {
        if (!data || !scanStatus.value.current_scan) return;
        scanStatus.value.current_scan.files_found = data.files_found;
        scanStatus.value.current_scan.videos_added = data.videos_added;
        scanStatus.value.current_scan.videos_skipped = data.videos_skipped;
        scanStatus.value.current_scan.videos_removed = data.videos_removed;
        scanStatus.value.current_scan.videos_moved = data.videos_moved;
        scanStatus.value.current_scan.copies_found = data.copies_found;
        scanStatus.value.current_scan.errors = data.errors;
        scanStatus.value.current_scan.current_path = data.current_path;
        scanStatus.value.current_scan.current_file = data.current_file;
    },
);

watch(
    () => scanStore.completed,
    async (val) => {
        if (!val) return;
        scanStatus.value = { running: false };
        message.value = 'Library scan completed successfully';
        await loadScanHistory();
    },
);

watch(
    () => scanStore.failed,
    async (val) => {
        if (!val) return;
        scanStatus.value = { running: false };
        error.value = `Scan failed: ${scanStore.errorMessage || 'Unknown error'}`;
        await loadScanHistory();
    },
);

watch(
    () => scanStore.cancelled,
    async (val) => {
        if (!val) return;
        scanStatus.value = { running: false };
        message.value = 'Scan was cancelled';
        await loadScanHistory();
    },
);

const { formatDateTime } = useDateFormatter();

const formatDuration = (start: string, end?: string): string => {
    const startDate = new Date(start);
    const endDate = end ? new Date(end) : new Date();
    const diffMs = endDate.getTime() - startDate.getTime();
    const seconds = Math.floor(diffMs / 1000);
    if (seconds < 60) return `${seconds}s`;
    const minutes = Math.floor(seconds / 60);
    const remainingSeconds = seconds % 60;
    return `${minutes}m ${remainingSeconds}s`;
};

const SCAN_COLORS: Record<string, string> = {
    completed: 'text-emerald',
    failed: 'text-lava',
    cancelled: 'text-amber-300',
    running: 'text-blue-300',
};

const scanCounts = computed(() => {
    const scan = scanStatus.value.current_scan;
    if (!scan) return [];
    return [
        { label: 'Found', value: scan.files_found, color: 'text-white' },
        { label: 'Added', value: scan.videos_added, color: 'text-emerald' },
        { label: 'Moved', value: scan.videos_moved || 0, color: 'text-blue-300' },
        { label: 'Missing', value: scan.videos_removed || 0, color: 'text-amber-300' },
        { label: 'Skipped', value: scan.videos_skipped, color: 'text-white/80' },
        {
            label: 'Copies',
            value: scan.copies_found || 0,
            color: 'text-white/80',
            title: 'Same content as a video already there: not added again',
        },
        { label: 'Errors', value: scan.errors, color: 'text-lava' },
    ];
});

const truncatePath = (path: string, maxLength = 50): string => {
    if (path.length <= maxLength) return path;
    return '...' + path.slice(-maxLength + 3);
};
</script>

<template>
    <div class="space-y-9">
        <SettingsNotice v-if="message" tone="success" :message="message" />
        <SettingsNotice v-if="error" tone="error" :message="error" />

        <SettingsSection>
            <SettingsRow
                label="Scan the library"
                hint="Looks for new, moved and missing videos in the storage folders."
            >
                <button
                    v-if="!scanStatus.running"
                    type="button"
                    :disabled="scanLoading"
                    class="settings-button-primary"
                    @click="handleStartScan"
                >
                    {{ scanLoading ? 'Starting…' : 'Start scan' }}
                </button>
                <button
                    v-else
                    type="button"
                    :disabled="scanLoading"
                    class="settings-button-danger"
                    @click="handleCancelScan"
                >
                    {{ scanLoading ? 'Cancelling…' : 'Cancel scan' }}
                </button>
            </SettingsRow>

            <div v-if="scanStatus.running && scanStatus.current_scan" class="px-4 py-4 sm:px-5">
                <div class="mb-3 flex items-center gap-2 text-sm font-medium text-white">
                    <span class="h-2 w-2 animate-pulse rounded-full bg-blue-400" />
                    Scanning
                </div>
                <dl class="grid grid-cols-4 gap-x-4 gap-y-3 sm:grid-cols-7">
                    <div v-for="c in scanCounts" :key="c.label" :title="c.title">
                        <dt class="text-dim text-[13px]">{{ c.label }}</dt>
                        <dd
                            class="text-lg font-semibold tabular-nums"
                            :class="c.value > 0 ? c.color : 'text-dim'"
                        >
                            {{ c.value.toLocaleString() }}
                        </dd>
                    </div>
                </dl>
                <p
                    v-if="scanStatus.current_scan.current_file"
                    class="text-dim mt-3 font-mono text-xs break-all"
                >
                    {{ truncatePath(scanStatus.current_scan.current_file, 60) }}
                </p>
            </div>
        </SettingsSection>

        <SettingsSection
            title="Process the videos again"
            description="Missing only does the videos that do not have it yet. All replaces what every video already has. Follow the jobs in the History tab."
        >
            <div
                v-for="phase in availablePhases"
                :key="phase"
                :data-setting="settingAnchor(phaseLabel(phase))"
                class="flex flex-wrap items-center gap-x-6 gap-y-3 px-4 py-3.5 sm:px-5"
            >
                <div class="flex min-w-0 flex-1 basis-60 items-start gap-3">
                    <Icon :name="phaseIcon(phase)" size="18" class="text-dim mt-0.5 shrink-0" />
                    <div class="min-w-0">
                        <h4 class="text-sm font-medium text-white">{{ phaseLabel(phase) }}</h4>
                        <p class="text-dim mt-0.5 text-[13px] leading-snug">
                            {{ JOB_PHASE_HINTS[phase] }}
                            <NuxtLink
                                v-if="phase === 'integrity'"
                                to="/settings?tab=health"
                                class="text-white underline underline-offset-2"
                                >See the results</NuxtLink
                            >
                        </p>
                        <SettingsHealthIntegrityModeToggle
                            v-if="phase === 'integrity'"
                            v-model="integrityMode"
                            class="mt-2 w-fit"
                        />
                    </div>
                </div>
                <div class="flex items-center gap-2">
                    <button
                        type="button"
                        :disabled="bulkLoading[phase]"
                        class="settings-button"
                        @click="handleBulkJob(phase, 'missing')"
                    >
                        {{ bulkLoading[phase] ? 'Queuing…' : 'Missing' }}
                    </button>
                    <button
                        type="button"
                        :disabled="bulkLoading[phase]"
                        class="settings-button"
                        @click="confirmPhase = phase"
                    >
                        {{ bulkLoading[phase] ? 'Queuing…' : 'All' }}
                    </button>
                </div>

                <p v-if="bulkResults[phase]" class="text-dim w-full text-[13px] sm:pl-7.5">
                    <span class="text-emerald">{{ bulkResults[phase]?.submitted }} queued</span>,
                    {{ bulkResults[phase]?.skipped }} skipped<template
                        v-if="bulkResults[phase]?.skipped_failing"
                        >,
                        <NuxtLink
                            to="/settings?tab=jobs&subtab=failing"
                            class="text-amber-300 underline underline-offset-2"
                            title="These videos failed several times in a row on an unchanged file"
                            >{{ bulkResults[phase]?.skipped_failing }} failing skipped</NuxtLink
                        ></template
                    ><template v-if="bulkResults[phase]?.errors"
                        >,
                        <span class="text-lava"
                            >{{ bulkResults[phase]?.errors }} errors</span
                        ></template
                    >
                </p>
            </div>
        </SettingsSection>

        <SettingsSection title="Last scans">
            <p v-if="!scanHistory.length" class="text-dim px-4 py-6 text-center text-[13px]">
                The library was never scanned.
            </p>
            <div v-else class="overflow-x-auto">
                <table class="w-full text-left text-[13px] whitespace-nowrap tabular-nums">
                    <thead>
                        <tr class="text-dim border-border border-b">
                            <th class="py-2.5 pr-4 pl-4 font-medium sm:pl-5">Date</th>
                            <th class="py-2.5 pr-4 font-medium">Status</th>
                            <th class="py-2.5 pr-4 text-right font-medium">Found</th>
                            <th class="py-2.5 pr-4 text-right font-medium">Added</th>
                            <th class="py-2.5 pr-4 text-right font-medium">Moved</th>
                            <th class="py-2.5 pr-4 text-right font-medium">Missing</th>
                            <th
                                class="py-2.5 pr-4 text-right font-medium"
                                title="Same content as a video already there: not added again"
                            >
                                Copies
                            </th>
                            <th class="py-2.5 pr-4 text-right font-medium sm:pr-5">Duration</th>
                        </tr>
                    </thead>
                    <tbody>
                        <tr
                            v-for="scan in scanHistory"
                            :key="scan.id"
                            class="border-border border-b last:border-0"
                        >
                            <td class="py-2.5 pr-4 pl-4 text-white/85 sm:pl-5">
                                {{ formatDateTime(scan.started_at) }}
                            </td>
                            <td
                                class="py-2.5 pr-4 capitalize"
                                :class="SCAN_COLORS[scan.status] ?? 'text-dim'"
                            >
                                {{ scan.status }}
                            </td>
                            <td class="text-dim py-2.5 pr-4 text-right">{{ scan.files_found }}</td>
                            <td
                                class="py-2.5 pr-4 text-right"
                                :class="scan.videos_added > 0 ? 'text-emerald' : 'text-dim'"
                            >
                                {{ scan.videos_added }}
                            </td>
                            <td
                                class="py-2.5 pr-4 text-right"
                                :class="scan.videos_moved > 0 ? 'text-blue-300' : 'text-dim'"
                            >
                                {{ scan.videos_moved || 0 }}
                            </td>
                            <td
                                class="py-2.5 pr-4 text-right"
                                :class="scan.videos_removed > 0 ? 'text-amber-300' : 'text-dim'"
                            >
                                {{ scan.videos_removed || 0 }}
                            </td>
                            <td class="text-dim py-2.5 pr-4 text-right">
                                {{ scan.copies_found || 0 }}
                            </td>
                            <td class="text-dim py-2.5 pr-4 text-right sm:pr-5">
                                {{ formatDuration(scan.started_at, scan.completed_at) }}
                            </td>
                        </tr>
                    </tbody>
                </table>
            </div>
        </SettingsSection>

        <UiConfirmModal
            :visible="confirmPhase !== null"
            :title="`Run ${confirmPhase ? phaseLabel(confirmPhase).toLowerCase() : ''} on every video?`"
            confirm-label="Run on all"
            icon="heroicons:arrow-path"
            @close="confirmPhase = null"
            @confirm="confirmBulkAll"
        >
            <p v-if="confirmPhase === 'integrity'">
                Every video is checked again ({{ integrityMode }} mode), not just the ones never
                checked. The files are only read.
            </p>
            <p v-else>What every video already has is replaced, not just what is missing.</p>
            <p>
                With a large library this can take a long time and keeps the workers busy until it
                finishes.
            </p>
        </UiConfirmModal>
    </div>
</template>
