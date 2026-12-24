<script setup lang="ts">
import type { IntegrityMode } from '~/types/integrity';

// Quick / Full switch of the integrity checks (docs/INTEGRITY_CHECK.md)
const mode = defineModel<IntegrityMode>({ required: true });
</script>

<template>
    <UiSegmented
        v-model="mode"
        :options="INTEGRITY_MODES"
        label="Integrity check mode"
        :title="INTEGRITY_MODES.find((m) => m.value === mode)?.hint"
    />
</template>
