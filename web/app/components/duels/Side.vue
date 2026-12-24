<script setup lang="ts">
import type { DuelSide } from '~/types/duels';

// One side of a duel (docs/DUELS.md): the item in motion (its short clip, silent), its name,
// "Hear" (hover with a mouse, the speaker button with a finger) and the click that prefers it.
// An actor or studio shows its picture over a video of it.
const props = defineProps<{
    item: DuelSide;
    side: 'left' | 'right';
    heard: boolean;
    volume: number;
    disabled: boolean;
    canHide: boolean;
}>();
const emit = defineEmits<{ prefer: []; hide: []; hear: [on: boolean] }>();

// Hovering a side for this long plays its sound (crossing it on the way elsewhere does not)
const HOVER_MS = 180;
// The clip of a scene is taken as silent when nothing was decoded after this long
const SILENT_CHECK_MS = 900;

const clip = computed(() => rankedItemClip(props.item));
const image = computed(() => rankedItemImage(props.item, 'lg'));
const portrait = computed(() => props.item.type === 'actor' || props.item.type === 'studio');
const detail = computed(() => rankedItemDetail(props.item));
const clipFailed = ref(false);
const clipSilent = ref(props.item.type === 'marker');
const originalFailed = ref(false);
const clipEl = ref<HTMLVideoElement | null>(null);

// The sound of the clip, or of the original video when the clip has none
const useOriginal = computed(
    () =>
        props.heard &&
        !originalFailed.value &&
        (clipSilent.value || !clip.value || clipFailed.value),
);
const soundless = computed(() => props.heard && originalFailed.value);

let checkTimer: ReturnType<typeof setTimeout> | null = null;
function applySound() {
    const el = clipEl.value;
    if (checkTimer) clearTimeout(checkTimer);
    if (!el) return;
    el.volume = props.volume / 100;
    el.muted = !props.heard || clipSilent.value;
    if (el.muted) return;
    // Refused before the first click on the page: stays silent
    el.play().catch(() => {
        el.muted = true;
        el.play().catch(() => {});
    });
    checkTimer = setTimeout(() => {
        if (props.heard && !el.muted && videoIsSilent(el)) clipSilent.value = true;
    }, SILENT_CHECK_MS);
}
watch([() => props.heard, () => props.volume, clipEl, clipSilent], applySound, { flush: 'post' });

let hoverTimer: ReturnType<typeof setTimeout> | null = null;
function onEnter(e: PointerEvent) {
    if (e.pointerType !== 'mouse') return;
    hoverTimer = setTimeout(() => emit('hear', true), HOVER_MS);
}
function onLeave(e: PointerEvent) {
    if (e.pointerType !== 'mouse') return;
    if (hoverTimer) clearTimeout(hoverTimer);
    emit('hear', false);
}
onBeforeUnmount(() => {
    if (hoverTimer) clearTimeout(hoverTimer);
    if (checkTimer) clearTimeout(checkTimer);
});

const control = `flex h-8 items-center justify-center gap-1.5 rounded-lg bg-black/65 px-2.5 text-xs
    text-white/85 backdrop-blur-sm transition-colors hover:bg-black/85 hover:text-white`;
</script>

<template>
    <div
        class="group border-border bg-panel relative flex min-h-0 min-w-0 flex-1 flex-col
            overflow-hidden rounded-xl border transition-colors"
        :class="heard ? 'border-lava/60' : 'hover:border-border-hover'"
        @pointerenter="onEnter"
        @pointerleave="onLeave"
    >
        <button
            type="button"
            class="relative min-h-0 w-full flex-1 cursor-pointer overflow-hidden bg-black
                focus-visible:outline-none"
            :aria-label="`Prefer ${item.name}`"
            :disabled="disabled"
            @click="emit('prefer')"
        >
            <video
                v-if="clip && !clipFailed"
                ref="clipEl"
                :src="clip"
                :poster="portrait ? undefined : (image ?? undefined)"
                autoplay
                muted
                loop
                playsinline
                disablepictureinpicture
                class="absolute inset-0 h-full w-full object-contain"
                :class="{ 'opacity-60': portrait }"
                @error="clipFailed = true"
            />
            <img
                v-else-if="image && !portrait"
                :src="image"
                :alt="item.name"
                class="absolute inset-0 h-full w-full object-contain"
            />
            <DuelsSoundVideo
                v-if="useOriginal"
                class="absolute inset-0 h-full w-full bg-black object-contain"
                :item="item"
                :volume="volume"
                @failed="originalFailed = true"
            />
            <img
                v-if="portrait && image"
                :src="image"
                :alt="item.name"
                class="border-border absolute bottom-3 left-3 h-2/5 max-h-56 rounded-lg border
                    shadow-2xl"
                :class="item.type === 'studio' ? 'bg-panel max-w-2/5 object-contain p-2' : ''"
            />
            <span
                v-if="!clip && !image"
                class="text-dim absolute inset-0 flex items-center justify-center"
            >
                <Icon :name="rankedTypeInfo(item.type).icon" size="48" />
            </span>
            <span
                class="ring-lava pointer-events-none absolute inset-0 rounded-t-xl opacity-0 ring-2
                    transition-opacity ring-inset group-focus-within:opacity-60
                    group-hover:opacity-60"
            />
        </button>

        <div class="absolute top-2 right-2 flex gap-1.5">
            <button
                type="button"
                :class="[control, heard && !soundless ? 'text-lava!' : '']"
                :aria-pressed="heard"
                :aria-label="heard ? 'Mute' : 'Hear'"
                :title="soundless ? 'This one has no sound' : heard ? 'Mute' : 'Hear'"
                @click="emit('hear', !heard)"
            >
                <Icon
                    :name="
                        heard && !soundless ? 'heroicons:speaker-wave' : 'heroicons:speaker-x-mark'
                    "
                    size="15"
                />
            </button>
        </div>

        <div class="border-border flex items-center gap-2 border-t px-3 py-2">
            <div class="min-w-0 flex-1">
                <div class="truncate text-sm font-medium text-white" :title="item.name">
                    {{ item.name || 'Untitled' }}
                </div>
                <div class="text-dim flex gap-2 truncate text-[11px]">
                    <span v-if="detail" class="truncate">{{ detail }}</span>
                    <span class="shrink-0">
                        {{
                            item.duels === 0
                                ? 'New'
                                : `${item.duels} duel${item.duels === 1 ? '' : 's'}`
                        }}
                    </span>
                </div>
            </div>
            <NuxtLink
                :to="rankedItemLink(item)"
                target="_blank"
                class="text-dim hover:text-white"
                title="Open in a new tab"
            >
                <Icon name="heroicons:arrow-top-right-on-square" size="15" />
            </NuxtLink>
            <button
                v-if="canHide"
                type="button"
                class="text-dim hover:text-lava"
                title="Never show this one in duels again"
                aria-label="Never show this one again"
                :disabled="disabled"
                @click="emit('hide')"
            >
                <Icon name="heroicons:eye-slash" size="15" />
            </button>
        </div>
    </div>
</template>
