import type { Scene } from '~/types/scene';
import type { MosaicAudio } from '~/utils/mosaic';

/** What the viewer plays: a whole scene, or a range of it (a marker). */
export interface ViewerClip {
    /** Changes when something else plays */
    key: string;
    sceneId: number;
    marker?: { start: number; end?: number | null };
}

// A view counts after this many seconds really played, as on the watch page
const VIEW_AFTER_S = 5;
// A long video is recorded again once in a while
const RECORD_AGAIN_S = 120;

/**
 * Player of the viewer of a tier list (docs/TIER_LISTS.md, "Viewer"): the real video of a scene
 * from its start, or the exact range of a marker, through the source choice and the fallbacks
 * of the mosaic (useMosaicPlayback: HEVC, MKV...). One video element for the whole list: the
 * next clip replaces the current one, only one stream is open.
 *
 * It counts in the history and the views like the watch page (after 5 seconds really played),
 * without moving the resume position of the scene.
 */
export function useTierViewerPlayer(
    video: Ref<HTMLVideoElement | null>,
    options: {
        clip: () => ViewerClip | null;
        /** End of the clip; true: something else plays now, false: a marker loops, a scene stops */
        onFinished: () => boolean;
    },
) {
    const { fetchScene, recordWatch } = useApiScenes();
    const prefs = useTierListPrefs();
    const settings = useSettingsStore();
    const presence = usePresenceStore();

    const scene = shallowRef<Scene | null>(null);
    const status = ref<'empty' | 'loading' | 'ready' | 'error'>('empty');
    const ended = ref(false);

    const range = computed(() => {
        const marker = options.clip()?.marker;
        return marker
            ? markerPlayRange(marker.start, marker.end, scene.value?.duration ?? 0)
            : null;
    });
    const bounds = computed(() => seekBounds(range.value, scene.value?.duration ?? 0));

    // Sound: remembered for the viewer, muted until a click when the browser refuses it

    const blocked = ref(false);
    const audio = computed<MosaicAudio>({
        get: () => prefs.audio ?? { volume: settings.defaultVolume / 100, muted: false },
        set: (next) => (prefs.audio = next),
    });
    watchEffect(() => {
        const el = video.value;
        if (!el) return;
        el.volume = effectiveVolume(audio.value, 1);
        el.muted = blocked.value || !isAudible(audio.value, 1);
    });
    const unblock = () => {
        blocked.value = false;
        document.removeEventListener('pointerdown', unblock, { capture: true });
        document.removeEventListener('keydown', unblock, { capture: true });
    };

    const finished = (): void => {
        countShortClip();
        if (options.onFinished()) return;
        if (range.value) playback.seek(range.value.start);
        else ended.value = true;
        if (range.value && video.value?.paused) playback.play();
    };
    const playback = useMosaicPlayback(video, {
        sceneId: () => scene.value?.id ?? 0,
        playback: () => scene.value?.playback,
        duration: () => scene.value?.duration ?? 0,
        range: () => range.value,
        onRangeEnd: finished,
        onEnded: finished,
        onBlocked: () => {
            if (blocked.value) return;
            blocked.value = true;
            document.addEventListener('pointerdown', unblock, { capture: true });
            document.addEventListener('keydown', unblock, { capture: true });
            // Playing muted is always allowed
            void nextTick(() => playback.play());
        },
    });
    const { time, paused, buffering, notice } = playback;

    // History

    let watched = 0;
    let recorded = 0;
    let last = 0;
    const record = () => {
        const id = scene.value?.id;
        const seconds = Math.floor(watched);
        if (!id || seconds <= recorded) return;
        recorded = Math.max(1, seconds);
        recordWatch(id, seconds, 0, false, true).catch(() => {});
    };
    const closeWatch = () => {
        if (recorded > 0) record();
        watched = 0;
        recorded = 0;
        last = 0;
    };
    /** A video shorter than the threshold counts when it was played whole. */
    function countShortClip(): void {
        const duration = scene.value?.duration ?? 0;
        if (recorded || range.value || !(duration > 0) || duration > VIEW_AFTER_S) return;
        if (watched >= duration * 0.8) {
            watched = Math.max(1, watched);
            record();
        }
    }
    watch(time, (t) => {
        const delta = t - last;
        last = t;
        if (delta > 0 && delta < 2) watched += delta;
        if (recorded === 0 ? watched >= VIEW_AFTER_S : watched - recorded >= RECORD_AGAIN_S) {
            record();
        }
    });

    // The scenes read, the next one ahead of time

    const scenes = new Map<number, Promise<Scene>>();
    const readScene = (id: number): Promise<Scene> => {
        let found = scenes.get(id);
        if (!found) {
            found = fetchScene(id) as Promise<Scene>;
            found.catch(() => scenes.delete(id));
            scenes.set(id, found);
            const oldest = scenes.keys().next().value;
            if (scenes.size > 12 && oldest !== undefined) scenes.delete(oldest);
        }
        return found;
    };
    const preload = (id: number | undefined) => {
        if (id) readScene(id).catch(() => {});
    };

    let token = 0;
    const load = async () => {
        const mine = ++token;
        closeWatch();
        playback.unload();
        ended.value = false;
        scene.value = null;
        time.value = 0;
        const clip = options.clip();
        if (!clip?.sceneId) {
            status.value = 'empty';
            return;
        }
        status.value = 'loading';
        let detail: Scene;
        try {
            detail = await readScene(clip.sceneId);
        } catch {
            if (mine === token) status.value = 'error';
            return;
        }
        if (mine !== token) return;
        scene.value = detail;
        status.value = 'ready';
        await nextTick();
        if (mine !== token) return;
        last = bounds.value.start;
        playback.load(bounds.value.start, true);
    };
    watch(() => options.clip()?.key ?? '', load, { immediate: true, flush: 'post' });

    const seek = (target: number) => {
        ended.value = false;
        playback.seek(target);
    };
    const toggle = () => {
        if (status.value !== 'ready') return;
        if (ended.value) {
            ended.value = false;
            playback.load(bounds.value.start, true);
        } else playback.toggle();
    };
    const toggleMute = () => {
        audio.value = isAudible(audio.value, 1)
            ? { ...audio.value, muted: true }
            : unmuted(audio.value);
    };
    const changeVolume = (delta: number) => {
        const volume = Math.min(1, Math.max(0, audio.value.volume + delta));
        audio.value = {
            volume,
            muted: delta > 0 ? volume <= 0 : audio.value.muted || volume <= 0,
        };
    };

    let unregister: (() => void) | null = null;
    onMounted(() => {
        // A playing video keeps the user online (nothing is told about what plays)
        unregister = presence.registerPlayback(
            () => status.value === 'ready' && !paused.value && !buffering.value,
        );
        window.addEventListener('pagehide', closeWatch);
    });
    onBeforeUnmount(() => {
        token++;
        closeWatch();
        unblock();
        unregister?.();
        window.removeEventListener('pagehide', closeWatch);
    });

    return {
        scene,
        status,
        bounds,
        time,
        paused,
        buffering,
        notice,
        audio,
        blocked,
        preload,
        toggle,
        seek,
        seekBy: (delta: number) => seek(time.value + delta),
        retry: playback.retry,
        reload: load,
        toggleMute,
        changeVolume,
    };
}

export type TierViewerPlayer = ReturnType<typeof useTierViewerPlayer>;
