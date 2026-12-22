<script setup lang="ts">
import type { PmvEditor } from '~/composables/usePmvEditor';
import type { PmvPlayer } from '~/composables/usePmvPlayer';
import type { PmvRhythm, PmvSectionKind } from '~/types/pmv';

// Corrections of the beats and sections the analysis found (docs/PMV.md "Rhythm").
const props = defineProps<{ editor: PmvEditor; player: PmvPlayer }>();
const { draft, duration, project } = props.editor;
const { time, playing } = props.player;

const rhythm = computed(() => draft.value?.rhythm);
const analysis = computed(() => project.value?.track.analysis);
const section = computed(() =>
    rhythm.value ? sectionIndexAt(rhythm.value.sections, time.value) : 0,
);
const set = (r: PmvRhythm | undefined, group?: string) =>
    r && props.editor.change({ rhythm: r }, group);

const tempo = (e: Event) => {
    const bpm = Number((e.target as HTMLInputElement).value);
    if (rhythm.value && bpm > 0) set(setTempo(rhythm.value, bpm, duration.value, time.value));
};
const change = (fn: (r: PmvRhythm) => PmvRhythm, group?: string) =>
    rhythm.value && set(fn(rhythm.value), group);

// Tapping: the taps are positions in the music, corrected by the picture offset of the device
const taps = ref<number[]>([]);
let lastTap = 0;
const tapped = computed(() => tappedTempo(taps.value));
const tap = () => {
    if (!playing.value) return void props.player.play();
    const now = performance.now();
    if (now - lastTap > 3000) taps.value = [];
    lastTap = now;
    taps.value = [...taps.value, time.value];
};
const useTaps = () => {
    const found = tapped.value;
    if (found) change((r) => applyTaps(r, found, duration.value));
    taps.value = [];
};
defineExpose({ tap });

const KINDS: PmvSectionKind[] = ['calm', 'build', 'drop'];
const button = `border-border bg-surface text-dim rounded-lg border px-2.5 py-1.5 text-xs
    transition-colors hover:text-white disabled:opacity-40`;
</script>

<template>
    <div v-if="rhythm" class="space-y-4 text-xs">
        <p v-if="analysis && !rhythm.edited && analysis.confidence < 0.4" class="text-lava">
            The rhythm of this music is hard to find: check the beats, or tap the tempo.
        </p>
        <section class="space-y-2">
            <h3 class="font-medium text-white">Tempo</h3>
            <div class="flex flex-wrap items-center gap-1.5">
                <input
                    type="number"
                    min="40"
                    max="250"
                    step="0.1"
                    :value="rhythm.bpm"
                    class="border-border bg-void w-20 rounded-lg border px-2 py-1.5 font-mono
                        text-white"
                    aria-label="Beats per minute"
                    @change="tempo"
                />
                <span class="text-dim mr-1">BPM</span>
                <button type="button" :class="button" @click="change(halveTempo)">Half</button>
                <button type="button" :class="button" @click="change(doubleTempo)">Double</button>
            </div>
            <div class="flex flex-wrap items-center gap-1.5">
                <button type="button" :class="[button, 'px-4 font-semibold']" @click="tap">
                    {{ playing ? 'Tap (T)' : 'Play, then tap' }}
                </button>
                <button v-if="tapped" type="button" :class="[button, 'text-lava']" @click="useTaps">
                    Use {{ tapped.bpm.toFixed(1) }} BPM
                </button>
                <span v-else-if="taps.length" class="text-dim">{{ taps.length }} taps</span>
            </div>
            <p class="text-dim text-[11px]">
                Tapping or typing a tempo makes it constant over the whole music.
            </p>
        </section>

        <section class="space-y-2">
            <h3 class="font-medium text-white">Beats</h3>
            <div class="flex flex-wrap items-center gap-1.5">
                <span class="text-dim">Move all</span>
                <button
                    v-for="d in [-50, -10, 10, 50]"
                    :key="d"
                    type="button"
                    :class="[button, 'px-2 font-mono']"
                    @click="change((r) => shiftBeats(r, d / 1000, duration), 'shift')"
                >
                    {{ d > 0 ? '+' : '' }}{{ d }} ms
                </button>
            </div>
            <button
                type="button"
                :class="button"
                title="The beat closest to the position becomes the first of a bar"
                @click="change((r) => setDownbeat(r, time))"
            >
                A bar starts here
            </button>
            <p v-if="analysis && !analysis.downbeat_reliable && !rhythm.edited" class="text-dim">
                The bars are a guess for this music.
            </p>
        </section>

        <section class="space-y-2">
            <div class="flex items-center justify-between">
                <h3 class="font-medium text-white">Sections</h3>
                <button
                    type="button"
                    :class="button"
                    @click="change((r) => splitSection(r, snapToBeat(time, r.beats, 0.5)))"
                >
                    Split here
                </button>
            </div>
            <ul class="max-h-64 space-y-1 overflow-y-auto">
                <li
                    v-for="(s, k) in rhythm.sections"
                    :key="s.id"
                    class="flex items-center gap-2 rounded-lg px-2 py-1"
                    :class="k === section ? 'bg-white/5' : ''"
                >
                    <button
                        type="button"
                        class="text-dim w-12 text-left font-mono hover:text-white"
                        title="Go there"
                        @click="player.seek(s.start + 0.01)"
                    >
                        {{ formatPmvTime(s.start) }}
                    </button>
                    <button
                        v-for="kind in KINDS"
                        :key="kind"
                        type="button"
                        class="rounded px-2 py-1 text-[11px]"
                        :class="
                            s.kind === kind ? 'bg-lava/20 text-lava' : 'text-dim hover:text-white'
                        "
                        :aria-pressed="s.kind === kind"
                        @click="change((r) => setSectionKind(r, k, kind))"
                    >
                        {{ PMV_SECTION_LABELS[kind] }}
                    </button>
                    <button
                        type="button"
                        class="text-dim hover:text-lava ml-auto disabled:opacity-30"
                        :disabled="rhythm.sections.length < 2"
                        aria-label="Remove the section"
                        @click="change((r) => removeSection(r, k))"
                    >
                        <Icon name="heroicons:x-mark" size="14" />
                    </button>
                </li>
            </ul>
        </section>

        <button v-if="rhythm.edited" type="button" :class="button" @click="editor.resetRhythm()">
            Back to what was detected
        </button>
        <p class="text-dim text-[11px]">
            The rhythm is kept with the music: every PMV made with it uses these corrections.
        </p>
    </div>
</template>
