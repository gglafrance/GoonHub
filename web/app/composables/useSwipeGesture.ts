import type { SwipeVote } from '~/types/swipe';

interface SwipeGestureOptions {
    enabled: () => boolean;
    onVote: (vote: SwipeVote, from: { dx: number; dy: number }) => void;
    onTap: (x: number, width: number) => void;
}

// The speed is the one of the last moments of the gesture, not of the whole of it
const SPEED_WINDOW_MS = 90;

/** Drag of the top card of Swipe Match with a finger, a pen or the mouse (utils/swipe.ts). */
export function useSwipeGesture(options: SwipeGestureOptions) {
    const dx = ref(0);
    const dy = ref(0);
    const dragging = ref(false);
    const size = ref({ width: 1, height: 1 });

    let pointer: number | null = null;
    let startX = 0;
    let startY = 0;
    let left = 0;
    let moved = false;
    let samples: { x: number; y: number; t: number }[] = [];

    const hint = computed(() => swipeHint({ dx: dx.value, dy: dy.value, ...size.value }));

    function reset() {
        pointer = null;
        dragging.value = false;
        dx.value = 0;
        dy.value = 0;
    }

    function down(e: PointerEvent) {
        if (pointer !== null || !options.enabled() || e.button !== 0) return;
        const el = e.currentTarget as HTMLElement;
        const box = el.getBoundingClientRect();
        pointer = e.pointerId;
        el.setPointerCapture(e.pointerId);
        startX = e.clientX;
        startY = e.clientY;
        left = box.left;
        size.value = { width: box.width, height: box.height };
        moved = false;
        samples = [{ x: e.clientX, y: e.clientY, t: e.timeStamp }];
    }

    function move(e: PointerEvent) {
        if (e.pointerId !== pointer) return;
        const x = e.clientX - startX;
        const y = e.clientY - startY;
        if (!moved && Math.hypot(x, y) < SWIPE_TAP_SLOP) return;
        moved = true;
        dragging.value = true;
        dx.value = x;
        dy.value = y;
        samples = samples.filter((s) => e.timeStamp - s.t < SPEED_WINDOW_MS);
        samples.push({ x: e.clientX, y: e.clientY, t: e.timeStamp });
    }

    function up(e: PointerEvent) {
        if (e.pointerId !== pointer) return;
        if (!moved) {
            reset();
            options.onTap(e.clientX - left, size.value.width);
            return;
        }
        const from = samples.find((s) => e.timeStamp - s.t < SPEED_WINDOW_MS);
        const dt = from ? Math.max(1, e.timeStamp - from.t) : 1;
        const drag = { dx: dx.value, dy: dy.value };
        const vote = swipeDecision({
            ...drag,
            vx: from ? (e.clientX - from.x) / dt : 0,
            vy: from ? (e.clientY - from.y) / dt : 0,
            ...size.value,
        });
        reset();
        if (vote) options.onVote(vote, drag);
    }

    function cancel(e: PointerEvent) {
        if (e.pointerId === pointer) reset();
    }

    return { dx, dy, dragging, hint, down, move, up, cancel, reset };
}
