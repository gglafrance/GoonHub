<script setup lang="ts">
import type { PmvEditor } from '~/composables/usePmvEditor';

// Top of the editor: name, saving, undo and redo, and the full-screen player.
const props = defineProps<{ editor: PmvEditor }>();
const { name, project, saveState, canUndo: undoable, canRedo: redoable } = props.editor;

const SAVE_LABELS: Record<typeof saveState.value, string> = {
    saved: 'Saved',
    dirty: 'Unsaved changes',
    saving: 'Saving...',
    error: 'Not saved, trying again',
    conflict: 'Changed elsewhere',
};
const icon = 'text-dim rounded p-1.5 transition-colors hover:text-white disabled:opacity-30';
</script>

<template>
    <div class="flex flex-wrap items-center gap-2">
        <NuxtLink to="/pmv" class="text-dim hover:text-white" aria-label="Back to the PMVs">
            <Icon name="heroicons:arrow-left" size="18" />
        </NuxtLink>
        <input
            v-model="name"
            maxlength="100"
            aria-label="Name of the PMV"
            class="hover:border-border focus:border-lava/40 min-w-0 flex-1 rounded-lg border
                border-transparent bg-transparent px-2 py-1 text-base font-semibold text-white
                focus:outline-none"
        />
        <span
            class="text-[11px]"
            :class="saveState === 'error' || saveState === 'conflict' ? 'text-lava' : 'text-dim'"
            role="status"
        >
            {{ SAVE_LABELS[saveState] }}
        </span>
        <button
            type="button"
            :class="icon"
            :disabled="!undoable"
            title="Undo (Ctrl+Z)"
            aria-label="Undo"
            @click="editor.undo()"
        >
            <Icon name="heroicons:arrow-uturn-left" size="16" />
        </button>
        <button
            type="button"
            :class="icon"
            :disabled="!redoable"
            title="Redo (Ctrl+Shift+Z)"
            aria-label="Redo"
            @click="editor.redo()"
        >
            <Icon name="heroicons:arrow-uturn-right" size="16" />
        </button>
        <NuxtLink
            v-if="project"
            :to="pmvPath(project.uuid)"
            class="border-border bg-panel text-dim hover:border-lava/30 hover:text-lava flex
                items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs"
        >
            <Icon name="heroicons:arrows-pointing-out" size="14" />
            Watch
        </NuxtLink>
    </div>
</template>
