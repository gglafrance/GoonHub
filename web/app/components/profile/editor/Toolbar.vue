<script setup lang="ts">
import type { ProfileViewAs } from '~/types/profile';

// The editor's toolbar, sticky under the header: undo/redo, "View as" (the server's preview of
// the draft for an audience), the save state, Discard, Save and Done.
const emit = defineEmits<{ exit: [] }>();
const editor = useProfileEditorContext();

const VIEW_AS: { value: ProfileViewAs; label: string; short: string }[] = [
    { value: 'self', label: 'Editing', short: 'Edit' },
    { value: 'public', label: 'Everyone', short: 'All' },
    { value: 'followers', label: 'Followers', short: 'Fol.' },
    { value: 'mutuals', label: 'Mutuals', short: 'Mut.' },
    { value: 'friends', label: 'Friends', short: 'Fr.' },
];

const isMac = computed(() => import.meta.client && /Mac|iP(hone|ad)/.test(navigator.platform));
const mod = computed(() => (isMac.value ? '⌘' : 'Ctrl+'));

const status = computed(() => {
    if (editor.saving.value) return 'Saving...';
    if (editor.dirty.value) return 'Unsaved changes';
    return 'All changes saved';
});

const iconButton =
    'text-dim hover:text-white disabled:opacity-30 disabled:hover:text-dim flex h-7 w-7 items-center justify-center rounded-md transition-colors hover:bg-white/5';
</script>

<template>
    <div
        class="glass-panel sticky top-[var(--app-header-h)] z-30 flex flex-wrap items-center gap-2
            px-3 py-2"
        role="toolbar"
        aria-label="Profile editor"
    >
        <div class="flex items-center gap-1.5 text-xs font-semibold text-white">
            <Icon name="heroicons:pencil-square" size="15" class="text-lava" />
            <span class="hidden sm:inline">Edit profile</span>
        </div>
        <div class="flex items-center">
            <button
                :class="iconButton"
                :disabled="!editor.canUndo.value || editor.viewAs.value !== 'self'"
                :title="`Undo (${mod}Z)`"
                aria-label="Undo"
                @click="editor.undo()"
            >
                <Icon name="heroicons:arrow-uturn-left" size="15" />
            </button>
            <button
                :class="iconButton"
                :disabled="!editor.canRedo.value || editor.viewAs.value !== 'self'"
                :title="`Redo (${mod}Shift+Z)`"
                aria-label="Redo"
                @click="editor.redo()"
            >
                <Icon name="heroicons:arrow-uturn-right" size="15" />
            </button>
        </div>
        <div
            class="border-border flex items-center rounded-md border p-0.5"
            role="radiogroup"
            aria-label="View as"
        >
            <span class="text-dim hidden px-1.5 text-[10px] md:inline">View as</span>
            <button
                v-for="v in VIEW_AS"
                :key="v.value"
                role="radio"
                :aria-checked="editor.viewAs.value === v.value"
                class="rounded px-1.5 py-0.5 text-[11px] font-medium transition-colors"
                :class="
                    editor.viewAs.value === v.value
                        ? 'bg-lava/15 text-lava'
                        : 'text-dim hover:text-white'
                "
                :title="
                    v.value === 'self'
                        ? 'Edit the profile'
                        : `See it as ${v.label.toLowerCase()} see it`
                "
                @click="editor.viewAs.value = v.value"
            >
                <span class="hidden sm:inline">{{ v.label }}</span>
                <span class="sm:hidden">{{ v.short }}</span>
            </button>
        </div>
        <div class="ml-auto flex items-center gap-2">
            <span
                class="hidden text-[10px] sm:inline"
                :class="editor.dirty.value ? 'text-white' : 'text-dim'"
                aria-live="polite"
            >
                {{ status }}
            </span>
            <button
                class="text-dim rounded-md px-2 py-1 text-[11px] hover:text-white
                    disabled:opacity-30"
                :disabled="!editor.dirty.value || editor.saving.value"
                @click="editor.discard()"
            >
                Discard
            </button>
            <button
                class="bg-lava hover:bg-lava/90 rounded-md px-3 py-1 text-[11px] font-medium
                    text-white disabled:opacity-40"
                :disabled="!editor.dirty.value || editor.saving.value"
                :title="`Save (${mod}S)`"
                @click="editor.save()"
            >
                {{ editor.saving.value ? 'Saving...' : 'Save' }}
            </button>
            <button
                class="border-border hover:border-lava/40 flex items-center gap-1 rounded-md border
                    px-2 py-1 text-[11px] text-white"
                @click="emit('exit')"
            >
                <Icon name="heroicons:check" size="12" />
                Done
            </button>
        </div>
        <p v-if="editor.error.value" class="text-lava w-full text-[11px]" role="alert">
            {{ editor.error.value }}
        </p>
    </div>
</template>
