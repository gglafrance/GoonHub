<script setup lang="ts">
// Content of the inspector for the selection: block settings, section, tab, identity, or the
// palette (nothing selected, or "Add a block" of a column).
const editor = useProfileEditorContext();

const sel = computed(() => editor.selection.value);

const block = computed(() => {
    const s = sel.value;
    if (s?.kind !== 'block') return null;
    const at = findBlock(editor.sections.value, s.id);
    const b = at ? blockAt(editor.sections.value, at) : undefined;
    return at && b ? { at, block: b } : null;
});
const section = computed(() => {
    const s = sel.value;
    if (s?.kind !== 'section') return null;
    const index = editor.sections.value.findIndex((x) => x.id === s.id);
    return index >= 0 ? { index, section: editor.sections.value[index]! } : null;
});
const tab = computed(() => {
    const s = sel.value;
    return s?.kind === 'tab' ? draftTab(editor.draft.value, s.id) : undefined;
});

// A selection that no longer exists (undo, another tab) falls back to the palette
watch([block, section, tab, sel], () => {
    const s = sel.value;
    if (!s) return;
    if (
        (s.kind === 'block' && !block.value) ||
        (s.kind === 'section' && !section.value) ||
        (s.kind === 'tab' && !tab.value)
    ) {
        editor.select(null);
    }
});

const title = computed(() => {
    switch (sel.value?.kind) {
        case 'block':
            return block.value ? editor.blockLabel(block.value.block) : 'Block';
        case 'section':
            return `Section ${(section.value?.index ?? 0) + 1}`;
        case 'tab':
            return 'Tab';
        case 'identity':
            return 'Name, bio and images';
        default:
            return 'Add blocks';
    }
});
</script>

<template>
    <div class="space-y-3">
        <div class="flex items-center gap-2">
            <h2
                class="min-w-0 flex-1 truncate text-xs font-semibold tracking-wide text-white
                    uppercase"
            >
                {{ title }}
            </h2>
            <button
                v-if="sel"
                type="button"
                class="text-dim flex h-7 w-7 items-center justify-center rounded-md hover:bg-white/5
                    hover:text-white"
                aria-label="Close"
                @click="editor.select(null)"
            >
                <Icon name="heroicons:x-mark" size="15" />
            </button>
        </div>
        <ProfileEditorBlockSettings
            v-if="block"
            :key="block.block.id"
            :block="block.block"
            :at="block.at"
        />
        <ProfileEditorSectionSettings
            v-else-if="section"
            :section="section.section"
            :index="section.index"
        />
        <ProfileEditorTabSettings v-else-if="tab" :tab="tab" />
        <ProfileEditorIdentitySettings v-else-if="sel?.kind === 'identity'" />
        <ProfileEditorPalette v-else :target="sel?.kind === 'palette' ? sel.target : null" />
    </div>
</template>
