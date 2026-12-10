<script setup lang="ts">
import type { IntegrityFilter, IntegrityItem, IntegrityMode } from '~/types/integrity';

// Scenes of one integrity filter, paginated, with re-check actions (integrity:run). The error
// details are omitted by the API without files:view_technical.
const props = defineProps<{
    filter: IntegrityFilter;
    canRun: boolean;
}>();

const emit = defineEmits<{
    queued: [message: string];
    failed: [error: unknown];
}>();

const PAGE_SIZE = 25;

const { listScenes, checkScene, runChecks } = useApiIntegrity();

const loading = ref(false);
const error = ref('');
const rows = ref<IntegrityItem[]>([]);
const page = ref(1);
const total = ref(0);
const totalPages = ref(0);
const query = ref('');
const selected = ref<Set<number>>(new Set());
const expanded = ref<number | null>(null);
const busyId = ref<number | null>(null);
const bulkMode = ref<IntegrityMode>('quick');
const bulkBusy = ref(false);

const load = async () => {
    loading.value = true;
    error.value = '';
    try {
        const data = await listScenes(props.filter, query.value, page.value, PAGE_SIZE);
        rows.value = data.data;
        total.value = data.pagination.total_items;
        totalPages.value = data.pagination.total_pages;
        if (page.value > 1 && page.value > totalPages.value) {
            page.value = Math.max(1, totalPages.value);
            await load();
        }
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to load scenes';
    } finally {
        loading.value = false;
    }
};

const goTo = (p: number) => {
    page.value = p;
    load();
};

let searchTimer: ReturnType<typeof setTimeout> | null = null;
watch(query, () => {
    if (searchTimer) clearTimeout(searchTimer);
    searchTimer = setTimeout(() => {
        page.value = 1;
        load();
    }, 300);
});

watch(
    () => props.filter,
    () => {
        page.value = 1;
        selected.value = new Set();
        load();
    },
);

const recheck = async (row: IntegrityItem, mode: IntegrityMode) => {
    busyId.value = row.scene_id;
    try {
        await checkScene(row.scene_id, mode);
        emit('queued', `${mode === 'full' ? 'Full' : 'Quick'} check queued for "${row.title}"`);
    } catch (e: unknown) {
        emit('failed', e);
    } finally {
        busyId.value = null;
    }
};

const recheckSelected = async () => {
    if (selected.value.size === 0) return;
    bulkBusy.value = true;
    try {
        const res = await runChecks({
            mode: bulkMode.value,
            scope: 'all',
            scene_ids: [...selected.value],
        });
        selected.value = new Set();
        emit('queued', integrityRunMessage(res));
    } catch (e: unknown) {
        emit('failed', e);
    } finally {
        bulkBusy.value = false;
    }
};

const allSelected = computed(
    () => rows.value.length > 0 && rows.value.every((r) => selected.value.has(r.scene_id)),
);
const togglePage = () => {
    const next = new Set(selected.value);
    for (const r of rows.value) {
        if (allSelected.value) next.delete(r.scene_id);
        else next.add(r.scene_id);
    }
    selected.value = next;
};

onMounted(load);
onUnmounted(() => {
    if (searchTimer) clearTimeout(searchTimer);
});

defineExpose({ reload: load });
</script>

<template>
    <div>
        <div class="mb-3 flex flex-wrap items-center gap-2">
            <div class="relative min-w-40 flex-1">
                <Icon
                    name="heroicons:magnifying-glass"
                    size="13"
                    class="text-dim absolute top-1/2 left-2.5 -translate-y-1/2"
                />
                <input
                    v-model="query"
                    type="search"
                    placeholder="Filter by title"
                    aria-label="Filter by title"
                    class="border-border bg-surface w-full rounded-lg border py-1.5 pr-2 pl-8
                        text-[11px] text-white placeholder:text-white/30 focus:border-white/20
                        focus:outline-none"
                />
            </div>
            <span class="text-dim text-[11px]">{{ total.toLocaleString() }} scenes</span>
            <template v-if="canRun && selected.size > 0">
                <SettingsHealthIntegrityModeToggle v-model="bulkMode" />
                <button
                    :disabled="bulkBusy"
                    class="border-lava/30 bg-lava/10 text-lava hover:bg-lava/20 rounded-lg border
                        px-2.5 py-1 text-[11px] font-medium transition-colors disabled:opacity-50"
                    @click="recheckSelected"
                >
                    {{ bulkBusy ? 'Queuing...' : `Re-check ${selected.size}` }}
                </button>
                <button
                    class="text-dim text-[11px] transition-colors hover:text-white"
                    @click="selected = new Set()"
                >
                    Clear
                </button>
            </template>
        </div>

        <div v-if="error" class="text-lava py-4 text-center text-xs">{{ error }}</div>
        <div v-else-if="loading && rows.length === 0" class="text-dim py-6 text-center text-xs">
            Loading...
        </div>
        <div v-else-if="rows.length === 0" class="text-dim py-6 text-center text-xs">No scenes</div>
        <div v-else class="overflow-x-auto" :class="{ 'opacity-60': loading }">
            <table class="w-full min-w-[560px] table-fixed text-left text-xs">
                <thead>
                    <tr class="text-dim border-border border-b text-[10px] uppercase">
                        <th v-if="canRun" class="w-7 pb-2">
                            <input
                                type="checkbox"
                                class="accent-lava h-3 w-3 cursor-pointer"
                                :checked="allSelected"
                                aria-label="Select the page"
                                @change="togglePage"
                            />
                        </th>
                        <th class="w-[34%] pr-3 pb-2 font-medium">Scene</th>
                        <th class="w-28 pr-3 pb-2 font-medium">Status</th>
                        <th class="pr-3 pb-2 font-medium">Detail</th>
                        <th class="w-24 pr-3 pb-2 font-medium">Checked</th>
                        <th v-if="canRun" class="w-24 pb-2 text-right font-medium">Re-check</th>
                    </tr>
                </thead>
                <tbody>
                    <template v-for="row in rows" :key="row.scene_id">
                        <SettingsHealthIntegrityRow
                            :row="row"
                            :can-run="canRun"
                            :selected="selected.has(row.scene_id)"
                            :expanded="expanded === row.scene_id"
                            :busy="busyId === row.scene_id"
                            @toggle-select="
                                selected = toggleIntegritySelection(selected, row.scene_id)
                            "
                            @toggle-expand="
                                expanded = expanded === row.scene_id ? null : row.scene_id
                            "
                            @recheck="recheck(row, $event)"
                        />
                    </template>
                </tbody>
            </table>
        </div>

        <div
            v-if="totalPages > 1"
            class="border-border mt-3 flex items-center justify-end gap-3 border-t pt-3"
        >
            <button
                :disabled="page <= 1 || loading"
                class="text-dim disabled:hover:text-dim text-[11px] transition-colors
                    hover:text-white disabled:opacity-30"
                @click="goTo(page - 1)"
            >
                Previous
            </button>
            <span class="text-dim text-[11px]">{{ page }} / {{ totalPages }}</span>
            <button
                :disabled="page >= totalPages || loading"
                class="text-dim disabled:hover:text-dim text-[11px] transition-colors
                    hover:text-white disabled:opacity-30"
                @click="goTo(page + 1)"
            >
                Next
            </button>
        </div>
    </div>
</template>
