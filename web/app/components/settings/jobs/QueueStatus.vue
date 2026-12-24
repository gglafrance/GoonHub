<script setup lang="ts">
import type { BulkCancelPhase, BulkCancelResponse } from '~/types/jobs';

defineProps<{
    poolConfig: {
        metadata_workers: number;
        thumbnail_workers: number;
        sprites_workers: number;
        animated_thumbnails_workers: number;
        fingerprint_workers: number;
        integrity_workers: number;
    };
}>();

const emit = defineEmits<{
    cancelled: [result: BulkCancelResponse];
}>();

const jobStatusStore = useJobStatusStore();
const { phaseLabel, phaseIcon } = useJobFormatting();

const phases = [
    'metadata',
    'thumbnail',
    'sprites',
    'animated_thumbnails',
    'fingerprint',
    'integrity',
] as const;

const cancelPhase = ref<BulkCancelPhase | null>(null);

function phaseWaiting(phase: string): number {
    const p = jobStatusStore.byPhase[phase];
    return (p?.queued ?? 0) + (p?.pending ?? 0);
}

const running = (phase: string): number => jobStatusStore.byPhase[phase]?.running ?? 0;

function phaseHasJobs(phase: string): boolean {
    return phaseWaiting(phase) > 0 || running(phase) > 0;
}

const handleCancelled = (result: BulkCancelResponse) => {
    cancelPhase.value = null;
    emit('cancelled', result);
};
</script>

<template>
    <SettingsSection title="Queue" plain>
        <template #actions>
            <span
                class="flex items-center gap-1.5 text-[13px]"
                :class="jobStatusStore.isConnected ? 'text-dim' : 'text-amber-300'"
            >
                <span
                    class="h-1.5 w-1.5 rounded-full"
                    :class="jobStatusStore.isConnected ? 'bg-emerald' : 'bg-amber-400'"
                />
                {{ jobStatusStore.isConnected ? 'Live' : 'Disconnected' }}
            </span>
            <button
                v-if="jobStatusStore.isActive"
                type="button"
                class="settings-button"
                @click="cancelPhase = 'all'"
            >
                Cancel all
            </button>
        </template>

        <div
            class="settings-panel divide-border grid grid-cols-2 gap-px sm:grid-cols-3
                xl:grid-cols-6"
        >
            <div
                v-for="phase in phases"
                :key="phase"
                class="outline-border relative px-4 py-3 text-[13px] outline"
            >
                <div class="mb-1.5 flex h-6 items-center gap-1.5 font-medium text-white">
                    <Icon :name="phaseIcon(phase)" size="15" class="text-dim" />
                    {{ phaseLabel(phase) }}
                    <button
                        v-if="phaseHasJobs(phase)"
                        type="button"
                        class="text-dim hover:text-lava -mr-1.5 ml-auto flex h-6 w-6 items-center
                            justify-center rounded-md hover:bg-white/5"
                        :title="`Cancel the ${phaseLabel(phase)} jobs`"
                        :aria-label="`Cancel the ${phaseLabel(phase)} jobs`"
                        @click="cancelPhase = phase"
                    >
                        <Icon name="heroicons:x-mark" size="15" />
                    </button>
                </div>
                <div :class="running(phase) > 0 ? 'text-emerald' : 'text-dim'" class="tabular-nums">
                    {{ running(phase) }} of
                    {{ poolConfig[`${phase}_workers` as keyof typeof poolConfig] }} running
                </div>
                <div
                    :class="phaseWaiting(phase) > 0 ? 'text-amber-300' : 'text-dim'"
                    class="tabular-nums"
                >
                    {{ phaseWaiting(phase).toLocaleString() }} waiting
                </div>
            </div>
        </div>

        <SettingsJobsBulkCancelModal
            :visible="cancelPhase !== null"
            :phase="cancelPhase"
            @close="cancelPhase = null"
            @cancelled="handleCancelled"
        />
    </SettingsSection>
</template>
