// Shared helpers of the PMV pages (docs/PMV.md). Tested in web/tests/pmv.test.ts.
import type { SavedMarkerFilterValues } from '~/types/marker';
import type { PermissionName } from '~/types/permissions';
import type { PmvSettings, PmvSource, PmvStats, PmvVisibility } from '~/types/pmv';

export const pmvPath = (uuid: string) => `/pmv/${uuid}`;
export const pmvEditPath = (uuid: string) => `/pmv/edit/${uuid}`;

/** The creation page, with a first source ("Make a PMV" buttons). */
export function newPmvLocation(source?: PmvSource) {
    return { path: '/pmv/new', query: source ? { source: JSON.stringify(source) } : {} };
}

/** The markers a filter of the marker pages gives. */
export function markersPmvSource(filter: SavedMarkerFilterValues): PmvSource {
    return {
        kind: 'markers',
        labels: filter.labels ?? [],
        marker_tags: filter.marker_tags ?? [],
        tags: filter.tags ?? [],
        actors: filter.actors ?? [],
        studio: filter.studio ?? '',
        ranges_only: !!filter.ranges_only,
    };
}

const KINDS: PmvSource['kind'][] = ['markers', 'playlist', 'actor', 'tag', 'picked'];

/** The source of a link (null when unreadable). The server checks what it holds. */
export function readPmvSource(raw: unknown): PmvSource | null {
    if (typeof raw !== 'string' || !raw) return null;
    try {
        const value = JSON.parse(raw) as PmvSource | null;
        return value && KINDS.includes(value.kind) ? value : null;
    } catch {
        return null;
    }
}

/** What a source is, in a few words. */
export function describePmvSource(s: PmvSource): string {
    const parts: string[] = [];
    switch (s.kind) {
        case 'playlist':
            return s.name ? `Playlist: ${s.name}` : 'Playlist';
        case 'actor':
            return s.name ? `Scenes of ${s.name}` : 'Scenes of an actor';
        case 'tag':
            return s.name ? `Scenes tagged ${s.name}` : 'Scenes with a tag';
        case 'picked': {
            const scenes = s.scene_ids?.length ?? 0;
            const markers = s.marker_ids?.length ?? 0;
            if (scenes) parts.push(`${scenes} scene${scenes > 1 ? 's' : ''}`);
            if (markers) parts.push(`${markers} marker${markers > 1 ? 's' : ''}`);
            return `Chosen by hand: ${parts.join(', ') || 'nothing yet'}`;
        }
        default: {
            for (const list of [s.labels, s.marker_tags, s.tags, s.actors])
                if (list?.length) parts.push(list.join(', '));
            if (s.actor_id && s.name) parts.push(s.name);
            if (s.studio) parts.push(s.studio);
            if (s.query) parts.push(`"${s.query}"`);
            if (s.ranges_only) parts.push('with an end');
            return `Markers: ${parts.join(' + ') || 'all of them'}`;
        }
    }
}

export const defaultPmvSettings = (): PmvSettings => ({
    seed: randomPmvSeed(),
    pace: { calm: 8, build: 4, drop: 2 },
    variation: 0.3,
    min_shot: 0.4,
    max_shot: 8,
    order: 'intensity',
    label_order: [],
    orientation: 'any',
    fit: 'blur',
    prefer_direct: true,
    mix: { music: 100, original: 0 },
    effects: { flash: false, zoom: true, fade: false, strength: 50 },
});

export const randomPmvSeed = () => Math.floor(Math.random() * 0xffffffff);

export interface PmvPreset {
    id: string;
    label: string;
    description: string;
    settings: Pick<PmvSettings, 'pace' | 'variation' | 'min_shot' | 'max_shot'>;
}

