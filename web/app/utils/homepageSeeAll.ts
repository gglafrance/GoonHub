import type { HomepageSection, HomepageSectionData } from '~/types/homepage';
import type { PermissionName } from '~/types/permissions';

/**
 * The "See all" link of a homepage section: the page listing everything the section samples,
 * with the same filters and sort (a /search URL when the section can be expressed as a search).
 * Sections that no page can express (personalized picks, stats, tools) have no link (null).
 */
export interface HomepageSeeAll {
    path: string;
    query?: Record<string, string>;
    // Shown only to users having this permission (the target page refuses them otherwise)
    permission?: PermissionName;
}

export interface HomepageSeeAllContext {
    // The user cannot use the storage path and folder filters (no files:view_paths): the server
    // ignores them for this user, so the section is not narrowed by them
    ignorePaths?: boolean;
}

type Config = Record<string, unknown>;
type Query = Record<string, string>;

const cfgNumber = (cfg: Config, key: string, def = 0): number => {
    const v = cfg[key];
    const n = typeof v === 'string' && v.trim() !== '' ? Number(v) : v;
    return typeof n === 'number' && Number.isFinite(n) ? Math.trunc(n) : def;
};

const cfgBool = (cfg: Config, key: string, def: boolean): boolean => {
    const v = cfg[key];
    return typeof v === 'boolean' ? v : def;
};

const cfgString = (cfg: Config, key: string, def = ''): string => {
    const v = cfg[key];
    return typeof v === 'string' ? v.trim() : def;
};

const cfgStrings = (cfg: Config, key: string): string[] => {
    const v = cfg[key];
    if (!Array.isArray(v)) return [];
    return v.filter((s): s is string => typeof s === 'string' && s.trim() !== '');
};

const search = (query: Query = {}): HomepageSeeAll =>
    Object.keys(query).length > 0 ? { path: '/search', query } : { path: '/search' };

/**
 * The search filters of the common scene widget filter (internal/core/homepage_widget_scene_common.go),
 * or null when it uses a filter the search does not have: a storage path or folder, or several
 * tags (the widget keeps scenes having any of them, the search those having all of them).
 */
function sceneWidgetFilterQuery(
    cfg: Config,
    ctx: HomepageSeeAllContext,
    defaults: { minDuration?: number } = {},
): Query | null {
    if (!ctx.ignorePaths && (cfgNumber(cfg, 'storage_path_id') > 0 || cfgString(cfg, 'folder'))) {
        return null;
    }
    const tags = cfgStrings(cfg, 'tags');
    if (tags.length > 1) return null;
    const query: Query = {};
    if (tags.length === 1) query.tags = tags[0]!;
    const minDuration = Math.max(cfgNumber(cfg, 'min_duration', defaults.minDuration ?? 0), 0);
    const maxDuration = Math.max(cfgNumber(cfg, 'max_duration'), 0);
    if (minDuration > 0) query.min_duration = String(minDuration);
    if (maxDuration > 0) query.max_duration = String(maxDuration);
    return query;
}

/** The search of a display widget scene source (data.WidgetSource*). */
function sourceQuery(source: string): Query | null {
    switch (source) {
        case 'random':
            return { sort: 'random' };
        case 'unwatched':
            return { watched: 'false', sort: 'random' };
        case 'liked':
            return { liked: 'true', sort: 'random' };
        case 'latest':
            return { sort: 'created_at_desc' };
        case 'top_jizz':
            return { min_jizz_count: '1', sort: 'jizz_count_desc' };
        default:
            return null;
    }
}

/** The marker page of some marker labels (moments, marker_compilation, recent_markers). */
function markersLink(cfg: Config, order: string): HomepageSeeAll {
    const labels = cfgStrings(cfg, 'labels');
    const rangesOnly = cfgBool(cfg, 'ranges_only', false);
    // A single label has its own page (newest first, like the "recent" order)
    if (labels.length === 1) {
        const link: HomepageSeeAll = { path: `/markers/${encodeURIComponent(labels[0]!)}` };
        if (rangesOnly) link.query = { ranges: '1' };
        return link;
    }
    const query: Query = { view: 'all', sort: order === 'recent' ? 'recent' : 'random' };
    if (labels.length > 1) query.labels = labels.join(',');
    if (rangesOnly) query.ranges = '1';
    return { path: '/markers', query };
}

type WidgetLink = (cfg: Config, ctx: HomepageSeeAllContext) => HomepageSeeAll | null;

