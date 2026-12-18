// "O all" of the mosaic (docs/MOSAIC.md): one O on each distinct scene of the tiles. Pure
// functions, tested in tests/mosaicJizz.test.ts.

/** What a tile gives to the O all: its state and the scene it plays (a marker's or range's). */
export interface MosaicJizzTile {
    status: 'loading' | 'ready' | 'error';
    sceneId: number | null;
}

export interface MosaicJizzTargets {
    /** Distinct scenes of the ready tiles, in tile order */
    sceneIds: number[];
    /** Tiles left out: in error (scene gone, trashed, not visible) or still loading */
    unavailable: number;
}

/** The scenes an O all applies to: one per scene, whatever the number of its tiles. */
export function mosaicJizzTargets(tiles: readonly MosaicJizzTile[]): MosaicJizzTargets {
    const sceneIds: number[] = [];
    const seen = new Set<number>();
    let unavailable = 0;
    for (const t of tiles) {
        if (t.status !== 'ready' || !t.sceneId) {
            unavailable++;
            continue;
        }
        if (seen.has(t.sceneId)) continue;
        seen.add(t.sceneId);
        sceneIds.push(t.sceneId);
    }
    return { sceneIds, unavailable };
}

const videos = (n: number) => `${n} video${n === 1 ? '' : 's'}`;

/** The toast of an O all: how many videos got an O, and those left out. */
export function mosaicJizzToastText(applied: number, leftOut: number): string {
    const base = applied > 0 ? `O added to ${videos(applied)}` : 'No O added';
    return leftOut > 0 ? `${base} (${leftOut} unavailable, skipped)` : base;
}
