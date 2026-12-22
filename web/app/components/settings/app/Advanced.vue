<script setup lang="ts">
import type { MosaicLimits } from '~/types/mosaic';
import type { SmartPlaylistLimits } from '~/types/playlist';

const serveOGMetadata = defineModel<boolean>('serveOgMetadata', { required: true });
const transcodingEnabled = defineModel<boolean>('transcodingEnabled', { required: true });
// Cap of the smart playlists ('' = the config default), docs/SMART_PLAYLISTS.md
const smartMaxItems = defineModel<string | number>('smartMaxItems', { required: true });
// Most mosaics per account ('' = the config default, 0 = no limit), docs/MOSAIC.md
const mosaicMax = defineModel<string | number>('mosaicMax', { required: true });
const props = defineProps<{
    smartLimits: SmartPlaylistLimits | null;
    mosaicLimits: MosaicLimits | null;
}>();

const mosaicBound = computed(() => props.mosaicLimits?.max ?? 100000);
const mosaicOutOfRange = computed(() => {
    const typed = parseSmartPlaylistCap(mosaicMax.value);
    return typed !== null && (typed < 0 || typed > mosaicBound.value);
});
const mosaicLimitText = (n: number) => (n === 0 ? 'no limit' : formatNumber(n));

const capBounds = computed(() => ({
    min: props.smartLimits?.min ?? 1,
    max: props.smartLimits?.max ?? 100000,
}));
const typedCap = computed(() => parseSmartPlaylistCap(smartMaxItems.value));
const capOutOfRange = computed(
    () =>
        typedCap.value !== null &&
        (typedCap.value < capBounds.value.min || typedCap.value > capBounds.value.max),
);
// The search never returns more hits: a larger cap is cut there
const cutBySearch = computed(() => {
    const hits = props.smartLimits?.search_max_hits ?? 0;
    const wanted = typedCap.value ?? props.smartLimits?.default ?? 0;
    return hits > 0 && wanted > hits ? hits : 0;
});
const formatNumber = (n: number) => n.toLocaleString('en-US');
</script>

<template>
    <div class="space-y-6">
        <div class="glass-panel p-5">
            <h3 class="mb-2 text-sm font-semibold text-white">App Settings</h3>
            <p class="text-dim mb-4 text-xs">Global application settings.</p>

            <div class="flex items-center justify-between">
                <div>
                    <label class="text-sm font-medium text-white"> Link Preview Metadata </label>
                    <p class="text-dim mt-0.5 text-xs">
                        Serve OpenGraph meta tags to social media crawlers for rich link previews
                        (Discord, Twitter, etc.)
                    </p>
                </div>
                <UiToggle v-model="serveOGMetadata" />
            </div>

            <div class="border-border mt-4 flex items-center justify-between border-t pt-4">
                <div>
                    <label class="text-sm font-medium text-white"> On-the-fly Transcoding </label>
                    <p class="text-dim mt-0.5 text-xs">
                        Convert the formats browsers can't play (AVI, MPEG-2, MKV, HEVC, WMV...)
                        while they are watched. Uses server CPU; when off, these scenes can only be
                        downloaded
                    </p>
                </div>
                <UiToggle v-model="transcodingEnabled" />
            </div>
        </div>

        <div class="glass-panel p-5">
            <h3 class="mb-2 text-sm font-semibold text-white">Smart Playlists</h3>
            <p class="text-dim mb-4 text-xs">
                Most videos a smart playlist lists, for every smart playlist on the server. A
                playlist's own limit can only be lower. Applied at once, no restart.
            </p>
            <div class="flex flex-wrap items-start justify-between gap-4">
                <div class="min-w-0 flex-1">
                    <label for="smart-max-items" class="text-sm font-medium text-white">
                        Maximum videos per smart playlist
                    </label>
                    <p class="text-dim mt-0.5 text-xs">
                        From {{ formatNumber(capBounds.min) }} to {{ formatNumber(capBounds.max) }}.
                        Empty: the server default
                        <span v-if="smartLimits" class="font-mono text-white/80">
                            ({{ formatNumber(smartLimits.default) }})
                        </span>
                        <span v-if="smartLimits" class="block">
                            Applied now:
                            <span class="font-mono text-white/80">
                                {{ formatNumber(smartLimits.max_items) }}
                            </span>
                        </span>
                    </p>
                    <p class="text-dim/80 mt-1.5 text-[11px] leading-snug">
                        Cost: a smart playlist runs its search each time it is opened (and once per
                        card in the playlist lists) and its page loads every video it lists. A few
                        thousand stay fast; tens of thousands make the playlist page slower to open
                        and heavier for the browser.
                    </p>
                    <p v-if="cutBySearch" class="mt-1.5 text-[11px] text-amber-400">
                        The search returns at most {{ formatNumber(cutBySearch) }} results (Settings
                        > App > Search): smart playlists stop there.
                    </p>
                    <p v-if="capOutOfRange" class="text-lava mt-1.5 text-[11px]">
                        Enter a number from {{ formatNumber(capBounds.min) }} to
                        {{ formatNumber(capBounds.max) }}.
                    </p>
                </div>
                <input
                    id="smart-max-items"
                    v-model="smartMaxItems"
                    type="number"
                    :min="capBounds.min"
                    :max="capBounds.max"
                    step="1"
                    :placeholder="smartLimits ? String(smartLimits.default) : 'Default'"
                    class="border-border bg-void/80 focus:border-lava/40 focus:ring-lava/20 w-32
                        rounded-lg border px-3 py-2 text-right font-mono text-sm text-white
                        placeholder-white/30 transition-all focus:ring-1 focus:outline-none"
                />
            </div>
        </div>

        <div class="glass-panel p-5">
            <h3 class="mb-2 text-sm font-semibold text-white">Mosaics</h3>
            <div class="flex flex-wrap items-start justify-between gap-4">
                <div class="min-w-0 flex-1">
                    <label for="mosaic-max" class="text-sm font-medium text-white">
                        Maximum mosaics per account
                    </label>
                    <p class="text-dim mt-0.5 text-xs">
                        From 1 to {{ formatNumber(mosaicBound) }}, or 0 for no limit. Empty: the
                        server default
                        <span v-if="mosaicLimits" class="font-mono text-white/80">
                            ({{ mosaicLimitText(mosaicLimits.default) }})
                        </span>
                        <span v-if="mosaicLimits" class="block">
                            Applied now:
                            <span class="font-mono text-white/80">
                                {{ mosaicLimitText(mosaicLimits.max_per_user) }}
                            </span>
                        </span>
                    </p>
                    <p v-if="mosaicOutOfRange" class="text-lava mt-1.5 text-[11px]">
                        Enter a number from 0 to {{ formatNumber(mosaicBound) }}.
                    </p>
                </div>
                <input
                    id="mosaic-max"
                    v-model="mosaicMax"
                    type="number"
                    min="0"
                    :max="mosaicBound"
                    step="1"
                    :placeholder="mosaicLimits ? String(mosaicLimits.default) : 'Default'"
                    class="border-border bg-void/80 focus:border-lava/40 focus:ring-lava/20 w-32
                        rounded-lg border px-3 py-2 text-right font-mono text-sm text-white
                        placeholder-white/30 transition-all focus:ring-1 focus:outline-none"
                />
            </div>
        </div>

        <SettingsAppTranscodeCache />
    </div>
</template>
