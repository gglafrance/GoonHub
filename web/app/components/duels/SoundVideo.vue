<script setup lang="ts">
import type { RankedItem } from '~/types/duels';
import type { Scene } from '~/types/scene';

// The original video of a side of a duel, played with sound over its silent clip: a marker
// loops over its range, a scene starts at a fifth of its length. Mounted only while the side is
// heard and its clip has no sound. Same source choice as the mosaic tiles (conversion included).
const props = defineProps<{ item: RankedItem; volume: number }>();
const emit = defineEmits<{ failed: [] }>();

const { fetchScene } = useApiScenes();
const videoEl = ref<HTMLVideoElement | null>(null);
const scene = shallowRef<Scene | null>(null);

const range = computed(() =>
    props.item.type === 'marker'
        ? markerPlayRange(props.item.start ?? 0, props.item.end, scene.value?.duration ?? 0)
        : null,
);
const playback = useMosaicPlayback(videoEl, {
    sceneId: () => props.item.scene_id ?? 0,
    playback: () => scene.value?.playback,
    duration: () => scene.value?.duration ?? 0,
    range: () => range.value,
    onBlocked: () => emit('failed'),
});
watch(playback.notice, (notice) => {
    if (notice) emit('failed');
});

const setVolume = () => {
    if (videoEl.value) videoEl.value.volume = props.volume / 100;
};
watch(() => props.volume, setVolume);

onMounted(async () => {
    setVolume();
    if (!props.item.scene_id) {
        emit('failed');
        return;
    }
    try {
        scene.value = await fetchScene(props.item.scene_id);
    } catch {
        emit('failed');
        return;
    }
    if (!videoEl.value || !scene.value) return;
    playback.load(range.value?.start ?? Math.floor((scene.value.duration ?? 0) / 5), true);
});
</script>

<template>
    <video ref="videoEl" playsinline disablepictureinpicture />
</template>
