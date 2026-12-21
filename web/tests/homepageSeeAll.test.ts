import { describe, expect, test } from 'bun:test';
import { homepageSeeAll } from '../app/utils/homepageSeeAll';
import { SECTION_TYPE_META } from '../app/types/homepage';
import type { HomepageSection, HomepageSectionData, SectionType } from '../app/types/homepage';

const section = (
    type: SectionType,
    config: Record<string, unknown> = {},
    sort = '',
): HomepageSection => ({
    id: 's1',
    type,
    title: '',
    enabled: true,
    limit: 12,
    order: 0,
    sort,
    config,
});

const withSeed = (seed: number) => ({ seed }) as HomepageSectionData;

describe('homepageSeeAll: scene list sections', () => {
    test('latest keeps its sort, a random sort carries the seed', () => {
        expect(homepageSeeAll(section('latest', {}, 'created_at_desc'))).toEqual({
            path: '/search',
            query: { sort: 'created_at_desc' },
        });
        expect(homepageSeeAll(section('latest', {}, 'random'), withSeed(42))).toEqual({
            path: '/search',
            query: { sort: 'random', seed: '42' },
        });
        // One sort only (the old link repeated sort=)
        expect(homepageSeeAll(section('latest', {}, 'title_asc'))).toEqual({
            path: '/search',
            query: { sort: 'title_asc' },
        });
    });

    test('actor, studio and tag search by name', () => {
        expect(homepageSeeAll(section('actor', { actor_name: 'Jane Doe' }))).toEqual({
            path: '/search',
            query: { actors: 'Jane Doe' },
        });
        expect(homepageSeeAll(section('studio', { studio_name: 'S&Co' }, 'duration_desc'))).toEqual(
            { path: '/search', query: { studio: 'S&Co', sort: 'duration_desc' } },
        );
        expect(homepageSeeAll(section('tag', { tag_name: 'pov' }))).toEqual({
            path: '/search',
            query: { tags: 'pov' },
        });
        expect(homepageSeeAll(section('tag'))).toEqual({ path: '/search' });
    });

    test('saved search opens the saved search with the seed', () => {
        expect(
            homepageSeeAll(section('saved_search', { saved_search_uuid: 'u-1' }), withSeed(7)),
        ).toEqual({ path: '/search', query: { saved: 'u-1', seed: '7' } });
        expect(homepageSeeAll(section('saved_search'))).toEqual({ path: '/search' });
    });

    test('liked, most viewed, continue watching, playlists', () => {
        expect(homepageSeeAll(section('liked'))).toEqual({
            path: '/search',
            query: { liked: 'true' },
        });
        expect(homepageSeeAll(section('most_viewed', {}, 'view_count_asc'))).toEqual({
            path: '/search',
            query: { sort: 'view_count_asc' },
        });
        expect(homepageSeeAll(section('continue_watching'))).toEqual({
            path: '/history',
            query: { filter: 'in_progress' },
        });
        expect(homepageSeeAll(section('playlist'))).toEqual({ path: '/playlists' });
    });
});

