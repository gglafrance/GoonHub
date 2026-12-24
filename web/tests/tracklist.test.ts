import { describe, expect, test } from 'bun:test';
import {
    activeTracklistRow,
    entrySegmentIds,
    filterTracklistBlocks,
    markersResultText,
    sceneAtLink,
    sharedRelationText,
    tracklistBlocks,
    tracklistCount,
    tracklistCoverage,
    tracklistEmptyText,
    tracklistRowKey,
    tracklistRows,
    tracklistSources,
    tracklistTabLabel,
    tracklistTabShown,
} from '../app/utils/tracklist';
import {
    durationText,
    expectedRunSeconds,
    libraryNotAnalyzed,
    missingScenes,
    parseAnalysisField,
    runProgress,
    runSecondsLeft,
    shownAnalysisValue,
    TRACKLIST_FIELDS,
} from '../app/utils/analysis';
import type { AnalysisRun } from '../app/types/analysis';
import type { Tracklist, TracklistEntry, TracklistOther } from '../app/types/tracklist';

const scene = (id: number) => ({
    id,
    title: `Scene ${id}`,
    duration: 600,
    width: 1280,
    height: 720,
    thumbnail_path: '',
});
const entry = (start: number, end: number, id = 1): TracklistEntry => ({
    start,
    end,
    scene_start: 100,
    scene_end: 100 + end - start,
    match_type: 'both',
    confidence: 0.9,
    segment_ids: [id],
    scene: scene(id),
    copies: [],
    alternatives: [],
});
const other = (id: number): TracklistOther => ({ scene: scene(id), copies: [], passages: [] });
const list = (over: Partial<Tracklist> = {}): Tracklist => ({
    scene_id: 9,
    analysis: 'done',
    is_compilation: null,
    entries: [],
    gaps: [],
    parts: 0,
    covered_seconds: 0,
    appearances: [],
    shared: [],
    ...over,
});

describe('tracklist rows', () => {
    const rows = tracklistRows({
        entries: [entry(0, 60), entry(100, 160, 2), entry(158, 200, 3)],
        gaps: [{ start: 60, end: 100 }],
    });

    test('parts and gaps are in playing order', () => {
        expect(rows.map((r) => `${r.kind} ${r.start}`)).toEqual([
            'entry 0',
            'gap 60',
            'entry 100',
            'entry 158',
        ]);
    });

    test('the row being played, the last started one when two overlap', () => {
        expect(activeTracklistRow(rows, 0)).toBe(0);
        expect(activeTracklistRow(rows, 60)).toBe(1);
        expect(activeTracklistRow(rows, 159)).toBe(3);
        expect(activeTracklistRow(rows, 500)).toBe(-1);
        expect(activeTracklistRow([], 3)).toBe(-1);
    });
});

describe('long tracklists', () => {
    // 14 h 45: 450 excerpts of 177 videos, by groups of 3 of the same video with short holes
    const long = {
        entries: Array.from({ length: 450 }, (_, i) =>
            entry(i * 118, i * 118 + 100, Math.floor(i / 3) + 1),
        ),
        gaps: Array.from({ length: 450 }, (_, i) => ({ start: i * 118 + 100, end: i * 118 + 118 })),
    };
    const rows = tracklistRows(long);
    const blocks = tracklistBlocks(rows);

    test('the excerpts of a video in a row are one block, nothing is lost', () => {
        const videos = blocks.filter((b) => b.entries.length);
        expect(videos).toHaveLength(150);
        expect(videos.every((b) => b.entries.length === 3 && b.rows.length === 5)).toBe(true);
        expect(blocks.flatMap((b) => b.rows)).toEqual(rows);
        expect(blocks[0]).toMatchObject({ start: 0, end: 336 });
        expect(tracklistSources(long)).toBe(150);
    });

    test('a long unknown passage splits a run', () => {
        const split = tracklistRows({
            entries: [entry(0, 60), entry(200, 260), entry(262, 300, 2)],
            gaps: [{ start: 60, end: 200 }],
        });
        expect(tracklistBlocks(split).map((b) => b.rows.length)).toEqual([1, 1, 1, 1]);
        expect(tracklistBlocks([])).toEqual([]);
    });

    test('search by title, other matches included', () => {
        expect(filterTracklistBlocks(blocks, ' ')).toBe(blocks);
        expect(filterTracklistBlocks(blocks, 'scene 150')).toHaveLength(1);
        expect(filterTracklistBlocks(blocks, 'nothing')).toEqual([]);
        const e = entry(0, 60);
        e.alternatives = [entry(0, 60, 77)];
        const one = tracklistBlocks(tracklistRows({ entries: [e], gaps: [] }));
        expect(filterTracklistBlocks(one, '77 SCENE')).toHaveLength(1);
    });

    test('keys are unique', () => {
        expect(new Set(rows.map(tracklistRowKey)).size).toBe(rows.length);
    });
});

