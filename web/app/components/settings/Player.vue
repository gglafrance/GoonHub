<script setup lang="ts">
import type { PlaylistAutoAdvance, ScrubberMode } from '~/types/settings';

const settingsStore = useSettingsStore();

const playerAutoplay = computed({
    get: () => settingsStore.draft?.autoplay ?? false,
    set: (v) => {
        if (settingsStore.draft) settingsStore.draft.autoplay = v;
    },
});

const playerVolume = computed({
    get: () => settingsStore.draft?.default_volume ?? 100,
    set: (v) => {
        if (settingsStore.draft) settingsStore.draft.default_volume = v;
    },
});

const playerLoop = computed({
    get: () => settingsStore.draft?.loop ?? false,
    set: (v) => {
        if (settingsStore.draft) settingsStore.draft.loop = v;
    },
});

const playerAbLoopControls = computed({
    get: () => settingsStore.draft?.ab_loop_controls ?? false,
    set: (v) => {
        if (settingsStore.draft) settingsStore.draft.ab_loop_controls = v;
    },
});

const playerMarkerLoop = computed({
    get: () => settingsStore.draft?.marker_loop ?? false,
    set: (v) => {
        if (settingsStore.draft) settingsStore.draft.marker_loop = v;
    },
});

const showReplayHeatmap = computed({
    get: () => settingsStore.draft?.show_replay_heatmap ?? true,
    set: (v) => {
        if (settingsStore.draft) settingsStore.draft.show_replay_heatmap = v;
    },
});

const recordReplayHeatmap = computed({
    get: () => settingsStore.draft?.record_replay_heatmap ?? true,
    set: (v) => {
        if (settingsStore.draft) settingsStore.draft.record_replay_heatmap = v;
    },
});

const showScrubber = computed({
    get: () => settingsStore.draft?.show_scrubber ?? false,
    set: (v) => {
        if (settingsStore.draft) settingsStore.draft.show_scrubber = v;
    },
});

const scrubberMode = computed({
    get: () => normalizeScrubberMode(settingsStore.draft?.scrubber_mode),
    set: (v: ScrubberMode) => {
        if (settingsStore.draft) settingsStore.draft.scrubber_mode = v;
    },
});

const scrubberWheel = computed({
    get: () => settingsStore.draft?.scrubber_wheel ?? false,
    set: (v) => {
        if (settingsStore.draft) settingsStore.draft.scrubber_wheel = v;
    },
});

const ambientGlow = computed({
    get: () => settingsStore.draft?.ambient_glow ?? true,
    set: (v) => {
        if (settingsStore.draft) settingsStore.draft.ambient_glow = v;
    },
});

const miniPlayer = computed({
    get: () => settingsStore.draft?.mini_player ?? true,
    set: (v) => {
        if (settingsStore.draft) settingsStore.draft.mini_player = v;
    },
});

const scrubberModeOptions: { value: ScrubberMode; label: string; desc: string }[] = [
    {
        value: 'free',
        label: 'Free',
        desc: 'The strip scrolls on its own and follows playback; click a thumbnail to jump to it',
    },
    {
        value: 'centered',
        label: 'Centered (like Stash)',
        desc: 'The middle of the strip is the current time; drag or scroll the strip to seek precisely',
    },
];

const playlistAutoAdvance = computed({
    get: () => settingsStore.draft?.playlist_auto_advance ?? 'countdown',
    set: (v: PlaylistAutoAdvance) => {
        if (settingsStore.draft) settingsStore.draft.playlist_auto_advance = v;
    },
});

const playlistCountdownSeconds = computed({
    get: () => settingsStore.draft?.playlist_countdown_seconds ?? 5,
    set: (v: number) => {
        if (settingsStore.draft)
            settingsStore.draft.playlist_countdown_seconds = Math.min(15, Math.max(3, v));
    },
});

const autoAdvanceOptions: { value: PlaylistAutoAdvance; label: string; desc: string }[] = [
    { value: 'instant', label: 'Instant', desc: 'Play next scene immediately' },
    { value: 'countdown', label: 'Countdown', desc: 'Show countdown before advancing' },
    { value: 'manual', label: 'Manual', desc: 'Wait for user action' },
];
</script>

