// Where a dragged item would land in a list, from the pointer and the boxes of the items
// (pointer drag and drop of the profile editor, composables/usePointerDrag.ts). Pure, tests in
// web/tests/dropTarget.test.ts.

export interface Box {
    top: number;
    bottom: number;
    left: number;
    right: number;
}

export type DropAxis = 'vertical' | 'horizontal';

/**
 * The index the pointer inserts at among items laid out along an axis: before the first item
 * whose middle is past the pointer, else at the end. Horizontal lists may wrap: an item on a
 * row below the pointer also comes after it.
 */
export function insertionIndex(boxes: Box[], x: number, y: number, axis: DropAxis): number {
    for (let i = 0; i < boxes.length; i++) {
        const b = boxes[i]!;
        if (axis === 'vertical') {
            if (y < (b.top + b.bottom) / 2) return i;
        } else {
            if (y < b.top) return i;
            if (y <= b.bottom && x < (b.left + b.right) / 2) return i;
        }
    }
    return boxes.length;
}

/**
 * The index to move an item to inside its own list once it is removed from `from`: dropping
 * it after itself shifts the target by one. Null when it would not move.
 */
export function reorderTarget(from: number, insertAt: number): number | null {
    const to = insertAt > from ? insertAt - 1 : insertAt;
    return to === from ? null : to;
}

/** The scroll speed (px per frame) near the top or bottom edge of the viewport while dragging. */
export function autoScrollSpeed(
    y: number,
    top: number,
    bottom: number,
    edge = 60,
    max = 18,
): number {
    if (y < top + edge) return -Math.ceil(((top + edge - y) / edge) * max);
    if (y > bottom - edge) return Math.ceil(((y - (bottom - edge)) / edge) * max);
    return 0;
}
