// Progress bar flashed at the bottom of the fullscreen player after a keyboard seek (arrows,
// J/L, frame steps), when the video.js control bar is hidden. Component: components/player/SeekBar.vue.
// Tests in web/tests/playerSeekBar.test.ts.

// video.js event triggered by useScenePlayerShortcuts after each keyboard seek
export const KEYBOARD_SEEK_EVENT = 'goonhub:keyboardseek';

// How long the bar stays after the last keyboard seek
export const SEEK_BAR_VISIBLE_MS = 1500;

// seekBarPercent is the share of the video before time, in percent (0-100).
export function seekBarPercent(time: number, duration: number): number {
    if (!Number.isFinite(time) || !Number.isFinite(duration) || duration <= 0) return 0;
    return Math.min(100, Math.max(0, (time / duration) * 100));
}

// shouldShowSeekBar tells whether a keyboard seek flashes the bar: only in fullscreen and while
// the control bar (and its own progress bar) is hidden.
export function shouldShowSeekBar(state: { fullscreen: boolean; userActive: boolean }): boolean {
    return state.fullscreen && !state.userActive;
}
