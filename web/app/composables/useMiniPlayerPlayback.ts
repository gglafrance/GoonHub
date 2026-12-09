import type videojs from 'video.js';
import type { MiniPlayerSession } from '~/composables/useMiniPlayerSession';

type Player = ReturnType<typeof videojs>;

/**
 * Playback state of the mini-player session (play state, time, volume, buffering) for its
 * controls, and the controls themselves. A marker range played from a queue stops at its end.
 */
export function useMiniPlayerPlayback(session: Ref<MiniPlayerSession | null>) {
    const playing = ref(false);
    const ended = ref(false);
    const waiting = ref(false);
    const currentTime = ref(0);
    const duration = ref(0);
    const volume = ref(1);
    const muted = ref(false);

    let bound: Player | null = null;
    let rangeEnd: number | null = null;
    let rangeDone = false;

    const sync = () => {
        const p = bound;
        if (!p || p.isDisposed()) return;
        playing.value = !p.paused() && !p.ended();
        currentTime.value = p.currentTime() ?? 0;
        const d = p.duration();
        duration.value = d && Number.isFinite(d) ? d : (session.value?.duration ?? 0);
        volume.value = p.volume() ?? 1;
        muted.value = !!p.muted();
    };

    const onTimeUpdate = () => {
        sync();
        const p = bound;
        if (p && rangeEnd !== null && !rangeDone && currentTime.value >= rangeEnd) {
            rangeDone = true;
            p.pause();
            ended.value = true;
        }
    };
    const onPlay = () => {
        ended.value = false;
        sync();
    };
    const onEnded = () => {
        ended.value = true;
        sync();
    };
    const onWaiting = () => {
        waiting.value = true;
    };
    const onPlaying = () => {
        waiting.value = false;
        sync();
    };

    const events: [string, () => void][] = [
        ['timeupdate', onTimeUpdate],
        ['play', onPlay],
        ['pause', sync],
        ['ended', onEnded],
        ['volumechange', sync],
        ['durationchange', sync],
        ['waiting', onWaiting],
        ['playing', onPlaying],
        ['canplay', onPlaying],
    ];

    const unbind = () => {
        if (bound && !bound.isDisposed()) {
            for (const [name, fn] of events) bound.off(name, fn);
        }
        bound = null;
    };

    watch(
        session,
        (s) => {
            unbind();
            ended.value = false;
            waiting.value = false;
            rangeEnd = s?.queue?.rangeEnd ?? null;
            rangeDone = false;
            if (!s) return;
            bound = s.player;
            for (const [name, fn] of events) bound.on(name, fn);
            sync();
        },
        { immediate: true },
    );
    onBeforeUnmount(unbind);

    const player = () => (bound && !bound.isDisposed() ? bound : null);

    const togglePlay = () => {
        const p = player();
        if (!p) return;
        if (p.paused() || p.ended()) {
            // Played to its end: from the start again (stopped at the end of its marker range:
            // goes on past it)
            if (p.ended()) p.currentTime(0);
            ended.value = false;
            p.play()?.catch(() => {});
        } else {
            p.pause();
        }
    };

    const pause = () => player()?.pause();

    const seek = (time: number) => {
        const p = player();
        if (!p) return;
        const max = duration.value || time;
        ended.value = false;
        rangeDone = rangeEnd !== null && time >= rangeEnd;
        p.currentTime(Math.max(0, Math.min(time, max)));
        currentTime.value = Math.max(0, Math.min(time, max));
    };

    const setVolume = (value: number) => {
        const p = player();
        if (!p) return;
        p.volume(Math.max(0, Math.min(1, value)));
        if (value > 0 && p.muted()) p.muted(false);
    };

    const toggleMute = () => {
        const p = player();
        if (!p) return;
        p.muted(!p.muted());
    };

    return {
        playing,
        ended,
        waiting,
        currentTime,
        duration,
        volume,
        muted,
        togglePlay,
        pause,
        seek,
        setVolume,
        toggleMute,
    };
}
