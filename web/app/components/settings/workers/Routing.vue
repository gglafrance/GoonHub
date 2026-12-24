<script setup lang="ts">
import type { RemotePhase, RemoteWorker, RoutingMode, WorkerRouting } from '~/types/workers';

const props = defineProps<{
    routing: WorkerRouting;
    workers: RemoteWorker[];
}>();

const emit = defineEmits<{
    updated: [];
}>();

const { updateWorkerRouting } = useApiWorkers();
const { phaseLabel } = useJobFormatting();

const saving = ref<RemotePhase | null>(null);
const error = ref('');

const unserved = computed(() => unservedRemotePhases(props.routing.effective, props.workers));

const modes = ROUTING_MODES.map((m) => ({ value: m.id, label: m.label }));
const modeHint = (phase: RemotePhase) =>
    ROUTING_MODES.find((m) => m.id === props.routing.effective[phase])?.hint;

async function setMode(phase: RemotePhase, mode: RoutingMode) {
    if (!props.routing.enabled || saving.value || props.routing.effective[phase] === mode) return;
    saving.value = phase;
    error.value = '';
    try {
        const overrides: Record<string, RoutingMode | ''> = { ...props.routing.overrides };
        // Back to the config default: drop the override
        overrides[phase] = props.routing.defaults[phase] === mode ? '' : mode;
        await updateWorkerRouting(overrides);
        emit('updated');
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to update the routing';
    } finally {
        saving.value = null;
    }
}
</script>

<template>
    <SettingsSection
        title="Who does each job"
        description="Applied right away. Metadata and thumbnails always run on the server."
    >
        <div v-if="error || !routing.enabled" class="p-4 sm:px-5">
            <SettingsNotice v-if="error" tone="error" :message="error" />
            <SettingsNotice v-else tone="info" message="Applies once workers can connect." />
        </div>
        <SettingsRow v-for="phase in REMOTE_PHASES" :key="phase.id" :label="phaseLabel(phase.id)">
            <template #hint>
                <span v-if="unserved.includes(phase.id)" class="text-amber-300">
                    No online worker takes these jobs: they wait in the queue.
                </span>
                <template v-else>{{ modeHint(phase.id) }}</template>
            </template>
            <UiSegmented
                :model-value="routing.effective[phase.id]"
                :options="modes"
                :label="phaseLabel(phase.id)"
                @update:model-value="setMode(phase.id, $event as RoutingMode)"
            />
        </SettingsRow>
    </SettingsSection>
</template>
