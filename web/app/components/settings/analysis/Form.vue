<script setup lang="ts" generic="Settings extends Record<keyof Settings, unknown>">
import type { AnalysisField, AnalysisFieldGroup } from '~/types/analysis';

// Settings form built from a list of fields; saves the changed ones only
const props = defineProps<{
    groups: AnalysisFieldGroup<Settings>[];
    settings: Settings;
    save: (changes: Partial<Settings>) => Promise<unknown>;
}>();

type Field = AnalysisField<Settings>;
const fields = computed(() => props.groups.flatMap((g) => g.fields));
const stored = (field: Field) => props.settings[field.key];
const shown = (field: Field) =>
    field.type === 'number' ? shownAnalysisValue(field, Number(stored(field))) : stored(field);

// What is typed, by field
const typed = ref<Record<string, unknown>>({});
const reset = () => {
    typed.value = Object.fromEntries(fields.value.map((f) => [f.key, shown(f)]));
};
watch(() => props.settings, reset, { immediate: true });

const value = (field: Field): unknown =>
    field.type === 'number'
        ? parseAnalysisField(field, typed.value[field.key] as string | number)
        : typed.value[field.key];
const changed = computed(() =>
    fields.value.filter((f) => String(typed.value[f.key]) !== String(shown(f))),
);

useSettingsForm({
    dirty: () => changed.value.length > 0,
    save: () =>
        props.save(
            Object.fromEntries(changed.value.map((f) => [f.key, value(f)])) as Partial<Settings>,
        ),
    discard: reset,
});
</script>

<template>
    <SettingsSection v-for="group in groups" :key="group.title" :title="group.title">
        <template v-for="field in group.fields" :key="field.key">
            <SettingsSwitch
                v-if="field.type === 'toggle'"
                :model-value="Boolean(typed[field.key])"
                :label="field.label"
                :hint="field.help"
                @update:model-value="typed[field.key] = $event"
            />
            <SettingsNumber
                v-else-if="field.type === 'number'"
                :model-value="typed[field.key] as number"
                :label="field.label"
                :hint="field.help"
                :min="field.min"
                :max="field.max"
                :step="field.step"
                :unit="field.unit"
                @update:model-value="typed[field.key] = $event"
            />
            <SettingsText
                v-else
                :model-value="String(typed[field.key] ?? '')"
                :label="field.label"
                :hint="field.help"
                :maxlength="100"
                @update:model-value="typed[field.key] = $event"
            />
        </template>
    </SettingsSection>
</template>
