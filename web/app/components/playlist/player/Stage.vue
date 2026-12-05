<script setup lang="ts">
import type ScenePlayer from '~/components/ScenePlayer.vue';
import type { Scene } from '~/types/scene';
import type { PlaylistQueueItem } from '~/utils/playlistQueue';

// The player of the playlist page (Player view): the usual ScenePlayer (stream, on-the-fly
// conversion, view tracking, shortcuts), remounted for each scene, and the playlist item
// playback of the watch page (usePlaylistItemPlayback: a marker plays its range, the resume
// point is saved). It emits `finished` when the item is over (end of the scene, or of the marker
// range) and `next` / `previous` from the player buttons and Shift+N / Shift+P.
const props = defineProps<{
    item: PlaylistQueueItem | null;
    /** Start playing as soon as the item is loaded (after a user action) */
    autoplay: boolean;
    /** Where the first item starts (a resume point), null: its start */
    startAt: number | null;
    hasNext: boolean;
    hasPrevious: boolean;
}>();

const emit = defineEmits<{
    finished: [];
    next: [];
    previous: [];
    playing: [playing: boolean];
    progress: [item: PlaylistQueueItem, positionS: number];
}>();

const { fetchScene } = useApiScenes();
const settingsStore = useSettingsStore();

const scene = ref<Scene | null>(null);
const sceneError = ref('');
const loading = ref(false);
const startTime = ref(0);
const playerRef = ref<InstanceType<typeof ScenePlayer> | null>(null);

let loadToken = 0;
watch(
    () => props.item?.sceneId ?? 0,
    async (sceneId) => {
        const token = ++loadToken;
        sceneError.value = '';
        if (!sceneId) {
            scene.value = null;
            return;
        }
        if (scene.value?.id === sceneId) return;
        // The player of the previous scene unmounts first, so it never seeks to the new time
        loading.value = true;
        startTime.value = props.startAt ?? props.item?.start ?? 0;
        try {
            const s = (await fetchScene(sceneId)) as Scene;
            if (token !== loadToken) return;
            scene.value = s;
        } catch (e: unknown) {
            if (token !== loadToken) return;
            scene.value = null;
            sceneError.value = e instanceof Error ? e.message : 'Failed to load the scene';
        } finally {
            if (token === loadToken) loading.value = false;
        }
    },
    { immediate: true },
);

const player = computed(() => playerRef.value?.player ?? null);

// A marker plays its range then ends; the resume point is saved while playing
const itemPlayback = usePlaylistItemPlayback({
    player: () => player.value,
    item: () => props.item,
    sceneId: () => scene.value?.id ?? 0,
    onMarkerEnd: () => emit('finished'),
    save: (item, positionS) => emit('progress', item, positionS),
});

const onEnded = () => {
    // The scene ended before the end of the marker range
    if (props.item?.end != null) itemPlayback.finishMarker();
    else emit('finished');
};

useScenePlayerShortcuts({
    player,
    scene,
    onTheaterModeToggle: () => settingsStore.toggleTheaterMode(),
    onABLoopToggle: () => playerRef.value?.abLoop?.toggle(),
    onNext: () => emit('next'),
    onPrevious: () => emit('previous'),
});

const isProcessing = computed(() => scene.value?.processing_status === 'pending');
const isCorrupted = computed(() => (scene.value ? isSceneCorrupted(scene.value) : false));
const aspectRatio = computed(() =>
    scene.value?.width && scene.value?.height
        ? `${scene.value.width} / ${scene.value.height}`
        : '16 / 9',
);
const isPortrait = computed(
    () => !!scene.value?.width && !!scene.value?.height && scene.value.height > scene.value.width,
);
const streamUrl = computed(() => (scene.value ? `/api/v1/scenes/${scene.value.id}/stream` : ''));
const transcodeUrl = computed(() =>
    scene.value ? `/api/v1/scenes/${scene.value.id}/transcode` : '',
);
const posterUrl = computed(() => {
    if (!scene.value?.thumbnail_path) return '';
    const v = scene.value.updated_at ? new Date(scene.value.updated_at).getTime() : 0;
    return `/thumbnails/${scene.value.id}?size=lg${v ? `&v=${v}` : ''}`;
});

/** Pauses the player (the end of a marker range with nothing after it). */
const pause = () => player.value?.pause();
/** Plays the item shown (Play all while its first item is already loaded). */
const play = () => {
    player.value?.play()?.catch(() => {});
};

defineExpose({ pause, play });
</script>

<template>
    <!-- A portrait video is capped like on the watch page, so no empty space is left -->
    <div
        class="border-border bg-void relative overflow-hidden rounded-xl border"
        :class="{ 'mx-auto max-w-xl': isPortrait }"
        :style="{ aspectRatio, maxHeight: isPortrait ? '80vh' : undefined }"
    >
        <div
            v-if="!item"
            class="flex h-full flex-col items-center justify-center gap-2 text-center"
        >
            <Icon name="heroicons:film" size="28" class="text-dim" />
            <p class="text-sm font-medium text-white">Nothing to play</p>
        </div>
        <div v-else-if="loading" class="flex h-full items-center justify-center">
            <LoadingSpinner label="Loading scene..." />
        </div>
        <div
            v-else-if="sceneError || isProcessing || isCorrupted"
            class="flex h-full flex-col items-center justify-center gap-2 px-6 text-center"
        >
            <Icon
                :name="isProcessing ? 'heroicons:cog-6-tooth' : 'heroicons:exclamation-triangle'"
                size="24"
                :class="isProcessing ? 'text-dim' : 'text-lava'"
            />
            <p class="text-sm font-medium text-white">
                {{
                    isProcessing
                        ? 'This scene is still processing'
                        : isCorrupted
                          ? 'This video file is corrupted'
                          : 'Scene unavailable'
                }}
            </p>
            <p v-if="sceneError" class="text-dim text-xs">{{ sceneError }}</p>
            <button
                v-if="hasNext"
                type="button"
                class="border-border bg-surface text-dim hover:border-border-hover mt-2 rounded-lg
                    border px-3 py-1.5 text-xs font-medium transition-all hover:text-white"
                @click="emit('next')"
            >
                Skip to the next one
            </button>
        </div>
        <ScenePlayer
            v-else-if="scene"
            :key="scene.id"
            ref="playerRef"
            :scene-url="streamUrl"
            :transcode-url="transcodeUrl"
            :poster-url="posterUrl"
            :scene="scene"
            :autoplay="autoplay"
            :loop="false"
            :default-volume="settingsStore.defaultVolume"
            :start-time="startTime"
            playlist-mode
            :has-next="hasNext"
            :has-previous="hasPrevious"
            presence
            @play="emit('playing', true)"
            @pause="emit('playing', false)"
            @ended="onEnded"
            @next="emit('next')"
            @previous="emit('previous')"
        />
    </div>
</template>
