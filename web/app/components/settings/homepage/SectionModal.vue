<script setup lang="ts">
import type { Component } from 'vue';
import type { HomepageSection, SectionCategory, SectionType } from '~/types/homepage';
import {
    SECTION_TYPE_LABELS,
    SORT_OPTIONS,
    SECTION_SORT_OPTIONS,
    SECTION_ICONS,
    SECTION_COLORS_WITH_BORDER,
    SECTION_DESCRIPTIONS,
    SECTION_TYPE_META,
    SECTION_CATEGORY_LABELS,
    sectionTypeComponentName,
} from '~/types/homepage';

const props = defineProps<{
    section: HomepageSection | null;
}>();

const emit = defineEmits<{
    close: [];
    save: [section: HomepageSection];
}>();

const isEditing = computed(() => !!props.section);

// Form state
const id = ref('');
const type = ref<SectionType>('latest');
const title = ref(SECTION_TYPE_LABELS.latest);
const enabled = ref(true);
const limit = ref(12);
const sort = ref('created_at_desc');
const config = ref<Record<string, unknown>>({});

// Initialize form and setup escape key handler
onMounted(() => {
    // Initialize form from section if editing
    if (props.section) {
        id.value = props.section.id;
        type.value = props.section.type as SectionType;
        title.value = props.section.title;
        enabled.value = props.section.enabled;
        limit.value = props.section.limit;
        sort.value = props.section.sort || 'created_at_desc';
        config.value = { ...props.section.config };
    } else {
        // Generate a new ID for new sections
        id.value = `section-${Date.now()}`;
    }

    // Handle escape key
    const handleEscape = (e: KeyboardEvent) => {
        if (e.key === 'Escape') handleClose();
    };
    window.addEventListener('keydown', handleEscape);
    onUnmounted(() => window.removeEventListener('keydown', handleEscape));
});

const allowedType = useHomepageSectionAccess();

// Section type options with icons and descriptions
const typeOptions = computed(() => {
    return Object.entries(SECTION_TYPE_LABELS)
        .filter(([value]) => allowedType(value as SectionType))
        .map(([value, label]) => ({
            value: value as SectionType,
            label,
            icon: SECTION_ICONS[value as SectionType] || 'heroicons:squares-2x2',
            color:
                SECTION_COLORS_WITH_BORDER[value as SectionType] ||
                'text-dim bg-white/5 border-white/10',
            description: SECTION_DESCRIPTIONS[value as SectionType] || '',
            category: SECTION_TYPE_META[value as SectionType]?.category ?? 'scenes',
        }));
});

// Type options grouped by category
const typeGroups = computed(() =>
    (Object.keys(SECTION_CATEGORY_LABELS) as SectionCategory[])
        .map((category) => ({
            category,
            label: SECTION_CATEGORY_LABELS[category],
            options: typeOptions.value.filter((o) => o.category === category),
        }))
        .filter((g) => g.options.length > 0),
);

const meta = computed(() => SECTION_TYPE_META[type.value]);

// Widget config forms: components/settings/homepage/widget-config/<PascalType>.vue (v-model)
const widgetConfigModules = import.meta.glob('./widget-config/*.vue');
const widgetConfigComponent = computed<Component | null>(() => {
    const loader =
        widgetConfigModules[`./widget-config/${sectionTypeComponentName(type.value)}.vue`];
    return loader ? defineAsyncComponent(loader as () => Promise<Component>) : null;
});

const hideHeader = computed({
    get: () => config.value.hide_header === true,
    set: (v: boolean) => (config.value = { ...config.value, hide_header: v }),
});

const requiresConfig = computed(() => {
    return (
        ['actor', 'studio', 'tag', 'saved_search'].includes(type.value) ||
        !!widgetConfigComponent.value
    );
});

// Check if required config fields are present
const isConfigValid = computed(() => {
    switch (type.value) {
        case 'actor':
            return !!config.value.actor_uuid;
        case 'studio':
            return !!config.value.studio_uuid;
        case 'tag':
            return !!config.value.tag_id;
        case 'saved_search':
            return !!config.value.saved_search_uuid;
        default:
            return true;
    }
});

// Get available sort options for current section type
const availableSortOptions = computed(() => {
    const options = SECTION_SORT_OPTIONS[type.value];
    return options.length > 0 ? options : SORT_OPTIONS;
});

// Whether sorting is available for current section type
const canSort = computed(() => {
    return SECTION_SORT_OPTIONS[type.value].length !== 0;
});

// Current type option for display
const currentTypeOption = computed(() => {
    return typeOptions.value.find((o) => o.value === type.value);
});

// When type changes, update title, reset config, and adjust sort options
watch(type, (newType) => {
    // Update title, config and item count for new sections
    if (!props.section) {
        title.value = SECTION_TYPE_LABELS[newType] || newType;
        config.value = {};
        limit.value = SECTION_TYPE_META[newType]?.defaultLimit ?? 12;
    }

    // Reset sort to appropriate default for the new type
    const options = SECTION_SORT_OPTIONS[newType];
    if (options.length === 0) {
        sort.value = '';
    } else if (!props.section) {
        // New sections: use first option as default
        sort.value = options[0]?.value ?? 'created_at_desc';
    } else if (!options.find((o) => o.value === sort.value)) {
        // Editing: only reset if current sort is not available
        sort.value = options[0]?.value ?? 'created_at_desc';
    }
});

function handleSave() {
    const section: HomepageSection = {
        id: id.value,
        type: type.value,
        title: title.value,
        enabled: enabled.value,
        limit: limit.value,
        order: props.section?.order ?? 0,
        sort: sort.value,
        config: config.value,
    };
    emit('save', section);
}

function handleClose() {
    emit('close');
}
</script>

