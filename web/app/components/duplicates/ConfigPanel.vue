<script setup lang="ts">
import type { DuplicationConfig } from '~/types/duplicates';

// Settings of the duplicate detection, saved by the settings page.
const config = defineModel<DuplicationConfig>({ required: true });

type NumberKey = {
    [K in keyof DuplicationConfig]-?: DuplicationConfig[K] extends number ? K : never;
}[keyof DuplicationConfig];
interface Field {
    key: NumberKey;
    label: string;
    hint: string;
    min: number;
    max?: number;
    step?: number;
    unit?: string;
}

const MODES = [
    {
        value: 'audio_only',
        label: 'Sound',
        desc: 'The picture is only compared for silent videos. The default.',
    },
    {
        value: 'dual',
        label: 'Sound and picture',
        desc: 'Also finds copies whose sound was replaced. Longer to process.',
    },
] as const;

const AUDIO: Field[] = [
    {
        key: 'audio_density_threshold',
        label: 'Match density',
        hint: 'Share of the matching part that must be identical. Lower finds re-encoded and trimmed copies, with more false ones.',
        min: 0,
        max: 1,
        step: 0.05,
    },
    {
        key: 'audio_min_hashes',
        label: 'Shortest sound match',
        hint: 'Identical points needed. Lower finds shorter clips, with more false ones.',
        min: 1,
        unit: 'points',
    },
    {
        key: 'audio_min_span',
        label: 'Sound match spread over',
        hint: 'About 8 positions per second. 0 turns this check off.',
        min: 0,
        unit: 'pos.',
    },
    {
        key: 'audio_max_hash_occurrences',
        label: 'Ignore sounds found in more than',
        hint: 'Silence and intro music say nothing. Lower is faster and more precise.',
        min: 1,
        unit: 'videos',
    },
];
const VISUAL: Field[] = [
    {
        key: 'visual_hamming_max',
        label: 'Difference allowed between two frames',
        hint: 'Higher accepts re-encodes and other resolutions, lower only nearly identical frames.',
        min: 0,
        max: 32,
        unit: 'bits',
    },
    {
        key: 'visual_min_frames',
        label: 'Shortest picture match',
        hint: 'Similar frames needed. Lower finds shorter clips, with more false ones.',
        min: 1,
        unit: 'frames',
    },
    {
        key: 'visual_min_span',
        label: 'Picture match spread over',
        hint: 'Keeps a single still moment from counting as a copy. 0 turns this check off.',
        min: 0,
        unit: 'frames',
    },
];
</script>

<template>
    <div class="space-y-9">
        <SettingsSection>
            <SettingsChoice v-model="config.fingerprint_mode" label="Compare" :options="MODES" />
            <SettingsNumber
                v-model="config.delta_tolerance"
                label="Timing tolerance"
                hint="Higher accepts small timing differences: another frame rate, a light edit."
                :min="1"
            />
        </SettingsSection>
        <SettingsSection title="Sound">
            <SettingsNumber
                v-for="f in AUDIO"
                :key="f.key"
                v-model="config[f.key]"
                :label="f.label"
                :hint="f.hint"
                :min="f.min"
                :max="f.max"
                :step="f.step"
                :unit="f.unit"
            />
        </SettingsSection>
        <SettingsSection title="Picture">
            <SettingsNumber
                v-for="f in VISUAL"
                :key="f.key"
                v-model="config[f.key]"
                :label="f.label"
                :hint="f.hint"
                :min="f.min"
                :max="f.max"
                :unit="f.unit"
            />
        </SettingsSection>

        <DuplicatesConfigBestCriteria
            v-model="config.best_selection_criteria"
            :available="config.available_best_criteria"
        />
        <DuplicatesConfigDeletion
            v-model:enabled="config.delete_resolved_files"
            v-model:delay-hours="config.deletion_delay_hours"
        />
    </div>
</template>
