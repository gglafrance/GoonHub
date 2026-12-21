import type { MosaicAudio } from '~/utils/mosaic';

/**
 * Sound of the TV (docs/TV_CHANNELS.md): one volume for every channel, remembered by the browser
 * (stores/tv.ts). When the browser refuses to start with sound, the TV is muted until the first
 * click or key.
 */
export const useTvSound = (video: Ref<HTMLVideoElement | null>) => {
    const tv = useTvStore();
    const blocked = ref(false);

    const audio = computed<MosaicAudio>({
        get: () => ({ volume: tv.volume, muted: tv.muted }),
        set: (next) => {
            tv.volume = next.volume;
            tv.muted = next.muted;
        },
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

    /** The browser refused to play with sound: plays muted, which is always allowed. */
    const block = (play: () => void) => {
        if (blocked.value) return;
        blocked.value = true;
        document.addEventListener('pointerdown', unblock, { capture: true });
        document.addEventListener('keydown', unblock, { capture: true });
        void nextTick(play);
    };

    const toggleMute = () => {
        audio.value = isAudible(audio.value, 1)
            ? { ...audio.value, muted: true }
            : unmuted(audio.value);
    };
    const step = (delta: number) => {
        const volume = Math.min(1, Math.max(0, audio.value.volume + delta));
        audio.value = {
            volume,
            muted: delta > 0 ? volume <= 0 : audio.value.muted || volume <= 0,
        };
    };

    onBeforeUnmount(unblock);

    return { audio, blocked, block, toggleMute, step };
};
