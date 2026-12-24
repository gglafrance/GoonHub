<script setup lang="ts">
import type { MapTile } from '~/utils/libraryMapTiles';
import type { MapDirection, MapView } from '~/utils/treemap';

// The map: a treemap that zooms (wheel, pinch, + and -) and pans (drag, arrow keys from zone to
// zone). Zooming lays the zones out larger rather than scaling a picture, so their names and
// thumbnails stay sharp. Nothing runs while idle.
const props = defineProps<{
    tiles: MapTile[];
    /** Changes when another place is shown: the zoom starts again */
    placeKey: string;
    /** Shares of the zones when they were last seen (the fog recedes from there) */
    seen: SeenShares;
    label: string;
}>();

const frame = ref<HTMLElement | null>(null);
const width = ref(0);
const height = ref(0);
const view = shallowRef<MapView>({ ...MAP_VIEW_FULL });

const rects = computed(() =>
    treemapLayout(
        props.tiles.map((t) => t.weight),
        width.value,
        height.value,
    ),
);

// Thumbnails of the whole map, whatever the zoom: fewer on a small screen
const covers = computed(() =>
    coverCounts(
        props.tiles.map((t, i) => {
            const r = rects.value[i]!;
            return { area: r.w * r.h, covers: t.comparison ? 0 : (t.zone?.covers.length ?? 0) };
        }),
        width.value < 640 ? 32 : 96,
    ),
);

const boxes = computed(() => {
    const { k, x, y } = view.value;
    return props.tiles.map((tile, i) => {
        const r = rects.value[i]!;
        const box = { x: r.x * k, y: r.y * k, w: r.w * k, h: r.h * k };
        const visible =
            box.x + x < width.value &&
            box.x + box.w + x > 0 &&
            box.y + y < height.value &&
            box.y + box.h + y > 0;
        return { tile, box, visible, covers: covers.value[i]! };
    });
});

// The fog starts where it was last seen, then recedes once the zones are drawn
const revealed = ref(false);
let revealFrame = 0;
const reveal = () => {
    cancelAnimationFrame(revealFrame);
    revealed.value = false;
    revealFrame = requestAnimationFrame(() => {
        revealFrame = requestAnimationFrame(() => (revealed.value = true));
    });
};
const openingOf = (tile: MapTile) =>
    fogOpening(revealed.value ? tile.share : Math.min(tile.share, props.seen[tile.seenKey] ?? 0));

// --- View ---

const reducedMotion = () => window.matchMedia('(prefers-reduced-motion: reduce)').matches;
let animation = 0;
const stopAnimation = () => cancelAnimationFrame(animation);

const setView = (next: MapView) => {
    stopAnimation();
    view.value = next;
};

/** Moves to a view in a fifth of a second (at once with reduced motion). */
const animateTo = (target: MapView) => {
    stopAnimation();
    const from = view.value;
    if (reducedMotion()) {
        view.value = target;
        return;
    }
    const start = performance.now();
    const step = (now: number) => {
        const t = Math.min(1, Math.max(0, (now - start) / 200));
        const e = 1 - (1 - t) ** 3;
        view.value = {
            k: from.k + (target.k - from.k) * e,
            x: from.x + (target.x - from.x) * e,
            y: from.y + (target.y - from.y) * e,
        };
        if (t < 1) animation = requestAnimationFrame(step);
    };
    animation = requestAnimationFrame(step);
};

const zoomBy = (factor: number) =>
    animateTo(
        zoomMapView(
            view.value,
            factor,
            width.value / 2,
            height.value / 2,
            width.value,
            height.value,
        ),
    );
const resetView = () => animateTo({ ...MAP_VIEW_FULL });

const pointIn = (e: { clientX: number; clientY: number }) => {
    const box = frame.value!.getBoundingClientRect();
    return { x: e.clientX - box.left, y: e.clientY - box.top };
};

