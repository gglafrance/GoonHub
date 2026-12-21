// Library map (docs/LIBRARY_MAP.md): the state of the page in its URL, how much of a zone is lit,
// what may be named, the comparison with a friend and the expeditions. Pure functions, tested in
// web/tests/libraryMap.test.ts; the layout of the zones is in utils/treemap.ts.
import type {
    LibraryMapCount,
    LibraryMapCrumb,
    LibraryMapGrouping,
    LibraryMapKnowledge,
    LibraryMapLevels,
    LibraryMapSceneFilter,
    LibraryMapZone,
} from '~/types/libraryMap';
import type { PermissionName } from '~/types/permissions';
import type { SceneListItem } from '~/types/scene';
import type { PlayQueueHeader, PlaylistQueueItem } from './playlistQueue';

/** SSE event telling the tabs of the user that they watched something (no data). */
export const LIBRARY_MAP_SSE_EVENT = 'library_map:changed';

export const LIBRARY_MAP_PATH = '/map';
export const EXPEDITION_PATH = '/map/expedition';
export const LIBRARY_MAP_ICON = 'heroicons:map';

/** Value of the watch page `queue` query while an expedition plays. */
export const EXPEDITION_QUEUE = 'expedition';

/** What stands for the name of something never watched. */
export const UNKNOWN_NAME = '???';

export interface MapGroupingDef {
    id: LibraryMapGrouping;
    label: string;
    /** One zone, and several, in a sentence */
    one: string;
    many: string;
    /** Reference kind of its zones ("tag:12") */
    kind: string;
    icon: string;
    /** What a zone of it opens into */
    opens: LibraryMapGrouping;
    /** Permissions it needs on top of library_map:use */
    permissions?: readonly PermissionName[];
}

export const MAP_GROUPINGS: readonly MapGroupingDef[] = [
    {
        id: 'tags',
        label: 'Tags',
        one: 'tag',
        many: 'tags',
        kind: 'tag',
        icon: 'heroicons:tag',
        opens: 'actors',
    },
    {
        id: 'actors',
        label: 'Actors',
        one: 'actor',
        many: 'actors',
        kind: 'actor',
        icon: 'heroicons:user-group',
        opens: 'tags',
    },
    {
        id: 'folders',
        label: 'Folders',
        one: 'folder',
        many: 'folders',
        kind: 'folder',
        icon: 'heroicons:folder',
        opens: 'folders',
        // folder names are paths
        permissions: ['files:view_paths', 'explorer:access'],
    },
    {
        id: 'studios',
        label: 'Studios',
        one: 'studio',
        many: 'studios',
        kind: 'studio',
        icon: 'heroicons:building-office-2',
        opens: 'actors',
    },
    {
        id: 'sites',
        label: 'Sites',
        one: 'site',
        many: 'sites',
        kind: 'site',
        icon: 'heroicons:globe-alt',
        opens: 'tags',
    },
    {
        id: 'years',
        label: 'Years',
        one: 'year',
        many: 'years',
        kind: 'year',
        icon: 'heroicons:calendar',
        opens: 'tags',
    },
    {
        id: 'lengths',
        label: 'Length',
        one: 'length',
        many: 'lengths',
        kind: 'length',
        icon: 'heroicons:clock',
        opens: 'tags',
    },
];

const GROUPING_BY_ID = new Map(MAP_GROUPINGS.map((g) => [g.id as string, g]));

export const mapGrouping = (id: LibraryMapGrouping): MapGroupingDef => GROUPING_BY_ID.get(id)!;

/** Grouping of the zone a reference names, or null for an unknown one. */
export function mapRefGrouping(ref: string): LibraryMapGrouping | null {
    const kind = ref.slice(0, ref.indexOf(':'));
    if (kind === 'files') return 'folders';
    return MAP_GROUPINGS.find((g) => g.kind === kind)?.id ?? null;
}

