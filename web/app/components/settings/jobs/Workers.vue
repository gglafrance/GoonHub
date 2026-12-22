<script setup lang="ts">
import type { PoolConfig } from '~/types/jobs';

const { fetchPoolConfig, updatePoolConfig } = useApi();
const { phaseLabel } = useJobFormatting();

type PoolKey = Exclude<keyof PoolConfig, 'duplication_enabled'>;
const POOLS: { key: PoolKey; phase: string; hint?: string }[] = [
    { key: 'metadata_workers', phase: 'metadata' },
    { key: 'thumbnail_workers', phase: 'thumbnail' },
    { key: 'sprites_workers', phase: 'sprites' },
    { key: 'animated_thumbnails_workers', phase: 'animated_thumbnails' },
    { key: 'fingerprint_workers', phase: 'fingerprint' },
    // docs/INTEGRITY_CHECK.md
    {
        key: 'integrity_workers',
        phase: 'integrity',
        hint: 'Finds the corrupt files. Each check uses 2 threads and only reads the file.',
    },
];

const { form, loadError } = useSettingsObject<PoolConfig>({
    load: async () => {
        const config: PoolConfig = await fetchPoolConfig();
        return { ...config, integrity_workers: config.integrity_workers || 1 };
    },
    save: async (value) => {
        const { duplication_enabled: _, ...pools } = value;
        await updatePoolConfig(pools);
        return value;
    },
});

// Fingerprints are only made with the duplicate detection
const shown = computed(() =>
    POOLS.filter((p) => p.phase !== 'fingerprint' || form.value?.duplication_enabled),
);
</script>

<template>
    <SettingsNotice v-if="loadError" tone="error" :message="loadError" />
    <SettingsLoading v-else-if="!form" :rows="5" />
    <SettingsSection v-else>
        <SettingsNumber
            v-for="pool in shown"
            :key="pool.key"
            v-model="form[pool.key]"
            :label="phaseLabel(pool.phase)"
            :hint="pool.hint ?? JOB_PHASE_HINTS[pool.phase]"
            :min="1"
            :max="10"
            unit="jobs"
        />
    </SettingsSection>
</template>
