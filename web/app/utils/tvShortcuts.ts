// Keyboard of the TV page (docs/TV_CHANNELS.md), listed first in the shortcuts dialog (?) while
// on it. Unit tested in web/tests/tv.test.ts.

export const TV_SEEK_STEP_S = 10;
export const TV_VOLUME_STEP = 0.05;

export const TV_SHORTCUTS: readonly { keys: string[]; description: string }[] = [
    { keys: ['↑', 'Page Up'], description: 'Next channel' },
    { keys: ['↓', 'Page Down'], description: 'Previous channel' },
    { keys: ['0', '…', '9'], description: 'Channel number (Enter: go now)' },
    { keys: ['Backspace'], description: 'Back to the channel watched before' },
    { keys: ['Space', 'K'], description: 'Pause (leaves the live position) / Play' },
    { keys: ['←'], description: 'Go back 10s' },
    { keys: ['→'], description: 'Go forward 10s, up to the live position' },
    { keys: ['L'], description: 'Back to live' },
    { keys: ['R'], description: 'Start the programme from the beginning' },
    { keys: ['M'], description: 'Mute / unmute' },
    { keys: ['+', '-'], description: 'Volume' },
    { keys: ['W'], description: 'Add to / remove from Watch later' },
    { keys: ['C'], description: 'Show / hide the chat' },
    { keys: ['I'], description: 'What is on' },
    { keys: ['F'], description: 'Fullscreen' },
    { keys: ['?'], description: 'Shortcuts' },
];

export type TvKeyAction =
    | { kind: 'zap'; step: 1 | -1 }
    | { kind: 'digit'; digit: string }
    | { kind: 'confirm' }
    | { kind: 'last' }
    | { kind: 'toggle' }
    | { kind: 'seek'; delta: number }
    | { kind: 'live' }
    | { kind: 'restart' }
    | { kind: 'mute' }
    | { kind: 'volume'; delta: number }
    | { kind: 'info' }
    | { kind: 'chat' }
    | { kind: 'fullscreen' }
    | { kind: 'help' };

/** Maps a key press (KeyboardEvent fields) to its action. */
export function tvKeyAction(e: {
    key: string;
    ctrlKey: boolean;
    metaKey: boolean;
    altKey: boolean;
}): TvKeyAction | null {
    if (e.ctrlKey || e.metaKey || e.altKey) return null;
    if (/^\d$/.test(e.key)) return { kind: 'digit', digit: e.key };
    switch (e.key.toLowerCase()) {
        case 'arrowup':
        case 'pageup':
        case 'channelup':
            return { kind: 'zap', step: 1 };
        case 'arrowdown':
        case 'pagedown':
        case 'channeldown':
            return { kind: 'zap', step: -1 };
        case 'enter':
            return { kind: 'confirm' };
        case 'backspace':
            return { kind: 'last' };
        case ' ':
        case 'k':
            return { kind: 'toggle' };
        case 'arrowleft':
            return { kind: 'seek', delta: -TV_SEEK_STEP_S };
        case 'arrowright':
            return { kind: 'seek', delta: TV_SEEK_STEP_S };
        case 'l':
            return { kind: 'live' };
        case 'r':
            return { kind: 'restart' };
        case 'm':
            return { kind: 'mute' };
        case '+':
        case '=':
            return { kind: 'volume', delta: TV_VOLUME_STEP };
        case '-':
            return { kind: 'volume', delta: -TV_VOLUME_STEP };
        case 'c':
            return { kind: 'chat' };
        case 'i':
            return { kind: 'info' };
        case 'f':
            return { kind: 'fullscreen' };
        case '?':
            return { kind: 'help' };
    }
    return null;
}
