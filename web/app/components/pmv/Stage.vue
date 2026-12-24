<script setup lang="ts">
import type { PmvPlayer } from '~/composables/usePmvPlayer';

// The picture of a PMV (docs/PMV.md "Playback"): the pool of video elements of the player,
// stacked, one visible at a time, over a blurred copy of the picture, under the effects.
const props = defineProps<{ player: PmvPlayer; audioUrl: string }>();

const audio = ref<HTMLAudioElement | null>(null);
const videos = ref<HTMLVideoElement[]>([]);
const picture = ref<HTMLElement | null>(null);
const flash = ref<HTMLElement | null>(null);
const fade = ref<HTMLElement | null>(null);
const backdrop = ref<HTMLCanvasElement | null>(null);

onMounted(() => {
    if (!audio.value || !picture.value || !flash.value || !fade.value || !backdrop.value) return;
    props.player.attach({
        audio: audio.value,
        videos: videos.value,
        picture: picture.value,
        flash: flash.value,
        fade: fade.value,
        backdrop: backdrop.value,
    });
});

const slots = props.player.slotsWanted();
const { blocked, starting } = props.player;
</script>

<template>
    <div class="bg-void relative overflow-hidden select-none">
        <audio ref="audio" :src="audioUrl" preload="auto" />
        <div ref="picture" class="absolute inset-0 will-change-transform">
            <canvas
                ref="backdrop"
                width="64"
                height="36"
                class="absolute inset-0 h-full w-full scale-110 opacity-0 blur-2xl brightness-50"
                aria-hidden="true"
            />
            <video
                v-for="n in slots"
                :key="n"
                ref="videos"
                class="absolute inset-0 h-full w-full"
                muted
                playsinline
                disablepictureinpicture
                disableremoteplayback
                preload="auto"
                tabindex="-1"
            />
        </div>
        <div ref="fade" class="pointer-events-none absolute inset-0 bg-black opacity-0" />
        <div ref="flash" class="pointer-events-none absolute inset-0 bg-white opacity-0" />
        <button
            type="button"
            class="absolute inset-0 cursor-default"
            aria-label="Play or pause"
            @click="player.toggle()"
        />
        <div
            v-if="starting"
            class="pointer-events-none absolute inset-0 flex items-center justify-center"
        >
            <LoadingSpinner />
        </div>
        <div
            v-if="blocked"
            class="absolute inset-0 flex flex-col items-center justify-center gap-3 bg-black/70 p-4
                text-center"
        >
            <p class="max-w-sm text-sm text-white">
                Your browser stopped the playback. Low power mode or an autoplay setting can block
                videos.
            </p>
            <button
                type="button"
                class="bg-lava hover:bg-lava-glow rounded-lg px-4 py-2 text-xs font-semibold
                    text-white"
                @click="player.play()"
            >
                Play
            </button>
        </div>
        <slot />
    </div>
</template>