// Widget sections having a "See all". Widgets left out have no page listing their content:
// because_you_watched (related scenes of the last watch, already all shown), rediscover
// (favorites not watched for N days), on_this_day, top_period (views over a period), the stats
// and the tools.
const WIDGET_LINKS: Partial<Record<string, WidgetLink>> = {
    discover: (cfg, ctx) => {
        const filter = sceneWidgetFilterQuery(cfg, ctx);
        return filter && search({ ...filter, watched: 'false', sort: 'random' });
    },
    roulette: (cfg, ctx) => {
        const filter = sceneWidgetFilterQuery(cfg, ctx);
        if (!filter) return null;
        if (cfgBool(cfg, 'unwatched_only', true)) filter.watched = 'false';
        return search({ ...filter, sort: 'random' });
    },
    shorts: (cfg) => {
        const max = Math.min(Math.max(cfgNumber(cfg, 'max_duration', 60), 5), 3600);
        const query: Query = { max_duration: String(max) };
        if (cfgBool(cfg, 'unwatched_only', false)) query.watched = 'false';
        return search({ ...query, sort: 'random' });
    },
    showcase_4k: (cfg, ctx) => {
        // The search resolution filter is a band: only "4K and above" matches a minimum height
        if (cfgNumber(cfg, 'min_height', 2160) < 2160) return null;
        const filter = sceneWidgetFilterQuery(cfg, ctx);
        if (!filter) return null;
        filter.resolution = '4k';
        if (cfgBool(cfg, 'unwatched_only', false)) filter.watched = 'false';
        const newest = cfgString(cfg, 'order', 'random') === 'newest';
        return search({ ...filter, sort: newest ? 'created_at_desc' : 'random' });
    },
    long_form: (cfg, ctx) => {
        // Only scenes in progress: the History page lists them
        if (!cfgBool(cfg, 'include_unwatched', true)) {
            return { path: '/history', query: { filter: 'in_progress' } };
        }
        const filter = sceneWidgetFilterQuery(cfg, ctx, { minDuration: 1200 });
        return filter && search({ ...filter, watched: 'false', sort: 'random' });
    },
    hero: (cfg) => {
        const query = sourceQuery(cfgString(cfg, 'source', 'liked'));
        return query && search(query);
    },
    preview_wall: (cfg) => {
        const query = sourceQuery(cfgString(cfg, 'source', 'random'));
        return query && search(query);
    },
    // Watched but not rated (the widget keeps the last days only)
    quick_rate: () => search({ watched: 'true', rated: 'false' }),
    folder_latest: (cfg, ctx) => {
        // A storage path is a folder of the explorer; a folder filter matches paths anywhere
        if (ctx.ignorePaths || cfgString(cfg, 'folder')) return null;
        const id = cfgNumber(cfg, 'storage_path_id');
        return id > 0 ? { path: `/explorer/${id}`, permission: 'explorer:access' } : null;
    },
    watch_later: () => ({ path: '/watch-later', permission: 'watch_later:use' }),
    library_map: () => ({ path: '/map', permission: 'library_map:use' }),
    friends_activity: () => ({ path: '/feed', permission: 'feed:view' }),
    on_tv_now: () => ({ path: '/tv', permission: 'tv:watch' }),
    moments: (cfg) => markersLink(cfg, cfgString(cfg, 'order', 'random')),
    marker_compilation: (cfg) => markersLink(cfg, cfgString(cfg, 'order', 'random')),
    recent_markers: (cfg) => markersLink(cfg, 'recent'),
    browse_tags: (cfg) =>
        cfgString(cfg, 'source', 'labels') === 'tags'
            ? null
            : { path: '/markers', query: { view: 'grouped' } },
};

/** The "See all" link of a section, or null when it has none. */
export function homepageSeeAll(
    section: HomepageSection,
    data?: HomepageSectionData,
    ctx: HomepageSeeAllContext = {},
): HomepageSeeAll | null {
    const config = (section.config ?? {}) as Config;
    const sort = section.sort;
    const seed = data?.seed;

    // The section sort (and the seed of a random one, so that the first results match)
    const withSort = (query: Query = {}): HomepageSeeAll => {
        if (sort === 'random' && seed)
            return search({ ...query, sort: 'random', seed: String(seed) });
        if (sort && sort !== 'created_at_desc') return search({ ...query, sort });
        return search(query);
    };
    const named = (key: string, configKey: string): HomepageSeeAll => {
        const name = cfgString(config, configKey);
        return name ? withSort({ [key]: name }) : withSort();
    };

    switch (section.type) {
        case 'latest':
            return withSort({ sort: 'created_at_desc' });
        case 'actor':
            return named('actors', 'actor_name');
        case 'studio':
            return named('studio', 'studio_name');
        case 'tag':
            return named('tags', 'tag_name');
        case 'saved_search': {
            const uuid = cfgString(config, 'saved_search_uuid');
            if (!uuid) return search();
            const query: Query = { saved: uuid };
            if (seed) query.seed = String(seed);
            return search(query);
        }
        case 'liked':
            return withSort({ liked: 'true' });
        case 'most_viewed':
            return withSort({ sort: 'view_count_desc' });
        case 'continue_watching':
            return { path: '/history', query: { filter: 'in_progress' } };
        case 'playlist':
            return { path: '/playlists' };
        default: {
            const link = WIDGET_LINKS[section.type];
            return link ? link(config, ctx) : null;
        }
    }
}
