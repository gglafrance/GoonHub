<script setup lang="ts">
import type { PlaybackNotice } from '~/types/scene';

// Overlay of the mini-player video: expand and close at the top, play/pause in the middle, the
// progress bar at the bottom (click or drag to seek). Shown on hover, while paused, and for a few
// seconds after a tap on touch screens (`shown`).
const props = defineProps<{
    playing: boolean;
    ended: boolean;
    waiting: boolean;
    currentTime: number;
    duration: number;
    notice: PlaybackNotice | null;
    shown: boolean;
}>();

const emit = defineEmits<{
    toggle: [];
    expand: [];
    close: [];
    seek: [time: number];
    retry: [];
}>();

const progress = computed(() =>
    props.duration > 0 ? Math.min(100, (props.currentTime / props.duration) * 100) : 0,
);

const noticeText = computed(() => {
    switch (props.notice?.kind) {
        case 'limit':
            return 'All conversion slots are busy';
        case 'disabled':
            return props.notice.reason || 'This file cannot be played here';
        case 'failed':
            return 'The conversion failed';
        default:
            return '';
    }
});

// Seeking on the progress bar: a click, or a drag (the time follows the pointer, the seek is
// sent on release)
const bar = ref<HTMLElement | null>(null);
const dragTime = ref<number | null>(null);

const timeAt = (clientX: number) => {
    const el = bar.value;
    if (!el || props.duration <= 0) return 0;
    const rect = el.getBoundingClientRect();
    const fraction = Math.min(1, Math.max(0, (clientX - rect.left) / rect.width));
    return fraction * props.duration;
};

const onBarDown = (e: PointerEvent) => {
    if (props.duration <= 0) return;
    e.stopPropagation();
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
    dragTime.value = timeAt(e.clientX);
};
const onBarMove = (e: PointerEvent) => {
    if (dragTime.value === null) return;
    dragTime.value = timeAt(e.clientX);
};
const onBarUp = (e: PointerEvent) => {
    if (dragTime.value === null) return;
    emit('seek', timeAt(e.clientX));
    dragTime.value = null;
};

const shownProgress = computed(() =>
    dragTime.value !== null && props.duration > 0
        ? (dragTime.value / props.duration) * 100
        : progress.value,
);
</script>

<template>
    <div class="absolute inset-0">
        <div
            class="absolute inset-0 flex flex-col justify-between bg-linear-to-b from-black/60
                via-black/10 to-black/60 transition-opacity duration-150 group-hover:opacity-100"
            :class="shown || !playing || notice ? 'opacity-100' : 'opacity-0'"
        >
            <div class="flex items-center justify-between p-1.5">
                <button
                    type="button"
                    class="flex h-7 w-7 items-center justify-center rounded-md text-white/85
                        transition-colors hover:bg-white/10 hover:text-white"
                    title="Expand (back to the scene)"
                    aria-label="Expand"
                    @click.stop="emit('expand')"
                >
                    <Icon name="heroicons:arrows-pointing-out" size="15" />
                </button>
                <button
                    type="button"
                    class="flex h-7 w-7 items-center justify-center rounded-md text-white/85
                        transition-colors hover:bg-white/10 hover:text-white"
                    title="Close"
                    aria-label="Close the mini-player"
                    @click.stop="emit('close')"
                >
                    <Icon name="heroicons:x-mark" size="16" />
                </button>
            </div>

            <div class="flex items-center justify-center">
                <div v-if="notice" class="px-3 text-center">
                    <div class="text-[11px] font-medium text-white">{{ noticeText }}</div>
                    <button
                        v-if="notice.kind !== 'disabled'"
                        type="button"
                        class="border-border bg-panel/80 hover:border-lava/40 hover:text-lava mt-1.5
                            rounded-md border px-2 py-0.5 text-[10px] text-white transition-colors"
                        @click.stop="emit('retry')"
                    >
                        Retry
                    </button>
                </div>
                <button
                    v-else
                    type="button"
                    class="bg-lava/15 border-lava/40 hover:bg-lava/25 flex h-11 w-11 items-center
                        justify-center rounded-full border text-white backdrop-blur-sm
                        transition-colors"
                    :aria-label="playing ? 'Pause' : ended ? 'Replay' : 'Play'"
                    @click.stop="emit('toggle')"
                >
                    <Icon
                        :name="
                            playing
                                ? 'heroicons:pause-solid'
                                : ended
                                  ? 'heroicons:arrow-path'
                                  : 'heroicons:play-solid'
                        "
                        size="20"
                    />
                </button>
            </div>

            <div class="h-3" />
        </div>

        <!-- Buffering -->
        <div
            v-if="waiting && playing && !notice"
            class="pointer-events-none absolute inset-0 flex items-center justify-center"
        >
            <div class="border-t-lava h-7 w-7 animate-spin rounded-full border-2 border-white/20" />
        </div>

        <!-- Progress: a thin line, taller under the pointer -->
        <div
            ref="bar"
            data-mini-no-drag
            class="group/bar absolute inset-x-0 bottom-0 flex h-3 cursor-pointer items-end"
            role="slider"
            aria-label="Seek"
            :aria-valuemin="0"
            :aria-valuemax="Math.round(duration)"
            :aria-valuenow="Math.round(currentTime)"
            @pointerdown="onBarDown"
            @pointermove="onBarMove"
            @pointerup="onBarUp"
            @pointercancel="dragTime = null"
            @click.stop
        >
            <div class="relative h-0.75 w-full bg-white/20 transition-all group-hover/bar:h-1.5">
                <div
                    class="bg-lava absolute inset-y-0 left-0"
                    :style="{ width: `${shownProgress}%` }"
                />
            </div>
        </div>
    </div>
</template>
