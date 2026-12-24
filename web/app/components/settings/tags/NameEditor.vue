<script setup lang="ts">
import type { Tag } from '~/types/tag';

const props = defineProps<{
    tag: Tag;
}>();

const emit = defineEmits<{
    renamed: [tag: Tag];
    mergeInto: [target: Tag];
}>();

const { updateTag } = useApiTags();

const rename = (name: string): Promise<Tag> => updateTag(props.tag.id, { name });
const onRenamed = (saved: Tag) =>
    emit('renamed', { ...props.tag, name: saved.name, color: saved.color });
</script>

<template>
    <SettingsInlineRename
        :name="tag.name"
        noun="tag"
        :rename="rename"
        @renamed="onRenamed"
        @merge-into="emit('mergeInto', $event)"
    />
</template>
