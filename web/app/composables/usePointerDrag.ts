import type { Ref } from 'vue';
import type { DropAxis } from '~/utils/dropTarget';

/** What is being dragged (profile editor, tier lists). */
export interface DragItem {
    kind: 'block' | 'section' | 'tab' | 'palette' | 'tier_item';
    /** Block, section, tab or item id; the block type for the palette */
    id: string;
    label: string;
}

/** A drop area: its element carries data-drop-zone="<key>", its items data-drop-item. */
export interface DropZoneSpec {
    key: string;
    axis: DropAxis;
    accepts: (item: DragItem) => boolean;
    drop: (item: DragItem, index: number) => void;
}

export interface PointerDrag {
    /** The dragged item, once the pointer moved past the threshold */
    item: Ref<DragItem | null>;
    /** The zone and index the item would be dropped at */
    over: Ref<{ zone: string; index: number } | null>;
    pointer: Ref<{ x: number; y: number }>;
    /** Starts tracking a drag from a handle (pointerdown) */
    start: (e: PointerEvent, item: DragItem) => void;
    register: (spec: DropZoneSpec) => () => void;
    cancel: () => void;
}

const THRESHOLD = 5;

/**
 * Drag and drop with the Pointer Events: mouse, touch and pen alike (the HTML5 drag events
 * used elsewhere do not fire on touch screens). A drag starts from a handle (give it the
 * touch-none class so that touch does not scroll), shows a ghost following the pointer,
 * scrolls the page near the edges of the viewport, and drops on the innermost zone under the
 * pointer that accepts the item, at the index computed from its items' boxes. Escape cancels.
 * Keyboard moves are handled by the editor (useProfileEditor), not here.
 */
export function usePointerDrag(): PointerDrag {
    const item = ref<DragItem | null>(null);
    const over = ref<{ zone: string; index: number } | null>(null);
    const pointer = ref({ x: 0, y: 0 });
    const zones = new Map<string, DropZoneSpec>();
    let pending: { item: DragItem; x: number; y: number; id: number } | null = null;
    let frame = 0;

    function zoneAt(
        x: number,
        y: number,
        dragged: DragItem,
    ): { spec: DropZoneSpec; el: HTMLElement } | null {
        let el = document.elementFromPoint(x, y)?.closest<HTMLElement>('[data-drop-zone]') ?? null;
        while (el) {
            const spec = zones.get(el.dataset.dropZone ?? '');
            if (spec?.accepts(dragged)) return { spec, el };
            el = el.parentElement?.closest<HTMLElement>('[data-drop-zone]') ?? null;
        }
        return null;
    }

    function hover(x: number, y: number) {
        const dragged = item.value;
        if (!dragged) return;
        const hit = zoneAt(x, y, dragged);
        if (!hit) {
            over.value = null;
            return;
        }
        const items = Array.from(hit.el.querySelectorAll<HTMLElement>(':scope > [data-drop-item]'));
        const index = insertionIndex(
            items.map((i) => i.getBoundingClientRect()),
            x,
            y,
            hit.spec.axis,
        );
        if (over.value?.zone !== hit.spec.key || over.value.index !== index) {
            over.value = { zone: hit.spec.key, index };
        }
    }

    function scrollLoop() {
        if (!item.value) return;
        const speed = autoScrollSpeed(pointer.value.y, 0, window.innerHeight);
        if (speed) {
            window.scrollBy(0, speed);
            hover(pointer.value.x, pointer.value.y);
        }
        frame = requestAnimationFrame(scrollLoop);
    }

    function onMove(e: PointerEvent) {
        if (!pending || e.pointerId !== pending.id) return;
        pointer.value = { x: e.clientX, y: e.clientY };
        if (!item.value) {
            if (Math.hypot(e.clientX - pending.x, e.clientY - pending.y) < THRESHOLD) return;
            item.value = pending.item;
            document.body.classList.add('select-none');
            frame = requestAnimationFrame(scrollLoop);
        }
        e.preventDefault();
        hover(e.clientX, e.clientY);
    }

    // The click that follows a drop must not select what is under the pointer
    function swallowClick() {
        const stop = (e: Event) => {
            e.stopPropagation();
            e.preventDefault();
        };
        window.addEventListener('click', stop, { capture: true, once: true });
        setTimeout(() => window.removeEventListener('click', stop, { capture: true }), 0);
    }

    function finish(drop: boolean) {
        const dragged = item.value;
        const target = over.value;
        stop();
        if (!dragged) return;
        swallowClick();
        if (drop && target) zones.get(target.zone)?.drop(dragged, target.index);
    }

    const onUp = (e: PointerEvent) => {
        if (pending && e.pointerId === pending.id) finish(true);
    };
    const onCancel = () => finish(false);
    const onKey = (e: KeyboardEvent) => {
        if (e.key === 'Escape' && item.value) {
            e.preventDefault();
            finish(false);
        }
    };

    function stop() {
        pending = null;
        item.value = null;
        over.value = null;
        cancelAnimationFrame(frame);
        document.body.classList.remove('select-none');
        window.removeEventListener('pointermove', onMove);
        window.removeEventListener('pointerup', onUp);
        window.removeEventListener('pointercancel', onCancel);
        window.removeEventListener('keydown', onKey);
    }

    function start(e: PointerEvent, dragged: DragItem) {
        if (e.pointerType === 'mouse' && e.button !== 0) return;
        stop();
        pending = { item: dragged, x: e.clientX, y: e.clientY, id: e.pointerId };
        pointer.value = { x: e.clientX, y: e.clientY };
        window.addEventListener('pointermove', onMove, { passive: false });
        window.addEventListener('pointerup', onUp);
        window.addEventListener('pointercancel', onCancel);
        window.addEventListener('keydown', onKey);
    }

    function register(spec: DropZoneSpec) {
        zones.set(spec.key, spec);
        return () => {
            if (zones.get(spec.key) === spec) zones.delete(spec.key);
        };
    }

    onScopeDispose(stop);

    return { item, over, pointer, start, register, cancel: () => finish(false) };
}