/** State of the map page, kept in its URL. */
export interface MapState {
    /** What the zones are, or the scenes of the place */
    by: LibraryMapGrouping | 'scenes';
    /** References of the zones the map is zoomed into, outermost first */
    path: string[];
    size: 'scenes' | 'duration';
    view: 'map' | 'list';
    /** Rank of the first zone shown (the others opened) */
    offset: number;
    /** Leaves the zone of the scenes without a value out of the map */
    hideNone: boolean;
    /** User the map is compared with (0: none) */
    friend: number;
    /** Scenes only: filter and page */
    show: LibraryMapSceneFilter;
    page: number;
}

export function defaultMapState(): MapState {
    return {
        by: 'tags',
        path: [],
        size: 'scenes',
        view: 'map',
        offset: 0,
        hideNone: false,
        friend: 0,
        show: '',
        page: 1,
    };
}

type RouteQuery = Record<string, unknown>;

const queryValues = (value: unknown): string[] =>
    (Array.isArray(value) ? value : [value]).filter(
        (v): v is string => typeof v === 'string' && !!v,
    );

const queryNumber = (value: unknown, min: number): number => {
    const n = Number(queryValues(value)[0]);
    return Number.isSafeInteger(n) && n >= min ? n : min;
};

/** Groupings the map can show in a place: not the ones it is already zoomed into. */
export function mapGroupingsIn(path: readonly string[]): LibraryMapGrouping[] {
    const used = new Set(path.map(mapRefGrouping));
    const openFolder = path.some((ref) => ref.startsWith('folder:') && ref !== 'folder:none');
    return MAP_GROUPINGS.map((g) => g.id).filter(
        (id) => !used.has(id) || (id === 'folders' && openFolder),
    );
}

export function parseMapQuery(query: RouteQuery): MapState {
    const state = defaultMapState();
    const seen = new Set<LibraryMapGrouping>();
    for (const ref of queryValues(query.in)) {
        const by = mapRefGrouping(ref);
        if (!by || seen.has(by)) continue;
        seen.add(by);
        state.path.push(ref);
    }
    const by = queryValues(query.by)[0];
    const allowed = mapGroupingsIn(state.path);
    if (by === 'scenes') state.by = 'scenes';
    else state.by = allowed.find((id) => id === by) ?? allowed[0] ?? 'scenes';
    if (query.size === 'duration') state.size = 'duration';
    if (query.view === 'list') state.view = 'list';
    if (query.none === '0') state.hideNone = true;
    if (query.show === 'dark' || query.show === 'explored') state.show = query.show;
    state.offset = queryNumber(query.offset, 0);
    state.friend = queryNumber(query.with, 0);
    state.page = queryNumber(query.page, 1);
    return state;
}

/** Query of a state: the defaults are left out. */
export function mapQuery(state: MapState): Record<string, string | string[]> {
    const query: Record<string, string | string[]> = {};
    if (state.by !== 'tags' || state.path.length) query.by = state.by;
    if (state.path.length) query.in = [...state.path];
    if (state.size !== 'scenes') query.size = state.size;
    if (state.view !== 'map') query.view = state.view;
    if (state.hideNone) query.none = '0';
    if (state.friend) query.with = String(state.friend);
    if (state.by === 'scenes') {
        if (state.show) query.show = state.show;
        if (state.page > 1) query.page = String(state.page);
    } else if (state.offset) {
        query.offset = String(state.offset);
    }
    return query;
}

/** A zone with fewer scenes opens straight as its scenes. */
export const MAP_SMALL_ZONE = 24;

/** The state of a zone once opened: its own zones, then its scenes. */
export function openMapZone(
    state: MapState,
    zone: Pick<LibraryMapZone, 'ref' | 'scenes' | 'scenes_only'>,
): MapState {
    const by = mapRefGrouping(zone.ref);
    // A folder replaces the folder it is in
    const path = [...state.path.filter((ref) => mapRefGrouping(ref) !== by), zone.ref];
    const next: MapState = { ...state, path, offset: 0, page: 1, show: '' };
    const into = by ? mapGrouping(by).opens : null;
    const asScenes =
        !into ||
        zone.scenes_only ||
        zone.scenes <= MAP_SMALL_ZONE ||
        (into !== by && path.length > 1) ||
        !mapGroupingsIn(path).includes(into);
    return { ...next, by: asScenes ? 'scenes' : into };
}

