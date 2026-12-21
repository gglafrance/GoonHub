<script setup lang="ts">
import type { LibraryMapScene } from '~/types/libraryMap';

// A scene of the map: its card once watched, in the fog before. The fog is the thumbnail drawn a
// few pixels wide and stretched by the browser: a blur painted once, with no filter.
const props = defineProps<{ entry: LibraryMapScene; showNames: boolean }>();

const { formatDuration } = useFormatter();
const scene = computed(() => props.entry.scene);

const box = ref<HTMLElement | null>(null);
const canvas = ref<HTMLCanvasElement | null>(null);
const near = ref(false);
const { granted, release } = useImageSlot(
    () => near.value && !props.entry.watched && !!scene.value.thumbnail_path,
);

const PIXELS = { width: 14, height: 8 };
watch(granted, (ok) => {
    if (!ok) return;
    const image = new Image();
    image.onload = () => {
        const context = canvas.value?.getContext('2d');
        if (context && image.width && image.height) {
            // cover: the middle of the image at the shape of the tile
            const scale = Math.max(PIXELS.width / image.width, PIXELS.height / image.height);
            const w = PIXELS.width / scale;
            const h = PIXELS.height / scale;
            context.imageSmoothingQuality = 'high';
            context.drawImage(
                image,
                (image.width - w) / 2,
                (image.height - h) / 2,
                w,
                h,
                0,
                0,
                PIXELS.width,
                PIXELS.height,
            );
        }
        release();
    };
    image.onerror = release;
    image.src = `/thumbnails/${scene.value.id}`;
});

let observer: IntersectionObserver | null = null;
onMounted(() => {
    if (!box.value || props.entry.watched) return;
    observer = new IntersectionObserver(
        ([entry]) => {
            if (!entry?.isIntersecting) return;
            near.value = true;
            observer?.disconnect();
        },
        { rootMargin: '200px' },
    );
    observer.observe(box.value);
});
onBeforeUnmount(() => observer?.disconnect());

const label = computed(() => (props.showNames ? scene.value.title : UNKNOWN_NAME));
</script>

<template>
    <SceneCard v-if="entry.watched" :scene="scene" fluid />
    <div v-else ref="box">
        <NuxtLink
            :to="`/watch/${scene.id}`"
            :aria-label="
                showNames
                    ? `${scene.title}, never watched`
                    : `Scene never watched, ${formatDuration(scene.duration ?? 0)}`
            "
            class="group border-border hover:border-lava/40 block overflow-hidden rounded-lg border"
        >
            <span class="library-map-dark relative block aspect-video overflow-hidden">
                <canvas
                    ref="canvas"
                    :width="PIXELS.width"
                    :height="PIXELS.height"
                    class="absolute inset-0 h-full w-full opacity-45"
                    aria-hidden="true"
                />
                <Icon
                    name="heroicons:eye-slash"
                    size="22"
                    class="text-dim group-hover:text-lava absolute inset-0 m-auto"
                />
                <span
                    class="bg-void/80 text-muted absolute right-1.5 bottom-1.5 rounded px-1
                        font-mono text-[10px]"
                >
                    {{ formatDuration(scene.duration ?? 0) }}
                </span>
            </span>
            <span
                class="bg-surface block truncate px-2.5 py-2 text-xs"
                :class="showNames ? 'text-muted' : 'text-dim tracking-widest'"
            >
                {{ label }}
            </span>
        </NuxtLink>
    </div>
</template>
