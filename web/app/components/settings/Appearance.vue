<script setup lang="ts">
import type { AppearanceChoice } from '~/stores/appearance';

// Settings > Appearance (docs/THEMES.md): the account's theme and accent color, saved with the
// other settings (draft + Save bar), and the instance default for admins. The whole app previews
// the choice while picking; leaving the tab without saving goes back to the saved appearance.
const settingsStore = useSettingsStore();
const appearance = useAppearanceStore();
const props = defineProps<{ instance: boolean }>();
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
    <div class="space-y-6">
        <div v-if="canCustomize" class="glass-panel p-5">
            <div class="mb-1 flex items-center justify-between gap-3">
                <h3 class="text-sm font-semibold text-white">Theme</h3>
                <button
                    type="button"
                    class="text-dim flex items-center gap-1 text-[11px] transition-colors
                        hover:text-white disabled:cursor-not-allowed disabled:opacity-40"
                    :disabled="isDefault"
                    @click="resetToDefault"
                >
                    <Icon name="heroicons:arrow-uturn-left" class="h-3.5 w-3.5" />
                    Reset to default
                </button>
            </div>
            <p class="text-dim mb-4 text-xs">
                {{ theme ? 'Personal choice' : 'Inherited from instance' }} �
                {{ themeById(effectiveTheme).name }}
            </p>
            <SettingsAppearanceThemePicker
                v-model="theme"
                :default-theme="defaults.theme"
                :accent="effectiveAccent"
            />
        </div>

        <div v-if="canCustomize" class="glass-panel p-5">
            <h3 class="mb-1 text-sm font-semibold text-white">Accent Color</h3>
            <p class="text-dim mb-4 text-xs">
                Highlights, active tabs, buttons, progress bars and glows. Hover and glow shades are
                derived from it.
            </p>
            <SettingsAppearanceAccentPicker
                v-model="accent"
                :default-accent="defaults.accent"
                :background="background"
                :allow-custom="canCustomAccent"
            />
        </div>

        <div v-if="canCustomize" class="glass-panel p-5">
            <h3 class="mb-4 text-sm font-semibold text-white">Preview</h3>
            <SettingsAppearanceSample />
            <p class="text-dim mt-4 text-[11px]">
                The app shows your choice right away; save to keep it on every device. The theme
                fades in over a moment unless your system asks for reduced motion.
            </p>
        </div>

        <SettingsAppearanceInstanceDefault
            v-if="canManageDefault"
            @preview="defaultPreview = $event"
        />
    </div>
</template>
