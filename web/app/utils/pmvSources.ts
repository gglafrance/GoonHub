// How an excerpt of a PMV reaches a video element (docs/PMV.md "Playback"): the original
// file, a conversion of the server (through Media Source Extensions when the browser has
// them), or the short animated preview of a marker in light mode. Same choices as the other
// players (utils/playbackPlan.ts).
import type { PmvCut, PmvMedia } from '~/types/pmv';
import { MseSession, mseAvailable, rangeAt } from './mseConversion';
import {
    browserPlaysHevc,
    conversionBaseUrl,
    effectivePlayback,
    needsConversion,
    newPlaybackSessionId,
    preflightOutcome,
    probeConversion,
    transcodeStartUrl,
    usesHevcPlan,
} from './playbackPlan';
import { markerThumbnailUrl } from './markerThumbnail';
import type { PmvLoader, PmvVideoElement } from './pmvEngine';

export type PmvSourceKind = 'direct' | 'conversion' | 'preview';

export interface PmvSource {
    kind: PmvSourceKind;
    scene: number;
    /** Positioned on the excerpt (the element may still be loading) */
    ready: () => boolean;
    /** Position in the scene */
    sceneTime: () => number;
    /** Moves to another excerpt of the scene; false when a new source is needed. */
    move: (cut: PmvCut, at: number) => boolean;
    /** The server converts for it now */
    converting: () => boolean;
    /** It cannot play: broken for good this way, or busy (no conversion slot now) */
    failure: () => 'broken' | 'busy' | null;
    /** Off screen: stop loading what is not needed */
    rest: () => void;
    /** Called regularly while the source holds the cut */
    tend: (cut: PmvCut) => void;
    close: () => void;
}

/** The part of the video element the sources need. */
type Video = PmvVideoElement &
    Pick<HTMLVideoElement, 'src' | 'load' | 'duration' | 'removeAttribute'>;

/** A seek asked before the metadata is there is made when it arrives. */
function seeker(video: Video) {
    let target: number | null = null;
    const apply = () => {
        if (target === null || video.readyState < 1) return;
        if (Math.abs(video.currentTime - target) > 0.02) video.currentTime = target;
        target = null;
    };
    video.addEventListener('loadedmetadata', apply);
    return {
        to: (t: number) => {
            target = t;
            apply();
        },
        pending: () => target !== null,
        off: () => video.removeEventListener('loadedmetadata', apply),
    };
}

function unload(video: Video) {
    video.pause();
    video.removeAttribute('src');
    video.load();
}

/** The original file: the browser asks for the bytes it needs. */
export function directSource(video: Video, sceneId: number, at: number): PmvSource {
    const seek = seeker(video);
    // The fragment makes the first request go straight to the excerpt
    video.src = `/api/v1/scenes/${sceneId}/stream#t=${at.toFixed(3)}`;
    video.load();
    seek.to(at);
    return {
        kind: 'direct',
        scene: sceneId,
        ready: () => !seek.pending(),
        sceneTime: () => video.currentTime,
        move: (cut, t) => {
            if (cut.scene_id !== sceneId) return false;
            seek.to(t);
            return true;
        },
        converting: () => false,
        failure: () => null,
        rest: () => {},
        tend: () => {},
        close: () => {
            seek.off();
            unload(video);
        },
    };
}

/** The animated preview of a marker: a few seconds from its start, light to load. */
export function previewSource(
    video: Video,
    cut: PmvCut,
    url: string,
    markerStart: number,
): PmvSource {
    let wanted: PmvCut = cut;
    let shift = 0;
    let placed = false;
    const place = () => {
        if (video.readyState < 1) return;
        const length = wanted.end - wanted.start;
        const inPreview = Math.max(0, wanted.src_in - markerStart);
        // An excerpt past the end of the preview uses its last seconds
        const last = Math.max(0, (Number.isFinite(video.duration) ? video.duration : 0) - length);
        const from = Math.min(inPreview, last);
        shift = wanted.src_in - from;
        placed = true;
        if (Math.abs(video.currentTime - from) > 0.02) video.currentTime = from;
    };
    video.addEventListener('loadedmetadata', place);
    video.src = url;
    video.load();
    return {
        kind: 'preview',
        scene: cut.scene_id,
        ready: () => placed,
        sceneTime: () => video.currentTime + shift,
        move: (next) => {
            if (next.marker_id !== cut.marker_id) return false;
            wanted = next;
            placed = false;
            place();
            return true;
        },
        converting: () => false,
        failure: () => null,
        rest: () => {},
        tend: () => {},
        close: () => {
            video.removeEventListener('loadedmetadata', place);
            unload(video);
        },
    };
}

