<script setup lang="ts">
import type { ProcessingConfig } from '~/types/jobs';

const { fetchProcessingConfig, updateProcessingConfig } = useApi();

const { form, loadError } = useSettingsObject<ProcessingConfig>({
    load: async () => {
        const c: ProcessingConfig = await fetchProcessingConfig();
        return {
            max_frame_dimension_sm: c.max_frame_dimension_sm,
            max_frame_dimension_lg: c.max_frame_dimension_lg,
            frame_quality_sm: c.frame_quality_sm,
            frame_quality_lg: c.frame_quality_lg,
            frame_quality_sprites: c.frame_quality_sprites,
            sprites_concurrency: c.sprites_concurrency,
            marker_thumbnail_type: c.marker_thumbnail_type || 'static',
            marker_animated_duration: c.marker_animated_duration || 10,
            scene_preview_enabled: c.scene_preview_enabled ?? false,
            scene_preview_segments: c.scene_preview_segments || 12,
            scene_preview_segment_duration: c.scene_preview_segment_duration || 1.0,
            marker_preview_crf: c.marker_preview_crf || 32,
            scene_preview_crf: c.scene_preview_crf || 27,
        };
    },
    save: async (value) => {
        await updateProcessingConfig(value);
        return value;
    },
});

const sizes = (list: number[], current: number) =>
    // A size set in the config file stays offered
    [...new Set([...list, current])]
        .sort((a, b) => a - b)
        .map((value) => ({ value, label: `${value} px` }));
const smallSizes = computed(() =>
    sizes([160, 240, 320, 480], form.value?.max_frame_dimension_sm ?? 320),
);
const largeSizes = computed(() =>
    sizes([640, 720, 960, 1280, 1920], form.value?.max_frame_dimension_lg ?? 1280),
);
const markerTypes = [
    { value: 'static', label: 'Image' },
    { value: 'animated', label: 'Clip' },
];

function crfName(crf: number): string {
    if (crf <= 19) return 'excellent';
    if (crf <= 22) return 'very high';
    if (crf <= 25) return 'high';
    if (crf <= 28) return 'good';
    if (crf <= 32) return 'medium';
    if (crf <= 36) return 'low';
    return 'very low';
}
const crfHint = (crf: number, usual: number) =>
    `Quality: ${crfName(crf)}. Higher values make smaller files (CRF, ${usual} by default).`;
</script>

<template>
    <SettingsNotice v-if="loadError" tone="error" :message="loadError" />
    <SettingsLoading v-else-if="!form" :rows="6" />
    <div v-else class="space-y-9">
        <SettingsSection title="Thumbnails">
            <SettingsSelect
                v-model="form.max_frame_dimension_sm"
                label="Small thumbnail size"
                hint="Longest side, in the lists."
                :options="smallSizes"
            />
            <SettingsRange
                v-model="form.frame_quality_sm"
                label="Small thumbnail quality"
                :min="1"
                :max="100"
            />
            <SettingsSelect
                v-model="form.max_frame_dimension_lg"
                label="Large thumbnail size"
                hint="Longest side, on the page of the video."
                :options="largeSizes"
            />
            <SettingsRange
                v-model="form.frame_quality_lg"
                label="Large thumbnail quality"
                :min="1"
                :max="100"
            />
        </SettingsSection>

        <SettingsSection
            title="Sprites"
            description="The small images of the thumbnail strip and of the progress bar."
        >
            <SettingsRange
                v-model="form.frame_quality_sprites"
                label="Sprite quality"
                hint="Lower saves disk space."
                :min="1"
                :max="100"
            />
            <SettingsNumber
                v-model="form.sprites_concurrency"
                label="Processes per video"
                hint="How many ffmpeg read a video at once. 0 follows the number of cores."
                :min="0"
                :max="64"
            />
        </SettingsSection>

        <SettingsSection title="Markers">
            <SettingsChoice
                v-model="form.marker_thumbnail_type"
                label="Marker thumbnails"
                :options="markerTypes"
            />
            <template v-if="form.marker_thumbnail_type === 'animated'">
                <SettingsNumber
                    v-model="form.marker_animated_duration"
                    label="Marker clip length"
                    :min="3"
                    :max="15"
                    unit="s"
                />
                <SettingsRange
                    v-model="form.marker_preview_crf"
                    label="Marker clip compression"
                    :hint="crfHint(form.marker_preview_crf, 32)"
                    :min="18"
                    :max="40"
                />
            </template>
        </SettingsSection>

        <SettingsSection title="Hover previews">
            <SettingsSwitch
                v-model="form.scene_preview_enabled"
                label="Make hover previews"
                hint="Short clips of the video, played when the mouse is over its card."
            />
            <template v-if="form.scene_preview_enabled">
                <SettingsNumber
                    v-model="form.scene_preview_segments"
                    label="Clips per preview"
                    hint="Taken all along the video."
                    :min="2"
                    :max="24"
                />
                <SettingsNumber
                    v-model="form.scene_preview_segment_duration"
                    label="Preview clip length"
                    :min="0.75"
                    :max="30"
                    :step="0.25"
                    unit="s"
                />
                <SettingsRange
                    v-model="form.scene_preview_crf"
                    label="Preview compression"
                    :hint="crfHint(form.scene_preview_crf, 27)"
                    :min="18"
                    :max="40"
                />
            </template>
        </SettingsSection>
    </div>
</template>
