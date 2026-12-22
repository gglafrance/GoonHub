// Saved mosaics (docs/MOSAIC.md): the API shapes of /api/v1/mosaics.

export type SavedMosaicTileKind = 'scene' | 'marker' | 'range';

/** A tile as sent to the API (volume in percent; volume and muted optional on adds). */
export interface MosaicTileInput {
    kind: SavedMosaicTileKind;
    scene_id?: number;
    marker_id?: number;
    start?: number;
    end?: number;
    volume?: number;
    muted?: boolean;
}

/** A tile of a saved mosaic. */
export interface SavedMosaicTile {
    kind: SavedMosaicTileKind;
    scene_id?: number;
    marker_id?: number;
    start?: number;
    end?: number;
    volume: number;
    muted: boolean;
    /** s12, m56, r34@30-60 (the URL keys of utils/mosaic.ts) */
    key: string;
    /** Scene whose thumbnail stands for the tile, 0 when the tile is not playable anymore */
    preview_scene_id: number;
}

export interface SavedMosaic {
    uuid: string;
    name: string;
    tiles: SavedMosaicTile[];
    master_volume: number;
    focus_index: number;
    /** smart (each video as big as possible) or grid (uniform cells) */
    layout: 'smart' | 'grid';
    version: number;
    created_at: string;
    updated_at: string;
    last_used_at: string;
}

export interface SavedMosaicList {
    mosaics: SavedMosaic[];
    /** 0 = no limit */
    max_per_user: number;
    max_tiles: number;
}

export interface MosaicAddTilesResult {
    mosaic: SavedMosaic;
    added: number;
    skipped: number;
}

export interface MosaicUpdateBody {
    expected_version: number;
    name?: string;
    tiles?: MosaicTileInput[];
    master_volume?: number;
    focus_index?: number;
    layout?: 'smart' | 'grid';
}

export interface MosaicCreateBody {
    name?: string;
    tiles?: MosaicTileInput[];
    master_volume?: number;
    focus_index?: number;
    layout?: 'smart' | 'grid';
}

/** Most mosaics per account (GET /admin/app-settings `mosaic_limits`), 0: no limit. */
export interface MosaicLimits {
    max_per_user: number;
    setting: number | null;
    default: number;
    max: number;
}
