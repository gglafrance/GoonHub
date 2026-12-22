<script setup lang="ts">
import type { SwipeCard } from '~/types/swipe';

// The moment a video becomes a match: over the cards for a few seconds, or until a tap.
const props = defineProps<{ card: SwipeCard; people: string; count: number }>();
const emit = defineEmits<{ close: []; results: [] }>();

const SHOWN_MS = 5000;
let timer: ReturnType<typeof setTimeout> | null = null;

watch(
    () => props.card.id,
    () => {
        if (timer) clearTimeout(timer);
        timer = setTimeout(() => emit('close'), SHOWN_MS);
    },
    { immediate: true },
);
onBeforeUnmount(() => {
    if (timer) clearTimeout(timer);
});
</script>

<template>
    <div
        class="bg-void/90 absolute inset-0 z-40 flex flex-col items-center justify-center gap-4
            rounded-2xl p-6 text-center"
        role="status"
        @click="emit('close')"
    >
        <div :key="card.id" class="match-burst relative w-full max-w-xs">
            <span class="match-ring border-lava absolute inset-0 rounded-2xl border-2" />
            <img
                v-if="card.thumbnail_url"
                :src="card.thumbnail_url"
                alt=""
                class="border-lava aspect-video w-full rounded-2xl border-2 bg-black object-cover"
            />
            <span
                class="bg-lava absolute -bottom-5 left-1/2 flex h-11 w-11 -translate-x-1/2
                    items-center justify-center rounded-full text-white shadow-lg"
            >
                <Icon name="heroicons:heart-solid" size="22" />
            </span>
        </div>
        <div class="mt-4">
            <p class="text-lava text-2xl font-black tracking-wide">It's a match!</p>
            <p class="mt-1 line-clamp-2 text-sm font-semibold text-white">{{ card.title }}</p>
            <p class="text-dim mt-1 text-xs">You and {{ people }} want to watch it.</p>
        </div>
        <div class="flex gap-2">
            <button
                type="button"
                class="bg-lava hover:bg-lava-glow rounded-lg px-4 py-2 text-xs font-semibold
                    text-white transition-colors"
                @click.stop="emit('close')"
            >
                Keep swiping
            </button>
            <button
                type="button"
                class="border-border rounded-lg border px-4 py-2 text-xs font-medium text-white
                    transition-colors hover:bg-white/5"
                @click.stop="emit('results')"
            >
                {{ count > 1 ? `See the ${count} matches` : 'See the match' }}
            </button>
        </div>
    </div>
</template>

<style scoped>
@media (prefers-reduced-motion: no-preference) {
    .match-burst {
        animation: match-burst 420ms cubic-bezier(0.2, 1.5, 0.4, 1);
    }
    .match-ring {
        animation: match-ring 900ms ease-out 150ms both;
    }
}

.match-ring {
    opacity: 0;
}

@keyframes match-burst {
    from {
        opacity: 0;
        transform: scale(0.6);
    }
}

@keyframes match-ring {
    from {
        opacity: 0.9;
        transform: scale(1);
    }
    to {
        opacity: 0;
        transform: scale(1.35);
    }
}
</style>
