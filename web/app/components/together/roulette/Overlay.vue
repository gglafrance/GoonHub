<script setup lang="ts">
// The roulette round over the room (docs/GOON2GETHER.md "Roulette"): shown to every member
// while a scene waits for vetoes, and a few seconds after the round ended. The reel animation
// and the countdown follow the server clock; the countdown timer only runs while it shows.
const room = useInjectedTogetherRoom();
const { socket, canControl, canVeto } = room;

const now = ref(socket.serverNow());
const revealed = ref(false);
const dismissed = ref<number | null>(null);
const reducedMotion = ref(false);

const round = computed(() => socket.roulette.value?.round ?? null);
const visible = computed(
    () => roundVisible(round.value, now.value) && dismissed.value !== round.value?.id,
);
const active = computed(() => roundActive(round.value));
const left = computed(() =>
    socket.roulette.value ? vetoesLeft(socket.roulette.value, socket.you.value) : 0,
);

let timer: ReturnType<typeof setInterval> | null = null;
const stopTimer = () => {
    if (timer) clearInterval(timer);
    timer = null;
};
const tick = () => {
    now.value = socket.serverNow();
    if (!roundVisible(round.value, now.value)) stopTimer();
};
const startTimer = () => {
    now.value = socket.serverNow();
    if (!timer && roundVisible(round.value, now.value)) timer = setInterval(tick, 250);
};

// A new draw spins the reel again; any round change restarts the countdown timer
watch(
    () => round.value?.draw?.id,
    () => {
        const d = round.value?.draw;
        revealed.value = !!d && revealProgress(d, socket.serverNow(), reducedMotion.value) >= 1;
    },
);
watch(() => [round.value?.id, round.value?.phase, round.value?.draw?.id], startTimer);

onMounted(() => {
    reducedMotion.value = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ?? false;
    const d = round.value?.draw;
    revealed.value = !!d && revealProgress(d, socket.serverNow(), reducedMotion.value) >= 1;
    startTimer();
});
onBeforeUnmount(stopTimer);

const veto = () => {
    const d = round.value?.draw;
    if (d) socket.send({ t: 'roulette_veto', draw: d.id });
};
const cancel = () => socket.send({ t: 'roulette_cancel' });
</script>

<template>
    <Transition
        enter-active-class="transition duration-200 ease-out"
        enter-from-class="-translate-y-2 opacity-0"
        leave-active-class="transition duration-150 ease-in"
        leave-to-class="-translate-y-2 opacity-0"
    >
        <section
            v-if="visible && round"
            class="border-lava/30 bg-panel/95 fixed top-[calc(var(--app-header-h)+3.75rem)] left-1/2
                z-40 w-[min(34rem,calc(100vw-1.5rem))] -translate-x-1/2 rounded-xl border p-3.5
                shadow-2xl backdrop-blur-md"
            aria-label="Roulette"
        >
            <header class="flex items-start gap-2">
                <div
                    class="border-lava/30 bg-lava/10 flex h-7 w-7 shrink-0 items-center
                        justify-center rounded-lg border"
                >
                    <Icon name="heroicons:sparkles" size="14" class="text-lava" />
                </div>
                <div class="min-w-0 flex-1">
                    <div class="text-xs font-semibold text-white">
                        Roulette
                        <span class="text-dim font-normal">by {{ round.spun_by.username }}</span>
                    </div>
                    <div class="text-dim truncate text-[10px]">
                        {{ tasteLabel(round.taste) }}
                        <template v-if="round.draws > 1"> · draw {{ round.draws }}</template>
                    </div>
                </div>
                <button
                    v-if="active && canControl"
                    class="text-dim h-7 shrink-0 rounded-md px-2 text-[11px] transition-colors
                        hover:text-white"
                    title="Stop the roulette: nothing is queued"
                    @click="cancel"
                >
                    Stop
                </button>
                <button
                    v-else-if="!active"
                    class="text-dim flex h-7 w-7 shrink-0 items-center justify-center rounded-md
                        transition-colors hover:text-white"
                    title="Close"
                    @click="dismissed = round.id"
                >
                    <Icon name="heroicons:x-mark" size="14" />
                </button>
            </header>

            <TogetherRouletteReel
                v-if="round.draw"
                class="mt-3"
                :draw="round.draw"
                :server-now="socket.serverNow"
                :reduced-motion="reducedMotion"
                @settled="revealed = true"
            />
            <TogetherRouletteResult
                :round="round"
                :now="now"
                :revealed="revealed || !active"
                :vetoes-left="left"
                :can-veto="canVeto"
                @veto="veto"
            />
        </section>
    </Transition>
</template>
