<script setup lang="ts">
import type { HistoryPurgeInfo, HistoryPurgeResult } from '~/types/jobs';

const props = defineProps<{
    visible: boolean;
}>();

const emit = defineEmits<{
    close: [];
    purged: [result: HistoryPurgeResult];
}>();

const { fetchHistoryPurge, purgeHistory } = useApiJobs();

const info = ref<HistoryPurgeInfo | null>(null);
const loadingPreview = ref(false);
const purging = ref(false);
const error = ref('');

const preview = computed(() => info.value?.preview ?? null);
const settings = computed(() => info.value?.settings ?? null);

const loadPreview = async () => {
    loadingPreview.value = true;
    error.value = '';
    try {
        info.value = await fetchHistoryPurge();
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to count purgeable jobs';
    } finally {
        loadingPreview.value = false;
    }
};

watch(
    () => props.visible,
    (open) => {
        if (open) {
            info.value = null;
            loadPreview();
        }
    },
);

const handleConfirm = async () => {
    purging.value = true;
    error.value = '';
    try {
        const response = await purgeHistory();
        emit('purged', response.result);
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to purge job history';
    } finally {
        purging.value = false;
    }
};

const handleClose = () => {
    if (purging.value) return;
    emit('close');
};
</script>

<template>
    <Teleport to="body">
        <div
            v-if="visible"
            class="settings-page fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4
                backdrop-blur-sm"
            @click.self="handleClose"
        >
            <div class="border-border bg-panel w-full max-w-sm rounded-xl border p-5 shadow-2xl">
                <h3 class="mb-2 text-base font-semibold text-white">Purge the history?</h3>
                <SettingsNotice v-if="error" tone="error" :message="error" class="mb-4" />

                <div v-if="loadingPreview" class="text-dim py-4 text-center text-[13px]">
                    Counting old jobs…
                </div>
                <template v-else-if="preview && settings">
                    <p class="text-dim mb-3 text-[13px]">
                        <template v-if="preview.total > 0">
                            <span class="text-white">{{ preview.total.toLocaleString() }}</span>
                            finished job{{ preview.total === 1 ? '' : 's' }} will be deleted from
                            the history for good. Waiting and running jobs and dead letters are
                            kept.
                        </template>
                        <template v-else> No job is old enough to be purged. </template>
                    </p>
                    <div
                        class="mb-4 space-y-1 rounded-lg border border-white/5 bg-white/2 px-3 py-2
                            text-[13px]"
                    >
                        <div class="flex justify-between">
                            <span class="text-dim">
                                Completed
                                <template v-if="settings.completed_enabled">
                                    (older than {{ settings.completed_retention }})
                                </template>
                            </span>
                            <span class="text-emerald-400">{{
                                preview.completed.toLocaleString()
                            }}</span>
                        </div>
                        <div class="flex justify-between">
                            <span class="text-dim">Cancelled</span>
                            <span class="text-amber-400">{{
                                preview.cancelled.toLocaleString()
                            }}</span>
                        </div>
                        <div class="flex justify-between">
                            <span class="text-dim">
                                Failed
                                <template v-if="settings.failed_enabled">
                                    (older than {{ settings.failed_retention }})
                                </template>
                            </span>
                            <span class="text-lava">{{ preview.failed.toLocaleString() }}</span>
                        </div>
                        <div class="flex justify-between">
                            <span class="text-dim">Timed out</span>
                            <span class="text-orange-400">{{
                                preview.timed_out.toLocaleString()
                            }}</span>
                        </div>
                    </div>
                </template>

                <div class="flex justify-end gap-2">
                    <button :disabled="purging" class="settings-button" @click="handleClose">
                        Cancel
                    </button>
                    <button
                        :disabled="purging || loadingPreview || !preview || preview.total === 0"
                        class="settings-button-danger"
                        @click="handleConfirm"
                    >
                        {{ purging ? 'Purging…' : 'Purge now' }}
                    </button>
                </div>
            </div>
        </div>
    </Teleport>
</template>
