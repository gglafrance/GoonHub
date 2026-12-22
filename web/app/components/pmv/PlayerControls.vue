<script setup lang="ts">
import type { PmvPlayer } from '~/composables/usePmvPlayer';

// Controls under or over the picture: play, position, volume, and the options of this device
// (light mode, sound delay).
const props = defineProps<{ player: PmvPlayer; duration: number }>();
const { playing, time, volume, muted, offsetMs, light } = props.player;

const options = ref(false);
const percent = computed(() =>
    props.duration > 0 ? Math.min(100, (time.value / props.duration) * 100) : 0,
);
const onSeek = (e: Event) => props.player.seek(Number((e.target as HTMLInputElement).value));
const button = `text-dim flex h-9 w-9 shrink-0 items-center justify-center rounded-lg
    transition-colors hover:text-white`;
</script>

<template>
    <div class="relative flex items-center gap-2">
        <button
            type="button"
            class="bg-lava hover:bg-lava-glow flex h-9 w-9 shrink-0 items-center justify-center
                rounded-full text-white"
            :aria-label="playing ? 'Pause' : 'Play'"
            @click="player.toggle()"
        >
            <Icon :name="playing ? 'heroicons:pause-solid' : 'heroicons:play-solid'" size="16" />
        </button>
        <span class="text-dim font-mono text-[11px] whitespace-nowrap">
            {{ formatPmvTime(time) }} / {{ formatPmvTime(duration) }}
        </span>
        <input
            type="range"
            min="0"
            :max="duration"
            step="0.1"
            :value="time"
            class="accent-lava min-w-0 flex-1"
            :aria-valuetext="`${Math.round(percent)}%`"
            aria-label="Position"
            @input="onSeek"
        />
        <button
            type="button"
            :class="button"
            :aria-label="muted ? 'Unmute' : 'Mute'"
            @click="muted = !muted"
        >
            <Icon
                :name="
                    muted || volume === 0 ? 'heroicons:speaker-x-mark' : 'heroicons:speaker-wave'
                "
                size="16"
            />
        </button>
        <input
            v-model.number="volume"
            type="range"
            min="0"
            max="1"
            step="0.01"
            class="accent-lava hidden w-20 sm:block"
            aria-label="Volume"
        />
        <button
            type="button"
            :class="button"
            aria-label="Playback options of this device"
            :aria-expanded="options"
            @click="options = !options"
        >
            <Icon name="heroicons:cog-6-tooth" size="16" />
        </button>
        <slot />
        <div
            v-if="options"
            class="border-border bg-panel absolute right-0 bottom-11 z-20 w-72 space-y-3 rounded-lg
                border p-3 text-xs shadow-xl"
        >
            <label class="flex items-center justify-between gap-3">
                <span>
                    <span class="block font-medium text-white">Light mode</span>
                    <span class="text-dim text-[11px]">
                        Short previews of the markers instead of the full videos, for a slow
                        connection or a phone.
                    </span>
                </span>
                <UiToggle v-model="light" />
            </label>
            <label class="block space-y-1">
                <span class="flex justify-between font-medium text-white">
                    Picture offset
                    <span class="text-dim font-mono">{{ offsetMs }} ms</span>
                </span>
                <input
                    v-model.number="offsetMs"
                    type="range"
                    min="-400"
                    max="400"
                    step="10"
                    class="accent-lava w-full"
                />
                <span class="text-dim block text-[11px]">
                    When the cuts seem ahead of the sound (wireless headphones), move it to the
                    left. Kept on this device.
                </span>
            </label>
        </div>
    </div>
</template>