// The wheel zooms, except while the page itself is being scrolled past the map
let lastPageScroll = -Infinity;
const onPageScroll = () => (lastPageScroll = performance.now());
const onWheel = (e: WheelEvent) => {
    if (!e.ctrlKey && performance.now() - lastPageScroll < 300) return;
    const lines = e.deltaMode === 1 ? 16 : e.deltaMode === 2 ? 400 : 1;
    const factor = Math.exp(-e.deltaY * lines * (e.ctrlKey ? 0.01 : 0.002));
    const at = pointIn(e);
    const next = zoomMapView(view.value, factor, at.x, at.y, width.value, height.value);
    // Already whole: the page scrolls
    if (next.k === view.value.k && !e.ctrlKey) return;
    e.preventDefault();
    setView(next);
};

// Drag and pinch
const pointers = new Map<number, { x: number; y: number }>();
let dragStart: { x: number; y: number; view: MapView } | null = null;
let dragged = false;
const dragging = ref(false);

const pinchState = () => {
    const [a, b] = [...pointers.values()];
    return {
        x: (a!.x + b!.x) / 2,
        y: (a!.y + b!.y) / 2,
        distance: Math.max(1, Math.hypot(a!.x - b!.x, a!.y - b!.y)),
    };
};

const onPointerDown = (e: PointerEvent) => {
    if (e.pointerType === 'mouse' && e.button !== 0) return;
    stopAnimation();
    pointers.set(e.pointerId, pointIn(e));
    if (pointers.size === 1) {
        dragged = false;
        dragStart = { ...pointIn(e), view: view.value };
    }
};

const onPointerMove = (e: PointerEvent) => {
    if (!pointers.has(e.pointerId)) return;
    if (pointers.size === 2) {
        const before = pinchState();
        pointers.set(e.pointerId, pointIn(e));
        const after = pinchState();
        dragged = true;
        const zoomed = zoomMapView(
            view.value,
            after.distance / before.distance,
            before.x,
            before.y,
            width.value,
            height.value,
        );
        setView(
            clampMapView(
                {
                    k: zoomed.k,
                    x: zoomed.x + after.x - before.x,
                    y: zoomed.y + after.y - before.y,
                },
                width.value,
                height.value,
            ),
        );
        return;
    }
    const at = pointIn(e);
    pointers.set(e.pointerId, at);
    if (pointers.size > 1 || !dragStart || view.value.k <= 1) return;
    const dx = at.x - dragStart.x;
    const dy = at.y - dragStart.y;
    if (!dragging.value) {
        if (Math.hypot(dx, dy) < 6) return;
        dragged = true;
        dragging.value = true;
        frame.value?.setPointerCapture(e.pointerId);
    }
    setView(
        clampMapView(
            { k: dragStart.view.k, x: dragStart.view.x + dx, y: dragStart.view.y + dy },
            width.value,
            height.value,
        ),
    );
};

const onPointerEnd = (e: PointerEvent) => {
    if (!pointers.delete(e.pointerId)) return;
    dragging.value = false;
    // One finger left after a pinch: the drag goes on from here
    const [rest] = [...pointers.values()];
    dragStart = rest ? { ...rest, view: view.value } : null;
};

// The click that ends a drag opens nothing
const onClickCapture = (e: MouseEvent) => {
    if (!dragged || e.detail === 0) return;
    e.preventDefault();
    e.stopPropagation();
};

// --- Keyboard: one tab stop, the arrows go from zone to zone ---

const current = ref(0);

// A zone reached with the keyboard comes into view (a click must not move the map)
const onFocus = (index: number, e: FocusEvent) => {
    current.value = index;
    const rect = rects.value[index];
    if (rect && view.value.k > 1 && (e.target as HTMLElement).matches(':focus-visible')) {
        animateTo(revealInMapView(view.value, rect, width.value, height.value));
    }
};

const ARROWS: Record<string, MapDirection> = {
    ArrowLeft: 'left',
    ArrowRight: 'right',
    ArrowUp: 'up',
    ArrowDown: 'down',
};
const onKeydown = (e: KeyboardEvent) => {
    if (e.ctrlKey || e.metaKey || e.altKey) return;
    const direction = ARROWS[e.key];
    if (direction) {
        const next = neighbourRect(rects.value, current.value, direction);
        if (next >= 0) {
            frame.value?.querySelectorAll('a')[next]?.focus({ preventScroll: true });
        }
    } else if (e.key === '+' || e.key === '=') zoomBy(1.6);
    else if (e.key === '-') zoomBy(1 / 1.6);
    else if (e.key === '0') resetView();
    else return;
    e.preventDefault();
    e.stopPropagation();
};

