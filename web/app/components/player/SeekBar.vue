<script setup lang="ts">
import type videojs from 'video.js';

type Player = ReturnType<typeof videojs>;

// Thin progress bar flashed at the bottom of the fullscreen player for a short time after a
// keyboard seek, while the control bar is hidden. Teleported into the video.js element so that
// it shows in fullscreen; it never takes pointer events.
const props = defineProps<{
    player: Player | null;
}>();

const { formatDuration } = useFormatter();

const visible = ref(false);
const current = ref(0);
const duration = ref(0);
const buffered = ref(0);
let hideTimer: ReturnType<typeof setTimeout> | null = null;

const read = () => {
    const p = props.player;
    if (!p) return;
    current.value = p.currentTime() ?? 0;
    duration.value = p.duration() ?? 0;
    try {
        const ranges = p.buffered();
        let end = 0;
        for (let i = 0; i < ranges.length; i++) {
            if (ranges.start(i) <= current.value + 0.5) end = Math.max(end, ranges.end(i));
        }
        buffered.value = end;
    } catch {
        buffered.value = 0;
    }
};

const hide = () => {
    visible.value = false;
    if (hideTimer) {
        clearTimeout(hideTimer);
        hideTimer = null;
    }
};

const onKeyboardSeek = () => {
    const p = props.player;
    if (!p) return;
    const state = { fullscreen: p.isFullscreen() ?? false, userActive: p.userActive() ?? false };
    if (!shouldShowSeekBar(state)) {
        hide();
        return;
    }
    read();
    visible.value = true;
    if (hideTimer) clearTimeout(hideTimer);
    hideTimer = setTimeout(hide, SEEK_BAR_VISIBLE_MS);
};

const onTimeUpdate = () => {
    if (visible.value) read();
};

const onUserActive = () => hide();

const attach = (p: Player) => {
    p.on(KEYBOARD_SEEK_EVENT, onKeyboardSeek);
    p.on(['timeupdate', 'seeked', 'progress'], onTimeUpdate);
    p.on(['useractive', 'fullscreenchange'], onUserActive);
};
const detach = (p: Player) => {
    p.off(KEYBOARD_SEEK_EVENT, onKeyboardSeek);
    p.off(['timeupdate', 'seeked', 'progress'], onTimeUpdate);
    p.off(['useractive', 'fullscreenchange'], onUserActive);
};

watch(
    () => props.player,
    (p, old) => {
        if (old) detach(old);
        hide();
        if (p) attach(p);
    },
    { immediate: true },
);
onBeforeUnmount(() => {
    if (props.player) detach(props.player);
    hide();
});

const playedPct = computed(() => seekBarPercent(current.value, duration.value));
const bufferedPct = computed(() => seekBarPercent(buffered.value, duration.value));
</script>

<template>
    <div class="vjs-seek-flash" :class="{ 'vjs-seek-flash--visible': visible }" aria-hidden="true">
        <div class="vjs-seek-flash-time">
            {{ formatDuration(current) }} / {{ formatDuration(duration) }}
        </div>
        <div class="vjs-seek-flash-track">
            <div class="vjs-seek-flash-buffered" :style="{ width: `${bufferedPct}%` }" />
            <div class="vjs-seek-flash-played" :style="{ width: `${playedPct}%` }" />
        </div>
    </div>
</template>

<style scoped>
.vjs-seek-flash {
    position: absolute;
    right: 0;
    bottom: 0;
    left: 0;
    z-index: 3;
    padding: 0 0 0;
    pointer-events: none;
    opacity: 0;
    transition: opacity 0.3s ease;
    background: linear-gradient(to top, rgba(0, 0, 0, 0.55), transparent);
}

.vjs-seek-flash--visible {
    opacity: 1;
    transition-duration: 0.1s;
}

.vjs-seek-flash-time {
    padding: 0 12px 6px;
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    font-size: 12px;
    color: rgba(255, 255, 255, 0.9);
    text-shadow: 0 1px 2px rgba(0, 0, 0, 0.8);
}

.vjs-seek-flash-track {
    position: relative;
    height: 4px;
    background: rgba(255, 255, 255, 0.2);
}

.vjs-seek-flash-buffered,
.vjs-seek-flash-played {
    position: absolute;
    top: 0;
    bottom: 0;
    left: 0;
}

.vjs-seek-flash-buffered {
    background: rgba(255, 255, 255, 0.3);
}

.vjs-seek-flash-played {
    background: var(--color-lava);
    box-shadow: 0 0 8px color-mix(in srgb, var(--color-lava) 60%, transparent);
}
</style>
