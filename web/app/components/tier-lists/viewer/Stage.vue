<script setup lang="ts">
import type { TierViewerPlayer } from '~/composables/useTierViewerPlayer';

// The screen of the viewer: the video, or the picture of an actor or studio without any, and its
// controls. Mouse: a click pauses, a double click is fullscreen. Touch: a tap shows the
// controls, a swipe to the side goes to the next or previous item.
const props = defineProps<{
    player: TierViewerPlayer;
    /** Gives the video element to the player */
    bindVideo: (el: unknown) => void;
    poster: string | null;
    hasPrevious: boolean;
    hasNext: boolean;
}>();
const emit = defineEmits<{ step: [by: 1 | -1] }>();
const autoNext = defineModel<boolean>('autoNext', { required: true });

const { formatDuration } = useFormatter();
const { scene, status, bounds, time, paused, buffering, notice, audio, blocked } = props.player;
const version = computed(() =>
    scene.value?.updated_at ? String(new Date(scene.value.updated_at).getTime()) : undefined,
);

const root = ref<HTMLElement | null>(null);
const fullscreen = ref(false);
const onFullscreen = () => (fullscreen.value = document.fullscreenElement === root.value);
async function toggleFullscreen() {
    if (document.fullscreenElement) {
        await document.exitFullscreen().catch(() => {});
        return;
    }
    if (root.value?.requestFullscreen) {
        await root.value.requestFullscreen().catch(() => {});
        return;
    }
    // iPhone: only the video itself goes fullscreen
    const video = root.value?.querySelector('video') as
        | (HTMLVideoElement & { webkitEnterFullscreen?: () => void })
        | null
        | undefined;
    video?.webkitEnterFullscreen?.();
}

// Controls, hidden after a moment without a move
const CONTROLS_MS = 2600;
const active = ref(false);
let timer: ReturnType<typeof setTimeout> | null = null;
function hide() {
    if (timer) clearTimeout(timer);
    active.value = false;
}
function poke() {
    if (timer) clearTimeout(timer);
    active.value = true;
    timer = setTimeout(hide, CONTROLS_MS);
}
const showControls = computed(
    () => status.value === 'ready' && !notice.value && (active.value || paused.value),
);

// Shown for a moment when something new plays
watch(status, (s) => s === 'ready' && poke());

let start: { x: number; y: number } | null = null;
let touchedAt = 0;
function onPointerdown(e: PointerEvent) {
    start = e.pointerType === 'mouse' || !e.isPrimary ? null : { x: e.clientX, y: e.clientY };
}
function onPointerup(e: PointerEvent) {
    if (!start || !e.isPrimary) return;
    const [dx, dy] = [e.clientX - start.x, e.clientY - start.y];
    start = null;
    touchedAt = Date.now();
    if (Math.abs(dx) > 60 && Math.abs(dx) > Math.abs(dy) * 1.5) emit('step', dx < 0 ? 1 : -1);
    else if (Math.hypot(dx, dy) < 12) {
        if (active.value) hide();
        else poke();
    }
}
function onClick() {
    // The click a tap makes afterwards
    if (Date.now() - touchedAt > 700) props.player.toggle();
}
onMounted(() => document.addEventListener('fullscreenchange', onFullscreen));
onBeforeUnmount(() => {
    document.removeEventListener('fullscreenchange', onFullscreen);
    if (document.fullscreenElement === root.value && root.value) {
        void document.exitFullscreen().catch(() => {});
    }
    hide();
});
defineExpose({ toggleFullscreen, poke });

const button = `flex h-9 w-9 shrink-0 items-center justify-center rounded-lg text-white/90
    transition-colors hover:bg-white/15 hover:text-white disabled:opacity-30`;
</script>

