import { describe, expect, test } from 'bun:test';
import { seekBarPercent, shouldShowSeekBar } from '../app/utils/playerSeekBar';

describe('seekBarPercent', () => {
    test('share of the video before the time', () => {
        expect(seekBarPercent(30, 120)).toBe(25);
        expect(seekBarPercent(0, 120)).toBe(0);
        expect(seekBarPercent(120, 120)).toBe(100);
    });
    test('clamped, and 0 without a usable duration', () => {
        expect(seekBarPercent(-5, 120)).toBe(0);
        expect(seekBarPercent(200, 120)).toBe(100);
        expect(seekBarPercent(10, 0)).toBe(0);
        expect(seekBarPercent(10, Number.NaN)).toBe(0);
        expect(seekBarPercent(Number.NaN, 120)).toBe(0);
    });
});

describe('shouldShowSeekBar', () => {
    test('only in fullscreen while the control bar is hidden', () => {
        expect(shouldShowSeekBar({ fullscreen: true, userActive: false })).toBe(true);
        expect(shouldShowSeekBar({ fullscreen: true, userActive: true })).toBe(false);
        expect(shouldShowSeekBar({ fullscreen: false, userActive: false })).toBe(false);
    });
});
