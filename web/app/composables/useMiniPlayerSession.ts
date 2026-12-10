import type { EffectScope, Ref } from 'vue';
import type videojs from 'video.js';
import type { LocationQuery } from 'vue-router';
import type { PlaybackNotice } from '~/types/scene';
import type { MiniPlayerQueue } from '~/utils/miniPlayer';

type Player = ReturnType<typeof videojs>;

/** Where the mini-player was when the watch page of its scene opens again. */
export interface MiniPlayerHandoff {
    time: number;
    playing: boolean;
    volume: number;
    muted: boolean;
    /** The view of this watch was recorded (it is not recorded again) */
    recordedView: boolean;
    /** Seconds watched so far in this watch */
    watchedSeconds: number;
}

/**
 * A scene playing in the mini-player: the very player of the watch page (same video element,
 * buffer and stream, no reload) with the parts of ScenePlayer that follow the playback (on-the-fly
 * conversion, watch tracking, presence, replay heatmap), kept alive after the page was left.
 */
export interface MiniPlayerSession {
    readonly player: Player;
    readonly sceneId: number;
    /** Stream URL (a watch page of the same scene takes the playback back) */
    readonly sceneUrl: string;
    readonly title: string;
    readonly width: number;
    readonly height: number;
    readonly duration: number;
    /** Watch page the scene was played on (expand goes back there) */
    readonly route: { path: string; query: LocationQuery };
    readonly queue: MiniPlayerQueue | null;
    /** Conversion notice (no free slot, conversion failed...), null when it plays */
    readonly notice: Ref<PlaybackNotice | null>;
    retry: () => void;
    /** Hidden (a page that plays its own video): stops reporting the presence */
    suspend: () => void;
    resume: () => void;
    handoff: () => MiniPlayerHandoff;
    /** Saves the position, releases the stream (no more bandwidth) and disposes the player. */
    stop: () => void;
}

export interface MiniPlayerSessionParts {
    player: Player;
    sceneId: number;
    sceneUrl: string;
    title: string;
    width: number;
    height: number;
    duration: number;
    route: { path: string; query: LocationQuery };
    queue: MiniPlayerQueue | null;
    /** Detached scope of the parts below (stopped with the session) */
    scope: EffectScope;
    transcode: { notice: Ref<PlaybackNotice | null>; retry: () => void; detach: () => void };
    tracking: {
        hasRecordedView: Ref<boolean>;
        cumulativeWatchTime: Ref<number>;
        saveProgress: (completed?: boolean, force?: boolean) => Promise<void>;
        cleanup: () => void;
    };
    presence: { setup: () => void; cleanup: () => void };
    heatmap: { cleanup: () => void };
}

/**
 * Builds the session of a player handed over by ScenePlayer. The watch page only saves the
 * position when it is left: in the mini-player it is saved every MINI_PLAYER_SAVE_INTERVAL_MS and
 * on pause, and the card progress bars of the scene follow it.
 */
export function createMiniPlayerSession(parts: MiniPlayerSessionParts): MiniPlayerSession {
    const p = parts.player;
    const cardProgress = useCardProgressStore();
    let stopped = false;
    let suspended = false;
    let lastSave = Date.now();

    const publishProgress = () => {
        if (!parts.tracking.hasRecordedView.value || parts.duration <= 0) return;
        const position = Math.floor(p.currentTime() ?? 0);
        const finished = p.ended() || position >= parts.duration - 5;
        cardProgress.setLocal(
            parts.sceneId,
            finished || position <= 0
                ? null
                : { last_position: position, duration: parts.duration },
        );
    };

    const save = (force: boolean) => {
        const now = Date.now();
        if (!force && now - lastSave < MINI_PLAYER_SAVE_INTERVAL_MS) return;
        lastSave = now;
        void parts.tracking.saveProgress(false, true);
        publishProgress();
    };
    const onTimeUpdate = () => save(false);
    const onPause = () => {
        if (!p.ended()) save(true);
    };
    p.on('timeupdate', onTimeUpdate);
    p.on('pause', onPause);

    return {
        player: p,
        sceneId: parts.sceneId,
        sceneUrl: parts.sceneUrl,
        title: parts.title,
        width: parts.width,
        height: parts.height,
        duration: parts.duration,
        route: parts.route,
        queue: parts.queue,
        notice: parts.transcode.notice,
        retry: () => parts.transcode.retry(),
        suspend() {
            if (stopped || suspended) return;
            suspended = true;
            parts.presence.cleanup();
        },
        resume() {
            if (stopped || !suspended) return;
            suspended = false;
            parts.presence.setup();
        },
        handoff() {
            return {
                time: p.currentTime() ?? 0,
                playing: !p.paused() && !p.ended(),
                volume: p.volume() ?? 1,
                muted: !!p.muted(),
                recordedView: parts.tracking.hasRecordedView.value,
                watchedSeconds: parts.tracking.cumulativeWatchTime.value,
            };
        },
        stop() {
            if (stopped) return;
            stopped = true;
            p.off('timeupdate', onTimeUpdate);
            p.off('pause', onPause);
            if (!p.isDisposed()) p.pause();
            publishProgress();
            // The position is read through the conversion (its offset), before it is detached
            parts.tracking.cleanup();
            parts.presence.cleanup();
            parts.heatmap.cleanup();
            parts.transcode.detach();
            parts.scope.stop();
            // Disposing empties the video element (src removed, load()): the stream stops
            if (!p.isDisposed()) p.dispose();
        },
    };
}
