<script setup lang="ts">
import type { PlaylistAutoAdvance, ScrubberMode } from '~/types/settings';

const settingsStore = useSettingsStore();
const watchLater = useWatchLaterStore();

const autoplay = useDraftSetting('autoplay', false);
const volume = useDraftSetting('default_volume', 100);
const loop = useDraftSetting('loop', false);
const miniPlayer = useDraftSetting('mini_player', true);

const abLoopControls = useDraftSetting('ab_loop_controls', false);
const markerLoop = useDraftSetting('marker_loop', false);

const showScrubber = useDraftSetting('show_scrubber', false);
const scrubberMode = computed({
    get: () => normalizeScrubberMode(settingsStore.draft?.scrubber_mode),
    set: (v: ScrubberMode) => {
        if (settingsStore.draft) settingsStore.draft.scrubber_mode = v;
    },
});
const scrubberWheel = useDraftSetting('scrubber_wheel', false);
const showHeatmap = useDraftSetting('show_replay_heatmap', true);
const recordHeatmap = useDraftSetting('record_replay_heatmap', true);
const ambientGlow = useDraftSetting('ambient_glow', true);

const gestures = useDraftSetting('player_gestures', true);
const seekStep = computed({
    get: () => normalizeGestureSeekStep(settingsStore.draft?.gesture_seek_step),
    set: (v: number) => {
        if (settingsStore.draft) settingsStore.draft.gesture_seek_step = v;
    },
});

const autoAdvance = useDraftSetting('playlist_auto_advance', 'countdown');
const countdown = useDraftSetting('playlist_countdown_seconds', 5);
const watchLaterRemove = useDraftSetting('watch_later_auto_remove', true);
const watchLaterPosition = useDraftSetting('watch_later_add_position', 'bottom');

const scrubberModes: { value: ScrubberMode; label: string; desc: string }[] = [
    {
        value: 'free',
        label: 'Free',
        desc: 'The strip follows the video. Click a thumbnail to jump to it.',
    },
    {
        value: 'centered',
        label: 'Centered, like Stash',
        desc: 'The middle of the strip is the current time. Drag it to seek precisely.',
    },
];
const seekSteps = GESTURE_SEEK_STEPS.map((value) => ({
    value: value as number,
    label: `${value} s`,
}));
const advanceModes: { value: PlaylistAutoAdvance; label: string }[] = [
    { value: 'instant', label: 'Right away' },
    { value: 'countdown', label: 'After a countdown' },
    { value: 'manual', label: 'When I say so' },
];
const positions = [
    { value: 'top', label: 'First' },
    { value: 'bottom', label: 'Last' },
] as const;
</script>

<template>
    <div class="space-y-9">
        <SettingsSection title="Playback">
            <SettingsSwitch
                v-model="autoplay"
                label="Autoplay"
                hint="Start the video as soon as its page opens."
            />
            <SettingsSwitch v-model="loop" label="Loop" hint="Start again when the video ends." />
            <SettingsRange
                v-model="volume"
                label="Default volume"
                :min="0"
                :max="100"
                :step="5"
                unit="%"
            />
            <SettingsSwitch
                v-model="miniPlayer"
                label="Mini-player"
                hint="Leaving the page of a playing video keeps it playing in a corner. Off, it stops."
            />
        </SettingsSection>

        <SettingsSection title="Around the video">
            <SettingsSwitch
                v-model="showScrubber"
                label="Thumbnail strip"
                hint="Thumbnails of the whole video under the player, to jump to a moment."
            />
            <template v-if="showScrubber">
                <SettingsChoice
                    v-model="scrubberMode"
                    label="How the strip moves"
                    :options="scrubberModes"
                />
                <SettingsSwitch
                    v-model="scrubberWheel"
                    label="Mouse wheel on the strip"
                    hint="The wheel moves the strip. Off, it scrolls the page."
                />
            </template>
            <SettingsSwitch
                v-model="showHeatmap"
                label="Most replayed curve"
                hint="Peaks above the progress bar on the parts you watch the most."
            />
            <SettingsSwitch
                v-model="recordHeatmap"
                label="Record what I replay"
                hint="Feeds the curve. Off, what was already recorded is kept."
            />
            <SettingsSwitch
                v-model="ambientGlow"
                label="Ambient glow"
                hint="A blurred light in the colors of the video around the player. Turn it off on a weak graphics card, on battery, or with several videos open."
            />
        </SettingsSection>

        <SettingsSection title="Loops and markers">
            <SettingsSwitch
                v-model="abLoopControls"
                label="A/B loop buttons"
                hint="Repeat a part of the video from the control bar."
            />
            <SettingsSwitch
                v-model="markerLoop"
                label="Loop markers"
                hint="Opening a marker that has an end repeats that part right away."
            />
        </SettingsSection>

        <SettingsSection title="Playlists">
            <SettingsChoice
                v-model="autoAdvance"
                label="Play the next video"
                hint="When a video of a playlist ends."
                :options="advanceModes"
            />
            <SettingsRange
                v-if="autoAdvance === 'countdown'"
                v-model="countdown"
                label="Countdown"
                :min="3"
                :max="15"
                unit=" s"
            />
        </SettingsSection>

        <!-- docs/WATCH_LATER.md -->
        <SettingsSection v-if="watchLater.canUse" title="Watch later">
            <SettingsSwitch
                v-model="watchLaterRemove"
                label="Remove once watched"
                hint="Off, watched items stay in the list, marked, until you clear them."
            />
            <SettingsChoice
                v-model="watchLaterPosition"
                label="Play new items"
                :options="positions"
            />
        </SettingsSection>

        <SettingsSection title="Touch screens">
            <SettingsSwitch
                v-model="gestures"
                label="Gestures"
                hint="Double-tap a side to skip, swipe to scrub, hold for 2x speed. In fullscreen, swipe up or down for the brightness (left) and the volume (right)."
            />
            <SettingsChoice
                v-if="gestures"
                v-model="seekStep"
                label="Double-tap skips"
                :options="seekSteps"
            />
        </SettingsSection>
    </div>
</template>
