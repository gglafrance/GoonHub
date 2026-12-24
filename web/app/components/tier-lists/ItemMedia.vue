<script setup lang="ts">
import type { TierListItem } from '~/types/tierLists';

// The picture of an item of a tier list, whole (never cropped). Hovered with a mouse, its short
// clip plays instead, with the sound the header control allows for the previews: the one of the
// clip, or of the original video when the clip has none (a marker), like the duels.
const props = defineProps<{ item: TierListItem; still?: boolean }>();

// Crossing a card on the way elsewhere plays nothing, and does not start a stream
const CLIP_MS = 120;
const ORIGINAL_MS = 900;

const { enabled: soundOn, volume } = useHoverAudio();
const image = computed(() => rankedItemImage(props.item));
const clip = computed(() => rankedItemClip(props.item));
const failed = ref(false);
const clipFailed = ref(false);
watch(image, () => (failed.value = false));
watch(clip, () => (clipFailed.value = false));

const hovered = ref(false);
const original = ref(false);
const playing = computed(() => hovered.value && !props.still && !!clip.value && !clipFailed.value);
const heard = computed(() => playing.value && soundOn.value && volume.value > 0);
const clipEl = ref<HTMLVideoElement | null>(null);

let timers: ReturnType<typeof setTimeout>[] = [];
function onLeave() {
    timers.forEach(clearTimeout);
    timers = [];
    hovered.value = false;
    original.value = false;
}
function onEnter(e: PointerEvent) {
    if (e.pointerType !== 'mouse' || !clip.value) return;
    onLeave();
    timers.push(setTimeout(() => (hovered.value = true), CLIP_MS));
    timers.push(
        setTimeout(() => {
            const silent = props.item.type === 'marker' || !clipEl.value || silentClip();
            if (heard.value && silent) original.value = true;
        }, CLIP_MS + ORIGINAL_MS),
    );
}
const silentClip = () => !!clipEl.value && videoIsSilent(clipEl.value);
watch(
    () => props.still,
    (still) => still && onLeave(),
);

watch([clipEl, soundOn, volume], ([el]) => {
    if (!el) return;
    el.volume = volume.value / 100;
    el.muted = !heard.value;
    // With sound, refused before the first click on the page: silent then
    el.play().catch(() => {
        if (el.muted || !el.isConnected) return;
        el.muted = true;
        el.play().catch(() => {});
    });
});
onBeforeUnmount(onLeave);
</script>

<template>
    <div
        class="bg-void relative h-full w-full overflow-hidden"
        @pointerenter="onEnter"
        @pointerleave="onLeave"
    >
        <img
            v-if="image && !failed"
            loading="lazy"
            :src="image"
            alt=""
            decoding="async"
            draggable="false"
            class="absolute inset-0 h-full w-full"
            :class="
                item.type === 'studio'
                    ? 'object-contain p-[8%]'
                    : item.type === 'actor'
                      ? 'object-cover'
                      : 'object-contain'
            "
            @error="failed = true"
        />
        <span
            v-else
            class="text-dim absolute inset-0 flex items-center justify-center"
            aria-hidden="true"
        >
            <Icon :name="rankedTypeInfo(item.type).icon" size="24" />
        </span>
        <video
            v-if="playing"
            ref="clipEl"
            :src="clip!"
            muted
            loop
            playsinline
            disablepictureinpicture
            class="absolute inset-0 h-full w-full object-contain"
            @error="clipFailed = true"
        />
        <DuelsSoundVideo
            v-if="original && heard"
            class="bg-void absolute inset-0 h-full w-full object-contain"
            :item="item"
            :volume="volume"
            @failed="original = false"
        />
        <slot />
    </div>
</template>
