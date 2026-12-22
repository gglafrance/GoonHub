<script setup lang="ts">
import type { PmvCut, PmvRhythm, PmvScene } from '~/types/pmv';
import type { PmvPlayer } from '~/composables/usePmvPlayer';
import type { PmvHit } from '~/utils/pmvTimelineView';

// Timeline of the editor (docs/PMV.md "Editor"): sections, music with its beats, cuts.
// Dragging an edge moves it (on the beats, Shift frees it), dragging a cut moves its excerpt.
// The drawing is in utils/pmvTimelineView.ts; every action on a cut also has a button in the panels.
const props = defineProps<{
    player: PmvPlayer;
    cuts: PmvCut[];
    rhythm: PmvRhythm;
    peaks: number[];
    duration: number;
    scenes: Record<number, PmvScene>;
    broken: number[];
}>();
const selected = defineModel<number>('selected', { required: true });
const emit = defineEmits<{
    moveCutEdge: [index: number, t: number];
    moveSectionEdge: [index: number, t: number];
    moveExcerpt: [from: number, to: number];
}>();

const scroller = ref<HTMLElement | null>(null);
const canvas = ref<HTMLCanvasElement | null>(null);
const width = ref(800);
const zoom = ref(1);
const scale = computed(() => (width.value / Math.max(1, props.duration)) * zoom.value);
const { time, playing, lateCuts } = props.player;
const target = ref(-1);
const cursor = ref('default');

const images = new Map<number, HTMLImageElement>();
const image = (id: number) => {
    let img = images.get(id);
    if (!img) {
        img = new Image();
        img.onload = draw;
        img.src = `/thumbnails/${id}?size=sm&v=${props.scenes[id]?.version ?? 0}`;
        images.set(id, img);
    }
    return img.complete && img.naturalWidth ? img : null;
};

let queued = 0;
const draw = () => {
    queued ||= requestAnimationFrame(() => {
        queued = 0;
        const el = canvas.value;
        const ctx = el?.getContext('2d');
        if (!el || !ctx) return;
        const ratio = window.devicePixelRatio || 1;
        el.width = Math.round(width.value * ratio);
        el.height = Math.round(PMV_TIMELINE_HEIGHT * ratio);
        ctx.scale(ratio, ratio);
        const css = getComputedStyle(el);
        const color = (name: string) => css.getPropertyValue(`--color-${name}`).trim();
        drawTimeline(ctx, {
            scale: scale.value,
            left: scroller.value?.scrollLeft ?? 0,
            width: width.value,
            duration: props.duration,
            cuts: props.cuts,
            rhythm: props.rhythm,
            peaks: props.peaks,
            selected: selected.value,
            target: target.value,
            broken: new Set(props.broken),
            late: lateCuts.value,
            image,
            colors: {
                accent: color('lava'),
                dim: color('dim'),
                border: color('border'),
                surface: color('surface'),
                good: color('emerald'),
            },
        });
    });
};
watch(
    () => [props.cuts, props.rhythm, props.peaks, props.broken, selected.value, target.value],
    draw,
);
watch([scale, lateCuts], () => void nextTick(draw));

const setZoom = (next: number) => {
    const el = scroller.value;
    if (!el) return;
    // The position stays where it is on screen
    const x = time.value * scale.value - el.scrollLeft;
    const anchor = x >= 0 && x <= width.value ? x : width.value / 2;
    const at = (el.scrollLeft + anchor) / scale.value;
    zoom.value = Math.min(200, Math.max(1, next));
    void nextTick(() => (el.scrollLeft = at * scale.value - anchor));
};
const onWheel = (e: WheelEvent) => {
    if (!e.ctrlKey && !e.metaKey) return;
    e.preventDefault();
    setZoom(zoom.value * Math.exp(-e.deltaY / 300));
};
// Follows the position while it plays
watch(time, (t) => {
    const el = scroller.value;
    if (!el || !playing.value || drag) return;
    const x = t * scale.value - el.scrollLeft;
    if (x < 0 || x > width.value * 0.9) el.scrollLeft = t * scale.value - width.value * 0.1;
});

