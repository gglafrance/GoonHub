<script setup lang="ts">
// One row of the file tree: a folder (chevron, tri-state checkbox, size) or a file (checkbox,
// size, progress, priority, badges).
import type { TorrentAnnotation } from '~/types/torrents';
import type { FileTreeFolder, FileTreeRow } from '~/utils/torrentFileTree';

const props = defineProps<{
    row: FileTreeRow;
    height: number;
    selected: Set<number>;
    readonly: boolean;
    expanded: boolean;
    annotations?: TorrentAnnotation[];
    showSizes: boolean;
}>();

const emit = defineEmits<{
    toggleExpand: [folder: FileTreeFolder];
    toggleFolder: [folder: FileTreeFolder];
    toggleFile: [index: number];
}>();

const { formatSize } = useFormatter();
// annotations with a scene (e.g. "In library") link to it
const canViewScenes = computed(() => hasMyPermission('scenes:view'));

const state = computed(() =>
    props.row.node.kind === 'folder'
        ? folderState(props.row.node, props.selected)
        : props.selected.has(props.row.node.file.index)
          ? 'all'
          : 'none',
);

const size = computed(() =>
    !props.showSizes
        ? undefined
        : props.row.node.kind === 'folder'
          ? props.row.node.size
          : props.row.node.file.size,
);
const progress = computed(() => {
    const n = props.row.node;
    if (n.kind === 'folder') return n.size > 0 ? n.done / n.size : undefined;
    return n.file.progress;
});
const priorityLabel = computed(() => {
    if (props.row.node.kind !== 'file') return '';
    switch (props.row.node.file.priority) {
        case 0:
            return 'Skip';
        case 6:
            return 'High';
        case 7:
            return 'Max';
        default:
            return '';
    }
});

function onCheck() {
    const n = props.row.node;
    if (n.kind === 'folder') emit('toggleFolder', n);
    else emit('toggleFile', n.file.index);
}
</script>

<template>
    <div
        class="hover:bg-panel/60 flex items-center gap-1.5 pr-2 text-xs"
        :style="{ height: `${height}px`, paddingLeft: `${8 + row.depth * 16}px` }"
    >
        <button
            v-if="row.node.kind === 'folder'"
            type="button"
            class="text-dim flex h-5 w-5 shrink-0 items-center justify-center hover:text-white"
            :aria-label="expanded ? 'Collapse folder' : 'Expand folder'"
            @click="emit('toggleExpand', row.node)"
        >
            <Icon
                :name="expanded ? 'heroicons:chevron-down' : 'heroicons:chevron-right'"
                size="12"
            />
        </button>
        <span v-else class="w-5 shrink-0" />
        <input
            type="checkbox"
            class="accent-lava h-3.5 w-3.5 shrink-0"
            :checked="state === 'all'"
            :indeterminate="state === 'some'"
            :disabled="readonly"
            :aria-label="`Select ${row.node.name}`"
            @change="onCheck"
        />
        <Icon
            :name="row.node.kind === 'folder' ? 'heroicons:folder' : 'heroicons:document'"
            size="13"
            class="text-dim shrink-0"
        />
        <span
            class="min-w-0 flex-1 truncate"
            :class="state === 'none' && !readonly ? 'text-dim' : 'text-fg'"
            :title="row.node.kind === 'file' ? row.node.file.path : row.node.key"
            @click="row.node.kind === 'folder' && emit('toggleExpand', row.node)"
        >
            {{ row.node.name }}
            <span v-if="row.node.kind === 'folder'" class="text-dim">
                ({{ row.node.fileIndexes.length }})
            </span>
        </span>
        <span class="hidden shrink-0 items-center gap-1 sm:flex">
            <slot name="badges">
                <template v-for="(a, i) in annotations ?? []" :key="i">
                    <NuxtLink
                        v-if="a.scene_id && canViewScenes"
                        :to="`/watch/${a.scene_id}`"
                        target="_blank"
                        class="rounded-full border px-1.5 py-px text-[10px] hover:underline"
                        :class="annotationToneClasses(a.tone)"
                        :title="`${a.detail || a.label} (open the scene)`"
                    >
                        {{ a.label }}
                    </NuxtLink>
                    <span
                        v-else
                        class="rounded-full border px-1.5 py-px text-[10px]"
                        :class="annotationToneClasses(a.tone)"
                        :title="a.detail || a.label"
                    >
                        {{ a.label }}
                    </span>
                </template>
            </slot>
        </span>
        <span
            v-if="priorityLabel"
            class="text-dim shrink-0 rounded border border-white/10 px-1 text-[10px]"
        >
            {{ priorityLabel }}
        </span>
        <span v-if="progress !== undefined" class="hidden w-16 shrink-0 sm:block">
            <span class="bg-border block h-1 overflow-hidden rounded-full">
                <span
                    class="block h-full rounded-full"
                    :class="progress >= 1 ? 'bg-emerald' : 'bg-lava'"
                    :style="{ width: `${Math.round(progress * 100)}%` }"
                />
            </span>
        </span>
        <span v-if="size !== undefined" class="text-dim w-16 shrink-0 text-right tabular-nums">
            {{ formatSize(size) }}
        </span>
    </div>
</template>
