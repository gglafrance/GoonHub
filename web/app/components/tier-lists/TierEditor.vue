<script setup lang="ts">
import type { Tier, TierAutoBy } from '~/types/tierLists';

// The tiers of a list: name, color, order, number, and where the automatic filling cuts (a
// share of the ranked items, or a lowest duel rating).
const tiers = defineModel<Tier[]>('tiers', { required: true });
const autoBy = defineModel<TierAutoBy>('autoBy', { required: true });

const store = useDuelsStore();
const max = computed(() => store.config?.max_tiers ?? 20);
const shares = computed(() => normalizedShares(tiers.value));
const problem = computed(() => tiersProblem(tiers.value, autoBy.value));

const patch = (i: number, fields: Partial<Tier>) =>
    (tiers.value = tiers.value.map((t, at) => (at === i ? { ...t, ...fields } : t)));
const remove = (i: number) => (tiers.value = tiers.value.filter((_, at) => at !== i));
const add = () => (tiers.value = [...tiers.value, newTier(tiers.value)]);
function shift(i: number, by: number) {
    const next = [...tiers.value];
    const [t] = next.splice(i, 1);
    next.splice(i + by, 0, t!);
    tiers.value = next;
}
const setRating = (i: number, raw: string) =>
    patch(i, { min_rating: raw.trim() === '' ? null : Number(raw) });

const field = `border-border bg-void/80 focus:border-lava/40 rounded-md border px-2 py-1 text-xs
    text-white outline-none`;
const icon = 'text-dim p-1 transition-colors hover:text-white disabled:opacity-25';
</script>

<template>
    <div class="space-y-2">
        <div class="flex flex-wrap items-center gap-2 text-xs">
            <span class="text-dim">Fill by</span>
            <select v-model="autoBy" aria-label="Fill by" :class="field">
                <option value="share" class="bg-panel">share of the ranked items</option>
                <option value="rating" class="bg-panel">duel rating</option>
            </select>
        </div>
        <div v-for="(t, i) in tiers" :key="t.key || `new-${i}`" class="flex items-center gap-1.5">
            <input
                type="color"
                :value="t.color"
                :aria-label="`Color of ${t.name}`"
                class="border-border h-7 w-8 shrink-0 cursor-pointer rounded border bg-transparent
                    p-0.5"
                @input="patch(i, { color: ($event.target as HTMLInputElement).value })"
            />
            <input
                type="text"
                :value="t.name"
                :maxlength="TIER_NAME_MAX"
                aria-label="Name"
                :class="[field, 'min-w-0 flex-1']"
                @input="patch(i, { name: ($event.target as HTMLInputElement).value })"
            />
            <label v-if="autoBy === 'share'" class="text-dim flex items-center gap-1 text-[11px]">
                <input
                    type="number"
                    min="0"
                    max="100"
                    :value="t.share"
                    :aria-label="`Share of ${t.name}`"
                    :class="[field, 'w-15']"
                    @input="patch(i, { share: Number(($event.target as HTMLInputElement).value) })"
                />
                <span class="w-9 font-mono" title="Real share once the shares are added up">
                    {{ Math.round(shares[i] ?? 0) }}%
                </span>
            </label>
            <label v-else class="text-dim flex items-center gap-1 text-[11px]">
                from
                <input
                    type="number"
                    min="0"
                    max="5000"
                    step="10"
                    :value="t.min_rating ?? ''"
                    placeholder="any"
                    :aria-label="`Lowest rating of ${t.name}`"
                    :class="[field, 'w-18']"
                    @input="setRating(i, ($event.target as HTMLInputElement).value)"
                />
            </label>
            <button
                type="button"
                :class="icon"
                :disabled="i === 0"
                aria-label="Move up"
                @click="shift(i, -1)"
            >
                <Icon name="heroicons:chevron-up" size="13" />
            </button>
            <button
                type="button"
                :class="icon"
                :disabled="i === tiers.length - 1"
                aria-label="Move down"
                @click="shift(i, 1)"
            >
                <Icon name="heroicons:chevron-down" size="13" />
            </button>
            <button
                type="button"
                :class="icon"
                :disabled="tiers.length === 1"
                :aria-label="`Remove ${t.name}`"
                @click="remove(i)"
            >
                <Icon name="heroicons:x-mark" size="13" />
            </button>
        </div>
        <button
            v-if="tiers.length < max"
            type="button"
            class="border-border text-dim hover:border-lava/40 hover:text-lava w-full rounded-lg
                border border-dashed py-1.5 text-xs transition-colors"
            @click="add"
        >
            Add a tier
        </button>
        <p v-if="problem" class="text-lava text-xs">{{ problem }}</p>
    </div>
</template>
