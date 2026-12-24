/**
 * Moves an element (a video player) to the end of another parent. Element.moveBefore keeps the
 * media state (playback, picture-in-picture) during the move where supported; appendChild is the
 * fallback (some browsers then pause the video or leave picture-in-picture). Used by the
 * picture-in-picture keeper and the mini-player.
 */
export function moveElementInto(parent: HTMLElement, el: Element) {
    const moveBefore = (
        parent as unknown as { moveBefore?: (node: Node, child: Node | null) => void }
    ).moveBefore;
    if (typeof moveBefore === 'function') {
        try {
            moveBefore.call(parent, el, null);
            return;
        } catch {
            // fall back to appendChild
        }
    }
    parent.appendChild(el);
}
