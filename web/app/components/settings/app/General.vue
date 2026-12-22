<script setup lang="ts">
import type { DateFormat, MarkerView, PaginationPosition } from '~/types/settings';

const settingsStore = useSettingsStore();

const perPage = useDraftSetting('videos_per_page', 20);
// Only valid sizes reach the draft; the field shows the bounds meanwhile
const videosPerPage = computed<number>({
    get: () => perPage.value,
    set: (v) => {
        if (Number.isInteger(v) && v >= 1 && v <= settingsStore.maxItemsPerPage) perPage.value = v;
    },
});
const pageSizeSelector = useDraftSetting('show_page_size_selector', false);
const paginationPosition = useDraftSetting('pagination_position', 'bottom');
const paginationPositions: { value: PaginationPosition; label: string }[] = [
    { value: 'top', label: 'Top' },
    { value: 'bottom', label: 'Bottom' },
    { value: 'both', label: 'Both' },
];

const markerView = useDraftSetting('default_marker_view', 'grouped');
const markerViews: { value: MarkerView; label: string }[] = [
    { value: 'grouped', label: 'By label' },
    { value: 'all', label: 'All markers' },
];
const markerCycling = useDraftSetting('marker_thumbnail_cycling', true);
const markerFilters = useDraftSetting('advanced_marker_filters', false);

const dateFormat = useDraftSetting('date_format', DEFAULT_DATE_FORMAT);
// Each format shown on today's date, so that the choice is concrete
const dateFormats = computed<{ value: DateFormat; label: string }[]>(() => {
    const today = new Date();
    return DATE_FORMATS.map((value) => ({
        value,
        label: `${value === 'auto' ? 'Browser' : value} (${formatDateWith(today, value)})`,
    }));
});
const whatsNew = useDraftSetting('whats_new_auto_open', true);

// The keyboard layout belongs to this browser, not to the account
const { layout, setLayout } = useKeyboardLayout();
const keyboard = ref(layout.value);
watch(layout, (v) => (keyboard.value = v));
useSettingsForm({
    dirty: () => keyboard.value !== layout.value,
    save: async () => setLayout(keyboard.value),
    discard: () => (keyboard.value = layout.value),
});
const keyboards = [
    { value: 'qwerty', label: 'QWERTY' },
    { value: 'azerty', label: 'AZERTY' },
] as const;
</script>

<template>
    <div class="space-y-9">
        <SettingsSection title="Pages">
            <SettingsNumber
                v-model="videosPerPage"
                label="Videos per page"
                :min="1"
                :max="settingsStore.maxItemsPerPage"
            />
            <SettingsSwitch
                v-model="pageSizeSelector"
                label="Page size menu"
                hint="Change the number of videos from the list itself."
            />
            <SettingsChoice
                v-model="paginationPosition"
                label="Page buttons"
                hint="Where they are shown on a list."
                :options="paginationPositions"
            />
        </SettingsSection>

        <SettingsSection title="Markers">
            <SettingsChoice
                v-model="markerView"
                label="Markers page opens on"
                :options="markerViews"
            />
            <SettingsSwitch
                v-model="markerCycling"
                label="Cycle the thumbnails"
                hint="The cards of the labels show their markers one after the other."
            />
            <SettingsSwitch
                v-model="markerFilters"
                label="Advanced marker filters"
                hint="Filter by label, tag, actor, studio and markers that have an end."
            />
        </SettingsSection>

        <SettingsSection title="Everywhere">
            <SettingsSelect v-model="dateFormat" label="Date format" :options="dateFormats" />
            <SettingsChoice
                v-model="keyboard"
                label="Keyboard"
                hint="Places the shortcuts on the right keys. For this browser only."
                :options="keyboards"
            />
            <SettingsSwitch
                v-model="whatsNew"
                label="Show what's new after an update"
                hint="Off, only a dot shows on the What's new entry."
            />
        </SettingsSection>
    </div>
</template>
