<script setup lang="ts">
import type { PmvEditor } from '~/composables/usePmvEditor';

// Sources and style of the edit, and making it again around the locked cuts.
const props = defineProps<{ editor: PmvEditor }>();
const { draft, stats, generating } = props.editor;

const locked = computed(() => draft.value?.cuts.filter((c) => c.locked).length ?? 0);
const labels = computed(() => [
    ...new Set((draft.value?.cuts ?? []).flatMap((c) => (c.label ? [c.label] : []))),
]);
const button = `flex flex-1 items-center justify-center gap-1.5 rounded-lg px-3 py-2 text-xs
    font-semibold transition-all disabled:opacity-50`;
</script>

<template>
    <div v-if="draft" class="space-y-5">
        <div class="space-y-2">
            <div class="flex gap-2">
                <button
                    type="button"
                    :class="[button, 'bg-lava hover:bg-lava-glow text-white']"
                    :disabled="generating || !draft.sources.length"
                    @click="editor.regenerate(true)"
                >
                    <Icon name="heroicons:sparkles" size="14" />
                    {{ generating ? 'Cutting...' : 'Another version' }}
                </button>
                <button
                    type="button"
                    :class="[button, 'border-border text-dim border hover:text-white']"
                    :disabled="generating || !draft.sources.length"
                    title="Same draw, with the settings and sources below"
                    @click="editor.regenerate(false)"
                >
                    Apply the settings
                </button>
            </div>
            <p class="text-dim text-[11px]">
                Every cut that is not locked is made again
                <template v-if="locked">({{ locked }} locked)</template>. Undo brings them back.
            </p>
            <p v-if="stats" class="text-dim font-mono text-[11px]">
                {{ draft.cuts.length }} cuts, {{ stats.moments }} moments from
                {{ stats.scenes }} scenes
            </p>
        </div>
        <section class="space-y-2">
            <h3 class="text-xs font-medium text-white">Excerpts from</h3>
            <PmvSourcesEditor
                :model-value="draft.sources"
                @update:model-value="editor.change({ sources: $event })"
            />
        </section>
        <section class="space-y-2">
            <h3 class="text-xs font-medium text-white">Style</h3>
            <PmvStyleForm
                :model-value="draft.settings"
                :labels="labels"
                @update:model-value="editor.change({ settings: $event }, 'style')"
            />
        </section>
    </div>
</template>
