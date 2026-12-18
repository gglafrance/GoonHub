<script setup lang="ts">
import type { MosaicAudio } from '~/utils/mosaic';

// Sound of a mosaic tile, or the master sound of the page: a mute toggle and a volume slider
// (any number of tiles can be heard together). Alt+click on the toggle of a tile plays it solo.
const props = withDefaults(
    defineProps<{
        audio: MosaicAudio;
        label: string;
        /** Width class of the slider */
        sliderClass?: string;
        /** Show the solo button (tiles) */
        soloable?: boolean;
        solo?: boolean;
    }>(),
    { sliderClass: 'w-16 sm:w-20', soloable: false, solo: false },
);

const emit = defineEmits<{
    'update:audio': [audio: MosaicAudio];
    solo: [];
}>();

const percent = computed(() => Math.round(props.audio.volume * 100));
const silent = computed(() => props.audio.muted || props.audio.volume <= 0);
const icon = computed(() => {
    if (silent.value) return 'heroicons:speaker-x-mark';
    return 'heroicons:speaker-wave';
});

const toggle = (e: MouseEvent) => {
    if (e.altKey && props.soloable) {
        emit('solo');
        return;
    }
    emit('update:audio', silent.value ? unmuted(props.audio) : { ...props.audio, muted: true });
};

const onInput = (e: Event) => {
    const volume = Number((e.target as HTMLInputElement).value) / 100;
    // Moving the slider turns the sound on (to 0: off)
    emit('update:audio', { volume, muted: volume <= 0 });
};

const onWheel = (e: WheelEvent) => {
    const step = e.deltaY < 0 ? MOSAIC_VOLUME_STEP : -MOSAIC_VOLUME_STEP;
    const volume = Math.min(1, Math.max(0, props.audio.volume + step));
    emit('update:audio', { volume, muted: volume <= 0 });
};
</script>

<template>
    <div class="flex items-center gap-1" @click.stop @wheel.prevent.stop="onWheel">
        <button
            type="button"
            class="flex h-7 w-7 shrink-0 items-center justify-center rounded-md transition-colors
                hover:bg-white/10"
            :class="silent ? 'text-dim hover:text-white' : 'text-white'"
            :title="`${silent ? 'Unmute' : 'Mute'} ${label}${soloable ? ' (Alt+click: solo)' : ''}`"
            :aria-label="`${silent ? 'Unmute' : 'Mute'} ${label}`"
            :aria-pressed="!silent"
            @click="toggle"
        >
            <Icon :name="icon" size="16" />
        </button>
        <input
            type="range"
            min="0"
            max="100"
            step="1"
            :value="percent"
            class="accent-lava h-1 cursor-pointer"
            :class="[sliderClass, { 'opacity-50': audio.muted }]"
            :aria-label="`${label} volume`"
            :title="`${percent}%`"
            @input="onInput"
        />
        <button
            v-if="soloable"
            type="button"
            class="flex h-6 shrink-0 items-center justify-center rounded-md border px-1.5 font-mono
                text-[10px] font-semibold transition-colors"
            :class="
                solo
                    ? 'border-lava/50 bg-lava/20 text-lava'
                    : 'text-dim border-white/15 hover:border-white/30 hover:text-white'
            "
            :title="solo ? 'Back to the previous mix' : 'Solo: hear only this tile'"
            :aria-pressed="solo"
            aria-label="Solo"
            @click="emit('solo')"
        >
            S
        </button>
    </div>
</template>
