<script setup lang="ts">
import type { MarkerLabelWithUsage } from '~/types/markerLabel';
import type { Tag } from '~/types/tag';

// One label of Settings > Marker Labels: color, name (rename), usage, description and default
// tags (expanded on demand), delete.
defineProps<{
    label: MarkerLabelWithUsage;
    selected: boolean;
}>();

const emit = defineEmits<{
    select: [on: boolean];
    color: [color: string];
    renamed: [name: string];
    tags: [tags: Tag[]];
    mergeInto: [target: { id: number; name: string }];
    delete: [];
}>();

const expanded = ref(false);
</script>

<template>
    <div
        class="px-4 py-2 transition-colors hover:bg-white/2 sm:px-5"
        :class="selected ? 'bg-lava/5' : ''"
    >
        <div class="flex items-center gap-3">
            <input
                type="checkbox"
                :checked="selected"
                class="accent-lava h-4 w-4 rounded"
                :aria-label="`Select ${label.name}`"
                @change="emit('select', ($event.target as HTMLInputElement).checked)"
            />
            <SettingsTagsColorPicker :color="label.color" @select="(c) => emit('color', c)" />
            <SettingsMarkerLabelsNameEditor
                :label="label"
                @renamed="(name) => emit('renamed', name)"
                @merge-into="(target) => emit('mergeInto', target)"
            />
            <span
                class="text-dim shrink-0 text-[13px] tabular-nums max-sm:hidden"
                :title="`${plural(label.user_count, 'user')} use this label`"
                >{{ plural(label.marker_count, 'marker') }}</span
            >
            <button
                class="text-dim flex h-8 shrink-0 items-center gap-1 text-[13px] transition-colors
                    hover:text-white"
                :title="expanded ? 'Hide the default tags' : 'Default tags and description'"
                @click="expanded = !expanded"
            >
                <Icon name="heroicons:tag" size="14" />
                {{ label.default_tags.length }}
                <Icon
                    :name="expanded ? 'heroicons:chevron-up' : 'heroicons:chevron-down'"
                    size="14"
                />
            </button>
            <button
                class="text-dim -mr-1.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-md
                    transition-colors hover:bg-white/5 hover:text-red-400"
                title="Delete label"
                :aria-label="`Delete ${label.name}`"
                @click="emit('delete')"
            >
                <Icon name="heroicons:trash" size="16" />
            </button>
        </div>
        <div v-if="expanded" class="mt-2 mb-2 space-y-4 pl-7">
            <SettingsMarkerLabelsDescriptionEditor :label="label" />
            <SettingsMarkerLabelsDefaultTags
                :label="label"
                @updated="(tags) => emit('tags', tags)"
            />
        </div>
    </div>
</template>
