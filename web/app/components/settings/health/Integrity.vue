<script setup lang="ts">
import type { IntegrityFilter, IntegritySummary } from '~/types/integrity';

// Settings > Health > Corrupt files (docs/INTEGRITY_CHECK.md): counts per integrity status, the
// list of a status and the runs. Results need integrity:view, runs integrity:run. The checks
// only read the files: nothing here trashes or deletes anything.
const perms = useMyPermissions();
const canRun = computed(() => perms.has('integrity:run'));

const { getSummary } = useApiIntegrity();
const { message, error, setMessage, setError, clearMessages } = useSettingsMessage();

const loading = ref(true);
const summary = ref<IntegritySummary | null>(null);
const filter = ref<IntegrityFilter>('non_ok');
const listRef = ref<{ reload: () => void } | null>(null);

const chips = computed(() => (summary.value ? integrityChips(summary.value) : []));
const coverage = computed(() => (summary.value ? integrityCoverage(summary.value) : 0));

const loadSummary = async () => {
    try {
        summary.value = await getSummary();
    } catch (e: unknown) {
        setError(e, 'Failed to load the integrity checks');
    } finally {
        loading.value = false;
    }
};

const onQueued = (text: string) => {
    clearMessages();
    setMessage(text);
};
const onFailed = (e: unknown) => {
    clearMessages();
    setError(e, 'Failed to queue the checks');
};

// Finished checks refresh the counts and the list, at most every few seconds
const REFRESH_DELAY_MS = 3000;
let refreshTimer: ReturnType<typeof setTimeout> | null = null;
const scheduleRefresh = () => {
    if (refreshTimer) return;
    refreshTimer = setTimeout(() => {
        refreshTimer = null;
        loadSummary();
        listRef.value?.reload();
    }, REFRESH_DELAY_MS);
};
let unsubscribe: (() => void) | null = null;

onMounted(() => {
    loadSummary();
    unsubscribe = onSSEEvent(INTEGRITY_SSE_EVENT, scheduleRefresh);
});
onUnmounted(() => {
    unsubscribe?.();
    if (refreshTimer) clearTimeout(refreshTimer);
});
</script>

<template>
    <SettingsSection
        title="Corrupt files"
        description="Decodes the videos to find truncated or broken ones. It only reads the files, and never runs on its own."
        plain
    >
        <template v-if="summary" #actions>
            <p class="text-dim text-[13px]">
                {{ coverage }}% of {{ summary.total_scenes.toLocaleString() }} scenes
                checked<template v-if="summary.last_checked_at"
                    >, last <NuxtTime :datetime="summary.last_checked_at" relative
                /></template>
            </p>
        </template>

        <SettingsNotice v-if="message" tone="success" :message="message" class="mb-3" />
        <SettingsNotice v-if="error" tone="error" :message="error" class="mb-3" />

        <div v-if="loading" class="settings-panel"><SettingsLoading :rows="3" /></div>
        <template v-else-if="summary">
            <SettingsHealthIntegrityRunPanel
                v-if="canRun"
                :summary="summary"
                @queued="onQueued"
                @failed="onFailed"
            />

            <div class="my-3 flex flex-wrap gap-2">
                <button
                    v-for="chip in chips"
                    :key="chip.filter"
                    :class="[
                        `flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-[13px]
                        font-medium transition-all`,
                        chip.cls,
                        filter === chip.filter
                            ? 'ring-1 ring-white/40'
                            : 'opacity-80 hover:opacity-100',
                    ]"
                    :aria-pressed="filter === chip.filter"
                    @click="filter = chip.filter"
                >
                    {{ chip.label }}
                    <span class="tabular-nums">{{ chip.count.toLocaleString() }}</span>
                </button>
                <button
                    :class="[
                        `rounded-lg border border-white/10 bg-white/5 px-3 py-1.5 text-[13px]
                        font-medium transition-all`,
                        filter === 'non_ok'
                            ? 'text-white ring-1 ring-white/40'
                            : 'text-dim hover:text-white',
                    ]"
                    :aria-pressed="filter === 'non_ok'"
                    @click="filter = 'non_ok'"
                >
                    All problems
                </button>
            </div>

            <SettingsHealthIntegrityList
                ref="listRef"
                :filter="filter"
                :can-run="canRun"
                @queued="onQueued"
                @failed="onFailed"
            />
        </template>
    </SettingsSection>
</template>
