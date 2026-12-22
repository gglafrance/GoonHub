// Pure helpers of the fingerprint analyses (Settings > Tracklists).
// Unit tested in web/tests/tracklist.test.ts.
import type {
    AnalysisField,
    AnalysisFieldGroup,
    AnalysisRun,
    AnalysisStatus,
} from '~/types/analysis';
import type { TracklistSettings } from '~/types/tracklist';

export function runProgress(run: Pick<AnalysisRun, 'processed' | 'total'>): number {
    if (run.total <= 0) return 100;
    return Math.min(100, Math.floor((run.processed / run.total) * 100));
}

/** Seconds left at the speed so far, null before there is one. Pauses are not counted. */
export function runSecondsLeft(run: AnalysisRun): number | null {
    if (run.processed <= 0 || run.active_ms <= 0) return null;
    const left = Math.max(0, run.total - run.processed);
    return Math.round((run.active_ms / run.processed / 1000) * left);
}

export function durationText(seconds: number): string {
    if (seconds < 60) return 'less than a minute';
    const minutes = Math.round(seconds / 60);
    if (minutes < 60) return `${minutes} min`;
    return `${Math.floor(minutes / 60)} h ${String(minutes % 60).padStart(2, '0')}`;
}

export function runInProgress(run: AnalysisRun | null): boolean {
    return run?.status === 'running' || run?.status === 'paused';
}

/** Scenes a "missing" run would analyze. */
export function missingScenes(status: AnalysisStatus): number {
    return Math.max(0, status.counts.total - status.counts.done);
}

/**
 * Most of the library was never analyzed and nothing is doing it: the tracklists are missing
 * without anybody noticing.
 */
export function libraryNotAnalyzed(status: AnalysisStatus): boolean {
    return !runInProgress(status.run) && missingScenes(status) * 2 > status.counts.total;
}

// About an hour and a half for 95 000 videos with the default load (docs/TRACKLISTS.md, "Cost")
const RUN_SECONDS_PER_SCENE = 5400 / 95000;

/** Rough duration of a run over some videos, pauses included. */
export function expectedRunSeconds(scenes: number): number {
    return scenes * RUN_SECONDS_PER_SCENE;
}

/** Value of a field as typed: numbers scaled back, null when it is not a number in range. */
export function parseAnalysisField(
    field: Pick<AnalysisField<never>, 'min' | 'max' | 'scale'>,
    typed: string | number,
): number | null {
    if (String(typed).trim() === '') return null;
    const shown = Number(typed);
    if (!Number.isFinite(shown)) return null;
    if (field.min !== undefined && shown < field.min) return null;
    if (field.max !== undefined && shown > field.max) return null;
    return shown / (field.scale ?? 1);
}

export function shownAnalysisValue(field: Pick<AnalysisField<never>, 'scale'>, value: number) {
    return Math.round(value * (field.scale ?? 1) * 1000) / 1000;
}

const number = <T>(
    key: keyof T & string,
    label: string,
    help: string,
    [min, max, step]: [number, number, number],
    unit?: string,
    scale?: number,
): AnalysisField<T> => ({ key, label, help, type: 'number', min, max, step, unit, scale });

const toggle = <T>(key: keyof T & string, label: string, help: string): AnalysisField<T> => ({
    key,
    label,
    help,
    type: 'toggle',
});

/** Settings of the load of a library run, the same for every analysis. */
export function loadFields<
    T extends { batch_hashes: number; clickhouse_threads: number; pause_ms: number },
>(): AnalysisFieldGroup<T> {
    return {
        title: 'Load of the analysis',
        fields: [
            number<T>(
                'batch_hashes',
                'Fingerprint items per batch',
                'Each batch reads most of the index once: bigger batches make a library run shorter, and use more memory',
                [10000, 2000000, 10000],
            ),
            number<T>(
                'clickhouse_threads',
                'ClickHouse threads',
                'Processor cores a query may use',
                [1, 32, 1],
            ),
            number<T>(
                'pause_ms',
                'Pause between two batches',
                'Raise it to leave more room for the rest of the server',
                [0, 600000, 100],
                'ms',
            ),
        ],
    };
}

export const TRACKLIST_FIELDS: AnalysisFieldGroup<TracklistSettings>[] = [
    {
        title: 'Tracklists',
        fields: [
            toggle('enabled', 'Tracklists', 'Show tracklists on the watch page and analyze videos'),
            toggle(
                'analyze_new',
                'Analyze new videos',
                'As soon as the fingerprint of a video completes. The rest of the library is only analyzed when you start it',
            ),
            {
                key: 'marker_label',
                type: 'text',
                label: 'Label of the created markers',
                help: 'Markers created from a tracklist get this label when it exists or the user may create it. Empty: no label',
            },
        ],
    },
    {
        title: 'Detection',
        fields: [
            toggle('audio_enabled', 'Compare the sound', 'Precise to about half a second'),
            toggle(
                'visual_enabled',
                'Compare the picture',
                'Finds excerpts whose sound was replaced. Precise to about 2 seconds',
            ),
            number(
                'min_audio_seconds',
                'Shortest excerpt by sound',
                'Shorter ones are ignored',
                [4, 120, 0.5],
                's',
            ),
            number(
                'min_visual_seconds',
                'Shortest excerpt by picture',
                'Shorter ones are ignored',
                [6, 300, 1],
                's',
            ),
            number(
                'audio_max_bit_error',
                'Sound tolerance',
                'Different bits out of 32. Higher finds more altered excerpts, and more wrong ones',
                [1, 12, 0.5],
                'bits',
            ),
            number(
                'visual_max_distance',
                'Picture tolerance',
                'Different bits out of 64',
                [1, 16, 1],
                'bits',
            ),
            number(
                'max_hash_scenes',
                'Ignore sounds present in more than',
                'Music and jingles used everywhere say nothing about where a part comes from',
                [2, 100, 1],
                'videos',
            ),
            number(
                'copy_coverage',
                'Same video from',
                'Two videos sharing this much of both are copies: one is shown with its copies',
                [50, 100, 1],
                '%',
                100,
            ),
        ],
    },
    loadFields<TracklistSettings>(),
];
