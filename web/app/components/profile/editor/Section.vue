<script setup lang="ts">
import type { ProfileSectionConfig } from '~/types/profile';
import type { DragItem } from '~/composables/usePointerDrag';

// A section in the editor: its handle (reorder), its column layout (miniatures, and on two
// column sections a handle between the columns that snaps to 1/3, 1/2 or 2/3), duplicate and
// remove, and its columns of blocks.
const props = defineProps<{ section: ProfileSectionConfig; index: number }>();
const editor = useProfileEditorContext();

const item = computed<DragItem>(() => ({
    kind: 'section',
    id: props.section.id,
    label: `Section ${props.index + 1}`,
}));
const selected = computed(
    () =>
        editor.selection.value?.kind === 'section' &&
        editor.selection.value.id === props.section.id,
);
const dragging = computed(
    () =>
        editor.drag.item.value?.kind === 'section' &&
        editor.drag.item.value.id === props.section.id,
);
const grabbed = computed(
    () => editor.grabbed.value?.kind === 'section' && editor.grabbed.value.id === props.section.id,
);
const columnClasses = computed(() => sectionColumnClasses(props.section.template));
const widths = computed(() => SECTION_TEMPLATE_WIDTHS[props.section.template] ?? [12]);
const canLayout = computed(() => editor.can.value.layout);

function setTemplate(template: string) {
    if (template === props.section.template) return;
    editor.updateSections((s) =>
        s.map((x) => (x.id === props.section.id ? setSectionTemplate(x, template) : x)),
    );
    const label = editor.state.value.section_templates.find((t) => t.id === template)?.label;
    editor.announce(`${item.value.label}: ${label ?? template}.`);
}

function duplicate() {
    editor.updateSections((s) =>
        duplicateSectionAt(s, props.index, layoutIds(editor.draft.value.tabs)),
    );
    editor.announce(`${item.value.label} duplicated.`);
}

function remove() {
    editor.updateSections((s) => removeSectionAt(s, props.index));
    if (selected.value) editor.select(null);
    editor.announce(`${item.value.label} removed. Undo with Ctrl+Z.`);
}

// Resize handle of two column sections: the pointer position snaps to a template
const grid = ref<HTMLElement | null>(null);
const resizing = ref(false);
function onResizeDown(e: PointerEvent) {
    if (e.pointerType === 'mouse' && e.button !== 0) return;
    const el = grid.value;
    if (!el) return;
    e.preventDefault();
    resizing.value = true;
    const group = `resize:${props.section.id}`;
    const move = (ev: PointerEvent) => {
        const rect = el.getBoundingClientRect();
        const ratio = (ev.clientX - rect.left) / Math.max(1, rect.width);
        const template = templateForSplit(2, ratio);
        if (template !== props.section.template) {
            editor.updateSections(
                (s) =>
                    s.map((x) => (x.id === props.section.id ? setSectionTemplate(x, template) : x)),
                group,
            );
        }
    };
    const up = () => {
        resizing.value = false;
        window.removeEventListener('pointermove', move);
        window.removeEventListener('pointerup', up);
        window.removeEventListener('pointercancel', up);
    };
    window.addEventListener('pointermove', move);
    window.addEventListener('pointerup', up);
    window.addEventListener('pointercancel', up);
}
const SPLITS = ['1-2', '1-1', '2-1'];
function onResizeKey(e: KeyboardEvent) {
    const delta = e.key === 'ArrowLeft' ? -1 : e.key === 'ArrowRight' ? 1 : 0;
    if (!delta) return;
    e.preventDefault();
    const next = SPLITS[SPLITS.indexOf(props.section.template) + delta];
    if (next) setTemplate(next);
}
</script>

<template>
    <div
        class="group/section relative rounded-xl border border-dashed p-2 transition-colors"
        :class="[
            selected || grabbed
                ? 'border-lava/50 bg-lava/[0.02]'
                : 'border-white/10 hover:border-white/20',
            dragging ? 'opacity-40' : '',
        ]"
    >
        <div class="mb-2 flex flex-wrap items-center gap-1.5">
            <button
                v-if="canLayout"
                type="button"
                class="text-dim flex h-7 w-7 cursor-grab touch-none items-center justify-center
                    rounded-md hover:bg-white/5 hover:text-white active:cursor-grabbing"
                :data-drag-handle="`section:${section.id}`"
                aria-roledescription="sortable section"
                :aria-label="`Move ${item.label}`"
                :aria-pressed="grabbed"
                @pointerdown="editor.drag.start($event, item)"
                @keydown="editor.onHandleKey($event, item)"
            >
                <Icon name="heroicons:bars-3" size="14" />
            </button>
            <button
                type="button"
                class="text-dim text-[10px] tracking-wider uppercase hover:text-white"
                @click="editor.select({ kind: 'section', id: section.id })"
            >
                {{ item.label }}
            </button>
            <ProfileEditorTemplatePicker
                v-if="canLayout"
                compact
                :model-value="section.template"
                class="ml-1"
                @update:model-value="setTemplate"
            />
            <div v-if="canLayout" class="ml-auto flex items-center gap-0.5">
                <button
                    type="button"
                    class="text-dim flex h-7 w-7 items-center justify-center rounded-md
                        hover:bg-white/5 hover:text-white"
                    title="Duplicate the section"
                    aria-label="Duplicate the section"
                    :disabled="
                        editor.sections.value.length >= editor.state.value.limits.max_sections
                    "
                    @click="duplicate"
                >
                    <Icon name="heroicons:document-duplicate" size="13" />
                </button>
                <button
                    type="button"
                    class="text-dim hover:text-lava flex h-7 w-7 items-center justify-center
                        rounded-md hover:bg-white/5"
                    title="Remove the section"
                    aria-label="Remove the section"
                    @click="remove"
                >
                    <Icon name="heroicons:trash" size="13" />
                </button>
            </div>
        </div>
        <div ref="grid" class="relative grid grid-cols-1 gap-4 md:grid-cols-12">
            <ProfileEditorColumn
                v-for="(column, ci) in section.columns"
                :key="`${section.id}-${ci}`"
                :section="section"
                :section-index="index"
                :column="column"
                :column-index="ci"
                :class="columnClasses[ci]"
            />
            <button
                v-if="canLayout && widths.length === 2"
                type="button"
                role="slider"
                :aria-valuenow="widths[0]"
                aria-valuemin="4"
                aria-valuemax="8"
                :aria-valuetext="`${Math.round((widths[0]! / 12) * 100)}% and ${Math.round((widths[1]! / 12) * 100)}%`"
                aria-label="Column widths"
                class="group/resize absolute top-0 bottom-0 z-10 hidden w-4 -translate-x-1/2
                    cursor-col-resize touch-none items-center justify-center md:flex"
                :style="{ left: `${(widths[0]! / 12) * 100}%` }"
                @pointerdown="onResizeDown"
                @keydown="onResizeKey"
            >
                <span
                    class="h-12 w-1 rounded-full transition-colors"
                    :class="
                        resizing
                            ? 'bg-lava'
                            : `group-hover/resize:bg-lava/70 group-focus-visible/resize:bg-lava/70
                                bg-white/15`
                    "
                />
            </button>
        </div>
    </div>
</template>
