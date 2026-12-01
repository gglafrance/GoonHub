<script setup lang="ts">
// Bulk actions on the selected torrents (POST /torrents/bulk, per-torrent results): start,
// stop, recheck, reannounce, category, tags, share limits (torrents:manage), remove
// (torrents:delete; with files: torrents:delete_files and a typed confirmation). "Select all"
// takes every torrent matching the current filters.
import type { TorrentListItem, TorrentShareLimits } from '~/types/torrents';
import type {
    TorrentBulkActionId,
    TorrentBulkRequest,
    TorrentBulkResult,
} from '~/types/torrentOps';

const props = defineProps<{ torrents: TorrentListItem[] }>();
const selected = defineModel<Set<number>>('selected', { required: true });

const api = useApiTorrentOps();
const store = useTorrentsStore();
const perms = useMyPermissions();
const canManage = computed(() => perms.has('torrents:manage'));
const canDelete = computed(() => perms.has('torrents:delete'));

const busy = ref(false);
const message = ref('');
const error = ref('');
const failures = ref<TorrentBulkResult[]>([]);
const category = ref('');
const tag = ref('');
const deleteOpen = ref(false);
const limitsOpen = ref(false);

const ids = computed(() => [...selected.value]);
const selectedTorrents = computed(() => props.torrents.filter((t) => selected.value.has(t.id)));

async function run(req: Omit<TorrentBulkRequest, 'ids'>, label: string) {
    busy.value = true;
    error.value = '';
    message.value = '';
    failures.value = [];
    try {
        const res = await api.bulk({ ...req, ids: ids.value });
        message.value = `${label}: ${bulkResultText(res)}`;
        failures.value = res.results.filter((r) => !r.ok);
        store.scheduleReload(1500);
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Action failed';
    } finally {
        busy.value = false;
    }
}

function applyLimits(limits: TorrentShareLimits) {
    limitsOpen.value = false;
    run({ action: 'share_limits', share_limits: limits }, 'Share limits');
}

const actions: { id: TorrentBulkActionId; label: string; icon: string }[] = [
    { id: 'start', label: 'Start', icon: 'heroicons:play' },
    { id: 'stop', label: 'Stop', icon: 'heroicons:stop' },
    { id: 'recheck', label: 'Recheck', icon: 'heroicons:arrow-path' },
    { id: 'reannounce', label: 'Reannounce', icon: 'heroicons:megaphone' },
];

const btn =
    'border-border text-muted hover:border-lava/30 flex items-center gap-1 rounded-md border px-2 py-1 text-[11px] transition-colors hover:text-white disabled:opacity-40';
const input =
    'border-border bg-surface rounded-md border px-2 py-1 text-[11px] text-white outline-none';
</script>

<template>
    <div
        v-if="selected.size > 0"
        class="glass-panel border-lava/20 sticky top-[var(--app-header-h,0px)] z-10 mb-3 border p-2"
    >
        <div class="flex flex-wrap items-center gap-2">
            <span class="text-xs text-white">{{ selected.size }} selected</span>
            <button
                v-if="selected.size < torrents.length"
                type="button"
                :class="btn"
                @click="selected = new Set(torrents.map((t) => t.id))"
            >
                Select all {{ torrents.length.toLocaleString() }} matching
            </button>
            <button type="button" :class="btn" @click="selected = new Set()">Clear</button>
            <template v-if="canManage">
                <button
                    v-for="a in actions"
                    :key="a.id"
                    type="button"
                    :class="btn"
                    :disabled="busy"
                    @click="run({ action: a.id }, a.label)"
                >
                    <Icon :name="a.icon" size="12" />
                    {{ a.label }}
                </button>
                <span class="flex items-center gap-1">
                    <select v-model="category" :class="input" aria-label="Category">
                        <option value="">No category</option>
                        <option v-for="c in store.categories" :key="c.name" :value="c.name">
                            {{ c.name }}
                        </option>
                    </select>
                    <button
                        type="button"
                        :class="btn"
                        :disabled="busy"
                        @click="run({ action: 'set_category', category }, 'Category')"
                    >
                        Set category
                    </button>
                </span>
                <span class="flex items-center gap-1">
                    <input
                        v-model="tag"
                        list="torrent-bulk-tags"
                        placeholder="Tag"
                        :class="input"
                    />
                    <datalist id="torrent-bulk-tags">
                        <option v-for="t in store.tags" :key="t" :value="t" />
                    </datalist>
                    <button
                        type="button"
                        :class="btn"
                        :disabled="busy || !tag.trim()"
                        @click="run({ action: 'add_tags', tags: [tag] }, 'Tag added')"
                    >
                        Add tag
                    </button>
                    <button
                        type="button"
                        :class="btn"
                        :disabled="busy || !tag.trim()"
                        @click="run({ action: 'remove_tags', tags: [tag] }, 'Tag removed')"
                    >
                        Remove tag
                    </button>
                </span>
                <button
                    type="button"
                    :class="btn"
                    :disabled="busy"
                    @click="limitsOpen = !limitsOpen"
                >
                    <Icon name="heroicons:scale" size="12" />
                    Share limits
                </button>
            </template>
            <button
                v-if="canDelete"
                type="button"
                :class="[btn, 'hover:text-lava']"
                :disabled="busy"
                @click="deleteOpen = true"
            >
                <Icon name="heroicons:trash" size="12" />
                Remove
            </button>
            <span v-if="message" class="text-muted text-[11px]">{{ message }}</span>
            <span v-if="error" class="text-lava text-[11px]">{{ error }}</span>
        </div>
        <TorrentsListBulkShareLimits
            v-if="limitsOpen"
            :busy="busy"
            @apply="applyLimits"
            @cancel="limitsOpen = false"
        />
        <ul v-if="failures.length" class="text-lava mt-2 max-h-28 overflow-auto text-[11px]">
            <li v-for="f in failures" :key="f.id" class="truncate">
                {{ f.name || `#${f.id}` }}: {{ f.error }}
            </li>
        </ul>
        <TorrentsDeleteModal
            :visible="deleteOpen"
            :torrents="selectedTorrents"
            @close="deleteOpen = false"
            @deleted="
                deleteOpen = false;
                selected = new Set();
                store.scheduleReload(500);
            "
        />
    </div>
</template>
