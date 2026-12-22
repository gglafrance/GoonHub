<script setup lang="ts">
import type { AppearanceChoice } from '~/stores/appearance';

// Instance default theme and accent (appearance:manage_default): used by the accounts that did
// not pick their own and by the login page. Previewed while edited.
const emit = defineEmits<{
    preview: [choice: AppearanceChoice | null];
}>();

const appearance = useAppearanceStore();
const { setInstanceAppearance } = useApiAppearance();

const savedTheme = ref(appearance.defaults.theme);
const savedAccent = ref(appearance.defaults.accent);
const theme = ref(savedTheme.value);
const accent = ref(savedAccent.value);

// The stored default may change meanwhile (another admin, live event): follow it when not editing
watch(
    () => appearance.defaults,
    (d) => {
        const editing = theme.value !== savedTheme.value || accent.value !== savedAccent.value;
        savedTheme.value = d.theme;
        savedAccent.value = d.accent;
        if (!editing) {
            theme.value = d.theme;
            accent.value = d.accent;
        }
    },
);

const dirty = computed(
    () => theme.value !== savedTheme.value || accent.value !== savedAccent.value,
);
const isBuiltin = computed(
    () => theme.value === DEFAULT_THEME_ID && accent.value === DEFAULT_ACCENT_COLOR,
);
const background = computed(() => themeById(theme.value).tokens.void);

watch(
    [theme, accent, dirty],
    () => emit('preview', dirty.value ? { theme: theme.value, accent: accent.value } : null),
    { immediate: true },
);

// The picker has no "Default" choice here: '' (picked through it) means the built-in default
const themeModel = computed({
    get: () => theme.value,
    set: (v: string) => {
        theme.value = v || DEFAULT_THEME_ID;
    },
});
const accentModel = computed({
    get: () => accent.value,
    set: (v: string) => {
        accent.value = v || DEFAULT_ACCENT_COLOR;
    },
});

function cancel() {
    theme.value = savedTheme.value;
    accent.value = savedAccent.value;
}

function resetBuiltin() {
    theme.value = DEFAULT_THEME_ID;
    accent.value = DEFAULT_ACCENT_COLOR;
}

async function save() {
    const saved = await setInstanceAppearance({ theme: theme.value, accent_color: accent.value });
    savedTheme.value = saved.theme;
    savedAccent.value = saved.accent_color;
    theme.value = saved.theme;
    accent.value = saved.accent_color;
    appearance.instanceDefault = saved;
    await appearance.refreshMine();
}
useSettingsForm({ dirty: () => dirty.value, save, discard: cancel });

onBeforeUnmount(() => emit('preview', null));
</script>

<template>
    <div class="space-y-9">
        <SettingsSection
            title="Theme"
            description="Also used by the sign-in page. The app previews your choice right away."
            plain
        >
            <template v-if="!isBuiltin" #actions>
                <button type="button" class="settings-button" @click="resetBuiltin">
                    <Icon name="heroicons:arrow-uturn-left" size="15" />
                    Deep Space and Lava
                </button>
            </template>
            <SettingsAppearanceThemePicker
                v-model="themeModel"
                data-setting="theme"
                :default-theme="theme"
                :accent="accent"
                :show-default="false"
            />
        </SettingsSection>
        <SettingsSection title="Accent color">
            <SettingsAppearanceAccentPicker
                v-model="accentModel"
                data-setting="accent-color"
                class="p-4 sm:p-5"
                :default-accent="DEFAULT_ACCENT_COLOR"
                :background="background"
                :show-default="false"
                allow-custom
            />
        </SettingsSection>
        <SettingsSection title="Preview" plain>
            <SettingsAppearanceSample />
        </SettingsSection>
    </div>
</template>