/** A conversion of the server, started at the excerpt. */
export function conversionSource(
    video: Video,
    sceneId: number,
    at: number,
    opts: { duration: number; force: boolean; hevc: boolean },
): PmvSource {
    const base = conversionBaseUrl(`/api/v1/scenes/${sceneId}/transcode`, newPlaybackSessionId(), {
        forceTranscode: opts.force,
        hevc: opts.hevc,
    });
    const seek = seeker(video);
    let closed = false;
    let positioned = false;
    let offset = 0;
    let target = at;
    let token = 0;
    let opening = false;
    let failure: 'broken' | 'busy' | null = null;
    const session = mseAvailable()
        ? new MseSession(base, opts.duration, () => Math.max(video.currentTime, target))
        : null;
    if (session) {
        video.src = session.url;
        video.load();
    }

    const open = async (t: number) => {
        const mine = ++token;
        target = t;
        positioned = false;
        opening = true;
        failure = null;
        const check = await probeConversion(transcodeStartUrl(base, t), t);
        if (closed || mine !== token) return;
        opening = false;
        if (check.status === 0 || check.status >= 400) {
            failure = preflightOutcome(check.status) === 'limit' ? 'busy' : 'broken';
            return;
        }
        const url = transcodeStartUrl(base, check.start);
        if (!session) {
            // No MSE: the element plays the stream itself, its time starts with the stream
            offset = check.start;
            video.src = url;
            video.load();
            seek.to(Math.max(0, t - offset));
            positioned = true;
            return;
        }
        seek.to(t);
        positioned = true;
        const end = await session.stream(url, check.start, t);
        if (closed || mine !== token) return;
        if (end.kind === 'unsupported') failure = 'broken';
        if (end.kind === 'failed') failure = end.status === 503 ? 'busy' : 'broken';
    };
    void open(at);

    const loaded = (from: number, to: number) => {
        const range = session && rangeAt(session.ranges(), from);
        return !!range && range.end >= to;
    };
    return {
        kind: 'conversion',
        scene: sceneId,
        ready: () => positioned && !seek.pending(),
        sceneTime: () => offset + video.currentTime,
        move: (cut, t) => {
            if (cut.scene_id !== sceneId || !session?.usable) return false;
            if (loaded(t, t + cut.end - cut.start)) {
                target = t;
                seek.to(t);
            } else void open(t);
            return true;
        },
        converting: () => !closed && (opening || (session ? !!session.activeStream() : true)),
        failure: () => failure,
        rest: () => session?.stop(),
        tend: (cut) => {
            // Enough is loaded: the server can stop converting
            if (session?.activeStream() && loaded(target, cut.src_out + 0.5)) session.stop();
        },
        close: () => {
            closed = true;
            token++;
            seek.off();
            session?.destroy();
            unload(video);
        },
    };
}

/** Opens the sources of an edit, and remembers what did not work. */
export function createPmvLoader(media: () => PmvMedia, light: () => boolean): PmvLoader {
    const converted = new Set<number>();
    const hevcFailed = new Set<number>();
    const noPreview = new Set<number>();

    const preview = (cut: PmvCut) => {
        const marker = cut.marker_id ? media().markers[cut.marker_id] : undefined;
        return light() && marker?.animated && !noPreview.has(cut.marker_id as number)
            ? marker
            : undefined;
    };
    const plan = (cut: PmvCut) => {
        const playback = media().scenes[cut.scene_id]?.playback;
        const hevc = usesHevcPlan(playback, hevcFailed.has(cut.scene_id), browserPlaysHevc());
        const convert =
            converted.has(cut.scene_id) || needsConversion(effectivePlayback(playback, hevc), true);
        return { playback, hevc: hevc && !converted.has(cut.scene_id), convert };
    };
    const needs = (cut: PmvCut) => !preview(cut) && plan(cut).convert;

    return {
        needsConversion: needs,
        open: (element, cut, at, previous) => {
            const video = element as Video;
            const kind: PmvSourceKind = preview(cut)
                ? 'preview'
                : needs(cut)
                  ? 'conversion'
                  : 'direct';
            if (previous?.kind === kind && previous.move(cut, at)) return previous;
            previous?.close();
            const marker = preview(cut);
            if (marker) {
                const url = markerThumbnailUrl(cut.marker_id as number, marker.version, true);
                return previewSource(video, cut, url, marker.start);
            }
            if (kind === 'direct') return directSource(video, cut.scene_id, at);
            return conversionSource(video, cut.scene_id, at, {
                duration: media().scenes[cut.scene_id]?.duration ?? 0,
                force: converted.has(cut.scene_id),
                hevc: plan(cut).hevc,
            });
        },
        recover: (cut, source) => {
            if (source.kind === 'preview') {
                noPreview.add(cut.marker_id as number);
                return true;
            }
            const { playback, hevc } = plan(cut);
            if (hevc) {
                hevcFailed.add(cut.scene_id);
                return true;
            }
            if (converted.has(cut.scene_id) || !playback?.transcode_enabled) return false;
            converted.add(cut.scene_id);
            return true;
        },
    };
}
