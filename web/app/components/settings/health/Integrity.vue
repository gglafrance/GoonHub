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
    <div class="glass-panel p-5">
        <div class="mb-4 flex flex-wrap items-start justify-between gap-3">
            <div>
                <div class="flex items-center gap-2">
                    <Icon name="heroicons:shield-check" size="16" class="text-lava" />
                    <h3 class="text-sm font-semibold text-white">Corrupt files</h3>
                </div>
                <p class="text-dim mt-1 text-[11px]">
                    Integrity checks decode the video files to find truncated or broken ones. They
                    only read the files and never run on their own.
                </p>
            </div>
            <div v-if="summary" class="text-dim text-right text-[10px]">
                <div>
                    {{ coverage }}% of {{ summary.total_scenes.toLocaleString() }} scenes checked
                </div>
                <div v-if="summary.last_checked_at">
                    last check <NuxtTime :datetime="summary.last_checked_at" relative />
                </div>
            </div>
        </div>

        <div
            v-if="message"
            class="border-emerald/20 bg-emerald/5 text-emerald mb-3 rounded-lg border px-3 py-2
                text-xs"
        >
            {{ message }}
        </div>
        <div
            v-if="error"
            class="border-lava/20 bg-lava/5 text-lava mb-3 rounded-lg border px-3 py-2 text-xs"
        >
            {{ error }}
        </div>

        <div v-if="loading" class="text-dim py-6 text-center text-xs">Loading...</div>
        <template v-else-if="summary">
            <div class="mb-4 flex flex-wrap gap-1.5">
                <button
                    v-for="chip in chips"
                    :key="chip.filter"
                    :class="[
                        `flex items-center gap-1.5 rounded-lg border px-2.5 py-1 text-[11px]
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
                    <span class="font-mono">{{ chip.count.toLocaleString() }}</span>
                </button>
                <button
                    :class="[
                        `rounded-lg border border-white/10 bg-white/5 px-2.5 py-1 text-[11px]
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

            <SettingsHealthIntegrityRunPanel
                v-if="canRun"
                :summary="summary"
                class="mb-4"
                @queued="onQueued"
                @failed="onFailed"
            />

            <SettingsHealthIntegrityList
                ref="listRef"
                :filter="filter"
                :can-run="canRun"
                @queued="onQueued"
                @failed="onFailed"
            />
        </template>
    </div>
</template>
