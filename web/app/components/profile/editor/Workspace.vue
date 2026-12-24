<script setup lang="ts">
import type { ProfileBlock, ProfileEdit } from '~/types/profile';

// The profile editor (orchestrator): the profile rendered with edit affordances (header, tabs,
// sections, blocks) or, with "View as", the server's preview for an audience; the inspector
// (side panel on large screens, bottom sheet on phones); the toolbar (undo/redo, view as,
// save/discard). Edits go to a local draft saved at once; leaving with unsaved changes asks
// first (route guard and beforeunload).
const props = defineProps<{ state: ProfileEdit; tab: string; seed: ProfileBlock[] }>();
const emit = defineEmits<{ saved: []; exit: [] }>();

const editor = provideProfileEditor(props.state, {
    tab: props.tab,
    seed: props.seed,
    onSaved: () => emit('saved'),
});

// Keyboard shortcuts: Ctrl/Cmd+Z, Ctrl/Cmd+Shift+Z (or Ctrl+Y), Ctrl/Cmd+S. Text fields keep
// their own undo.
const TEXT_INPUTS = new Set(['text', 'search', 'url', 'email', 'number', 'password', 'tel']);
function onKey(e: KeyboardEvent) {
    if (!(e.ctrlKey || e.metaKey) || e.altKey) return;
    const key = e.key.toLowerCase();
    const target = e.target as HTMLElement | null;
    const typing =
        !!target &&
        ((target instanceof HTMLInputElement && TEXT_INPUTS.has(target.type)) ||
            target instanceof HTMLTextAreaElement ||
            target.isContentEditable);
    if (key === 's') {
        e.preventDefault();
        editor.save();
        return;
    }
    if (typing || editor.viewAs.value !== 'self') return;
    if (key === 'z' && !e.shiftKey) {
        e.preventDefault();
        if (editor.canUndo.value) {
            editor.undo();
            editor.announce('Undone.');
        }
    } else if ((key === 'z' && e.shiftKey) || key === 'y') {
        e.preventDefault();
        if (editor.canRedo.value) {
            editor.redo();
            editor.announce('Redone.');
        }
    }
}

function onBeforeUnload(e: BeforeUnloadEvent) {
    if (editor.dirty.value) e.preventDefault();
}

onMounted(() => {
    window.addEventListener('keydown', onKey);
    window.addEventListener('beforeunload', onBeforeUnload);
});
onBeforeUnmount(() => {
    window.removeEventListener('keydown', onKey);
    window.removeEventListener('beforeunload', onBeforeUnload);
});

// Unsaved changes guard: leaving the edit mode or the page asks Save / Discard / Keep editing
const leaving = ref<((leave: boolean) => void) | null>(null);
function guard() {
    if (!editor.dirty.value) return true;
    return new Promise<boolean>((resolve) => {
        leaving.value = resolve;
    });
}
onBeforeRouteLeave(guard);
onBeforeRouteUpdate((to, from) =>
    to.path === from.path && to.query.edit === '1' ? true : guard(),
);

function settle(leave: boolean) {
    const resolve = leaving.value;
    leaving.value = null;
    resolve?.(leave);
}
async function saveAndLeave() {
    if (await editor.save()) settle(true);
}
function discardAndLeave() {
    editor.discard();
    settle(true);
}

const ghost = computed(() =>
    editor.drag.item.value
        ? { label: editor.drag.item.value.label, ...editor.drag.pointer.value }
        : null,
);
</script>

<template>
    <div class="space-y-3">
        <ProfileEditorToolbar @exit="emit('exit')" />
        <div class="lg:grid lg:grid-cols-[minmax(0,1fr)_20rem] lg:items-start lg:gap-4">
            <div class="min-w-0 space-y-4">
                <ProfileEditorViewAsPreview v-if="editor.viewAs.value !== 'self'" />
                <template v-else>
                    <ProfileEditorHeader />
                    <ProfileEditorTabBar />
                    <ProfileEditorCanvas />
                </template>
            </div>
            <ProfileEditorInspector />
        </div>

        <div aria-live="polite" class="sr-only">{{ editor.message.value }}</div>

        <Teleport to="body">
            <div
                v-if="ghost"
                class="border-lava/50 bg-panel/90 pointer-events-none fixed z-[70] flex
                    -translate-x-1/2 -translate-y-[130%] items-center gap-1.5 rounded-md border
                    px-2.5 py-1 text-[11px] font-medium whitespace-nowrap text-white shadow-lg
                    shadow-black/50 backdrop-blur"
                :style="{ left: `${ghost.x}px`, top: `${ghost.y}px` }"
            >
                <Icon name="heroicons:arrows-pointing-out" size="12" class="text-lava" />
                {{ ghost.label }}
            </div>
        </Teleport>

        <Teleport to="body">
            <div
                v-if="leaving"
                class="fixed inset-0 z-[60] flex items-center justify-center bg-black/60 p-4
                    backdrop-blur-sm"
                role="dialog"
                aria-modal="true"
                aria-labelledby="profile-editor-leave-title"
                @click.self="settle(false)"
                @keydown.esc="settle(false)"
            >
                <div class="glass-panel w-full max-w-sm space-y-3 p-4">
                    <h3 id="profile-editor-leave-title" class="text-sm font-semibold text-white">
                        Unsaved changes
                    </h3>
                    <p class="text-dim text-xs">
                        Your profile has changes that are not saved yet. Save them before leaving?
                    </p>
                    <p v-if="editor.error.value" class="text-lava text-[11px]">
                        {{ editor.error.value }}
                    </p>
                    <div class="flex flex-wrap justify-end gap-2">
                        <button
                            class="text-dim rounded-md px-3 py-1.5 text-xs hover:text-white"
                            @click="settle(false)"
                        >
                            Keep editing
                        </button>
                        <button
                            class="border-border hover:border-lava/40 rounded-md border px-3 py-1.5
                                text-xs text-white"
                            @click="discardAndLeave"
                        >
                            Discard
                        </button>
                        <button
                            class="bg-lava hover:bg-lava/90 rounded-md px-3 py-1.5 text-xs
                                font-medium text-white disabled:opacity-50"
                            :disabled="editor.saving.value"
                            @click="saveAndLeave"
                        >
                            {{ editor.saving.value ? 'Saving...' : 'Save and leave' }}
                        </button>
                    </div>
                </div>
            </div>
        </Teleport>
    </div>
</template>
