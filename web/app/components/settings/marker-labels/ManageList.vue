<script setup lang="ts">
import type { MarkerLabelWithUsage } from '~/types/markerLabel';
import type { Tag } from '~/types/tag';

// List of the marker labels: search, rename, recolor, description, default tags, delete, and a
// selection to merge or delete several labels.
const props = defineProps<{
    labels: MarkerLabelWithUsage[];
    loading: boolean;
}>();

const emit = defineEmits<{
    color: [label: MarkerLabelWithUsage, color: string];
    renamed: [label: MarkerLabelWithUsage, name: string];
    tags: [label: MarkerLabelWithUsage, tags: Tag[]];
    merge: [ids: number[]];
    // rename refused because target already has the name: merge source into it instead
    mergeInto: [source: MarkerLabelWithUsage, target: { id: number; name: string }];
    delete: [ids: number[]];
}>();

const query = ref('');
const selected = ref<number[]>([]);

const visible = computed(() => filterTagsByName(props.labels, query.value));
const allVisibleSelected = computed(
    () => visible.value.length > 0 && visible.value.every((l) => selected.value.includes(l.id)),
);

// drop selected labels that no longer exist (merged or deleted)
watch(
    () => props.labels,
    (labels) => {
        selected.value = selected.value.filter((id) => labels.some((l) => l.id === id));
    },
);

function toggleAllVisible() {
    const ids = visible.value.map((l) => l.id);
    selected.value = allVisibleSelected.value
        ? selected.value.filter((id) => !ids.includes(id))
        : [...new Set([...selected.value, ...ids])];
}

function toggle(id: number, on: boolean) {
    selected.value = on
        ? [...new Set([...selected.value, id])]
        : selected.value.filter((s) => s !== id);
}

function clearSelection() {
    selected.value = [];
}

defineExpose({ clearSelection });
</script>

<template>
    <SettingsSection
        title="All labels"
        :description="labels.length ? plural(labels.length, 'label') : undefined"
        plain
    >
        <template v-if="labels.length > 0" #actions>
            <input
                v-model="query"
                type="search"
                placeholder="Filter labels"
                aria-label="Filter labels"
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
                title="Delete the selected labels (their markers are kept, without label)"
                @click="emit('delete', [...selected])"
            >
                <Icon name="heroicons:trash" size="15" />
                Delete
            </button>
            <button
                v-if="selected.length > 1"
                class="settings-button-primary"
                @click="emit('merge', [...selected])"
            >
                <Icon name="heroicons:arrows-pointing-in" size="15" />
                Merge
            </button>
        </div>

        <div v-if="loading" class="settings-panel"><SettingsLoading :rows="5" /></div>

        <div
            v-else-if="labels.length === 0"
            class="settings-panel text-dim py-8 text-center text-sm"
        >
            No marker labels yet.
        </div>

        <div
            v-else-if="visible.length === 0"
            class="settings-panel text-dim py-8 text-center text-sm"
        >
            No label matches "{{ query }}".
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
            <SettingsMarkerLabelsRow
                v-for="label in visible"
                :key="label.id"
                :label="label"
                :selected="selected.includes(label.id)"
                @select="(on) => toggle(label.id, on)"
                @color="(c) => emit('color', label, c)"
                @renamed="(name) => emit('renamed', label, name)"
                @tags="(tags) => emit('tags', label, tags)"
                @merge-into="(target) => emit('mergeInto', label, target)"
                @delete="emit('delete', [label.id])"
            />
        </div>
    </SettingsSection>
</template>
