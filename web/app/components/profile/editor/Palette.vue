<script setup lang="ts">
import type { ProfileBlockTypeInfo } from '~/types/profile';
import type { BlockPosition } from '~/utils/profileLayout';

// The block palette: every block type with a schematic of what it shows. Drag one into a
// column (mouse or pen), or click it to add it to the target column (the column whose "Add a
// block" opened the palette, else the end of the first column) and open its settings.
const props = defineProps<{ target: BlockPosition | null }>();
const editor = useProfileEditorContext();

const listsOpen = ref(false);
const types = computed(() => editor.state.value.block_types);
const hasLists = computed(() => editor.state.value.lists.length > 0);
const full = computed(() => {
    const n = editor.sections.value.reduce(
        (acc, s) => acc + s.columns.reduce((m, c) => m + c.length, 0),
        0,
    );
    return n >= editor.state.value.limits.max_blocks_per_tab;
});
const tabHasSections = computed(() => {
    const tab = draftTab(editor.draft.value, editor.activeTab.value);
    return !!tab && (tab.kind === 'profile' || tab.kind === 'custom');
});
const usable = (t: ProfileBlockTypeInfo) => t.type !== 'custom_list' || hasLists.value;

function add(t: ProfileBlockTypeInfo) {
    if (!usable(t) || full.value) return;
    editor.addBlock(t.type, props.target);
}

function onPointerDown(e: PointerEvent, t: ProfileBlockTypeInfo) {
    // Touch scrolls the palette: on phones a tap adds the block
    if (e.pointerType === 'touch' || !usable(t) || full.value) return;
    editor.drag.start(e, { kind: 'palette', id: t.type, label: t.label });
}
</script>

<template>
    <div class="space-y-3">
        <p v-if="!editor.can.value.layout" class="text-dim text-[11px]">
            Arranging your profile needs a permission you do not have.
        </p>
        <p v-else-if="!tabHasSections" class="text-dim text-[11px]">
            This tab is a list: pick the Profile tab or a custom tab to add blocks.
        </p>
        <template v-else>
            <p class="text-dim text-[11px]">
                {{
                    target
                        ? 'Click a block to add it to this column, or drag it anywhere.'
                        : 'Drag a block into a column, or click it to add it to the first one.'
                }}
            </p>
            <p v-if="full" class="text-lava text-[11px]">
                This tab has the maximum number of blocks ({{
                    editor.state.value.limits.max_blocks_per_tab
                }}).
            </p>
            <ul class="space-y-1.5">
                <li v-for="t in types" :key="t.type">
                    <button
                        type="button"
                        class="group border-border hover:border-lava/40 flex w-full cursor-grab
                            items-center gap-2.5 rounded-lg border bg-white/[0.02] p-1.5 text-left
                            transition-colors active:cursor-grabbing disabled:cursor-not-allowed
                            disabled:opacity-40"
                        :disabled="!usable(t) || full"
                        @pointerdown="onPointerDown($event, t)"
                        @click="add(t)"
                    >
                        <ProfileEditorPaletteThumb :type="t.type" />
                        <span class="min-w-0 flex-1">
                            <span class="flex items-center gap-1.5 text-xs font-medium text-white">
                                <Icon
                                    :name="PROFILE_BLOCK_ICONS[t.type] ?? 'heroicons:squares-2x2'"
                                    size="12"
                                    class="text-lava"
                                />
                                {{ t.label }}
                            </span>
                            <span class="text-dim line-clamp-2 text-[10px]">{{
                                t.description
                            }}</span>
                        </span>
                        <Icon
                            name="heroicons:plus"
                            size="13"
                            class="text-dim group-hover:text-lava shrink-0"
                        />
                    </button>
                </li>
            </ul>
        </template>
        <button
            v-if="editor.can.value.scenes"
            type="button"
            class="text-dim hover:text-lava flex items-center gap-1 text-[11px]"
            @click="listsOpen = true"
        >
            <Icon name="heroicons:queue-list" size="12" />
            {{ hasLists ? 'Manage custom lists' : 'Create a custom list to place it as a block' }}
        </button>
        <button
            type="button"
            class="text-dim hover:text-lava flex items-center gap-1 text-[11px]"
            @click="editor.select({ kind: 'identity' })"
        >
            <Icon name="heroicons:user-circle" size="12" />
            Name, bio and images
        </button>
        <ProfileEditorListsModal :visible="listsOpen" @close="listsOpen = false" />
    </div>
</template>
