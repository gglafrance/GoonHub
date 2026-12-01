<script setup lang="ts">
import type { ProfileBlock, ProfileLayoutBlock } from '~/types/profile';
import type { DragItem } from '~/composables/usePointerDrag';
import type { BlockPosition } from '~/utils/profileLayout';

// A block in the editor: rendered as on the profile with the owner's live data (its draft
// options; hidden blocks too, dimmed), and its controls: handle (pointer drag, or Space then
// the arrows), show/hide, duplicate, settings, remove. A click selects it (settings in the
// inspector). The content is inert: its links do not navigate while editing.
const props = defineProps<{ block: ProfileLayoutBlock; at: BlockPosition }>();
const editor = useProfileEditorContext();

const id = computed(() => props.block.id ?? '');
const label = computed(() => editor.blockLabel(props.block));
const info = computed(() => editor.typeInfo(props.block.type));
const item = computed<DragItem>(() => ({ kind: 'block', id: id.value, label: label.value }));
const selected = computed(
    () => editor.selection.value?.kind === 'block' && editor.selection.value.id === id.value,
);
const dragging = computed(
    () => editor.drag.item.value?.kind === 'block' && editor.drag.item.value.id === id.value,
);
const grabbed = computed(
    () => editor.grabbed.value?.kind === 'block' && editor.grabbed.value.id === id.value,
);
const canLayout = computed(() => editor.can.value.layout);

const preview = computed(() => editor.previewOf(props.block));
const view = computed<ProfileBlock>(() => {
    const data = preview.value.block;
    return {
        ...(data ?? {
            type: props.block.type,
            label: label.value,
            privacy_item: info.value?.privacy_item ?? '',
            config: props.block.config,
            locked: false,
            empty: false,
        }),
        id: id.value,
    };
});
const full = computed(() => {
    const n = editor.sections.value.reduce(
        (acc, s) => acc + s.columns.reduce((m, c) => m + c.length, 0),
        0,
    );
    return n >= editor.state.value.limits.max_blocks_per_tab;
});

function select() {
    editor.select({ kind: 'block', id: id.value });
}

function toggleVisible() {
    editor.updateSections((s) =>
        replaceBlockAt(s, props.at, { ...props.block, visible: !props.block.visible }),
    );
    editor.announce(`${label.value} ${props.block.visible ? 'hidden' : 'shown'}.`);
}

function duplicate() {
    const copy = editor.newId('b');
    editor.updateSections((s) => duplicateBlockAt(s, props.at, copy));
    editor.select({ kind: 'block', id: copy });
    editor.announce(`${label.value} duplicated.`);
}

function remove() {
    editor.updateSections((s) => removeBlockAt(s, props.at));
    if (selected.value) editor.select(null);
    editor.announce(`${label.value} removed. Undo with Ctrl+Z.`);
}

const control =
    'flex h-7 w-7 items-center justify-center rounded text-white/70 hover:bg-white/10 hover:text-white';
</script>

<template>
    <div
        class="group/block relative rounded-xl transition-[opacity,box-shadow]"
        :class="[
            selected || grabbed ? 'ring-lava/60 ring-2' : 'hover:ring-1 hover:ring-white/20',
            dragging ? 'opacity-30' : '',
        ]"
        @click="select"
    >
        <div
            class="pointer-events-none select-none"
            :class="block.visible ? '' : 'opacity-45 grayscale'"
            inert
        >
            <div
                v-if="preview.status === 'loading'"
                class="glass-panel space-y-3 p-4"
                aria-busy="true"
            >
                <div class="flex items-center gap-2">
                    <Icon
                        :name="PROFILE_BLOCK_ICONS[block.type] ?? 'heroicons:squares-2x2'"
                        size="14"
                        class="text-lava"
                    />
                    <span class="text-xs font-semibold tracking-wide text-white uppercase">
                        {{ label }}
                    </span>
                </div>
                <div class="h-20 animate-pulse rounded-lg bg-white/[0.04]" />
            </div>
            <div
                v-else-if="preview.status === 'error' || view.unavailable"
                class="glass-panel space-y-2 p-4"
            >
                <div class="flex items-center gap-2">
                    <Icon
                        :name="PROFILE_BLOCK_ICONS[block.type] ?? 'heroicons:squares-2x2'"
                        size="14"
                        class="text-lava"
                    />
                    <span class="text-xs font-semibold tracking-wide text-white uppercase">
                        {{ label }}
                    </span>
                </div>
                <p class="text-dim text-[11px]">
                    {{
                        view.unavailable
                            ? 'You do not have the permission this block needs: nobody sees it here.'
                            : 'The preview could not be loaded.'
                    }}
                </p>
            </div>
            <ProfileBlockRenderer v-else :block="view" :owner="true" />
        </div>

        <div class="pointer-events-none absolute top-2 left-2 flex gap-1">
            <span
                v-if="!block.visible"
                class="flex items-center gap-1 rounded bg-black/70 px-1.5 py-0.5 text-[10px]
                    text-white backdrop-blur"
            >
                <Icon name="heroicons:eye-slash" size="11" />
                Hidden
            </span>
            <span
                v-if="block.locked_placeholder"
                class="flex items-center gap-1 rounded bg-black/70 px-1.5 py-0.5 text-[10px]
                    text-white backdrop-blur"
                title="Viewers who may not see it get a Private placeholder"
            >
                <Icon name="heroicons:lock-closed" size="11" />
                Placeholder
            </span>
        </div>

        <div
            class="absolute top-1.5 right-1.5 flex items-center gap-0.5 rounded-md border
                border-white/10 bg-black/75 p-0.5 backdrop-blur transition-opacity"
            :class="
                selected || grabbed
                    ? 'opacity-100'
                    : `opacity-100 md:opacity-0 md:group-hover/block:opacity-100
                        md:focus-within:opacity-100`
            "
            @click.stop
        >
            <button
                v-if="canLayout"
                type="button"
                :class="[control, 'cursor-grab touch-none active:cursor-grabbing']"
                :data-drag-handle="`block:${id}`"
                aria-roledescription="sortable block"
                :aria-label="`Move ${label}`"
                :aria-pressed="grabbed"
                @pointerdown="editor.drag.start($event, item)"
                @keydown="editor.onHandleKey($event, item)"
            >
                <Icon name="heroicons:arrows-pointing-out" size="13" />
            </button>
            <button
                v-if="canLayout"
                type="button"
                :class="control"
                :title="block.visible ? 'Hide' : 'Show'"
                :aria-label="block.visible ? `Hide ${label}` : `Show ${label}`"
                @click="toggleVisible"
            >
                <Icon :name="block.visible ? 'heroicons:eye' : 'heroicons:eye-slash'" size="13" />
            </button>
            <button
                v-if="canLayout && !full"
                type="button"
                :class="control"
                title="Duplicate"
                :aria-label="`Duplicate ${label}`"
                @click="duplicate"
            >
                <Icon name="heroicons:document-duplicate" size="13" />
            </button>
            <button
                type="button"
                :class="control"
                title="Settings"
                :aria-label="`Settings of ${label}`"
                @click="select"
            >
                <Icon name="heroicons:adjustments-horizontal" size="13" />
            </button>
            <button
                v-if="canLayout"
                type="button"
                :class="[control, 'hover:text-lava']"
                title="Remove"
                :aria-label="`Remove ${label}`"
                @click="remove"
            >
                <Icon name="heroicons:x-mark" size="14" />
            </button>
        </div>
    </div>
</template>
