<script setup lang="ts">
import type { AnalysisRunAction, AnalysisRunScope, AnalysisStatus } from '~/types/analysis';

// Library run of an analysis: started here only, never by the server
const props = defineProps<{ status: AnalysisStatus }>();
const emit = defineEmits<{
    start: [scope: AnalysisRunScope];
    change: [action: AnalysisRunAction];
}>();

const run = computed(() => props.status.run);
const active = computed(() => runInProgress(run.value));
const missing = computed(() => missingScenes(props.status));
const notAnalyzed = computed(() => libraryNotAnalyzed(props.status));
const expected = (scenes: number) => durationText(expectedRunSeconds(scenes));
const secondsLeft = computed(() => (run.value ? runSecondsLeft(run.value) : null));
const confirming = ref<AnalysisRunScope | null>(null);
const confirm = () => {
    if (confirming.value) emit('start', confirming.value);
    confirming.value = null;
};

const LABELS = {
    running: 'Analyzing the library',
    paused: 'Paused',
    cancelled: 'Cancelled',
    completed: 'Completed',
} as const;
const buttonClass =
    'border-border text-dim hover:border-border-hover inline-flex items-center gap-1.5 rounded-lg ' +
    'border px-3 py-1.5 text-xs transition-colors hover:text-white disabled:opacity-50';
</script>

<template>
    <div class="space-y-3 text-xs">
        <p v-if="!status.available" class="text-amber-400">
            Nothing can be analyzed now: {{ status.reason }}.
        </p>
        <p class="text-dim">
            <span class="font-mono text-white/80">{{ status.counts.done.toLocaleString() }}</span>
            of {{ status.counts.total.toLocaleString() }} videos analyzed
            <template v-if="status.counts.pending">
                , {{ status.counts.pending.toLocaleString() }} waiting
            </template>
            <template v-if="status.counts.failed">
                , <span class="text-lava">{{ status.counts.failed.toLocaleString() }} failed</span>
            </template>
        </p>

        <div
            v-if="notAnalyzed"
            role="status"
            class="space-y-3 rounded-lg border border-amber-400/30 bg-amber-400/5 p-4"
        >
            <div class="flex gap-3">
                <Icon
                    name="heroicons:exclamation-triangle"
                    size="20"
                    class="shrink-0 text-amber-400"
                />
                <div class="space-y-1">
                    <p class="text-sm font-medium text-white">
                        {{
                            run
                                ? 'Most of the library is not analyzed'
                                : 'The library was never analyzed'
                        }}
                    </p>
                    <p class="text-dim">
                        {{ missing.toLocaleString() }} videos are left. Until they are analyzed, the
                        compilations among them have no tracklist. Expect about
                        {{ expected(missing) }} with the default load; no video file is read.
                    </p>
                </div>
            </div>
            <button
                class="bg-lava hover:bg-lava-glow inline-flex items-center gap-1.5 rounded-lg px-4
                    py-2 text-xs font-semibold text-white transition-all disabled:cursor-not-allowed
                    disabled:opacity-40"
                :disabled="!status.available"
                @click="confirming = 'missing'"
            >
                <Icon name="heroicons:play" size="13" /> Analyze the library
            </button>
        </div>

        <div v-if="run" class="border-border rounded-lg border bg-white/2 p-3">
            <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
                <span class="font-medium text-white">{{ LABELS[run.status] }}</span>
                <span class="text-dim font-mono">
                    {{ run.processed.toLocaleString() }} / {{ run.total.toLocaleString() }} ({{
                        runProgress(run)
                    }}%)
                </span>
            </div>
            <div
                class="h-1.5 overflow-hidden rounded-full bg-white/10"
                role="progressbar"
                :aria-valuenow="runProgress(run)"
                aria-valuemin="0"
                aria-valuemax="100"
                aria-label="Progress of the analysis"
            >
                <div
                    class="h-full rounded-full transition-all"
                    :class="run.status === 'completed' ? 'bg-emerald' : 'bg-lava'"
                    :style="{ width: `${runProgress(run)}%` }"
                />
            </div>
            <p v-if="run.message" class="mt-2 text-amber-400">{{ run.message }}</p>
            <p
                v-else-if="run.status === 'running' && secondsLeft !== null"
                class="text-dim mt-2"
                title="At the speed so far. The pauses between the batches come on top"
            >
                About {{ durationText(secondsLeft) }} of work left, pauses not counted
            </p>
            <p v-else-if="run.finished_at" class="text-dim mt-2">
                <NuxtTime :datetime="run.finished_at" relative />
            </p>
        </div>

        <div class="flex flex-wrap gap-2">
            <template v-if="active">
                <button
                    v-if="run?.status === 'running'"
                    :class="buttonClass"
                    @click="emit('change', 'pause')"
                >
                    <Icon name="heroicons:pause" size="13" /> Pause
                </button>
                <button
                    v-else
                    :class="buttonClass"
                    :disabled="!status.available"
                    @click="emit('change', 'resume')"
                >
                    <Icon name="heroicons:play" size="13" /> Resume
                </button>
                <button :class="buttonClass" @click="emit('change', 'cancel')">
                    <Icon name="heroicons:x-mark" size="13" /> Cancel
                </button>
            </template>
            <template v-else-if="!notAnalyzed">
                <button
                    :class="buttonClass"
                    :disabled="!status.available || missing === 0"
                    @click="confirming = 'missing'"
                >
                    <Icon name="heroicons:play" size="13" />
                    Analyze the {{ missing.toLocaleString() }} missing videos
                </button>
                <button
                    :class="buttonClass"
                    :disabled="!status.available"
                    @click="confirming = 'all'"
                >
                    <Icon name="heroicons:arrow-path" size="13" /> Analyze everything again
                </button>
            </template>
        </div>

        <UiConfirmModal
            :visible="confirming !== null"
            title="Analyze the library?"
            confirm-label="Start"
            icon="heroicons:play"
            @close="confirming = null"
            @confirm="confirm"
        >
            <p>
                The stored fingerprints are compared in batches, with a pause between them. Expect
                about {{ expected(confirming === 'all' ? status.counts.total : missing) }} with the
                default load, with ClickHouse busy meanwhile. No video file is read, and it can be
                paused or cancelled at any time.
            </p>
            <p v-if="confirming === 'all'">
                Everything is computed again, for instance after changing the detection settings.
                Manual corrections are kept.
            </p>
        </UiConfirmModal>
    </div>
</template>
