<script setup lang="ts">
import type { MosaicAudio } from '~/utils/mosaic';

// Bottom bar of the TV screen: play, position in the programme, live state, sound, channels up
// and down, fullscreen.
defineProps<{
    /** A video is shown: it can be paused, and has a position */
    playable: boolean;
    paused: boolean;
    live: boolean;
    time: number;
    duration: number;
    liveAt: number | null;
    earliest: number;
    allowRestart: boolean;
    audio: MosaicAudio;
    fullscreen: boolean;
    /** Whether the chat is shown, null when there is none to show */
    chat: boolean | null;
    unread: number;
}>();

const emit = defineEmits<{
    toggle: [];
    seek: [target: number];
    restart: [];
    live: [];
    step: [by: number];
    'update:audio': [audio: MosaicAudio];
    fullscreen: [];
    chat: [];
}>();

const button =
    'flex h-9 w-9 shrink-0 items-center justify-center rounded-lg text-white/90 transition-colors hover:bg-white/15 hover:text-white';
</script>

<template>
    <div class="space-y-1" @click.stop @dblclick.stop>
        <TvProgressBar
            v-if="playable && duration > 0"
            :time="time"
            :duration="duration"
            :live-at="liveAt"
            :earliest="earliest"
            @seek="emit('seek', $event)"
        />
        <div class="flex items-center gap-1">
            <button
                type="button"
                :class="button"
                class="disabled:opacity-40"
                :disabled="!playable"
                :title="paused ? 'Play' : 'Pause'"
                :aria-label="paused ? 'Play' : 'Pause'"
                @click="emit('toggle')"
            >
                <Icon :name="paused ? 'heroicons:play-solid' : 'heroicons:pause-solid'" size="20" />
            </button>
            <button
                v-if="allowRestart && playable"
                type="button"
                :class="button"
                title="Start from the beginning"
                aria-label="Start from the beginning"
                @click="emit('restart')"
            >
                <Icon name="heroicons:backward" size="18" />
            </button>
            <MosaicAudioControl
                :audio="audio"
                label="the TV"
                slider-class="hidden w-20 sm:block"
                @update:audio="emit('update:audio', $event)"
            />
            <span
                v-if="live"
                class="ml-1 flex items-center gap-1.5 text-[11px] font-semibold text-white"
            >
                <span class="bg-lava h-2 w-2 rounded-full" />
                Live
            </span>
            <button
                v-else
                type="button"
                class="bg-lava hover:bg-lava-glow text-on-lava ml-1 rounded-lg px-2.5 py-1
                    text-[11px] font-semibold whitespace-nowrap"
                @click="emit('live')"
            >
                Back to live
            </button>
            <div class="ml-auto flex items-center gap-1">
                <button
                    v-if="chat !== null"
                    type="button"
                    :class="[button, { 'text-lava': chat }]"
                    class="relative"
                    :title="chat ? 'Hide the chat' : 'Show the chat'"
                    :aria-label="chat ? 'Hide the chat' : 'Show the chat'"
                    :aria-pressed="chat"
                    @click="emit('chat')"
                >
                    <Icon name="heroicons:chat-bubble-left-right" size="18" />
                    <span
                        v-if="unread && !chat"
                        class="bg-lava absolute top-1.5 right-1.5 h-2 w-2 rounded-full"
                    />
                </button>
                <button
                    type="button"
                    :class="button"
                    title="Previous channel"
                    aria-label="Previous channel"
                    @click="emit('step', -1)"
                >
                    <Icon name="heroicons:chevron-down" size="20" />
                </button>
                <button
                    type="button"
                    :class="button"
                    title="Next channel"
                    aria-label="Next channel"
                    @click="emit('step', 1)"
                >
                    <Icon name="heroicons:chevron-up" size="20" />
                </button>
                <button
                    type="button"
                    :class="button"
                    :title="fullscreen ? 'Leave fullscreen' : 'Fullscreen'"
                    :aria-label="fullscreen ? 'Leave fullscreen' : 'Fullscreen'"
                    @click="emit('fullscreen')"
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
