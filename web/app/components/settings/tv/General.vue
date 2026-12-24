<script setup lang="ts">
import type { TvSettings } from '~/types/tv';
import type SettingsTvSection from './Section.vue';

// Settings > Play > TV (docs/TV_CHANNELS.md): the master switch, then how the schedules are
// made and what the viewers get. Everything is off until the switch is turned on.
type Section = InstanceType<typeof SettingsTvSection>['$props']['section'];

const SCHEDULE: Section[] = [
    {
        title: 'Schedule',
        description: 'Planned ahead and the same for everyone. A channel can have its own values.',
        toggles: [],
        numbers: [
            { key: 'horizon_hours', label: 'Planned ahead', unit: 'h', min: 6, max: 168 },
            { key: 'repeat_hours', label: 'No repeat within', unit: 'h', min: 1, max: 720 },
            {
                key: 'overrun_minutes',
                label: 'Overrun of a slot',
                hint: 'How far a programme may run past the end of its time slot.',
                unit: 'min',
                min: 0,
                max: 240,
            },
        ],
    },
    {
        title: 'Between programmes',
        toggles: [{ key: 'bumper', label: 'Show what comes next during the pause' }],
        numbers: [
            {
                key: 'gap_seconds',
                label: 'Pause',
                hint: '0 plays the programmes back to back.',
                unit: 's',
                min: 0,
                max: 60,
            },
        ],
    },
];
const VIEWING: Section[] = [
    {
        title: 'Watching',
        description: 'Whether the TV leaves the same traces as any video.',
        toggles: [
            { key: 'count_views', label: 'Counts as a view and goes into the history' },
            {
                key: 'share_activity',
                label: 'Shows as the current activity of the user',
                hint: 'Follows the privacy settings of each user.',
            },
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
                needs: 'count_views',
            },
        ],
    },
    {
        title: 'Chat and reactions',
        description:
            'Live on each channel, which can turn them off. Who may write, react and moderate is set with the permissions tv:chat, tv:react and tv:moderate_chat.',
        toggles: [
            { key: 'chat_enabled', label: 'Live chat' },
            { key: 'reactions_enabled', label: 'Live reactions over the video' },
        ],
        numbers: [
            {
                key: 'chat_history',
                label: 'Messages kept',
                hint: 'In memory, until the server restarts.',
                min: 10,
                max: 500,
                needs: 'chat_enabled',
            },
            {
                key: 'chat_max_length',
                label: 'Longest message',
                unit: 'chars',
                min: 20,
                max: 2000,
                needs: 'chat_enabled',
            },
            {
                key: 'chat_rate_limit',
                label: 'Messages per user',
                hint: 'Every 10 seconds.',
                min: 1,
                max: 100,
                needs: 'chat_enabled',
            },
            {
                key: 'reaction_rate_limit',
                label: 'Reactions per user',
                hint: 'Every 10 seconds.',
                min: 1,
                max: 200,
                needs: 'reactions_enabled',
            },
        ],
    },
    {
        title: 'Guide',
        toggles: [{ key: 'guide_enabled', label: 'Show the TV guide' }],
        numbers: [
            {
                key: 'guide_hours',
                label: 'Hours shown',
                unit: 'h',
                min: 2,
                max: 48,
                needs: 'guide_enabled',
            },
        ],
    },
    {
        title: 'Channels',
        toggles: [
            {
                key: 'personal_enabled',
                label: 'Users can make personal channels',
                hint: 'Only seen by the user who makes them (permission tv:personal).',
            },
        ],
        numbers: [
            { key: 'max_channels', label: 'Channels at most', min: 1, max: 100 },
            {
                key: 'max_personal_per_user',
                label: 'Personal channels per user',
                min: 1,
                max: 20,
                needs: 'personal_enabled',
            },
        ],
    },
];

const api = useApiTv();
const tv = useTvStore();
const { message, error, clearMessages, setMessage, setError } = useSettingsMessage();
const defaults = ref<TvSettings | null>(null);
/** Saved settings the schedules already made do not follow */
const outdated = ref(false);

