<script setup lang="ts">
import type { PmvSource } from '~/types/pmv';

// "Make a PMV" link (docs/PMV.md): opens the creation page with a source. Hidden without
// pmv:use, or when the generator is off on this instance.
withDefaults(
    defineProps<{
        source: PmvSource;
        buttonClass?: string;
        /** Hide the label below the sm breakpoint */
        compactLabel?: boolean;
    }>(),
    { buttonClass: '', compactLabel: false },
);

const pmv = usePmvStore();
onMounted(() => {
    if (!pmv.config) void pmv.refresh();
});
</script>

<template>
    <NuxtLink
        v-if="pmv.available"
        :to="newPmvLocation(source)"
        :class="buttonClass"
        title="Make a music video cut on the beat from these"
        aria-label="Make a PMV"
    >
        <Icon name="heroicons:musical-note" size="14" />
        <span :class="{ 'hidden sm:inline': compactLabel }">Make a PMV</span>
    </NuxtLink>
</template>
