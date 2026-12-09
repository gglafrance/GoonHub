<script setup lang="ts">
import type { MosaicAudio, MosaicRange } from '~/utils/mosaic';

// Bottom controls of a mosaic tile: seek bar (range of a marker, else the scene), play/pause,
// skip back and forward, random seek, time, and the tile's own sound (volume, mute, solo).
const props = defineProps<{
    sceneId: number;
    version?: string;
    bounds: MosaicRange;
    time: number;
    paused: boolean;
    audio: MosaicAudio;
    solo: boolean;
}>();

const emit = defineEmits<{
    seek: [time: number];
    seekBy: [delta: number];
    random: [];
    toggle: [];
    'update:audio': [audio: MosaicAudio];
    solo: [];
}>();

const { formatDuration } = useFormatter();

// A marker counts from its start
const elapsed = computed(() => Math.max(0, props.time - props.bounds.start));
const total = computed(() => Math.max(0, props.bounds.end - props.bounds.start));

const buttonClass = `flex h-7 w-7 shrink-0 items-center justify-center rounded-md text-white/85
    transition-colors hover:bg-white/15 hover:text-white`;
</script>

<template>
    <div class="space-y-0.5" @click.stop>
        <MosaicTileSeekBar
            :scene-id="sceneId"
            :version="version"
            :bounds="bounds"
            :time="time"
            @seek="emit('seek', $event)"
        />
        <div class="flex flex-wrap items-center gap-x-1 gap-y-0.5">
            <button
                type="button"
                :class="buttonClass"
                :title="paused ? 'Play' : 'Pause'"
                :aria-label="paused ? 'Play' : 'Pause'"
                @click="emit('toggle')"
            >
                <Icon :name="paused ? 'heroicons:play-solid' : 'heroicons:pause-solid'" size="16" />
            </button>
            <button
                type="button"
                :class="buttonClass"
                :title="`Back ${MOSAIC_SEEK_STEP_S} s`"
                :aria-label="`Back ${MOSAIC_SEEK_STEP_S} seconds`"
                @click="emit('seekBy', -MOSAIC_SEEK_STEP_S)"
            >
                <Icon name="heroicons:backward" size="15" />
            </button>
            <button
                type="button"
                :class="buttonClass"
                :title="`Forward ${MOSAIC_SEEK_STEP_S} s`"
                :aria-label="`Forward ${MOSAIC_SEEK_STEP_S} seconds`"
                @click="emit('seekBy', MOSAIC_SEEK_STEP_S)"
            >
                <Icon name="heroicons:forward" size="15" />
            </button>
            <button
                type="button"
                :class="buttonClass"
                title="Jump to a random moment (R)"
                aria-label="Jump to a random moment"
                @click="emit('random')"
            >
                <Icon name="heroicons:arrows-right-left" size="15" />
            </button>
            <span class="hidden px-1 font-mono text-[10px] text-white/80 @[22rem]:inline">
                {{ formatDuration(elapsed) }} / {{ formatDuration(total) }}
            </span>
            <MosaicAudioControl
                class="ml-auto"
                :audio="audio"
                label="this tile"
                soloable
                :solo="solo"
                @update:audio="emit('update:audio', $event)"
                @solo="emit('solo')"
            />
        </div>
    </div>
</template>
