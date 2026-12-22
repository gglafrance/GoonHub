<script setup lang="ts">
// Header strip of the trash: size of the whole trash, of the current filter, retention.
import type { TrashTotals } from '~/types/trash';

defineProps<{
    all: TrashTotals;
    filtered: TrashTotals;
    filterActive: boolean;
    retentionDays: number;
}>();

const emit = defineEmits<{ emptyTrash: [] }>();

const { formatSize } = useFormatter();

const videos = (n: number) => `${n.toLocaleString()} video${n === 1 ? '' : 's'}`;
</script>

<template>
    <div class="settings-panel flex flex-wrap items-center gap-x-8 gap-y-3 px-4 py-4 sm:px-5">
        <div>
            <p class="text-dim text-[13px]">In the trash</p>
            <p class="text-lg font-semibold text-white tabular-nums">{{ formatSize(all.size) }}</p>
            <p class="text-dim text-[13px]">{{ videos(all.count) }}</p>
        </div>
        <div v-if="filterActive">
            <p class="text-lava text-[13px]">Matching the filter</p>
            <p class="text-lg font-semibold text-white tabular-nums">
                {{ formatSize(filtered.size) }}
            </p>
            <p class="text-dim text-[13px]">{{ videos(filtered.count) }}</p>
        </div>
        <p class="text-dim min-w-0 flex-1 basis-64 text-[13px]">
            Deleted for good {{ retentionDays }} day{{ retentionDays === 1 ? '' : 's' }} after being
            trashed, or sooner for resolved duplicates with a scheduled deletion. Files in read-only
            folders are never deleted.
        </p>
        <button v-if="all.count > 0" class="settings-button-danger" @click="emit('emptyTrash')">
            <Icon name="heroicons:trash" size="16" />
            Empty the trash
        </button>
    </div>
</template>
