// PMV generator (docs/PMV.md): the API shapes of /api/v1/pmv.
import type { ScenePlayback } from '~/types/scene';

export type PmvSectionKind = 'calm' | 'build' | 'drop';
export type PmvFit = 'crop' | 'blur' | 'contain';
export type PmvOrder = 'intensity' | 'theme' | 'random';
export type PmvOrientation = 'any' | 'landscape' | 'portrait';
export type PmvVisibility = 'private' | 'friends' | 'mutuals' | 'followers' | 'public';

export interface PmvAdminSettings {
    enabled: boolean;
    max_track_mb: number;
    max_track_minutes: number;
    /** 0: no limit */
    max_projects_per_user: number;
    max_storage_mb_per_user: number;
    max_cuts_per_project: number;
}

export interface PmvConfig extends PmvAdminSettings {
    max_streams: number;
    max_conversions: number;
    transcoding: boolean;
    storage_bytes: number;
    projects: number;
}

export interface PmvSection {
    id: string;
    start: number;
    end: number;
    kind: PmvSectionKind;
    energy: number;
}

export interface PmvRhythm {
    bpm: number;
    beats: number[];
    beats_per_bar: number;
    downbeat: number;
    sections: PmvSection[];
    edited: boolean;
}

export interface PmvAnalysis {
    duration: number;
    bpm: number;
    confidence: number;
    downbeat_reliable: boolean;
    /** Waveform, 0 to 100 */
    peaks: number[];
    /** Loudness every half second, 0 to 100 */
    energy: number[];
}

export interface PmvTrackItem {
    uuid: string;
    name: string;
    size_bytes: number;
    duration: number;
    bpm: number;
    projects: number;
    created_at: string;
}

export interface PmvTrack {
    uuid: string;
    name: string;
    size_bytes: number;
    duration: number;
    analysis: PmvAnalysis;
    rhythm: PmvRhythm;
}

export interface PmvSource {
    kind: 'markers' | 'playlist' | 'actor' | 'tag' | 'picked';
    name?: string;
    labels?: string[];
    tags?: string[];
    actors?: string[];
    marker_tags?: string[];
    studio?: string;
    query?: string;
    ranges_only?: boolean;
    playlist_uuid?: string;
    actor_id?: number;
    tag_id?: number;
    scene_ids?: number[];
    marker_ids?: number[];
}

export interface PmvMixLevel {
    music: number;
    original: number;
}

export interface PmvSettings {
    seed: number;
    pace: Record<PmvSectionKind, number>;
    variation: number;
    min_shot: number;
    max_shot: number;
    order: PmvOrder;
    label_order: string[];
    orientation: PmvOrientation;
    fit: PmvFit;
    prefer_direct: boolean;
    /** sections: overrides by section id or kind (the id wins) */
    mix: PmvMixLevel & { sections?: Record<string, PmvMixLevel> };
    effects: { flash: boolean; zoom: boolean; fade: boolean; strength: number };
}

export interface PmvCut {
    id: string;
    scene_id: number;
    marker_id?: number;
    label?: string;
    /** Seconds of the scene */
    src_in: number;
    src_out: number;
    /** Seconds of the music */
    start: number;
    end: number;
    locked?: boolean;
    fit?: PmvFit | '';
}

export interface PmvScene {
    id: number;
    title: string;
    duration: number;
    width: number;
    height: number;
    playback: ScenePlayback;
    version: number;
}

export interface PmvMarker {
    animated: boolean;
    start: number;
    version: number;
}

/** What is known of the scenes and markers of an edit; an absent scene cannot be played. */
export interface PmvMedia {
    scenes: Record<number, PmvScene>;
    markers: Record<number, PmvMarker>;
}

export interface PmvStats {
    cuts: number;
    scenes: number;
    moments: number;
    pool: number;
    conversions: number;
    stretched: number;
    slowed: boolean;
    orientation_ignored: boolean;
}

export interface PmvMoment {
    scene_id: number;
    marker_id?: number;
    label?: string;
    start: number;
    end: number;
}

export interface PmvEdit extends PmvMedia {
    cuts: PmvCut[];
    stats: PmvStats;
    moments?: PmvMoment[];
}

export interface PmvProjectItem {
    uuid: string;
    name: string;
    owner: { id: number; username: string };
    visibility: PmvVisibility;
    cut_count: number;
    track_name: string;
    duration: number;
    broken_scenes: number;
    covers: number[];
    created_at: string;
    updated_at: string;
}

export interface PmvProject extends PmvMedia {
    uuid: string;
    name: string;
    owner: { id: number; username: string };
    mine: boolean;
    visibility: PmvVisibility;
    version: number;
    track: PmvTrack;
    sources: PmvSource[];
    settings: PmvSettings;
    cuts: PmvCut[];
    stats?: PmvStats;
    created_at: string;
    updated_at: string;
}

/** A request to the generator; the locked cuts are kept. */
export interface PmvEditBody {
    track_uuid: string;
    sources: PmvSource[];
    settings: PmvSettings;
    cuts?: PmvCut[];
    hevc?: boolean;
}

export interface PmvProjectBody {
    expected_version: number;
    name?: string;
    track_uuid?: string;
    sources?: PmvSource[];
    settings?: PmvSettings;
    cuts?: PmvCut[];
}
