<script setup lang="ts">
import type { BulkCancelPhase, BulkCancelResponse } from '~/types/jobs';

const props = defineProps<{
    visible: boolean;
    phase: BulkCancelPhase | null;
}>();

const emit = defineEmits<{
    close: [];
    cancelled: [result: BulkCancelResponse];
}>();

const { cancelJobsBulk } = useApiJobs();
const jobStatusStore = useJobStatusStore();
const { phaseLabel } = useJobFormatting();

const includeRunning = ref(false);
const loading = ref(false);
const error = ref('');

// Live counts (SSE): pending in the database, queued in the worker pools, running.
const counts = computed(() => {
    if (!props.phase) return { pending: 0, queued: 0, running: 0 };
    if (props.phase === 'all') {
        return {
            pending: jobStatusStore.totalPending,
            queued: jobStatusStore.totalQueued,
            running: jobStatusStore.totalRunning,
        };
    }
    const p = jobStatusStore.byPhase[props.phase];
    return { pending: p?.pending ?? 0, queued: p?.queued ?? 0, running: p?.running ?? 0 };
});

const waiting = computed(() => counts.value.pending + counts.value.queued);
const total = computed(() => waiting.value + (includeRunning.value ? counts.value.running : 0));

const confirmLabel = computed(() => {
    if (total.value === 0) return 'Cancel jobs';
    return `Cancel ${total.value.toLocaleString()} job${total.value === 1 ? '' : 's'}`;
});

const title = computed(() =>
    props.phase === 'all'
        ? 'Cancel all jobs?'
        : `Cancel the ${phaseLabel(props.phase ?? '').toLowerCase()} jobs?`,
);

watch(
    () => props.visible,
    (open) => {
        if (open) {
            includeRunning.value = false;
            error.value = '';
        }
    },
);

const handleConfirm = async () => {
    if (!props.phase) return;
    error.value = '';
    loading.value = true;
    try {
        const result = await cancelJobsBulk(props.phase, includeRunning.value);
        emit('cancelled', result);
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to cancel jobs';
    } finally {
        loading.value = false;
    }
};

const handleClose = () => {
    if (loading.value) return;
    emit('close');
};
</script>

<template>
    <Teleport to="body">
        <div
            v-if="visible && phase"
            class="settings-page fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4
                backdrop-blur-sm"
            @click.self="handleClose"
        >
            <div class="border-border bg-panel w-full max-w-sm rounded-xl border p-5 shadow-2xl">
                <h3 class="mb-2 text-base font-semibold text-white">{{ title }}</h3>
                <SettingsNotice v-if="error" tone="error" :message="error" class="mb-4" />
                <p class="text-dim mb-3 text-[13px]">
                    All
                    <span class="text-white">{{ waiting.toLocaleString() }}</span>
                    waiting job{{ waiting === 1 ? '' : 's' }}
                    {{ phase === 'all' ? 'of every kind' : `(${phaseLabel(phase).toLowerCase()})` }}
                    will not run. They stay in the history and can be started again later.
                </p>

                <div
                    class="mb-3 grid grid-cols-3 gap-2 rounded-lg border border-white/5 bg-white/2
                        px-3 py-2 text-[13px]"
                >
                    <div>
                        <div class="text-dim">Pending</div>
                        <div class="font-medium text-amber-400">
                            {{ counts.pending.toLocaleString() }}
                        </div>
                    </div>
                    <div>
                        <div class="text-dim">Queued</div>
                        <div class="font-medium text-amber-400">
                            {{ counts.queued.toLocaleString() }}
                        </div>
                    </div>
                    <div>
                        <div class="text-dim">Running</div>
                        <div class="font-medium text-emerald-400">
                            {{ counts.running.toLocaleString() }}
                        </div>
                    </div>
                </div>

                <label class="mb-4 flex cursor-pointer items-start gap-2">
                    <input
                        v-model="includeRunning"
                        type="checkbox"
                        class="accent-lava mt-0.5 h-4 w-4"
                        :disabled="loading"
                    />
                    <span class="text-[13px] text-white">
                        Also stop the running jobs
                        <span class="text-dim">({{ counts.running }})</span>
                        <span class="text-dim block text-[13px]">
                            Otherwise they finish normally.
                        </span>
                    </span>
                </label>

                <p class="text-dim mb-4 text-[13px]">
                    The counts are live and can still change a little.
                </p>

                <div class="flex justify-end gap-2">
                    <button :disabled="loading" class="settings-button" @click="handleClose">
                        Keep jobs
                    </button>
                    <button
                        :disabled="loading"
                        class="settings-button-danger"
                        @click="handleConfirm"
                    >
                        {{ loading ? 'Cancelling…' : confirmLabel }}
                    </button>
                </div>
            </div>
        </div>
    </Teleport>
</template>