let drag: { hit: PmvHit; x: number; moved: boolean } | null = null;
const at = (e: PointerEvent) => {
    const box = scroller.value?.getBoundingClientRect();
    const x = e.clientX - (box?.left ?? 0) + (scroller.value?.scrollLeft ?? 0);
    return { x, y: e.clientY - (box?.top ?? 0), t: x / scale.value };
};
const onDown = (e: PointerEvent) => {
    if (e.button !== 0) return;
    const { x, y, t } = at(e);
    const hit = timelineHit(x, y, scale.value, props.cuts, props.rhythm);
    drag = { hit, x: e.clientX, moved: false };
    canvas.value?.setPointerCapture(e.pointerId);
    if (hit.kind === 'time') props.player.seek(t);
    if (hit.kind === 'cut' || hit.kind === 'cut-edge') selected.value = hit.index;
};
const onMove = (e: PointerEvent) => {
    const { x, y, t } = at(e);
    if (!drag) {
        const { kind } = timelineHit(x, y, scale.value, props.cuts, props.rhythm);
        cursor.value = kind.endsWith('edge') ? 'col-resize' : kind === 'cut' ? 'grab' : 'default';
        return;
    }
    if (Math.abs(e.clientX - drag.x) > 4) drag.moved = true;
    if (!drag.moved) return;
    const snapped = e.shiftKey ? t : snapToBeat(t, props.rhythm.beats, 12 / scale.value);
    if (drag.hit.kind === 'time') props.player.seek(t);
    else if (drag.hit.kind === 'cut-edge') emit('moveCutEdge', drag.hit.index, snapped);
    else if (drag.hit.kind === 'section-edge') emit('moveSectionEdge', drag.hit.index, snapped);
    else target.value = cutIndexAt(props.cuts, t);
};
const onUp = (e: PointerEvent) => {
    const d = drag;
    drag = null;
    if (d?.hit.kind === 'cut') {
        if (d.moved && target.value >= 0 && e.type === 'pointerup')
            emit('moveExcerpt', d.hit.index, target.value);
        else if (!d.moved && !playing.value)
            props.player.seek((props.cuts[d.hit.index]?.start ?? 0) + 0.01);
    }
    target.value = -1;
};

let observer: ResizeObserver | null = null;
onMounted(() => {
    observer = new ResizeObserver(([entry]) => {
        width.value = Math.max(100, entry?.contentRect.width ?? 800);
        draw();
    });
    if (scroller.value) observer.observe(scroller.value);
});
onBeforeUnmount(() => {
    observer?.disconnect();
    cancelAnimationFrame(queued);
});
</script>

<template>
    <div class="border-border bg-panel rounded-xl border p-2">
        <div class="text-dim mb-1 flex items-center gap-2 text-[11px]">
            <span class="font-mono">{{ formatPmvTime(time, true) }}</span>
            <span class="hidden sm:inline">
                Drag an edge to move it, a cut to move its excerpt. Shift ignores the beats.
            </span>
            <span class="ml-auto flex items-center gap-1">
                <button
                    type="button"
                    class="hover:text-white"
                    aria-label="Zoom out"
                    @click="setZoom(zoom / 1.6)"
                >
                    <Icon name="heroicons:magnifying-glass-minus" size="15" />
                </button>
                <button
                    type="button"
                    class="hover:text-white"
                    aria-label="Zoom in"
                    @click="setZoom(zoom * 1.6)"
                >
                    <Icon name="heroicons:magnifying-glass-plus" size="15" />
                </button>
            </span>
        </div>
        <div
            ref="scroller"
            class="relative overflow-x-auto overflow-y-hidden"
            @scroll.passive="draw"
            @wheel="onWheel"
        >
            <div
                class="relative"
                :style="{ width: `${duration * scale}px`, height: `${PMV_TIMELINE_HEIGHT}px` }"
            >
                <canvas
                    ref="canvas"
                    class="sticky left-0 block touch-pan-x"
                    :style="{ width: `${width}px`, height: `${PMV_TIMELINE_HEIGHT}px`, cursor }"
                    aria-label="Timeline of the cuts"
                    role="img"
                    @pointerdown="onDown"
                    @pointermove="onMove"
                    @pointerup="onUp"
                    @pointercancel="onUp"
                />
                <div
                    class="pointer-events-none absolute top-0 bottom-0 left-0 w-0.5 bg-white"
                    :style="{ transform: `translateX(${time * scale}px)` }"
                />
            </div>
        </div>
    </div>
</template>
