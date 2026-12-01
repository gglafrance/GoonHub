<script setup lang="ts">
// Bulk actions on the selected torrents (gated by the permissions): start, stop, recheck,
// reannounce (torrents:manage), category, tags (torrents:manage), remove (torrents:delete).
import type { TorrentListItem } from '~/types/torrents';
import type { TorrentBulkAction } from '~/composables/api/useApiTorrents';

const props = defineProps<{ torrents: TorrentListItem[] }>();
const selected = defineModel<Set<number>>('selected', { required: true });

const api = useApiTorrents();
const store = useTorrentsStore();
const perms = useMyPermissions();
const canManage = computed(() => perms.has('torrents:manage'));
const canDelete = computed(() => perms.has('torrents:delete'));

const busy = ref(false);
const message = ref('');
const error = ref('');
const category = ref('');
const tag = ref('');
const deleteOpen = ref(false);

const ids = computed(() => [...selected.value]);
const selectedTorrents = computed(() => props.torrents.filter((t) => selected.value.has(t.id)));

async function run(fn: () => Promise<unknown>, done: string) {
    busy.value = true;
    error.value = '';
    message.value = '';
    try {
        await fn();
        message.value = done;
        store.scheduleReload(1500);
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Action failed';
    } finally {
        busy.value = false;
    }
}

const actions: { id: TorrentBulkAction; label: string; icon: string }[] = [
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
        class="glass-panel border-lava/20 sticky top-[var(--app-header-h,0px)] z-10 mb-3 flex
            flex-wrap items-center gap-2 border p-2"
    >
        <span class="text-xs text-white">{{ selected.size }} selected</span>
        <button type="button" :class="btn" @click="selected = new Set()">Clear</button>
        <template v-if="canManage">
            <button
                v-for="a in actions"
                :key="a.id"
                type="button"
                :class="btn"
                :disabled="busy"
                @click="run(() => api.bulkAction(a.id, ids), `${a.label}: done`)"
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
                    @click="run(() => api.setCategory(ids, category), 'Category set')"
                >
                    Set category
                </button>
            </span>
            <span class="flex items-center gap-1">
                <input v-model="tag" list="torrent-bulk-tags" placeholder="Tag" :class="input" />
                <datalist id="torrent-bulk-tags">
                    <option v-for="t in store.tags" :key="t" :value="t" />
                </datalist>
                <button
                    type="button"
                    :class="btn"
                    :disabled="busy || !tag.trim()"
                    @click="run(() => api.changeTags(ids, [tag], []), 'Tag added')"
                >
                    Add tag
                </button>
                <button
                    type="button"
                    :class="btn"
                    :disabled="busy || !tag.trim()"
                    @click="run(() => api.changeTags(ids, [], [tag]), 'Tag removed')"
                >
                    Remove tag
                </button>
            </span>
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
        <span v-if="message" class="text-emerald text-[11px]">{{ message }}</span>
        <span v-if="error" class="text-lava text-[11px]">{{ error }}</span>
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
