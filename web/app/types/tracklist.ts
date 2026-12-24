import type { AnalysisStatus } from '~/types/analysis';

// Tracklists of the compilations (docs/TRACKLISTS.md). Times are seconds: start and end in the
// watched scene, scene_start and scene_end in the other one.

export interface TracklistScene {
    id: number;
    title: string;
    duration: number;
    width: number;
    height: number;
    thumbnail_path: string;
}

export interface TracklistPassage {
    start: number;
    end: number;
    scene_start: number;
    scene_end: number;
    match_type: 'audio' | 'visual' | 'both';
    confidence: number;
    segment_ids: number[];
}

export interface TracklistMatch extends TracklistPassage {
    scene: TracklistScene;
}

export interface TracklistEntry extends TracklistMatch {
    copies: TracklistMatch[];
    alternatives: TracklistMatch[];
}

export interface TracklistGap {
    start: number;
    end: number;
}

export type TracklistRelation = 'contains' | 'contained' | 'partial';

export interface TracklistOther {
    scene: TracklistScene;
    copies: TracklistScene[];
    passages: TracklistPassage[];
    relation?: TracklistRelation;
}

export interface Tracklist {
    scene_id: number;
    analysis: 'none' | 'pending' | 'done' | 'failed' | 'no_fingerprint' | 'off';
    /** What an editor said, null when nobody did */
    is_compilation: boolean | null;
    entries: TracklistEntry[];
    gaps: TracklistGap[];
    parts: number;
    covered_seconds: number;
    appearances: TracklistOther[];
    shared: TracklistOther[];
}

export interface TracklistMarkersResult {
    created: number;
    existing: number;
    refused: number;
}

export interface TracklistSettings {
    enabled: boolean;
    analyze_new: boolean;
    audio_enabled: boolean;
    visual_enabled: boolean;
    min_audio_seconds: number;
    min_visual_seconds: number;
    audio_max_bit_error: number;
    visual_max_distance: number;
    max_hash_scenes: number;
    copy_coverage: number;
    marker_label: string;
    batch_hashes: number;
    clickhouse_threads: number;
    pause_ms: number;
}

export interface TracklistStatus extends AnalysisStatus {
    segments: number;
    scenes: number;
}

export interface HiddenSegment {
    id: number;
    a: { scene_id: number; title: string; start: number; end: number };
    b: { scene_id: number; title: string; start: number; end: number };
    match_type: string;
    hidden_at: string;
    hidden_by: string;
}
