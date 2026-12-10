<script setup lang="ts">
// Roulette button of the room bar (next to the auto-next mode): opens the spin dialog for the
// members who may spin (control and goon2gether:roulette_spin), says why otherwise.
const { socket, rouletteOn, canSpin, canControl } = useInjectedTogetherRoom();

const open = ref(false);
const busy = computed(
    () => !!socket.roulette.value?.spinning || roundActive(socket.roulette.value?.round),
);
const filters = computed(() =>
    socket.roulette.value ? filtersSummary(socket.roulette.value.filters) : '',
);
const title = computed(() => {
    if (busy.value) return 'The roulette is spinning';
    if (!canControl.value) return 'Members with control of the lobby spin the roulette';
    if (!canSpin.value) return 'You cannot spin the roulette';
    return filters.value
        ? `Spin the roulette (last filters: ${filters.value})`
        : 'Spin the roulette: a random scene from your shared tastes';
});
</script>

<template>
    <div v-if="rouletteOn">
        <button
            class="border-border bg-panel flex h-7 items-center gap-1.5 rounded-md border px-2.5
                text-[11px] font-medium transition-all"
            :class="
                canSpin && !busy
                    ? 'hover:border-lava/30 hover:text-lava text-white'
                    : 'text-dim cursor-default'
            "
            :title="title"
            :aria-disabled="!canSpin || busy"
            @click="canSpin && !busy && (open = true)"
        >
            <Icon
                name="heroicons:sparkles"
                size="13"
                :class="busy ? 'text-lava motion-safe:animate-pulse' : ''"
            />
            <span>Roulette</span>
        </button>
        <TogetherRouletteSpinModal v-if="open" visible @close="open = false" />
    </div>
</template>
