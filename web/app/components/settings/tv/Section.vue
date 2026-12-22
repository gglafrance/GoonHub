<script setup lang="ts">
import type { TvSettings } from '~/types/tv';

// A group of switches and numbers of the TV settings.
type NumberKey = {
    [K in keyof TvSettings]: TvSettings[K] extends number ? K : never;
}[keyof TvSettings];
type BoolKey = {
    [K in keyof TvSettings]: TvSettings[K] extends boolean ? K : never;
}[keyof TvSettings];

const form = defineModel<TvSettings>({ required: true });

defineProps<{
    section: {
        title: string;
        hint: string;
        toggles: { key: BoolKey; label: string }[];
        numbers: { key: NumberKey; label: string; unit: string; min: number; max: number }[];
    };
}>();
</script>

<template>
    <section class="border-border border-t pt-4">
        <h4 class="text-xs font-semibold text-white">{{ section.title }}</h4>
        <p v-if="section.hint" class="text-dim mb-2 text-[11px]">{{ section.hint }}</p>
        <label
            v-for="t in section.toggles"
            :key="t.key"
            class="mt-1.5 flex items-center gap-2 text-xs text-white"
        >
            <input v-model="form[t.key]" type="checkbox" class="accent-lava" />
            {{ t.label }}
        </label>
        <div class="mt-3 flex flex-wrap gap-4">
            <label
                v-for="n in section.numbers"
                :key="n.key"
                class="text-dim flex flex-col gap-1 text-[11px]"
            >
                {{ n.label }}
                <span class="flex items-center gap-1">
                    <input
                        v-model.number="form[n.key]"
                        type="number"
                        :min="n.min"
                        :max="n.max"
                        class="border-border bg-surface focus:border-lava/40 w-20 rounded-md border
                            px-2 py-1 text-xs text-white outline-none"
                    />
                    {{ n.unit }}
                </span>
            </label>
        </div>
        <slot />
    </section>
</template>
