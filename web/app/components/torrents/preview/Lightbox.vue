<script setup lang="ts">
// Lightbox of the gallery: the large resized image, previous / next with the arrow keys, the
// buttons or a swipe, Escape closes. The video of the image can be ticked from here.
import type { GalleryEntry } from '~/utils/torrentPreview';

const props = defineProps<{
    torrentId: number;
    entries: GalleryEntry[];
    videoNames: Map<number, string>;
    selected: Set<number>;
    canSelect: boolean;
}>();

const emit = defineEmits<{ close: []; 'toggle-videos': [indexes: number[]] }>();
const position = defineModel<number>('position', { required: true });

const entry = computed(() => props.entries[Math.min(position.value, props.entries.length - 1)]);
const videoIndex = computed(() => entry.value?.image.video_index);

function move(delta: number) {
    position.value = wrapIndex(position.value, delta, props.entries.length);
}

function onKey(e: KeyboardEvent) {
    if (e.key === 'ArrowRight') move(1);
    else if (e.key === 'ArrowLeft') move(-1);
    else if (e.key === 'Escape') emit('close');
    else return;
    e.preventDefault();
}

let touchX: number | null = null;
function onTouchStart(e: TouchEvent) {
    touchX = e.touches[0]?.clientX ?? null;
}
function onTouchEnd(e: TouchEvent) {
    const end = e.changedTouches[0]?.clientX;
    if (touchX !== null && end !== undefined && Math.abs(end - touchX) > 50) {
        move(end < touchX ? 1 : -1);
    }
    touchX = null;
}

// preload the neighbours
const neighbours = computed(() =>
    props.entries.length > 1
        ? [
              wrapIndex(position.value, 1, props.entries.length),
              wrapIndex(position.value, -1, props.entries.length),
          ]
              .map((p) => props.entries[p]?.image.index)
              .filter((i): i is number => i !== undefined)
        : [],
);

onMounted(() => window.addEventListener('keydown', onKey));
onBeforeUnmount(() => window.removeEventListener('keydown', onKey));
</script>

<template>
    <Teleport to="body">
        <div
            class="fixed inset-0 z-50 flex flex-col bg-black/90 backdrop-blur-sm"
            role="dialog"
            aria-modal="true"
            :aria-label="entry?.image.name"
            @touchstart.passive="onTouchStart"
            @touchend.passive="onTouchEnd"
        >
            <div class="flex items-center gap-3 px-4 py-2 text-xs text-white">
                <span class="text-dim tabular-nums">{{ position + 1 }} / {{ entries.length }}</span>
                <span
                    class="min-w-0 flex-1 truncate"
                    :title="`${entry?.folder}/${entry?.image.name}`"
                >
                    <span class="text-dim">{{ entry?.folder ? `${entry.folder}/` : '' }}</span>
                    {{ entry?.image.name }}
                </span>
                <button
                    v-if="canSelect && videoIndex !== undefined"
                    type="button"
                    class="flex shrink-0 items-center gap-1 rounded-md border px-2 py-1 text-[11px]"
                    :class="
                        selected.has(videoIndex)
                            ? 'border-emerald/40 bg-emerald/10 text-emerald'
                            : 'border-border text-dim hover:text-white'
                    "
                    @click="emit('toggle-videos', [videoIndex])"
                >
                    <Icon
                        :name="selected.has(videoIndex) ? 'heroicons:check' : 'heroicons:film'"
                        size="12"
                    />
                    <span class="max-w-48 truncate">
                        {{ selected.has(videoIndex) ? 'Selected:' : 'Select' }}
                        {{ videoNames.get(videoIndex) ?? 'its video' }}
                    </span>
                </button>
                <button
                    type="button"
                    class="text-dim shrink-0 hover:text-white"
                    aria-label="Close"
                    @click="emit('close')"
                >
                    <Icon name="heroicons:x-mark" size="20" />
                </button>
            </div>
            <div class="relative flex min-h-0 flex-1 items-center justify-center px-2 pb-4">
                <img
                    v-if="entry"
                    :key="entry.image.index"
                    :src="torrentImageUrl(torrentId, entry.image.index, 'large')"
                    :alt="entry.image.name"
                    class="max-h-full max-w-full rounded object-contain"
                />
                <button
                    v-if="entries.length > 1"
                    type="button"
                    class="absolute top-1/2 left-2 -translate-y-1/2 rounded-full bg-black/50 p-2
                        text-white hover:bg-black/80"
                    aria-label="Previous image"
                    @click="move(-1)"
                >
                    <Icon name="heroicons:chevron-left" size="22" />
                </button>
                <button
                    v-if="entries.length > 1"
                    type="button"
                    class="absolute top-1/2 right-2 -translate-y-1/2 rounded-full bg-black/50 p-2
                        text-white hover:bg-black/80"
                    aria-label="Next image"
                    @click="move(1)"
                >
                    <Icon name="heroicons:chevron-right" size="22" />
                </button>
                <img
                    v-for="i in neighbours"
                    :key="`pre-${i}`"
                    :src="torrentImageUrl(torrentId, i, 'large')"
                    alt=""
                    class="hidden"
                    aria-hidden="true"
                />
            </div>
        </div>
    </Teleport>
</template>
