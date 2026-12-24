<script setup lang="ts">
import type { SwipeCard } from '~/types/swipe';

// Picture of a card: its preview playing without sound when it is the card to swipe, else the
// thumbnail. A tap on the sides seeks, in the middle turns the sound on or off (utils/swipe.ts
// swipeTapZone). With reduced motion the preview waits for a tap.
const props = defineProps<{
    card: SwipeCard;
    active: boolean;
    // Loaded ahead: the preview of the next card
    preload: boolean;
    sound: boolean;
    volume: number;
    reducedMotion: boolean;
}>();
const emit = defineEmits<{ 'update:sound': [on: boolean] }>();

const SEEK_SHARE = 0.2;

const video = ref<HTMLVideoElement | null>(null);
const failed = ref(false);
const playing = ref(false);
const position = ref(0);
// Side of the last seek, shown for a moment
const seeked = ref<'back' | 'forward' | null>(null);
let seekTimer: ReturnType<typeof setTimeout> | null = null;

const hasPreview = computed(() => !!props.card.preview_url && !failed.value);
const mounted = computed(() => hasPreview.value && (props.active || props.preload));

async function play() {
    const el = video.value;
    if (!el) return;
    el.muted = !props.sound;
    el.volume = props.volume / 100;
    try {
        await el.play();
    } catch {
        // Sound needs a first interaction with the page: start without it
        if (el.muted) return;
        emit('update:sound', false);
        el.muted = true;
        await el.play().catch(() => {});
    }
}

watch(
    [() => props.active, video],
    ([active, el]) => {
        if (!el) return;
        if (active && !props.reducedMotion) void play();
        else el.pause();
    },
    { flush: 'post' },
);
watch([() => props.sound, () => props.volume], () => {
    const el = video.value;
    if (!el) return;
    el.muted = !props.sound;
    el.volume = props.volume / 100;
});

function seek(side: 'back' | 'forward') {
    const el = video.value;
    if (!el || !Number.isFinite(el.duration)) return;
    const step = el.duration * SEEK_SHARE * (side === 'back' ? -1 : 1);
    el.currentTime = (el.currentTime + step + el.duration) % el.duration;
    seeked.value = side;
    if (seekTimer) clearTimeout(seekTimer);
    seekTimer = setTimeout(() => (seeked.value = null), 450);
}

function toggleSound() {
    if (!hasPreview.value) return;
    if (!playing.value) void play();
    else emit('update:sound', !props.sound);
}

/** A tap at a horizontal position of the card. */
function tap(x: number, width: number) {
    const zone = swipeTapZone(x, width);
    if (zone === 'sound') toggleSound();
    else seek(zone);
}

function onTimeUpdate() {
    const el = video.value;
    if (el?.duration) position.value = el.currentTime / el.duration;
}

onBeforeUnmount(() => {
    if (seekTimer) clearTimeout(seekTimer);
});

defineExpose({ tap, seek, toggleSound });
</script>

<template>
    <div class="relative h-full w-full overflow-hidden bg-black">
        <img
            v-if="card.thumbnail_url"
            :src="card.thumbnail_url"
            alt=""
            draggable="false"
            class="absolute inset-0 h-full w-full object-contain"
        />
        <video
            v-if="mounted"
            ref="video"
            :src="card.preview_url"
            :poster="card.thumbnail_url"
            class="absolute inset-0 h-full w-full object-contain"
            muted
            loop
            playsinline
            disablepictureinpicture
            preload="auto"
            @play="playing = true"
            @pause="playing = false"
            @timeupdate="onTimeUpdate"
            @error="failed = true"
        />
        <template v-if="active && hasPreview">
            <div class="absolute inset-x-0 top-0 h-0.5 bg-white/15">
                <div class="bg-lava h-full" :style="{ width: `${position * 100}%` }" />
            </div>
            <span
                class="absolute top-3 right-3 flex h-8 w-8 items-center justify-center rounded-full
                    bg-black/60 text-white"
            >
                <Icon
                    :name="
                        !playing
                            ? 'heroicons:play'
                            : sound
                              ? 'heroicons:speaker-wave'
                              : 'heroicons:speaker-x-mark'
                    "
                    size="15"
                />
            </span>
            <span
                v-if="seeked"
                class="absolute top-1/2 flex h-12 w-12 -translate-y-1/2 items-center justify-center
                    rounded-full bg-black/60 text-white"
                :class="seeked === 'back' ? 'left-6' : 'right-6'"
            >
                <Icon
                    :name="seeked === 'back' ? 'heroicons:backward' : 'heroicons:forward'"
                    size="20"
                />
            </span>
        </template>
    </div>
</template>
