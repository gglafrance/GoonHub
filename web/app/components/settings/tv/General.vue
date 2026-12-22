<script setup lang="ts">
import type { TvSettings, TvShortMode } from '~/types/tv';

// Settings > TV > General (docs/TV_CHANNELS.md): the master switch, then how the schedules are
// made and what the viewers get. Everything is off until the switch is turned on.
type NumberKey = {
    [K in keyof TvSettings]: TvSettings[K] extends number ? K : never;
}[keyof TvSettings];
type BoolKey = {
    [K in keyof TvSettings]: TvSettings[K] extends boolean ? K : never;
}[keyof TvSettings];

interface Field {
    key: NumberKey;
    label: string;
    unit: string;
    min: number;
    max: number;
}
interface Section {
    title: string;
    hint: string;
    toggles: { key: BoolKey; label: string }[];
    numbers: Field[];
}

const SCHEDULE: Section[] = [
    {
        title: 'Schedule',
        hint: 'The programmes are planned ahead and stay the same for everyone. A channel can have its own values.',
        toggles: [],
        numbers: [
            { key: 'horizon_hours', label: 'Planned ahead', unit: 'h', min: 6, max: 168 },
            { key: 'repeat_hours', label: 'No repeat within', unit: 'h', min: 1, max: 720 },
            { key: 'overrun_minutes', label: 'Overrun of a slot', unit: 'min', min: 0, max: 240 },
        ],
    },
    {
        title: 'Between programmes',
        hint: 'A short pause; 0 plays them back to back.',
        toggles: [{ key: 'bumper', label: 'Show what comes next during the pause' }],
        numbers: [{ key: 'gap_seconds', label: 'Pause', unit: 's', min: 0, max: 60 }],
    },
];
const VIEWING: Section[] = [
    {
        title: 'Watching',
        hint: 'Whether the TV leaves the same traces as any video. Activity follows the privacy settings of each user.',
        toggles: [
            { key: 'count_views', label: 'Counts as a view and goes into the history' },
            { key: 'share_activity', label: 'Shows as the current activity of the user' },
            { key: 'show_viewers', label: 'Show how many people watch each channel' },
            { key: 'allow_restart', label: 'A programme can be started from the beginning' },
        ],
        numbers: [
            {
                key: 'count_after_seconds',
                label: 'View counted after',
                unit: 's',
                min: 1,
                max: 600,
            },
        ],
    },
    {
        title: 'Chat and reactions',
        hint: 'Live, on each channel; a channel can turn them off. The last messages are kept in memory, until the server restarts. Who may write, react and moderate is set with the permissions tv:chat, tv:react and tv:moderate_chat.',
        toggles: [
            { key: 'chat_enabled', label: 'Live chat' },
            { key: 'reactions_enabled', label: 'Live reactions over the video' },
        ],
        numbers: [
            { key: 'chat_history', label: 'Messages kept', unit: '', min: 10, max: 500 },
            { key: 'chat_max_length', label: 'Longest message', unit: '', min: 20, max: 2000 },
            {
                key: 'chat_rate_limit',
                label: 'Messages per user',
                unit: '/ 10 s',
                min: 1,
                max: 100,
            },
            {
                key: 'reaction_rate_limit',
                label: 'Reactions per user',
                unit: '/ 10 s',
                min: 1,
                max: 200,
            },
        ],
    },
    {
        title: 'Guide',
        hint: '',
        toggles: [{ key: 'guide_enabled', label: 'Show the TV guide' }],
        numbers: [{ key: 'guide_hours', label: 'Hours shown', unit: 'h', min: 2, max: 48 }],
    },
    {
        title: 'Channels',
        hint: 'Personal channels are only seen by the user who makes them (permission tv:personal).',
        toggles: [{ key: 'personal_enabled', label: 'Users can make personal channels' }],
        numbers: [
            { key: 'max_channels', label: 'Channels at most', unit: '', min: 1, max: 100 },
            {
                key: 'max_personal_per_user',
                label: 'Personal, per user',
                unit: '',
                min: 1,
                max: 20,
            },
        ],
    },
];

const api = useApiTv();
const tv = useTvStore();
const { message, error, clearMessages, setMessage, setError } = useSettingsMessage();
const form = ref<TvSettings | null>(null);
const defaults = ref<TvSettings | null>(null);
const saving = ref(false);
/** Saved settings the schedules already made do not follow */
const outdated = ref(false);

const zones = Intl.supportedValuesOf('timeZone');

onMounted(async () => {
    try {
        const res = await api.fetchTvSettings();
        form.value = { ...res.settings };
        defaults.value = res.defaults;
    } catch (e) {
        setError(e, 'Failed to load the settings');
    }
});

async function save() {
    if (!form.value || saving.value) return;
    clearMessages();
    saving.value = true;
    try {
        const res = await api.updateTvSettings(form.value);
        form.value = { ...res.settings };
        outdated.value = res.schedules_outdated;
        setMessage('Settings saved');
        await tv.refresh();
    } catch (e) {
        setError(e, 'Failed to save the settings');
    } finally {
        saving.value = false;
    }
}

