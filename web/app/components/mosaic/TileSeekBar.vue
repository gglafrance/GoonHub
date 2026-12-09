<script setup lang="ts">
import type { VttCue } from '~/composables/useVttParser';
import type { MosaicRange } from '~/utils/mosaic';

// Seek bar of a mosaic tile: its timeline is the marker range, or the whole scene. Hovering
// shows the sprite frame under the cursor (cues loaded on the first hover only), a click or a
// drag seeks (on release).
const props = defineProps<{
    sceneId: number;
    /** Version of the sprites (scene updated_at), as on the scene cards */
    version?: string;
    bounds: MosaicRange;
    time: number;
}>();

const emit = defineEmits<{
    seek: [time: number];
}>();

const { formatDuration } = useFormatter();

const barEl = ref<HTMLElement | null>(null);
const hover = ref<number | null>(null);
const dragging = ref(false);
const cues = shallowRef<VttCue[]>([]);
let cuesRequested = false;

const PREVIEW_WIDTH = 144;

const span = computed(() => Math.max(0, props.bounds.end - props.bounds.start));
const progress = computed(() => timelinePercent(props.time, props.bounds));
const hoverPercent = computed(() =>
    hover.value === null ? 0 : timelinePercent(hover.value, props.bounds),
);

const frameStyle = computed(() => {
    if (hover.value === null) return null;
    const cue = findSpriteCue(cues.value, hover.value);
    if (!cue || cue.w <= 0 || cue.h <= 0) return null;
    const scale = PREVIEW_WIDTH / cue.w;
    return {
        box: { width: `${PREVIEW_WIDTH}px`, height: `${Math.round(cue.h * scale)}px` },
        image: {
            width: `${cue.w}px`,
            height: `${cue.h}px`,
            backgroundImage: `url("${cue.url}")`,
            backgroundPosition: `-${cue.x}px -${cue.y}px`,
            backgroundRepeat: 'no-repeat',
            transform: `scale(${scale})`,
            transformOrigin: 'top left',
        },
    };
});

// Keeps the preview inside the bar
const previewLeft = computed(() => {
    const width = barEl.value?.clientWidth ?? 0;
    if (width <= 0) return '0px';
    const x = (hoverPercent.value / 100) * width;
    const half = PREVIEW_WIDTH / 2;
    return `${Math.min(Math.max(x, half), Math.max(half, width - half))}px`;
});

const timeAt = (clientX: number) => {
    const rect = barEl.value?.getBoundingClientRect();
    if (!rect || rect.width <= 0) return props.bounds.start;
    const ratio = Math.min(1, Math.max(0, (clientX - rect.left) / rect.width));
    return props.bounds.start + ratio * span.value;
};

const loadCues = () => {
    if (cuesRequested) return;
    cuesRequested = true;
    loadSceneSpriteCues(props.sceneId, props.version).then((loaded) => {
        cues.value = loaded;
    });
};

const onEnter = (e: PointerEvent) => {
    if (e.pointerType === 'mouse') loadCues();
};

const onMove = (e: PointerEvent) => {
    hover.value = timeAt(e.clientX);
};

const onLeave = () => {
    if (!dragging.value) hover.value = null;
};

const onDown = (e: PointerEvent) => {
    if (e.button !== 0) return;
    e.preventDefault();
    e.stopPropagation();
    loadCues();
    dragging.value = true;
    hover.value = timeAt(e.clientX);
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
};

const onUp = (e: PointerEvent) => {
    if (!dragging.value) return;
    dragging.value = false;
    emit('seek', timeAt(e.clientX));
    if (e.pointerType !== 'mouse') hover.value = null;
};

watch(
    () => props.sceneId,
    () => {
        cuesRequested = false;
        cues.value = [];
    },
);
</script>

<template>
    <div
        ref="barEl"
        class="group/seek relative flex h-4 cursor-pointer touch-none items-center"
        role="slider"
        aria-label="Seek"
        :aria-valuemin="Math.floor(bounds.start)"
        :aria-valuemax="Math.floor(bounds.end)"
        :aria-valuenow="Math.floor(time)"
        @pointerenter="onEnter"
        @pointermove="onMove"
        @pointerleave="onLeave"
        @pointerdown="onDown"
        @pointerup="onUp"
        @pointercancel="dragging = false"
        @click.stop
    >
        <div
            class="relative h-1 w-full overflow-hidden rounded-full bg-white/20 transition-[height]
                group-hover/seek:h-1.5"
        >
            <div class="bg-lava absolute inset-y-0 left-0" :style="{ width: `${progress}%` }" />
            <div
                v-if="hover !== null"
                class="absolute inset-y-0 left-0 bg-white/25"
                :style="{ width: `${hoverPercent}%` }"
            />
        </div>

        <!-- Sprite frame and time under the cursor -->
        <div
            v-if="hover !== null"
            class="pointer-events-none absolute bottom-5 z-10 -translate-x-1/2"
            :style="{ left: previewLeft }"
        >
            <div
                v-if="frameStyle"
                class="mb-1 overflow-hidden rounded-md border border-white/15 bg-black shadow-lg"
                :style="frameStyle.box"
            >
                <div :style="frameStyle.image" />
            </div>
            <div
                class="mx-auto w-fit rounded bg-black/80 px-1.5 py-0.5 font-mono text-[10px]
                    text-white"
            >
                {{ formatDuration(hover) }}
            </div>
        </div>
    </div>
</template>
