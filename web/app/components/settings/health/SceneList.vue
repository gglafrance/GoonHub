<script setup lang="ts">
import type { HealthCategory, HealthSceneRow } from '~/types/libraryHealth';

const props = defineProps<{
    category: HealthCategory;
}>();

const emit = defineEmits<{
    close: [];
}>();

const { listScenes } = useApiLibraryHealth();
const { formatSize, formatDuration } = useFormatter();

const list = useHealthSceneList<HealthSceneRow>((p, limit) => listScenes(props.category, p, limit));
const { rows, total, load } = list;

const panelRef = ref<HTMLElement | null>(null);

const info = computed(() => healthCategoryInfo(props.category));

// The end of a path says more than its start (the storage root)
const tailOf = (path: string, max = 60): string =>
    path.length <= max ? path : `...${path.slice(-(max - 3))}`;

const codecs = (row: HealthSceneRow): string => {
    const container = row.stored_path.split('.').pop()?.toLowerCase() ?? '';
    return [container, row.video_codec, row.audio_codec].filter(Boolean).join(' / ');
};

const rowInfo = (row: HealthSceneRow): string => {
    if (row.detail) return row.detail;
    switch (props.category) {
        case 'unplayable':
            return codecs(row);
        case 'size_zero':
        case 'duration_zero':
        case 'corrupted':
            return [
                row.size ? formatSize(row.size) : '0 B',
                row.duration ? formatDuration(row.duration) : 'no duration',
            ].join(' / ');
        default:
            return [row.size ? formatSize(row.size) : '', codecs(row)].filter(Boolean).join(' / ');
    }
};

onMounted(async () => {
    await load();
    panelRef.value?.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
});

defineExpose({ reload: load });
</script>

<template>
    <div ref="panelRef" class="settings-panel p-5">
        <div class="mb-3 flex items-start justify-between gap-4">
            <div>
                <h3 class="text-[15px] font-semibold text-white">{{ info?.label }}</h3>
                <p class="text-dim mt-0.5 text-[13px]">
                    {{ total.toLocaleString() }} scenes &middot; {{ info?.description }}
                </p>
            </div>
            <button
                class="text-dim flex h-8 w-8 items-center justify-center rounded-md
                    transition-colors hover:bg-white/10 hover:text-white"
                title="Close"
                aria-label="Close"
                @click="emit('close')"
            >
                <Icon name="heroicons:x-mark" size="16" />
            </button>
        </div>

        <SettingsHealthPagedTable :list="list">
            <table class="w-full table-fixed text-left text-[13px]">
                <thead>
                    <tr class="text-dim border-border border-b text-xs">
                        <th class="w-[35%] pr-3 pb-2 font-medium">Scene</th>
                        <th class="w-[40%] pr-3 pb-2 font-medium">Path</th>
                        <th class="pb-2 font-medium">Info</th>
                    </tr>
                </thead>
                <tbody>
                    <tr
                        v-for="row in rows"
                        :key="row.id"
                        class="border-border/50 border-b last:border-0"
                    >
                        <td class="py-2 pr-3">
                            <NuxtLink
                                :to="`/watch/${row.id}`"
                                class="hover:text-lava block truncate text-white transition-colors"
                                :title="row.title"
                            >
                                {{ row.title || `Scene ${row.id}` }}
                            </NuxtLink>
                        </td>
                        <td class="py-2 pr-3">
                            <code
                                class="text-dim bg-void/50 block truncate rounded px-1.5 py-0.5
                                    text-[13px]"
                                :title="row.stored_path"
                            >
                                {{ tailOf(row.stored_path) }}
                            </code>
                        </td>
                        <td class="text-dim truncate py-2 text-[13px]" :title="rowInfo(row)">
                            {{ rowInfo(row) }}
                        </td>
                    </tr>
                </tbody>
            </table>
        </SettingsHealthPagedTable>
    </div>
</template>