async function regenerate() {
    clearMessages();
    try {
        await api.regenerateAllTv();
        outdated.value = false;
        setMessage('The schedules are being made again');
    } catch (e) {
        setError(e, 'Failed to make the schedules again');
    }
}

// Everything but the master switch
function restoreDefaults() {
    if (form.value && defaults.value)
        form.value = { ...defaults.value, enabled: form.value.enabled };
}
const setShortMode = (mode: string | number) => {
    if (form.value) form.value.short_mode = mode as TvShortMode;
};

const input =
    'border-border bg-surface focus:border-lava/40 rounded-md border px-2 py-1 text-xs text-white outline-none';
</script>

<template>
    <div class="glass-panel space-y-5 p-5">
        <template v-if="form">
            <label class="flex items-center justify-between gap-4">
                <span>
                    <span class="block text-sm font-semibold text-white">TV channels</span>
                    <span class="text-dim block text-xs">
                        Off: no TV page, menu entry or homepage widget, and nothing is planned.
                    </span>
                </span>
                <UiToggle v-model="form.enabled" aria-label="TV channels" />
            </label>

            <SettingsTvSection v-for="s in SCHEDULE" :key="s.title" v-model="form" :section="s" />

            <section class="border-border space-y-3 border-t pt-4">
                <div>
                    <h4 class="text-xs font-semibold text-white">Length of the videos</h4>
                    <p class="text-dim text-[11px]">
                        Leave empty for no limit. Short videos can be grouped into one programme.
                    </p>
                </div>
                <div class="flex flex-wrap gap-4">
                    <TvManageDurationInput v-model="form.min_duration" label="At least" />
                    <TvManageDurationInput v-model="form.max_duration" label="At most" />
                </div>
                <div class="flex flex-wrap items-end gap-4">
                    <label class="text-dim flex flex-col gap-1 text-[11px]">
                        Short videos
                        <UiSelectMenu
                            :model-value="form.short_mode"
                            :options="[...TV_SHORT_MODES]"
                            @update:model-value="setShortMode"
                        />
                    </label>
                    <label class="text-dim flex flex-col gap-1 text-[11px]">
                        Short means up to
                        <span class="flex items-center gap-1">
                            <input
                                v-model.number="form.short_max_seconds"
                                type="number"
                                min="5"
                                max="600"
                                class="w-20"
                                :class="input"
                            />
                            s
                        </span>
                    </label>
                    <label
                        v-if="form.short_mode === 'block'"
                        class="text-dim flex flex-col gap-1 text-[11px]"
                    >
                        Length of a block
                        <span class="flex items-center gap-1">
                            <input
                                v-model.number="form.short_block_minutes"
                                type="number"
                                min="1"
                                max="60"
                                class="w-20"
                                :class="input"
                            />
                            min
                        </span>
                    </label>
                </div>
            </section>

            <section class="border-border border-t pt-4">
                <label class="flex flex-col gap-1">
                    <span class="text-xs font-semibold text-white">Time zone</span>
                    <span class="text-dim text-[11px]">
                        For the time slots of the channels. Empty: the one of the server.
                    </span>
                    <input
                        v-model.trim="form.time_zone"
                        list="tv-time-zones"
                        placeholder="Europe/Paris"
                        class="w-56"
                        :class="input"
                    />
                </label>
                <datalist id="tv-time-zones">
                    <option v-for="z in zones" :key="z" :value="z" />
                </datalist>
            </section>

            <SettingsTvSection v-for="s in VIEWING" :key="s.title" v-model="form" :section="s">
                <SettingsTvReactions
                    v-if="s.title === 'Chat and reactions'"
                    v-model="form.reaction_emojis"
                />
            </SettingsTvSection>

            <div class="flex flex-wrap items-center gap-3">
                <button
                    type="button"
                    class="bg-lava hover:bg-lava-glow text-on-lava rounded-lg px-4 py-1.5 text-xs
                        font-semibold disabled:opacity-40"
                    :disabled="saving"
                    @click="save"
                >
                    {{ saving ? 'Saving...' : 'Save' }}
                </button>
                <button
                    type="button"
                    class="text-dim text-xs hover:text-white"
                    @click="restoreDefaults"
                >
                    Restore the defaults
                </button>
                <span v-if="message" role="status" class="text-emerald text-xs">{{ message }}</span>
            </div>
            <div
                v-if="outdated"
                class="border-border bg-surface flex flex-wrap items-center gap-3 rounded-lg border
                    p-3 text-xs text-white/80"
            >
                <span class="min-w-0 flex-1">
                    What is already planned follows the old settings. Make the schedules again to
                    apply the new ones now; what is on air stays on.
                </span>
                <button
                    type="button"
                    class="border-border hover:border-border-hover rounded-lg border px-3 py-1.5
                        font-medium text-white"
                    @click="regenerate"
                >
                    Make them again
                </button>
            </div>
        </template>
        <p v-else-if="!error" class="text-dim text-xs">Loading...</p>
        <ErrorAlert v-if="error" :message="error" />
    </div>
</template>
