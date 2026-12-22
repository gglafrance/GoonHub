<script setup lang="ts">
import type CutPanel from '~/components/pmv/CutPanel.vue';
import type RhythmPanel from '~/components/pmv/RhythmPanel.vue';

// Editor of a PMV (docs/PMV.md "Editor"): picture, timeline, and the panels.
definePageMeta({ middleware: ['auth'], permissions: ['pmv:use'] });

const route = useRoute();
const uuid = route.params.uuid as string;
const pmv = usePmvStore();
const { projectAudioUrl } = useApiPmv();

const editor = usePmvEditor(uuid);
const { project, draft, media, duration, broken, loadError, error } = editor;
useHead({ title: () => (editor.name.value ? `${editor.name.value} - PMV` : 'PMV') });

const player = usePmvPlayer(() =>
    draft.value
        ? {
              cuts: draft.value.cuts,
              media: media.value,
              rhythm: draft.value.rhythm,
              settings: draft.value.settings,
          }
        : null,
);
const ready = ref(false);
onMounted(async () => {
    // The limits first: they size the pool of the player
    await Promise.all([pmv.refresh(), editor.load()]);
    if (project.value && !project.value.mine) {
        await navigateTo(pmvPath(uuid), { replace: true });
        return;
    }
    ready.value = true;
});
// Nothing is lost when leaving within the second before the autosave
onBeforeRouteLeave(async () => {
    const saved = await editor.flush();
    return saved || window.confirm('Your last changes are not saved. Leave anyway?');
});

const selected = ref(0);
watch(
    () => draft.value?.cuts.length ?? 0,
    (n) => (selected.value = Math.min(selected.value, Math.max(0, n - 1))),
);

type Panel = 'cut' | 'style' | 'rhythm' | 'sound' | 'share';
const PANELS: { id: Panel; label: string }[] = [
    { id: 'cut', label: 'Cut' },
    { id: 'style', label: 'Edit' },
    { id: 'rhythm', label: 'Rhythm' },
    { id: 'sound', label: 'Sound' },
    { id: 'share', label: 'Share' },
];
const panel = ref<Panel>('style');
const select = (i: number) => {
    selected.value = i;
    panel.value = 'cut';
};
const cutPanel = ref<InstanceType<typeof CutPanel> | null>(null);
const rhythmPanel = ref<InstanceType<typeof RhythmPanel> | null>(null);

const moveCutEdge = (i: number, t: number) =>
    draft.value &&
    editor.setCuts(moveBoundary(draft.value.cuts, i, t, media.value.scenes), `edge-${i}`);
const moveSectionEdge = (i: number, t: number) =>
    draft.value &&
    editor.change({ rhythm: moveSectionStart(draft.value.rhythm, i, t) }, `section-${i}`);
const move = (from: number, to: number) => {
    if (!draft.value) return;
    editor.setCuts(moveExcerpt(draft.value.cuts, from, to, media.value.scenes));
    selected.value = to;
};

usePmvShortcuts(player, {
    'ctrl+z': editor.undo,
    'ctrl+shift+z': editor.redo,
    'ctrl+y': editor.redo,
    Delete: () => cutPanel.value?.remove(),
    s: () => cutPanel.value?.split(),
    l: () => cutPanel.value?.toggleLock(),
    t: () => rhythmPanel.value?.tap(),
});
</script>

<template>
    <div class="mx-auto max-w-415 space-y-3 px-4 py-4 sm:px-5">
        <UiErrorAlert v-if="loadError" :message="loadError" />
        <div
            v-else-if="!ready || !draft || !project"
            class="flex h-[60vh] items-center justify-center"
        >
            <LoadingSpinner label="Loading..." />
        </div>
        <template v-else>
            <PmvEditorBar :editor="editor" />
            <UiErrorAlert v-if="error" :message="error" />
            <PmvEditorNotices :editor="editor" />

            <div class="grid gap-3 lg:grid-cols-[minmax(0,1fr)_22rem]">
                <div class="min-w-0 space-y-3">
                    <PmvStage
                        class="aspect-video w-full rounded-xl"
                        :player="player"
                        :audio-url="projectAudioUrl(uuid)"
                    />
                    <PmvPlayerControls :player="player" :duration="duration" />
                    <PmvPlaybackReport :player="player" />
                </div>
                <aside class="border-border bg-panel rounded-xl border">
                    <div class="border-border flex border-b" role="tablist">
                        <button
                            v-for="p in PANELS"
                            :key="p.id"
                            type="button"
                            role="tab"
                            :aria-selected="panel === p.id"
                            class="flex-1 border-b-2 py-2 text-xs font-medium"
                            :class="
                                panel === p.id
                                    ? 'border-lava text-white'
                                    : 'text-dim border-transparent hover:text-white'
                            "
                            @click="panel = p.id"
                        >
                            {{ p.label }}
                        </button>
                    </div>
                    <div class="p-3 lg:max-h-[60vh] lg:overflow-y-auto">
                        <PmvCutPanel
                            v-if="panel === 'cut'"
                            ref="cutPanel"
                            v-model:selected="selected"
                            :editor="editor"
                            :player="player"
                        />
                        <PmvStylePanel v-else-if="panel === 'style'" :editor="editor" />
                        <PmvRhythmPanel
                            v-else-if="panel === 'rhythm'"
                            ref="rhythmPanel"
                            :editor="editor"
                            :player="player"
                        />
                        <PmvMixPanel
                            v-else-if="panel === 'sound'"
                            :model-value="draft.settings"
                            :rhythm="draft.rhythm"
                            :time="player.time.value"
                            @update:model-value="editor.change({ settings: $event }, 'sound')"
                        />
                        <PmvShareSelect
                            v-else
                            :model-value="project.visibility"
                            @update:model-value="editor.setVisibility($event)"
                        />
                    </div>
                </aside>
            </div>

            <PmvTimeline
                :selected="selected"
                :player="player"
                :cuts="draft.cuts"
                :rhythm="draft.rhythm"
                :peaks="project.track.analysis.peaks"
                :duration="duration"
                :scenes="media.scenes"
                :broken="broken"
                @update:selected="select"
                @move-cut-edge="moveCutEdge"
                @move-section-edge="moveSectionEdge"
                @move-excerpt="move"
            />
        </template>
    </div>
</template>
