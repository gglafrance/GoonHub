import { describe, expect, test } from 'bun:test';
import {
    addKeepResult,
    appendUnseen,
    describeKeepResult,
    dirName,
    fastSortOptions,
    keyToOption,
    suggestedOption,
} from '../app/utils/copyFastSort';
import type { SceneCopyItem, SceneWithCopies } from '../app/types/duplicates';

const copy = (id: number, path: string, sp: number | null = 1): SceneCopyItem => ({
    id,
    scene_id: 1,
    stored_path: path,
    storage_path_id: sp,
    size: 100,
    oshash: '0000000000000001',
    created_at: '2026-11-01T00:00:00Z',
    last_seen_at: '2026-11-01T00:00:00Z',
    not_seen_in_last_scan: false,
});

const scene = (id: number, over: Partial<SceneWithCopies> = {}): SceneWithCopies => ({
    scene_id: id,
    title: `Scene ${id}`,
    stored_path: '/media/a/main.mp4',
    size: 100,
    storage_path_id: 1,
    thumbnail_path: '',
    is_trashed: false,
    is_missing: false,
    copy_count: 2,
    copies_size: 200,
    latest_copy_at: '2026-11-01T00:00:00Z',
    copies: [copy(11, '/media/c/z.mp4', 3), copy(10, '/media/b/y.mp4', 2)],
    ...over,
});

describe('fastSortOptions', () => {
    test('main file first, then the copies by path', () => {
        const opts = fastSortOptions(scene(1));
        expect(opts.map((o) => o.copyId)).toEqual([null, 10, 11]);
        expect(opts[0]!.isMain).toBe(true);
        expect(opts.every((o) => o.disabledReason === null)).toBe(true);
    });
    test('a missing main file cannot be kept', () => {
        const opts = fastSortOptions(scene(1, { is_missing: true }));
        expect(opts[0]!.disabledReason).not.toBeNull();
        expect(opts[1]!.disabledReason).toBeNull();
    });
});

describe('suggestedOption', () => {
    test('prefers the first keepable file on the storage path, else the main file', () => {
        const opts = fastSortOptions(scene(1));
        expect(suggestedOption(opts, null)).toBe(0);
        expect(suggestedOption(opts, 3)).toBe(2);
        expect(suggestedOption(opts, 9)).toBe(0);
    });
    test('skips files that cannot be kept', () => {
        const opts = fastSortOptions(scene(1, { is_missing: true }));
        expect(suggestedOption(opts, 1)).toBe(1);
        expect(suggestedOption(opts, null)).toBe(1);
        expect(suggestedOption([], null)).toBe(-1);
    });
});

describe('appendUnseen', () => {
    test('adds unseen scenes with copies, in order, and marks them seen', () => {
        const seen = new Set([2]);
        const q = appendUnseen(
            [scene(1)],
            [scene(2), scene(3), scene(4, { copies: [] }), scene(3)],
            seen,
        );
        expect(q.map((s) => s.scene_id)).toEqual([1, 3]);
        expect([...seen].sort()).toEqual([2, 3]);
    });
});

describe('keyToOption', () => {
    test('maps 1-9 to the options that exist', () => {
        expect(keyToOption('1', 3)).toBe(0);
        expect(keyToOption('3', 3)).toBe(2);
        expect(keyToOption('4', 3)).toBeNull();
        expect(keyToOption('0', 3)).toBeNull();
        expect(keyToOption('a', 3)).toBeNull();
        expect(keyToOption('10', 12)).toBeNull();
    });
});

describe('dirName', () => {
    test('returns the folder of a path', () => {
        expect(dirName('/media/a/b.mp4')).toBe('/media/a');
        expect(dirName('C:\\videos\\b.mp4')).toBe('C:\\videos');
        expect(dirName('b.mp4')).toBe('');
    });
});

describe('describeKeepResult and addKeepResult', () => {
    const fmt = (b: number) => `${b}B`;
    test('delete with a refusal', () => {
        const res = {
            scene_id: 1,
            kept_path: '/m/y.mp4',
            made_main: true,
            done: [1, 2],
            failed: [{ copy_id: 3, error: 'read-only' }],
            freed_bytes: 200,
        };
        expect(describeKeepResult(res, 'delete', fmt)).toBe(
            '2 files deleted, 200B freed, kept file is now the main file; 1 kept (read-only)',
        );
        expect(addKeepResult({ scenes: 1, files: 1, freed: 50, refused: 0 }, res)).toEqual({
            scenes: 2,
            files: 3,
            freed: 250,
            refused: 1,
        });
    });
    test('forget', () => {
        const res = {
            scene_id: 1,
            kept_path: '/m/a.mp4',
            made_main: false,
            done: [1],
            failed: [],
            freed_bytes: 0,
        };
        expect(describeKeepResult(res, 'forget', fmt)).toBe('1 copy forgotten');
    });
});
