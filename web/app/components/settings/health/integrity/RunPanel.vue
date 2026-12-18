<script setup lang="ts">
import type { IntegrityMode, IntegrityScope, IntegritySummary } from '~/types/integrity';

// Launches a run of integrity checks on the library (integrity:run). Read only: the checks
// never modify a file; nothing runs until an admin launches it.
const props = defineProps<{
    summary: IntegritySummary;
}>();

const emit = defineEmits<{
    queued: [message: string];
    failed: [error: unknown];
}>();

const { runChecks } = useApiIntegrity();

const mode = ref<IntegrityMode>('quick');
const scope = ref<IntegrityScope>('missing');
const busy = ref(false);
const confirming = ref(false);

// How many scenes the scope holds, from the summary (the run skips those with a job queued)
const scopeCount = computed(() => {
    const s = props.summary;
    switch (scope.value) {
        case 'missing':
            return s.unchecked;
        case 'non_ok':
            return (s.counts.warning ?? 0) + (s.counts.corrupt ?? 0) + (s.counts.unreadable ?? 0);
        case 'suspect':
            return s.suspect;
        default:
            return s.total_scenes;
    }
});

// Big runs ask first (a full run of the whole library takes weeks)
const needsConfirm = computed(
    () => scope.value === 'all' || (mode.value === 'full' && scopeCount.value > 50),
);

const scopeHint = computed(() => INTEGRITY_SCOPES.find((s) => s.value === scope.value)?.hint ?? '');

const run = async () => {
    confirming.value = false;
    busy.value = true;
    try {
        const res = await runChecks({ mode: mode.value, scope: scope.value });
        emit('queued', integrityRunMessage(res));
    } catch (e: unknown) {
        emit('failed', e);
    } finally {
        busy.value = false;
    }
};

const start = () => {
    if (needsConfirm.value) confirming.value = true;
    else run();
};
</script>

<template>
    <div class="border-border rounded-lg border bg-white/2 p-3">
        <div class="flex flex-wrap items-center gap-2">
            <SettingsHealthIntegrityModeToggle v-model="mode" />
            <select
                v-model="scope"
                aria-label="Scenes to check"
                class="border-border bg-surface rounded-lg border px-2 py-1.5 text-[11px] text-white
                    focus:border-white/20 focus:outline-none"
            >
                <option v-for="s in INTEGRITY_SCOPES" :key="s.value" :value="s.value">
                    {{ s.label }}
                </option>
            </select>
            <button
                :disabled="busy || scopeCount === 0"
                class="bg-lava/80 hover:bg-lava disabled:bg-lava/30 ml-auto flex items-center
                    gap-1.5 rounded-lg px-3 py-1.5 text-[11px] font-semibold text-white
                    transition-colors disabled:cursor-not-allowed"
                @click="start"
            >
                <Icon name="heroicons:shield-check" size="13" />
                {{ busy ? 'Queuing...' : `Check ${scopeCount.toLocaleString()}` }}
            </button>
        </div>
        <p class="text-dim mt-2 text-[10px]">
            {{ scopeHint }}. Files are only read; corrupt files are listed, never removed.
        </p>

        <UiConfirmModal
            :visible="confirming"
            :title="`Run ${mode} checks on ${scopeCount.toLocaleString()} scenes?`"
            confirm-label="Queue checks"
            icon="heroicons:shield-check"
            @close="confirming = false"
            @confirm="run"
        >
            <p v-if="mode === 'full'">
                A full check decodes the whole file: about the video duration divided by 8 per
                scene, and every byte is read from the storage. On a large library this takes days
                or weeks. Prefer a quick run first, then full checks on the scenes that are not OK.
            </p>
            <p v-else>
                A quick check takes a few seconds per scene: about a day or more for the whole
                library with one worker. The checks run with the lowest priority.
            </p>
            <p>The jobs can be cancelled from the header job indicator or Settings > Jobs.</p>
        </UiConfirmModal>
    </div>
</template>
