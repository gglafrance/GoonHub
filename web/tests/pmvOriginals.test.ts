import { describe, expect, test } from 'bun:test';
import { pmvOriginalPath, pmvSourceVideos } from '../app/utils/pmvOriginals';
import type { PmvCut } from '../app/types/pmv';

const cut = (id: string, scene_id: number, start: number, end: number, src_in = 0): PmvCut => ({
    id,
    scene_id,
    src_in,
    src_out: src_in + end - start,
    start,
    end,
});

describe('original videos of a PMV', () => {
    test('one entry per video, in order of appearance, with its excerpts', () => {
        const videos = pmvSourceVideos([cut('c', 7, 5, 6), cut('a', 7, 0, 2), cut('b', 3, 2, 5)]);
        expect(videos.map((v) => v.sceneId)).toEqual([7, 3]);
        expect(videos[0]!.cuts.map((c) => c.id)).toEqual(['a', 'c']);
        expect(videos.map((v) => v.shown)).toEqual([3, 3]);
        expect(pmvSourceVideos([])).toEqual([]);
    });

    test('the original opens at the start of the excerpt', () => {
        expect(pmvOriginalPath(cut('a', 12, 0, 2, 83.7))).toBe('/watch/12?t=83');
    });
});
