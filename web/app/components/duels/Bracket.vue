<script setup lang="ts">
import type { DuelBracket } from '~/types/duels';

// The rounds of a tournament, the match being played highlighted.
const props = defineProps<{ bracket: DuelBracket }>();

const items = computed(() => new Map(props.bracket.items.map((i) => [i.id, i])));
const rounds = computed(() => bracketRounds(props.bracket));
const current = computed(() => bracketNext(props.bracket));
const nameOf = (id: number) => (id ? (items.value.get(id)?.name ?? 'Not available') : '');
const thumb = (id: number) => {
    const item = items.value.get(id);
    return item ? rankedItemImage(item) : null;
};
</script>

<template>
    <div class="flex gap-3 overflow-x-auto pb-2">
        <section v-for="round in rounds" :key="round.name" class="flex w-48 shrink-0 flex-col">
            <h3 class="text-dim mb-2 text-[11px] font-semibold tracking-wide uppercase">
                {{ round.name }}
            </h3>
            <div class="flex flex-1 flex-col justify-around gap-2">
                <div
                    v-for="m in round.matches"
                    :key="m.match"
                    class="bg-panel overflow-hidden rounded-lg border"
                    :class="m.match === current ? 'border-lava/60' : 'border-border'"
                >
                    <div
                        v-for="(id, i) in m.sides"
                        :key="i"
                        class="flex h-8 items-center gap-2 px-1.5 text-[11px]"
                        :class="[
                            i === 0 ? 'border-border border-b' : '',
                            m.winner && m.winner === id
                                ? 'font-semibold text-white'
                                : m.winner
                                  ? 'text-dim line-through'
                                  : 'text-white/75',
                        ]"
                    >
                        <img
                            v-if="thumb(id)"
                            loading="lazy"
                            :src="thumb(id)!"
                            alt=""
                            class="h-5 w-8 shrink-0 rounded-sm object-cover"
                        />
                        <span class="truncate">{{ nameOf(id) }}</span>
                    </div>
                </div>
            </div>
        </section>
    </div>
</template>
