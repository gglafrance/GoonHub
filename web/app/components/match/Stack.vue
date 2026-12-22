<script setup lang="ts">
import type { SwipeCard, SwipeVote } from '~/types/swipe';

// The pile of cards: the first one is dragged, the next ones wait behind it with their picture
// already loaded, the voted ones fly out. A card keeps its element from the back of the pile to
// the way out (one keyed list), so the move starts where the finger let go of it.
const props = defineProps<{
    cards: SwipeCard[];
    sound: boolean;
    volume: number;
    reducedMotion: boolean;
    disabled: boolean;
    // Brought back by an undo
    returned: number | null;
}>();
const emit = defineEmits<{ vote: [vote: SwipeVote]; 'update:sound': [on: boolean] }>();

const LEAVE_MS = 320;
const NO_HINT = { vote: null, strength: 0 };

interface Leaving {
    card: SwipeCard;
    vote: SwipeVote;
    dy: number;
}
interface CardHandle {
    tap: (x: number, width: number) => void;
    seek: (side: 'back' | 'forward') => void;
    toggleSound: () => void;
}

const leaving = ref<Leaving[]>([]);
const handles = new Map<number, CardHandle>();
const timers = new Set<ReturnType<typeof setTimeout>>();

const visible = computed(() => props.cards.slice(0, SWIPE_STACK_SIZE));
const topHandle = () => (props.cards[0] ? handles.get(props.cards[0].id) : undefined);

const gesture = useSwipeGesture({
    enabled: () => !props.disabled && props.cards.length > 0,
    onVote: (vote, from) => cast(vote, from.dy),
    onTap: (x, width) => topHandle()?.tap(x, width),
});
const { dx, dy, dragging, hint } = gesture;

/** Votes on the top card, from a drag, a button or the keyboard. */
function cast(vote: SwipeVote, fromY = 0) {
    const card = props.cards[0];
    if (!card || props.disabled) return;
    gesture.reset();
    leaving.value = [
        ...leaving.value.filter((l) => l.card.id !== card.id),
        { card, vote, dy: fromY },
    ];
    const timer = setTimeout(() => {
        timers.delete(timer);
        leaving.value = leaving.value.filter((l) => l.card.id !== card.id);
    }, LEAVE_MS);
    timers.add(timer);
    emit('vote', vote);
}

const items = computed(() => {
    const here = new Set(visible.value.map((c) => c.id));
    return [
        ...leaving.value
            .filter((l) => !here.has(l.card.id))
            .map((l) => ({ card: l.card, depth: -1, out: l as Leaving | null })),
        ...visible.value.map((card, depth) => ({ card, depth, out: null as Leaving | null })),
    ];
});

function styleOf(item: { depth: number; out: Leaving | null }) {
    const quick = props.reducedMotion;
    if (item.out) {
        const { vote, dy: y } = item.out;
        const to =
            vote === 'super'
                ? 'translate3d(0, -130%, 0)'
                : `translate3d(${vote === 'yes' ? 130 : -130}%, ${y}px, 0) rotate(${vote === 'yes' ? 18 : -18}deg)`;
        return {
            zIndex: 30,
            opacity: 0,
            transform: quick ? 'none' : to,
            transition: quick
                ? 'opacity 120ms linear'
                : `transform ${LEAVE_MS}ms ease-out, opacity ${LEAVE_MS}ms ease-in`,
        };
    }
    if (item.depth === 0) {
        const tilt = quick ? 0 : (dx.value / 24).toFixed(2);
        return {
            zIndex: 20,
            transform: `translate3d(${dx.value}px, ${dy.value}px, 0) rotate(${tilt}deg)`,
            transition: dragging.value || quick ? 'none' : 'transform 260ms ease-out',
        };
    }
    return {
        zIndex: 20 - item.depth,
        transform: `translate3d(0, ${item.depth * 10}px, 0) scale(${1 - item.depth * 0.04})`,
        transition: quick ? 'none' : 'transform 260ms ease-out',
    };
}

const setHandle = (id: number, el: unknown) => {
    if (el) handles.set(id, el as CardHandle);
    else handles.delete(id);
};

onBeforeUnmount(() => {
    for (const t of timers) clearTimeout(t);
});

defineExpose({
    cast,
    seek: (side: 'back' | 'forward') => topHandle()?.seek(side),
    toggleSound: () => topHandle()?.toggleSound(),
});
</script>

<template>
    <div class="relative h-full w-full">
        <div
            v-for="item in items"
            :key="item.card.id"
            class="absolute inset-0"
            :class="{
                'cursor-grab touch-none active:cursor-grabbing': item.depth === 0,
                'pointer-events-none': item.depth !== 0,
                'swipe-returned': item.depth === 0 && item.card.id === returned,
            }"
            :style="styleOf(item)"
            @pointerdown="item.depth === 0 && gesture.down($event)"
            @pointermove="gesture.move"
            @pointerup="gesture.up"
            @pointercancel="gesture.cancel"
        >
            <MatchCard
                :ref="(el: unknown) => setHandle(item.card.id, el)"
                :card="item.card"
                :active="item.depth === 0"
                :preload="item.depth === 1"
                :sound="sound"
                :volume="volume"
                :reduced-motion="reducedMotion"
                :hint="
                    item.out
                        ? { vote: item.out.vote, strength: 1 }
                        : item.depth === 0
                          ? hint
                          : NO_HINT
                "
                @update:sound="$emit('update:sound', $event)"
            />
        </div>
    </div>
</template>

<style scoped>
@media (prefers-reduced-motion: no-preference) {
    .swipe-returned {
        animation: swipe-returned 260ms ease-out;
    }
}

@keyframes swipe-returned {
    from {
        opacity: 0;
        translate: 0 -60%;
    }
}
</style>