const { form, loadError } = useSettingsObject<TvSettings>({
    load: async () => {
        const res = await api.fetchTvSettings();
        defaults.value = res.defaults;
        return res.settings;
    },
    save: async (value) => {
        clearMessages();
        const res = await api.updateTvSettings({ ...value, time_zone: value.time_zone.trim() });
        outdated.value = res.schedules_outdated;
        return res.settings;
    },
    afterSave: () => tv.refresh(),
});

const zones = Intl.supportedValuesOf('timeZone');

/** Lengths of videos: minutes on screen, seconds stored, empty (0) for no limit. */
const minutes = (key: 'min_duration' | 'max_duration') =>
    computed<number | null>({
        get: () => {
            const seconds = form.value?.[key] ?? 0;
            return seconds ? Math.round((seconds / 60) * 100) / 100 : null;
        },
        set: (v) => {
            if (form.value) form.value[key] = v && v > 0 ? Math.round(v * 60) : 0;
        },
    });
const shortest = minutes('min_duration');
const longest = minutes('max_duration');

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
</script>

<template>
    <SettingsNotice v-if="loadError" tone="error" :message="loadError" />
    <SettingsLoading v-else-if="!form" :rows="8" />
    <div v-else class="space-y-9">
        <div class="space-y-3">
            <SettingsNotice v-if="outdated" tone="warning">
                <div class="flex flex-wrap items-center gap-3">
                    <span class="min-w-0 flex-1 basis-60">
                        What is already planned follows the old settings. Make the schedules again
                        to apply the new ones now; what is on air stays on.
                    </span>
                    <button type="button" class="settings-button" @click="regenerate">
                        Make them again
                    </button>
                </div>
            </SettingsNotice>
            <SettingsNotice v-if="message" tone="success" :message="message" />
            <SettingsNotice v-if="error" tone="error" :message="error" />
            <SettingsSection>
                <SettingsSwitch
                    v-model="form.enabled"
                    label="TV channels"
                    hint="Off, there is no TV page, menu entry or homepage widget, and nothing is planned."
                />
            </SettingsSection>
        </div>

        <SettingsTvSection v-for="s in SCHEDULE" :key="s.title" v-model="form" :section="s" />

        <SettingsSection title="Length of the videos">
            <SettingsNumber
                v-model="shortest"
                label="Shortest video"
                hint="Empty for no limit."
                unit="min"
                placeholder="None"
                step="any"
                :min="0"
                nullable
            />
            <SettingsNumber
                v-model="longest"
                label="Longest video"
                hint="Empty for no limit."
                unit="min"
                placeholder="None"
                step="any"
                :min="0"
                nullable
            />
            <SettingsChoice
                v-model="form.short_mode"
                label="Short videos"
                :options="
                    TV_SHORT_MODES.map((m) => ({ value: m.value, label: m.label, desc: m.hint }))
                "
            />
            <SettingsNumber
                v-model="form.short_max_seconds"
                label="Short means up to"
                unit="s"
                :min="5"
                :max="600"
            />
            <SettingsNumber
                v-if="form.short_mode === 'block'"
                v-model="form.short_block_minutes"
                label="Length of a block"
                unit="min"
                :min="1"
                :max="60"
            />
        </SettingsSection>

        <SettingsSection title="Time zone">
            <SettingsText
                v-model="form.time_zone"
                label="Time zone"
                hint="For the time slots of the channels. Empty for the one of the server."
                placeholder="Europe/Paris"
                list="tv-time-zones"
            >
                <datalist id="tv-time-zones">
                    <option v-for="z in zones" :key="z" :value="z" />
                </datalist>
            </SettingsText>
        </SettingsSection>

        <SettingsTvSection v-for="s in VIEWING" :key="s.title" v-model="form" :section="s">
            <SettingsTvReactions
                v-if="s.title === 'Chat and reactions'"
                v-model="form.reaction_emojis"
                :disabled="!form.reactions_enabled"
            />
        </SettingsTvSection>

        <button type="button" class="settings-button" @click="restoreDefaults">
            Default values
        </button>
    </div>
</template>
