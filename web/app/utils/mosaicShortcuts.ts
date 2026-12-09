// Keyboard shortcuts of the mosaic page (docs/MOSAIC.md), listed first in the keyboard
// shortcuts modal while on the page. "The selected tile" is chosen with 1-9 (or a click);
// without one, the seeking keys apply to every tile.
import { MOSAIC_SEEK_STEP_S, MOSAIC_VOLUME_STEP } from './mosaic';

export interface MosaicShortcut {
    keys: string[];
    description: string;
}

export const MOSAIC_SHORTCUTS: MosaicShortcut[] = [
    { keys: ['Space'], description: 'Play / pause every tile' },
    { keys: ['K'], description: 'Play / pause the selected tile' },
    { keys: ['1-9'], description: 'Select a tile (again: unselect)' },
    { keys: ['M'], description: 'Mute all / restore the mix' },
    { keys: ['Shift M'], description: 'Unmute all: the sound of every tile on' },
    { keys: ['U'], description: 'Mute / unmute the selected tile' },
    { keys: ['S'], description: 'Solo the selected tile / previous mix' },
    { keys: ['↑', '↓'], description: 'Volume of the selected tile (master without one)' },
    { keys: ['←', '→'], description: 'Seek 10 s (selected tile, else every tile)' },
    { keys: ['R'], description: 'Random moment (selected tile, else every tile)' },
    { keys: ['Shift R'], description: 'Random moment for every tile' },
    { keys: ['Z'], description: 'Make the selected tile bigger / exit focus' },
    { keys: ['Shift S'], description: 'Shuffle the places of the tiles' },
    { keys: ['A'], description: 'Add videos or markers' },
    { keys: ['X', 'Del'], description: 'Remove the selected tile' },
    { keys: ['F'], description: 'Fullscreen' },
    { keys: ['L'], description: 'Layout: smart / grid' },
    { keys: ['O'], description: 'O all: one O on every video of the mosaic' },
    { keys: ['Esc'], description: 'Unselect, then exit focus' },
    { keys: ['?'], description: 'Show the shortcuts' },
];

/** The action of a key press on the mosaic page (null: not a mosaic shortcut). */
export type MosaicKeyAction =
    | { kind: 'toggleAll' }
    | { kind: 'toggleSelected' }
    | { kind: 'select'; index: number }
    | { kind: 'muteAll' }
    | { kind: 'unmuteAll' }
    | { kind: 'layout' }
    | { kind: 'jizzAll' }
    | { kind: 'muteSelected' }
    | { kind: 'solo' }
    | { kind: 'volume'; delta: number }
    | { kind: 'seek'; delta: number }
    | { kind: 'random'; all: boolean }
    | { kind: 'focus' }
    | { kind: 'shuffle' }
    | { kind: 'add' }
    | { kind: 'remove' }
    | { kind: 'fullscreen' }
    | { kind: 'escape' }
    | { kind: 'help' };

/** Maps a key press (KeyboardEvent fields) to its action. */
export function mosaicKeyAction(e: {
    key: string;
    shiftKey: boolean;
    ctrlKey: boolean;
    metaKey: boolean;
    altKey: boolean;
}): MosaicKeyAction | null {
    if (e.ctrlKey || e.metaKey || e.altKey) return null;
    const key = e.key;
    if (key === '?') return { kind: 'help' };
    if (/^[1-9]$/.test(key)) return { kind: 'select', index: Number(key) - 1 };
    switch (key) {
        case ' ':
            return { kind: 'toggleAll' };
        case 'ArrowLeft':
            return { kind: 'seek', delta: -MOSAIC_SEEK_STEP_S };
        case 'ArrowRight':
            return { kind: 'seek', delta: MOSAIC_SEEK_STEP_S };
        case 'ArrowUp':
            return { kind: 'volume', delta: MOSAIC_VOLUME_STEP };
        case 'ArrowDown':
            return { kind: 'volume', delta: -MOSAIC_VOLUME_STEP };
        case 'Escape':
            return { kind: 'escape' };
        case 'Delete':
            return { kind: 'remove' };
    }
    switch (key.toLowerCase()) {
        case 'k':
            return { kind: 'toggleSelected' };
        case 'm':
            return e.shiftKey ? { kind: 'unmuteAll' } : { kind: 'muteAll' };
        case 'l':
            return { kind: 'layout' };
        case 'o':
            return { kind: 'jizzAll' };
        case 'u':
            return { kind: 'muteSelected' };
        case 's':
            return e.shiftKey ? { kind: 'shuffle' } : { kind: 'solo' };
        case 'r':
            return { kind: 'random', all: e.shiftKey };
        case 'z':
            return { kind: 'focus' };
        case 'a':
            return { kind: 'add' };
        case 'x':
            return { kind: 'remove' };
        case 'f':
            return { kind: 'fullscreen' };
    }
    return null;
}
