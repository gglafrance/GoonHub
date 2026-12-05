<script setup lang="ts">
// Quick selectors and search of the file tree.
import type { FileTreeFile } from '~/utils/torrentFileTree';

const props = defineProps<{
    files: FileTreeFile[];
    readonly: boolean;
}>();

const search = defineModel<string>('search', { required: true });
const selected = defineModel<Set<number>>('selected', { required: true });

const emit = defineEmits<{ expand: [open: boolean] }>();

const extensions = computed(() => extensionCounts(props.files));
const extOpen = ref(false);

function selectAll() {
    selected.value = selectWhere(props.files, () => true);
}
function selectNone() {
    selected.value = new Set();
}
function selectVideos() {
    selected.value = selectWhere(props.files, (f) => isVideoPath(f.path));
}
function selectImages() {
    selected.value = selectWhere(props.files, (f) => isImagePath(f.path));
}
function toggleExtension(ext: string) {
    const matching = selectWhere(props.files, (f) => fileExtension(f.path) === ext);
    const allIn = [...matching].every((i) => selected.value.has(i));
    const next = new Set(selected.value);
    for (const i of matching) {
        if (allIn) next.delete(i);
        else next.add(i);
    }
    selected.value = next;
}
const btn =
    'border-border text-muted hover:border-lava/30 hover:text-white rounded-md border px-2 py-1 text-[11px] transition-colors';
</script>

<template>
    <div class="flex flex-wrap items-center gap-1.5">
        <div class="relative min-w-40 flex-1">
            <Icon
                name="heroicons:magnifying-glass"
                size="12"
                class="text-dim absolute top-1/2 left-2 -translate-y-1/2"
            />
            <input
                v-model="search"
                type="search"
                placeholder="Search files"
                class="border-border bg-surface focus:border-lava/40 w-full rounded-md border py-1
                    pr-2 pl-6 text-xs text-white outline-none"
            />
        </div>
        <template v-if="!readonly">
            <button type="button" :class="btn" @click="selectAll">All</button>
            <button type="button" :class="btn" @click="selectNone">None</button>
            <button type="button" :class="btn" @click="selectVideos">Videos only</button>
            <button type="button" :class="btn" @click="selectImages">Images only</button>
            <div class="relative">
                <button type="button" :class="btn" @click="extOpen = !extOpen">
                    By extension
                    <Icon name="heroicons:chevron-down" size="10" />
                </button>
                <div
                    v-if="extOpen"
                    class="border-border bg-panel absolute right-0 z-20 mt-1 max-h-60 w-44
                        overflow-auto rounded-lg border p-1 shadow-xl"
                    @mouseleave="extOpen = false"
                >
                    <button
                        v-for="e in extensions"
                        :key="e.ext"
                        type="button"
                        class="hover:bg-elevated flex w-full items-center justify-between rounded
                            px-2 py-1 text-left text-[11px] text-white"
                        @click="toggleExtension(e.ext)"
                    >
                        <span>{{ e.ext ? `.${e.ext}` : '(none)' }}</span>
                        <span class="text-dim">{{ e.count }}</span>
                    </button>
                </div>
            </div>
        </template>
        <button type="button" :class="btn" title="Expand all" @click="emit('expand', true)">
            <Icon name="heroicons:arrows-pointing-out" size="12" />
        </button>
        <button type="button" :class="btn" title="Collapse all" @click="emit('expand', false)">
            <Icon name="heroicons:arrows-pointing-in" size="12" />
        </button>
    </div>
</template>
