<script setup lang="ts">
import type { SwipeSettings } from '~/types/swipe';

// Settings > Swipe Match (docs/SWIPE_MATCH.md, swipe:configure): on or off and the limits of the
// instance. Saved with the save bar of the settings page (exposed state).
const { fetchSettings, updateSettings } = useApiSwipe();
const { error, clearMessages } = useSettingsMessage();
const store = useSwipeStore();

type NumberKey = Exclude<keyof SwipeSettings, 'enabled'>;

const FIELDS: { key: NumberKey; label: string; hint: string; min: number; max: number }[] = [
    {
        key: 'max_participants',
        label: 'People per session',
        hint: 'With its creator',
        min: 2,
        max: 50,
    },
    {
        key: 'max_deck_size',
        label: 'Largest deck',
        hint: 'Cards, additions included',
        min: 5,
        max: 1000,
    },
    {
        key: 'default_deck_size',
        label: 'Default deck',
        hint: 'Cards of a new session, and cards added at once',
        min: 5,
        max: 1000,
    },
    {
        key: 'default_min_duration',
        label: 'Default minimum duration (seconds)',
        hint: 'Keeps the very short clips out unless the creator asks for them',
        min: 0,
        max: 86400,
    },
    {
        key: 'session_lifetime_hours',
        label: 'Session lifetime (hours)',
        hint: 'A session ends by itself after this time',
        min: 1,
        max: 8760,
    },
    {
        key: 'max_active_sessions',
        label: 'Running sessions per person',
        hint: 'Created by the same person at the same time',
        min: 1,
        max: 100,
    },
    {
        key: 'retention_days',
        label: 'Keep the sessions that are over (days)',
        hint: 'Then deleted with their matches. 0 keeps them forever',
        min: 0,
        max: 3650,
    },
];

const form = ref<SwipeSettings | null>(null);
const original = ref('');

const apply = (s: SwipeSettings) => {
    form.value = { ...s };
    original.value = JSON.stringify(form.value);
};

const hasUnsavedAppSettings = computed(
    () => !!form.value && JSON.stringify(form.value) !== original.value,
);

const saveAppSettings = async () => {
    if (!form.value) return;
    apply(await updateSettings(form.value));
    // The nav entry follows
    void store.refresh();
};

defineExpose({ hasUnsavedAppSettings, saveAppSettings });

onMounted(async () => {
    clearMessages();
    try {
        apply(await fetchSettings());
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to load the settings';
    }
});
</script>

<template>
    <div v-if="form" class="glass-panel p-5">
        <div class="flex items-center justify-between gap-4">
            <div>
                <h3 class="text-sm font-semibold text-white">Swipe Match</h3>
                <p class="text-dim mt-0.5 text-xs">
                    Friends swipe the same videos, the ones they all like become matches. Off: the
                    entry disappears for everyone, the sessions are kept.
                </p>
            </div>
            <UiToggle v-model="form.enabled" />
        </div>
        <div
            v-for="f in FIELDS"
            :key="f.key"
            class="border-border mt-4 flex items-center justify-between gap-4 border-t pt-4"
        >
            <div class="min-w-0">
                <label :for="`swipe-${f.key}`" class="text-sm font-medium text-white">
                    {{ f.label }}
                </label>
                <p class="text-dim mt-0.5 text-xs">{{ f.hint }}. {{ f.min }} to {{ f.max }}</p>
            </div>
            <input
                :id="`swipe-${f.key}`"
                v-model.number="form[f.key]"
                type="number"
                :min="f.min"
                :max="f.max"
                step="1"
                class="border-border bg-void/80 focus:border-lava/40 focus:ring-lava/20 w-28
                    shrink-0 rounded-lg border px-3 py-2 text-right font-mono text-sm text-white
                    transition-all focus:ring-1 focus:outline-none"
            />
        </div>
    </div>
</template>
