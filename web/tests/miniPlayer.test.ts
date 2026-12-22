import { describe, expect, test } from 'bun:test';
import {
    DEFAULT_MINI_PLAYER_CORNER,
    canOpenMiniPlayer,
    isInteractiveKeyTarget,
    isMiniPlayerBlockedPath,
    isMiniPlayerToggleKey,
    miniPlayerAspect,
    miniPlayerDragOutcome,
    miniPlayerReturnQuery,
    normalizeMiniPlayerCorner,
} from '../app/utils/miniPlayer';

describe('isMiniPlayerBlockedPath', () => {
    test.each([
        ['/watch/12', true],
        ['/together/abc', true],
        ['/together/join/xyz', true],
        ['/match/6f1d8a4e-1111-4c2b-9d3e-000000000149', true],
        ['/match', false],
        ['/mosaic', true],
        ['/mosaic/3', true],
        ['/mosaic/new', true],
        ['/mosaic/6f1d8a4e-1111-4c2b-9d3e-000000000136', true],
        ['/duels/6f1d8a4e-1111-4c2b-9d3e-000000000150', true],
        ['/duels', false],
        ['/tier-lists/6f1d8a4e-1111-4c2b-9d3e-000000000150', true],
        ['/tier-lists', false],
        ['/tv', true],
        ['/share/token', true],
        ['/login', true],
        ['/invite/code', true],
        ['/', false],
        ['/search', false],
        ['/together', false],
        ['/actors/5', false],
        ['/watch-later', false],
        ['/mosaics', false],
        ['/pmv', true],
        ['/pmv/edit/6f1d8a4e-1111-4c2b-9d3e-000000000151', true],
        ['/playlists/uuid', false],
    ])('%s -> %p', (path, blocked) => {
        expect(isMiniPlayerBlockedPath(path)).toBe(blocked);
    });
});

describe('canOpenMiniPlayer', () => {
    const base = {
        enabled: true,
        authenticated: true,
        playing: true,
        forced: false,
        destination: '/search',
    };

    test('a playing video going to a list page opens it', () => {
        expect(canOpenMiniPlayer(base)).toBe(true);
    });

    test('the account setting off never opens it, even forced', () => {
        expect(canOpenMiniPlayer({ ...base, enabled: false })).toBe(false);
        expect(canOpenMiniPlayer({ ...base, enabled: false, forced: true })).toBe(false);
    });

    test('signed out never opens it', () => {
        expect(canOpenMiniPlayer({ ...base, authenticated: false })).toBe(false);
    });

    test('a paused video only opens it when asked (minimize button)', () => {
        expect(canOpenMiniPlayer({ ...base, playing: false })).toBe(false);
        expect(canOpenMiniPlayer({ ...base, playing: false, forced: true })).toBe(true);
    });

    test('pages that play their own video never get it', () => {
        for (const destination of ['/watch/2', '/together/x', '/mosaic', '/login']) {
            expect(canOpenMiniPlayer({ ...base, destination })).toBe(false);
            expect(canOpenMiniPlayer({ ...base, destination, forced: true })).toBe(false);
        }
    });
});

describe('normalizeMiniPlayerCorner', () => {
    test('keeps a known corner', () => {
        expect(normalizeMiniPlayerCorner('top-left')).toBe('top-left');
        expect(normalizeMiniPlayerCorner('bottom-left')).toBe('bottom-left');
    });

    test('falls back to the default corner', () => {
        expect(normalizeMiniPlayerCorner(null)).toBe(DEFAULT_MINI_PLAYER_CORNER);
        expect(normalizeMiniPlayerCorner('middle')).toBe(DEFAULT_MINI_PLAYER_CORNER);
        expect(DEFAULT_MINI_PLAYER_CORNER).toBe('bottom-right');
    });
});

describe('miniPlayerReturnQuery', () => {
    test('adds the current time in whole seconds and drops the marker loop end', () => {
        expect(
            miniPlayerReturnQuery({ playlist: 'u', pos: '2', t: '30', end: '45' }, 125.8),
        ).toEqual({ playlist: 'u', pos: '2', t: '125' });
    });

    test('never a negative time', () => {
        expect(miniPlayerReturnQuery({}, -3)).toEqual({ t: '0' });
    });

    test('does not change the query given', () => {
        const query = { end: '4' };
        miniPlayerReturnQuery(query, 1);
        expect(query).toEqual({ end: '4' });
    });
});

