<script setup lang="ts">
import type { CreatedWorker, RemoteWorker, WorkersListResponse } from '~/types/workers';

const { fetchWorkers } = useApiWorkers();

const state = ref<WorkersListResponse | null>(null);
const loading = ref(true);
const error = ref('');
const showCreate = ref(false);
const editing = ref<RemoteWorker | null>(null);
const created = ref<CreatedWorker | null>(null);

let timer: ReturnType<typeof setInterval> | null = null;

async function load(silent = false) {
    if (!silent) loading.value = true;
    try {
        state.value = await fetchWorkers();
        error.value = '';
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to load workers';
    } finally {
        loading.value = false;
    }
}

function onSaved(result: CreatedWorker | null) {
    showCreate.value = false;
    editing.value = null;
    if (result) created.value = result;
    load(true);
}

function onToken(result: CreatedWorker) {
    created.value = result;
    load(true);
}

onMounted(() => {
    load();
    // Status, last seen and job progress follow the heartbeats
    timer = setInterval(() => load(true), 5000);
});

onUnmounted(() => {
    if (timer) clearInterval(timer);
});
</script>

<template>
    <div class="space-y-9">
        <SettingsNotice v-if="error" tone="error" :message="error" />
        <SettingsNotice v-if="state && !state.enabled" tone="warning">
            Workers cannot connect: <code class="font-mono text-xs">workers.enabled</code> is false
            in the server config, so everything runs on the server. You can still prepare workers
            and tokens here.
        </SettingsNotice>

        <SettingsLoading v-if="loading && !state" />

        <template v-if="state">
            <SettingsSection
                title="Machines"
                description="Computers running goonhub-worker. When one stops, its jobs go back to the queue."
                plain
            >
                <template #actions>
                    <button
                        type="button"
                        class="settings-button-primary"
                        @click="showCreate = true"
                    >
                        <Icon name="heroicons:plus" size="16" />
                        Add worker
                    </button>
                </template>

                <p
                    v-if="state.workers.length === 0"
                    class="settings-panel text-dim px-4 py-8 text-center text-[13px]"
                >
                    No worker yet. Add one, then start goonhub-worker with its token.
                </p>
                <div v-else class="space-y-3">
                    <SettingsWorkersCard
                        v-for="w in state.workers"
                        :key="w.id"
                        :worker="w"
                        @edit="editing = w"
                        @changed="load(true)"
                        @token="onToken"
                    />
                </div>
            </SettingsSection>

            <SettingsWorkersRouting
                :routing="state.routing"
                :workers="state.workers"
                @updated="load(true)"
            />

            <p class="text-dim text-[13px]">
                Workers report every {{ state.settings.heartbeat_interval_sec }} s, are offline
                after {{ state.settings.offline_after_sec }} s and hold a job for
                {{ state.settings.lease_duration_sec }} s without news<template
                    v-if="state.settings.public_url"
                    >. They read the videos from
                    <span class="font-mono text-xs break-all">{{
                        state.settings.public_url
                    }}</span></template
                >.
            </p>
        </template>

        <SettingsWorkersEditModal
            :visible="showCreate || editing !== null"
            :worker="editing"
            @close="
                showCreate = false;
                editing = null;
            "
            @saved="onSaved"
        />

        <SettingsWorkersTokenModal
            :visible="created !== null"
            :created="created"
            @close="created = null"
        />
    </div>
</template>