<template>
    <div class="space-y-6">
        <div class="glass-panel p-5">
            <h3 class="mb-5 text-sm font-semibold text-white">Player Preferences</h3>
            <div class="space-y-5">
                <!-- Autoplay Toggle -->
                <div class="flex items-center justify-between">
                    <div>
                        <div class="text-sm text-white">Autoplay</div>
                        <div class="text-dim text-xs">Automatically play videos when opened</div>
                    </div>
                    <UiToggle v-model="playerAutoplay" />
                </div>

                <!-- Loop Toggle -->
                <div class="flex items-center justify-between">
                    <div>
                        <div class="text-sm text-white">Loop</div>
                        <div class="text-dim text-xs">Loop videos when they finish</div>
                    </div>
                    <UiToggle v-model="playerLoop" />
                </div>

                <!-- A/B Loop Controls -->
                <div class="flex items-center justify-between">
                    <div>
                        <div class="text-sm text-white">A/B Loop Controls</div>
                        <div class="text-dim text-xs">
                            Show A/B loop controls in the video player control bar
                        </div>
                    </div>
                    <UiToggle v-model="playerAbLoopControls" />
                </div>

                <!-- Marker Loop -->
                <div class="flex items-center justify-between">
                    <div>
                        <div class="text-sm text-white">Loop Marker Ranges</div>
                        <div class="text-dim text-xs">
                            Clicking a marker that has an end time sets the A/B loop to its range;
                            when on, the loop starts right away
                        </div>
                    </div>
                    <UiToggle v-model="playerMarkerLoop" />
                </div>

                <!-- Replay Heatmap -->
                <div class="flex items-center justify-between">
                    <div>
                        <div class="text-sm text-white">Most Replayed Heatmap</div>
                        <div class="text-dim text-xs">
                            Show a curve above the progress bar that peaks on the parts of a scene
                            you watch the most
                        </div>
                    </div>
                    <UiToggle v-model="showReplayHeatmap" />
                </div>

                <div class="flex items-center justify-between">
                    <div>
                        <div class="text-sm text-white">Record Watched Parts</div>
                        <div class="text-dim text-xs">
                            Remember which parts of each scene you play to build the heatmap;
                            turning it off keeps what was already recorded
                        </div>
                    </div>
                    <UiToggle v-model="recordReplayHeatmap" />
                </div>

                <!-- Thumbnail Scrubber -->
                <div class="flex items-center justify-between">
                    <div>
                        <div class="text-sm text-white">Thumbnail Scrubber</div>
                        <div class="text-dim text-xs">
                            Show a strip of the scene thumbnails under the player: drag it and click
                            a thumbnail to jump to that moment
                        </div>
                    </div>
                    <UiToggle v-model="showScrubber" />
                </div>

                <!-- Scrubber mode -->
                <div>
                    <div class="mb-2">
                        <div class="text-sm text-white">Scrubber Mode</div>
                        <div class="text-dim text-xs">
                            How the thumbnail strip moves (also switchable from the strip itself)
                        </div>
                    </div>
                    <div class="grid gap-2 sm:grid-cols-2">
                        <button
                            v-for="opt in scrubberModeOptions"
                            :key="opt.value"
                            type="button"
                            class="rounded-lg border px-3 py-2 text-left transition-all"
                            :class="
                                scrubberMode === opt.value
                                    ? 'border-lava/40 bg-lava/10'
                                    : 'border-border bg-void/50 hover:border-border-hover'
                            "
                            :aria-pressed="scrubberMode === opt.value"
                            @click="scrubberMode = opt.value"
                        >
                            <div
                                class="text-xs font-medium"
                                :class="scrubberMode === opt.value ? 'text-lava' : 'text-white'"
                            >
                                {{ opt.label }}
                            </div>
                            <div class="text-dim mt-0.5 text-[11px] leading-snug">
                                {{ opt.desc }}
                            </div>
                        </button>
                    </div>
                </div>

                <!-- Scrubber mouse wheel -->
                <div class="flex items-center justify-between">
                    <div>
                        <div class="text-sm text-white">Mouse wheel scrubs the thumbnail strip</div>
                        <div class="text-dim text-xs">
                            The wheel over the strip scrolls it (free mode) or seeks (centered
                            mode); off, the wheel scrolls the page as usual
                        </div>
                    </div>
                    <UiToggle v-model="scrubberWheel" />
                </div>

                <!-- Ambient glow behind the player -->
                <div class="flex items-center justify-between gap-4">
                    <div class="min-w-0">
                        <div class="text-sm text-white">Ambient glow behind the player</div>
                        <div class="text-dim text-xs">
                            A blurred glow in the colours of the video around the player on the
                            watch page
                        </div>
                        <div class="text-dim/70 mt-1 text-[11px] leading-snug">
                            Performance: when a scene opens, every sprite thumbnail is sampled once
                            to pick the colours (a short CPU burst on long scenes). During playback
                            the position is checked twice a second, and each colour change repaints
                            two large blurred layers on the GPU, then fades them for 1.2 s. The
                            layers stay in GPU memory while the page is open. The cost is small on a
                            dedicated GPU; turn it off on integrated graphics or weak devices, on
                            battery, or when several tabs play at once. Off, none of this runs.
                        </div>
                    </div>
                    <UiToggle v-model="ambientGlow" />
                </div>

                <!-- Mini-player when leaving the watch page -->
                <div class="flex items-center justify-between gap-4">
                    <div class="min-w-0">
                        <div class="text-sm text-white">Mini-player</div>
                        <div class="text-dim text-xs">
                            Leaving the watch page while a video plays keeps it playing in a small
                            player in a corner (drag it to another corner, expand it to go back to
                            the scene). Off, the video stops when you leave the page
                        </div>
                    </div>
                    <UiToggle v-model="miniPlayer" />
                </div>

                <!-- Volume Slider -->
                <div>
                    <div class="mb-2 flex items-center justify-between">
                        <div>
                            <div class="text-sm text-white">Default Volume</div>
                            <div class="text-dim text-xs">Initial volume level for videos</div>
                        </div>
                        <span class="text-dim font-mono text-xs">{{ playerVolume }}%</span>
                    </div>
                    <input
                        v-model.number="playerVolume"
                        type="range"
                        min="0"
                        max="100"
                        step="5"
                        class="accent-lava w-full"
                    />
                </div>
            </div>
        </div>

        <SettingsPlayerGestures />

        <SettingsPlayerWatchLater />

        <!-- Playlist Player Settings -->
        <div class="glass-panel p-5">
            <h3 class="mb-5 text-sm font-semibold text-white">Playlist Auto-Advance</h3>
            <div class="space-y-5">
                <!-- Auto-advance mode -->
                <div>
                    <div class="mb-2">
                        <div class="text-sm text-white">Advance Mode</div>
                        <div class="text-dim text-xs">
                            What happens when a scene ends during playlist playback
                        </div>
                    </div>
                    <div class="flex gap-2">
                        <button
                            v-for="opt in autoAdvanceOptions"
                            :key="opt.value"
                            class="rounded-lg border px-3 py-1.5 text-xs font-medium transition-all"
                            :class="
                                playlistAutoAdvance === opt.value
                                    ? 'border-lava/40 bg-lava/10 text-lava'
                                    : 'border-border bg-void/50 text-dim hover:text-white'
                            "
                            :title="opt.desc"
                            @click="playlistAutoAdvance = opt.value"
                        >
                            {{ opt.label }}
                        </button>
                    </div>
                </div>

                <!-- Countdown duration -->
                <div v-if="playlistAutoAdvance === 'countdown'">
                    <div class="mb-2 flex items-center justify-between">
                        <div>
                            <div class="text-sm text-white">Countdown Duration</div>
                            <div class="text-dim text-xs">
                                Seconds before auto-advancing to next scene
                            </div>
                        </div>
                        <span class="text-dim font-mono text-xs"
                            >{{ playlistCountdownSeconds }}s</span
                        >
                    </div>
                    <input
                        v-model.number="playlistCountdownSeconds"
                        type="range"
                        min="3"
                        max="15"
                        step="1"
                        class="accent-lava w-full"
                    />
                </div>
            </div>
        </div>
    </div>
</template>