watch(
    () => props.placeKey,
    () => {
        setView({ ...MAP_VIEW_FULL });
        current.value = 0;
        reveal();
    },
);
watch(
    () => props.tiles.length,
    (n) => {
        if (current.value >= n) current.value = 0;
    },
);

let observer: ResizeObserver | null = null;
onMounted(() => {
    const el = frame.value!;
    const measure = () => {
        width.value = el.clientWidth;
        height.value = el.clientHeight;
        view.value = clampMapView(view.value, width.value, height.value);
    };
    measure();
    observer = new ResizeObserver(measure);
    observer.observe(el);
    // not passive: the page must not scroll while the map zooms
    el.addEventListener('wheel', onWheel, { passive: false });
    window.addEventListener('scroll', onPageScroll, { passive: true });
    reveal();
});
onBeforeUnmount(() => {
    observer?.disconnect();
    frame.value?.removeEventListener('wheel', onWheel);
    window.removeEventListener('scroll', onPageScroll);
    stopAnimation();
    cancelAnimationFrame(revealFrame);
});
</script>

<template>
    <div class="relative">
        <div
            ref="frame"
            role="group"
            :aria-label="label"
            class="border-border bg-void relative h-full w-full overflow-clip rounded-xl border
                select-none"
            :class="dragging ? 'cursor-grabbing' : view.k > 1 ? 'cursor-grab' : ''"
            :style="{ touchAction: view.k > 1 ? 'none' : 'pan-y' }"
            @pointerdown="onPointerDown"
            @pointermove="onPointerMove"
            @pointerup="onPointerEnd"
            @pointercancel="onPointerEnd"
            @pointerleave="onPointerEnd"
            @click.capture="onClickCapture"
            @dragstart.prevent
            @keydown="onKeydown"
        >
            <div
                class="absolute top-0 left-0"
                :style="{ transform: `translate(${view.x}px, ${view.y}px)` }"
            >
                <NuxtLink
                    v-for="({ tile, box, visible, covers: n }, i) in boxes"
                    :key="tile.key"
                    :to="{ query: tile.query }"
                    :tabindex="i === current ? 0 : -1"
                    :aria-label="tile.description"
                    :title="tile.description"
                    draggable="false"
                    class="focus-visible:ring-lava absolute block hover:z-10 hover:brightness-125
                        focus-visible:z-20 focus-visible:ring-2 focus-visible:outline-none"
                    :style="{
                        left: `${box.x}px`,
                        top: `${box.y}px`,
                        width: `${box.w}px`,
                        height: `${box.h}px`,
                    }"
                    @focus="onFocus(i, $event)"
                >
                    <LibraryMapTile
                        :tile="tile"
                        :width="box.w"
                        :height="box.h"
                        :covers="n"
                        :load="visible"
                        :opening="openingOf(tile)"
                    />
                </NuxtLink>
            </div>
        </div>

        <div class="absolute right-2 bottom-2 z-30 flex flex-col gap-1">
            <button
                v-for="b in [
                    { icon: 'heroicons:plus', label: 'Zoom in (+)', run: () => zoomBy(1.6) },
                    { icon: 'heroicons:minus', label: 'Zoom out (-)', run: () => zoomBy(1 / 1.6) },
                    {
                        icon: 'heroicons:arrows-pointing-out',
                        label: 'Whole map (0)',
                        run: resetView,
                    },
                ]"
                :key="b.icon"
                type="button"
                class="border-border bg-panel text-muted hover:border-border-hover flex h-8 w-8
                    items-center justify-center rounded-lg border hover:text-white
                    disabled:opacity-40"
                :disabled="view.k <= 1 && b.icon !== 'heroicons:plus'"
                :title="b.label"
                :aria-label="b.label"
                @click="b.run"
            >
                <Icon :name="b.icon" size="14" />
            </button>
        </div>
    </div>
</template>
