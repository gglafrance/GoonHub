<script setup lang="ts">
import type { MarkerLabel, MarkerLabelWithUsage } from '~/types/markerLabel';

// Create Label panel of Settings > Marker Labels.
const emit = defineEmits<{
    created: [label: MarkerLabelWithUsage];
    error: [message: string];
}>();

const { createMarkerLabel } = useApiMarkerLabels();

const name = ref('');
const description = ref('');
const color = ref<string>(TAG_COLOR_PRESETS[0]);
const creating = ref(false);

async function handleCreate() {
    if (!name.value.trim() || creating.value) return;
    creating.value = true;
    try {
        const label = await createMarkerLabel({
            name: name.value.trim(),
            color: color.value,
            description: description.value.trim(),
        });
        emit('created', { ...label, marker_count: 0, user_count: 0, default_tags: [] });
        name.value = '';
        description.value = '';
    } catch (e: unknown) {
        const conflict = getEntityConflict<MarkerLabel>(e);
        emit(
            'error',
            conflict
                ? `The label "${conflict.existing.name}" already exists`
                : e instanceof Error
                  ? e.message
                  : 'Failed to create the label',
        );
    } finally {
        creating.value = false;
    }
}
</script>

<template>
    <SettingsSection
        title="New label"
        description="Everyone picks from the same labels when they add a marker."
    >
        <form
            class="flex flex-wrap items-center gap-x-5 gap-y-3 px-4 py-4 sm:px-5"
            @submit.prevent="handleCreate"
        >
            <input
                v-model="name"
                type="text"
                placeholder="Label name"
                aria-label="Label name"
                :maxlength="MARKER_LABEL_MAX"
                class="settings-input min-w-0 flex-1 basis-52"
            />
            <input
                v-model="description"
                type="text"
                placeholder="Description (optional)"
                aria-label="Description"
                maxlength="500"
                class="settings-input min-w-0 flex-2 basis-72"
            />
            <div class="flex flex-wrap items-center gap-2" role="radiogroup" aria-label="Color">
                <button
                    v-for="preset in TAG_COLOR_PRESETS"
                    :key="preset"
                    type="button"
                    role="radio"
                    :aria-checked="color === preset"
                    :aria-label="`Color ${preset}`"
                    class="h-6 w-6 rounded-full border-2 transition-all"
                    :class="
                        color === preset
                            ? 'scale-110 border-white'
                            : 'border-transparent hover:scale-110'
                    "
                    :style="{ backgroundColor: preset }"
                    @click="color = preset"
                />
            </div>
            <button
                type="submit"
                :disabled="!name.trim() || creating"
                class="settings-button-primary ml-auto"
            >
                Create label
            </button>
        </form>
    </SettingsSection>
</template>
