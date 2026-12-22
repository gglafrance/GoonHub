// Floating mini-player (docs/MINI_PLAYER.md): a video playing on the watch page goes on in a
// corner when another page opens. Pure helpers of the rules and of the layout; the playback
// session is in composables/useMiniPlayerSession.ts, its state in stores/miniPlayer.ts and the UI
// in components/mini-player/. Tests in web/tests/miniPlayer.test.ts.
import type { LocationQuery, RouteLocationRaw } from 'vue-router';

export type MiniPlayerCorner = 'top-left' | 'top-right' | 'bottom-left' | 'bottom-right';

export const MINI_PLAYER_CORNERS: readonly MiniPlayerCorner[] = [
    'top-left',
    'top-right',
    'bottom-left',
    'bottom-right',
];

export const DEFAULT_MINI_PLAYER_CORNER: MiniPlayerCorner = 'bottom-right';

/** localStorage key of the corner the mini-player was last dropped in (per browser). */
export const MINI_PLAYER_CORNER_KEY = 'goonhub:mini-player-corner';

/** A minimize request (button of the watch page) applies to a page left within this delay. */
export const MINI_PLAYER_MINIMIZE_WINDOW_MS = 5000;

/** The position of a video playing in the mini-player is saved this often. */
export const MINI_PLAYER_SAVE_INTERVAL_MS = 10_000;

/** What comes next in the queue (playlist, Watch later) the scene was played from. */
export interface MiniPlayerQueue {
    /** Name of the queue (playlist name, "Watch later") */
    name: string;
    /** The next item, opened on the watch page; null at the end of the queue */
    next: { title: string; to: RouteLocationRaw } | null;
    /** End of the marker range played (marker playlists), null for a whole scene */
    rangeEnd: number | null;
}

/** The stored corner, or the default one for a missing or unknown value. */
export function normalizeMiniPlayerCorner(value: unknown): MiniPlayerCorner {
    return MINI_PLAYER_CORNERS.includes(value as MiniPlayerCorner)
        ? (value as MiniPlayerCorner)
        : DEFAULT_MINI_PLAYER_CORNER;
}

// Pages that play their own video (the watch page, Goon2gether lobbies, the mosaics (hub, draft
// /mosaic/new and saved /mosaic/<uuid>, all under /mosaic), the TV (/tv), the PMVs, the duels
// (/duels/<uuid>), a tier list (/tier-lists/<uuid>, its viewer), a shared link) or where nobody
// is signed in: the mini-player does not open there, and is hidden and paused while one of them
// is open.
const BLOCKED_PREFIXES = [
    '/watch/',
    '/together/',
    '/match/',
    '/mosaic',
    '/pmv',
    '/duels/',
    '/tier-lists/',
    '/tv',
    '/share/',
    '/login',
    '/invite/',
];

/** Whether the mini-player must stay away from this page (path without query). */
export function isMiniPlayerBlockedPath(path: string): boolean {
    return BLOCKED_PREFIXES.some((prefix) => {
        if (prefix.endsWith('/')) return path.startsWith(prefix);
        return path === prefix || path.startsWith(`${prefix}/`);
    });
}

export interface MiniPlayerOpenCheck {
    /** Account setting mini_player */
    enabled: boolean;
    authenticated: boolean;
    /** The video plays (not paused, not ended) */
    playing: boolean;
    /** The user asked for the mini-player (minimize button): opens even when paused */
    forced: boolean;
    /** Path of the page being opened */
    destination: string;
}

/** Whether the watch page player being left goes on in the mini-player. */
export function canOpenMiniPlayer(check: MiniPlayerOpenCheck): boolean {
    if (!check.enabled || !check.authenticated) return false;
    if (isMiniPlayerBlockedPath(check.destination)) return false;
    return check.playing || check.forced;
}

/**
 * Query of the watch page reopened from the mini-player: the page it was played on, at the
 * current time (`t`, whole seconds; the player itself resumes at the exact time) without the
 * marker range loop (`end`).
 */
export function miniPlayerReturnQuery(query: LocationQuery, time: number): LocationQuery {
    const next: LocationQuery = { ...query, t: String(Math.max(0, Math.floor(time))) };
    delete next.end;
    return next;
}

/**
 * Aspect ratio of the mini-player video area: the scene's, kept between square (portrait
 * videos are letterboxed) and 21:9, 16:9 when unknown.
 */
export function miniPlayerAspect(width?: number | null, height?: number | null): number {
    if (!width || !height || width <= 0 || height <= 0) return 16 / 9;
    return Math.min(21 / 9, Math.max(1, width / height));
}

export interface Rect {
    left: number;
    top: number;
    width: number;
    height: number;
}

export type MiniPlayerDragOutcome =
    | { action: 'close' }
    | { action: 'snap'; corner: MiniPlayerCorner };

/**
 * Where a dragged mini-player goes when released: thrown off the screen sideways (more than
 * half of it out of the viewport), it closes; otherwise it snaps to the corner of the quarter
 * its centre is in.
 */
export function miniPlayerDragOutcome(
    rect: Rect,
    viewport: { width: number; height: number },
): MiniPlayerDragOutcome {
    const centerX = rect.left + rect.width / 2;
    const centerY = rect.top + rect.height / 2;
    if (centerX < 0 || centerX > viewport.width) return { action: 'close' };
    const vertical = centerY < viewport.height / 2 ? 'top' : 'bottom';
    const horizontal = centerX < viewport.width / 2 ? 'left' : 'right';
    return { action: 'snap', corner: `${vertical}-${horizontal}` };
}

/** Pointer moves shorter than this (px) are a tap, not a drag. */
export const MINI_PLAYER_DRAG_THRESHOLD = 6;

interface KeyLike {
    key: string;
    ctrlKey: boolean;
    metaKey: boolean;
    altKey: boolean;
}

/** Space or K without a modifier: toggles the mini-player playback. */
export function isMiniPlayerToggleKey(e: KeyLike): boolean {
    if (e.ctrlKey || e.metaKey || e.altKey) return false;
    return e.key === ' ' || e.key === 'k' || e.key === 'K';
}

interface TargetLike {
    tagName?: string;
    isContentEditable?: boolean;
    getAttribute?: (name: string) => string | null;
}

const INTERACTIVE_TAGS = new Set(['INPUT', 'TEXTAREA', 'SELECT', 'BUTTON', 'A', 'SUMMARY']);
const INTERACTIVE_ROLES = new Set([
    'button',
    'link',
    'textbox',
    'slider',
    'checkbox',
    'switch',
    'menuitem',
    'option',
    'tab',
    'combobox',
    'searchbox',
]);

/**
 * Whether a key press on this target belongs to it (typing, a focused button or link that
 * Space activates): the mini-player shortcut leaves it alone.
 */
export function isInteractiveKeyTarget(target: unknown): boolean {
    if (!target || typeof target !== 'object') return false;
    const t = target as TargetLike;
    if (t.isContentEditable) return true;
    if (t.tagName && INTERACTIVE_TAGS.has(t.tagName.toUpperCase())) return true;
    const role = t.getAttribute?.('role');
    return !!role && INTERACTIVE_ROLES.has(role);
}
