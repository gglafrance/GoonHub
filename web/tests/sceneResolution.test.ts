import { describe, expect, test } from 'bun:test';
import { resolutionLabel, resolutionShortSide } from '../app/utils/sceneTable';

describe('resolutionShortSide', () => {
    test('uses the short side of the frame', () => {
        expect(resolutionShortSide(1920, 1080)).toBe(1080);
        expect(resolutionShortSide(1080, 1920)).toBe(1080);
    });

    test('falls back to the height when the width is unknown', () => {
        expect(resolutionShortSide(undefined, 1920)).toBe(1920);
        expect(resolutionShortSide(0, 720)).toBe(720);
    });

    test('is 0 without a height', () => {
        expect(resolutionShortSide(1920, undefined)).toBe(0);
    });
});

describe('resolutionLabel', () => {
    test.each([
        [1920, 1080, '1080p'],
        [1080, 1920, '1080p'],
        [720, 1280, '720p'],
        [1440, 2560, '1440p'],
        [2160, 3840, '4K'],
        [3840, 2160, '4K'],
        [360, 640, '360p'],
    ])('%i x %i is %s', (width, height, label) => {
        expect(resolutionLabel(height, width)).toBe(label);
    });

    test('keeps the height alone when the width is unknown', () => {
        expect(resolutionLabel(1080)).toBe('1080p');
        expect(resolutionLabel(undefined)).toBe('');
    });
});
