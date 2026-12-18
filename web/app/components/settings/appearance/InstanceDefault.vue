<script setup lang="ts">
import type { AppearanceChoice } from '~/stores/appearance';

// Instance default theme and accent (appearance:manage_default): used by the accounts that did
// not pick their own and by the login page. Saved on its own, previewed while edited.
const emit = defineEmits<{
    preview: [choice: AppearanceChoice | null];
}>();

const appearance = useAppearanceStore();
const { setInstanceAppearance } = useApiAppearance();

const savedTheme = ref(appearance.defaults.theme);
const savedAccent = ref(appearance.defaults.accent);
const theme = ref(savedTheme.value);
const accent = ref(savedAccent.value);
const saving = ref(false);
const message = ref('');
const error = ref('');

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
    saving.value = true;
    message.value = '';
    error.value = '';
    try {
        const saved = await setInstanceAppearance({
            theme: theme.value,
            accent_color: accent.value,
        });
        savedTheme.value = saved.theme;
        savedAccent.value = saved.accent_color;
        theme.value = saved.theme;
        accent.value = saved.accent_color;
        appearance.instanceDefault = saved;
        await appearance.refreshMine();
        message.value = 'Instance default saved';
        setTimeout(() => (message.value = ''), 3000);
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to save the instance default';
    } finally {
        saving.value = false;
    }
}

onBeforeUnmount(() => emit('preview', null));
</script>

<template>
    <div class="glass-panel p-5">
        <div class="mb-1 flex items-center gap-2">
            <h3 class="text-sm font-semibold text-white">Instance Default</h3>
            <span
                class="border-border text-dim rounded border px-1.5 py-px text-[9px] font-medium
                    tracking-wider uppercase"
            >
                Admin
            </span>
        </div>
        <p class="text-dim mb-5 text-xs">
            Theme and accent of the accounts that did not pick their own, and of the login page. The
            app previews your changes until you save or cancel them.
        </p>

        <div class="space-y-5">
            <div>
                <div class="text-muted mb-2 text-xs font-medium">Theme</div>
                <SettingsAppearanceThemePicker
                    v-model="themeModel"
                    :default-theme="theme"
                    :accent="accent"
                    :show-default="false"
                />
            </div>
            <div>
                <div class="text-muted mb-2 text-xs font-medium">Accent color</div>
                <SettingsAppearanceAccentPicker
                    v-model="accentModel"
                    :default-accent="DEFAULT_ACCENT_COLOR"
                    :background="background"
                    :show-default="false"
                    allow-custom
                />
            </div>
        </div>

        <div class="mt-5 flex flex-wrap items-center gap-2">
            <button
                type="button"
                class="bg-lava hover:bg-lava-glow rounded-lg px-3 py-1.5 text-xs font-semibold
                    text-white transition-all disabled:cursor-not-allowed disabled:opacity-40"
                :disabled="!dirty || saving"
                @click="save"
            >
                {{ saving ? 'Saving...' : 'Save default' }}
            </button>
            <button
                v-if="dirty"
                type="button"
                class="text-dim rounded-lg px-3 py-1.5 text-xs transition-colors hover:text-white"
                @click="cancel"
            >
                Cancel
            </button>
            <button
                type="button"
                class="text-dim ml-auto rounded-lg px-3 py-1.5 text-xs transition-colors
                    hover:text-white"
                @click="resetBuiltin"
            >
                Built-in default (Deep Space, Lava)
            </button>
            <span v-if="message" class="text-emerald text-xs">{{ message }}</span>
            <span v-if="error" class="text-lava text-xs">{{ error }}</span>
        </div>
    </div>
</template>
