<script setup lang="ts">
import type { FailingAction, FailingScene } from '~/types/jobs';
import {
    failingActionMessage,
    failingBulkBody,
    failingPhasesWithTotals,
    failingQueryString,
    failingTotal,
} from '~/utils/failingScenes';

// Failing (scene, phase): failed several times in a row on an unchanged file. The "missing"
// runs and the automatic retries skip them; Retry queues the job anyway, Clear forgets the
// failures. No action here touches a file.
const { fetchFailingScenes, retryFailingScene, clearFailingScene, bulkFailingScenes } =
    useApiJobs();

const { phaseLabel } = useJobFormatting();

const loading = ref(true);
const actionLoading = ref<string | null>(null);
const error = ref('');
const message = ref('');

const items = ref<FailingScene[]>([]);
const totals = ref<Record<string, number>>({});
const threshold = ref(0);
const total = ref(0);
const page = ref(1);
const limit = 25;
const phase = ref('');
const search = ref('');
const selected = ref<number[]>([]);
const confirmAction = ref<FailingAction | null>(null);

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / limit)));
const allTotal = computed(() => failingTotal(totals.value));
const phases = computed(() => failingPhasesWithTotals(totals.value));
const phaseOptions = computed(() => [
    { value: '', label: `All ${allTotal.value}` },
    ...phases.value.map((p) => ({
        value: p as string,
        label: `${phaseLabel(p)} ${totals.value[p]}`,
    })),
]);
const bulkTarget = computed(() =>
    selected.value.length > 0 ? `${selected.value.length} selected` : `all ${total.value}`,
);

const load = async () => {
    loading.value = true;
    error.value = '';
    try {
        const list = await fetchFailingScenes(
            failingQueryString({ phase: phase.value, q: search.value, page: page.value, limit }),
        );
        items.value = list.data ?? [];
        totals.value = list.totals ?? {};
        threshold.value = list.threshold;
        total.value = list.total;
        if (page.value > 1 && items.value.length === 0 && list.total > 0) {
            page.value = Math.ceil(list.total / limit);
            await load();
        }
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to load failing scenes';
    } finally {
        loading.value = false;
    }
};

const showMessage = (text: string) => {
    message.value = text;
    setTimeout(() => {
        if (message.value === text) message.value = '';
    }, 4000);
};

const runRowAction = async (action: FailingAction, id: number) => {
    actionLoading.value = `${action}-${id}`;
    error.value = '';
    try {
        const res = action === 'retry' ? await retryFailingScene(id) : await clearFailingScene(id);
        selected.value = selected.value.filter((x) => x !== id);
        showMessage(failingActionMessage(action, res.result));
        await load();
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : `Failed to ${action}`;
    } finally {
        actionLoading.value = null;
    }
};

const runBulkAction = async () => {
    const action = confirmAction.value;
    confirmAction.value = null;
    if (!action) return;
    actionLoading.value = `bulk-${action}`;
    error.value = '';
    try {
        const res = await bulkFailingScenes(
            failingBulkBody(action, selected.value, { phase: phase.value, q: search.value }),
        );
        selected.value = [];
        showMessage(failingActionMessage(action, res.result));
        await load();
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : `Failed to ${action}`;
    } finally {
        actionLoading.value = null;
    }
};

const setPhase = (value: string) => {
    phase.value = value;
    page.value = 1;
    selected.value = [];
    load();
};

let searchTimer: ReturnType<typeof setTimeout> | undefined;
watch(search, () => {
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => {
        page.value = 1;
        selected.value = [];
        load();
    }, 300);
});

const goToPage = (p: number) => {
    page.value = Math.min(Math.max(1, p), totalPages.value);
    load();
};

onMounted(load);
onBeforeUnmount(() => clearTimeout(searchTimer));
</script>

<template>
    <div class="space-y-4">
        <p class="text-dim max-w-3xl text-[13px]">
            They failed {{ threshold || 'several' }} times in a row on the same file. Missing runs
            and automatic retries skip them until the file changes. Retry queues the job anyway,
            Clear forgets the failures. The files are never touched.
        </p>

        <div class="flex flex-wrap items-center gap-3">
            <UiSegmented
                :model-value="phase"
                :options="phaseOptions"
                label="Kind of job"
                @update:model-value="setPhase"
            />
            <div class="relative min-w-48 flex-1">
                <Icon
                    name="heroicons:magnifying-glass"
                    size="16"
                    class="text-dim absolute top-1/2 left-3 -translate-y-1/2"
                />
                <input
                    v-model="search"
                    type="search"
                    placeholder="Text of the error"
                    aria-label="Text of the error"
                    class="settings-input w-full pl-9"
                />
            </div>
            <button type="button" class="settings-button" @click="load">Refresh</button>
        </div>

        <SettingsNotice v-if="error" tone="error" :message="error" />
        <SettingsNotice v-if="message" tone="success" :message="message" />

        <div v-if="total > 0" class="flex flex-wrap items-center justify-between gap-3 text-[13px]">
            <span class="text-dim">
                {{ total.toLocaleString() }} failing{{
                    phase ? ` (${phaseLabel(phase).toLowerCase()})` : ''
                }}
            </span>
            <div class="flex flex-wrap items-center gap-2">
                <button
                    type="button"
                    :disabled="actionLoading !== null"
                    class="settings-button"
                    @click="confirmAction = 'retry'"
                >
                    Retry {{ bulkTarget }}
                </button>
                <button
                    type="button"
                    :disabled="actionLoading !== null"
                    class="settings-button"
                    @click="confirmAction = 'clear'"
                >
                    Clear {{ bulkTarget }}
                </button>
            </div>
        </div>

        <div class="settings-panel">
            <p v-if="loading && items.length === 0" class="text-dim py-10 text-center text-[13px]">
                Loading…
            </p>
            <p v-else-if="items.length === 0" class="text-dim py-10 text-center text-[13px]">
                {{
                    phase || search
                        ? 'No failing video matches.'
                        : 'Nothing keeps failing: every job succeeded or can still be retried.'
                }}
            </p>
            <SettingsJobsFailingTable
                v-else
                v-model:selected="selected"
                :items="items"
                :action-loading="actionLoading"
                @retry="(id: number) => runRowAction('retry', id)"
                @clear="(id: number) => runRowAction('clear', id)"
            />
        </div>

        <SettingsJobsPager
            v-if="total > limit"
            :page="page"
            :total-pages="totalPages"
            :total="total"
            @prev="goToPage(page - 1)"
            @next="goToPage(page + 1)"
        />

        <UiConfirmModal
            :visible="confirmAction !== null"
            :title="confirmAction === 'retry' ? 'Retry the failing videos?' : 'Clear the failures?'"
            :confirm-label="confirmAction === 'retry' ? 'Retry' : 'Clear'"
            :icon="confirmAction === 'retry' ? 'heroicons:arrow-path' : 'heroicons:x-mark'"
            @close="confirmAction = null"
            @confirm="runBulkAction"
        >
            <p v-if="confirmAction === 'retry'">
                This forgets the failures of
                <span class="text-white">{{ bulkTarget }}</span>
                and queues their job again.
            </p>
            <p v-else>
                This forgets the failures of
                <span class="text-white">{{ bulkTarget }}</span>
                without queuing anything: the next Missing run includes them again.
            </p>
        </UiConfirmModal>
    </div>
</template>
