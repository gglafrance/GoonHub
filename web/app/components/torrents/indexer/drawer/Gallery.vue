<script setup lang="ts">
// Pictures of a tracker torrent (proxied by the server): thumbnails, a click opens the full
// picture in a lightbox (mouse wheel or arrows to browse, Escape to close).
import type { TrackerImage } from '~/types/trackerIndex';

const props = defineProps<{ images: TrackerImage[] }>();

const pictures = computed(() =>
    props.images
        .map((i) => ({ thumb: i.thumb || i.full || '', full: i.full || i.thumb || '' }))
        .filter((i) => i.thumb),
);
const current = ref<number | null>(null);
const failed = ref<Record<number, boolean>>({});
const currentPicture = computed(() =>
    current.value === null ? null : (pictures.value[current.value] ?? null),
);

const show = (i: number) => (current.value = i);
const close = () => (current.value = null);
const step = (d: number) => {
    if (current.value === null || pictures.value.length === 0) return;
    current.value = (current.value + d + pictures.value.length) % pictures.value.length;
};

const onWheel = useWheelStep((d) => step(d));

const onKey = (e: KeyboardEvent) => {
    if (current.value === null) return;
    if (e.key === 'Escape') {
        e.stopPropagation();
        close();
    } else if (e.key === 'ArrowRight') step(1);
    else if (e.key === 'ArrowLeft') step(-1);
};
onMounted(() => window.addEventListener('keydown', onKey, true));
onBeforeUnmount(() => window.removeEventListener('keydown', onKey, true));
watch(
    () => props.images,
    () => {
        current.value = null;
        failed.value = {};
    },
);
</script>

<template>
    <div v-if="pictures.length" class="grid grid-cols-3 gap-1.5 sm:grid-cols-4">
        <button
            v-for="(p, i) in pictures"
            :key="i"
            type="button"
            class="bg-surface border-border hover:border-lava/40 aspect-video overflow-hidden
                rounded-md border"
            :aria-label="`Picture ${i + 1}`"
            @click="show(i)"
        >
            <img
                v-if="!failed[i]"
                :src="p.thumb"
                alt=""
                loading="lazy"
                decoding="async"
                class="h-full w-full object-cover"
                @error="failed = { ...failed, [i]: true }"
            />
            <Icon v-else name="heroicons:photo" size="16" class="text-dim" />
        </button>
    </div>
    <Teleport to="body">
        <div
            v-if="current !== null && currentPicture"
            data-tix-lightbox
            class="fixed inset-0 z-60 flex items-center justify-center bg-black/90"
            role="dialog"
            aria-modal="true"
            aria-label="Picture"
            @click.self="close"
            @wheel.prevent="onWheel"
        >
            <img
                :src="currentPicture.full"
                alt=""
                class="max-h-[90vh] max-w-[92vw] rounded-md object-contain shadow-2xl"
            />
            <button
                type="button"
                class="absolute top-4 right-4 rounded-full bg-white/10 p-2 text-white
                    hover:bg-white/20"
                aria-label="Close"
                @click="close"
            >
                <Icon name="heroicons:x-mark" size="18" />
            </button>
            <template v-if="pictures.length > 1">
                <button
                    type="button"
                    class="absolute left-4 rounded-full bg-white/10 p-2 text-white
                        hover:bg-white/20"
                    aria-label="Previous picture"
                    @click="step(-1)"
                >
                    <Icon name="heroicons:chevron-left" size="18" />
                </button>
                <button
                    type="button"
                    class="absolute right-4 rounded-full bg-white/10 p-2 text-white
                        hover:bg-white/20"
                    aria-label="Next picture"
                    @click="step(1)"
                >
                    <Icon name="heroicons:chevron-right" size="18" />
                </button>
                <span class="absolute bottom-4 text-xs text-white/70 tabular-nums">
                    {{ current + 1 }} / {{ pictures.length }}
                </span>
            </template>
        </div>
    </Teleport>
</template>
