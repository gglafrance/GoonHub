import { describe, expect, test } from 'bun:test';
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import type { DuelSide, RankedItem, RankedType } from '../app/types/duels';
import {
    POOL_SOURCES,
    RANKED_TYPES,
    pairMedia,
    poolComplete,
    rankedCount,
    rankedItemClip,
    rankedItemImage,
    rankedItemLink,
} from '../app/utils/rankedItems';

const item = (fields: Partial<RankedItem>): RankedItem => ({
    type: 'scene',
    id: 7,
    uuid: 'u7',
    name: 'Item',
    scene_id: 7,
    has_thumbnail: true,
    has_preview: true,
    version: 1700,
    ...fields,
});

describe('ranked items', () => {
    test('counts agree with the number', () => {
        expect(rankedCount(1, 'scene')).toBe('1 video');
        expect(rankedCount(0, 'marker')).toBe('0 markers');
        expect(rankedCount(2, 'studio')).toBe('2 studios');
    });

    test('lead to their page, a marker to its range', () => {
        expect(rankedItemLink(item({}))).toBe('/watch/7');
        expect(rankedItemLink(item({ type: 'actor' }))).toBe('/actors/u7');
        expect(rankedItemLink(item({ type: 'studio' }))).toBe('/studios/u7');
        const marker = item({ type: 'marker', id: 3, scene_id: 9, start: 0, end: 12 });
        expect(rankedItemLink(marker)).toBe('/watch/9?t=0&end=12');
        expect(rankedItemLink({ ...marker, end: undefined })).toBe('/watch/9?t=0');
    });

    test('have a picture and a clip only when the files exist', () => {
        expect(rankedItemImage(item({}), 'lg')).toBe('/thumbnails/7?size=lg&v=1700');
        expect(rankedItemImage(item({ has_thumbnail: false }))).toBeNull();
        expect(rankedItemImage(item({ type: 'actor', image_url: '/a.jpg' }))).toBe('/a.jpg');
        expect(rankedItemImage(item({ type: 'actor', image_url: '' }))).toBeNull();
        expect(rankedItemClip(item({}))).toBe('/scene-previews/7?v=1700');
        expect(rankedItemClip(item({ has_preview: false }))).toBeNull();
        expect(rankedItemClip(item({ type: 'marker', id: 3 }))).toBe(
            '/marker-thumbnails/3/animated?v=1700',
        );
        // An actor is shown by one of their videos
        expect(rankedItemClip(item({ type: 'actor', scene_id: 12 }))).toBe('/scene-previews/12');
    });

    test('a pair lists what to preload', () => {
        const left = { ...item({}), duels: 0, reliable: false } as DuelSide;
        const right = { ...left, id: 8, has_preview: false } as DuelSide;
        expect(pairMedia({ left, right })).toEqual({
            images: ['/thumbnails/7?size=lg&v=1700', '/thumbnails/8?size=lg&v=1700'],
            clips: ['/scene-previews/7?v=1700'],
        });
    });
});

// Only in a full checkout (the web folder can be tested alone)
const GO_POOLS = join(import.meta.dir, '../../internal/data/duel_pool_repository.go');

describe('pools', () => {
    test('are complete once their entity is chosen', () => {
        expect(poolComplete('scene', null)).toBe(false);
        expect(poolComplete('scene', { source: 'watched' })).toBe(true);
        expect(poolComplete('scene', { source: 'actor' })).toBe(false);
        expect(poolComplete('scene', { source: 'actor', id: 4 })).toBe(true);
        expect(poolComplete('scene', { source: 'playlist', id: 4 })).toBe(false);
        expect(poolComplete('scene', { source: 'playlist', uuid: 'p' })).toBe(true);
        // Not a source of this type
        expect(poolComplete('studio', { source: 'saved_search', uuid: 's' })).toBe(false);
    });

    test.skipIf(!existsSync(GO_POOLS))('offer exactly the sources the server knows', () => {
        const go = readFileSync(GO_POOLS, 'utf8');
        const names = new Map(
            [...go.matchAll(/^\s*Pool(\w+)\s*= "(\w+)"$/gm)].map((m) => [m[1]!, m[2]!]),
        );
        const table = go.slice(go.indexOf('var poolSources'), go.indexOf('// ValidPoolSource'));
        for (const { value } of RANKED_TYPES) {
            const key = `Ranked${value[0]!.toUpperCase()}${value.slice(1)}: {`;
            const block = table.slice(table.indexOf(key)).split('\n\t},')[0]!;
            const server = [...block.matchAll(/^\t\tPool(\w+):/gm)].map((m) => names.get(m[1]!)!);
            expect(server.length).toBeGreaterThan(0);
            expect(POOL_SOURCES[value as RankedType].map((s) => s.value).sort()).toEqual(
                server.sort() as never[],
            );
        }
    });
});
