import type { PlaybackNotice, ScenePlayback, ScenePlaybackMode } from '~/types/scene';
import type { MosaicRange } from '~/utils/mosaic';

// Seeks of a conversion restart its stream: a series of seeks (repeated keys, a drag) is
// debounced, the last one wins (same delay as the main player).
const SEEK_DEBOUNCE_MS = 350;

interface MosaicPlaybackOptions {
    sceneId: () => number;
    /** How the browser can play the file (scene detail `playback`) */
    playback: () => ScenePlayback | null | undefined;
    /** Scene duration in seconds (0: unknown) */
    duration: () => number;
    /** Range a marker tile loops over (null: the whole scene loops) */
    range: () => MosaicRange | null;
    /**
     * Called at the end of the scene, which then does not loop (TV channels): what comes next is
     * up to the caller
     */
    onEnded?: () => void;
    /**
     * Called when the range was played to its end, which then does not loop by itself (viewer of
     * a tier list)
     */
    onRangeEnd?: () => void;
    /** The browser refused to start the playback with sound (autoplay policy) */
    onBlocked?: () => void;
}

/**
 * Playback of one mosaic tile in a plain <video> element (docs/MOSAIC.md). The source is chosen
 * like the main player does (utils/playbackPlan.ts, shared with useTranscodePlayback): the
 * original when the browser plays it, else the on-the-fly conversion (remux or transcode, HEVC
 * kept when the browser decodes it), with the same fallbacks (decode error of the original:
 * re-encode; failed remux: re-encode; HEVC without decoder: the plan of browsers without HEVC;
 * slots busy or conversion off: a notice).
 *
 * A conversion stream starts at the requested position: the time of the tile is the start of
 * the stream plus the element time, and seeks reload the stream. A tile loops its range (a
 * marker) or its scene. No animation frame loop: the time follows `timeupdate`.
 */
