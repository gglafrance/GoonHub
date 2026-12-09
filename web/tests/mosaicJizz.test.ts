import { describe, expect, test } from 'bun:test';
import { mosaicJizzTargets, mosaicJizzToastText } from '../app/utils/mosaicJizz';

describe('O all', () => {
    test('one O per distinct scene, in tile order', () => {
        expect(
            mosaicJizzTargets([
                { status: 'ready', sceneId: 4 },
                // a marker and a range of scene 4: no second O
                { status: 'ready', sceneId: 4 },
                { status: 'ready', sceneId: 9 },
                { status: 'ready', sceneId: 4 },
                { status: 'ready', sceneId: 2 },
            ]),
        ).toEqual({ sceneIds: [4, 9, 2], unavailable: 0 });
    });

    test('tiles in error or loading are left out and counted', () => {
        expect(
            mosaicJizzTargets([
                { status: 'error', sceneId: null },
                { status: 'loading', sceneId: null },
                { status: 'ready', sceneId: 3 },
                { status: 'ready', sceneId: null },
            ]),
        ).toEqual({ sceneIds: [3], unavailable: 3 });
        expect(mosaicJizzTargets([])).toEqual({ sceneIds: [], unavailable: 0 });
    });

    test('toast text', () => {
        expect(mosaicJizzToastText(1, 0)).toBe('O added to 1 video');
        expect(mosaicJizzToastText(5, 0)).toBe('O added to 5 videos');
        expect(mosaicJizzToastText(3, 2)).toBe('O added to 3 videos (2 unavailable, skipped)');
        expect(mosaicJizzToastText(0, 1)).toBe('No O added (1 unavailable, skipped)');
    });
});
