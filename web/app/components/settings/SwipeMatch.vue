<script setup lang="ts">
import type { SwipeSettings } from '~/types/swipe';

// Settings > Swipe Match (docs/SWIPE_MATCH.md, swipe:configure): on or off and the limits of the
// instance.
const { fetchSettings, updateSettings } = useApiSwipe();
const store = useSwipeStore();

type NumberKey = Exclude<keyof SwipeSettings, 'enabled'>;

const FIELDS: {
    key: NumberKey;
    label: string;
    hint: string;
    unit?: string;
    min: number;
    max: number;
}[] = [
    {
        key: 'max_participants',
        label: 'People per session',
        hint: 'Its creator included.',
        min: 2,
        max: 50,
    },
    {
        key: 'max_deck_size',
        label: 'Largest deck',
        hint: 'Cards, additions included.',
        min: 5,
        max: 1000,
    },
    {
        key: 'default_deck_size',
        label: 'Default deck',
        hint: 'Cards of a new session, and cards added at once.',
        min: 5,
        max: 1000,
    },
    {
        key: 'default_min_duration',
        label: 'Shortest video',
        unit: 's',
        hint: 'Keeps the very short clips out unless the creator asks for them.',
        min: 0,
        max: 86400,
    },
    {
        key: 'session_lifetime_hours',
        label: 'Session lifetime',
        unit: 'hours',
        hint: 'A session ends by itself after this time.',
        min: 1,
        max: 8760,
    },
    {
        key: 'max_active_sessions',
        label: 'Running sessions per person',
        hint: 'Created by the same person at the same time.',
        min: 1,
        max: 100,
    },
    {
        key: 'retention_days',
        label: 'Keep finished sessions',
        unit: 'days',
        hint: 'Then deleted with their matches. 0 keeps them forever.',
        min: 0,
        max: 3650,
    },
];

const { form, loadError } = useSettingsObject<SwipeSettings>({
    load: fetchSettings,
    save: updateSettings,
    // The nav entry follows
    afterSave: () => store.refresh(),
});
</script>

<template>
    <SettingsNotice v-if="loadError" tone="error" :message="loadError" />
    <SettingsLoading v-else-if="!form" />
    <SettingsSection v-else>
        <SettingsSwitch
            v-model="form.enabled"
            label="Swipe Match"
            hint="Friends swipe the same videos, the ones they all like become matches. Off, it disappears for everyone and the sessions are kept."
        />
        <SettingsNumber
            v-for="f in FIELDS"
            :key="f.key"
            v-model="form[f.key]"
            :label="f.label"
            :hint="f.hint"
            :unit="f.unit"
            :min="f.min"
            :max="f.max"
            :disabled="!form.enabled"
        />
    </SettingsSection>
</template>
