// How a scene is played in this browser: the original as is, or through the on-the-fly
// conversion endpoint (remux or transcode, HEVC handled without re-encoding when the browser
// decodes it). Shared by the video.js player (composables/useTranscodePlayback.ts) and the
// plain <video> tiles of the mosaic (composables/useMosaicPlayback.ts), so both pick the same
// source and fall back the same way. Pure functions, tested in tests/playbackPlan.test.ts.
import type { ScenePlayback } from '~/types/scene';

/** A conversion that ends this many seconds before the end of the scene broke off. */
export const PREMATURE_END_MARGIN_S = 5;

/** A transient conversion failure is restarted automatically at most once per this delay. */
export const AUTO_RETRY_INTERVAL_MS = 15000;

let hevcSupport: boolean | null = null;

/**
 * Whether this browser decodes HEVC in MP4 (Safari, Chrome and Edge with hardware support).
 * Then HEVC scenes play without re-encoding: directly, or remuxed from other containers.
 */
export function browserPlaysHevc(): boolean {
    if (hevcSupport !== null) return hevcSupport;
    hevcSupport = false;
    try {
        // Main profile, level 4 (1080p); hvc1 is the tag the remux uses
        const type = 'video/mp4; codecs="hvc1.1.6.L120.90"';
        const mse = typeof MediaSource !== 'undefined' && MediaSource.isTypeSupported(type);
        hevcSupport = mse || document.createElement('video').canPlayType(type) === 'probably';
    } catch {
        hevcSupport = false;
    }
    return hevcSupport;
}

/** The URL of a conversion stream starting at `start` seconds of the scene. */
export function transcodeStartUrl(baseUrl: string, start: number): string {
    if (start <= 0) return baseUrl;
    return `${baseUrl}${baseUrl.includes('?') ? '&' : '?'}start=${start.toFixed(3)}`;
}

/** Whether the HEVC plan applies: the scene has one, it did not fail, the browser decodes HEVC. */
export function usesHevcPlan(
    playback: ScenePlayback | null | undefined,
    hevcFailed: boolean,
    hevcDecodable: boolean,
): boolean {
    return !!playback?.hevc_mode && !hevcFailed && hevcDecodable;
}

/** The playback plan for this browser: the HEVC mode when it applies. */
export function effectivePlayback(
    playback: ScenePlayback | null | undefined,
    hevc: boolean,
): ScenePlayback | null | undefined {
    if (playback?.hevc_mode && hevc) return { ...playback, mode: playback.hevc_mode };
    return playback;
}

/** Whether the plan needs the conversion endpoint (and there is one). */
export function needsConversion(
    playback: ScenePlayback | null | undefined,
    hasTranscodeUrl: boolean,
): boolean {
    return !!playback && playback.mode !== 'direct' && hasTranscodeUrl;
}

/**
 * Base URL of the conversion of a player: its session id (the server replaces the conversion
 * of the same player on seek), a forced re-encode, the HEVC plan.
 */
export function conversionBaseUrl(
    transcodeUrl: string,
    sessionId: string,
    opts: { forceTranscode: boolean; hevc: boolean },
): string {
    const params = `sid=${sessionId}${opts.forceTranscode ? '&mode=transcode' : ''}${opts.hevc ? '&hevc=1' : ''}`;
    return `${transcodeUrl}${transcodeUrl.includes('?') ? '&' : '?'}${params}`;
}

/** A random id for the conversion session of one player. */
export function newPlaybackSessionId(): string {
    return Math.random().toString(36).slice(2, 12);
}

/** Whether a conversion that ended at `reached` stopped well before the end of the scene. */
export function conversionEndedEarly(reached: number, duration: number): boolean {
    return duration > 0 && reached < duration - PREMATURE_END_MARGIN_S;
}

/** What to do after the preflight (HEAD) of a conversion: its HTTP status. */
export type PreflightOutcome = 'play' | 'limit' | 'disabled';

export function preflightOutcome(status: number): PreflightOutcome {
    if (status === 503) return 'limit';
    if (status === 403) return 'disabled';
    return 'play';
}

/**
 * What to do when a conversion stream failed in the browser, from the status of a HEAD on it:
 * - limit / disabled: show the notice;
 * - retranscode: the remux (copied streams) can't be packaged, re-encode instead;
 * - retry: transient failure (e.g. the browser lost the stream), start again where it was;
 * - failed: show the failure.
 */
export type ConversionFailureAction = 'limit' | 'disabled' | 'retranscode' | 'retry' | 'failed';

export function conversionFailureAction(
    status: number,
    state: { forceTranscode: boolean; mode: string | null; msSinceLastRetry: number },
): ConversionFailureAction {
    if (status === 503) return 'limit';
    if (status === 403) return 'disabled';
    if (status === 200 && !state.forceTranscode && state.mode === 'remux') return 'retranscode';
    if (status === 200 && state.msSinceLastRetry > AUTO_RETRY_INTERVAL_MS) return 'retry';
    return 'failed';
}

/** Media error codes the conversion can work around: 3 decode error, 4 source not supported. */
export function isDecodeError(code: number): boolean {
    return code === 3 || code === 4;
}

/**
 * Asks the server (HEAD) whether a conversion slot is free and where the stream really starts
 * (a remux can only start on a keyframe, up to a few seconds before `start`). Status 0: the
 * request failed.
 */
export async function probeConversion(
    url: string,
    start: number,
): Promise<{ status: number; start: number }> {
    try {
        const res = await fetch(url, { method: 'HEAD', credentials: 'include' });
        const realStart = Number.parseFloat(res.headers.get('X-Transcode-Start') ?? '');
        return { status: res.status, start: Number.isFinite(realStart) ? realStart : start };
    } catch {
        return { status: 0, start };
    }
}
