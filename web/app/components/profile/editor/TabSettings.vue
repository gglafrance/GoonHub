<script setup lang="ts">
import type { ProfileTabConfig } from '~/types/profile';

// Settings of the selected tab: shown or hidden (the profile tab is always shown), the title and
// icon of a custom tab, its place, and deleting a custom tab (its blocks go with it; the custom
// lists stay).
const props = defineProps<{ tab: ProfileTabConfig }>();
const editor = useProfileEditorContext();

const ICONS = [
    'heroicons:squares-2x2',
    'heroicons:fire',
    'heroicons:sparkles',
    'heroicons:star',
    'heroicons:heart',
    'heroicons:film',
    'heroicons:trophy',
    'heroicons:bolt',
    'heroicons:eye',
    'heroicons:tag',
    'heroicons:user-group',
    'heroicons:bookmark',
    'heroicons:musical-note',
    'heroicons:camera',
    'heroicons:moon',
    'fluent-emoji-high-contrast:sweat-droplets',
];
const LIST_TEXT: Record<string, string> = {
    likes: 'Lists every video you liked. Who sees it: the Liked videos privacy setting.',
    ratings: 'Your ratings chart and the videos you rated. Who sees it: the Ratings setting.',
    jizz: 'The videos you came to. Who sees it: the Jizz privacy setting.',
    profile: 'The main tab of your profile, always shown.',
};

const canLayout = computed(() => editor.can.value.layout);
const tabs = computed(() => editor.draft.value.tabs);
const index = computed(() => tabs.value.findIndex((t) => t.id === props.tab.id));

function patch(change: Partial<ProfileTabConfig>, group?: string) {
    editor.commit(
        withTab(editor.draft.value, props.tab.id, (t) => ({ ...t, ...change })),
        group,
    );
}

function move(delta: -1 | 1) {
    const to = index.value + delta;
    if (to < 0 || to >= tabs.value.length) return;
    editor.commit(moveTabTo(editor.draft.value, index.value, to));
}

function remove() {
    editor.commit(removeTab(editor.draft.value, props.tab.id));
    if (editor.activeTab.value === props.tab.id) editor.activeTab.value = 'profile';
    editor.select(null);
    editor.announce('Tab deleted. Undo with Ctrl+Z.');
}

const button =
    'border-border hover:border-lava/40 flex items-center gap-1 rounded-md border px-2 py-1 text-[11px] text-white disabled:opacity-30';
</script>

<template>
    <div class="space-y-4">
        <p v-if="LIST_TEXT[tab.kind]" class="text-dim text-[11px]">{{ LIST_TEXT[tab.kind] }}</p>
        <template v-if="tab.kind === 'custom' && canLayout">
            <label class="text-dim block space-y-1 text-[11px]">
                <span>Title</span>
                <input
                    :value="tab.title"
                    maxlength="40"
                    class="border-border focus:border-lava/50 w-full rounded-md border
                        bg-white/[0.03] px-2.5 py-1.5 text-xs text-white outline-none"
                    @input="
                        patch(
                            { title: ($event.target as HTMLInputElement).value, slug: '' },
                            `tab-title:${tab.id}`,
                        )
                    "
                />
            </label>
            <p class="text-dim text-[10px]">
                Address: /u/{{ editor.state.value.user.username }}/t/{{
                    profileSlug(tab.title ?? '') || tab.id
                }}
            </p>
            <div class="space-y-1">
                <div class="text-dim text-[11px]">Icon</div>
                <div class="grid grid-cols-8 gap-1" role="radiogroup" aria-label="Icon">
                    <button
                        v-for="icon in ICONS"
                        :key="icon"
                        type="button"
                        role="radio"
                        :aria-checked="(tab.icon || ICONS[0]) === icon"
                        :aria-label="icon.split(':')[1]"
                        class="flex aspect-square items-center justify-center rounded-md border
                            transition-colors"
                        :class="
                            (tab.icon || ICONS[0]) === icon
                                ? 'border-lava/50 bg-lava/10 text-lava'
                                : 'border-border text-dim hover:text-white'
                        "
                        @click="patch({ icon })"
                    >
                        <Icon :name="icon" size="14" />
                    </button>
                </div>
            </div>
        </template>
        <label
            v-if="tab.kind !== 'profile' && canLayout"
            class="flex items-center justify-between gap-3 text-xs text-white"
        >
            Shown on the profile
            <UiToggle :model-value="tab.visible" @update:model-value="patch({ visible: $event })" />
        </label>
        <div v-if="canLayout" class="flex flex-wrap gap-2">
            <button type="button" :class="button" :disabled="index <= 0" @click="move(-1)">
                <Icon name="heroicons:arrow-left" size="12" />
                Left
            </button>
            <button
                type="button"
                :class="button"
                :disabled="index >= tabs.length - 1"
                @click="move(1)"
            >
                <Icon name="heroicons:arrow-right" size="12" />
                Right
            </button>
            <button
                v-if="tab.kind === 'custom'"
                type="button"
                :class="[button, 'hover:text-lava']"
                @click="remove"
            >
                <Icon name="heroicons:trash" size="12" />
                Delete the tab
            </button>
        </div>
        <p v-if="!canLayout" class="text-dim text-[11px]">
            Arranging your profile needs a permission you do not have.
        </p>
    </div>
</template>
