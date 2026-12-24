import videojs from 'video.js';
import type { PlaybackNotice, ScenePlayback, ScenePlaybackMode } from '~/types/scene';
import { MseSession, mseAvailable, type MseStreamEnd } from '~/utils/mseConversion';

type Player = ReturnType<typeof videojs>;

// Source type of a stream converted on the fly. The middleware below turns it into a plain
// video/mp4 source and hides the start offset of the stream from the rest of the player.
const TRANSCODE_MIME = 'video/x-goonhub-transcode';

// A seek outside the loaded data restarts the stream (and possibly ffmpeg): a single seek
// (click, key press) loads at once, but seeks while dragging the progress bar or in a quick
// series (repeated arrow keys) are debounced, the last one wins.
const SEEK_DEBOUNCE_MS = 350;

// localStorage key turning off the playback through Media Source Extensions ("off"): the
// element then loads each stream itself (every seek reloads it, at a keyframe for a remux)
const MSE_STORAGE_KEY = 'goonhub:conversion-mse';

interface TranscodeSource {
    src: string;
    type: string;
    goonhubStart?: number;
    // blob: URL of the MediaSource playing the conversion (playback through MSE)
    goonhubMse?: string;
}

interface TimeRangesLike {
    length: number;
    start: (i: number) => number;
    end: (i: number) => number;
}

interface TechLike {
    currentTime: () => number;
    setCurrentTime: (time: number) => void;
}

// Per player state read by the middleware.
interface TranscodeController {
    baseUrl: string;
    // position in the scene of the start of the current stream
    offset: number;
    // scene duration in seconds (0: unknown)
    duration: number;
    // seek waiting for its reload (shown as the current time meanwhile)
    pendingSeek: number | null;
    tech: TechLike | null;
    // the next seek of the tech is dropped (the stream is replaced instead)
    skipTechSeek: boolean;
    // played through Media Source Extensions: the element has the scene timeline and seeks
    // itself (the player loads the streams it needs on "seeking")
    mse: boolean;
    requestSeek: (time: number) => void;
}

// Video.js typings miss the getter form of hasStarted() and scrubbing(), and error(null)
// (clears the error)
interface PlayerStateApi {
    hasStarted: (request?: boolean) => boolean;
    scrubbing: () => boolean;
    error: (err?: null) => unknown;
}
const playerState = (p: Player) => p as unknown as PlayerStateApi;

const controllers = new WeakMap<Player, TranscodeController>();

let middlewareRegistered = false;

const createTimeRanges = (ranges: number[][]) =>
    (videojs.time.createTimeRanges as unknown as (r: number[][]) => TimeRangesLike)(ranges);

// The stream of a conversion starts at the requested position (0 for the browser), so the
// middleware adds the offset to the time and duration the player sees, and turns seeks into
// a reload of the stream at the new position.
const registerMiddleware = () => {
    if (middlewareRegistered) return;
    middlewareRegistered = true;

    videojs.use(TRANSCODE_MIME, (player: Player) => {
        const ctl = () => controllers.get(player);
        return {
            setSource(src: TranscodeSource, next: (err: unknown, src?: unknown) => void) {
                const c = ctl();
                if (!c) {
                    next(new Error('No transcode controller'));
                    return;
                }
                c.pendingSeek = null;
                c.skipTechSeek = false;
                if (src.goonhubMse) {
                    c.mse = true;
                    c.offset = 0;
                    next(null, { src: src.goonhubMse, type: 'video/mp4' });
                    return;
                }
                c.mse = false;
                c.offset = Math.max(0, Number(src.goonhubStart) || 0);
                next(null, { src: transcodeStartUrl(c.baseUrl, c.offset), type: 'video/mp4' });
            },
            setTech(tech: TechLike) {
                const c = ctl();
                if (!c || c.tech === tech) return;
                c.tech = tech;
                // Middleware setters can't cancel a seek: drop it at the tech. Any seek on the
                // stream (even inside the buffered data) makes the browser request it again
                // from its first byte, since it can't be fetched by range.
                const setCurrentTime = tech.setCurrentTime.bind(tech);
                tech.setCurrentTime = (time: number) => {
                    const current = ctl();
                    if (current?.skipTechSeek) {
                        current.skipTechSeek = false;
                        return;
                    }
                    setCurrentTime(time);
                };
            },
            currentTime(time: number) {
                const c = ctl();
                // (through MSE the element is already at the position asked, loaded or not)
                if (!c || c.mse) return time;
                return c.pendingSeek ?? time + c.offset;
            },
            duration(duration: number) {
                const c = ctl();
                if (!c) return duration;
                if (c.duration > 0) return c.duration;
                return Number.isFinite(duration) ? duration + c.offset : duration;
            },
            buffered(ranges: TimeRangesLike) {
                const c = ctl();
                if (!c || !ranges) return ranges;
                const shifted: number[][] = [];
                for (let i = 0; i < ranges.length; i++) {
                    shifted.push([ranges.start(i) + c.offset, ranges.end(i) + c.offset]);
                }
                return createTimeRanges(shifted);
            },
            seekable(ranges: TimeRangesLike) {
                const c = ctl();
                if (!c || !(c.duration > 0)) return ranges;
                return createTimeRanges([[0, c.duration]]);
            },
            setCurrentTime(time: number) {
                const c = ctl();
                if (!c || c.mse) return time;
                // Seeks reload the stream at the new position
                c.requestSeek(time);
                c.skipTechSeek = true;
                return time - c.offset;
            },
        };
    });
};

