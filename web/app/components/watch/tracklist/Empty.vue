<script setup lang="ts">
import type { SceneTracklist } from '~/composables/useSceneTracklist';
import { SCENE_TRACKLIST_KEY } from '~/composables/useSceneTracklist';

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

const queueing = ref(false);
const analyze = async () => {
    queueing.value = true;
    emit('report', '');
    try {
        await tracklist?.analyze();
    } catch (e: unknown) {
        emit('report', e instanceof Error ? e.message : 'Failed to queue the analysis', true);
    } finally {
        queueing.value = false;
    }
};
</script>

<template>
    <div class="text-dim flex flex-col items-center gap-2 py-4 text-center">
        <span v-if="tracklist?.loading.value && !list">Loading...</span>
        <template v-else>
            <span class="inline-flex items-center gap-2" role="status">
                <Icon
                    v-if="list?.analysis === 'pending'"
                    name="heroicons:arrow-path"
                    size="14"
                    class="animate-spin"
                />
                {{ tracklistEmptyText(list?.analysis) }}
            </span>
            <button
                v-if="canAnalyze"
                :disabled="queueing"
                class="border-border hover:border-border-hover rounded-lg border px-2 py-1
                    transition-colors hover:text-white disabled:opacity-50"
                @click="analyze"
            >
                Analyze this video
            </button>
        </template>
    </div>
</template>
