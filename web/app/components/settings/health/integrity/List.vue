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

const { listScenes, checkScene, runChecks } = useApiIntegrity();

const query = ref('');
const list = useHealthSceneList<IntegrityItem>((p, limit) =>
    listScenes(props.filter, query.value, p, limit),
);
const { rows, total, load, goTo } = list;

const selected = ref<Set<number>>(new Set());
const expanded = ref<number | null>(null);
const busyId = ref<number | null>(null);
const bulkMode = ref<IntegrityMode>('quick');
const bulkBusy = ref(false);

let searchTimer: ReturnType<typeof setTimeout> | null = null;
watch(query, () => {
    if (searchTimer) clearTimeout(searchTimer);
    searchTimer = setTimeout(() => {
        goTo(1);
    }, 300);
});

watch(
    () => props.filter,
    () => {
        selected.value = new Set();
        goTo(1);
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
    <div class="settings-panel p-4 sm:p-5">
        <div class="mb-3 flex flex-wrap items-center gap-2">
            <div class="relative min-w-40 flex-1">
                <Icon
                    name="heroicons:magnifying-glass"
                    size="15"
                    class="text-dim absolute top-1/2 left-2.5 -translate-y-1/2"
                />
                <input
                    v-model="query"
                    type="search"
                    placeholder="Filter by title"
                    aria-label="Filter by title"
                    class="settings-input w-full pr-2 pl-8"
                />
            </div>
            <span class="text-dim text-[13px]">{{ total.toLocaleString() }} scenes</span>
            <template v-if="canRun && selected.size > 0">
                <SettingsHealthIntegrityModeToggle v-model="bulkMode" />
                <button
                    :disabled="bulkBusy"
                    class="settings-button-danger"
                    @click="recheckSelected"
                >
                    {{ bulkBusy ? 'Queuing...' : `Re-check ${selected.size}` }}
                </button>
                <button
                    class="text-dim text-[13px] transition-colors hover:text-white"
                    @click="selected = new Set()"
                >
                    Clear
                </button>
            </template>
        </div>

        <SettingsHealthPagedTable :list="list">
            <table class="w-full min-w-[560px] table-fixed text-left text-[13px]">
                <thead>
                    <tr class="text-dim border-border border-b text-xs">
                        <th v-if="canRun" class="w-7 pb-2">
                            <input
                                type="checkbox"
                                class="accent-lava h-4 w-4 cursor-pointer"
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
        </SettingsHealthPagedTable>
    </div>
</template>
