<script setup lang="ts">
// A group of switches and numbers of the torrent operations.
import type { TorrentOpsConfig } from '~/types/torrentOps';

type NumberKey = {
    [K in keyof TorrentOpsConfig]: TorrentOpsConfig[K] extends number ? K : never;
}[keyof TorrentOpsConfig];
type BoolKey = {
    [K in keyof TorrentOpsConfig]: TorrentOpsConfig[K] extends boolean ? K : never;
}[keyof TorrentOpsConfig];

const form = defineModel<TorrentOpsConfig>({ required: true });
defineProps<{
    section: {
        title: string;
        description: string;
        toggles: { key: BoolKey; label: string }[];
        numbers: {
            key: NumberKey;
            label: string;
            hint?: string;
            unit?: string;
            min: number;
            max: number;
            needs?: BoolKey;
        }[];
    };
}>();
</script>

<template>
    <SettingsSection :title="section.title" :description="section.description">
        <SettingsSwitch
            v-for="t in section.toggles"
            :key="t.key"
            v-model="form[t.key]"
            :label="t.label"
        />
        <SettingsNumber
            v-for="n in section.numbers"
            :key="n.key"
            v-model="form[n.key]"
            :label="n.label"
            :hint="n.hint"
            :unit="n.unit"
            :min="n.min"
            :max="n.max"
            :disabled="!!n.needs && !form[n.needs]"
        />
    </SettingsSection>
</template>
