<script setup lang="ts">
import type { Tag } from '~/types/tag';
import type { RouletteTagRef, RouletteWatched } from '~/types/together';

// Filter fields of a spin: tags to include and exclude, duration range (minutes), minimum
// rating (mean of the members here who rated the scene) and what was already watched.
defineProps<{
    tags: Tag[];
}>();

const include = defineModel<RouletteTagRef[]>('include', { required: true });
const exclude = defineModel<RouletteTagRef[]>('exclude', { required: true });
const minMinutes = defineModel<string>('minMinutes', { required: true });
const maxMinutes = defineModel<string>('maxMinutes', { required: true });
const minRating = defineModel<number | null>('minRating', { required: true });
const watched = defineModel<RouletteWatched>('watched', { required: true });

const pill = (on: boolean) =>
    on
        ? 'border-lava/40 bg-lava/10 text-lava'
        : 'border-border bg-surface text-dim hover:text-white';
</script>

<template>
    <div class="space-y-4">
        <TogetherRouletteTagPicker
            v-model="include"
            label="With every one of these tags"
            :tags="tags"
            :taken="exclude.map((t) => t.id)"
            :max="10"
        />
        <TogetherRouletteTagPicker
            v-model="exclude"
            label="Without these tags"
            :tags="tags"
            :taken="include.map((t) => t.id)"
            :max="20"
        />
        <div>
            <label class="text-dim mb-1 block text-[11px] font-medium">Duration (minutes)</label>
            <div class="flex items-center gap-2">
                <input
                    v-model="minMinutes"
                    type="number"
                    min="0"
                    step="1"
                    placeholder="Shortest"
                    aria-label="Shortest duration in minutes"
                    class="border-border bg-surface focus:border-lava/40 w-full rounded-lg border
                        px-3 py-1.5 text-xs text-white focus:outline-none"
                />
                <span class="text-dim text-xs">to</span>
                <input
                    v-model="maxMinutes"
                    type="number"
                    min="0"
                    step="1"
                    placeholder="Longest"
                    aria-label="Longest duration in minutes"
                    class="border-border bg-surface focus:border-lava/40 w-full rounded-lg border
                        px-3 py-1.5 text-xs text-white focus:outline-none"
                />
            </div>
        </div>
        <div>
            <label class="text-dim mb-1 block text-[11px] font-medium">
                Rating of the members here
            </label>
            <div class="flex flex-wrap gap-1">
                <button
                    v-for="o in ROULETTE_RATING_OPTIONS"
                    :key="String(o.value)"
                    class="rounded-full border px-2.5 py-1 text-[11px] transition-colors"
                    :class="pill(minRating === o.value)"
                    :aria-pressed="minRating === o.value"
                    @click="minRating = o.value"
                >
                    {{ o.label }}
                </button>
            </div>
        </div>
        <div>
            <label class="text-dim mb-1 block text-[11px] font-medium">Already watched</label>
            <div class="flex flex-wrap gap-1">
                <button
                    v-for="o in ROULETTE_WATCHED_OPTIONS"
                    :key="o.value"
                    class="rounded-full border px-2.5 py-1 text-[11px] transition-colors"
                    :class="pill(watched === o.value)"
                    :aria-pressed="watched === o.value"
                    @click="watched = o.value"
                >
                    {{ o.label }}
                </button>
            </div>
        </div>
    </div>
</template>
