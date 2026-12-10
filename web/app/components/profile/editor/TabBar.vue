<script setup lang="ts">
import type { ProfileTabConfig } from '~/types/profile';
import type { DragItem } from '~/composables/usePointerDrag';

// The tabs of the draft: a click edits the tab (its sections in the canvas, its settings in
// the inspector), the handle reorders them (pointer, or Space then the arrows), the last
// button adds a custom tab. Hidden tabs are dimmed.
const editor = useProfileEditorContext();

const TITLES: Record<string, string> = {
    profile: 'Profile',
    likes: 'Likes',
    ratings: 'Ratings',
    jizz: 'Jizz',
};
const ICONS: Record<string, string> = {
    profile: 'heroicons:user',
    likes: 'heroicons:heart',
    ratings: 'heroicons:star',
    jizz: 'fluent-emoji-high-contrast:sweat-droplets',
};

const tabs = computed(() => editor.draft.value.tabs);
const titleOf = (t: ProfileTabConfig) =>
    (t.kind === 'custom' ? t.title : TITLES[t.kind]) || 'Untitled';
const iconOf = (t: ProfileTabConfig) => t.icon || ICONS[t.kind] || 'heroicons:squares-2x2';
const itemOf = (t: ProfileTabConfig): DragItem => ({ kind: 'tab', id: t.id, label: titleOf(t) });

const zone = 'tabs';
const over = computed(() =>
    editor.drag.over.value?.zone === zone ? editor.drag.over.value.index : null,
);
const dragging = computed(() =>
    editor.drag.item.value?.kind === 'tab' ? editor.drag.item.value.id : null,
);
const grabbed = computed(() =>
    editor.grabbed.value?.kind === 'tab' ? editor.grabbed.value.id : null,
);

const stop = editor.drag.register({
    key: zone,
    axis: 'horizontal',
    accepts: (item) => item.kind === 'tab',
    drop: (item, index) => {
        const from = tabs.value.findIndex((t) => t.id === item.id);
        const to = from < 0 ? null : reorderTarget(from, index);
        if (to === null) return;
        editor.commit(moveTabTo(editor.draft.value, from, to));
        editor.announce(`${item.label}: tab ${to + 1} of ${tabs.value.length}.`);
    },
});
onBeforeUnmount(stop);

function open(t: ProfileTabConfig) {
    if (tabHasSections(t.kind)) editor.activeTab.value = t.id;
    editor.select({ kind: 'tab', id: t.id });
}

const canAdd = computed(
    () => editor.can.value.customTabs && tabs.value.length < editor.state.value.limits.max_tabs,
);
function addTab() {
    const { draft, id } = addCustomTab(editor.draft.value);
    editor.commit(draft);
    editor.activeTab.value = id;
    editor.select({ kind: 'tab', id });
    editor.announce('Tab added.');
}
</script>

<template>
    <nav class="border-border border-b" aria-label="Profile tabs">
        <div
            :data-drop-zone="zone"
            class="scrollbar-none -mb-px flex items-center gap-1 overflow-x-auto overflow-y-hidden"
        >
            <template v-for="(tab, i) in tabs" :key="tab.id">
                <span
                    v-if="over === i"
                    class="bg-lava h-6 w-0.5 shrink-0 rounded-full
                        shadow-[0_0_6px_color-mix(in_srgb,var(--color-lava)_60%,transparent)]"
                />
                <div
                    data-drop-item
                    class="flex shrink-0 items-center border-b-2 transition-colors"
                    :class="[
                        editor.activeTab.value === tab.id
                            ? 'border-lava text-lava'
                            : 'text-dim border-transparent hover:text-white',
                        dragging === tab.id ? 'opacity-40' : '',
                        grabbed === tab.id ? 'bg-lava/10' : '',
                        tab.visible ? '' : 'opacity-50',
                    ]"
                >
                    <button
                        v-if="editor.can.value.layout"
                        type="button"
                        class="text-dim flex h-7 w-5 cursor-grab touch-none items-center
                            justify-center hover:text-white active:cursor-grabbing"
                        :data-drag-handle="`tab:${tab.id}`"
                        aria-roledescription="sortable tab"
                        :aria-label="`Move the ${titleOf(tab)} tab`"
                        :aria-pressed="grabbed === tab.id"
                        @pointerdown="editor.drag.start($event, itemOf(tab))"
                        @keydown="editor.onHandleKey($event, itemOf(tab))"
                    >
                        <Icon name="heroicons:bars-2" size="12" />
                    </button>
                    <button
                        type="button"
                        class="flex items-center gap-1.5 py-2 pr-3 pl-1 text-xs font-medium"
                        :aria-current="editor.activeTab.value === tab.id ? 'page' : undefined"
                        @click="open(tab)"
                    >
                        <Icon :name="iconOf(tab)" size="14" />
                        {{ titleOf(tab) }}
                        <Icon
                            v-if="!tab.visible"
                            name="heroicons:eye-slash"
                            size="12"
                            title="Hidden"
                        />
                    </button>
                </div>
            </template>
            <span
                v-if="over === tabs.length"
                class="bg-lava h-6 w-0.5 shrink-0 rounded-full shadow-[0_0_6px_color-mix(in_srgb,var(--color-lava)_60%,transparent)]"
            />
            <button
                v-if="canAdd"
                type="button"
                class="text-dim hover:text-lava flex shrink-0 items-center gap-1 px-2 py-2
                    text-[11px] transition-colors"
                @click="addTab"
            >
                <Icon name="heroicons:plus" size="12" />
                Tab
            </button>
        </div>
    </nav>
</template>
