<script setup lang="ts">
import type { MosaicTileInfo } from '~/composables/useMosaic';
import type { MosaicAudio, MosaicTile } from '~/utils/mosaic';

// One tile of the mosaic (docs/MOSAIC.md): a plain <video> playing its scene or marker range
// through useMosaicPlayback (same source choice as the main player), with its own sound. The
// controls show on hover or tap and hide after a moment of inactivity. Click: select the tile,
// double-click: bigger, Alt+click: solo. No view or history is recorded for mosaic tiles.
const props = defineProps<{
    tile: MosaicTile;
    info: MosaicTileInfo;
    index: number;
    master: number;
    selected: boolean;
    focused: boolean;
    solo: boolean;
    /** The O button (the user may add an O) and the user's O count of the scene (null: unknown) */
    canJizz?: boolean;
    jizzCount?: number | null;
}>();

const emit = defineEmits<{
    select: [];
    'update:audio': [audio: MosaicAudio];
    solo: [];
    focus: [];
    replace: [];
    remove: [];
    reload: [];
    paused: [paused: boolean];
    jizz: [];
}>();

const CONTROLS_IDLE_MS = 2500;

const videoEl = ref<HTMLVideoElement | null>(null);
// The browser refused to play with sound before a user gesture: muted until one
const blocked = ref(false);

const scene = computed(() => props.info.scene);
const range = computed(() => props.info.range);
const bounds = computed(() => seekBounds(range.value, scene.value?.duration ?? 0));
const version = computed(() =>
    scene.value?.updated_at ? String(new Date(scene.value.updated_at).getTime()) : undefined,
);
const poster = computed(() =>
    scene.value?.thumbnail_path ? `/thumbnails/${scene.value.id}?size=md` : undefined,
);

const playback = useMosaicPlayback(videoEl, {
    sceneId: () => scene.value?.id ?? 0,
    playback: () => scene.value?.playback,
    duration: () => scene.value?.duration ?? 0,
    range: () => range.value,
    onBlocked: () => {
        if (blocked.value) return;
        blocked.value = true;
        // muted playback is always allowed
        nextTick(() => playback.play());
    },
});
const { time, paused, buffering, notice } = playback;
watch(paused, (p) => emit('paused', p), { immediate: true });

// Sound: the tile volume times the master volume
watchEffect(() => {
    const el = videoEl.value;
    if (!el) return;
    el.volume = effectiveVolume(props.tile.audio, props.master);
    el.muted = blocked.value || !isAudible(props.tile.audio, props.master);
});

const unblock = () => {
    blocked.value = false;
};
watch(blocked, (on) => {
    if (on) {
        document.addEventListener('pointerdown', unblock, { once: true, capture: true });
        document.addEventListener('keydown', unblock, { once: true, capture: true });
    }
});

// Loads the source once resolved and the element mounted
let loadedKey = '';
watch(
    [
        () =>
            props.info.status === 'ready' ? `${scene.value?.id}:${range.value?.start ?? ''}` : '',
        videoEl,
    ],
    ([key, el]) => {
        if (!key || !el || key === loadedKey) return;
        loadedKey = key;
        playback.load(range.value?.start ?? 0, true);
    },
    { flush: 'post', immediate: true },
);

const watchTo = computed(() =>
    scene.value
        ? { path: `/watch/${scene.value.id}`, query: { t: String(Math.floor(time.value)) } }
        : null,
);

// Controls: shown on activity, hidden after a moment (kept while paused or on an error)
const active = ref(false);
let idleTimer: ReturnType<typeof setTimeout> | null = null;
const poke = () => {
    active.value = true;
    if (idleTimer) clearTimeout(idleTimer);
    idleTimer = setTimeout(() => (active.value = false), CONTROLS_IDLE_MS);
};
const hideControls = () => {
    if (idleTimer) clearTimeout(idleTimer);
    idleTimer = null;
    active.value = false;
};
const showControls = computed(() => active.value || paused.value || props.info.status !== 'ready');

const onSurfaceClick = (e: MouseEvent) => {
    if (e.altKey) {
        emit('solo');
        return;
    }
    emit('select');
    poke();
};

const onPointerMove = (e: PointerEvent) => {
    if (e.pointerType === 'mouse') poke();
};

// A finger lifted also "leaves": only the mouse hides the controls by leaving
const onPointerLeave = (e: PointerEvent) => {
    if (e.pointerType === 'mouse') hideControls();
};

onBeforeUnmount(() => {
    if (idleTimer) clearTimeout(idleTimer);
    document.removeEventListener('pointerdown', unblock, { capture: true });
    document.removeEventListener('keydown', unblock, { capture: true });
});

