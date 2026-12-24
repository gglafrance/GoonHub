<script setup lang="ts">
import type { SwipeRule } from '~/types/swipe';

// Last step: name, size of the deck, durations, and what makes a match with more than two.
defineProps<{ people: number; maxDeck: number; canMessage: boolean }>();
const name = defineModel<string>('name', { required: true });
const deckSize = defineModel<number>('deckSize', { required: true });
const minMinutes = defineModel<number>('minMinutes', { required: true });
const maxMinutes = defineModel<number>('maxMinutes', { required: true });
const rule = defineModel<SwipeRule>('rule', { required: true });
const sendMessage = defineModel<boolean>('sendMessage', { required: true });

const RULES: { value: SwipeRule; label: string; hint: string }[] = [
    { value: 'all', label: 'Everybody', hint: 'A match needs a yes from every person' },
    { value: 'majority', label: 'Majority', hint: 'More than half of the people is enough' },
];
const FIELD = `border-border bg-surface focus:border-lava/40 w-full rounded-md border px-2.5 py-2
    text-xs text-white outline-none placeholder:text-white/30`;
</script>

<template>
    <div class="space-y-4 text-xs">
        <label class="block space-y-1">
            <span class="text-dim">Name (optional)</span>
            <input
                v-model="name"
                type="text"
                maxlength="100"
                placeholder="Tonight"
                :class="FIELD"
            />
        </label>
        <div class="grid grid-cols-3 gap-3">
            <label class="block space-y-1">
                <span class="text-dim">Cards</span>
                <input
                    v-model.number="deckSize"
                    type="number"
                    min="5"
                    :max="maxDeck"
                    :class="FIELD"
                />
            </label>
            <label class="block space-y-1">
                <span class="text-dim">Min. minutes</span>
                <input
                    v-model.number="minMinutes"
                    type="number"
                    min="0"
                    step="any"
                    :class="FIELD"
                />
            </label>
            <label class="block space-y-1">
                <span class="text-dim">Max. minutes</span>
                <input
                    v-model.number="maxMinutes"
                    type="number"
                    min="0"
                    step="any"
                    placeholder="None"
                    :class="FIELD"
                />
            </label>
        </div>
        <p class="text-dim text-[11px]">0 means no limit. Up to {{ maxDeck }} cards.</p>
        <div v-if="people > 2" class="space-y-1.5">
            <span class="text-dim">It is a match when</span>
            <div class="grid grid-cols-2 gap-2" role="radiogroup" aria-label="Match rule">
                <button
                    v-for="r in RULES"
                    :key="r.value"
                    type="button"
                    role="radio"
                    :aria-checked="rule === r.value"
                    class="rounded-lg border px-3 py-2 text-left transition-colors"
                    :class="
                        rule === r.value
                            ? 'border-lava/50 bg-lava/10'
                            : 'border-border hover:border-white/20'
                    "
                    @click="rule = r.value"
                >
                    <span class="block font-medium text-white">{{ r.label }}</span>
                    <span class="text-dim block text-[11px]">{{ r.hint }}</span>
                </button>
            </div>
        </div>
        <div v-if="canMessage" class="flex items-center justify-between gap-3">
            <span class="text-white">Send the invitation as a message too</span>
            <UiToggle v-model="sendMessage" />
        </div>
    </div>
</template>