describe('miniPlayerAspect', () => {
    test('the scene ratio for landscape videos', () => {
        expect(miniPlayerAspect(1920, 1080)).toBeCloseTo(16 / 9);
    });

    test('portrait videos are letterboxed in a square', () => {
        expect(miniPlayerAspect(1080, 1920)).toBe(1);
    });

    test('very wide videos are capped at 21:9', () => {
        expect(miniPlayerAspect(4000, 1000)).toBeCloseTo(21 / 9);
    });

    test('16:9 when unknown', () => {
        expect(miniPlayerAspect(0, 0)).toBeCloseTo(16 / 9);
        expect(miniPlayerAspect(undefined, null)).toBeCloseTo(16 / 9);
    });
});

describe('miniPlayerDragOutcome', () => {
    const viewport = { width: 1000, height: 800 };
    const size = { width: 300, height: 200 };

    test.each([
        [{ left: 10, top: 10 }, 'top-left'],
        [{ left: 690, top: 10 }, 'top-right'],
        [{ left: 10, top: 590 }, 'bottom-left'],
        [{ left: 690, top: 590 }, 'bottom-right'],
        // the centre decides: just past the middle line
        [{ left: 360, top: 310 }, 'bottom-right'],
        [{ left: 340, top: 290 }, 'top-left'],
    ])('dropped at %o snaps to %s', (pos, corner) => {
        expect(miniPlayerDragOutcome({ ...pos, ...size }, viewport)).toEqual({
            action: 'snap',
            corner: corner as 'top-left',
        });
    });

    test('thrown more than halfway off the screen sideways closes it', () => {
        expect(miniPlayerDragOutcome({ left: -160, top: 500, ...size }, viewport)).toEqual({
            action: 'close',
        });
        expect(miniPlayerDragOutcome({ left: 860, top: 500, ...size }, viewport)).toEqual({
            action: 'close',
        });
    });

    test('partly off the screen still snaps', () => {
        expect(miniPlayerDragOutcome({ left: -100, top: 500, ...size }, viewport)).toEqual({
            action: 'snap',
            corner: 'bottom-left',
        });
    });
});

describe('isMiniPlayerToggleKey', () => {
    const key = (
        k: string,
        mods: Partial<Record<'ctrlKey' | 'metaKey' | 'altKey', boolean>> = {},
    ) => ({
        key: k,
        ctrlKey: false,
        metaKey: false,
        altKey: false,
        ...mods,
    });

    test('space and k', () => {
        expect(isMiniPlayerToggleKey(key(' '))).toBe(true);
        expect(isMiniPlayerToggleKey(key('k'))).toBe(true);
        expect(isMiniPlayerToggleKey(key('K'))).toBe(true);
    });

    test('other keys and shortcuts with a modifier (command palette) are left alone', () => {
        expect(isMiniPlayerToggleKey(key('j'))).toBe(false);
        expect(isMiniPlayerToggleKey(key('k', { ctrlKey: true }))).toBe(false);
        expect(isMiniPlayerToggleKey(key('k', { metaKey: true }))).toBe(false);
        expect(isMiniPlayerToggleKey(key(' ', { altKey: true }))).toBe(false);
    });
});

describe('isInteractiveKeyTarget', () => {
    const el = (tagName: string, extra: { role?: string; editable?: boolean } = {}) => ({
        tagName,
        isContentEditable: !!extra.editable,
        getAttribute: (name: string) => (name === 'role' ? (extra.role ?? null) : null),
    });

    test('typing and focused controls keep their keys', () => {
        for (const tag of ['INPUT', 'TEXTAREA', 'SELECT', 'BUTTON', 'A']) {
            expect(isInteractiveKeyTarget(el(tag))).toBe(true);
        }
        expect(isInteractiveKeyTarget(el('DIV', { editable: true }))).toBe(true);
        expect(isInteractiveKeyTarget(el('DIV', { role: 'slider' }))).toBe(true);
        expect(isInteractiveKeyTarget(el('SPAN', { role: 'button' }))).toBe(true);
    });

    test('the page body and plain elements do not', () => {
        expect(isInteractiveKeyTarget(el('BODY'))).toBe(false);
        expect(isInteractiveKeyTarget(el('DIV', { role: 'region' }))).toBe(false);
        expect(isInteractiveKeyTarget(null)).toBe(false);
    });
});
