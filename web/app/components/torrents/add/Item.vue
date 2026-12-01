<script setup lang="ts">
// One inspected torrent of the Add dialog: what it is, its badges, and its file selection.
import type { TorrentAnnotation } from '~/types/torrents';
import type { TorrentAddEntry } from '~/utils/torrentAdd';

const entry = defineModel<TorrentAddEntry>('entry', { required: true });
const emit = defineEmits<{ remove: [] }>();

const { formatSize } = useFormatter();
const item = computed(() => entry.value.item);
const open = ref(false);

const selected = computed({
    get: () => entry.value.selected,
    set: (v: Set<number>) => (entry.value = { ...entry.value, selected: v }),
});
const include = computed({
    get: () => entry.value.include,
    set: (v: boolean) => (entry.value = { ...entry.value, include: v }),
});
const usable = computed(() => !item.value.error && !item.value.already_in_client);

// A torrent annotation listing file indexes (library_summary: files already in the library)
// skips them, or selects them again once none is selected
function toggleSummary(a: TorrentAnnotation) {
    const indexes = annotationIndexes(a);
    selected.value = toggleIndexes(selected.value, indexes, noneSelected(selected.value, indexes));
}
</script>

<template>
    <div class="border-border bg-surface/40 rounded-lg border p-3">
        <div class="flex items-start gap-2">
            <input
                v-model="include"
                type="checkbox"
                class="accent-lava mt-0.5 h-4 w-4 shrink-0"
                :disabled="!usable"
                :aria-label="`Add ${item.name ?? item.filename}`"
            />
            <div class="min-w-0 flex-1">
                <p class="truncate text-xs font-medium text-white" :title="item.name">
                    {{ item.name || item.filename || item.magnet }}
                </p>
                <p class="text-dim mt-0.5 flex flex-wrap gap-x-2 text-[10px]">
                    <span v-if="item.torrent_id" class="font-mono">{{
                        item.torrent_id.slice(0, 12)
                    }}</span>
                    <span v-if="item.total_size !== undefined">{{
                        formatSize(item.total_size)
                    }}</span>
                    <span v-if="item.source === 'file'">{{ item.file_count }} files</span>
                    <span v-if="item.version === 2">v2</span>
                    <span v-else-if="item.version === 3">hybrid</span>
                    <span v-if="item.private" class="text-amber-400">private</span>
                    <span v-if="item.tracker_host">{{ item.tracker_host }}</span>
                    <span v-if="item.source === 'magnet'">
                        magnet: files can be chosen once the metadata is received
                    </span>
                </p>
                <p v-if="item.error" class="text-lava mt-1 text-[11px]">{{ item.error }}</p>
                <p v-if="item.already_in_client" class="mt-1 text-[11px] text-amber-400">
                    Already in qBittorrent
                    <NuxtLink
                        v-if="item.existing_id"
                        :to="`/torrents/${item.existing_id}`"
                        class="text-lava hover:underline"
                    >
                        open it
                    </NuxtLink>
                </p>
                <div
                    v-if="item.annotations?.torrent?.length"
                    class="mt-1 flex flex-wrap items-center gap-1"
                >
                    <template v-for="(a, i) in item.annotations.torrent" :key="i">
                        <span
                            class="rounded-full border px-1.5 py-px text-[10px]"
                            :class="annotationToneClasses(a.tone)"
                            :title="a.detail || a.label"
                        >
                            {{ a.label }}
                        </span>
                        <button
                            v-if="usable && item.source === 'file' && isSkippableSummary(a)"
                            type="button"
                            class="text-lava text-[10px] hover:underline"
                            @click="toggleSummary(a)"
                        >
                            {{
                                noneSelected(entry.selected, annotationIndexes(a))
                                    ? 'Select them again'
                                    : 'Skip files I already have'
                            }}
                        </button>
                    </template>
                </div>
            </div>
            <button
                v-if="item.source === 'file' && usable"
                type="button"
                class="text-dim shrink-0 text-[11px] hover:text-white"
                @click="open = !open"
            >
                {{ entry.selected.size }}/{{ item.files.length }} files
                <Icon :name="open ? 'heroicons:chevron-up' : 'heroicons:chevron-down'" size="10" />
            </button>
            <button
                type="button"
                class="text-dim hover:text-lava shrink-0"
                aria-label="Remove from the list"
                @click="emit('remove')"
            >
                <Icon name="heroicons:x-mark" size="14" />
            </button>
        </div>
        <TorrentsFileTree
            v-if="open && item.source === 'file'"
            v-model:selected="selected"
            class="mt-2"
            :files="item.files"
            :annotations="item.annotations?.files"
            max-height="45vh"
        />
    </div>
</template>
