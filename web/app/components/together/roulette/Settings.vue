<script setup lang="ts">
import type { RouletteThen, RouletteVetoScope } from '~/types/together';

// Roulette settings of the lobby, in the host's settings dialog: vetoes per member (up to the
// server limit), per spin or for the session, the veto window and what happens to the scene.
// The dialog calls apply() when it saves.
const { socket } = useInjectedTogetherRoom();

const limits = computed(() => socket.config.value.roulette ?? null);
const vetoes = ref(1);
const scope = ref<RouletteVetoScope>('round');
const seconds = ref(10);
const then = ref<RouletteThen>('next');

onMounted(() => {
    const s = socket.roulette.value?.settings;
    if (!s) return;
    vetoes.value = s.vetoes;
    scope.value = s.veto_scope;
    seconds.value = s.veto_seconds;
    then.value = s.then;
});

const clamp = (v: number, lo: number, hi: number) =>
    Math.min(hi, Math.max(lo, Math.round(Number.isFinite(v) ? v : lo)));

/** Sends the settings when they changed. */
const apply = () => {
    const s = socket.roulette.value?.settings;
    const l = limits.value;
    if (!s || !l) return;
    const next = {
        vetoes: clamp(vetoes.value, 0, l.max_vetoes),
        veto_scope: scope.value,
        veto_seconds: clamp(seconds.value, l.veto_min_seconds, l.veto_max_seconds),
        then: then.value,
    };
    if (
        next.vetoes !== s.vetoes ||
        next.veto_scope !== s.veto_scope ||
        next.veto_seconds !== s.veto_seconds ||
        next.then !== s.then
    ) {
        socket.send({ t: 'roulette_settings', ...next });
    }
};
defineExpose({ apply });

const pill = (on: boolean) =>
    on
        ? 'border-lava/40 bg-lava/10 text-lava'
        : 'border-border bg-surface text-dim hover:text-white';
</script>

<template>
    <div v-if="limits" class="border-border space-y-3 border-t pt-4">
        <div class="flex items-center gap-1.5 text-xs font-semibold text-white">
            <Icon name="heroicons:sparkles" size="13" class="text-lava" />
            Roulette
        </div>
        <div class="grid grid-cols-2 gap-3">
            <div>
                <label class="text-dim mb-1 block text-[11px] font-medium">
                    Vetoes per member (max {{ limits.max_vetoes }})
                </label>
                <input
                    v-model.number="vetoes"
                    type="number"
                    min="0"
                    :max="limits.max_vetoes"
                    class="border-border bg-surface focus:border-lava/40 w-full rounded-lg border
                        px-3 py-1.5 text-xs text-white focus:outline-none"
                />
            </div>
            <div>
                <label class="text-dim mb-1 block text-[11px] font-medium">
                    Veto window ({{ limits.veto_min_seconds }}-{{ limits.veto_max_seconds }} s)
                </label>
                <input
                    v-model.number="seconds"
                    type="number"
                    :min="limits.veto_min_seconds"
                    :max="limits.veto_max_seconds"
                    class="border-border bg-surface focus:border-lava/40 w-full rounded-lg border
                        px-3 py-1.5 text-xs text-white focus:outline-none"
                />
            </div>
        </div>
        <div class="flex flex-wrap items-center gap-1">
            <span class="text-dim mr-1 text-[11px]">Vetoes count</span>
            <button
                v-for="o in [
                    { v: 'round' as const, label: 'Per spin' },
                    { v: 'session' as const, label: 'For the session' },
                ]"
                :key="o.v"
                class="rounded-full border px-2.5 py-1 text-[11px] transition-colors"
                :class="pill(scope === o.v)"
                :aria-pressed="scope === o.v"
                @click="scope = o.v"
            >
                {{ o.label }}
            </button>
        </div>
        <div class="flex flex-wrap items-center gap-1">
            <span class="text-dim mr-1 text-[11px]">The scene drawn</span>
            <button
                v-for="o in [
                    { v: 'next' as const, label: 'Plays next' },
                    { v: 'now' as const, label: 'Plays at once' },
                ]"
                :key="o.v"
                class="rounded-full border px-2.5 py-1 text-[11px] transition-colors"
                :class="pill(then === o.v)"
                :aria-pressed="then === o.v"
                @click="then = o.v"
            >
                {{ o.label }}
            </button>
        </div>
    </div>
</template>
