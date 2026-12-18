<script setup lang="ts">
import type { RouletteDraw } from '~/types/together';

// The reveal reel: thumbnails of candidates sliding past a center line and slowing down on the
// scene drawn, timed on the server clock (draw.at to draw.reveal_until) so that everyone sees
// the same spin. The animation frame loop only runs during the reveal; with reduced motion the
// reel shows the winner at once.
const props = defineProps<{
    draw: RouletteDraw;
    serverNow: () => number;
    reducedMotion: boolean;
}>();

const emit = defineEmits<{
    settled: [];
}>();

// Card width and gap (px): w-28 and gap-2
const CARD = 112;
const STEP = CARD + 8;

const viewport = ref<HTMLElement | null>(null);
const offset = ref(0);
const settled = ref(false);
const strip = computed(() => reelStrip(props.draw.reel, props.draw.winner));

let raf = 0;

const frame = () => {
    const width = viewport.value?.clientWidth ?? 0;
    const p = revealProgress(props.draw, props.serverNow(), props.reducedMotion);
    offset.value = reelOffset(p, strip.value.target, STEP, CARD, width);
    raf = 0;
    if (p < 1) {
        raf = requestAnimationFrame(frame);
    } else if (!settled.value) {
        settled.value = true;
        emit('settled');
    }
};

const start = () => {
    if (raf) cancelAnimationFrame(raf);
    settled.value = false;
    frame();
};

onMounted(start);
watch(() => props.draw.id, start);
onBeforeUnmount(() => {
    if (raf) cancelAnimationFrame(raf);
});
</script>

<template>
    <div
        ref="viewport"
        class="border-border bg-void relative h-[71px] overflow-hidden rounded-lg border"
        role="img"
        :aria-label="
            settled ? `Roulette stopped on ${draw.title || 'a video'}` : 'Roulette spinning'
        "
    >
        <div
            class="absolute top-0 left-0 flex h-full items-center gap-2 px-0 will-change-transform"
            :style="{ transform: `translate3d(${-offset}px, 0, 0)` }"
        >
            <div
                v-for="(card, i) in strip.cards"
                :key="i"
                class="relative h-[63px] w-28 shrink-0 overflow-hidden rounded-md border
                    transition-[box-shadow,opacity] duration-300"
                :class="
                    settled && i === strip.target
                        ? 'border-lava ring-lava/60 shadow-[0_0_18px_rgba(255,77,77,0.45)] ring-2'
                        : settled
                          ? 'border-white/10 opacity-40'
                          : 'border-white/10'
                "
            >
                <img
                    :src="`/thumbnails/${card.scene_id}?size=sm`"
                    alt=""
                    class="h-full w-full object-cover"
                    draggable="false"
                />
            </div>
        </div>
        <div
            class="from-void pointer-events-none absolute inset-y-0 left-0 w-12 bg-linear-to-r
                to-transparent"
        />
        <div
            class="from-void pointer-events-none absolute inset-y-0 right-0 w-12 bg-linear-to-l
                to-transparent"
        />
        <div
            class="bg-lava pointer-events-none absolute inset-y-1 left-1/2 w-0.5 -translate-x-1/2
                rounded-full shadow-[0_0_10px_rgba(255,77,77,0.9)]"
        />
    </div>
</template>
