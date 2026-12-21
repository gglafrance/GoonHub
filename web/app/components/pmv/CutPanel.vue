<script setup lang="ts">
import type { PmvEditor } from '~/composables/usePmvEditor';
import type { PmvPlayer } from '~/composables/usePmvPlayer';

// The selected cut (docs/PMV.md "Editor"): replace, slip, lock, frame, move, split, delete.
const props = defineProps<{ editor: PmvEditor; player: PmvPlayer }>();
const selected = defineModel<number>('selected', { required: true });

const { draft, media, broken } = props.editor;
const cut = computed(() => draft.value?.cuts[selected.value]);
const scene = computed(() => (cut.value ? media.value.scenes[cut.value.scene_id] : undefined));
const isBroken = computed(() => broken.value.includes(selected.value));
const cuts = computed(() => draft.value?.cuts ?? []);

const show = () => props.player.seek((cut.value?.start ?? 0) + 0.01);
const showWhenPaused = () => !props.player.playing.value && show();
const i = selected;
const slip = (delta: number) => {
    props.editor.setCuts(slipCut(cuts.value, i.value, delta, media.value.scenes), 'slip');
    showWhenPaused();
};
/** Moves the start of the cut (the end of the previous one) by a beat. */
const moveStart = (direction: -1 | 1) => {
    const start = cut.value?.start ?? 0;
    const to = nextBeat(start, draft.value?.rhythm.beats ?? [], direction);
    props.editor.setCuts(moveBoundary(cuts.value, i.value, to, media.value.scenes), 'edge');
};
const toggleLock = () =>
    props.editor.setCuts(setCutLocked(cuts.value, i.value, !cut.value?.locked));
const setFit = (fit: string | number) =>
    props.editor.setCuts(
        setCutFit(cuts.value, i.value, fit as NonNullable<typeof cut.value>['fit']),
    );
const move = (by: number) => {
    const to = i.value + by;
    if (!cuts.value[to]) return;
    props.editor.setCuts(moveExcerpt(cuts.value, i.value, to, media.value.scenes));
    selected.value = to;
};
const split = () =>
    props.editor.setCuts(
        splitCut(
            cuts.value,
            snapToBeat(
                ((cut.value?.start ?? 0) + (cut.value?.end ?? 0)) / 2,
                draft.value?.rhythm.beats ?? [],
                0.3,
            ),
        ),
    );
const remove = () => {
    props.editor.setCuts(deleteCut(cuts.value, i.value, media.value.scenes));
    selected.value = Math.min(i.value, cuts.value.length - 1);
};
defineExpose({ remove, split, toggleLock, move });

const FITS = [
    { value: '', label: 'Framing of the PMV' },
    { value: 'blur', label: 'Blurred background' },
    { value: 'crop', label: 'Crop to fill' },
    { value: 'contain', label: 'Black bars' },
];
const button = `border-border bg-surface text-dim flex items-center gap-1.5 rounded-lg border px-2.5
    py-1.5 text-xs transition-colors hover:text-white disabled:opacity-40`;
</script>

<template>
    <p v-if="!cut" class="text-dim text-xs">Click a cut on the timeline to change it.</p>
    <div v-else class="space-y-4">
        <div class="flex gap-3">
            <PmvMomentThumb
                v-if="!isBroken"
                class="w-36 shrink-0"
                :scene-id="cut.scene_id"
                :marker-id="cut.marker_id"
                :media="media"
            />
            <div class="min-w-0 flex-1 space-y-1 text-xs">
                <p class="flex items-center gap-2 font-medium text-white">
                    Cut {{ selected + 1 }} of {{ cuts.length }}
                    <button type="button" class="text-dim hover:text-white" @click="show">
                        Show
                    </button>
                </p>
                <p v-if="isBroken" class="text-lava">
                    This scene was deleted or cannot be played: choose another excerpt.
                </p>
                <template v-else>
                    <NuxtLink
                        :to="`/watch/${cut.scene_id}?t=${Math.floor(cut.src_in)}`"
                        target="_blank"
                        class="text-dim block truncate hover:text-white"
                    >
                        {{ scene?.title }}
                    </NuxtLink>
                    <p v-if="cut.label" class="text-lava truncate">{{ cut.label }}</p>
                </template>
                <p class="text-dim font-mono text-[11px]">
                    {{ formatPmvTime(cut.src_in, true) }} for
                    {{ (cut.end - cut.start).toFixed(2) }} s
                </p>
            </div>
        </div>

        <div v-if="!isBroken" class="flex flex-wrap items-center gap-1.5 text-xs">
            <span class="text-dim mr-1">Start of the excerpt</span>
            <button
                v-for="d in [-5, -1, -0.1, 0.1, 1, 5]"
                :key="d"
                type="button"
                :class="[button, 'px-2 font-mono']"
                @click="slip(d)"
            >
                {{ d > 0 ? '+' : '' }}{{ d }}s
            </button>
        </div>

        <div v-if="selected > 0" class="flex flex-wrap items-center gap-1.5 text-xs">
            <span class="text-dim mr-1">Starts</span>
            <button type="button" :class="button" @click="moveStart(-1)">One beat earlier</button>
            <button type="button" :class="button" @click="moveStart(1)">One beat later</button>
        </div>

        <div class="flex flex-wrap gap-1.5">
            <button type="button" :class="button" :aria-pressed="!!cut.locked" @click="toggleLock">
                <Icon
                    :name="cut.locked ? 'heroicons:lock-closed' : 'heroicons:lock-open'"
                    size="13"
                />
                {{ cut.locked ? 'Locked' : 'Lock' }}
            </button>
            <button type="button" :class="button" :disabled="selected === 0" @click="move(-1)">
                Earlier
            </button>
            <button
                type="button"
                :class="button"
                :disabled="selected >= cuts.length - 1"
                @click="move(1)"
            >
                Later
            </button>
            <button type="button" :class="button" @click="split">Split</button>
            <button type="button" :class="button" :disabled="cuts.length < 2" @click="remove">
                Delete
            </button>
        </div>
        <UiSelectMenu
            :model-value="cut.fit ?? ''"
            :options="FITS"
            aria-label="Framing"
            @update:model-value="setFit"
        />

        <PmvCutReplace :editor="editor" :index="selected" @replaced="showWhenPaused" />
    </div>
</template>
