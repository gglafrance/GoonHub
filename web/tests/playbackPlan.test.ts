import { describe, expect, test } from 'bun:test';
import {
    conversionBaseUrl,
    conversionEndedEarly,
    conversionFailureAction,
    effectivePlayback,
    isDecodeError,
    needsConversion,
    preflightOutcome,
    transcodeStartUrl,
    usesHevcPlan,
} from '../app/utils/playbackPlan';
import type { ScenePlayback } from '../app/types/scene';

const hevcRemux: ScenePlayback = { mode: 'transcode', transcode_enabled: true, hevc_mode: 'remux' };
const direct: ScenePlayback = { mode: 'direct', transcode_enabled: true };

describe('playback plan', () => {
    test('the HEVC mode applies only when the browser decodes HEVC and it did not fail', () => {
        expect(usesHevcPlan(hevcRemux, false, true)).toBe(true);
        expect(usesHevcPlan(hevcRemux, true, true)).toBe(false);
        expect(usesHevcPlan(hevcRemux, false, false)).toBe(false);
        expect(usesHevcPlan(direct, false, true)).toBe(false);
        expect(usesHevcPlan(null, false, true)).toBe(false);
    });

    test('effective playback', () => {
        expect(effectivePlayback(hevcRemux, true)?.mode).toBe('remux');
        expect(effectivePlayback(hevcRemux, false)?.mode).toBe('transcode');
        expect(effectivePlayback(direct, true)).toBe(direct);
        expect(effectivePlayback(undefined, true)).toBeUndefined();
    });

    test('conversion needed for anything but direct, with an endpoint', () => {
        expect(needsConversion(hevcRemux, true)).toBe(true);
        expect(needsConversion(hevcRemux, false)).toBe(false);
        expect(needsConversion(direct, true)).toBe(false);
        expect(needsConversion(null, true)).toBe(false);
    });
});

describe('conversion URLs', () => {
    test('session, forced transcode and HEVC', () => {
        expect(conversionBaseUrl('/t', 'abc', { forceTranscode: false, hevc: false })).toBe(
            '/t?sid=abc',
        );
        expect(conversionBaseUrl('/t?x=1', 'abc', { forceTranscode: true, hevc: true })).toBe(
            '/t?x=1&sid=abc&mode=transcode&hevc=1',
        );
    });

    test('start position', () => {
        expect(transcodeStartUrl('/t?sid=a', 0)).toBe('/t?sid=a');
        expect(transcodeStartUrl('/t?sid=a', 12.5)).toBe('/t?sid=a&start=12.500');
        expect(transcodeStartUrl('/t', 3)).toBe('/t?start=3.000');
    });
});

describe('failures', () => {
    test('preflight', () => {
        expect(preflightOutcome(200)).toBe('play');
        expect(preflightOutcome(503)).toBe('limit');
        expect(preflightOutcome(403)).toBe('disabled');
        expect(preflightOutcome(0)).toBe('play');
    });

    test('a failed stream', () => {
        const base = { forceTranscode: false, mode: 'transcode', msSinceLastRetry: 60000 };
        expect(conversionFailureAction(503, base)).toBe('limit');
        expect(conversionFailureAction(403, base)).toBe('disabled');
        expect(conversionFailureAction(200, { ...base, mode: 'remux' })).toBe('retranscode');
        expect(conversionFailureAction(200, { ...base, mode: 'remux', forceTranscode: true })).toBe(
            'retry',
        );
        expect(conversionFailureAction(200, base)).toBe('retry');
        expect(conversionFailureAction(200, { ...base, msSinceLastRetry: 1000 })).toBe('failed');
        expect(conversionFailureAction(500, base)).toBe('failed');
    });

    test('early end and decode errors', () => {
        expect(conversionEndedEarly(50, 100)).toBe(true);
        expect(conversionEndedEarly(97, 100)).toBe(false);
        expect(conversionEndedEarly(50, 0)).toBe(false);
        expect(isDecodeError(3)).toBe(true);
        expect(isDecodeError(4)).toBe(true);
        expect(isDecodeError(2)).toBe(false);
    });
});
