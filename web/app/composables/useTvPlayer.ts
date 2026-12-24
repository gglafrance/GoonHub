import type { Scene } from '~/types/scene';
import type { TvChannel, TvEntry } from '~/types/tv';

/** What the screen shows. */
export type TvScreen =
    | 'idle'
    | 'loading'
    /** a video, live or not */
    | 'video'
    /** between two programmes */
    | 'gap'
    | 'offair'
    /** the video on air is gone, its replacement is coming */
    | 'unavailable'
    | 'error';

const SYNC_INTERVAL_MS = 1000;
// Read the schedule again when fewer programmes than this are left
const REFILL_UNDER = 6;
const RETRY_MS = 5000;
const HEARTBEAT_MS = 30_000;
// A long programme is recorded again once in a while, under the session window of the history
const RECORD_AGAIN_S = 120;

/**
 * Player of the TV (docs/TV_CHANNELS.md): follows the schedule of a channel with the clock of
 * the server and plays the normal stream of each scene at the live position, through the same
 * source choice and fallbacks as the mosaic (useMosaicPlayback). Live, small drifts are caught
 * up by playing slightly faster or slower, large ones (a slow start, a tab that slept) by a
 * jump. Pausing, seeking or starting again leaves the live position until backToLive.
 */
export const useTvPlayer = (
    video: Ref<HTMLVideoElement | null>,
    options: { onBlocked: () => void },
) => {
    const tv = useTvStore();
    const api = useApiTv();
    const { fetchScene } = useApiScenes();
    const presence = usePresenceStore();
    const presenceApi = useApiPresence();

    const channel = ref<TvChannel | null>(null);
    const programmes = shallowRef<TvEntry[]>([]);
    /** The programme shown (the one left behind when not live) */
    const entry = shallowRef<TvEntry | null>(null);
    const next = shallowRef<TvEntry | null>(null);
    const scene = shallowRef<Scene | null>(null);
    const screen = ref<TvScreen>('idle');
    const live = ref(true);
    const viewers = computed(
        () => tv.channels.find((c) => c.id === channel.value?.id)?.viewers ?? null,
    );
    /** The server knows this tab is on the channel (its id): it sends its chat and reactions */
    const joined = ref<number | null>(null);
    /** Revision of the chat, told by each heartbeat */
    const chatRev = ref(0);
    /** How far back the programme can be seen: 0, or where it was joined (allow_restart off) */
    const earliest = ref(0);

    // The live programme that ended before its time (the file is a little shorter)
    let finished: TvEntry | null = null;
    let token = 0;
    let fetchedAt = 0;
    let jumps = 0;
    let lastJump = 0;
    let nudging = false;
    let boundary: ReturnType<typeof setTimeout> | null = null;
    let ticker: ReturnType<typeof setInterval> | null = null;
    let heartbeat: ReturnType<typeof setInterval> | null = null;

    const playback = useMosaicPlayback(video, {
        sceneId: () => scene.value?.id ?? 0,
        playback: () => scene.value?.playback,
        duration: () => scene.value?.duration ?? 0,
        range: () => null,
        onEnded: () => {
            if (!live.value) {
                backToLive();
                return;
            }
            finished = entry.value;
            follow();
        },
        onBlocked: options.onBlocked,
    });
    const { time, paused, buffering, notice } = playback;

    // Scenes already read: the next programme is read ahead, so that it starts at once
    const scenes = new Map<number, Promise<Scene>>();
    const readScene = (id: number): Promise<Scene> => {
        let found = scenes.get(id);
        if (!found) {
            found = fetchScene(id) as Promise<Scene>;
            found.catch(() => scenes.delete(id));
            scenes.set(id, found);
            const oldest = scenes.keys().next().value;
            if (scenes.size > 8 && oldest !== undefined) scenes.delete(oldest);
        }
        return found;
    };

    const setRate = (rate: number) => {
        if (video.value && video.value.playbackRate !== rate) video.value.playbackRate = rate;
        nudging = rate !== 1;
    };

    // History: seconds really played of the scene shown

    let watchedSeconds = 0;
    let recordedSeconds = 0;
    let watchedChannel = 0;
    const record = () => {
        const id = scene.value?.id;
        const status = tv.status;
        if (!id || !status?.count_views || !watchedChannel) return;
        if (watchedSeconds < status.count_after_seconds || watchedSeconds === recordedSeconds)
            return;
        recordedSeconds = watchedSeconds;
        api.recordTvWatch(watchedChannel, id, watchedSeconds).catch(() => {});
    };
    const resetWatch = () => {
        record();
        watchedSeconds = 0;
        recordedSeconds = 0;
        watchedChannel = channel.value?.id ?? 0;
    };

    // Presence: the scene shown, under the privacy of the user

    let reported = false;
    const isPlaying = () => screen.value === 'video' && !paused.value && !buffering.value;
    const report = () => {
        if (!tv.status?.share_activity || !scene.value || screen.value !== 'video') {
            clearReport();
            return;
        }
        reported = true;
        presenceApi
            .reportActivity({
                tab_id: presence.tabId,
                type: 'watching_scene',
                scene_id: scene.value.id,
                position: Math.max(0, Math.round(time.value * 10) / 10),
                paused: paused.value,
            })
            .catch(() => {});
    };
    const clearReport = () => {
        if (!reported) return;
        reported = false;
        presenceApi.clearActivity(presence.tabId).catch(() => {});
    };

    // Schedule

    const clearBoundary = () => {
        if (boundary) clearTimeout(boundary);
        boundary = null;
    };
    const followAt = (instant: number) => {
        clearBoundary();
        boundary = setTimeout(follow, Math.max(50, Math.min(instant - tv.now(), 60_000)));
    };

    const load = async (id: number, mine: number) => {
        fetchedAt = Date.now();
        const res = await api.fetchTvChannel(id);
        if (mine !== token) return false;
        tv.noteClock(res.clock);
        channel.value = res.data.channel;
        programmes.value = res.data.programmes;
        return true;
    };

    /** Reads the schedule again (it changed, or is about to run out). */
    const refill = async () => {
        const id = channel.value?.id;
        if (!id) return;
        const mine = token;
        try {
            if (await load(id, mine)) follow();
        } catch (e) {
            if (mine !== token) return;
            // The channel is gone or off: nothing left to follow
            if ((e as { status?: number }).status === 404) {
                leaveChannel();
                screen.value = 'error';
            }
        }
    };

    const stopVideo = () => {
        resetWatch();
        playback.unload();
        scene.value = null;
        setRate(1);
    };

    const show = async (p: TvEntry, start: () => number) => {
        const mine = token;
        resetWatch();
        entry.value = p;
        jumps = 0;
        if (scene.value?.id !== p.scene_id) screen.value = 'loading';
        let detail: Scene;
        try {
            detail = await readScene(p.scene_id!);
        } catch {
            if (mine !== token || entry.value !== p) return;
            // Gone since the schedule was read: the server is replacing it
            stopVideo();
            entry.value = p;
            screen.value = 'unavailable';
            setTimeout(() => {
                if (mine === token && live.value) void refill();
            }, RETRY_MS);
            return;
        }
        if (mine !== token || entry.value !== p) return;
        scene.value = detail;
        screen.value = 'video';
        setRate(1);
        await nextTick();
        if (mine !== token || entry.value !== p) return;
        lastJump = Date.now();
        const at = start();
        earliest.value = tv.status?.allow_restart ? 0 : at;
        playback.load(at, true);
        report();
    };

    /** Shows what is on now (live only). */
    function follow() {
        if (!channel.value) return;
        const mine = token;
        const now = tv.now();
        const on = onAirAt(programmes.value, now);
        next.value = on.next;
        const left = programmes.value.filter((p) => new Date(p.ends_at).getTime() > now).length;
        if (left < REFILL_UNDER && Date.now() - fetchedAt > RETRY_MS) void refill();
        if (on.next?.scene_id) readScene(on.next.scene_id).catch(() => {});
        followAt(new Date(on.current?.ends_at ?? on.next?.starts_at ?? now + 30_000).getTime());
        if (!live.value) return;

        if (on.current && on.current.kind !== 'unavailable') {
            if (sameShowing(on.current, finished)) {
                screen.value = 'gap';
                return;
            }
            if (sameShowing(on.current, entry.value) && scene.value) {
                entry.value = on.current;
                sync();
                return;
            }
            const current = on.current;
            void show(current, () => liveOffset(current, tv.now()));
            return;
        }
        if (screen.value === 'video' || scene.value) stopVideo();
        entry.value = on.current;
        clearReport();
        if (on.current) {
            screen.value = 'unavailable';
            if (Date.now() - fetchedAt > RETRY_MS) void refill();
            else setTimeout(() => mine === token && live.value && follow(), RETRY_MS);
        } else {
            const soon = on.next && new Date(on.next.starts_at).getTime() - now < 10 * 60_000;
            screen.value = soon ? 'gap' : 'offair';
        }
    }

    /** Brings the video to the live position. force: at once, after a tab slept. */
    function sync(force = false) {
        const p = entry.value;
        const el = video.value;
        if (!live.value || !p || !el || screen.value !== 'video' || notice.value) return;
        if (paused.value || buffering.value || el.seeking || el.readyState < 2) return;
        const expected = liveOffset(p, tv.now());
        // The last instants: the next programme takes over
        if (scene.value?.duration && expected > scene.value.duration - 1) {
            setRate(1);
            return;
        }
        const action = driftCorrection({
            current: time.value,
            expected,
            rate: 1,
            threshold: TV_DRIFT_THRESHOLD_S,
            nudge: true,
            transcoding: playback.mode.value !== 'direct',
            nudging,
        });
        if (action.kind === 'rate') {
            setRate(action.rate);
            if (Date.now() - lastJump > 60_000) jumps = 0;
        } else if (
            action.kind === 'seek' &&
            (force || Date.now() - lastJump > resyncDelay(jumps))
        ) {
            jumps++;
            lastJump = Date.now();
            setRate(1);
            playback.seek(action.position);
        }
    }

    const tick = () => {
        if (isPlaying()) {
            watchedSeconds++;
            const due = tv.status?.count_after_seconds ?? 0;
            if (
                (recordedSeconds === 0 && watchedSeconds >= due) ||
                watchedSeconds - recordedSeconds >= RECORD_AGAIN_S
            )
                record();
        }
        sync();
    };

    const beat = async () => {
        const id = channel.value?.id;
        report();
        if (!id) return;
        try {
            const pulse = await api.sendTvHeartbeat(id, presence.tabId);
            if (pulse.viewers !== null) tv.noteViewers({ [id]: pulse.viewers });
            if (channel.value?.id !== id) return;
            chatRev.value = pulse.chat_rev;
            joined.value = id;
        } catch {
            // not critical
        }
    };

    /** Tunes in to a channel, at its live position. */
    const tune = async (target: TvChannel) => {
        const mine = ++token;
        clearBoundary();
        record();
        channel.value = target;
        tv.lastChannel = target.id;
        joined.value = null;
        chatRev.value = 0;
        live.value = true;
        finished = null;
        entry.value = null;
        next.value = null;
        programmes.value = [];
        screen.value = 'loading';
        try {
            if (!(await load(target.id, mine))) return;
        } catch {
            if (mine !== token) return;
            stopVideo();
            screen.value = 'error';
            return;
        }
        follow();
        void beat();
    };

    const leaveChannel = () => {
        token++;
        clearBoundary();
        stopVideo();
        clearReport();
        joined.value = null;
        channel.value = null;
        entry.value = null;
        next.value = null;
        programmes.value = [];
        screen.value = 'idle';
    };

    /** Leaves the live position (the video stays where it is). */
    const leaveLive = () => {
        if (screen.value !== 'video') return false;
        live.value = false;
        setRate(1);
        return true;
    };

    const backToLive = () => {
        if (live.value) return;
        live.value = true;
        finished = null;
        const now = tv.now();
        const { current } = onAirAt(programmes.value, now);
        if (sameShowing(current, entry.value) && scene.value && !video.value?.ended) {
            playback.seek(liveOffset(current!, now));
            playback.play();
        } else entry.value = null;
        follow();
    };

    const toggle = () => {
        if (screen.value !== 'video') return;
        if (paused.value) {
            playback.play();
            return;
        }
        leaveLive();
        playback.pause();
        report();
    };

    /** Goes to a position of the video; past the live one, it is live again. */
    const seek = (target: number) => {
        const p = entry.value;
        if (!p || !leaveLive()) return;
        const { current } = onAirAt(programmes.value, tv.now());
        if (sameShowing(current, p) && target >= liveOffset(p, tv.now()) - 1) {
            backToLive();
            return;
        }
        playback.seek(Math.max(earliest.value, target));
    };
    const seekBy = (delta: number) => seek(time.value + delta);

    const restart = () => {
        if (!tv.status?.allow_restart || !leaveLive()) return;
        playback.seek(0);
        playback.play();
    };

    const onVisible = () => {
        if (document.hidden || !channel.value) return;
        follow();
        sync(true);
        if (Date.now() - fetchedAt > 60_000) void refill();
    };
    const onLeave = () => {
        record();
        clearReport();
        void api.leaveTv(presence.tabId).catch(() => {});
    };

    watch(
        () => tv.version,
        () => void refill(),
    );
    watch(
        () => tv.enabled,
        (on) => {
            if (!on) leaveChannel();
        },
    );
    watch(paused, () => {
        if (reported) report();
    });

    let unregister: (() => void) | null = null;
    onMounted(() => {
        ticker = setInterval(tick, SYNC_INTERVAL_MS);
        heartbeat = setInterval(() => void beat(), HEARTBEAT_MS);
        document.addEventListener('visibilitychange', onVisible);
        window.addEventListener('pagehide', onLeave);
        unregister = presence.registerPlayback(isPlaying);
    });
    onBeforeUnmount(() => {
        if (ticker) clearInterval(ticker);
        if (heartbeat) clearInterval(heartbeat);
        document.removeEventListener('visibilitychange', onVisible);
        window.removeEventListener('pagehide', onLeave);
        unregister?.();
        token++;
        clearBoundary();
        onLeave();
    });

    return {
        channel,
        programmes,
        entry,
        next,
        scene,
        screen,
        live,
        viewers,
        joined,
        chatRev,
        earliest,
        time,
        paused,
        buffering,
        notice,
        tune,
        toggle,
        seek,
        seekBy,
        restart,
        backToLive,
        retry: playback.retry,
        play: playback.play,
    };
};