describe('the tab', () => {
    const never = list({ analysis: 'none' });
    const clip = { title: 'A clip', duration: 300 };
    const long = { title: 'A video', duration: 1200 };

    test('a long or well named video never analyzed is proposed to the managers only', () => {
        expect(tracklistTabShown(never, long, true, false)).toBe(true);
        expect(tracklistTabShown(never, long, false, false)).toBe(false);
        expect(tracklistTabShown(never, clip, true, false)).toBe(false);
        for (const title of ['Big Compilation', 'best_of_2020', 'BEST-OF', 'compil.mp4', 'My PMV'])
            expect(tracklistTabShown(never, { ...clip, title }, true, false)).toBe(true);
        expect(tracklistTabShown(never, { ...clip, title: 'The best offer' }, true, false)).toBe(
            false,
        );
        const file = { ...clip, original_filename: 'cum_compilation_3.mp4' };
        expect(tracklistTabShown(never, file, true, false)).toBe(true);
    });

    test('nothing to propose', () => {
        for (const analysis of ['done', 'off', 'no_fingerprint'] as const)
            expect(tracklistTabShown(list({ analysis }), long, true, false)).toBe(false);
        const refused = list({ analysis: 'none', is_compilation: false });
        expect(tracklistTabShown(refused, long, true, false)).toBe(false);
        expect(tracklistTabShown(null, long, true, true)).toBe(false);
    });

    test('something in it, a declared compilation, or an analysis just asked for', () => {
        expect(tracklistTabShown(list({ shared: [other(1)] }), clip, false, false)).toBe(true);
        expect(tracklistTabShown(list({ is_compilation: true }), clip, false, false)).toBe(true);
        expect(tracklistTabShown(never, { ...clip, type: 'compilation' }, false, false)).toBe(true);
        expect(tracklistTabShown(list(), long, true, true)).toBe(true);
    });
});

describe('tracklist texts', () => {
    test('coverage', () => {
        const entries = [entry(0, 60), entry(60, 90)];
        expect(tracklistCoverage({ entries, parts: 5 })).toBe('2 of 5 parts identified');
        expect(tracklistCoverage({ entries, parts: 2 })).toBe('All 2 parts identified');
    });

    test('the tab is named after what the scene mostly is', () => {
        expect(tracklistCount(null)).toBe(0);
        expect(tracklistTabLabel(list())).toBe('Tracklist');
        expect(
            tracklistTabLabel(list({ entries: [entry(0, 60)], appearances: [other(1), other(2)] })),
        ).toBe('Tracklist (1)');
        expect(tracklistTabLabel(list({ appearances: [other(1), other(2)] }))).toBe(
            'Appears in (2)',
        );
        expect(tracklistTabLabel(list({ shared: [other(1)] }))).toBe('Shared parts (1)');
    });

    test('an unknown direction is said as it is', () => {
        expect(sharedRelationText({ relation: 'contains' })).toContain('in this one');
        expect(sharedRelationText({ relation: 'contained' })).toContain('in that one');
        expect(sharedRelationText({ relation: 'partial' })).toContain('in common');
    });

    test('nothing to show, and why', () => {
        expect(tracklistEmptyText('none')).toBe('Not analyzed yet');
        expect(tracklistEmptyText('done')).toContain('No part');
        expect(tracklistEmptyText('off')).toContain('not available');
    });

    test('markers created', () => {
        expect(markersResultText({ created: 1, existing: 0, refused: 0 })).toBe('1 marker created');
        expect(markersResultText({ created: 3, existing: 2, refused: 1 })).toBe(
            '3 markers created, 2 already there, 1 over the limit of markers per scene',
        );
    });
});

test('links open whole, positive seconds', () => {
    expect(sceneAtLink(4, 61.9)).toEqual({ path: '/watch/4', query: { t: '61' } });
    expect(sceneAtLink(4, -1).query.t).toBe('0');
    expect(sceneAtLink(4, NaN).query.t).toBe('0');
});

test('hiding an entry hides its copies too, not the other candidates', () => {
    const e = entry(0, 60, 1);
    e.copies = [{ ...entry(0, 60, 2) }];
    e.alternatives = [{ ...entry(0, 60, 3) }];
    expect(entrySegmentIds(e)).toEqual([1, 2]);
});

describe('library run', () => {
    const run: AnalysisRun = {
        status: 'running',
        scope: 'missing',
        total: 1000,
        processed: 250,
        active_ms: 50000,
        message: '',
        started_at: '',
        updated_at: '',
        finished_at: null,
    };

    test('progress and time left', () => {
        expect(runProgress(run)).toBe(25);
        expect(runProgress({ processed: 0, total: 0 })).toBe(100);
        expect(runSecondsLeft(run)).toBe(150);
        expect(runSecondsLeft({ ...run, processed: 0 })).toBeNull();
        expect(durationText(20)).toBe('less than a minute');
        expect(durationText(150)).toBe('3 min');
        expect(durationText(5400)).toBe('1 h 30');
    });

    test('missing videos', () => {
        const counts = { total: 100, done: 30, pending: 2, failed: 1 };
        expect(missingScenes({ available: true, counts, run: null })).toBe(70);
    });

    test('a library nobody analyzed is told', () => {
        const counts = { total: 95000, done: 1, pending: 0, failed: 0 };
        expect(libraryNotAnalyzed({ available: true, counts, run: null })).toBe(true);
        expect(libraryNotAnalyzed({ available: true, counts, run })).toBe(false);
        const mostly = { ...counts, done: 90000 };
        expect(libraryNotAnalyzed({ available: true, counts: mostly, run: null })).toBe(false);
        const empty = { total: 0, done: 0, pending: 0, failed: 0 };
        expect(libraryNotAnalyzed({ available: true, counts: empty, run: null })).toBe(false);
        expect(durationText(expectedRunSeconds(95000))).toBe('1 h 30');
    });
});

describe('settings fields', () => {
    test('typed values are checked and scaled', () => {
        const percent = { min: 50, max: 100, scale: 100 };
        expect(shownAnalysisValue(percent, 0.85)).toBe(85);
        expect(parseAnalysisField(percent, '85')).toBe(0.85);
        for (const bad of ['', ' ', 'abc', '49', '101'])
            expect(parseAnalysisField(percent, bad)).toBeNull();
        expect(parseAnalysisField({ min: 0 }, 0)).toBe(0);
    });

    test('every number has limits', () => {
        for (const field of TRACKLIST_FIELDS.flatMap((g) => g.fields)) {
            if (field.type !== 'number') continue;
            expect(field.min).toBeLessThan(field.max!);
        }
    });
});
