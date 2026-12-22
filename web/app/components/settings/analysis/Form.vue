<script setup lang="ts" generic="Settings extends Record<keyof Settings, unknown>">
import type { AnalysisField, AnalysisFieldGroup } from '~/types/analysis';

// Settings form built from a list of fields; saves the changed ones only
const props = defineProps<{ groups: AnalysisFieldGroup<Settings>[]; settings: Settings }>();
const emit = defineEmits<{ save: [changes: Partial<Settings>] }>();

type Field = AnalysisField<Settings>;
const fields = computed(() => props.groups.flatMap((g) => g.fields));
const stored = (field: Field) => props.settings[field.key];
const shown = (field: Field) =>
    field.type === 'number' ? shownAnalysisValue(field, Number(stored(field))) : stored(field);

// What is typed, by field
const typed = ref<Record<string, unknown>>({});
watch(
    () => props.settings,
    () => {
        typed.value = Object.fromEntries(fields.value.map((f) => [f.key, shown(f)]));
    },
    { immediate: true },
);

const value = (field: Field): unknown =>
    field.type === 'number'
        ? parseAnalysisField(field, typed.value[field.key] as string | number)
        : typed.value[field.key];
const invalid = (field: Field) => field.type === 'number' && value(field) === null;
const changed = computed(() =>
    fields.value.filter((f) => String(typed.value[f.key]) !== String(shown(f))),
);
const save = () =>
    emit(
        'save',
        Object.fromEntries(changed.value.map((f) => [f.key, value(f)])) as Partial<Settings>,
    );
</script>

<template>
    <form class="space-y-6" @submit.prevent="save">
        <div v-for="group in groups" :key="group.title" class="glass-panel p-5">
            <h3 class="mb-4 text-sm font-semibold text-white">{{ group.title }}</h3>
            <div class="divide-border divide-y">
                <div
                    v-for="field in group.fields"
                    :key="field.key"
                    class="flex items-center justify-between gap-4 py-3 first:pt-0 last:pb-0"
                >
                    <div class="min-w-0">
                        <label :for="`f-${field.key}`" class="text-sm font-medium text-white">
                            {{ field.label }}
                        </label>
                        <p class="text-dim mt-0.5 text-xs">{{ field.help }}</p>
                        <p v-if="invalid(field)" class="text-lava mt-1 text-[11px]">
                            From {{ field.min }} to {{ field.max }}
                        </p>
                    </div>
                    <UiToggle
                        v-if="field.type === 'toggle'"
                        :model-value="Boolean(typed[field.key])"
                        :aria-label="field.label"
                        @update:model-value="typed[field.key] = $event"
                    />
                    <span v-else class="flex shrink-0 items-center gap-2">
                        <input
                            :id="`f-${field.key}`"
                            v-model="typed[field.key]"
                            :type="field.type === 'number' ? 'number' : 'text'"
                            :min="field.min"
                            :max="field.max"
                            :step="field.step"
                            maxlength="100"
                            class="border-border bg-void/80 focus:border-lava/40 focus:ring-lava/20
                                w-28 rounded-lg border px-3 py-1.5 text-right text-sm text-white
                                transition-all focus:ring-1 focus:outline-none"
                        />
                        <span v-if="field.unit" class="text-dim w-10 text-xs">{{
                            field.unit
                        }}</span>
                    </span>
                </div>
            </div>
        </div>
        <div class="flex justify-end">
            <button
                type="submit"
                :disabled="!changed.length || changed.some(invalid)"
                class="bg-lava hover:bg-lava-glow rounded-lg px-4 py-2 text-xs font-semibold
                    text-white transition-all disabled:cursor-not-allowed disabled:opacity-40"
            >
                Save
            </button>
        </div>
    </form>
</template>
