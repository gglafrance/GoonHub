<script setup lang="ts">
import type { ConnectionMode, CreatedWorker, RemotePhase, RemoteWorker } from '~/types/workers';

const { phaseLabel } = useJobFormatting();

const props = defineProps<{
    visible: boolean;
    // null = create a worker
    worker: RemoteWorker | null;
}>();

const emit = defineEmits<{
    close: [];
    // the created worker with its token, null after an edit
    saved: [created: CreatedWorker | null];
}>();

const { createWorker, updateWorker } = useApiWorkers();

const name = ref('');
const mode = ref<ConnectionMode>('pull');
const pushUrl = ref('');
const phases = ref<RemotePhase[]>([]);
const maxConcurrency = ref(0);
const loading = ref(false);
const error = ref('');

const isEdit = computed(() => props.worker !== null);

watch(
    () => props.visible,
    (visible) => {
        if (!visible) return;
        const w = props.worker;
        name.value = w?.name ?? '';
        mode.value = w?.connection_mode ?? 'pull';
        pushUrl.value = w?.push_url ?? '';
        phases.value = w ? [...w.allowed_phases] : REMOTE_PHASES.map((p) => p.id);
        maxConcurrency.value = w?.max_concurrency ?? 0;
        error.value = '';
    },
);

function togglePhase(p: RemotePhase) {
    phases.value = phases.value.includes(p)
        ? phases.value.filter((x) => x !== p)
        : [...phases.value, p];
}

async function submit() {
    loading.value = true;
    error.value = '';
    const input = {
        name: name.value.trim(),
        connection_mode: mode.value,
        push_url: pushUrl.value.trim(),
        allowed_phases: phases.value,
        max_concurrency: Math.max(0, Math.min(64, Math.round(maxConcurrency.value || 0))),
    };
    try {
        if (props.worker) {
            await updateWorker(props.worker.id, input);
            emit('saved', null);
        } else {
            emit('saved', await createWorker(input));
        }
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to save the worker';
    } finally {
        loading.value = false;
    }
}
</script>

<template>
    <Teleport to="body">
        <div
            v-if="visible"
            class="settings-page fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4
                backdrop-blur-sm"
            @click.self="emit('close')"
        >
            <div class="border-border bg-panel w-full max-w-md rounded-xl border p-5 shadow-2xl">
                <h3 class="mb-4 text-base font-semibold text-white">
                    {{ isEdit ? 'Edit worker' : 'Add worker' }}
                </h3>

                <SettingsNotice v-if="error" tone="error" :message="error" class="mb-4" />

                <form class="space-y-4" @submit.prevent="submit">
                    <div>
                        <label class="mb-1.5 block text-[13px] text-white/80"> Name </label>
                        <input
                            v-model="name"
                            type="text"
                            maxlength="100"
                            class="settings-input w-full"
                            placeholder="e.g. gaming-pc, mac-mini"
                        />
                    </div>

                    <div>
                        <label class="mb-1.5 block text-[13px] text-white/80"> Connection </label>
                        <UiSegmented
                            v-model="mode"
                            :options="[
                                { value: 'pull', label: 'Pull (worker connects)' },
                                { value: 'push', label: 'Push (server assigns)' },
                            ]"
                            label="Connection"
                        />
                        <p class="text-dim mt-1 text-[13px]">
                            The worker reports its mode when it registers; push workers also send
                            their URL.
                        </p>
                    </div>

                    <div v-if="mode === 'push'">
                        <label class="mb-1.5 block text-[13px] text-white/80"> Push URL </label>
                        <input
                            v-model="pushUrl"
                            type="text"
                            class="settings-input w-full font-mono"
                            placeholder="http://worker-1.tailnet.ts.net:9090"
                        />
                    </div>

                    <div>
                        <label class="mb-1.5 block text-[13px] text-white/80"> Kinds of job </label>
                        <div class="flex flex-wrap gap-2">
                            <button
                                v-for="p in REMOTE_PHASES"
                                :key="p.id"
                                type="button"
                                class="flex items-center gap-1.5 rounded-lg border px-2.5 py-1.5
                                    text-[13px] transition-all"
                                :class="
                                    phases.includes(p.id)
                                        ? 'border-lava/30 bg-lava/10 text-white'
                                        : 'border-border text-dim hover:text-white'
                                "
                                @click="togglePhase(p.id)"
                            >
                                <Icon :name="p.icon" size="13" />
                                {{ phaseLabel(p.id) }}
                            </button>
                        </div>
                    </div>

                    <div class="flex items-center justify-between gap-4">
                        <div>
                            <label class="text-sm font-medium text-white">Jobs at once</label>
                            <p class="text-dim text-[13px]">
                                All kinds together. 0 follows the worker's own config.
                            </p>
                        </div>
                        <input
                            v-model.number="maxConcurrency"
                            type="number"
                            min="0"
                            max="64"
                            class="settings-input w-20 shrink-0 text-center"
                        />
                    </div>

                    <div class="flex justify-end gap-2 pt-2">
                        <button type="button" class="settings-button" @click="emit('close')">
                            Cancel
                        </button>
                        <button
                            type="submit"
                            :disabled="loading || !name.trim()"
                            class="settings-button-primary"
                        >
                            {{ loading ? 'Saving…' : isEdit ? 'Update' : 'Create' }}
                        </button>
                    </div>
                </form>
            </div>
        </div>
    </Teleport>
</template>
