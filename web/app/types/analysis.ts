// Analyses of the stored fingerprints (docs/TRACKLISTS.md): state, library run, settings.

export type AnalysisKind = 'tracklists';

export type AnalysisRunStatus = 'running' | 'paused' | 'cancelled' | 'completed';
export type AnalysisRunScope = 'missing' | 'all';
export type AnalysisRunAction = 'pause' | 'resume' | 'cancel';

export interface AnalysisRun {
    status: AnalysisRunStatus;
    scope: AnalysisRunScope;
    total: number;
    processed: number;
    active_ms: number;
    message: string;
    started_at: string;
    updated_at: string;
    finished_at: string | null;
}

export interface AnalysisStatus {
    available: boolean;
    reason?: string;
    counts: { total: number; done: number; pending: number; failed: number };
    run: AnalysisRun | null;
}

/** A number or switch of the settings form of an analysis. */
export interface AnalysisField<T> {
    key: keyof T & string;
    label: string;
    help: string;
    type: 'number' | 'toggle' | 'text';
    min?: number;
    max?: number;
    step?: number;
    unit?: string;
    /** Value shown = stored value times this (0.85 as 85 %) */
    scale?: number;
}

export interface AnalysisFieldGroup<T> {
    title: string;
    fields: AnalysisField<T>[];
}
