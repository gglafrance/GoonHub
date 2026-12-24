<script setup lang="ts">
import type { useTvPlayer } from '~/composables/useTvPlayer';
import type { useTvSound } from '~/composables/useTvSound';

// Screen of the TV (docs/TV_CHANNELS.md): the video of the channel, or what replaces it
// (TvScreenCard), the banner of the channel, the number being typed and the controls. Mouse: the
// controls show on movement, double-click for fullscreen. Touch: tap for the controls, swipe up
// or down to zap.
const props = defineProps<{
    player: ReturnType<typeof useTvPlayer>;
    sound: ReturnType<typeof useTvSound>;
    /** Gives the video element to the player */
    bindVideo: (el: unknown) => void;
    typed: string;
    unknown: boolean;
    fullscreen: boolean;
    /** Chat shown beside the screen, null: none */
    chat: boolean | null;
    unread: number;
}>();

const emit = defineEmits<{
    step: [by: number];
    fullscreen: [];
    retry: [];
    chat: [];
}>();

const CONTROLS_MS = 3000;
const BANNER_MS = 5000;

const tv = useTvStore();
const { channel, entry, next, scene, screen, live, viewers, earliest, time, paused, buffering } =
    props.player;
const { notice } = props.player;
const { audio, blocked } = props.sound;

const now = computed(() => tv.time);
const poster = computed(() =>
    scene.value?.thumbnail_path ? `/thumbnails/${scene.value.id}?size=md` : undefined,
);
const duration = computed(() => scene.value?.duration ?? 0);
const liveAt = computed(() => {
    if (!entry.value) return null;
    const over = new Date(entry.value.ends_at).getTime() <= now.value;
    return over ? null : Math.min(liveOffset(entry.value, now.value), duration.value);
});

// Controls and banner, hidden after a moment

const active = ref(false);
const banner = ref(false);
let activeTimer: ReturnType<typeof setTimeout> | null = null;
let bannerTimer: ReturnType<typeof setTimeout> | null = null;

const hideControls = () => {
    if (activeTimer) clearTimeout(activeTimer);
    active.value = false;
};
const poke = () => {
    hideControls();
    active.value = true;
    activeTimer = setTimeout(hideControls, CONTROLS_MS);
};
const showBanner = () => {
    if (bannerTimer) clearTimeout(bannerTimer);
    banner.value = true;
    bannerTimer = setTimeout(() => (banner.value = false), BANNER_MS);
};
watch(
    () => channel.value?.id,
    (id) => id && showBanner(),
    { immediate: true },
);

const showControls = computed(
    () => active.value || (screen.value === 'video' && paused.value && !buffering.value),
);
const showBannerNow = computed(
    () => !!channel.value && screen.value !== 'error' && (banner.value || showControls.value),
);

// Gestures

let start: { x: number; y: number; at: number } | null = null;
const onPointerDown = (e: PointerEvent) => {
    start =
        e.pointerType === 'mouse' || !e.isPrimary
            ? null
            : { x: e.clientX, y: e.clientY, at: Date.now() };
};
const onPointerUp = (e: PointerEvent) => {
    if (!start || !e.isPrimary) return;
    const step = swipeStep(e.clientX - start.x, e.clientY - start.y, Date.now() - start.at);
    const moved = Math.hypot(e.clientX - start.x, e.clientY - start.y) > 12;
    start = null;
    if (step !== 0) emit('step', step);
    else if (!moved) {
        if (active.value) hideControls();
        else poke();
    }
};
const onPointerMove = (e: PointerEvent) => {
    if (e.pointerType === 'mouse') poke();
};
const onPointerLeave = (e: PointerEvent) => {
    if (e.pointerType === 'mouse') hideControls();
};

onBeforeUnmount(() => {
    hideControls();
    if (bannerTimer) clearTimeout(bannerTimer);
});

defineExpose({ showBanner, poke });
</script>

