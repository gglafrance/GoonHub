<script setup lang="ts">
import type { HiddenSegment } from '~/types/tracklist';

// Matches hidden from the tracklists, to restore them
const { listHidden, restoreSegments } = useApiTracklist();
const LIMIT = 20;
const page = ref(1);
const total = ref(0);
const rows = ref<HiddenSegment[]>([]);
const error = ref('');

const run = async (action: () => Promise<unknown>) => {
    error.value = '';
    try {
        await action();
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Request failed';
    }
};
const load = () =>
    run(async () => {
        const res = await listHidden(page.value, LIMIT);
        rows.value = res.data;
        total.value = res.pagination.total_items;
    });
const restore = (id: number) =>
    run(async () => {
        await restoreSegments([id]);
        if (rows.value.length === 1 && page.value > 1) page.value--;
        else await load();
    });

watch(page, load);
onMounted(load);
</script>

<template>
    <SettingsSection
        title="Hidden matches"
        description="Hidden from the watch page by someone. A new analysis does not bring them back."
    >
        <p v-if="error" class="text-lava px-5 py-3 text-[13px]" role="alert">{{ error }}</p>
        <p v-if="!rows.length" class="text-dim px-5 py-4 text-[13px]">Nothing is hidden.</p>
        <ul v-else class="divide-border divide-y text-[13px]">
            <li v-for="row in rows" :key="row.id" class="flex items-center gap-3 px-4 py-3 sm:px-5">
                <div class="min-w-0 flex-1 space-y-0.5">
                    <p v-for="side in [row.a, row.b]" :key="side.scene_id" class="flex gap-2">
                        <span class="text-dim shrink-0 tabular-nums">
                            {{ formatSegmentRange(side.start, side.end) }}
                        </span>
                        <NuxtLink
                            :to="sceneAtLink(side.scene_id, side.start)"
                            class="hover:text-lava truncate text-white/80 transition-colors"
                        >
                            {{ side.title }}
                        </NuxtLink>
                    </p>
                    <p class="text-dim text-[13px]">
                        <NuxtTime :datetime="row.hidden_at" relative />
                        <template v-if="row.hidden_by"> by {{ row.hidden_by }}</template>
                    </p>
                </div>
                <button class="settings-button h-8" @click="restore(row.id)">Restore</button>
            </li>
        </ul>
        <div v-if="total > LIMIT" class="px-4 py-2">
            <Pagination v-model="page" :total="total" :limit="LIMIT" />
        </div>
    </SettingsSection>
</template>
