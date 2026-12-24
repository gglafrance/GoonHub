<script setup lang="ts">
import type { ProfileSectionConfig } from '~/types/profile';

// Settings of the selected section: its column layout, its place, duplicate and remove.
const props = defineProps<{ section: ProfileSectionConfig; index: number }>();
const editor = useProfileEditorContext();

const count = computed(() => editor.sections.value.length);
const blocks = computed(() => props.section.columns.reduce((n, c) => n + c.length, 0));

function setTemplate(template: string) {
    editor.updateSections((s) =>
        s.map((x) => (x.id === props.section.id ? setSectionTemplate(x, template) : x)),
    );
}

function move(delta: -1 | 1) {
    const to = sectionNeighbour(count.value, props.index, delta);
    if (to === null) return;
    editor.updateSections((s) => moveItem(s, props.index, to));
    editor.announce(`Section ${to + 1} of ${count.value}.`);
}

function duplicate() {
    editor.updateSections((s) =>
        duplicateSectionAt(s, props.index, layoutIds(editor.draft.value.tabs)),
    );
}

function remove() {
    editor.updateSections((s) => removeSectionAt(s, props.index));
    editor.select(null);
    editor.announce(`Section removed. Undo with Ctrl+Z.`);
}

const button =
    'border-border hover:border-lava/40 flex items-center gap-1 rounded-md border px-2 py-1 text-[11px] text-white disabled:opacity-30';
</script>

<template>
    <div class="space-y-4">
        <div class="space-y-1.5">
            <div class="text-dim text-[11px]">Columns</div>
            <ProfileEditorTemplatePicker
                v-if="editor.can.value.layout"
                :model-value="section.template"
                @update:model-value="setTemplate"
            />
            <p class="text-dim text-[10px]">
                Columns stack on phones. With two columns, drag the bar between them to change their
                widths. Removing a column moves its blocks to the last one.
            </p>
        </div>
        <p class="text-dim text-[11px]">{{ blocks }} block{{ blocks === 1 ? '' : 's' }}</p>
        <div v-if="editor.can.value.layout" class="flex flex-wrap gap-2">
            <button type="button" :class="button" :disabled="index === 0" @click="move(-1)">
                <Icon name="heroicons:arrow-up" size="12" />
                Up
            </button>
            <button type="button" :class="button" :disabled="index >= count - 1" @click="move(1)">
                <Icon name="heroicons:arrow-down" size="12" />
                Down
            </button>
            <button
                type="button"
                :class="button"
                :disabled="count >= editor.state.value.limits.max_sections"
                @click="duplicate"
            >
                <Icon name="heroicons:document-duplicate" size="12" />
                Duplicate
            </button>
            <button type="button" :class="[button, 'hover:text-lava']" @click="remove">
                <Icon name="heroicons:trash" size="12" />
                Remove
            </button>
        </div>
    </div>
</template>
