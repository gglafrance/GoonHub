import { describe, expect, test } from 'bun:test';
import {
    activeTracklistRow,
    entrySegmentIds,
    markersResultText,
    sceneAtLink,
    sharedRelationText,
    tracklistCount,
    tracklistCoverage,
    tracklistEmptyText,
    tracklistRows,
    tracklistTabLabel,
} from '../app/utils/tracklist';
import {
    durationText,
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