<template>
    <div
        ref="root"
        class="relative h-full w-full touch-pan-y overflow-hidden bg-black select-none"
        :class="{ 'cursor-none': fullscreen && !showControls }"
        @pointerdown="onPointerdown"
        @pointerup="onPointerup"
        @pointercancel="start = null"
        @pointermove="$event.pointerType === 'mouse' && poke()"
        @pointerleave="$event.pointerType === 'mouse' && hide()"
        @click="onClick"
        @dblclick="toggleFullscreen"
    >
        <img
            v-if="poster && status !== 'ready'"
            :src="poster"
            alt=""
            class="absolute inset-0 h-full w-full object-contain"
            :class="{ 'opacity-60': status !== 'empty' }"
        />
        <video
            v-show="status === 'ready'"
            :ref="bindVideo"
            class="absolute inset-0 h-full w-full object-contain"
            :poster="poster ?? undefined"
            playsinline
            preload="auto"
        />
        <div
            v-if="status === 'loading' || (status === 'ready' && buffering && !paused)"
            class="pointer-events-none absolute inset-0 flex items-center justify-center"
        >
            <Icon name="svg-spinners:90-ring-with-bg" size="30" class="text-white/70" />
        </div>
        <div
            v-if="status === 'error'"
            class="absolute inset-0 flex flex-col items-center justify-center gap-2 bg-black/60"
        >
            <p class="text-xs text-white/80">This video could not be loaded</p>
            <button
                type="button"
                class="border-border rounded-lg border px-3 py-1.5 text-xs text-white/80
                    hover:text-white"
                @click.stop="player.reload()"
            >
                Try again
            </button>
        </div>
        <PlayerPlaybackNotice
            v-if="notice && status === 'ready'"
            :notice="notice"
            @retry="player.retry()"
        />
        <div
            v-if="blocked && isAudible(audio, 1) && status === 'ready'"
            class="pointer-events-none absolute top-4 left-1/2 z-10 -translate-x-1/2 rounded-full
                bg-black/75 px-3 py-1.5 text-xs whitespace-nowrap text-white"
        >
            <Icon name="heroicons:speaker-x-mark" size="13" class="mr-1 align-[-2px]" />
            Click to turn the sound on
        </div>

        <!-- Previous and next, on the sides -->
        <button
            v-for="side in [-1, 1] as const"
            v-show="side < 0 ? hasPrevious : hasNext"
            :key="side"
            type="button"
            class="hover:bg-lava absolute top-1/2 z-20 flex h-11 w-11 -translate-y-1/2 items-center
                justify-center rounded-full bg-black/55 text-white transition"
            :class="[
                side < 0 ? 'left-2 sm:left-4' : 'right-2 sm:right-4',
                active || paused || status !== 'ready' ? '' : 'pointer-events-none opacity-0',
            ]"
            :title="side < 0 ? 'Previous (↑)' : 'Next (↓)'"
            :aria-label="side < 0 ? 'Previous item' : 'Next item'"
            @pointerup.stop
            @click.stop="emit('step', side)"
            @dblclick.stop
        >
            <Icon
                :name="side < 0 ? 'heroicons:chevron-left' : 'heroicons:chevron-right'"
                size="22"
            />
        </button>

        <div
            class="absolute inset-x-0 bottom-0 z-20 bg-linear-to-t from-black/85 to-transparent px-3
                pt-8 pb-2 transition-opacity"
            :class="showControls ? '' : 'pointer-events-none opacity-0'"
            @pointerdown.stop
            @pointerup.stop="poke"
            @click.stop
            @dblclick.stop
        >
            <MosaicTileSeekBar
                v-if="scene"
                :scene-id="scene.id"
                :version="version"
                :bounds="bounds"
                :time="time"
                @seek="player.seek"
            />
            <div class="flex items-center gap-1">
                <button
                    type="button"
                    :class="button"
                    :title="paused ? 'Play (Space)' : 'Pause (Space)'"
                    :aria-label="paused ? 'Play' : 'Pause'"
                    @click="player.toggle()"
                >
                    <Icon
                        :name="paused ? 'heroicons:play-solid' : 'heroicons:pause-solid'"
                        size="20"
                    />
                </button>
                <MosaicAudioControl
                    :audio="audio"
                    label="the viewer"
                    slider-class="hidden w-20 sm:block"
                    @update:audio="audio = $event"
                />
                <span class="ml-1 text-[11px] whitespace-nowrap text-white/80 tabular-nums">
                    {{ formatDuration(time) }} / {{ formatDuration(bounds.end) }}
                </span>
                <button
                    type="button"
                    class="ml-auto flex h-8 items-center gap-1.5 rounded-lg px-2 text-[11px]
                        font-medium transition-colors hover:bg-white/15"
                    :class="autoNext ? 'text-lava' : 'text-white/70'"
                    :aria-pressed="autoNext"
                    title="Go on to the next one by itself"
                    @click="autoNext = !autoNext"
                >
                    <Icon name="heroicons:forward" size="16" />
                    <span class="hidden sm:inline">Auto next {{ autoNext ? 'on' : 'off' }}</span>
                </button>
                <button
                    type="button"
                    :class="button"
                    :title="fullscreen ? 'Leave fullscreen (F)' : 'Fullscreen (F)'"
                    :aria-label="fullscreen ? 'Leave fullscreen' : 'Fullscreen'"
                    @click="toggleFullscreen"
                >
                    <Icon
                        :name="
                            fullscreen
                                ? 'heroicons:arrows-pointing-in'
                                : 'heroicons:arrows-pointing-out'
                        "
                        size="18"
                    />
                </button>
            </div>
        </div>
    </div>
</template>
