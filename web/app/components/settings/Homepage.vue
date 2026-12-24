<script setup lang="ts">
import type { HomepageOpenOn, HomepageSection, HomepageTab } from '~/types/homepage';

const settingsStore = useSettingsStore();

const showModal = ref(false);
const editingSection = ref<HomepageSection | null>(null);

const config = computed(() => settingsStore.draft?.homepage_config ?? null);

// Tab whose sections are edited
const selectedTabId = ref('');
const currentTab = computed<HomepageTab | null>(() => {
    const tabs = config.value?.tabs ?? [];
    return tabs.find((t) => t.id === selectedTabId.value) ?? tabs[0] ?? null;
});
const sections = computed<HomepageSection[]>(() => currentTab.value?.sections ?? []);

watch(
    () => config.value?.tabs,
    (tabs) => {
        if (tabs?.length && !tabs.some((t) => t.id === selectedTabId.value)) {
            selectedTabId.value = config.value?.default_tab_id || tabs[0]!.id;
        }
    },
    { immediate: true },
);

function setSections(next: HomepageSection[]) {
    if (!currentTab.value) return;
    next.forEach((s, i) => (s.order = i));
    currentTab.value.sections = next;
}

function handleAddSection() {
    editingSection.value = null;
    showModal.value = true;
}

function handleEditSection(section: HomepageSection) {
    editingSection.value = { ...section };
    showModal.value = true;
}

function handleDeleteSection(sectionId: string) {
    setSections(sections.value.filter((s) => s.id !== sectionId));
}

function handleToggleSection(sectionId: string) {
    const section = sections.value.find((s) => s.id === sectionId);
    if (section) {
        section.enabled = !section.enabled;
    }
}

function handleMoveSection(sectionId: string, direction: 'up' | 'down') {
    const index = sections.value.findIndex((s) => s.id === sectionId);
    if (index === -1) return;

    const newIndex = direction === 'up' ? index - 1 : index + 1;
    if (newIndex < 0 || newIndex >= sections.value.length) return;

    const next = [...sections.value];
    const temp = next[index]!;
    next[index] = next[newIndex]!;
    next[newIndex] = temp;
    setSections(next);
}

// Moves a section to the end of another tab
function handleMoveToTab(sectionId: string, tabId: string) {
    const target = config.value?.tabs.find((t) => t.id === tabId);
    const section = sections.value.find((s) => s.id === sectionId);
    if (!target || !section || target.id === currentTab.value?.id) return;
    setSections(sections.value.filter((s) => s.id !== sectionId));
    section.order = target.sections.length;
    target.sections.push(section);
}

function handleSectionSaved(section: HomepageSection) {
    const existingIndex = sections.value.findIndex((s) => s.id === section.id);
    if (existingIndex >= 0) {
        const next = [...sections.value];
        next[existingIndex] = section;
        setSections(next);
    } else {
        setSections([...sections.value, section]);
    }
    showModal.value = false;
}

const otherTabs = computed(() =>
    (config.value?.tabs ?? []).filter((t) => t.id !== currentTab.value?.id),
);
const enabledCount = computed(() => sections.value.filter((s) => s.enabled).length);
const openOn = computed({
    get: () => config.value?.open_on ?? 'last',
    set: (v: HomepageOpenOn) => {
        if (config.value) config.value.open_on = v;
    },
});
const openOnOptions: { value: HomepageOpenOn; label: string }[] = [
    { value: 'last', label: 'Last visited' },
    { value: 'default', label: 'Default tab' },
];
</script>

<template>
    <div>
        <SettingsLoading v-if="!config" />
        <div v-else class="space-y-9">
            <SettingsHomepageTabsEditor v-model:selected="selectedTabId" :config="config" />

            <SettingsSection
                :title="currentTab ? `Sections of ${currentTab.name}` : 'Sections'"
                :description="
                    sections.length
                        ? `${enabledCount} of ${sections.length} shown, from top to bottom.`
                        : undefined
                "
            >
                <template v-if="sections.length" #actions>
                    <button type="button" class="settings-button" @click="handleAddSection">
                        <Icon name="heroicons:plus" size="15" />
                        Add a section
                    </button>
                </template>
                <div v-if="!sections.length" class="px-5 py-10 text-center">
                    <p class="text-sm font-medium text-white">This tab is empty</p>
                    <p class="text-dim mt-1 mb-4 text-[13px]">
                        A section is a row of videos, actors or a widget.
                    </p>
                    <button type="button" class="settings-button" @click="handleAddSection">
                        <Icon name="heroicons:plus" size="15" />
                        Add a section
                    </button>
                </div>
                <TransitionGroup v-else name="list" tag="div" class="divide-border divide-y">
                    <SettingsHomepageSectionItem
                        v-for="(section, index) in sections"
                        :key="section.id"
                        :section="section"
                        :is-first="index === 0"
                        :is-last="index === sections.length - 1"
                        :other-tabs="otherTabs"
                        @edit="handleEditSection"
                        @delete="handleDeleteSection"
                        @toggle="handleToggleSection"
                        @move="handleMoveSection"
                        @move-to-tab="handleMoveToTab"
                    />
                </TransitionGroup>
            </SettingsSection>

            <SettingsSection title="Behavior">
                <SettingsChoice
                    v-model="openOn"
                    label="Open on"
                    hint="The tab shown when you open the homepage."
                    :options="openOnOptions"
                />
                <SettingsSwitch
                    v-model="config.show_upload"
                    label="Upload area"
                    hint="Drop videos on the homepage to add them."
                />
            </SettingsSection>
        </div>

        <!-- Section Modal -->
        <SettingsHomepageSectionModal
            v-if="showModal"
            :section="editingSection"
            @close="showModal = false"
            @save="handleSectionSaved"
        />
    </div>
</template>

<style scoped>
.list-move,
.list-enter-active,
.list-leave-active {
    transition: all 0.3s ease;
}

.list-enter-from,
.list-leave-to {
    opacity: 0;
    transform: translateX(-20px);
}

.list-leave-active {
    position: absolute;
}
</style>
