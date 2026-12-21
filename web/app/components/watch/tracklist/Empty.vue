<script setup lang="ts">
import type { SceneTracklist } from '~/composables/useSceneTracklist';
import { SCENE_TRACKLIST_KEY } from '~/composables/useSceneTracklist';
import type { TracklistSettings, TracklistStatus } from '~/types/tracklist';

// Compilations without a tracklist: why, and the analysis for the administrators
const emit = defineEmits<{ report: [text: string, failed?: boolean] }>();
const tracklist = inject<SceneTracklist>(SCENE_TRACKLIST_KEY);
const perms = useMyPermissions();
const list = computed(() => tracklist?.list.value ?? null);
const canAnalyze = computed(
    () =>
        perms.has('analysis:manage') &&
        !!list.value &&
        !['off', 'no_fingerprint', 'pending'].includes(list.value.analysis),
);

const analyze = async () => {
    if (!list.value) return;
    try {
        await useApiAnalysis<TracklistSettings, TracklistStatus>('tracklists').analyzeScene(
            list.value.scene_id,
        );
        emit('report', 'Analysis queued: reload this page in a moment');
        await tracklist?.reload();
    } catch (e: unknown) {
        emit('report', e instanceof Error ? e.message : 'Failed to queue the analysis', true);
    }
};
</script>

<template>
    <div class="text-dim flex flex-col items-center gap-2 py-4 text-center">
        <span v-if="tracklist?.loading.value && !list">Loading...</span>
        <template v-else>
            <span>{{ tracklistEmptyText(list?.analysis) }}</span>
            <button
                v-if="canAnalyze"
                class="border-border hover:border-border-hover rounded-lg border px-2 py-1
                    transition-colors hover:text-white"
                @click="analyze"
            >
                Analyze this video
            </button>
        </template>
    </div>
</template>
