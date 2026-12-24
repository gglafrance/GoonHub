<script setup lang="ts">
import type { SwipeCard, SwipeMatchEvent, SwipeSession, SwipeVote } from '~/types/swipe';

// The swipe screen: the pile, the buttons, the keyboard, and the match moment.
const props = defineProps<{ session: SwipeSession; paused: boolean }>();
const emit = defineEmits<{ results: []; changed: []; matched: []; more: [] }>();

const userId = computed(() => useAuthStore().user?.id ?? 0);
const audio = useHoverAudio();
const reducedMotion = useReducedMotion();
const stack = ref<{
    cast: (vote: SwipeVote) => void;
    seek: (side: 'back' | 'forward') => void;
    toggleSound: () => void;
} | null>(null);

// Always starts without sound: a tap on the video turns it on for the session
const sound = ref(false);

// Matches to celebrate, each once: told by the answer to my vote and by the live event
const moments = ref<{ card: SwipeCard; count: number }[]>([]);
const celebrated = new Set<number>();
function celebrate(card: SwipeCard, count: number) {
    if (celebrated.has(card.id)) return;
    celebrated.add(card.id);
    moments.value = [...moments.value, { card, count }];
    emit('matched');
}

const deck = useSwipeDeck(props.session.id, {
    onSessionChanged: () => emit('changed'),
    onMatch: celebrate,
});
const { cards, voted, total, loading, exhausted, stalled, undoing, error, returned, canUndo } =
    deck;

const people = computed(() =>
    swipePeopleLabel(
        props.session.participants
            .filter((p) => p.id !== userId.value && p.status === 'joined')
            .map(swipeUserName),
    ),
);
const progress = computed(() => (total.value ? (voted.value / total.value) * 100 : 0));

// More cards were added
watch(
    () => props.session.cards,
    (now, before) => {
        if (now > before) void deck.reload();
    },
);
const jobStatus = useJobStatusStore();
watch(() => jobStatus.lastReconnectedAt, deck.reload);

function onKey(e: KeyboardEvent) {
    if (props.paused || isTypingTarget(e.target)) return;
    const action = swipeKeyAction(e);
    if (!action) return;
    e.preventDefault();
    if (moments.value.length) {
        moments.value = moments.value.slice(1);
        return;
    }
    if (action === 'undo') void deck.undo();
    else if (action === 'sound') stack.value?.toggleSound();
    else if (action === 'back' || action === 'forward') stack.value?.seek(action);
    else stack.value?.cast(action);
}

let unsubscribe: (() => void) | null = null;
onMounted(() => {
    audio.init();
    window.addEventListener('keydown', onKey);
    unsubscribe = onSSEEvent('swipe:match', (e) => {
        const data = e.data as unknown as SwipeMatchEvent;
        if (data?.session_id !== props.session.id || !data.scene) return;
        deck.markMatched(data.scene.id);
        celebrate(data.scene, data.matches);
    });
    void deck.load();
});
onBeforeUnmount(() => {
    window.removeEventListener('keydown', onKey);
    unsubscribe?.();
});
</script>

<template>
    <div class="flex h-full min-h-0 flex-col gap-3">
        <div class="flex items-center gap-3">
            <div class="bg-surface h-1 flex-1 overflow-hidden rounded-full">
                <div class="bg-lava h-full transition-all" :style="{ width: `${progress}%` }" />
            </div>
            <span class="text-dim font-mono text-[11px]">{{ voted }} / {{ total }}</span>
        </div>
        <p v-if="stalled" class="text-dim text-center text-[11px]" role="status">
            Connection lost: your votes are kept and sent again.
        </p>
        <p v-else-if="error" class="text-lava text-center text-[11px]" role="alert">{{ error }}</p>

        <div class="relative mx-auto min-h-0 w-full max-w-md flex-1 pb-4">
            <MatchStack
                v-if="cards.length || !exhausted"
                ref="stack"
                :cards="cards"
                :sound="sound"
                :volume="audio.volume.value"
                :reduced-motion="reducedMotion"
                :disabled="undoing || paused"
                :returned="returned"
                @vote="deck.vote"
                @update:sound="sound = $event"
            />
            <div
                v-if="loading && !cards.length"
                class="absolute inset-0 flex items-center justify-center"
            >
                <LoadingSpinner label="Dealing the cards..." />
            </div>
            <MatchFinished
                v-else-if="!cards.length"
                :session="session"
                @results="emit('results')"
                @more="emit('more')"
            />
            <MatchMoment
                v-if="moments[0]"
                :card="moments[0].card"
                :count="moments[0].count"
                :people="people"
                @close="moments = moments.slice(1)"
                @results="((moments = []), emit('results'))"
            />
        </div>

        <MatchButtons
            class="shrink-0"
            :disabled="!cards.length || undoing"
            :can-undo="canUndo"
            @vote="stack?.cast($event)"
            @undo="deck.undo"
        />
    </div>
</template>
