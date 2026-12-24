<script setup lang="ts">
import type { AppearanceChoice } from '~/stores/appearance';

// Theme and accent color (docs/THEMES.md): of the account, or the default of the server with
// `instance`. The whole app previews the choice while picking; leaving the page without saving
// goes back to the saved appearance.
const settingsStore = useSettingsStore();
const appearance = useAppearanceStore();
const props = defineProps<{ instance?: boolean }>();
const perms = useMyPermissions();

const canCustomize = computed(() => !props.instance && perms.has('appearance:customize'));
const canCustomAccent = computed(() => perms.has('appearance:custom_accent'));
const canManageDefault = computed(() => props.instance && perms.has('appearance:manage_default'));

const theme = computed({
    get: () => settingsStore.draft?.theme ?? '',
    set: (v: string) => {
        if (settingsStore.draft) settingsStore.draft.theme = v;
    },
});
const accent = computed({
    get: () => settingsStore.draft?.accent_color ?? '',
    set: (v: string) => {
        if (settingsStore.draft) settingsStore.draft.accent_color = v;
    },
});

const defaults = computed(() => appearance.defaults);
const effectiveTheme = computed(() => theme.value || defaults.value.theme);
const effectiveAccent = computed(() => accent.value || defaults.value.accent);
const background = computed(() => themeById(effectiveTheme.value).tokens.void);
const isDefault = computed(() => theme.value === '' && accent.value === '');

// Live preview of the draft (only when it differs from the saved choice), or of the instance
// default being edited
const draftPreview = computed<AppearanceChoice | null>(() => {
    const saved = settingsStore.settings;
    if (!canCustomize.value || !settingsStore.draft || !saved) return null;
    if (theme.value === (saved.theme ?? '') && accent.value === (saved.accent_color ?? '')) {
        return null;
    }
    return { theme: effectiveTheme.value, accent: effectiveAccent.value };
});
const defaultPreview = ref<AppearanceChoice | null>(null);

watch(
    [defaultPreview, draftPreview],
    ([fromDefault, fromDraft]) => appearance.setPreview(fromDefault ?? fromDraft),
    { immediate: true },
);
onBeforeUnmount(() => appearance.setPreview(null));

function resetToDefault() {
    theme.value = '';
    accent.value = '';
}
</script>

<template>
    <SettingsAppearanceInstanceDefault v-if="canManageDefault" @preview="defaultPreview = $event" />
    <div v-else-if="canCustomize" class="space-y-9">
        <SettingsSection
            title="Theme"
            :description="
                theme
                    ? 'The app previews your choice right away.'
                    : `You follow the default of the server: ${themeById(effectiveTheme).name}.`
            "
            plain
        >
            <template v-if="!isDefault" #actions>
                <button type="button" class="settings-button" @click="resetToDefault">
                    <Icon name="heroicons:arrow-uturn-left" size="15" />
                    Use the server default
                </button>
            </template>
            <SettingsAppearanceThemePicker
                v-model="theme"
                data-setting="theme"
                :default-theme="defaults.theme"
                :accent="effectiveAccent"
            />
        </SettingsSection>

        <SettingsSection
            title="Accent color"
            description="Buttons, active tabs, progress bars and glows."
        >
            <SettingsAppearanceAccentPicker
                v-model="accent"
                data-setting="accent-color"
                class="p-4 sm:p-5"
                :default-accent="defaults.accent"
                :background="background"
                :allow-custom="canCustomAccent"
            />
        </SettingsSection>

        <SettingsSection title="Preview" plain>
            <SettingsAppearanceSample />
        </SettingsSection>
    </div>
</template>
