<script setup lang="ts">
import type { Tag } from '~/types/tag';

// Create Tag panel of Settings > Tags.
const emit = defineEmits<{
    created: [tag: Tag];
    error: [message: string];
}>();

const { createTag } = useApiTags();

const name = ref('');
const color = ref<string>(TAG_COLOR_PRESETS[0]);
const creating = ref(false);

async function handleCreate() {
    if (!name.value.trim()) return;
    creating.value = true;
    try {
        const tag = await createTag(name.value.trim(), color.value);
        emit('created', { ...tag, scene_count: 0 });
        name.value = '';
    } catch (e: unknown) {
        emit('error', e instanceof Error ? e.message : 'Failed to create tag');
    } finally {
        creating.value = false;
    }
}
</script>

<template>
    <SettingsSection title="New tag">
        <form
            class="flex flex-wrap items-center gap-x-5 gap-y-3 px-4 py-4 sm:px-5"
            @submit.prevent="handleCreate"
        >
            <input
                v-model="name"
                type="text"
                placeholder="Tag name"
                aria-label="Tag name"
                maxlength="100"
                class="settings-input min-w-0 flex-1 basis-52"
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
                class="settings-button-primary"
            >
                Create tag
            </button>
        </form>
    </SettingsSection>
</template>
