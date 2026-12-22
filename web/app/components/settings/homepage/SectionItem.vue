<script setup lang="ts">
import type { HomepageSection, HomepageTab, SectionType } from '~/types/homepage';
import { SECTION_TYPE_LABELS, SECTION_ICONS, SECTION_COLORS } from '~/types/homepage';

const props = defineProps<{
    section: HomepageSection;
    isFirst: boolean;
    isLast: boolean;
    otherTabs: HomepageTab[];
}>();

const emit = defineEmits<{
    edit: [section: HomepageSection];
    delete: [sectionId: string];
    toggle: [sectionId: string];
    move: [sectionId: string, direction: 'up' | 'down'];
    moveToTab: [sectionId: string, tabId: string];
}>();

const typeLabel = computed(
    () => SECTION_TYPE_LABELS[props.section.type as SectionType] || props.section.type,
);

const typeIcon = computed(
    () => SECTION_ICONS[props.section.type as SectionType] || 'heroicons:squares-2x2',
);

const typeColor = computed(
    () => SECTION_COLORS[props.section.type as SectionType] || 'text-dim bg-white/5',
);

const summary = computed(() => {
    const { enabled, title, limit, sort } = props.section;
    const order = sort
        ?.replaceAll('_', ' ')
        .replace(/ desc$/, ', descending')
        .replace(/ asc$/, ', ascending');
    return [
        !enabled && 'Hidden',
        typeLabel.value !== title && typeLabel.value,
        `${limit} items`,
        order,
    ]
        .filter(Boolean)
        .join(' · ');
});

const showDeleteConfirm = ref(false);

function confirmDelete() {
    emit('delete', props.section.id);
    showDeleteConfirm.value = false;
}
</script>

<template>
    <div
        class="flex flex-wrap items-center gap-x-3 gap-y-1 px-3 py-2.5 transition-colors sm:px-4"
        :class="{ 'hover:bg-white/[0.02]': section.enabled }"
    >
        <div
            class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg"
            :class="[typeColor, { 'opacity-40': !section.enabled }]"
        >
            <Icon :name="typeIcon" size="18" />
        </div>

        <button
            type="button"
            class="min-w-0 flex-1 basis-40 text-left"
            :class="{ 'opacity-50': !section.enabled }"
            title="Edit the section"
            @click="emit('edit', section)"
        >
            <span class="block truncate text-sm font-medium text-white">{{ section.title }}</span>
            <span class="text-dim block truncate text-[13px]">
                {{ summary }}
            </span>
        </button>

        <div class="flex items-center max-sm:ml-auto">
            <select
                v-if="otherTabs.length"
                class="settings-select mr-1 h-8 w-32 text-[13px]"
                aria-label="Move to another tab"
                :value="''"
                @change="emit('moveToTab', section.id, ($event.target as HTMLSelectElement).value)"
            >
                <option value="" disabled>Move to…</option>
                <option v-for="tab in otherTabs" :key="tab.id" :value="tab.id">
                    {{ tab.name }}
                </option>
            </select>
            <button
                type="button"
                class="text-dim flex h-8 w-8 shrink-0 items-center justify-center rounded-lg
                    transition-colors hover:bg-white/8 hover:text-white disabled:pointer-events-none
                    disabled:opacity-25"
                :disabled="isFirst"
                title="Move up"
                @click="emit('move', section.id, 'up')"
            >
                <Icon name="heroicons:chevron-up" size="16" />
            </button>
            <button
                type="button"
                class="text-dim flex h-8 w-8 shrink-0 items-center justify-center rounded-lg
                    transition-colors hover:bg-white/8 hover:text-white disabled:pointer-events-none
                    disabled:opacity-25"
                :disabled="isLast"
                title="Move down"
                @click="emit('move', section.id, 'down')"
            >
                <Icon name="heroicons:chevron-down" size="16" />
            </button>
            <button
                type="button"
                class="text-dim flex h-8 w-8 shrink-0 items-center justify-center rounded-lg
                    transition-colors hover:bg-white/8 hover:text-white disabled:pointer-events-none
                    disabled:opacity-25"
                title="Delete the section"
                @click="showDeleteConfirm = true"
            >
                <Icon name="heroicons:trash" size="16" />
            </button>
            <UiToggle
                class="ml-2"
                :model-value="section.enabled"
                :aria-label="`Show ${section.title}`"
                @update:model-value="emit('toggle', section.id)"
            />
        </div>

        <UiConfirmModal
            :visible="showDeleteConfirm"
            title="Delete this section?"
            confirm-label="Delete"
            icon="heroicons:trash"
            @close="showDeleteConfirm = false"
            @confirm="confirmDelete"
        >
            <p>“{{ section.title }}” is removed from the tab when you save.</p>
        </UiConfirmModal>
    </div>
</template>
