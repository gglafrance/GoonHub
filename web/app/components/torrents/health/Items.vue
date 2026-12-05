<script setup lang="ts">
// Items of one health kind (paginated, searchable) with the repairs of the kind, on the
// selected items or on every item of the kind. Repairs never delete anything.
import type {
    TorrentHealthItem,
    TorrentHealthKind,
    TorrentOrphanSummary,
    TorrentRepairAction,
} from '~/types/torrentOps';

const props = defineProps<{ kind: TorrentHealthKind; orphans: TorrentOrphanSummary | null }>();
const emit = defineEmits<{ repaired: [] }>();

const api = useApiTorrentOps();
const perms = useMyPermissions();
const def = computed(() => healthKindDef(props.kind));
const PAGE = 100;

const items = ref<TorrentHealthItem[]>([]);
const total = ref(0);
const offset = ref(0);
const q = ref('');
const loading = ref(false);
const error = ref('');
const selected = ref<Set<string>>(new Set());
const busy = ref(false);
const message = ref('');
const failures = ref<{ key: string; error?: string }[]>([]);

const needsPaths = computed(() => props.kind === 'orphans' && !perms.has('files:view_paths'));

async function load() {
    if (needsPaths.value) return;
    loading.value = true;
    try {
        const res = await api.getHealthItems(props.kind, q.value, offset.value, PAGE);
        items.value = res.items;
        total.value = res.total;
        error.value = '';
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to load the items';
    } finally {
        loading.value = false;
    }
}

let searchTimer: ReturnType<typeof setTimeout> | null = null;
watch(q, () => {
    if (searchTimer) clearTimeout(searchTimer);
    searchTimer = setTimeout(() => {
        offset.value = 0;
        selected.value = new Set();
        load();
    }, 300);
});
onMounted(load);
onBeforeUnmount(() => searchTimer && clearTimeout(searchTimer));

function page(delta: number) {
    offset.value = Math.max(0, offset.value + delta * PAGE);
    load();
}

const pageSelected = computed(
    () => items.value.length > 0 && items.value.every((i) => selected.value.has(i.key)),
);
function togglePage() {
    selected.value = pageSelected.value ? new Set() : new Set(items.value.map((i) => i.key));
}
function toggle(key: string) {
    const next = new Set(selected.value);
    if (next.has(key)) next.delete(key);
    else next.add(key);
    selected.value = next;
}

async function repair(action: TorrentRepairAction, all: boolean) {
    busy.value = true;
    message.value = '';
    failures.value = [];
    try {
        const res = await api.repair(action, props.kind, all ? [] : [...selected.value], all);
        message.value = `${TORRENT_REPAIR_LABELS[action]}: ${bulkResultText(res)}`;
        failures.value = res.results.filter((r) => !r.ok).slice(0, 20);
        selected.value = new Set();
        emit('repaired');
        load();
    } catch (e) {
        message.value = e instanceof Error ? e.message : 'Repair failed';
    } finally {
        busy.value = false;
    }
}

const btn =
    'border-border text-muted hover:border-lava/30 rounded-md border px-2 py-1 text-[11px] transition-colors hover:text-white disabled:opacity-40';
</script>

<template>
    <div class="glass-panel border-border border">
        <div class="border-border flex flex-wrap items-center gap-2 border-b p-3">
            <div class="min-w-0 flex-1">
                <h2 class="text-xs font-semibold text-white">{{ def.label }}</h2>
                <p class="text-dim text-[11px]">{{ def.description }}</p>
            </div>
            <input
                v-model="q"
                placeholder="Filter"
                class="border-border bg-surface w-40 rounded-md border px-2 py-1 text-xs text-white
                    outline-none"
            />
        </div>
        <div
            v-if="def.repairs.length && total > 0"
            class="border-border flex flex-wrap items-center gap-2 border-b px-3 py-2"
        >
            <span class="text-dim text-[11px]">
                {{ selected.size ? `${selected.size} selected` : 'Select items, or' }}
            </span>
            <template v-for="a in def.repairs" :key="a">
                <button
                    v-if="selected.size"
                    type="button"
                    :class="btn"
                    :disabled="busy"
                    @click="repair(a, false)"
                >
                    {{ TORRENT_REPAIR_LABELS[a] }}
                </button>
                <button type="button" :class="btn" :disabled="busy" @click="repair(a, true)">
                    {{ TORRENT_REPAIR_LABELS[a] }} all {{ total.toLocaleString() }}
                </button>
            </template>
            <span v-if="message" class="text-muted text-[11px]">{{ message }}</span>
        </div>
        <ul v-if="failures.length" class="text-lava border-border border-b px-3 py-2 text-[11px]">
            <li v-for="f in failures" :key="f.key" class="truncate">{{ f.key }}: {{ f.error }}</li>
        </ul>

        <p v-if="needsPaths" class="text-dim p-6 text-center text-xs">
            The orphan files list needs the files:view_paths permission.
        </p>
        <p v-else-if="error" class="text-lava p-6 text-center text-xs">{{ error }}</p>
        <p v-else-if="!loading && total === 0" class="text-emerald p-6 text-center text-xs">
            <template v-if="kind === 'orphans' && !orphans">
                Not scanned yet: run "Check with orphans".
            </template>
            <template v-else>Nothing to report.</template>
        </p>
        <template v-else>
            <label
                v-if="def.repairs.length"
                class="text-dim border-border flex items-center gap-2 border-b px-3 py-1.5
                    text-[11px]"
            >
                <input
                    type="checkbox"
                    class="accent-lava h-3.5 w-3.5"
                    :checked="pageSelected"
                    @change="togglePage"
                />
                Select this page
            </label>
            <TorrentsHealthRow
                v-for="it in items"
                :key="it.key"
                :item="it"
                :selectable="def.repairs.length > 0"
                :selected="selected.has(it.key)"
                @toggle="toggle(it.key)"
            />
            <div class="text-dim flex items-center justify-between px-3 py-2 text-[11px]">
                <span>
                    {{ (offset + 1).toLocaleString() }}-{{
                        Math.min(offset + PAGE, total).toLocaleString()
                    }}
                    of {{ total.toLocaleString() }}
                </span>
                <span class="flex gap-2">
                    <button type="button" :class="btn" :disabled="offset === 0" @click="page(-1)">
                        Previous
                    </button>
                    <button
                        type="button"
                        :class="btn"
                        :disabled="offset + PAGE >= total"
                        @click="page(1)"
                    >
                        Next
                    </button>
                </span>
            </div>
        </template>
    </div>
</template>
