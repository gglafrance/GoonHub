<script setup lang="ts">
import type { MarkerLabel } from '~/types/markerLabel';

const props = defineProps<{
    label: MarkerLabel;
}>();

const emit = defineEmits<{
    renamed: [name: string];
    mergeInto: [target: MarkerLabel];
}>();

const { updateMarkerLabel } = useApiMarkerLabels();

const rename = (name: string): Promise<MarkerLabel> => updateMarkerLabel(props.label.id, { name });
</script>

<template>
    <SettingsInlineRename
        :name="label.name"
        noun="label"
        :maxlength="MARKER_LABEL_MAX"
        :rename="rename"
        @renamed="emit('renamed', $event.name)"
        @merge-into="emit('mergeInto', $event)"
    />
</template>
