<script setup lang="ts">
import type { CreatedWorker, RemoteWorker, WorkerInput } from '~/types/workers';

const props = defineProps<{
    worker: RemoteWorker;
}>();

const emit = defineEmits<{
    edit: [];
    changed: [];
    token: [created: CreatedWorker];
}>();

const { phaseLabel } = useJobFormatting();
const { updateWorker, rotateWorkerToken, deleteWorker } = useApiWorkers();

const busy = ref(false);
const error = ref('');
const confirm = ref<'rotate' | 'revoke' | 'delete' | null>(null);

const status = computed(() => workerStatus(props.worker.status));
const phases = computed(() => effectivePhases(props.worker));
const caps = computed(() => props.worker.capabilities);

const machineLabel = computed(() => {
    const w = props.worker;
    const parts = [
        w.hostname,
        w.os && w.arch ? `${w.os}/${w.arch}` : w.os,
        w.version && `v${w.version}`,
    ];
    return parts.filter(Boolean).join(', ') || 'registered';
});

async function run(fn: () => Promise<unknown>) {
    busy.value = true;
    error.value = '';
    try {
        await fn();
        emit('changed');
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Request failed';
    } finally {
        busy.value = false;
    }
}

const patch = (input: WorkerInput) => run(() => updateWorker(props.worker.id, input));

async function onConfirm() {
    const action = confirm.value;
    confirm.value = null;
    if (action === 'rotate') {
        await run(async () => emit('token', await rotateWorkerToken(props.worker.id)));
    } else if (action === 'revoke') {
        await patch({ revoke_token: true });
    } else if (action === 'delete') {
        await run(() => deleteWorker(props.worker.id));
    }
}

const enabled = computed({
    get: () => props.worker.enabled,
    set: (v: boolean) => patch({ enabled: v }),
});

const draining = computed({
    get: () => props.worker.draining,
    set: (v: boolean) => patch({ draining: v }),
});

const confirmTitles = {
    rotate: 'Generate a new token?',
    revoke: 'Revoke the token?',
    delete: 'Delete this worker?',
};
</script>

