<script setup lang="ts">
// Thumbnail of a tracker torrent (proxied pictures); the mouse wheel over it shows the other
// pictures. Its size comes from the class of the caller.
import type { TrackerImage } from '~/types/trackerIndex';

const props = withDefaults(defineProps<{ images: TrackerImage[]; iconSize?: string }>(), {
    iconSize: '18',
});

const pictures = computed(() => props.images.map((i) => i.thumb || i.full || '').filter(Boolean));
const picture = ref(0);
const url = computed(() => pictures.value[picture.value] ?? '');
const failed = ref(false);
watch(pictures, () => (picture.value = 0));
watch(picture, () => (failed.value = false));
const wheelStep = useWheelStep((d) => {
    const n = pictures.value.length;
    picture.value = (picture.value + d + n) % n;
});
// the page scrolls as usual over a torrent with a single picture
const onWheel = (e: WheelEvent) => {
    if (pictures.value.length < 2) return;
    e.preventDefault();
    wheelStep(e);
};
</script>

<template>
    <div
        class="bg-surface border-border relative flex shrink-0 items-center justify-center
            overflow-hidden rounded-md border"
        :title="pictures.length > 1 ? 'Mouse wheel: other pictures' : undefined"
        @wheel="onWheel"
    >
        <img
            v-if="url && !failed"
            :src="url"
            alt=""
            loading="lazy"
            decoding="async"
            class="h-full w-full object-cover"
            @error="failed = true"
        />
        <Icon v-else name="heroicons:photo" :size="iconSize" class="text-dim" />
        <span
            v-if="pictures.length > 1"
            class="absolute right-0.5 bottom-0.5 rounded bg-black/70 px-1 text-[9px] text-white/80
                tabular-nums"
        >
            {{ picture + 1 }}/{{ pictures.length }}
        </span>
    </div>
</template>
