<script setup lang="ts">
import type { IntegrityItem, IntegrityMode } from '~/types/integrity';

// Integrity of the scene's file in the watch page sidebar (integrity:view; checks with
// integrity:run). The summary comes only with files:view_technical. Read only.
const props = defineProps<{
    sceneId: number;
}>();

const perms = useMyPermissions();
const canRun = computed(() => perms.has('integrity:run'));

const { getSceneIntegrity, checkScene } = useApiIntegrity();

const item = ref<IntegrityItem | null>(null);
const queued = ref<IntegrityMode | null>(null);
const busy = ref(false);
const failed = ref('');

const state = computed(() => (item.value ? integrityItemState(item.value) : null));

const load = async () => {
    try {
        item.value = await getSceneIntegrity(props.sceneId);
    } catch {
        item.value = null; // not critical: the panel hides
    }
};

const check = async (mode: IntegrityMode) => {
    busy.value = true;
    failed.value = '';
    try {
        await checkScene(props.sceneId, mode);
        queued.value = mode;
    } catch (e: unknown) {
        failed.value = e instanceof Error ? e.message : 'Failed to queue the check';
    } finally {
        busy.value = false;
    }
};

let unsubscribe: (() => void) | null = null;
onMounted(() => {
    load();
    unsubscribe = onSSEEvent(INTEGRITY_SSE_EVENT, (e) => {
        if (Number(e.data?.scene_id) === props.sceneId) {
            queued.value = null;
            load();
        }
    });
});
onUnmounted(() => unsubscribe?.());
watch(
    () => props.sceneId,
    () => {
        item.value = null;
        queued.value = null;
        load();
    },
);
</script>

<template>
    <div
        v-if="item && state"
        class="border-border bg-surface/30 rounded-xl border p-4 backdrop-blur-sm"
    >
        <div class="flex items-center justify-between gap-2">
            <span class="text-dim text-[10px] font-medium tracking-wider uppercase">Integrity</span>
            <span
                :class="[
                    `inline-flex items-center gap-1 rounded border px-1.5 py-px text-[10px]
                    font-medium`,
                    state.cls,
                ]"
                :title="state.label"
            >
                <Icon :name="state.icon" size="11" />
                {{ integrityStatusLabel(item.status) }}
            </span>
        </div>

        <p v-if="item.checked_at" class="text-dim mt-2 text-[11px]">
            {{ item.mode === 'full' ? 'Full' : 'Quick' }} check
            <NuxtTime :datetime="item.checked_at" relative />
            <span v-if="state.stale" class="text-amber-400"> &middot; file changed since</span>
        </p>
        <p v-else class="text-dim mt-2 text-[11px]">Never checked</p>
        <p v-if="item.summary" class="text-muted mt-1 text-[11px] break-words">
            {{ item.summary }}
        </p>

        <div v-if="canRun" class="mt-3 flex items-center gap-2">
            <span v-if="queued" class="text-dim text-[11px]">
                {{ queued === 'full' ? 'Full' : 'Quick' }} check queued
            </span>
            <template v-else>
                <button
                    :disabled="busy"
                    class="rounded-lg border border-white/10 bg-white/5 px-2.5 py-1 text-[11px]
                        font-medium text-white transition-colors hover:bg-white/10
                        disabled:opacity-50"
                    title="Probe and decode a few windows, with the end of the file"
                    @click="check('quick')"
                >
                    Quick check
                </button>
                <button
                    :disabled="busy"
                    class="rounded-lg border border-white/10 bg-white/5 px-2.5 py-1 text-[11px]
                        font-medium text-white transition-colors hover:bg-white/10
                        disabled:opacity-50"
                    title="Decode the whole file"
                    @click="check('full')"
                >
                    Full check
                </button>
            </template>
        </div>
        <p v-if="failed" class="text-lava mt-2 text-[11px]">{{ failed }}</p>
    </div>
</template>
