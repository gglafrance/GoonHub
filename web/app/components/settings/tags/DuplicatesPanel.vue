<script setup lang="ts">
import type { TagDuplicateGroup } from '~/types/tag';

// Tags whose names only differ by case or spaces ("Cumshot" / "cumshot "), each group with a
// one-click merge (confirmed in the merge modal) into the tag with the most scenes.
defineProps<{
    groups: TagDuplicateGroup[];
}>();

const emit = defineEmits<{
    merge: [group: TagDuplicateGroup];
}>();
</script>

<template>
    <SettingsSection
        v-if="groups.length > 0"
        title="Possible duplicates"
        :description="`${plural(groups.length, 'group')} of tags that differ only by case or spaces`"
    >
        <div
            v-for="group in groups"
            :key="group.key"
            class="flex items-center gap-3 px-4 py-3 sm:px-5"
        >
            <div class="flex min-w-0 flex-1 flex-wrap items-center gap-1.5">
                <span
                    v-for="tag in group.tags"
                    :key="tag.id"
                    class="flex items-center gap-1.5 rounded-full border px-2 py-0.5 text-[13px]"
                    :class="
                        tag.id === group.suggested_target_id
                            ? 'border-lava/40 bg-lava/5 text-white'
                            : 'border-border text-muted'
                    "
                    :title="
                        tag.id === group.suggested_target_id
                            ? 'Kept by default (most scenes)'
                            : undefined
                    "
                >
                    <span class="h-2 w-2 rounded-full" :style="{ backgroundColor: tag.color }" />
                    <span class="whitespace-pre">{{ tag.name }}</span>
                    <span class="text-dim">{{ tag.scene_count }}</span>
                </span>
            </div>
            <button class="settings-button shrink-0" @click="emit('merge', group)">Merge</button>
        </div>
    </SettingsSection>
</template>
