<script setup lang="ts">
import type { Tag } from '~/types/tag';

// List of all tags: search, rename, color change, delete, and a selection to merge or delete
// several tags.
const props = defineProps<{
    tags: Tag[];
    loading: boolean;
}>();

const emit = defineEmits<{
    delete: [tag: Tag];
    color: [tag: Tag, color: string];
    merge: [ids: number[]];
    deleteMany: [ids: number[]];
    renamed: [tag: Tag];
    // rename refused because target already has the name: merge source into it instead
    mergeInto: [source: Tag, target: Tag];
}>();

const query = ref('');
const selected = ref<number[]>([]);

const visibleTags = computed(() => filterTagsByName(props.tags, query.value));
const allVisibleSelected = computed(
    () =>
        visibleTags.value.length > 0 &&
        visibleTags.value.every((t) => selected.value.includes(t.id)),
);

// drop selected tags that no longer exist (merged or deleted)
watch(
    () => props.tags,
    (tags) => {
        selected.value = selected.value.filter((id) => tags.some((t) => t.id === id));
    },
);

function toggleAllVisible() {
    const ids = visibleTags.value.map((t) => t.id);
    selected.value = allVisibleSelected.value
        ? selected.value.filter((id) => !ids.includes(id))
        : [...new Set([...selected.value, ...ids])];
}

function clearSelection() {
    selected.value = [];
}

defineExpose({ clearSelection });
</script>

<template>
    <SettingsSection
        title="All tags"
        :description="tags.length ? plural(tags.length, 'tag') : undefined"
        plain
    >
        <template v-if="tags.length > 0" #actions>
            <input
                v-model="query"
                type="search"
                placeholder="Filter tags"
                aria-label="Filter tags"
                class="settings-input w-56"
            />
        </template>

        <div
            v-if="selected.length > 0"
            class="border-lava/20 bg-lava/5 mb-3 flex flex-wrap items-center gap-3 rounded-lg border
                px-4 py-2.5"
        >
            <span class="text-[13px] text-white">{{ selected.length }} selected</span>
            <button
                class="text-dim text-[13px] transition-colors hover:text-white"
                @click="clearSelection"
            >
                Clear
            </button>
            <button
                class="settings-button-danger ml-auto"
                title="Remove the selected tags from their videos (the videos are kept)"
                @click="emit('deleteMany', [...selected])"
            >
                <Icon name="heroicons:trash" size="15" />
                Delete
            </button>
            <button class="settings-button-primary" @click="emit('merge', [...selected])">
                <Icon name="heroicons:arrows-pointing-in" size="15" />
                Merge into
            </button>
        </div>

        <div v-if="loading" class="settings-panel"><SettingsLoading :rows="5" /></div>

        <div v-else-if="tags.length === 0" class="settings-panel text-dim py-8 text-center text-sm">
            No tags yet
        </div>

        <div
            v-else-if="visibleTags.length === 0"
            class="settings-panel text-dim py-8 text-center text-sm"
        >
            No tag matches "{{ query }}".
        </div>

        <div v-else class="settings-panel divide-border divide-y overflow-visible">
            <label
                class="text-dim flex cursor-pointer items-center gap-3 px-4 py-2.5 text-[13px]
                    sm:px-5"
            >
                <input
                    type="checkbox"
                    :checked="allVisibleSelected"
                    class="accent-lava h-4 w-4 rounded"
                    @change="toggleAllVisible"
                />
                Select {{ query ? 'matching' : 'all' }}
            </label>
            <div
                v-for="tag in visibleTags"
                :key="tag.id"
                class="group flex items-center gap-3 px-4 py-2 transition-colors hover:bg-white/2
                    sm:px-5"
                :class="selected.includes(tag.id) ? 'bg-lava/5' : ''"
            >
                <input
                    v-model="selected"
                    type="checkbox"
                    :value="tag.id"
                    class="accent-lava h-4 w-4 rounded"
                    :aria-label="`Select ${tag.name}`"
                />
                <SettingsTagsColorPicker
                    :color="tag.color"
                    @select="(c) => emit('color', tag, c)"
                />
                <SettingsTagsNameEditor
                    :tag="tag"
                    @renamed="(t) => emit('renamed', t)"
                    @merge-into="(target) => emit('mergeInto', tag, target)"
                />
                <span class="text-dim shrink-0 text-[13px] tabular-nums">{{
                    plural(tag.scene_count, 'scene')
                }}</span>
                <button
                    class="text-dim -mr-1.5 flex h-8 w-8 shrink-0 items-center justify-center
                        rounded-md transition-colors hover:bg-white/5 hover:text-red-400"
                    title="Delete tag"
                    :aria-label="`Delete ${tag.name}`"
                    @click="emit('delete', tag)"
                >
                    <Icon name="heroicons:trash" size="16" />
                </button>
            </div>
        </div>
    </SettingsSection>
</template>