export const useMosaicPlayback = (
    video: Ref<HTMLVideoElement | null>,
    options: MosaicPlaybackOptions,
) => {
    const sessionId = newPlaybackSessionId();

    const mode = ref<ScenePlaybackMode | null>(null);
    const notice = ref<PlaybackNotice | null>(null);
    /** Position in the scene, seconds */
    const time = ref(0);
    const paused = ref(true);
    const buffering = ref(false);

    // Position in the scene where the current conversion stream starts
    let offset = 0;
    let forceTranscode = false;
    let hevcFailed = false;
    let lastAutoRetry = 0;
    let loadToken = 0;
    let seekTimer: ReturnType<typeof setTimeout> | null = null;
    let pendingSeek: number | null = null;
    let lastSeekAt = 0;
    // Direct play: where to go once the metadata is known
    let startAt = 0;
    // Whether the tile should be playing (kept through reloads)
    let wantPlay = false;

    const converting = () => mode.value === 'remux' || mode.value === 'transcode';
    const streamUrl = () => `/api/v1/scenes/${options.sceneId()}/stream`;
    const transcodeUrl = () => `/api/v1/scenes/${options.sceneId()}/transcode`;
    const usesHevc = () => usesHevcPlan(options.playback(), hevcFailed, browserPlaysHevc());
    const plan = () => effectivePlayback(options.playback(), usesHevc());
    const baseUrl = () =>
        conversionBaseUrl(transcodeUrl(), sessionId, { forceTranscode, hevc: usesHevc() });

    const clearSeekTimer = () => {
        if (seekTimer) {
            clearTimeout(seekTimer);
            seekTimer = null;
        }
    };

    // Changing the source stops the element without a pause event: read its state back
    const syncPaused = () => {
        paused.value = video.value?.paused ?? true;
        if (paused.value) buffering.value = false;
    };

    const showDisabled = (reason?: string) => {
        video.value?.pause();
        notice.value = { kind: 'disabled', reason };
        mode.value = null;
        syncPaused();
    };

    const startPlaying = () => {
        const el = video.value;
        if (!el || !wantPlay) return;
        el.play()?.catch((e: unknown) => {
            if ((e as { name?: string } | null)?.name === 'NotAllowedError') options.onBlocked?.();
        });
    };

    const loadTranscode = async (start: number) => {
        const el = video.value;
        if (!el) return;
        clearSeekTimer();
        notice.value = null;
        const token = ++loadToken;
        mode.value = forceTranscode ? 'transcode' : (plan()?.mode ?? 'transcode');
        pendingSeek = start;
        time.value = start;
        const url = baseUrl();
        const check = await probeConversion(transcodeStartUrl(url, start), start);
        if (token !== loadToken || video.value !== el) return;
        const outcome = preflightOutcome(check.status);
        if (outcome === 'limit') {
            pendingSeek = null;
            el.pause();
            notice.value = { kind: 'limit' };
            syncPaused();
            return;
        }
        if (outcome === 'disabled') {
            showDisabled(options.playback()?.reason);
            return;
        }
        offset = check.start;
        pendingSeek = null;
        el.loop = false;
        el.src = transcodeStartUrl(url, check.start);
        startPlaying();
    };

    const loadDirect = (start: number) => {
        const el = video.value;
        if (!el) return;
        mode.value = 'direct';
        offset = 0;
        startAt = start;
        time.value = start;
        // A scene loops by itself; a range is looped by the time handler
        el.loop = !options.range() && !options.onEnded;
        el.src = streamUrl();
        startPlaying();
    };

    /** Loads the scene at `start` (seconds of the scene). */
    const load = (start: number, play: boolean) => {
        const el = video.value;
        if (!el) return;
        clearSeekTimer();
        loadToken++;
        forceTranscode = false;
        notice.value = null;
        wantPlay = play;
        const playback = plan();
        if (needsConversion(playback, true)) {
            if (!playback!.transcode_enabled) {
                showDisabled(playback!.reason);
                return;
            }
            void loadTranscode(start);
            return;
        }
        loadDirect(start);
    };

    const runPendingSeek = () => {
        seekTimer = null;
        if (pendingSeek === null) return;
        void loadTranscode(pendingSeek);
    };

    /** Seeks to `target` (seconds of the scene, kept inside the tile bounds). */
    const seek = (target: number) => {
        const el = video.value;
        if (!el || notice.value) return;
        const t = clampSeek(target, options.range(), options.duration());
        time.value = t;
        if (!converting()) {
            if (el.readyState >= 1) el.currentTime = t;
            else startAt = t;
            return;
        }
        pendingSeek = t;
        clearSeekTimer();
        const now = Date.now();
        const burst = now - lastSeekAt < SEEK_DEBOUNCE_MS;
        lastSeekAt = now;
        seekTimer = setTimeout(runPendingSeek, burst ? SEEK_DEBOUNCE_MS : 0);
    };

    const seekBy = (delta: number) => seek((pendingSeek ?? time.value) + delta);

    const play = () => {
        wantPlay = true;
        if (notice.value?.kind === 'limit' || notice.value?.kind === 'failed') {
            retry();
            return;
        }
        startPlaying();
    };

    const pause = () => {
        wantPlay = false;
        video.value?.pause();
    };

    const toggle = () => (paused.value ? play() : pause());

    // Loads the tile again where it was (after a notice)
    const retry = () => {
        wantPlay = true;
        notice.value = null;
        if (mode.value === 'direct') loadDirect(time.value);
        else void loadTranscode(time.value);
    };

    // HEVC played without re-encoding failed: the plan of browsers without HEVC from there.
    // Returns false when HEVC was not in use.
    const hevcFallback = (at: number) => {
        if (!usesHevc() || forceTranscode) return false;
        hevcFailed = true;
        const playback = plan();
        if (playback && !playback.transcode_enabled && playback.mode !== 'direct') {
            video.value?.pause();
            showDisabled(playback.reason);
            return true;
        }
        if (playback?.mode === 'direct') forceTranscode = true;
        void loadTranscode(at);
        return true;
    };

    // A conversion that broke off: a remux is tried once more as a full transcode
    const conversionFailed = (at: number) => {
        video.value?.pause();
        if (!forceTranscode && mode.value === 'remux') {
            forceTranscode = true;
            void loadTranscode(at);
            return;
        }
        notice.value = { kind: 'failed' };
        syncPaused();
    };

    const diagnose = async (start: number) => {
        const token = loadToken;
        const check = await probeConversion(transcodeStartUrl(baseUrl(), start), start);
        // Something else was loaded meanwhile (seek, other scene, tile removed)
        if (token !== loadToken) return;
        const action = conversionFailureAction(check.status, {
            forceTranscode,
            mode: mode.value,
            msSinceLastRetry: Date.now() - lastAutoRetry,
        });
        if (action === 'disabled') showDisabled(options.playback()?.reason);
        else if (action === 'retranscode') conversionFailed(start);
        else if (action === 'retry') {
            lastAutoRetry = Date.now();
            void loadTranscode(start);
        } else {
            notice.value = { kind: action === 'limit' ? 'limit' : 'failed' };
            syncPaused();
        }
    };

    const onError = () => {
        const el = video.value;
        // An error of an element whose source was removed (unmount): nothing to do
        if (!el || !el.getAttribute('src')) return;
        const code = el.error?.code ?? 0;
        const at = pendingSeek ?? time.value;
        if (isDecodeError(code) && hevcFallback(at)) return;
        if (mode.value === 'direct') {
            if (!isDecodeError(code)) {
                notice.value = { kind: 'failed' };
                syncPaused();
                return;
            }
            const playback = options.playback();
            if (playback && !playback.transcode_enabled) {
                showDisabled('Your browser could not play this file');
                return;
            }
            // The stored codecs looked fine but the browser can't decode the file
            forceTranscode = true;
            void loadTranscode(at);
            return;
        }
        if (converting()) {
            el.pause();
            void diagnose(at);
        }
    };

    const onLoadedMetadata = () => {
        const el = video.value;
        if (!el) return;
        // A browser without the decoder for this HEVC profile may play the sound only
        if (usesHevc() && !forceTranscode && el.videoWidth === 0) {
            hevcFallback(time.value);
            return;
        }
        if (mode.value === 'direct' && startAt > 0) {
            el.currentTime = startAt;
            startAt = 0;
        }
    };

    const onTimeUpdate = () => {
        const el = video.value;
        if (!el || pendingSeek !== null) return;
        const t = offset + el.currentTime;
        time.value = t;
        const range = options.range();
        // A marker loops over its range
        if (!range || t < range.end) return;
        if (options.onRangeEnd) options.onRangeEnd();
        else seek(range.start);
    };

    const onEnded = () => {
        const el = video.value;
        if (!el) return;
        const range = options.range();
        if (converting()) {
            const reached = offset + el.currentTime;
            if (!range && conversionEndedEarly(reached, options.duration())) {
                conversionFailed(reached);
                return;
            }
            if (options.onEnded) {
                options.onEnded();
                return;
            }
            void loadTranscode(range?.start ?? 0);
            return;
        }
        if (options.onEnded) {
            options.onEnded();
            return;
        }
        // Direct play of a range ending with the scene
        if (range) seek(range.start);
        startPlaying();
    };

    const onPlay = () => {
        paused.value = false;
    };
    const onPause = () => {
        paused.value = true;
    };
    const onWaiting = () => {
        buffering.value = true;
    };
    const onPlaying = () => {
        buffering.value = false;
        paused.value = false;
    };

    const listeners: [string, () => void][] = [
        ['error', onError],
        ['loadedmetadata', onLoadedMetadata],
        ['timeupdate', onTimeUpdate],
        ['ended', onEnded],
        ['play', onPlay],
        ['pause', onPause],
        ['waiting', onWaiting],
        ['playing', onPlaying],
        ['canplay', () => (buffering.value = false)],
    ];

    watch(
        video,
        (el, old) => {
            for (const [name, fn] of listeners) old?.removeEventListener(name, fn);
            for (const [name, fn] of listeners) el?.addEventListener(name, fn);
        },
        { immediate: true },
    );

    /** Stops the stream (aborts the download and the conversion on the server). */
    const unload = () => {
        clearSeekTimer();
        loadToken++;
        const el = video.value;
        if (!el) return;
        el.pause();
        el.removeAttribute('src');
        el.load();
    };

    onBeforeUnmount(() => {
        unload();
        const el = video.value;
        for (const [name, fn] of listeners) el?.removeEventListener(name, fn);
    });

    return {
        mode,
        notice,
        time,
        paused,
        buffering,
        load,
        seek,
        seekBy,
        play,
        pause,
        toggle,
        retry,
        unload,
    };
};
