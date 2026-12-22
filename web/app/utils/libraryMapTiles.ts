// What the library map draws: one tile per zone, the scenes without a value and the smaller
// zones grouped (docs/LIBRARY_MAP.md). Tested in web/tests/libraryMapTiles.test.ts.
import type { LibraryMapComparison, LibraryMapLevel, LibraryMapZone } from '~/types/libraryMap';
import {
    MAP_NONE_MAX_SHARE,
    MAP_OTHERS_MAX_SHARE,
    MAP_ZONE_MIN_SHARE,
    KNOWLEDGE_LABELS,
    cappedTileSize,
    compareLevels,
    formatShare,
    mapGrouping,
    mapQuery,
    openMapZone,
    seenKey,
    zoneLabel,
    zoneNamed,
    zoneShare,
} from './libraryMap';
import type { MapComparison, MapState } from './libraryMap';
import { raiseSmallValues } from './treemap';

export const COMPARISONS: Record<MapComparison, { label: string; icon: string }> = {
    mine: { label: 'You know it better', icon: 'heroicons:user' },
    theirs: { label: 'They know it better', icon: 'heroicons:users' },
    both: { label: 'As well known by both', icon: 'heroicons:check' },
    dark: { label: 'Dark for both', icon: 'heroicons:moon' },
    unknown: { label: 'Too small to tell', icon: '' },
};

export interface MapTile {
    key: string;
    /** null: the smaller zones, grouped */
    zone: LibraryMapZone | null;
    /** Query of the place it opens */
    query: Record<string, string | string[]>;
    /** Area, relative to the other tiles */
    weight: number;
    /** 0 to 1 */
    share: number;
    label: string;
    named: boolean;
    detail: string;
    /** Full sentence (tooltip, screen readers) */
    description: string;
    /** With a friend: who knows it better */
    comparison: MapComparison | null;
    /** Not to scale: it would crush the others */
    capped: boolean;
    seenKey: string;
}

const count = new Intl.NumberFormat('en');
export const formatMapCount = (n: number): string => count.format(n);

export function scenesText(n: number): string {
    return `${formatMapCount(n)} scene${n === 1 ? '' : 's'}`;
}

export function mapHours(seconds: number): string {
    const hours = seconds / 3600;
    if (hours >= 10) return `${formatMapCount(Math.round(hours))} h`;
    if (hours >= 1) return `${Math.round(hours * 10) / 10} h`;
    return `${Math.max(1, Math.round(seconds / 60))} min`;
}

/** The tiles of a level, zones first in the order of the server (largest first). */
export function mapTiles(
    level: LibraryMapLevel,
    state: MapState,
    options: { showNames: boolean; comparison?: LibraryMapComparison | null },
): MapTile[] {
    const { showNames, comparison } = options;
    const amount = (c: { scenes: number; duration: number }) =>
        state.size === 'duration' ? c.duration : c.scenes;

    const tile = (zone: LibraryMapZone, weight: number, capped: boolean): MapTile => {
        const share = zoneShare(zone, state.size);
        const label = zoneLabel(zone, showNames);
        const total = state.size === 'duration' ? mapHours(zone.duration) : scenesText(zone.scenes);
        const levels = comparison?.zones[zone.ref];
        const compared = comparison ? compareLevels(levels) : null;
        const pct =
            state.size === 'duration'
                ? formatShare(share, 1)
                : formatShare(zone.watched, zone.scenes);
        const explored = `${formatMapCount(zone.watched)} of ${scenesText(zone.scenes)} explored`;
        const known = levels
            ? `you know ${KNOWLEDGE_LABELS[levels.mine]}, they know ${KNOWLEDGE_LABELS[levels.theirs]}`
            : COMPARISONS.unknown.label.toLowerCase();
        return {
            key: zone.ref,
            zone,
            query: mapQuery(openMapZone(state, zone)),
            weight,
            share,
            label,
            named: zoneNamed(zone, showNames),
            detail: compared
                ? COMPARISONS[compared].label
                : share > 0
                  ? `${pct} · ${total}`
                  : total,
            description: [
                label === zone.name ? label : 'Unexplored zone',
                `: ${explored}`,
                comparison ? `, ${known}` : '',
                capped ? ' (drawn smaller than it is)' : '',
            ].join(''),
            comparison: compared,
            capped,
            seenKey: seenKey(state.path, zone.ref),
        };
    };

    // Zones too small to be seen are drawn a little larger
    const weights = raiseSmallValues(level.zones.map(amount), MAP_ZONE_MIN_SHARE);
    const zonesTotal = weights.reduce((s, w) => s + w, 0);
    const tiles = level.zones.map((zone, i) => tile(zone, weights[i]!, false));
    if (level.none && !state.hideNone) {
        const { size, capped } = cappedTileSize(amount(level.none), zonesTotal, MAP_NONE_MAX_SHARE);
        tiles.push(tile(level.none, size, capped));
    }
    if (level.others && state.by !== 'scenes') {
        const names = mapGrouping(state.by);
        const { size, capped } = cappedTileSize(
            Math.max(amount(level.others), zonesTotal * 0.02),
            zonesTotal,
            MAP_OTHERS_MAX_SHARE,
        );
        const label = `${formatMapCount(level.others.zones)} more ${level.others.zones === 1 ? names.one : names.many}`;
        tiles.push({
            key: 'others',
            zone: null,
            query: mapQuery({ ...state, offset: state.offset + level.zones.length }),
            weight: size,
            share: 0,
            label,
            named: true,
            detail: 'Smaller zones, open to see them',
            description: `${label}, smaller: open to see them`,
            comparison: null,
            capped,
            seenKey: '',
        });
    }
    return tiles;
}
