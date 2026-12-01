<script setup lang="ts">
import type { ProfileLayoutBlock, ProfileSectionConfig } from '~/types/profile';

// A column of a section in the editor: a drop area for blocks (moved from anywhere in the
// tab, or new ones from the palette) showing where the dragged block would go, its blocks, and
// "Add a block" (opens the palette for this column).
const props = defineProps<{
    section: ProfileSectionConfig;
    sectionIndex: number;
    column: ProfileLayoutBlock[];
    columnIndex: number;
}>();
const editor = useProfileEditorContext();

const zone = computed(() => `col:${props.section.id}:${props.columnIndex}`);
const over = computed(() =>
    editor.drag.over.value?.zone === zone.value ? editor.drag.over.value.index : null,
);
const accepting = computed(() => {
    const item = editor.drag.item.value;
    return !!item && (item.kind === 'block' || item.kind === 'palette');
});
const blockCount = computed(() =>
    editor.sections.value.reduce((n, s) => n + s.columns.reduce((m, c) => m + c.length, 0), 0),
);
const full = computed(() => blockCount.value >= editor.state.value.limits.max_blocks_per_tab);

let stop: (() => void) | null = null;
watch(
    zone,
    (key) => {
        stop?.();
        stop = editor.drag.register({
            key,
            axis: 'vertical',
            accepts: (item) => item.kind === 'block' || (item.kind === 'palette' && !full.value),
            drop: (item, index) => {
                const to = { section: props.sectionIndex, column: props.columnIndex, index };
                if (item.kind === 'palette') {
                    editor.addBlock(item.id, to);
                    return;
                }
                const from = findBlock(editor.sections.value, item.id);
                if (!from) return;
                editor.updateSections((s) => moveBlock(s, from, to));
                const now = findBlock(editor.sections.value, item.id);
                if (now) {
                    editor.announce(
                        `${item.label}: ${describeBlockPosition(editor.sections.value, now)}.`,
                    );
                }
            },
        });
    },
    { immediate: true },
);
onBeforeUnmount(() => stop?.());

function openPalette() {
    editor.select({
        kind: 'palette',
        target: {
            section: props.sectionIndex,
            column: props.columnIndex,
            index: props.column.length,
        },
    });
}
</script>

<template>
    <div
        :data-drop-zone="zone"
        class="flex min-h-24 min-w-0 flex-col gap-4 rounded-lg p-0.5 transition-colors"
        :class="
            accepting
                ? over !== null
                    ? 'bg-lava/5 outline-lava/40 outline-1 outline-dashed'
                    : 'outline-1 outline-white/10 outline-dashed'
                : ''
        "
    >
        <template v-for="(block, bi) in column" :key="block.id ?? `${block.type}-${bi}`">
            <div
                v-if="over === bi"
                class="bg-lava -my-2 h-0.5 shrink-0 rounded-full
                    shadow-[0_0_6px_color-mix(in_srgb,var(--color-lava)_60%,transparent)]"
            />
            <ProfileEditorBlock
                data-drop-item
                :block="block"
                :at="{ section: sectionIndex, column: columnIndex, index: bi }"
            />
        </template>
        <div
            v-if="over === column.length"
            class="bg-lava -my-2 h-0.5 shrink-0 rounded-full shadow-[0_0_6px_color-mix(in_srgb,var(--color-lava)_60%,transparent)]"
        />
        <button
            v-if="editor.can.value.layout && !full"
            type="button"
            class="border-border text-dim hover:border-lava/40 hover:text-lava flex items-center
                justify-center gap-1 rounded-lg border border-dashed px-3 text-[11px]
                transition-colors"
            :class="column.length === 0 ? 'min-h-24 flex-1' : 'py-2'"
            @click="openPalette"
        >
            <Icon name="heroicons:plus" size="12" />
            {{ column.length === 0 ? 'Drop or add a block' : 'Add a block' }}
        </button>
    </div>
</template>