/** Rhythms of editing offered first. */
export const PMV_PRESETS: PmvPreset[] = [
    {
        id: 'slow',
        label: 'Slow burn',
        description: 'Long shots, a cut every two bars in the calm parts',
        settings: {
            pace: { calm: 16, build: 8, drop: 4 },
            variation: 0.2,
            min_shot: 1,
            max_shot: 14,
        },
    },
    {
        id: 'balanced',
        label: 'Balanced',
        description: 'A cut every two beats when the music drops',
        settings: {
            pace: { calm: 8, build: 4, drop: 2 },
            variation: 0.3,
            min_shot: 0.4,
            max_shot: 8,
        },
    },
    {
        id: 'fast',
        label: 'Frantic',
        description: 'A cut on every beat of the strong parts: best with videos that play directly',
        settings: {
            pace: { calm: 4, build: 2, drop: 1 },
            variation: 0.4,
            min_shot: 0.3,
            max_shot: 5,
        },
    },
];

/** The preset the settings follow, '' when customized. */
export function pmvPresetOf(s: PmvSettings): string {
    const same = (p: PmvPreset['settings']) =>
        p.pace.calm === s.pace.calm &&
        p.pace.build === s.pace.build &&
        p.pace.drop === s.pace.drop &&
        p.variation === s.variation &&
        p.min_shot === s.min_shot &&
        p.max_shot === s.max_shot;
    return PMV_PRESETS.find((p) => same(p.settings))?.id ?? '';
}

/** What the user should know about a generated edit. */
export function pmvWarnings(stats: PmvStats, maxConversions: number): string[] {
    const out: string[] = [];
    if (stats.conversions > 0) {
        const share = Math.round((stats.conversions / Math.max(1, stats.cuts)) * 100);
        out.push(
            `${stats.conversions} cuts (${share}%) come from files the server has to convert ` +
                `(${maxConversions} at once): they can appear late.`,
        );
    }
    if (stats.moments < stats.cuts / 3)
        out.push(
            `Only ${stats.moments} different moments for ${stats.cuts} cuts: add sources for more variety.`,
        );
    if (stats.stretched > stats.cuts / 5)
        out.push(`${stats.stretched} cuts are longer than their marker and go on after it.`);
    if (stats.slowed) out.push('The cuts were slowed down to stay under the limit of this server.');
    if (stats.orientation_ignored)
        out.push('No video has the orientation you chose: all were used.');
    return out;
}

export interface PmvAudience {
    value: PmvVisibility;
    label: string;
    description: string;
    icon: string;
    permission: PermissionName | '';
}

/** Audiences, from the narrowest to the widest (the same as the playlists). */
export const PMV_AUDIENCES: PmvAudience[] = [
    {
        value: 'private',
        label: 'Only me',
        description: 'Nobody else sees this PMV',
        icon: 'heroicons:lock-closed',
        permission: '',
    },
    {
        value: 'friends',
        label: 'Friends',
        description: 'Your friends',
        icon: 'heroicons:user-group',
        permission: 'pmv:share',
    },
    {
        value: 'mutuals',
        label: 'Mutuals',
        description: 'Users you follow who follow you back, and friends',
        icon: 'heroicons:arrows-right-left',
        permission: 'pmv:share',
    },
    {
        value: 'followers',
        label: 'Followers',
        description: 'Users who follow you, mutuals and friends',
        icon: 'heroicons:users',
        permission: 'pmv:share',
    },
    {
        value: 'public',
        label: 'Everyone',
        description: 'Every user of the server',
        icon: 'heroicons:globe-alt',
        permission: 'pmv:publish',
    },
];

export const pmvAudience = (value: string): PmvAudience =>
    PMV_AUDIENCES.find((a) => a.value === value) ?? (PMV_AUDIENCES[0] as PmvAudience);

/** The audiences the user may choose, and the current one. */
export function selectablePmvAudiences(
    current: PmvVisibility,
    has: (permission: PermissionName) => boolean,
): PmvAudience[] {
    return PMV_AUDIENCES.filter((a) => !a.permission || a.value === current || has(a.permission));
}

export const formatPmvBytes = (bytes: number) =>
    bytes >= 1 << 30
        ? `${(bytes / (1 << 30)).toFixed(1)} GB`
        : `${Math.round(bytes / (1 << 20))} MB`;
