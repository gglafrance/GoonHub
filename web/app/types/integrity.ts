// Integrity check of the media files (docs/INTEGRITY_CHECK.md). The checks only read files.

export type IntegrityStatus = 'ok' | 'warning' | 'corrupt' | 'unreadable';

export type IntegrityMode = 'quick' | 'full';

/** Filters of the integrity list: a status, or one of the derived groups */
export type IntegrityFilter = IntegrityStatus | 'non_ok' | 'unchecked' | 'changed' | 'suspect' | '';

/** Scopes of a bulk run */
export type IntegrityScope = 'missing' | 'all' | 'non_ok' | 'suspect';

export interface IntegritySummary {
    total_scenes: number;
    counts: Record<IntegrityStatus, number>;
    unchecked: number;
    changed: number;
    suspect: number;
    last_checked_at: string | null;
}

/**
 * The integrity of a scene. The check fields are null for a scene never checked; the details
 * are omitted without files:view_technical (summary, error lines, durations, suspect error) or
 * files:view_size (file size).
 */
export interface IntegrityItem {
    scene_id: number;
    title: string;
    duration: number;
    status: IntegrityStatus | null;
    mode: IntegrityMode | null;
    error_count: number | null;
    checked_at: string | null;
    check_duration_ms: number | null;
    file_changed: boolean;
    suspect: boolean;
    summary?: string | null;
    error_excerpt?: string | null;
    decoded_seconds?: number | null;
    expected_seconds?: number | null;
    file_mod_time?: string | null;
    suspect_error?: string | null;
    file_size?: number | null;
}

export interface IntegrityList {
    data: IntegrityItem[];
    pagination: {
        page: number;
        limit: number;
        total_items: number;
        total_pages: number;
    };
}

export interface IntegrityRunRequest {
    mode: IntegrityMode;
    scope?: IntegrityScope;
    scene_ids?: number[];
}

export interface IntegrityRunResult {
    mode: IntegrityMode;
    scope: IntegrityScope;
    targets: number;
    submitted: number;
    errors: number;
}
