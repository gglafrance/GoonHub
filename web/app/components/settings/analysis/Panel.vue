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
const { error, setError } = useSettingsMessage();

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

/** Called by the save bar, which shows the error when it throws */
const save = async (changes: Partial<Settings>) => {
    settings.value = await api.saveSettings(changes);
    await loadStatus();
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
    <div class="space-y-9">
        <SettingsNotice v-if="error" tone="error" :message="error" />

        <SettingsSection :title="title" :description="description">
            <div class="px-4 py-4 sm:px-5">
                <SettingsAnalysisRunPanel
                    v-if="status"
                    :status="status"
                    :facts="settings ? facts(settings, status) : []"
                    @start="(scope) => act(() => api.startRun(scope))"
                    @change="(action) => act(() => api.changeRun(action))"
                />
                <LoadingSpinner v-else-if="!error" />
            </div>
        </SettingsSection>

        <SettingsAnalysisForm v-if="settings" :groups="groups" :settings="settings" :save="save" />
    </div>
</template>
