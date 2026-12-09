<script setup lang="ts">
import type { MosaicSource } from '~/utils/mosaic';

// "Open in mosaic" link (docs/MOSAIC.md) for a set of scenes or markers: a selection, a
// playlist, a marker label. Only the first MOSAIC_MAX_TILES are taken. Hidden without
// mosaic:use or without anything to play.
const props = withDefaults(
    defineProps<{
        sources: readonly MosaicSource[];
        label?: string;
        /** Classes of the link (the caller's button style) */
        buttonClass?: string;
        /** Hide the label below the sm breakpoint */
        compactLabel?: boolean;
    }>(),
    { label: 'Mosaic', buttonClass: '', compactLabel: false },
);

const perms = useMyPermissions();
const canUse = computed(() => perms.has('mosaic:use'));
const to = computed(() => mosaicLocation(props.sources));
const title = computed(() =>
    props.sources.length > MOSAIC_MAX_TILES
        ? `Play the first ${MOSAIC_MAX_TILES} at once in the mosaic`
        : 'Play them at once in the mosaic',
);
</script>

<template>
    <NuxtLink
        v-if="canUse && sources.length > 0"
        :to="to"
        :class="buttonClass"
        :title="title"
        :aria-label="title"
    >
        <Icon name="heroicons:squares-2x2" size="14" />
        <span :class="{ 'hidden sm:inline': compactLabel }">{{ label }}</span>
    </NuxtLink>
</template>