defineExpose({
    play: playback.play,
    pause: playback.pause,
    toggle: playback.toggle,
    seekBy: playback.seekBy,
    randomSeek: () => playback.seek(randomSeekTime(range.value, scene.value?.duration ?? 0)),
    isPaused: () => paused.value,
});
</script>

<template>
    <div
        class="group @container relative h-full w-full overflow-hidden rounded-xl bg-black ring-1
            transition-shadow select-none"
        :class="selected ? 'ring-lava/80 ring-2' : 'ring-white/10'"
        @pointermove="onPointerMove"
        @pointerleave="onPointerLeave"
        @click="onSurfaceClick"
        @dblclick="emit('focus')"
    >
        <video
            ref="videoEl"
            class="absolute inset-0 h-full w-full object-contain"
            :poster="poster"
            playsinline
            preload="metadata"
            disablepictureinpicture
        />

        <!-- Loading, errors -->
        <div
            v-if="info.status === 'loading' || (buffering && !paused)"
            class="pointer-events-none absolute inset-0 flex items-center justify-center"
        >
            <Icon name="svg-spinners:90-ring-with-bg" size="28" class="text-white/70" />
        </div>
        <div
            v-if="info.status === 'error'"
            class="absolute inset-0 z-20 flex flex-col items-center justify-center gap-2 bg-black/80
                p-4 text-center"
        >
            <Icon name="heroicons:exclamation-triangle" size="22" class="text-lava" />
            <p class="text-xs text-white/80">{{ info.error }}</p>
            <div class="flex gap-2" @click.stop>
                <button
                    type="button"
                    class="border-border rounded-lg border px-2.5 py-1 text-[11px] text-white/80
                        hover:text-white"
                    @click="emit('reload')"
                >
                    Try again
                </button>
                <button
                    type="button"
                    class="border-border hover:text-lava rounded-lg border px-2.5 py-1 text-[11px]
                        text-white/80"
                    @click="emit('remove')"
                >
                    Remove
                </button>
            </div>
        </div>
        <PlayerPlaybackNotice v-if="notice" :notice="notice" @retry="playback.retry()" />

        <!-- Sound blocked by the browser until a click or a key -->
        <div
            v-if="blocked && isAudible(tile.audio, master)"
            class="pointer-events-none absolute top-1/2 left-1/2 z-10 -translate-x-1/2
                -translate-y-1/2 rounded-full bg-black/70 px-3 py-1 text-[11px] text-white
                backdrop-blur-sm"
        >
            <Icon name="heroicons:speaker-x-mark" size="12" class="mr-1 align-[-2px]" />
            Click to turn the sound on
        </div>

        <!-- Heard: a small badge, even with the controls hidden -->
        <div
            v-if="!showControls && isAudible(tile.audio, master) && !blocked"
            class="pointer-events-none absolute top-2 right-2 flex h-6 w-6 items-center
                justify-center rounded-full bg-black/60 text-white backdrop-blur-sm"
            :title="solo ? 'Solo' : 'Sound on'"
        >
            <Icon name="heroicons:speaker-wave" size="13" />
        </div>

        <!-- Controls -->
        <div
            class="absolute inset-0 z-30 flex flex-col justify-between bg-gradient-to-b
                from-black/70 via-transparent to-black/80 p-2 transition-opacity duration-150"
            :class="showControls ? 'opacity-100' : 'pointer-events-none opacity-0'"
        >
            <MosaicTileHeader
                :index="index"
                :title="info.title || (info.status === 'loading' ? 'Loading...' : 'Unavailable')"
                :label="info.label"
                :color="info.color"
                :focused="focused"
                :watch-to="watchTo"
                :can-jizz="!!canJizz && !!scene && info.status === 'ready'"
                :jizz-count="jizzCount ?? null"
                @jizz="emit('jizz')"
                @focus="emit('focus')"
                @replace="emit('replace')"
                @remove="emit('remove')"
            />
            <MosaicTileControls
                v-if="scene && info.status === 'ready'"
                :scene-id="scene.id"
                :version="version"
                :bounds="bounds"
                :time="time"
                :paused="paused"
                :audio="tile.audio"
                :solo="solo"
                @seek="playback.seek"
                @seek-by="playback.seekBy"
                @random="playback.seek(randomSeekTime(range, scene.duration))"
                @toggle="playback.toggle()"
                @update:audio="emit('update:audio', $event)"
                @solo="emit('solo')"
            />
        </div>

        <!-- Progress while the controls are hidden -->
        <div
            v-if="!showControls && info.status === 'ready'"
            class="pointer-events-none absolute inset-x-0 bottom-0 h-0.5 bg-white/10"
        >
            <div
                class="bg-lava/80 h-full"
                :style="{ width: `${timelinePercent(time, bounds)}%` }"
            />
        </div>
    </div>
</template>