<template>
    <div
        class="relative h-full w-full touch-none overflow-hidden bg-black select-none"
        :class="{ 'cursor-none': fullscreen && !showControls }"
        @pointerdown="onPointerDown"
        @pointerup="onPointerUp"
        @pointercancel="start = null"
        @pointermove="onPointerMove"
        @pointerleave="onPointerLeave"
        @dblclick="emit('fullscreen')"
    >
        <video
            v-show="screen === 'video'"
            :ref="bindVideo"
            class="absolute inset-0 h-full w-full object-contain"
            :poster="poster"
            playsinline
            preload="auto"
        />
        <TvScreenCard
            v-if="screen !== 'video'"
            :screen="screen"
            :channel="channel"
            :next="next"
            :now="now"
            :bumper="tv.status?.bumper ?? true"
            @retry="emit('retry')"
        />
        <div
            v-else-if="buffering && !paused"
            class="pointer-events-none absolute inset-0 flex items-center justify-center"
        >
            <Icon name="svg-spinners:90-ring-with-bg" size="28" class="text-white/70" />
        </div>
        <PlayerPlaybackNotice
            v-if="notice && screen === 'video'"
            :notice="notice"
            @retry="player.retry()"
        />

        <div
            v-if="blocked && isAudible(audio, 1) && screen === 'video'"
            class="pointer-events-none absolute top-1/2 left-1/2 z-10 -translate-x-1/2
                -translate-y-1/2 rounded-full bg-black/70 px-3 py-1.5 text-xs whitespace-nowrap
                text-white"
        >
            <Icon name="heroicons:speaker-x-mark" size="13" class="mr-1 align-[-2px]" />
            Click to turn the sound on
        </div>

        <!-- What floats over the video -->
        <slot />

        <!-- Channel number being typed -->
        <div
            v-if="typed"
            class="pointer-events-none absolute top-4 right-4 z-40 rounded-lg bg-black/75 px-4 py-2
                text-right text-white"
        >
            <p class="font-mono text-3xl font-semibold tabular-nums">{{ typed }}</p>
            <p v-if="unknown" class="text-[11px] text-white/70">No such channel</p>
        </div>

        <div
            class="pointer-events-none absolute inset-x-0 bottom-0 z-30 flex flex-col gap-2 p-2
                sm:p-4"
        >
            <Transition name="tv-fade">
                <TvBanner
                    v-if="showBannerNow"
                    :channel="channel!"
                    :entry="entry"
                    :next="next"
                    :now="now"
                    :viewers="viewers"
                />
            </Transition>
            <Transition name="tv-fade">
                <div
                    v-if="showControls && $slots.actions"
                    class="pointer-events-auto self-start rounded-xl bg-black/75 px-2 py-1.5
                        backdrop-blur-sm"
                    @pointerdown.stop
                    @pointerup.stop
                    @dblclick.stop
                >
                    <slot name="actions" />
                </div>
            </Transition>
            <Transition name="tv-fade">
                <TvControls
                    v-if="showControls && channel"
                    class="pointer-events-auto rounded-xl bg-black/75 px-2 py-1.5 backdrop-blur-sm"
                    :playable="screen === 'video' && !notice"
                    :paused="paused"
                    :live="live"
                    :time="time"
                    :duration="duration"
                    :live-at="liveAt"
                    :earliest="earliest"
                    :allow-restart="tv.status?.allow_restart ?? false"
                    :audio="audio"
                    :fullscreen="fullscreen"
                    :chat="chat"
                    :unread="unread"
                    @pointerdown.stop
                    @pointerup.stop
                    @toggle="player.toggle()"
                    @seek="player.seek"
                    @restart="player.restart()"
                    @live="player.backToLive()"
                    @step="emit('step', $event)"
                    @update:audio="audio = $event"
                    @fullscreen="emit('fullscreen')"
                    @chat="emit('chat')"
                />
            </Transition>
        </div>
    </div>
</template>

<style scoped>
.tv-fade-enter-active,
.tv-fade-leave-active {
    transition: opacity 0.2s ease;
}

.tv-fade-enter-from,
.tv-fade-leave-to {
    opacity: 0;
}

@media (prefers-reduced-motion: reduce) {
    .tv-fade-enter-active,
    .tv-fade-leave-active {
        transition: none;
    }
}
</style>