/** A step of the breadcrumb, with the state it goes back to. */
export interface MapCrumb {
    name: string;
    icon: string;
    state: MapState;
}

/**
 * The breadcrumb of a place: the whole library, then each zone the map is zoomed into, a folder
 * giving one step per level. `zones` are the ones of the place, as the server names them; one
 * never entered stays unnamed.
 */
export function mapCrumbs(
    state: MapState,
    zones: readonly LibraryMapCrumb[],
    showNames: boolean,
): MapCrumb[] {
    const zoneOf = new Map(zones.map((z) => [z.ref, z]));
    const at = (path: string[], by: MapState['by']): MapState => ({
        ...state,
        path,
        by,
        offset: 0,
        page: 1,
        show: '',
    });
    const first = state.path[0] ? mapRefGrouping(state.path[0]) : null;
    const crumbs: MapCrumb[] = [
        {
            name: 'Library',
            icon: LIBRARY_MAP_ICON,
            state: at([], first ?? (state.by === 'scenes' ? 'tags' : state.by)),
        },
    ];
    state.path.forEach((ref, i) => {
        const by = mapRefGrouping(ref);
        if (!by) return;
        const before = state.path.slice(0, i);
        const nextRef = state.path[i + 1];
        const inside = (nextRef && mapRefGrouping(nextRef)) || state.by;
        const icon = mapGrouping(by).icon;
        const folder = parseFolderRef(ref);
        const zone = zoneOf.get(ref);
        const named = (name: string) => (!zone || zone.known || showNames ? name : UNKNOWN_NAME);
        if (!folder) {
            crumbs.push({
                name: named(zone?.name ?? '...'),
                icon,
                state: at([...before, ref], inside),
            });
            return;
        }
        const parts = folder.path ? folder.path.split('/') : [];
        for (let depth = 0; depth <= parts.length; depth++) {
            const step = `folder:${folder.id}:${parts.slice(0, depth).join('/')}`;
            const last = depth === parts.length && !folder.files;
            const name = depth ? parts[depth - 1]! : (zone?.name ?? '...');
            crumbs.push({
                name: last ? named(name) : name,
                icon,
                state: at([...before, step], last ? inside : 'folders'),
            });
        }
        if (folder.files) {
            crumbs.push({
                name: 'Files in this folder',
                icon: 'heroicons:film',
                state: at([...before, ref], 'scenes'),
            });
        }
    });
    return crumbs;
}

function parseFolderRef(ref: string): { id: string; path: string; files: boolean } | null {
    const match = /^(folder|files):(\d+)(?::(.*))?$/s.exec(ref);
    if (!match) return null;
    return { id: match[2]!, path: match[3] ?? '', files: match[1] === 'files' };
}

/** Share of a zone the user explored (0 to 1), in the unit its size is drawn with. */
export function zoneShare(zone: LibraryMapZone, size: MapState['size']): number {
    if (zone.scenes <= 0 || zone.watched <= 0) return 0;
    if (zone.watched >= zone.scenes) return 1;
    const share =
        size === 'duration' && zone.duration > 0
            ? zone.watched_duration / zone.duration
            : zone.watched / zone.scenes;
    // Started and not finished, whatever the rounding (scenes of unknown duration...)
    return Math.min(0.9999, Math.max(0.0001, share));
}

/** "0%", "<0.1%", "3.2%", "47%", "100%": 0 and 100 only when nothing and everything is. */
export function formatShare(part: number, whole: number): string {
    if (whole <= 0 || part <= 0) return '0%';
    if (part >= whole) return '100%';
    const pct = (part / whole) * 100;
    if (pct < 0.1) return '<0.1%';
    if (pct < 10) return `${Math.max(0.1, Math.floor(pct * 10) / 10)}%`;
    return `${Math.min(99, Math.floor(pct))}%`;
}

/**
 * How much of a zone the fog leaves open, in percent of its width: its share, with a sliver
 * always visible once started and some fog left until everything is watched.
 */
export function fogOpening(share: number): number {
    if (share <= 0) return 0;
    if (share >= 1) return 100;
    return Math.min(94, Math.max(8, share * 100));
}

