<script setup lang="ts">
import type { HomepageConfig } from '~/types/homepage';

// Manages the homepage tabs: add (blank or template), rename, icon, reorder, delete, default.
const props = defineProps<{
    config: HomepageConfig;
}>();

const selected = defineModel<string>('selected', { required: true });

const showTemplates = ref(false);
const iconPickerFor = ref<string | null>(null);
const confirmDeleteId = ref<string | null>(null);

const tabs = computed(() => props.config.tabs);

const MAX_TABS = 12;

const addTab = (templateId: string) => {
    const template = HOMEPAGE_TAB_TEMPLATES.find((t) => t.id === templateId);
    if (!template || tabs.value.length >= MAX_TABS) return;
    const tab = createTabFromTemplate(template);

    props.config.tabs.push(tab);
    selected.value = tab.id;
    showTemplates.value = false;
};

const move = (index: number, offset: number) => {
    const target = index + offset;
    if (target < 0 || target >= tabs.value.length) return;
    const next = [...tabs.value];
    [next[index], next[target]] = [next[target]!, next[index]!];

    props.config.tabs = next;
};

const remove = (id: string) => {
    if (tabs.value.length <= 1) return;

    props.config.tabs = tabs.value.filter((t) => t.id !== id);
    if (props.config.default_tab_id === id) {
        props.config.default_tab_id = props.config.tabs[0]!.id;
    }
    if (selected.value === id) selected.value = props.config.tabs[0]!.id;
    confirmDeleteId.value = null;
};

const requestRemove = (id: string) => {
    const tab = tabs.value.find((t) => t.id === id);
    if (tab && tab.sections.length > 0 && confirmDeleteId.value !== id) {
        confirmDeleteId.value = id;
        return;
    }
    remove(id);
};

const setDefault = (id: string) => {
    props.config.default_tab_id = id;
};

const setIcon = (id: string, icon: string) => {
    const tab = tabs.value.find((t) => t.id === id);
    if (tab) tab.icon = icon;
    iconPickerFor.value = null;
};
</script>

