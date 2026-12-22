<script
    setup
    lang="ts"
    generic="Settings extends Record<keyof Settings, unknown>, Status extends AnalysisStatus"
>
import type { AnalysisFieldGroup, AnalysisKind, AnalysisStatus } from '~/types/analysis';

// State, library run and settings of one analysis of the fingerprints
const props = defineProps<{
    kind: AnalysisKind;
    title: string;
    description: string;
    groups: AnalysisFieldGroup<Settings>[];
    /** Short lines about what the analysis found */
    facts: (settings: Settings, status: Status) => string[];
}>();

const api = useApiAnalysis<Settings, Status>(props.kind);
const { message, error, setMessage, setError } = useSettingsMessage();

const settings = shallowRef<Settings | null>(null);
const status = shallowRef<Status | null>(null);

const loadStatus = async () => {
    try {
        status.value = await api.getStatus();
    } catch (e: unknown) {
        setError(e, 'Failed to load the state of the analysis');
    }
};

const load = async () => {
    try {
        settings.value = await api.getSettings();
    } catch (e: unknown) {
        setError(e, 'Failed to load the settings');
    }
};

const save = async (changes: Partial<Settings>) => {
    try {
        settings.value = await api.saveSettings(changes);
        setMessage('Settings saved');
        await loadStatus();
    } catch (e: unknown) {
        setError(e, 'Failed to save the settings');
    }
};

const act = async (action: () => Promise<unknown>) => {
    try {
        await action();
    } catch (e: unknown) {
        setError(e, 'Request failed');
    }
    await loadStatus();
};

// Followed closely only while something runs
const { start } = usePollingTimer(() => {
    if (!status.value || status.value.run?.status === 'running' || status.value.counts.pending > 0)
        loadStatus();
}, 3000);

onMounted(() => {
    load();
    start();
});
</script>

<template>
    <div class="space-y-6">
        <p
            v-if="message"
            role="status"
            class="border-emerald/20 bg-emerald/5 text-emerald rounded-lg border px-3 py-2 text-xs"
        >
            {{ message }}
        </p>
        <p
            v-if="error"
            role="alert"
            class="border-lava/20 bg-lava/5 text-lava rounded-lg border px-3 py-2 text-xs"
        >
            {{ error }}
        </p>

        <div class="glass-panel p-5">
            <h3 class="mb-2 text-sm font-semibold text-white">{{ title }}</h3>
            <p class="text-dim mb-4 text-xs">{{ description }}</p>
            <ul v-if="settings && status" class="mb-4 text-xs text-white/80">
                <li v-for="fact in facts(settings, status)" :key="fact">{{ fact }}</li>
            </ul>
            <SettingsAnalysisRunPanel
                v-if="status"
                :status="status"
                @start="(scope) => act(() => api.startRun(scope))"
                @change="(action) => act(() => api.changeRun(action))"
            />
            <LoadingSpinner v-else-if="!error" />
        </div>

        <SettingsAnalysisForm v-if="settings" :groups="groups" :settings="settings" @save="save" />
    </div>
</template>