/** Whether a zone can be named: explored a little, the "No tag" ones, or names shown. */
export function zoneNamed(zone: LibraryMapZone, showNames: boolean): boolean {
    return showNames || zone.watched > 0 || !!zone.none || !!zone.scenes_only;
}

export const zoneLabel = (zone: LibraryMapZone, showNames: boolean): string =>
    zoneNamed(zone, showNames) ? zone.name : UNKNOWN_NAME;

/** Zones asked for: fewer and larger ones on a small screen. */
export function mapZoneLimit(width: number, max: number): number {
    const wanted = width < 640 ? 20 : width < 1024 ? 45 : 90;
    return Math.max(1, Math.min(wanted, max));
}

/** Largest part of the map given to what would crush the zones. */
export const MAP_NONE_MAX_SHARE = 0.35;
export const MAP_OTHERS_MAX_SHARE = 0.15;
/** Smallest part of the map of a zone: about 35 x 35 pixels of a large screen. */
export const MAP_ZONE_MIN_SHARE = 0.0013;

/**
 * Size to draw a tile with, next to zones of a total size: its own, capped to a share of the
 * whole map. `capped` when it is no longer to scale.
 */
export function cappedTileSize(
    size: number,
    zonesTotal: number,
    maxShare: number,
): { size: number; capped: boolean } {
    const most = zonesTotal > 0 ? (zonesTotal * maxShare) / (1 - maxShare) : size;
    return size > most ? { size: most, capped: true } : { size, capped: false };
}

/**
 * How many thumbnails each zone shows, for tiles of these areas (pixels), largest first and no
 * more than `total` on the whole map.
 */
export function coverCounts(
    tiles: readonly { area: number; covers: number }[],
    total: number,
): number[] {
    const out = tiles.map(() => 0);
    let left = total;
    const order = tiles.map((_, i) => i).sort((a, b) => tiles[b]!.area - tiles[a]!.area);
    // One each first, then up to four in the large ones
    for (const i of order) {
        if (left <= 0) return out;
        if (tiles[i]!.covers < 1 || tiles[i]!.area < 1600) continue;
        out[i] = 1;
        left--;
    }
    for (const i of order) {
        const want = tiles[i]!.area >= 40000 ? 4 : tiles[i]!.area >= 16000 ? 2 : 1;
        const more = Math.min(want, tiles[i]!.covers) - out[i]!;
        if (!out[i] || more <= 0) continue;
        const given = Math.min(more, left);
        out[i]! += given;
        left -= given;
    }
    return out;
}

// --- Comparison with a friend ---

const KNOWLEDGE: readonly LibraryMapKnowledge[] = ['little', 'some', 'part', 'much', 'most'];

export const KNOWLEDGE_LABELS: Record<LibraryMapKnowledge, string> = {
    little: 'hardly any',
    some: 'a little',
    part: 'a part',
    much: 'a lot',
    most: 'most of it',
};

/** Who knows a zone better. `unknown`: too small to tell without giving scenes away. */
export type MapComparison = 'mine' | 'theirs' | 'both' | 'dark' | 'unknown';

export function compareLevels(levels: LibraryMapLevels | null | undefined): MapComparison {
    if (!levels) return 'unknown';
    const mine = KNOWLEDGE.indexOf(levels.mine);
    const theirs = KNOWLEDGE.indexOf(levels.theirs);
    if (mine === theirs) return mine <= 0 ? 'dark' : 'both';
    return mine > theirs ? 'mine' : 'theirs';
}

// --- What was already seen lit (the reveal animation) ---

export type SeenShares = Record<string, number>;
export const MAX_SEEN_ZONES = 2000;

/** Key of a zone seen in a place: the same tag is not as lit inside an actor. */
export const seenKey = (path: readonly string[], ref: string) => [...path, ref].join(' > ');

/** The stored shares, whatever the browser gives back. */
export function parseSeenShares(raw: string | null): SeenShares {
    try {
        const value: unknown = JSON.parse(raw ?? '{}');
        if (!value || typeof value !== 'object' || Array.isArray(value)) return {};
        return Object.fromEntries(
            Object.entries(value).filter(
                (e): e is [string, number] => typeof e[1] === 'number' && e[1] >= 0 && e[1] <= 1,
            ),
        );
    } catch {
        return {};
    }
}

