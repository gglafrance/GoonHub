<script setup lang="ts">
// A duel session (docs/DUELS.md): the pair on the whole screen, how settled the ranking is, the
// last answer, the bracket of a tournament and its winner.
definePageMeta({ middleware: ['auth'], permissions: ['duels:use'] });
useHead({ title: 'Duels' });

const route = useRoute();
const router = useRouter();
const duel = useDuelSession(String(route.params.uuid));
const {
    session,
    itemType,
    pair,
    upcoming,
    history,
    loading,
    missing,
    error,
    exhausted,
    busy,
    bracket,
    isBracket,
    finished,
    canUndo,
} = duel;
onMounted(duel.load);

const showBracket = ref(false);
const champion = computed(() => (bracket.value ? bracketChampion(bracket.value) : null));
const matchLabel = computed(() =>
    bracket.value && pair.value?.match != null
        ? bracketMatchLabel(bracket.value, pair.value.match)
        : '',
);

// "Rating of X: +32" under the pair, for the last answer that counted
const last = computed(() => {
    const h = history.value[0];
    if (!h) return '';
    const { left, right } = h.pair;
    switch (h.result) {
        case 'left':
        case 'right': {
            const won = h.result === 'left' ? h.answer.left : h.answer.right;
            const name = h.result === 'left' ? left.name : right.name;
            return `${name || 'Untitled'} ${ratingDelta(won.before, won.after)}`;
        }
        case 'tie':
            return 'Tie';
        case 'skip':
            return 'Skipped';
        default:
            return `${(h.result === 'hide_left' ? left.name : right.name) || 'Untitled'} hidden`;
    }
});

const back = () => router.push('/duels');
</script>

<template>
    <div
        class="mx-auto flex h-[calc(100dvh-var(--app-header-h)-var(--app-bottom-nav-h))] min-h-112
            max-w-7xl flex-col gap-2.5 px-3 py-3 sm:px-5"
    >
        <div class="flex shrink-0 items-center gap-3">
            <button
                type="button"
                class="text-dim hover:text-white"
                title="Back to the duels"
                aria-label="Back to the duels"
                @click="back"
            >
                <Icon name="heroicons:arrow-left" size="18" />
            </button>
            <div class="min-w-0 flex-1">
                <h1 class="truncate text-sm font-semibold text-white">
                    {{ session?.label ?? 'Duels' }}
                </h1>
                <p v-if="matchLabel" class="text-dim truncate text-[11px]">{{ matchLabel }}</p>
                <p v-else-if="last" class="text-dim truncate text-[11px]" aria-live="polite">
                    {{ last }}
                </p>
            </div>
            <DuelsProgress
                v-if="session?.progress && !isBracket"
                :progress="session.progress"
                class="w-40 shrink-0 sm:w-72"
            />
            <button
                v-if="isBracket && !finished"
                type="button"
                class="border-border text-dim rounded-lg border px-2.5 py-1.5 text-xs
                    hover:text-white"
                :aria-pressed="showBracket"
                @click="showBracket = !showBracket"
            >
                Bracket
            </button>
        </div>

        <UiErrorAlert v-if="error" :message="error" class="shrink-0" />

        <DuelsMessage v-if="missing" title="This session is not here anymore">
            <NuxtLink to="/duels" class="text-lava text-xs hover:underline">
                Start new duels
            </NuxtLink>
        </DuelsMessage>
        <div v-else-if="finished && bracket" class="min-h-0 flex-1 space-y-5 overflow-y-auto">
            <DuelsWinner v-if="champion" :item="champion" :can-undo="canUndo" @undo="duel.undo()" />
            <DuelsBracket :bracket="bracket" />
        </div>
        <div v-else-if="showBracket && bracket" class="min-h-0 flex-1 overflow-y-auto">
            <DuelsBracket :bracket="bracket" />
        </div>
        <DuelsArena
            v-else-if="pair"
            :pair="pair"
            :next="upcoming"
            :mode="session?.mode ?? 'endless'"
            :busy="busy"
            :can-undo="canUndo"
            @answer="duel.answer"
            @undo="duel.undo()"
        />
        <DuelsMessage
            v-else-if="exhausted && !isBracket"
            title="Everything here was compared"
            text="You can go on with pairs you already saw, or see the ranking."
        >
            <button
                type="button"
                class="bg-lava hover:bg-lava-glow rounded-lg px-3 py-1.5 text-xs font-semibold
                    text-white"
                @click="duel.keepGoing()"
            >
                Go on
            </button>
            <button
                v-if="canUndo"
                type="button"
                class="border-border text-dim rounded-lg border px-3 py-1.5 text-xs
                    hover:text-white"
                @click="duel.undo()"
            >
                Undo
            </button>
            <NuxtLink
                :to="{ path: '/duels', query: { tab: 'ranking', type: itemType } }"
                class="border-border text-dim rounded-lg border px-3 py-1.5 text-xs
                    hover:text-white"
            >
                Ranking
            </NuxtLink>
        </DuelsMessage>
        <div v-else-if="loading || !error" class="flex flex-1 items-center justify-center">
            <LoadingSpinner label="Loading..." />
        </div>
        <DuelsMessage v-else title="No pair to show">
            <button
                type="button"
                class="border-border text-dim rounded-lg border px-3 py-1.5 text-xs
                    hover:text-white"
                @click="duel.load()"
            >
                Try again
            </button>
        </DuelsMessage>
    </div>
</template>
