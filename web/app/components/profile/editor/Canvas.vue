<script setup lang="ts">
// The sections of the tab being edited, as the profile renders them, each a drop area for the
// blocks; sections are reordered by their handle. A list tab (likes, ratings, jizz) has no
// sections: its settings are in the inspector.
const editor = useProfileEditorContext();

const tab = computed(() => draftTab(editor.draft.value, editor.activeTab.value));
const sections = computed(() => editor.sections.value);
const limits = computed(() => editor.state.value.limits);

const zone = 'sections';
const over = computed(() =>
    editor.drag.over.value?.zone === zone ? editor.drag.over.value.index : null,
);
const stop = editor.drag.register({
    key: zone,
    axis: 'vertical',
    accepts: (item) => item.kind === 'section',
    drop: (item, index) => {
        const from = sections.value.findIndex((s) => s.id === item.id);
        const to = from < 0 ? null : reorderTarget(from, index);
        if (to === null) return;
        editor.updateSections((s) => moveItem(s, from, to));
        editor.announce(`Section ${to + 1} of ${sections.value.length}.`);
    },
});
onBeforeUnmount(stop);

const TEMPLATES = ['1', '1-1', '2-1', '1-1-1'];
function addSection(template: string) {
    const id = editor.newId('s');
    editor.updateSections((s) => [...s, newSection(id, template)]);
    editor.select({ kind: 'section', id });
    editor.announce('Section added.');
}

const LIST_TAB_TEXT: Record<string, string> = {
    likes: 'This tab lists every video you liked (privacy: Liked videos).',
    ratings: 'This tab shows your ratings chart and the videos you rated (privacy: Ratings).',
    jizz: 'This tab lists the videos you came to (privacy: Jizz).',
};
</script>

<template>
    <div v-if="tab && tabHasSections(tab.kind)" class="space-y-4">
        <div :data-drop-zone="zone" class="space-y-4">
            <template v-for="(section, i) in sections" :key="section.id">
                <div
                    v-if="over === i"
                    class="bg-lava h-0.5 rounded-full shadow-[0_0_6px_color-mix(in_srgb,var(--color-lava)_60%,transparent)]"
                />
                <ProfileEditorSection data-drop-item :section="section" :index="i" />
            </template>
            <div
                v-if="over === sections.length"
                class="bg-lava h-0.5 rounded-full shadow-[0_0_6px_color-mix(in_srgb,var(--color-lava)_60%,transparent)]"
            />
        </div>
        <div
            v-if="sections.length === 0"
            class="border-border text-dim rounded-xl border border-dashed p-8 text-center text-xs"
        >
            This tab is empty: add a section, then blocks.
        </div>
        <div
            v-if="editor.can.value.layout && sections.length < limits.max_sections"
            class="flex flex-wrap items-center gap-2"
        >
            <span class="text-dim text-[11px]">Add a section</span>
            <button
                v-for="t in TEMPLATES"
                :key="t"
                type="button"
                class="border-border hover:border-lava/40 group flex items-center gap-1.5 rounded-md
                    border border-dashed px-2 py-1.5 transition-colors"
                :title="`Add a section: ${editor.state.value.section_templates.find((x) => x.id === t)?.label ?? t}`"
                @click="addSection(t)"
            >
                <ProfileEditorTemplateIcon :template="t" class="h-3.5 w-8" />
                <Icon name="heroicons:plus" size="11" class="text-dim group-hover:text-lava" />
            </button>
            <span class="text-dim font-mono text-[10px]">
                {{ sections.length }}/{{ limits.max_sections }}
            </span>
        </div>
    </div>
    <div v-else-if="tab" class="glass-panel text-dim space-y-2 p-6 text-center text-xs">
        <p>{{ LIST_TAB_TEXT[tab.kind] }}</p>
        <p>Its order and whether it is shown are set with the tab bar and the inspector.</p>
    </div>
</template>
