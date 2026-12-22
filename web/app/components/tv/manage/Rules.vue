<script setup lang="ts">
import type { TvRules } from '~/types/tv';

// What a TV channel, or one of its time slots, airs: the criteria of the search (in a dialog),
// the shape and the release years of the videos, and the order.
const rules = defineModel<TvRules>({ required: true });

const editing = ref(false);

const set = (patch: Partial<TvRules>) => {
    rules.value = { ...rules.value, ...patch };
};
const setYear = (key: 'min_year' | 'max_year', e: Event) =>
    set({ [key]: optionalNumber((e.target as HTMLInputElement).value) || undefined });

// The search criteria only: the rest has its own fields
const criteria = computed(() =>
    describeTvRules({ filters: rules.value.filters, order: rules.value.order }).slice(0, -1),
);

const input =
    'border-border bg-surface focus:border-lava/40 w-20 rounded-md border px-2 py-1 text-xs text-white outline-none';
const label = 'text-dim flex flex-col gap-1 text-[11px]';
</script>

<template>
    <div class="space-y-3">
        <div class="flex flex-wrap items-center gap-1.5">
            <span
                v-for="line in criteria"
                :key="line"
                class="border-border bg-surface rounded-md border px-2 py-1 text-[11px]
                    text-white/80"
            >
                {{ line }}
            </span>
            <button
                type="button"
                class="border-border hover:border-border-hover rounded-md border px-2.5 py-1
                    text-[11px] font-medium text-white"
                @click="editing = true"
            >
                Choose the videos
            </button>
        </div>
        <div class="flex flex-wrap items-end gap-4">
            <label :class="label">
                Shape
                <UiSelectMenu
                    :model-value="rules.orientation ?? ''"
                    :options="[...TV_ORIENTATIONS]"
                    @update:model-value="set({ orientation: $event as TvRules['orientation'] })"
                />
            </label>
            <label :class="label">
                Order
                <UiSelectMenu
                    :model-value="rules.order || 'random'"
                    :options="[...TV_ORDERS]"
                    @update:model-value="set({ order: $event as TvRules['order'] })"
                />
            </label>
            <label :class="label">
                Released from
                <input
                    type="number"
                    min="1900"
                    max="2200"
                    placeholder="Year"
                    :class="input"
                    :value="rules.min_year || ''"
                    @change="setYear('min_year', $event)"
                />
            </label>
            <label :class="label">
                to
                <input
                    type="number"
                    min="1900"
                    max="2200"
                    placeholder="Year"
                    :class="input"
                    :value="rules.max_year || ''"
                    @change="setYear('max_year', $event)"
                />
            </label>
        </div>
        <TvManageRulesModal
            v-if="editing"
            :filters="rules.filters"
            @save="
                set({ filters: $event });
                editing = false;
            "
            @close="editing = false"
        />
    </div>
</template>
