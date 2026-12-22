<script setup lang="ts">
import type { PmvEditor } from '~/composables/usePmvEditor';

// What needs attention in the editor: a conflict, missing scenes, beats that moved, and the
// limits of the last generation.
const props = defineProps<{ editor: PmvEditor }>();
const { broken, saveState, cutsStale, stats, generating } = props.editor;

const pmv = usePmvStore();
const warnings = computed(() =>
    stats.value ? pmvWarnings(stats.value, pmv.config?.max_conversions ?? 2) : [],
);
const hidden = ref(false);
watch(stats, () => (hidden.value = false));
const box = `border-border bg-surface flex flex-wrap items-center gap-2 rounded-lg border px-3 py-2
    text-xs text-white`;
const button = 'text-lava ml-auto font-medium hover:underline disabled:opacity-50';
</script>

<template>
    <div v-if="saveState === 'conflict'" :class="box">
        This PMV was changed in another tab or on another device: your last changes are not saved.
        <button type="button" :class="button" @click="editor.load()">Load the other version</button>
    </div>
    <div v-if="broken.length" :class="box">
        {{ broken.length }} {{ broken.length > 1 ? 'cuts use scenes' : 'cut uses a scene' }} that
        cannot be played anymore. Another excerpt of this PMV is shown instead.
        <button
            type="button"
            :class="button"
            :disabled="generating"
            @click="editor.replaceBroken()"
        >
            {{ generating ? 'Replacing...' : 'Replace them' }}
        </button>
    </div>
    <div v-if="cutsStale" :class="box">
        The rhythm changed: the cuts did not move.
        <button
            type="button"
            :class="button"
            :disabled="generating"
            @click="editor.regenerate(false)"
        >
            Make the edit again
        </button>
    </div>
    <div v-if="warnings.length && !hidden" :class="[box, 'text-dim']">
        <ul class="min-w-0 flex-1 space-y-0.5">
            <li v-for="w in warnings" :key="w">{{ w }}</li>
        </ul>
        <button type="button" class="hover:text-white" aria-label="Hide" @click="hidden = true">
            <Icon name="heroicons:x-mark" size="14" />
        </button>
    </div>
</template>
