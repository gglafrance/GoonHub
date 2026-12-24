<script setup lang="ts">
import type { DLQEntry, DLQListResponse } from '~/types/jobs';

const { formatDateTime } = useDateFormatter();
const { phaseLabel, phaseIcon } = useJobFormatting();

const { fetchDLQ, retryFromDLQ, abandonDLQ } = useApi();

const loading = ref(true);
const actionLoading = ref<string | null>(null);
const error = ref('');
const message = ref('');

const entries = ref<DLQEntry[]>([]);
const selectedEntryId = ref<string | null>(null);
const stats = ref({ pending_review: 0, retrying: 0, abandoned: 0, total: 0 });
const total = ref(0);
const page = ref(1);
const limit = ref(25);
const statusFilter = ref<string>('');

const filters = computed(() => [
    { value: '', label: `All ${stats.value.total}` },
    { value: 'pending_review', label: `To review ${stats.value.pending_review}` },
    { value: 'retrying', label: `Retrying ${stats.value.retrying}` },
    { value: 'abandoned', label: `Abandoned ${stats.value.abandoned}` },
]);
const STATUS: Record<string, string> = {
    pending_review: 'to review',
    retrying: 'retrying',
    abandoned: 'abandoned',
};

const totalPages = computed(() => Math.ceil(total.value / limit.value));

const loadDLQ = async () => {
    loading.value = true;
    error.value = '';
    try {
        const data: DLQListResponse = await fetchDLQ(page.value, limit.value, statusFilter.value);
        entries.value = data.data || [];
        stats.value = data.stats;
        total.value = data.total;
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to load DLQ entries';
    } finally {
        loading.value = false;
    }
};

const handleRetry = async (jobId: string) => {
    actionLoading.value = jobId;
    error.value = '';
    message.value = '';
    try {
        await retryFromDLQ(jobId);
        message.value = 'Job resubmitted successfully';
        setTimeout(() => {
            message.value = '';
        }, 3000);
        loadDLQ();
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to retry job';
    } finally {
        actionLoading.value = null;
    }
};

const handleAbandon = async (jobId: string) => {
    actionLoading.value = jobId;
    error.value = '';
    message.value = '';
    try {
        await abandonDLQ(jobId);
        message.value = 'Entry marked as abandoned';
        setTimeout(() => {
            message.value = '';
        }, 3000);
        loadDLQ();
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to abandon entry';
    } finally {
        actionLoading.value = null;
    }
};

const changeFilter = (status: string) => {
    statusFilter.value = status;
    page.value = 1;
    loadDLQ();
};

const prevPage = () => {
    if (page.value > 1) {
        page.value--;
        loadDLQ();
    }
};

const nextPage = () => {
    if (page.value < totalPages.value) {
        page.value++;
        loadDLQ();
    }
};

const formatTime = (dateStr: string): string => formatDateTime(dateStr);

const statusClass = (status: string): string => {
    switch (status) {
        case 'pending_review':
            return 'bg-amber-500/15 text-amber-400 border-amber-500/30';
        case 'retrying':
            return 'bg-blue-500/15 text-blue-400 border-blue-500/30';
        case 'abandoned':
            return 'bg-white/5 text-dim border-white/10';
        default:
            return 'bg-white/5 text-dim border-white/10';
    }
};

onMounted(() => {
    loadDLQ();
});
</script>

<template>
    <div class="space-y-4">
        <div class="flex flex-wrap items-center justify-between gap-3">
            <UiSegmented
                :model-value="statusFilter"
                :options="filters"
                label="Status"
                @update:model-value="changeFilter"
            />
            <button type="button" class="settings-button" @click="loadDLQ">Refresh</button>
        </div>

        <SettingsNotice v-if="error" tone="error" :message="error" />
        <SettingsNotice v-if="message" tone="success" :message="message" />

        <div class="settings-panel">
            <p v-if="loading" class="text-dim py-10 text-center text-[13px]">Loading…</p>
            <p v-else-if="entries.length === 0" class="text-dim py-10 text-center text-[13px]">
                {{ statusFilter ? 'No job with this status.' : 'No job was given up.' }}
            </p>
            <div v-else class="overflow-x-auto">
                <table class="w-full text-left text-[13px]">
                    <thead>
                        <tr class="text-dim border-border border-b whitespace-nowrap">
                            <th class="px-4 py-2.5 font-medium">Video</th>
                            <th class="py-2.5 pr-4 font-medium">Job</th>
                            <th class="py-2.5 pr-4 font-medium">Status</th>
                            <th class="py-2.5 pr-4 text-right font-medium">Failures</th>
                            <th class="py-2.5 pr-4 font-medium">Since</th>
                            <th class="py-2.5 pr-4" />
                        </tr>
                    </thead>
                    <tbody>
                        <template v-for="entry in entries" :key="entry.job_id">
                            <tr
                                class="border-border h-12 cursor-pointer border-b last:border-0
                                    hover:bg-white/3"
                                :class="{ 'bg-white/3': selectedEntryId === entry.job_id }"
                                title="Show the error"
                                @click="
                                    selectedEntryId =
                                        selectedEntryId === entry.job_id ? null : entry.job_id
                                "
                            >
                                <td class="max-w-64 min-w-40 truncate px-4 text-white">
                                    {{ entry.scene_title || `Scene #${entry.scene_id}` }}
                                </td>
                                <td class="text-dim pr-4 whitespace-nowrap">
                                    <span class="flex items-center gap-1.5">
                                        <Icon :name="phaseIcon(entry.phase)" size="15" />
                                        {{ phaseLabel(entry.phase) }}
                                    </span>
                                </td>
                                <td class="pr-4 whitespace-nowrap">
                                    <span
                                        class="inline-block rounded-md border px-1.5 py-px text-xs
                                            font-medium"
                                        :class="statusClass(entry.status)"
                                    >
                                        {{ STATUS[entry.status] ?? entry.status }}
                                    </span>
                                </td>
                                <td class="text-lava pr-4 text-right tabular-nums">
                                    {{ entry.failure_count }}
                                </td>
                                <td class="text-dim pr-4 whitespace-nowrap tabular-nums">
                                    {{ formatTime(entry.created_at) }}
                                </td>
                                <td class="pr-3">
                                    <div
                                        v-if="entry.status === 'pending_review'"
                                        class="flex items-center justify-end gap-2"
                                    >
                                        <button
                                            type="button"
                                            :disabled="actionLoading !== null"
                                            class="settings-button h-7 px-2.5"
                                            @click.stop="handleRetry(entry.job_id)"
                                        >
                                            Retry
                                        </button>
                                        <button
                                            type="button"
                                            :disabled="actionLoading !== null"
                                            class="settings-button h-7 border-transparent px-2.5"
                                            @click.stop="handleAbandon(entry.job_id)"
                                        >
                                            Abandon
                                        </button>
                                    </div>
                                </td>
                            </tr>
                            <tr
                                v-if="selectedEntryId === entry.job_id"
                                class="border-border border-b bg-white/3 last:border-0"
                            >
                                <td colspan="6" class="px-4 pt-1 pb-4">
                                    <code class="text-lava text-xs break-all whitespace-pre-wrap">{{
                                        entry.last_error || 'No error details'
                                    }}</code>
                                </td>
                            </tr>
                        </template>
                    </tbody>
                </table>
            </div>
        </div>

        <SettingsJobsPager
            v-if="total > limit"
            :page="page"
            :total-pages="totalPages"
            :total="total"
            @prev="prevPage"
            @next="nextPage"
        />
    </div>
</template>
