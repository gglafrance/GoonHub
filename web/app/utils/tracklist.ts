// Pure helpers of the tracklists (docs/TRACKLISTS.md). Unit tested in web/tests/tracklist.test.ts.
import type {
    Tracklist,
    TracklistEntry,
    TracklistGap,
    TracklistMarkersResult,
    TracklistOther,
} from '~/types/tracklist';

/** A line of the tracklist: a part of the compilation, identified or not. */
export type TracklistRow =
    | { kind: 'entry'; start: number; end: number; entry: TracklistEntry }
    | { kind: 'gap'; start: number; end: number; gap: TracklistGap };

export function tracklistRows(list: Pick<Tracklist, 'entries' | 'gaps'>): TracklistRow[] {
    const rows: TracklistRow[] = [
        ...list.entries.map((entry) => ({
            kind: 'entry' as const,
            start: entry.start,
            end: entry.end,
            entry,
        })),
        ...list.gaps.map((gap) => ({
            kind: 'gap' as const,
            start: gap.start,
            end: gap.end,
            gap,
        })),
    ];
    return rows.sort((a, b) => a.start - b.start);
}

/** Index of the row being played, -1 between two parts. The last one started wins. */
export function activeTracklistRow(rows: { start: number; end: number }[], time: number): number {
    let found = -1;
    rows.forEach((row, i) => {
        if (time >= row.start && time < row.end) found = i;
    });
    return found;
}

/** "8 of 14 parts identified". */
export function tracklistCoverage(list: Pick<Tracklist, 'entries' | 'parts'>): string {
    const n = list.entries.length;
    if (n === list.parts)
        return n === 1 ? 'The only part is identified' : `All ${n} parts identified`;
    return `${n} of ${list.parts} parts identified`;
}

/** Everything the tab can show, 0 hides it. */
export function tracklistCount(list: Tracklist | null): number {
    if (!list) return 0;
    return list.entries.length || list.appearances.length || list.shared.length;
}

/** Name of the tab: what the scene mostly is. */
export function tracklistTabLabel(list: Tracklist | null): string {
    if (!list || !tracklistCount(list)) return 'Tracklist';
    if (list.entries.length) return `Tracklist (${list.entries.length})`;
    if (list.appearances.length) return `Appears in (${list.appearances.length})`;
    return `Shared parts (${list.shared.length})`;
}

/** Link opening a scene at a time (whole seconds). */
export function sceneAtLink(sceneId: number, seconds: number) {
    const t = Number.isFinite(seconds) ? Math.max(0, Math.floor(seconds)) : 0;
    return { path: `/watch/${sceneId}`, query: { t: String(t) } };
}

/** What is known of two scenes sharing a passage when nothing tells which one uses the other. */
export function sharedRelationText(other: Pick<TracklistOther, 'relation'>): string {
    switch (other.relation) {
        case 'contains':
            return 'This whole other video is found in this one';
        case 'contained':
            return 'This whole video is found in that one';
        default:
            return 'Both have a passage in common';
    }
}

export function matchTypeText(type: string): string {
    if (type === 'both') return 'Same sound and picture';
    return type === 'visual' ? 'Same picture' : 'Same sound';
}

/** Segments behind an entry and its copies: hiding them removes the entry. */
export function entrySegmentIds(entry: TracklistEntry): number[] {
    return [...entry.segment_ids, ...entry.copies.flatMap((c) => c.segment_ids)];
}

export function otherSegmentIds(other: TracklistOther): number[] {
    return other.passages.flatMap((p) => p.segment_ids);
}

export function markersResultText(res: TracklistMarkersResult): string {
    const parts = [`${res.created} ${res.created === 1 ? 'marker' : 'markers'} created`];
    if (res.existing) parts.push(`${res.existing} already there`);
    if (res.refused) parts.push(`${res.refused} over the limit of markers per scene`);
    return parts.join(', ');
}

/** Why there is nothing to show yet, for the empty tab. */
export function tracklistEmptyText(analysis: Tracklist['analysis'] | undefined): string {
    switch (analysis) {
        case 'pending':
            return 'Waiting to be analyzed';
        case 'none':
            return 'Not analyzed yet';
        case 'failed':
            return 'The analysis failed';
        case 'no_fingerprint':
            return 'This video has no fingerprint yet, nothing can be compared';
        case 'off':
            return 'Tracklists are not available on this server';
        default:
            return 'No part of this video was found in the library';
    }
}
