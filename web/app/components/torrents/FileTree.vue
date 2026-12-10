<script setup lang="ts">
// Reusable file tree of a torrent (Add dialog, Files tab): folders from the "/" paths, lazily
// expanded (the first level open), tri-state folder checkboxes, sizes and progress, quick
// selectors and a search. Only the rows in view are rendered (10 000+ files stay fast).
// Slot `badges` ({ file }) per file row: by default the annotations of the file; features add
// their own badges (link status...) through it.
import type { TorrentAnnotation } from '~/types/torrents';
import type { FileTreeFile, FileTreeFolder } from '~/utils/torrentFileTree';

const props = withDefaults(
    defineProps<{
        files: FileTreeFile[];
        readonly?: boolean;
        annotations?: Record<number, TorrentAnnotation[]>;
        /** Height of the scroll area */
        maxHeight?: string;
    }>(),
    { readonly: false, annotations: undefined, maxHeight: '60vh' },
);

const selected = defineModel<Set<number>>('selected', { default: () => new Set<number>() });

defineSlots<{
    badges?: (props: { file: FileTreeFile }) => unknown;
}>();

const ROW_HEIGHT = 30;
const tree = computed(() => buildFileTree(props.files));
const expanded = ref<Set<string>>(new Set());
const search = ref('');
watch(tree, (t) => (expanded.value = defaultExpanded(t)), { immediate: true });

const rows = computed(() => flattenTree(tree.value, expanded.value, search.value));
const scroller = ref<HTMLElement | null>(null);
const { start, end, offsetTop, totalHeight, reset } = useVirtualRows(
    scroller,
    () => rows.value.length,
    ROW_HEIGHT,
);
watch(search, () => reset());
const visible = computed(() => rows.value.slice(start.value, end.value));

function toggleExpand(folder: FileTreeFolder) {
    const next = new Set(expanded.value);
    if (next.has(folder.key)) next.delete(folder.key);
    else next.add(folder.key);
    expanded.value = next;
}

function toggleFolderSelection(folder: FileTreeFolder) {
    if (props.readonly) return;
    selected.value = toggleFolder(folder, selected.value);
}

function toggleFile(index: number) {
    if (props.readonly) return;
    const next = new Set(selected.value);
    if (next.has(index)) next.delete(index);
    else next.add(index);
    selected.value = next;
}

function expandAll(open: boolean) {
    if (!open) {
        expanded.value = new Set();
        return;
    }
    const keys = new Set<string>();
    const walk = (f: FileTreeFolder) => {
        for (const c of f.children) {
            if (c.kind === 'folder') {
                keys.add(c.key);
                walk(c);
            }
        }
    };
    walk(tree.value);
    expanded.value = keys;
}

const selectedCount = computed(() => selected.value.size);
const selectedSize = computed(() => {
    let total = 0;
    for (const f of props.files) if (selected.value.has(f.index)) total += f.size ?? 0;
    return total;
});
const hasSizes = computed(() => props.files.some((f) => f.size !== undefined));
const { formatSize } = useFormatter();
</script>

<template>
    <div class="flex flex-col gap-2">
        <TorrentsFiletreeToolbar
            v-model:search="search"
            v-model:selected="selected"
            :files="files"
            :readonly="readonly"
            @expand="expandAll"
        />
        <div
            ref="scroller"
            class="border-border bg-void/40 overflow-auto rounded-lg border"
            :style="{ maxHeight }"
        >
            <div :style="{ height: `${totalHeight}px`, position: 'relative' }">
                <div :style="{ transform: `translateY(${offsetTop}px)` }">
                    <TorrentsFiletreeRow
                        v-for="row in visible"
                        :key="row.node.key"
                        :row="row"
                        :height="ROW_HEIGHT"
                        :show-sizes="hasSizes"
                        :selected="selected"
                        :readonly="readonly"
                        :expanded="row.node.kind === 'folder' && expanded.has(row.node.key)"
                        :annotations="
                            row.node.kind === 'file'
                                ? annotations?.[row.node.file.index]
                                : undefined
                        "
                        @toggle-expand="toggleExpand"
                        @toggle-folder="toggleFolderSelection"
                        @toggle-file="toggleFile"
                    >
                        <template v-if="row.node.kind === 'file' && $slots.badges" #badges>
                            <slot name="badges" :file="row.node.file" />
                        </template>
                    </TorrentsFiletreeRow>
                </div>
            </div>
            <p v-if="rows.length === 0" class="text-dim py-6 text-center text-xs">
                {{ search ? 'No file matches the search' : 'No files' }}
            </p>
        </div>
        <p class="text-dim text-[11px]">
            {{ selectedCount }} of {{ files.length }} file{{
                files.length === 1 ? '' : 's'
            }}
            selected<span v-if="hasSizes"> ({{ formatSize(selectedSize) }})</span>
        </p>
    </div>
</template>
