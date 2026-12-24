import type { PmvCut, PmvMedia, PmvRhythm, PmvSettings } from '~/types/pmv';
import { PmvEngine } from '~/utils/pmvEngine';
import { createPmvLoader } from '~/utils/pmvSources';
import { slotCount } from '~/utils/pmvSchedule';
import { effectState, flashTimes, mixAt } from '~/utils/pmvMix';
import { playableEdit } from '~/utils/pmvTimeline';

/** What the stage gives to the player (components/pmv/Stage.vue). */
export interface PmvStageElements {
    audio: HTMLAudioElement;
    videos: HTMLVideoElement[];
    /** Holds the videos: scaled by the zoom effect */
    picture: HTMLElement;
    flash: HTMLElement;
    fade: HTMLElement;
    backdrop: HTMLCanvasElement;
}

export interface PmvPlayerData {
    cuts: PmvCut[];
    media: PmvMedia;
    rhythm: PmvRhythm;
    settings: PmvSettings;
}

const OFFSET_KEY = 'goonhub:pmv-offset';
const LIGHT_KEY = 'goonhub:pmv-light';
const VOLUME_KEY = 'goonhub:pmv-volume';
const PAUSED_TICK_MS = 33;

const stored = (key: string, fallback: number) => {
    if (!import.meta.client) return fallback;
    try {
        const v = Number(localStorage.getItem(key) ?? fallback);
        return Number.isFinite(v) ? v : fallback;
    } catch {
        return fallback;
    }
};
const store = (key: string, value: number) => {
    try {
        localStorage.setItem(key, String(value));
    } catch {
        // private browsing: kept for this page only
    }
};

/**
 * The PMV player (docs/PMV.md "Playback") for the pages: utils/pmvEngine.ts driven by the
 * animation frames, the effects, the blurred background and the state the controls show.
 * Nothing is recorded in the views or the history of the scenes.
 */
