<script setup lang="ts">
import type { SceneListItem } from '~/types/scene';
import type { WidgetMarker } from '~/types/homepageMarkerWidgets';
import type { ShowcaseItem } from '~/types/profile';
import type { PickedItem } from '~/utils/picker';

// Editor of a showcase (favorite videos or favorite markers) in the profile editor's draft:
// the picked items in order (reorder, replace, remove) and the search picker to add some (up
// to the free slots) or replace one. Changes go to the draft (the block re-renders at once)
// and are saved with the profile. The Markers tab of the picker lists the markers the user
// sees on scenes still in the library: the showcase rule of the server.
const props = defineProps<{ kind: 'scenes' | 'markers' }>();
const editor = useProfileEditorContext();

const pickerOpen = ref(false);
// Slot being replaced (single select), null when adding
const replaceIndex = ref<number | null>(null);

const max = computed(() => editor.state.value.limits.max_showcase_items);
const scenes = computed(() => editor.draft.value.favorite_scenes);
const markers = computed(() => editor.draft.value.favorite_markers);

const sceneItem = (s: SceneListItem): ShowcaseItem => ({
    id: s.id,
    title: s.title || `Scene ${s.id}`,
    thumb: s.thumbnail_path ? `/thumbnails/${s.id}?size=sm` : null,
});
const markerItem = (m: WidgetMarker): ShowcaseItem => ({
    id: m.id,
    title: `${m.label || 'No label'} - ${m.scene_title}`,
    thumb: m.has_thumbnail ? markerThumbnailUrl(m.id, m.updated_at) : null,
});

const items = computed(() =>
    props.kind === 'scenes' ? scenes.value.map(sceneItem) : markers.value.map(markerItem),
);
const ids = computed(() => items.value.map((i) => i.id));
const free = computed(() => Math.max(0, max.value - items.value.length));
const exclude = computed(() =>
    props.kind === 'scenes' ? { scenes: ids.value } : { markers: ids.value },
);

function setScenes(next: SceneListItem[]) {
    editor.commit({ ...editor.draft.value, favorite_scenes: next.slice(0, max.value) });
}
function setMarkers(next: WidgetMarker[]) {
    editor.commit({ ...editor.draft.value, favorite_markers: next.slice(0, max.value) });
}

// Reorder or remove (the list emits the new order of ids)
function onChange(order: number[]) {
    if (props.kind === 'scenes') {
        setScenes(order.flatMap((id) => scenes.value.filter((s) => s.id === id)));
    } else {
        setMarkers(order.flatMap((id) => markers.value.filter((m) => m.id === id)));
    }
}

const openPicker = (index: number | null) => {
    replaceIndex.value = index;
    pickerOpen.value = true;
};

function onPicked(picked: PickedItem[]) {
    pickerOpen.value = false;
    const index = replaceIndex.value;
    if (props.kind === 'scenes') {
        const added = pickedScenes(picked);
        if (!added.length) return;
        if (index !== null) {
            const next = scenes.value.slice();
            next[index] = added[0]!;
            setScenes(next);
        } else setScenes([...scenes.value, ...added]);
    } else {
        const added = pickedMarkers(picked).map(widgetMarkerOf);
        if (!added.length) return;
        if (index !== null) {
            const next = markers.value.slice();
            next[index] = added[0]!;
            setMarkers(next);
        } else setMarkers([...markers.value, ...added]);
    }
}
</script>

<template>
    <div class="space-y-3">
        <ProfileEditShowcaseList
            :items="items"
            :max="max"
            @change="onChange"
            @replace="openPicker"
        />
        <button
            type="button"
            class="border-lava/30 bg-lava/10 hover:bg-lava/20 flex items-center gap-1.5 rounded-lg
                border px-3 py-1.5 text-xs font-medium text-white transition-colors
                disabled:opacity-40"
            :disabled="free === 0"
            @click="openPicker(null)"
        >
            <Icon name="heroicons:plus" size="13" class="text-lava" />
            {{ kind === 'scenes' ? 'Add favorite videos' : 'Add favorite markers' }}
            <span class="text-dim font-mono text-[10px]">{{ free }} free</span>
        </button>

        <PickerModal
            :visible="pickerOpen"
            :tabs="[kind]"
            :multiple="replaceIndex === null"
            :max="free"
            :exclude="exclude"
            :title="
                replaceIndex !== null
                    ? 'Replace a favorite'
                    : kind === 'scenes'
                      ? 'Add favorite videos'
                      : 'Add favorite markers'
            "
            :confirm-label="replaceIndex !== null ? 'Replace' : 'Add'"
            @picked="onPicked"
            @close="pickerOpen = false"
        />
    </div>
</template>