describe('homepageSeeAll: scene widgets', () => {
    test('discover: never watched, random, with its filters', () => {
        expect(homepageSeeAll(section('discover'))).toEqual({
            path: '/search',
            query: { watched: 'false', sort: 'random' },
        });
        expect(
            homepageSeeAll(
                section('discover', { min_duration: 600, max_duration: 1800, tags: ['pov'] }),
            ),
        ).toEqual({
            path: '/search',
            query: {
                tags: 'pov',
                min_duration: '600',
                max_duration: '1800',
                watched: 'false',
                sort: 'random',
            },
        });
    });

    test('filters the search does not have: no link', () => {
        // Several tags: the widget keeps any of them, the search all of them
        expect(homepageSeeAll(section('discover', { tags: ['a', 'b'] }))).toBeNull();
        expect(homepageSeeAll(section('discover', { storage_path_id: 3 }))).toBeNull();
        expect(homepageSeeAll(section('roulette', { folder: 'clips' }))).toBeNull();
    });

    test('path filters ignored for a user without files:view_paths', () => {
        expect(
            homepageSeeAll(section('discover', { storage_path_id: 3 }), undefined, {
                ignorePaths: true,
            }),
        ).toEqual({ path: '/search', query: { watched: 'false', sort: 'random' } });
    });

    test('roulette: unwatched only by default', () => {
        expect(homepageSeeAll(section('roulette'))).toEqual({
            path: '/search',
            query: { watched: 'false', sort: 'random' },
        });
        expect(homepageSeeAll(section('roulette', { unwatched_only: false }))).toEqual({
            path: '/search',
            query: { sort: 'random' },
        });
    });

    test('shorts: maximum duration (default 60 s, bounded)', () => {
        expect(homepageSeeAll(section('shorts'))).toEqual({
            path: '/search',
            query: { max_duration: '60', sort: 'random' },
        });
        expect(
            homepageSeeAll(section('shorts', { max_duration: 1, unwatched_only: true })),
        ).toEqual({
            path: '/search',
            query: { max_duration: '5', watched: 'false', sort: 'random' },
        });
    });

    test('showcase_4k: 4K resolution, its order, no link below 4K', () => {
        expect(homepageSeeAll(section('showcase_4k'))).toEqual({
            path: '/search',
            query: { resolution: '4k', sort: 'random' },
        });
        expect(
            homepageSeeAll(section('showcase_4k', { order: 'newest', unwatched_only: true })),
        ).toEqual({
            path: '/search',
            query: { resolution: '4k', watched: 'false', sort: 'created_at_desc' },
        });
        expect(homepageSeeAll(section('showcase_4k', { min_height: 1080 }))).toBeNull();
    });

    test('long_form: long unwatched scenes, or the in progress history', () => {
        expect(homepageSeeAll(section('long_form'))).toEqual({
            path: '/search',
            query: { min_duration: '1200', watched: 'false', sort: 'random' },
        });
        expect(homepageSeeAll(section('long_form', { include_unwatched: false }))).toEqual({
            path: '/history',
            query: { filter: 'in_progress' },
        });
    });

    test('hero and preview wall follow their source', () => {
        expect(homepageSeeAll(section('hero'))).toEqual({
            path: '/search',
            query: { liked: 'true', sort: 'random' },
        });
        expect(homepageSeeAll(section('hero', { source: 'top_jizz' }))).toEqual({
            path: '/search',
            query: { min_jizz_count: '1', sort: 'jizz_count_desc' },
        });
        expect(homepageSeeAll(section('preview_wall'))).toEqual({
            path: '/search',
            query: { sort: 'random' },
        });
        expect(homepageSeeAll(section('preview_wall', { source: 'latest' }))).toEqual({
            path: '/search',
            query: { sort: 'created_at_desc' },
        });
        expect(homepageSeeAll(section('preview_wall', { source: 'unwatched' }))).toEqual({
            path: '/search',
            query: { watched: 'false', sort: 'random' },
        });
    });

    test('quick rate, watch later, folder', () => {
        expect(homepageSeeAll(section('quick_rate'))).toEqual({
            path: '/search',
            query: { watched: 'true', rated: 'false' },
        });
        expect(homepageSeeAll(section('watch_later'))).toEqual({
            path: '/watch-later',
            permission: 'watch_later:use',
        });
        expect(homepageSeeAll(section('friends_activity'))).toEqual({
            path: '/feed',
            permission: 'feed:view',
        });
        expect(homepageSeeAll(section('on_tv_now'))).toEqual({
            path: '/tv',
            permission: 'tv:watch',
        });
        expect(homepageSeeAll(section('folder_latest', { storage_path_id: 2 }))).toEqual({
            path: '/explorer/2',
            permission: 'explorer:access',
        });
        expect(homepageSeeAll(section('folder_latest', { folder: '/media/a' }))).toBeNull();
        expect(
            homepageSeeAll(section('folder_latest', { storage_path_id: 2 }), undefined, {
                ignorePaths: true,
            }),
        ).toBeNull();
    });
});

describe('homepageSeeAll: marker widgets', () => {
    test('one label opens its page', () => {
        expect(homepageSeeAll(section('moments', { labels: ['A b'], ranges_only: true }))).toEqual({
            path: '/markers/A%20b',
            query: { ranges: '1' },
        });
    });

    test('several or no labels open the All view with the order', () => {
        expect(homepageSeeAll(section('marker_compilation', { labels: ['a', 'b'] }))).toEqual({
            path: '/markers',
            query: { view: 'all', sort: 'random', labels: 'a,b' },
        });
        expect(homepageSeeAll(section('moments', { order: 'recent' }))).toEqual({
            path: '/markers',
            query: { view: 'all', sort: 'recent' },
        });
        expect(homepageSeeAll(section('recent_markers'))).toEqual({
            path: '/markers',
            query: { view: 'all', sort: 'recent' },
        });
    });

    test('browse tags: the labels page, none for scene tags', () => {
        expect(homepageSeeAll(section('browse_tags'))).toEqual({
            path: '/markers',
            query: { view: 'grouped' },
        });
        expect(homepageSeeAll(section('browse_tags', { source: 'tags' }))).toBeNull();
    });
});

describe('homepageSeeAll: every section type', () => {
    // Sections no page can list: no "See all"
    const noLink: SectionType[] = [
        'because_you_watched',
        'rediscover',
        'on_this_day',
        'top_period',
        'stats',
        'activity_calendar',
        'watch_times',
        'records',
        'jizz_insights',
        'trends',
        'performer_spotlight',
        'curation_todo',
        'processing_status',
        'text_block',
        'saved_search_tiles',
    ];

    // Required config (the server refuses the section without it)
    const required: Partial<Record<SectionType, Record<string, unknown>>> = {
        folder_latest: { storage_path_id: 1 },
    };

    test('each type has a link with its default config, or is listed without one', () => {
        for (const type of Object.keys(SECTION_TYPE_META) as SectionType[]) {
            const link = homepageSeeAll(section(type, required[type] ?? {}));
            if (noLink.includes(type)) expect(link).toBeNull();
            else expect(link).not.toBeNull();
        }
    });
});
