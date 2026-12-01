<script setup lang="ts">
import type { RouletteRound } from '~/types/together';

// Under the reel: the scene drawn and why (shared tags and actors), the veto countdown and
// button, the outcome of the round, and the vetoes so far (anonymous members as sent).
const props = defineProps<{
    round: RouletteRound;
    now: number;
    // the reel stopped (the scene can be shown)
    revealed: boolean;
    vetoesLeft: number;
    canVeto: boolean;
}>();

const emit = defineEmits<{
    veto: [];
}>();

const draw = computed(() => props.round.draw);
const active = computed(() => roundActive(props.round));
const secondsLeft = computed(() => (draw.value ? vetoSecondsLeft(draw.value, props.now) : 0));
const windowLeft = computed(() => (draw.value ? vetoWindowLeft(draw.value, props.now) : 0));
const hasWindow = computed(() => !!draw.value && draw.value.veto_until > draw.value.reveal_until);
const reasons = computed(() => [...(draw.value?.tags ?? []), ...(draw.value?.actors ?? [])]);
const then = computed(() => (props.round.then === 'now' ? 'plays now' : 'plays next'));

const outcome = computed(() => {
    switch (props.round.phase) {
        case 'accepted':
            return {
                icon: 'heroicons:check-circle',
                text: props.round.then === 'now' ? 'Playing now' : 'Queued to play next',
                class: 'text-emerald',
            };
        case 'cancelled':
            return { icon: 'heroicons:stop-circle', text: 'Roulette stopped', class: 'text-dim' };
        case 'exhausted':
            return {
                icon: 'heroicons:no-symbol',
                text: 'No scene left: spin again, maybe with other filters',
                class: 'text-dim',
            };
        case 'failed':
            return {
                icon: 'heroicons:exclamation-triangle',
                text: 'The scene could not be queued',
                class: 'text-lava',
            };
        default:
            return null;
    }
});

const vetoDisabled = computed(
    () => !props.canVeto || props.vetoesLeft <= 0 || secondsLeft.value <= 0 || !active.value,
);
const vetoTitle = computed(() => {
    if (!props.canVeto) return 'You cannot veto the roulette';
    if (props.vetoesLeft <= 0) return 'You have no veto left';
    return 'Veto this scene: the roulette draws another one';
});
</script>

<template>
    <div class="mt-3 space-y-2.5" aria-live="polite">
        <div v-if="draw && revealed" class="min-w-0">
            <div class="truncate text-sm font-semibold text-white" :title="draw.title">
                {{ draw.title || 'Untitled video' }}
            </div>
            <div v-if="reasons.length" class="mt-1 flex flex-wrap gap-1">
                <span
                    v-for="r in reasons"
                    :key="r"
                    class="border-lava/25 bg-lava/10 text-lava/90 rounded-full border px-2 py-px
                        text-[10px]"
                >
                    {{ r }}
                </span>
            </div>
        </div>
        <div v-else-if="draw" class="text-dim text-xs">Spinning...</div>

        <!-- Veto window -->
        <div v-if="active && revealed" class="space-y-1.5">
            <div class="h-1 overflow-hidden rounded-full bg-white/10">
                <div
                    class="bg-lava h-full rounded-full transition-[width] duration-200 ease-linear"
                    :style="{ width: `${Math.round(windowLeft * 100)}%` }"
                />
            </div>
            <div class="flex items-center gap-2">
                <span class="text-dim min-w-0 flex-1 text-[11px]">
                    <template v-if="hasWindow">
                        It {{ then }} in {{ secondsLeft }} s unless someone vetoes it
                    </template>
                    <template v-else>It {{ then }}</template>
                </span>
                <button
                    v-if="hasWindow"
                    class="border-lava/40 bg-lava/10 text-lava hover:bg-lava/20 flex h-7 shrink-0
                        items-center gap-1.5 rounded-md border px-2.5 text-[11px] font-medium
                        transition-all disabled:cursor-not-allowed disabled:opacity-40"
                    :disabled="vetoDisabled"
                    :title="vetoTitle"
                    @click="emit('veto')"
                >
                    <Icon name="heroicons:hand-raised" size="13" />
                    Veto
                    <span class="text-lava/70 font-mono">{{ vetoesLeft }}</span>
                </button>
            </div>
        </div>

        <div v-if="outcome" class="flex items-center gap-1.5 text-[11px]" :class="outcome.class">
            <Icon :name="outcome.icon" size="13" />
            {{ outcome.text }}
        </div>

        <ul v-if="round.vetoes.length" class="space-y-0.5">
            <li
                v-for="v in round.vetoes"
                :key="`${v.at}-${v.scene_id}`"
                class="text-dim flex items-center gap-1.5 truncate text-[10px]"
            >
                <Icon name="heroicons:hand-raised" size="11" class="shrink-0" />
                <span class="truncate">
                    {{ v.by.username }} vetoed <span class="text-white/70">{{ v.title }}</span>
                </span>
            </li>
        </ul>
    </div>
</template>
