<script setup lang="ts">
import type { PmvSource } from '~/types/pmv';
import type { PickedItem } from '~/utils/picker';

// Where the excerpts come from (docs/PMV.md "Sources"): a list, everything in it is mixed.
const model = defineModel<PmvSource[]>({ required: true });

type Kind = PmvSource['kind'];
const KINDS: { value: Kind; label: string; icon: string }[] = [
    { value: 'markers', label: 'Markers', icon: 'heroicons:bookmark' },
    { value: 'playlist', label: 'Playlist', icon: 'heroicons:queue-list' },
    { value: 'actor', label: 'Actor', icon: 'heroicons:user' },
    { value: 'tag', label: 'Tag', icon: 'heroicons:tag' },
    { value: 'picked', label: 'By hand', icon: 'heroicons:cursor-arrow-rays' },
];
/** Most sources of a PMV (the server refuses more). */
const MAX = 20;

const adding = ref<Kind | ''>(model.value.length ? '' : 'markers');
const picking = ref(false);
const full = computed(() => model.value.length >= MAX);

const add = (source: PmvSource) => {
    const key = JSON.stringify(source);
    if (!full.value && !model.value.some((s) => JSON.stringify(s) === key))
        model.value = [...model.value, source];
    adding.value = '';
};
const remove = (index: number) => {
    model.value = model.value.filter((_, i) => i !== index);
};
const open = (kind: Kind) => {
    if (kind === 'picked') picking.value = true;
    else adding.value = adding.value === kind ? '' : kind;
};
const onPicked = (items: PickedItem[]) => {
    picking.value = false;
    const scene_ids = items.flatMap((i) => (i.kind === 'scene' ? [i.scene.id] : []));
    const marker_ids = items.flatMap((i) => (i.kind === 'marker' ? [i.marker.id] : []));
    if (items.length) add({ kind: 'picked', scene_ids, marker_ids });
};
</script>

<template>
    <div class="space-y-3">
        <ul v-if="model.length" class="flex flex-wrap gap-2">
            <li
                v-for="(s, i) in model"
                :key="i"
                class="border-lava/30 bg-lava/10 flex max-w-full items-center gap-2 rounded-lg
                    border px-2.5 py-1.5 text-xs text-white"
            >
                <Icon
                    :name="KINDS.find((k) => k.value === s.kind)?.icon ?? 'heroicons:film'"
                    size="13"
                    class="text-lava shrink-0"
                />
                <span class="truncate">{{ describePmvSource(s) }}</span>
                <button
                    type="button"
                    class="text-dim hover:text-white"
                    aria-label="Remove"
                    @click="remove(i)"
                >
                    <Icon name="heroicons:x-mark" size="13" />
                </button>
            </li>
        </ul>
        <p v-else class="text-dim text-xs">Choose at least one source of excerpts.</p>

        <div class="flex flex-wrap gap-2">
            <button
                v-for="k in KINDS"
                :key="k.value"
                type="button"
                class="border-border bg-panel flex items-center gap-1.5 rounded-lg border px-3
                    py-1.5 text-xs transition-colors disabled:opacity-50"
                :class="
                    adding === k.value ? 'border-lava/40 text-lava' : 'text-dim hover:text-white'
                "
                :disabled="full"
                @click="open(k.value)"
            >
                <Icon :name="k.icon" size="13" />
                {{ k.label }}
            </button>
        </div>

        <PmvSourceMarkers v-if="adding === 'markers'" @add="add" />
        <PmvSourceSearch v-else-if="adding" :key="adding" :kind="adding" @add="add" />

        <PickerModal
            :visible="picking"
            multiple
            title="Choose videos and markers"
            confirm-label="Use"
            @picked="onPicked"
            @close="picking = false"
        />
    </div>
</template>