<template>
    <SettingsSection title="Tabs" description="Pick one to edit its sections." plain>
        <template #actions>
            <div class="relative">
                <button
                    type="button"
                    class="settings-button"
                    :disabled="tabs.length >= MAX_TABS"
                    :aria-expanded="showTemplates"
                    @click="showTemplates = !showTemplates"
                >
                    <Icon name="heroicons:plus" size="15" />
                    Add a tab
                </button>
                <template v-if="showTemplates">
                    <div class="fixed inset-0 z-20" @click="showTemplates = false" />
                    <div
                        class="border-border-hover bg-elevated absolute top-full z-30 mt-1
                            max-h-[60vh] w-80 max-w-[calc(100vw-2rem)] overflow-y-auto rounded-xl
                            border p-1.5 shadow-2xl max-sm:left-0 sm:right-0"
                    >
                        <button
                            v-for="template in HOMEPAGE_TAB_TEMPLATES"
                            :key="template.id"
                            type="button"
                            class="flex w-full items-start gap-3 rounded-lg px-3 py-2 text-left
                                transition-colors hover:bg-white/5"
                            @click="addTab(template.id)"
                        >
                            <Icon
                                :name="template.icon"
                                size="17"
                                class="text-lava mt-0.5 shrink-0"
                            />
                            <span>
                                <span class="block text-sm text-white">{{ template.name }}</span>
                                <span class="text-dim block text-[13px] leading-snug">
                                    {{ template.description }}
                                </span>
                            </span>
                        </button>
                    </div>
                </template>
            </div>
        </template>

        <div class="settings-panel divide-border divide-y overflow-visible">
            <div
                v-for="(tab, index) in tabs"
                :key="tab.id"
                class="flex cursor-pointer flex-wrap items-center gap-x-2 gap-y-1 px-3 py-2
                    transition-colors first:rounded-t-xl last:rounded-b-xl"
                :class="tab.id === selected ? 'bg-white/6' : 'hover:bg-white/[0.02]'"
                @click="selected = tab.id"
            >
                <div class="relative">
                    <button
                        type="button"
                        class="flex h-8 w-8 items-center justify-center rounded-lg transition-colors
                            hover:bg-white/8"
                        :class="tab.id === selected ? 'text-lava' : 'text-dim'"
                        title="Change the icon"
                        @click.stop="iconPickerFor = iconPickerFor === tab.id ? null : tab.id"
                    >
                        <Icon :name="tab.icon || 'heroicons:squares-2x2'" size="17" />
                    </button>
                    <template v-if="iconPickerFor === tab.id">
                        <div class="fixed inset-0 z-20" @click.stop="iconPickerFor = null" />
                        <div
                            class="border-border-hover bg-elevated absolute top-full left-0 z-30
                                mt-1 grid w-60 grid-cols-6 gap-1 rounded-xl border p-2 shadow-2xl"
                        >
                            <button
                                v-for="icon in HOMEPAGE_TAB_ICONS"
                                :key="icon"
                                type="button"
                                class="text-dim flex h-8 w-8 items-center justify-center rounded-lg
                                    hover:bg-white/10 hover:text-white"
                                @click.stop="setIcon(tab.id, icon)"
                            >
                                <Icon :name="icon" size="16" />
                            </button>
                        </div>
                    </template>
                </div>
                <input
                    v-model="tab.name"
                    maxlength="40"
                    aria-label="Name of the tab"
                    class="h-8 min-w-0 flex-1 basis-32 rounded-md border border-transparent
                        bg-transparent px-2 text-sm font-medium text-white transition-colors
                        hover:border-white/15 focus:border-white/30 focus:outline-none"
                    @click.stop="selected = tab.id"
                />
                <span class="text-dim text-[13px] max-sm:hidden">
                    {{ plural(tab.sections.length, 'section') }}
                </span>
                <div class="flex items-center max-sm:ml-auto">
                    <button
                        type="button"
                        class="flex h-8 w-8 items-center justify-center rounded-lg transition-colors
                            hover:bg-white/8"
                        :class="
                            config.default_tab_id === tab.id
                                ? 'text-amber-400'
                                : 'text-dim hover:text-amber-400'
                        "
                        :title="
                            config.default_tab_id === tab.id ? 'Default tab' : 'Make it the default'
                        "
                        @click.stop="setDefault(tab.id)"
                    >
                        <Icon
                            :name="
                                config.default_tab_id === tab.id
                                    ? 'heroicons:star-solid'
                                    : 'heroicons:star'
                            "
                            size="16"
                        />
                    </button>
                    <button
                        type="button"
                        class="text-dim flex h-8 w-8 shrink-0 items-center justify-center rounded-lg
                            transition-colors hover:bg-white/8 hover:text-white
                            disabled:pointer-events-none disabled:opacity-25"
                        :disabled="index === 0"
                        title="Move up"
                        @click.stop="move(index, -1)"
                    >
                        <Icon name="heroicons:chevron-up" size="16" />
                    </button>
                    <button
                        type="button"
                        class="text-dim flex h-8 w-8 shrink-0 items-center justify-center rounded-lg
                            transition-colors hover:bg-white/8 hover:text-white
                            disabled:pointer-events-none disabled:opacity-25"
                        :disabled="index === tabs.length - 1"
                        title="Move down"
                        @click.stop="move(index, 1)"
                    >
                        <Icon name="heroicons:chevron-down" size="16" />
                    </button>
                    <button
                        v-if="confirmDeleteId === tab.id"
                        type="button"
                        class="settings-button-danger h-8 px-2.5"
                        @click.stop="requestRemove(tab.id)"
                        @blur="confirmDeleteId = null"
                    >
                        Delete with its sections
                    </button>
                    <button
                        v-else
                        type="button"
                        class="text-dim flex h-8 w-8 shrink-0 items-center justify-center rounded-lg
                            transition-colors hover:bg-white/8 hover:text-white
                            disabled:pointer-events-none disabled:opacity-25"
                        :disabled="tabs.length <= 1"
                        title="Delete the tab"
                        @click.stop="requestRemove(tab.id)"
                    >
                        <Icon name="heroicons:trash" size="16" />
                    </button>
                </div>
            </div>
        </div>
    </SettingsSection>
</template>
