<script setup lang="ts">
import type { HistoryPurgeInfo, HistoryPurgeResult } from '~/types/jobs';

const emit = defineEmits<{
    purged: [result: HistoryPurgeResult];
}>();

const { fetchHistoryPurge } = useApiJobs();

const info = ref<HistoryPurgeInfo | null>(null);
const error = ref('');
const showModal = ref(false);

const settings = computed(() => info.value?.settings ?? null);
const lastRun = computed(() => info.value?.last_run ?? null);

const load = async () => {
    error.value = '';
    try {
        info.value = await fetchHistoryPurge();
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to load the purge settings';
    }
};

const handlePurged = (result: HistoryPurgeResult) => {
    showModal.value = false;
    emit('purged', result);
    load();
};

onMounted(load);
</script>

<template>
    <SettingsSection title="How long finished jobs are kept">
        <template #actions>
            <button
                type="button"
                :disabled="!settings"
                class="settings-button"
                @click="showModal = true"
            >
                Purge now
            </button>
        </template>

        <div class="text-dim space-y-1.5 px-4 py-3.5 text-[13px] sm:px-5">
            <p v-if="error" class="text-lava">{{ error }}</p>
            <template v-else-if="settings">
                <p>
                    Completed and cancelled jobs:
                    <span class="text-white">{{
                        settings.completed_enabled ? settings.completed_retention : 'forever'
                    }}</span
                    >. Failed and timed out jobs:
                    <span class="text-white">{{
                        settings.failed_enabled ? settings.failed_retention : 'forever'
                    }}</span
                    >. Checked every {{ settings.interval }}. Dead letters are never purged.
                </p>
                <p v-if="lastRun">
                    Last purge{{ lastRun.trigger === 'manual' ? ' (by hand)' : '' }}
                    <NuxtTime :datetime="lastRun.started_at" relative />:
                    {{ lastRun.total.toLocaleString() }} deleted.
                    <span v-if="lastRun.error" class="text-lava">{{ lastRun.error }}</span>
                </p>
                <p
                    title="processing.job_history_retention, processing.job_history_failed_retention, processing.job_history_purge_interval"
                >
                    Set in config.yaml, under
                    <code class="font-mono text-xs">processing.job_history_*</code>.
                </p>
            </template>
        </div>

        <SettingsJobsHistoryPurgeModal
            :visible="showModal"
            @close="showModal = false"
            @purged="handlePurged"
        />
    </SettingsSection>
</template>
