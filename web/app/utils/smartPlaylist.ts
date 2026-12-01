// Smart playlists (docs/SMART_PLAYLISTS.md): rules summary, limit input and messages. Unit
// tested in web/tests/smartPlaylist.test.ts.
import type { SavedSearchFilters } from '~/types/saved_search';
import type { SmartUnavailable } from '~/types/playlist';
import { USER_SORT_OPTIONS } from './profileLayout';

const STATUS_LABELS: Record<string, [string, string]> = {
    watched: ['Watched', 'Unwatched'],
    rated: ['Rated', 'Not rated'],
    has_markers: ['With markers', 'Without markers'],
    has_actors: ['With actors', 'Without actors'],
    has_tags: ['With tags', 'Without tags'],
    has_studio: ['With a studio', 'Without a studio'],
    has_source: ['With a source', 'Without a source'],
};

const SORT_LABELS: Record<string, string> = {
    relevance: 'Relevance',
    random: 'Random',
    created_at_desc: 'Newest',
    created_at_asc: 'Oldest',
    title_asc: 'Title A-Z',
    title_desc: 'Title Z-A',
    duration_asc: 'Shortest',
    duration_desc: 'Longest',
    size_desc: 'Largest',
    size_asc: 'Smallest',
    jizz_count_desc: 'Most O',
    jizz_count_asc: 'Least O',
    last_jizz_desc: 'Last O',
    last_jizz_asc: 'Oldest O',
    view_count_desc: 'Most viewed',
    view_count_asc: 'Least viewed',
    ...Object.fromEntries(USER_SORT_OPTIONS.map((o) => [o.value, o.label])),
};

const range = (label: string, min?: number, max?: number, unit = ''): string | null => {
    if (min && max) return `${label} ${min}${unit} to ${max}${unit}`;
    if (min) return `${label} at least ${min}${unit}`;
    if (max) return `${label} at most ${max}${unit}`;
    return null;
};

/** Human-readable rules of a smart playlist, one line per criterion (sort last). */
export function describeSmartRules(f: SavedSearchFilters): string[] {
    const out: string[] = [];
    if (f.query) out.push(`Matches "${f.query}"`);
    if (f.selected_tags?.length) out.push(`Tags: ${f.selected_tags.join(', ')}`);
    if (f.selected_actors?.length) out.push(`Actors: ${f.selected_actors.join(', ')}`);
    if (f.studio) out.push(`Studio: ${f.studio}`);
    if (f.resolution) out.push(`Resolution: ${f.resolution}`);
    const minutes = (s?: number) => (s ? Math.round(s / 60) : undefined);
    const duration = range('Duration', minutes(f.min_duration), minutes(f.max_duration), ' min');
    if (duration) out.push(duration);
    const size = range('Size', f.min_size, f.max_size, ' MB');
    if (size) out.push(size);
    for (const [key, [yes, no]] of Object.entries(STATUS_LABELS)) {
        const v = f[key as keyof SavedSearchFilters];
        if (v === true) out.push(yes);
        else if (v === false) out.push(no);
    }
    if (f.source_sites?.length) out.push(`Source: ${f.source_sites.join(', ')}`);
    if (f.min_date && f.max_date) out.push(`Released ${f.min_date} to ${f.max_date}`);
    else if (f.min_date) out.push(`Released since ${f.min_date}`);
    else if (f.max_date) out.push(`Released until ${f.max_date}`);
    if (f.liked) out.push('Liked');
    const rating = range('Rating', f.min_rating, f.max_rating);
    if (rating) out.push(rating);
    const jizz = range('O count', f.min_jizz_count, f.max_jizz_count);
    if (jizz) out.push(jizz);
    if (f.selected_marker_labels?.length)
        out.push(`Markers: ${f.selected_marker_labels.join(', ')}`);
    if (f.sort) out.push(`Sorted by ${SORT_LABELS[f.sort] ?? f.sort.replace(/_/g, ' ')}`);
    return out;
}

/** Whether some rules depend on the viewer (their views, ratings, likes, O, markers). */
export function smartRulesArePersonal(f: SavedSearchFilters): boolean {
    return (
        f.watched !== undefined ||
        f.rated !== undefined ||
        f.has_markers !== undefined ||
        !!f.liked ||
        !!f.min_rating ||
        !!f.max_rating ||
        !!f.min_jizz_count ||
        !!f.max_jizz_count ||
        !!f.selected_marker_labels?.length ||
        /jizz|rating|liked|my_views|last_watched/.test(f.sort ?? '')
    );
}

/** Why a smart playlist shows nothing to the viewer. */
export function smartUnavailableMessage(reason?: SmartUnavailable | string): string {
    switch (reason) {
        case 'size':
            return 'Its rules use file sizes, which you are not allowed to see.';
        case 'permission':
            return 'You are not allowed to browse videos.';
        case 'search':
            return 'The search is not available right now.';
        default:
            return '';
    }
}

/** The limit to send: a positive whole number within max, else undefined (the maximum). */
export function smartLimitValue(input: string | number | null | undefined, max: number) {
    const n = typeof input === 'number' ? input : Number.parseInt(String(input ?? ''), 10);
    if (!Number.isFinite(n) || n <= 0) return undefined;
    return Math.min(Math.floor(n), max);
}

/**
 * The admin cap of the smart playlists typed in Settings > App > Advanced: a whole number, or
 * null (empty: the config default).
 */
export function parseSmartPlaylistCap(input: string | number | null | undefined): number | null {
    const n = typeof input === 'number' ? input : Number.parseInt(String(input ?? '').trim(), 10);
    return Number.isFinite(n) && n > 0 ? Math.floor(n) : null;
}
