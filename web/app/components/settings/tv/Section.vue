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
        description?: string;
        toggles: { key: BoolKey; label: string; hint?: string }[];
        numbers: {
            key: NumberKey;
            label: string;
            hint?: string;
            unit?: string;
            min: number;
            max: number;
            /** Switch this number depends on */
            needs?: BoolKey;
        }[];
    };
}>();
</script>

<template>
    <SettingsSection :title="section.title" :description="section.description">
        <SettingsSwitch
            v-for="t in section.toggles"
            :key="t.key"
            v-model="form[t.key]"
            :label="t.label"
            :hint="t.hint"
        />
        <SettingsNumber
            v-for="n in section.numbers"
            :key="n.key"
            v-model="form[n.key]"
            :label="n.label"
            :hint="n.hint"
            :unit="n.unit"
            :min="n.min"
            :max="n.max"
            :disabled="!!n.needs && !form[n.needs]"
        />
        <slot />
    </SettingsSection>
</template>