interface UseTranscodePlaybackOptions {
    playback: () => ScenePlayback | null | undefined;
    transcodeUrl: () => string | undefined;
    duration: () => number;
    loop: () => boolean;
}

// Plays the scenes browsers can't play through the on-the-fly conversion endpoint, and
// falls back to it when the browser fails on a file considered playable.
export const useTranscodePlayback = (
    player: Ref<Player | null>,
    options: UseTranscodePlaybackOptions,
) => {
    // Random id of this player: the server replaces the conversion of the same player on seek
    const sessionId = newPlaybackSessionId();

    // Mode of the current source (null: nothing playable loaded)
    const mode = ref<ScenePlaybackMode | null>(null);
    const notice = ref<PlaybackNotice | null>(null);
    const active = computed(() => mode.value === 'remux' || mode.value === 'transcode');

    let controller: TranscodeController | null = null;
    let forceTranscode = false;
    // HEVC played without re-encoding failed (decoder missing for this profile): use the
    // plan of browsers without HEVC from now on
    let hevcFailed = false;
    let seekTimer: ReturnType<typeof setTimeout> | null = null;
    let lastSeekAt = 0;
    let lastTime = 0;
    let lastAutoRetry = 0;
    // Playback through Media Source Extensions (the session of the current conversion),
    // and whether it failed for this scene (codecs the browser refuses in MSE)
    let mse: MseSession | null = null;
    let mseBlocked = false;
    // Where the last stream stopped before the end of the scene (ffmpeg failed there): a
    // failure once the playback gets there
    let mseEarlyEnd: number | null = null;

    const usesMse = () => {
        if (mseBlocked || !mseAvailable()) return false;
        try {
            return localStorage.getItem(MSE_STORAGE_KEY) !== 'off';
        } catch {
            return true;
        }
    };

    const dropMse = () => {
        mse?.destroy();
        mse = null;
        mseEarlyEnd = null;
        if (controller) controller.mse = false;
    };

    // Whether the HEVC plan is used (the scene has one and the browser decodes HEVC)
    const usesHevc = () => usesHevcPlan(options.playback(), hevcFailed, browserPlaysHevc());

    // The playback plan for this browser
    const playbackPlan = (): ScenePlayback | null | undefined =>
        effectivePlayback(options.playback(), usesHevc());

    const needsConversionNow = (playback: ScenePlayback | null | undefined) =>
        needsConversion(playback, !!options.transcodeUrl());

    // Whether the original can be loaded as is (computed before the player exists, so that the
    // <source> of a file that needs a conversion is never downloaded)
    const startsDirect = !needsConversionNow(playbackPlan());

    const baseUrl = () =>
        conversionBaseUrl(options.transcodeUrl() ?? '', sessionId, {
            forceTranscode,
            hevc: usesHevc(),
        });

    const clearSeekTimer = () => {
        if (seekTimer) {
            clearTimeout(seekTimer);
            seekTimer = null;
        }
    };

    // Video.js normally autoplays on every loadstart: not wanted when reloading a paused
    // conversion. Also keeps the "started" state so the poster does not come back.
    const keepStateOnReload = (p: Player, wasPaused: boolean) => {
        const started = playerState(p).hasStarted();
        const opts = (p as unknown as { options_: { autoplay: unknown } }).options_;
        p.one('loadstart', () => {
            if (started) p.hasStarted(true);
            if (wasPaused && opts.autoplay) {
                const saved = opts.autoplay;
                opts.autoplay = false;
                setTimeout(() => {
                    opts.autoplay = saved;
                }, 0);
            }
        });
    };

    // Asks the server (HEAD) whether a conversion slot is free and where the stream really
    // starts (a remux can only start on a keyframe, up to a few seconds before).
    const preflight = (start: number) =>
        probeConversion(controller ? transcodeStartUrl(controller.baseUrl, start) : '', start);

    let loadToken = 0;

    const loadTranscode = async (start: number, play: boolean) => {
        const p = player.value;
        if (!p || !controller) return;
        clearSeekTimer();
        notice.value = null;
        const token = ++loadToken;
        controller.baseUrl = baseUrl();
        controller.duration = options.duration();
        lastTime = start;
        mode.value = forceTranscode ? 'transcode' : (playbackPlan()?.mode ?? 'transcode');
        if (active.value) controller.pendingSeek = start;

        const check = await preflight(start);
        // A newer load (seek, scene change) took over meanwhile
        if (token !== loadToken || player.value !== p || !controller) return;
        const outcome = preflightOutcome(check.status);
        if (outcome === 'limit') {
            controller.pendingSeek = null;
            p.pause();
            notice.value = { kind: 'limit' };
            return;
        }
        if (outcome === 'disabled') {
            p.pause();
            showDisabled(options.playback()?.reason);
            return;
        }

        if (usesMse()) {
            loadMse(p, check.start, start, play);
            return;
        }

        const rate = p.playbackRate() ?? 1;
        p.loop(false);
        keepStateOnReload(p, !play);
        p.one('loadedmetadata', () => {
            if (rate !== 1) p.playbackRate(rate);
        });
        lastTime = check.start;
        const source: TranscodeSource = {
            src: controller.baseUrl,
            type: TRANSCODE_MIME,
            goonhubStart: check.start,
        };
        p.src(source);
        if (play) p.play()?.catch(() => {});
    };

    // The <video> element of the player (the tech)
    const techVideo = (p: Player) => p.el()?.querySelector('video') ?? null;

    // Loads the stream starting at streamStart (where the server said it starts) for the
    // position target through MSE, in the session of this conversion (created when needed).
    const loadMse = (p: Player, streamStart: number, target: number, play: boolean) => {
        const c = controller!;
        c.pendingSeek = null;
        mseEarlyEnd = null;
        let session = mse;
        if (!session || !session.usable || session.baseUrl !== c.baseUrl) {
            mse?.destroy();
            session = new MseSession(c.baseUrl, c.duration, () => techVideo(p)?.currentTime ?? 0);
            mse = session;
            const created = session;
            const rate = p.playbackRate() ?? 1;
            keepStateOnReload(p, !play);
            p.one('loadedmetadata', () => {
                if (rate !== 1) p.playbackRate(rate);
            });
            // The element loops by itself: the seek to 0 loads the start when needed
            p.loop(options.loop());
            const source: TranscodeSource = {
                src: c.baseUrl,
                type: TRANSCODE_MIME,
                goonhubMse: created.url,
            };
            p.src(source);
            // Start position, once the source is attached (applied with the metadata)
            created.whenOpen().then(() => {
                const video = techVideo(p);
                if (mse === created && video) video.currentTime = target;
            });
        } else {
            const video = techVideo(p);
            if (video && Math.abs(video.currentTime - target) > 0.05) video.currentTime = target;
        }
        const running = session;
        session
            .stream(transcodeStartUrl(c.baseUrl, streamStart), streamStart, target)
            .then((end) => onMseStreamEnd(running, end, target, play));
        if (play) p.play()?.catch(() => {});
    };

    const onMseStreamEnd = (
        session: MseSession,
        end: MseStreamEnd,
        target: number,
        play: boolean,
    ) => {
        const p = player.value;
        if (session !== mse || !p) return;
        switch (end.kind) {
            case 'early':
                mseEarlyEnd = end.at;
                checkMseEarlyEnd();
                break;
            case 'failed':
                diagnose(p.currentTime() ?? target, play || !p.paused());
                break;
            case 'unsupported':
                // These codecs don't play through MSE here: let the element load the streams
                mseBlocked = true;
                dropMse();
                loadTranscode(p.currentTime() ?? target, play || !p.paused());
                break;
            default:
                // complete, replaced by another stream, or closed by a playback error
                break;
        }
    };

    // The playback reached where the conversion stopped early: it failed on this file
    const checkMseEarlyEnd = () => {
        const p = player.value;
        if (mseEarlyEnd === null || !p || !mse || mse.activeStream()) return;
        const at = mseEarlyEnd;
        if ((p.currentTime() ?? 0) < at - 1) return;
        mseEarlyEnd = null;
        conversionFailed(at);
    };

    // Playback through MSE: a seek outside the loaded data (and the stream being loaded)
    // loads a new stream there
    const onSeeking = () => {
        const p = player.value;
        if (!p || !controller?.mse || !mse) return;
        const time = techVideo(p)?.currentTime ?? p.currentTime() ?? 0;
        if (mse.covers(time)) {
            if (seekTimer) {
                clearSeekTimer();
                controller.pendingSeek = null;
            }
            return;
        }
        requestSeek(time);
    };

    const runPendingSeek = () => {
        seekTimer = null;
        const p = player.value;
        const time = controller?.pendingSeek;
        if (!p || time === null || time === undefined) return;
        loadTranscode(time, !p.paused());
    };

    const requestSeek = (time: number) => {
        if (!controller) return;
        controller.pendingSeek = time;
        clearSeekTimer();
        const p = player.value;
        const now = Date.now();
        const burst = now - lastSeekAt < SEEK_DEBOUNCE_MS;
        lastSeekAt = now;
        // Dragging the progress bar (a click on it counts as a short drag) or a series of
        // seeks: wait for the last one (the release of the bar flushes it, see below)
        const scrubbing = !!p && playerState(p).scrubbing();
        // Otherwise right away (after the current call: the middleware is still running)
        seekTimer = setTimeout(runPendingSeek, scrubbing || burst ? SEEK_DEBOUNCE_MS : 0);
    };

    // The release of the progress bar ends a drag (or a click on it): load the seek now
    // instead of waiting for the debounce. Video.js clears scrubbing in its own handler.
    const onPointerUp = () => {
        if (!seekTimer) return;
        setTimeout(() => {
            const p = player.value;
            if (!seekTimer || !p || playerState(p).scrubbing()) return;
            clearSeekTimer();
            runPendingSeek();
        }, 0);
    };

    const showDisabled = (reason?: string) => {
        notice.value = { kind: 'disabled', reason };
        mode.value = null;
    };

    // HEVC played without re-encoding failed: switch to the plan of browsers without HEVC
    // (a conversion) from where it was. Returns false when HEVC was not in use.
    const hevcFallback = (at: number) => {
        if (!usesHevc() || forceTranscode) return false;
        hevcFailed = true;
        const p = player.value;
        if (!p) return true;
        playerState(p).error(null);
        const playback = playbackPlan();
        if (playback && !playback.transcode_enabled && playback.mode !== 'direct') {
            p.pause();
            showDisabled(playback.reason);
            return true;
        }
        if (playback?.mode === 'direct') {
            // should not happen (the HEVC plan only differs for HEVC files): re-encode
            forceTranscode = true;
        }
        loadTranscode(at, true);
        return true;
    };

    // Call once the player exists.
    const attach = () => {
        const p = player.value;
        if (!p) return;
        registerMiddleware();
        controller = {
            baseUrl: baseUrl(),
            offset: 0,
            duration: options.duration(),
            pendingSeek: null,
            tech: null,
            skipTechSeek: false,
            mse: false,
            requestSeek,
        };
        controllers.set(p, controller);
        document.addEventListener('pointerup', onPointerUp, true);
        p.on('timeupdate', () => {
            lastTime = p.currentTime() ?? lastTime;
            checkMseEarlyEnd();
        });
        p.on('waiting', checkMseEarlyEnd);
        p.on('seeking', onSeeking);
        // A browser without the decoder for this HEVC profile may play the sound only
        p.on('loadedmetadata', () => {
            if (usesHevc() && !forceTranscode && p.videoWidth() === 0) {
                hevcFallback(controller?.pendingSeek ?? lastTime);
            }
        });
        // The element can't loop a stream that starts in the middle of the scene
        p.on('ended', () => {
            // (through MSE the element loops itself and the stream end tells about failures)
            if (!active.value || !controller || controller.mse) return;
            const reached = p.currentTime() ?? lastTime;
            const duration = options.duration();
            if (conversionEndedEarly(reached, duration)) {
                // The conversion stopped well before the end of the scene: ffmpeg failed
                // on this file. Never loop on it (that restarted it forever).
                conversionFailed(reached);
                return;
            }
            if (options.loop()) loadTranscode(0, true);
        });
    };

    // Loads the scene: the original, or the conversion when the browser can't play it.
    // Returns false when nothing can be played (notice shown).
    const load = (directUrl: string, start: number, play: boolean) => {
        const p = player.value;
        if (!p) return false;
        clearSeekTimer();
        loadToken++;
        forceTranscode = false;
        notice.value = null;
        dropMse();
        mseBlocked = false;
        const playback = playbackPlan();
        if (needsConversionNow(playback)) {
            if (!playback!.transcode_enabled) {
                p.pause();
                showDisabled(playback!.reason);
                return false;
            }
            loadTranscode(start, play);
            return true;
        }
        mode.value = 'direct';
        p.loop(options.loop());
        p.src({ type: 'video/mp4', src: directUrl });
        return true;
    };

    // Initial state when the original is not loaded by the <source> element.
    const init = (start: number, play: boolean) => {
        if (startsDirect) {
            mode.value = 'direct';
            return;
        }
        load('', start, play);
    };

    // A conversion that broke off: a remux (streams copied) is tried once more as a full
    // transcode from where it stopped; when that fails too, the failure is shown.
    const conversionFailed = (at: number) => {
        const p = player.value;
        if (!p) return;
        p.pause();
        if (!forceTranscode && mode.value === 'remux') {
            forceTranscode = true;
            loadTranscode(at, true);
            return;
        }
        notice.value = { kind: 'failed' };
    };

    const diagnose = async (start: number, play: boolean) => {
        const token = loadToken;
        const { status } = await preflight(start);
        // Something else was loaded meanwhile (seek, other scene), or the player is gone
        if (token !== loadToken) return;
        const action = conversionFailureAction(status, {
            forceTranscode,
            mode: mode.value,
            msSinceLastRetry: Date.now() - lastAutoRetry,
        });
        if (action === 'limit') {
            notice.value = { kind: 'limit' };
        } else if (action === 'disabled') {
            showDisabled(options.playback()?.reason);
        } else if (action === 'retranscode') {
            // The copied streams can't be packaged: re-encode them instead
            conversionFailed(start);
        } else if (action === 'retry') {
            // Transient failure (e.g. the browser lost the stream): start again where it was
            lastAutoRetry = Date.now();
            loadTranscode(start, play);
        } else {
            notice.value = { kind: 'failed' };
        }
    };

    // Handles a player error. Returns true when handled (no generic error to show).
    const handleError = () => {
        const p = player.value;
        if (!p) return false;
        const code = p.error()?.code ?? 0;
        // A media source that hit an error can't be fed anymore: the next load opens another
        if (controller?.mse) dropMse();
        // 3: decode error, 4: source not supported
        if (
            isDecodeError(code) &&
            options.transcodeUrl() &&
            hevcFallback(controller?.pendingSeek ?? lastTime)
        ) {
            return true;
        }
        if (mode.value === 'direct') {
            if (!isDecodeError(code) || !options.transcodeUrl()) return false;
            const playback = options.playback();
            playerState(p).error(null);
            if (playback && !playback.transcode_enabled) {
                showDisabled('Your browser could not play this file');
                return true;
            }
            // The stored codecs looked fine but the browser can't decode the file
            forceTranscode = true;
            loadTranscode(lastTime, true);
            return true;
        }
        if (active.value) {
            const start = controller?.pendingSeek ?? lastTime;
            const play = !p.paused() || playerState(p).hasStarted();
            playerState(p).error(null);
            p.pause();
            diagnose(start, play);
            return true;
        }
        return false;
    };

    const retry = () => {
        const p = player.value;
        if (!p || !controller) return;
        loadTranscode(lastTime, true);
    };

    const detach = () => {
        clearSeekTimer();
        loadToken++;
        dropMse();
        document.removeEventListener('pointerup', onPointerUp, true);
        if (player.value) controllers.delete(player.value);
        controller = null;
    };

    return {
        mode,
        active,
        notice,
        startsDirect,
        attach,
        init,
        load,
        handleError,
        retry,
        detach,
    };
};