<template>
    <div class="settings-panel p-4 sm:p-5">
        <div class="flex flex-wrap items-start justify-between gap-x-6 gap-y-3">
            <div class="min-w-0">
                <div class="flex flex-wrap items-center gap-x-2.5 gap-y-1">
                    <span class="h-2 w-2 shrink-0 rounded-full" :class="status.dot" />
                    <h4 class="truncate text-sm font-semibold text-white">{{ worker.name }}</h4>
                    <span class="text-[13px]" :class="status.text">{{ status.label }}</span>
                    <span
                        v-if="worker.draining || worker.worker_draining"
                        class="text-[13px] text-amber-300"
                    >
                        finishing its jobs
                    </span>
                </div>
                <p v-if="worker.registered_at" class="text-dim mt-1 text-[13px]">
                    {{ machineLabel
                    }}<template v-if="worker.last_seen_at"
                        >, seen <NuxtTime :datetime="worker.last_seen_at" relative
                    /></template>
                </p>
            </div>
            <div class="flex items-center gap-5 text-[13px] text-white/80">
                <label class="flex items-center gap-2" title="Off: it gets no job at all">
                    Enabled
                    <UiToggle v-model="enabled" :disabled="busy" />
                </label>
                <label
                    class="flex items-center gap-2"
                    title="It finishes its jobs and takes no new one"
                >
                    No new jobs
                    <UiToggle v-model="draining" :disabled="busy || !worker.enabled" />
                </label>
            </div>
        </div>

        <SettingsNotice v-if="error" tone="error" :message="error" class="mt-3" />

        <dl class="mt-4 grid gap-x-6 gap-y-4 text-[13px] sm:grid-cols-2 lg:grid-cols-4">
            <div>
                <dt class="text-dim mb-1">Takes</dt>
                <dd class="text-white">
                    <span v-if="phases.length === 0" class="text-dim">nothing</span>
                    <span v-for="p in phases" :key="p" class="block">
                        {{ phaseLabel(p) }}
                        <span v-if="caps.slots?.[p]" class="text-dim">x{{ caps.slots[p] }}</span>
                    </span>
                    <span v-if="worker.max_concurrency" class="text-dim block">
                        at most {{ worker.max_concurrency }} at once
                    </span>
                </dd>
            </div>
            <div class="min-w-0">
                <dt class="text-dim mb-1">Reads the videos by</dt>
                <dd class="text-white">
                    {{ (caps.input_modes ?? []).join(', ') || 'unknown' }}
                    <span
                        v-for="m in worker.path_mappings"
                        :key="m.server_prefix"
                        class="text-dim block truncate font-mono text-xs"
                        :title="`${m.server_prefix} -> ${m.local_prefix}`"
                    >
                        {{ m.server_prefix }} → {{ m.local_prefix }}
                    </span>
                    <span
                        v-if="!caps.audio_fingerprint && phases.includes('fingerprint')"
                        class="block text-amber-300"
                    >
                        no chromaprint: silent videos only
                    </span>
                </dd>
            </div>
            <div>
                <dt class="text-dim mb-1">Jobs</dt>
                <dd class="text-white">
                    {{ worker.jobs_completed }} done,
                    <span :class="worker.jobs_failed ? 'text-lava' : ''"
                        >{{ worker.jobs_failed }} failed</span
                    >
                    <span class="text-dim block">
                        {{ worker.leases_expired }} expired, {{ worker.leases_released }} released,
                        {{ failureRate(worker) }}% lost
                    </span>
                </dd>
            </div>
            <div class="min-w-0">
                <dt class="text-dim mb-1">Machine</dt>
                <dd class="text-white">
                    {{ caps.accel ? `Encodes with ${caps.accel}` : 'Encodes on the CPU' }}
                    <span v-if="worker.free_disk_bytes" class="block">
                        {{ formatBytes(worker.free_disk_bytes) }} free
                    </span>
                    <span class="text-dim block">{{
                        worker.connection_mode === 'push' ? 'Push connection' : 'Pull connection'
                    }}</span>
                    <span
                        v-if="worker.push_url"
                        class="text-dim block truncate font-mono text-xs"
                        :title="worker.push_url"
                    >
                        {{ worker.push_url }}
                    </span>
                </dd>
            </div>
        </dl>

        <SettingsWorkersJobList v-if="worker.jobs.length" :jobs="worker.jobs" />

        <p
            v-if="worker.last_error"
            class="text-dim mt-3 truncate text-[13px]"
            :title="worker.last_error"
        >
            Last error<template v-if="worker.last_error_at">
                (<NuxtTime :datetime="worker.last_error_at" relative />)</template
            >: <span class="text-lava">{{ worker.last_error }}</span>
        </p>

        <div class="border-border mt-4 flex flex-wrap gap-2 border-t pt-4">
            <button type="button" class="settings-button" :disabled="busy" @click="emit('edit')">
                Edit
            </button>
            <button
                type="button"
                class="settings-button"
                :disabled="busy"
                @click="confirm = 'rotate'"
            >
                New token
            </button>
            <button
                v-if="worker.has_token"
                type="button"
                class="settings-button"
                :disabled="busy"
                @click="confirm = 'revoke'"
            >
                Revoke the token
            </button>
            <button
                type="button"
                class="settings-button-danger ml-auto"
                :disabled="busy"
                @click="confirm = 'delete'"
            >
                Delete
            </button>
        </div>

        <UiConfirmModal
            :visible="confirm !== null"
            :title="confirm ? confirmTitles[confirm] : ''"
            :confirm-label="
                confirm === 'delete' ? 'Delete' : confirm === 'revoke' ? 'Revoke' : 'Generate'
            "
            @close="confirm = null"
            @confirm="onConfirm"
        >
            <p v-if="confirm === 'rotate'">
                The current token stops working at once. Its jobs go back to the queue; configure
                the worker with the new token.
            </p>
            <p v-else-if="confirm === 'revoke'">
                The worker is refused until a new token is generated. Its jobs go back to the queue.
            </p>
            <p v-else>
                The worker and its token are removed; its jobs go back to the queue. Job history is
                kept.
            </p>
        </UiConfirmModal>
    </div>
</template>