export const usePmvPlayer = (data: () => PmvPlayerData | null) => {
    const pmv = usePmvStore();

    const playing = ref(false);
    const starting = ref(false);
    const blocked = ref(false);
    /** Position in the music, about 30 times per second */
    const time = ref(0);
    const shownCutId = ref('');
    /** Delay (ms) of the cuts shown late since the last start, -1 for those never shown */
    const lateCuts = ref(new Map<string, number>());
    const stats = ref({ shown: 0, late: 0, lateMs: 0, worstMs: 0, missed: 0 });
    const volume = ref(Math.min(1, Math.max(0, stored(VOLUME_KEY, 1))));
    const muted = ref(false);
    /** Shows the pictures earlier (+) or later (-), ms: for a late sound output */
    const offsetMs = ref(stored(OFFSET_KEY, 0));

    const phone = import.meta.client && window.matchMedia('(pointer: coarse)').matches;
    const saveData =
        import.meta.client &&
        !!(navigator as { connection?: { saveData?: boolean } }).connection?.saveData;
    /** Marker previews instead of the videos when they exist: much less to load */
    const light = ref(stored(LIGHT_KEY, saveData ? 1 : 0) === 1);
    /** Video elements the stage must give; read once the configuration is loaded. */
    const slotsWanted = () =>
        slotCount({ phone, maxStreams: pmv.config?.max_streams ?? 10, light: light.value });

    const motion = import.meta.client
        ? window.matchMedia('(prefers-reduced-motion: reduce)')
        : null;

    let stage: PmvStageElements | null = null;
    let engine: PmvEngine | null = null;
    let frame = 0;
    let pausedTimer: ReturnType<typeof setTimeout> | undefined;
    let lastUi = 0;
    let lastBackdrop = 0;
    let blurred = false;
    let flashes: number[] = [];
    // The cuts as played: the broken ones borrow an excerpt
    let cuts: PmvCut[] = [];

    const fitOf = (cut: PmvCut) => cut.fit || data()?.settings.fit || 'blur';

    const refreshStats = () => {
        if (engine) stats.value = { ...engine.stats };
    };

    const onShow = (cut: PmvCut, slot: number, delay: number) => {
        const video = stage?.videos[slot];
        if (!video) return;
        const fit = fitOf(cut);
        video.style.objectFit = fit === 'crop' ? 'cover' : 'contain';
        blurred = fit === 'blur';
        lastBackdrop = 0;
        shownCutId.value = cut.id;
        if (delay > 0) lateCuts.value = new Map(lateCuts.value).set(cut.id, Math.round(delay));
        refreshStats();
    };

    const drawBackdrop = (now: number) => {
        if (!stage || now - lastBackdrop < 100) return;
        lastBackdrop = now;
        const { backdrop } = stage;
        const video = stage.videos[engine?.shownSlot ?? -1];
        backdrop.style.opacity = blurred ? '1' : '0';
        if (!blurred || !video || video.readyState < 2) return;
        const ctx = backdrop.getContext('2d');
        // Cover the canvas with the picture
        const { videoWidth: w, videoHeight: h } = video;
        if (!ctx || !w || !h) return;
        const scale = Math.max(backdrop.width / w, backdrop.height / h);
        ctx.drawImage(
            video,
            (backdrop.width - w * scale) / 2,
            (backdrop.height - h * scale) / 2,
            w * scale,
            h * scale,
        );
    };

    const applyEffects = (t: number) => {
        const d = data();
        if (!stage || !d) return;
        const cut = engine?.currentCut;
        const reduced = motion?.matches ?? false;
        const fx = effectState(d.settings.effects, d.rhythm, flashes, cut, t, reduced);
        stage.picture.style.transform = fx.scale === 1 ? '' : `scale(${fx.scale.toFixed(4)})`;
        stage.flash.style.opacity = fx.flash.toFixed(3);
        stage.fade.style.opacity = fx.fade.toFixed(3);
    };

    // At the display rate while the music plays. Paused there is no motion, only a cut to show
    // after a seek and videos to prepare: PAUSED_TICK_MS is enough, instead of 360 times a second
    // on a 360 Hz screen. A hidden page waits for the display either way.
    const schedule = () => {
        cancelAnimationFrame(frame);
        clearTimeout(pausedTimer);
        if ((stage?.audio.paused ?? true) && !document.hidden)
            pausedTimer = setTimeout(() => loop(performance.now()), PAUSED_TICK_MS);
        else frame = requestAnimationFrame(loop);
    };

    const loop = (now: number) => {
        schedule();
        if (!engine) return;
        const t = engine.tick();
        applyEffects(t);
        drawBackdrop(now);
        if (now - lastUi >= 33) {
            lastUi = now;
            time.value = stage?.audio.currentTime ?? t;
            const isPlaying = !(stage?.audio.paused ?? true);
            if (playing.value !== isPlaying) playing.value = isPlaying;
        }
    };

    const build = () => {
        if (!stage || !data()) return;
        engine?.destroy();
        const media = () => data()?.media ?? { scenes: {}, markers: {} };
        engine = new PmvEngine({
            audio: stage.audio,
            videos: stage.videos,
            loader: createPmvLoader(media, () => light.value),
            // Conversions are shared by the whole server: two are enough to stay ahead
            maxConversions: Math.min(2, pmv.config?.max_conversions ?? 2),
            volumes: (t) => {
                const d = data();
                const level = d
                    ? mixAt(d.settings.mix, d.rhythm.sections, t)
                    : { music: 1, original: 0 };
                const master = muted.value ? 0 : volume.value;
                return { music: level.music * master, original: level.original * master };
            },
            offset: () => offsetMs.value / 1000,
            hooks: {
                onShow,
                onMissed: (cut) => {
                    lateCuts.value = new Map(lateCuts.value).set(cut.id, -1);
                    refreshStats();
                },
                onBlocked: () => (blocked.value = true),
                onEnded: () => (playing.value = false),
            },
        });
        engine.setCuts(cuts);
    };

    const updateCuts = () => {
        const d = data();
        cuts = d ? playableEdit(d.cuts, d.media.scenes) : [];
        flashes = d ? flashTimes(cuts, d.rhythm.sections) : [];
        engine?.setCuts(cuts);
    };

    /** Called by the stage once its elements exist. */
    const attach = (elements: PmvStageElements) => {
        stage = elements;
        updateCuts();
        build();
        cancelAnimationFrame(frame);
        clearTimeout(pausedTimer);
        frame = requestAnimationFrame(loop);
    };

    watch(() => [data()?.cuts, data()?.media, data()?.rhythm.sections], updateCuts);

    /** From a user gesture: some browsers refuse otherwise. */
    const play = async () => {
        if (!engine || starting.value) return;
        blocked.value = false;
        starting.value = true;
        engine.prime();
        if (stage?.audio.ended) engine.seek(0);
        engine.resetStats();
        lateCuts.value = new Map();
        refreshStats();
        playing.value = await engine.play();
        if (stage) schedule();
        starting.value = false;
    };
    const pause = () => {
        engine?.pause();
        playing.value = false;
    };
    const toggle = () => (playing.value ? pause() : void play());
    const seek = (t: number) => {
        const end = stage?.audio.duration;
        const last = end && Number.isFinite(end) ? end - 0.05 : Infinity;
        const target = Math.min(last, Math.max(0, t));
        engine?.seek(target);
        time.value = target;
    };

    watch(volume, (v) => store(VOLUME_KEY, v));
    watch(offsetMs, (v) => store(OFFSET_KEY, v));
    watch(light, (on) => {
        store(LIGHT_KEY, on ? 1 : 0);
        const at = time.value;
        pause();
        build();
        seek(at);
    });

    onBeforeUnmount(() => {
        cancelAnimationFrame(frame);
        clearTimeout(pausedTimer);
        engine?.destroy();
        engine = null;
        stage = null;
    });

    return {
        slotsWanted,
        playing,
        starting,
        blocked,
        time,
        shownCutId,
        lateCuts,
        stats,
        volume,
        muted,
        offsetMs,
        light,
        attach,
        play,
        pause,
        toggle,
        seek,
    };
};

export type PmvPlayer = ReturnType<typeof usePmvPlayer>;