<template>
    <Teleport to="body">
        <div
            class="settings-page fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-3
                sm:p-4"
            @click.self="handleClose"
        >
            <div
                role="dialog"
                aria-modal="true"
                class="border-border bg-panel flex max-h-[90dvh] w-full max-w-2xl flex-col
                    rounded-xl border shadow-2xl"
            >
                <header class="border-border flex items-center gap-3 border-b px-5 py-4">
                    <div
                        v-if="currentTypeOption"
                        class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg border"
                        :class="currentTypeOption.color"
                    >
                        <Icon :name="currentTypeOption.icon" size="18" />
                    </div>
                    <div class="min-w-0 flex-1">
                        <h2 class="text-base font-semibold text-white">
                            {{ isEditing ? 'Edit the section' : 'Add a section' }}
                        </h2>
                        <p v-if="currentTypeOption" class="text-dim truncate text-[13px]">
                            {{ currentTypeOption.label }}
                        </p>
                    </div>
                    <button
                        type="button"
                        aria-label="Close"
                        class="text-dim -mr-1 flex h-9 w-9 items-center justify-center rounded-lg
                            transition-colors hover:bg-white/10 hover:text-white"
                        @click="handleClose"
                    >
                        <Icon name="heroicons:x-mark" size="20" />
                    </button>
                </header>

                <div class="min-h-0 flex-1 space-y-7 overflow-y-auto p-5">
                    <!-- Type (new sections only) -->
                    <div
                        v-if="!isEditing"
                        class="border-border max-h-[40dvh] space-y-5 overflow-y-auto rounded-lg
                            border p-3"
                    >
                        <div v-for="group in typeGroups" :key="group.category">
                            <h3 class="mb-2 text-[13px] font-medium text-white">
                                {{ group.label }}
                            </h3>
                            <div class="grid gap-2 sm:grid-cols-2">
                                <button
                                    v-for="option in group.options"
                                    :key="option.value"
                                    type="button"
                                    class="flex items-start gap-3 rounded-lg border p-3 text-left
                                        transition-colors"
                                    :class="
                                        type === option.value
                                            ? 'border-lava/60 bg-lava/8'
                                            : `border-border hover:border-border-hover
                                                hover:bg-white/[0.02]`
                                    "
                                    :aria-pressed="type === option.value"
                                    @click="type = option.value"
                                >
                                    <span
                                        class="mt-0.5 flex h-8 w-8 shrink-0 items-center
                                            justify-center rounded-md border"
                                        :class="option.color"
                                    >
                                        <Icon :name="option.icon" size="16" />
                                    </span>
                                    <span class="min-w-0">
                                        <span class="block text-sm font-medium text-white">
                                            {{ option.label }}
                                        </span>
                                        <span
                                            class="text-dim mt-0.5 line-clamp-2 text-[13px]
                                                leading-snug"
                                        >
                                            {{ option.description }}
                                        </span>
                                    </span>
                                </button>
                            </div>
                        </div>
                    </div>

                    <div class="space-y-4">
                        <label class="block">
                            <span class="mb-1.5 block text-[13px] font-medium text-white">
                                Title
                            </span>
                            <input
                                v-model="title"
                                type="text"
                                maxlength="100"
                                class="settings-input w-full"
                            />
                        </label>
                        <div class="flex gap-4">
                            <label v-if="meta?.usesLimit !== false" class="block w-28">
                                <span class="mb-1.5 block text-[13px] font-medium text-white">
                                    Items
                                </span>
                                <input
                                    v-model.number="limit"
                                    type="number"
                                    min="1"
                                    max="50"
                                    class="settings-input w-full"
                                />
                            </label>
                            <label v-if="canSort" class="block min-w-0 flex-1">
                                <span class="mb-1.5 block text-[13px] font-medium text-white">
                                    Order
                                </span>
                                <select v-model="sort" class="settings-select w-full">
                                    <option
                                        v-for="o in availableSortOptions"
                                        :key="o.value"
                                        :value="o.value"
                                    >
                                        {{ o.label }}
                                    </option>
                                </select>
                            </label>
                        </div>
                    </div>

                    <!-- Options of this type of section -->
                    <div v-if="requiresConfig" class="space-y-4">
                        <SettingsHomepageActorConfig v-if="type === 'actor'" v-model="config" />
                        <SettingsHomepageStudioConfig v-if="type === 'studio'" v-model="config" />
                        <SettingsHomepageTagConfig v-if="type === 'tag'" v-model="config" />
                        <SettingsHomepageSavedSearchConfig
                            v-if="type === 'saved_search'"
                            v-model="config"
                        />
                        <component
                            :is="widgetConfigComponent"
                            v-if="widgetConfigComponent"
                            v-model="config"
                        />
                        <p v-if="!isConfigValid" class="text-dim text-[13px]">
                            Pick a {{ type.replace('_', ' ') }} to continue.
                        </p>
                    </div>

                    <div class="settings-panel divide-border divide-y">
                        <SettingsSwitch
                            v-if="meta?.widget"
                            v-model="hideHeader"
                            label="Hide the title bar"
                            hint="The widget shows without its title and refresh button."
                        />
                        <SettingsSwitch v-model="enabled" label="Show on the homepage" />
                    </div>
                </div>

                <footer class="border-border flex justify-end gap-2 border-t px-5 py-4">
                    <button type="button" class="settings-button" @click="handleClose">
                        Cancel
                    </button>
                    <button
                        type="button"
                        :disabled="!title.trim() || !isConfigValid"
                        class="settings-button-primary"
                        @click="handleSave"
                    >
                        {{ isEditing ? 'Done' : 'Add the section' }}
                    </button>
                </footer>
            </div>
        </div>
    </Teleport>
</template>
