<script setup lang="ts">
import type { SwipeCard, SwipeVote } from '~/types/swipe';

// A card of the deck: the picture, who and what under it, and the stamp of the vote the drag is
// heading to.
const props = defineProps<{
    card: SwipeCard;
    active: boolean;
    preload: boolean;
    sound: boolean;
    volume: number;
    reducedMotion: boolean;
    hint: { vote: SwipeVote | null; strength: number };
}>();
defineEmits<{ 'update:sound': [on: boolean] }>();

const MAX_ACTORS = 3;
const MAX_TAGS = 6;

const { formatDuration } = useFormatter();
const media = ref<{
    tap: (x: number, width: number) => void;
    seek: (side: 'back' | 'forward') => void;
    toggleSound: () => void;
} | null>(null);

const actors = computed(() => {
    const names = props.card.actors.slice(0, MAX_ACTORS).join(', ');
    const more = props.card.actors.length - MAX_ACTORS;
    return more > 0 ? `${names} +${more}` : names;
});
const tags = computed(() => props.card.tags.slice(0, MAX_TAGS));

const STAMPS: Record<SwipeVote, { text: string; class: string }> = {
    yes: { text: 'Yes', class: 'left-5 -rotate-12 border-emerald text-emerald' },
    no: { text: 'No', class: 'right-5 rotate-12 border-white text-white' },
    super: { text: 'Super', class: 'left-1/2 -translate-x-1/2 border-lava text-lava' },
};
const stamp = computed(() => (props.hint.vote ? STAMPS[props.hint.vote] : null));

defineExpose({
    tap: (x: number, width: number) => media.value?.tap(x, width),
    seek: (side: 'back' | 'forward') => media.value?.seek(side),
    toggleSound: () => media.value?.toggleSound(),
});
</script>

<template>
    <article
        class="border-border bg-panel flex h-full w-full flex-col overflow-hidden rounded-2xl border
            shadow-2xl select-none"
        :aria-hidden="!active"
    >
        <MatchMedia
            ref="media"
            class="min-h-0 flex-1"
            :card="card"
            :active="active"
            :preload="preload"
            :sound="sound"
            :volume="volume"
            :reduced-motion="reducedMotion"
            @update:sound="$emit('update:sound', $event)"
        />
        <div class="shrink-0 space-y-1.5 px-4 py-3">
            <div class="flex items-start gap-3">
                <h2 class="line-clamp-2 min-w-0 flex-1 text-sm font-semibold text-white">
                    {{ card.title }}
                </h2>
                <span class="text-dim mt-0.5 shrink-0 font-mono text-xs">
                    {{ formatDuration(card.duration) }}
                </span>
            </div>
            <p v-if="actors || card.studio" class="text-dim truncate text-xs">
                <span v-if="actors" class="text-white/85">{{ actors }}</span>
                <span v-if="actors && card.studio"> - </span>
                <span v-if="card.studio">{{ card.studio }}</span>
            </p>
            <div v-if="tags.length" class="flex h-5 flex-wrap gap-1 overflow-hidden">
                <span
                    v-for="t in tags"
                    :key="t"
                    class="bg-surface text-dim rounded px-1.5 py-0.5 text-[10px]"
                >
                    {{ t }}
                </span>
            </div>
        </div>
        <span
            v-if="stamp"
            class="absolute top-6 rounded-lg border-4 bg-black/50 px-3 py-1 text-2xl font-black
                tracking-widest uppercase"
            :class="stamp.class"
            :style="{ opacity: hint.strength }"
            aria-hidden="true"
        >
            {{ stamp.text }}
        </span>
    </article>
</template>