/** Adds shares to the ones seen: the last seen are kept when there are too many. */
export function rememberShares(seen: SeenShares, now: SeenShares): SeenShares {
    const entries = Object.entries(seen).filter(([key]) => !(key in now));
    entries.push(...Object.entries(now));
    return Object.fromEntries(entries.slice(-MAX_SEEN_ZONES));
}

// --- Expeditions ---

/** The expedition being played (one per browser and account). */
export interface StoredExpedition {
    userId: number;
    /** Name of the place it was drawn in, '' for the whole library */
    place: string;
    /** References of that place, for another expedition there */
    path: string[];
    /** Grouping of the dark zone picked at random, '' when the place was chosen */
    pick: LibraryMapGrouping | '';
    items: PlaylistQueueItem[];
}

export const EXPEDITION_STORAGE_KEY = 'goonhub:library-map:expedition';

export function expeditionItems(scenes: readonly SceneListItem[]): PlaylistQueueItem[] {
    return scenes.map((scene) => ({
        key: `scene-${scene.id}`,
        kind: 'scenes' as const,
        sceneId: scene.id,
        markerId: null,
        title: scene.title,
        subtitle: '',
        thumbnailUrl: scene.thumbnail_path ? `/thumbnails/${scene.id}` : null,
        duration: scene.duration ?? 0,
        start: null,
        end: null,
    }));
}

/** The stored expedition of a user, or null. */
export function parseExpedition(raw: string | null, userId: number): StoredExpedition | null {
    try {
        const value = JSON.parse(raw ?? 'null') as StoredExpedition | null;
        if (!value || value.userId !== userId || !Array.isArray(value.items)) return null;
        const items = value.items.filter((i) => i && Number.isSafeInteger(i.sceneId));
        if (!items.length) return null;
        return {
            userId,
            place: typeof value.place === 'string' ? value.place : '',
            path: queryValues(value.path),
            pick: GROUPING_BY_ID.has(value.pick) ? value.pick : '',
            items,
        };
    } catch {
        return null;
    }
}

export const expeditionHeader = (expedition: Pick<StoredExpedition, 'place'>): PlayQueueHeader => ({
    name: expedition.place ? `Expedition: ${expedition.place}` : 'Expedition',
    to: EXPEDITION_PATH,
    icon: LIBRARY_MAP_ICON,
});

export const isExpeditionQuery = (query: RouteQuery): boolean => query.queue === EXPEDITION_QUEUE;

export function expeditionItemQuery(orderIndex: number, shuffleSeed = 0): Record<string, string> {
    const query: Record<string, string> = { queue: EXPEDITION_QUEUE, pos: String(orderIndex) };
    if (shuffleSeed) query.shuffle = String(shuffleSeed);
    return query;
}

// --- List view ---

export type MapListSort = 'size' | 'name' | 'share' | 'unexplored';

/** The zones in the order of the list; names never shown sort last, whatever they are. */
export function sortMapZones(
    zones: readonly LibraryMapZone[],
    sort: MapListSort,
    descending: boolean,
    size: MapState['size'],
    showNames: boolean,
): LibraryMapZone[] {
    const amount = (c: LibraryMapCount) => (size === 'duration' ? c.duration : c.scenes);
    const sign = descending ? -1 : 1;
    return [...zones].sort((a, b) => {
        if (sort === 'name') {
            const named = Number(zoneNamed(b, showNames)) - Number(zoneNamed(a, showNames));
            if (named) return named;
            if (!zoneNamed(a, showNames)) return amount(b) - amount(a);
            return sign * a.name.localeCompare(b.name, undefined, { numeric: true });
        }
        const value = (z: LibraryMapZone) =>
            sort === 'share'
                ? zoneShare(z, size)
                : sort === 'unexplored'
                  ? z.scenes - z.watched
                  : amount(z);
        return sign * (value(a) - value(b)) || amount(b) - amount(a);
    });
}
